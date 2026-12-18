// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

type levelSceneAction uint8

const (
	levelSceneAdvance levelSceneAction = iota
	levelSceneSkip
)

const (
	// EnterLevelSection follows a physically reached authored section link.
	EnterLevelSection MenuAction = "enter_section"

	// RecordObservation proposes a fully inspected observation.
	RecordObservation MenuAction = "record_observation"

	// RereadObservation opens an inspected or committed observation without writing.
	RereadObservation MenuAction = "reread_observation"

	// ExitLevel proposes the reached exit with all its required inspections.
	ExitLevel MenuAction = "exit_level"

	// CertifyRequest selects certification from the completed terminal hold.
	CertifyRequest MenuAction = "certify_request"

	// SaveCheckpoint proposes a physically reached safe anchor.
	SaveCheckpoint MenuAction = "save_checkpoint"

	// RecoverLimbs retrieves loose limbs at a declared recovery point.
	RecoverLimbs MenuAction = "recover_limbs"

	// RecoveryReset proposes an attempt reset at a declared recovery point.
	RecoveryReset MenuAction = "recovery_reset"

	// CompleteDeparture performs an authored off-screen placement.
	CompleteDeparture MenuAction = "complete_departure"

	// SkipLevelScene skips only replay-safe recorded evidence or transient dialogue.
	SkipLevelScene MenuAction = "scene_skip"
)

func (service *Service) observationRecorded(ctx context.Context, id content.ObservationID) bool {
	defer mon.Task()(&ctx)(nil)

	return slices.ContainsFunc(service.committed.Data(ctx).Observations, func(record campaign.ObservationRecord) bool { return record.ID == id })
}

func (service *Service) queueLevelEvents(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	view, err := service.world.LevelView(ctx)
	if err != nil {
		return err
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return err
	}
	service.enqueueLevelEvents(ctx, document, view.Events)
	return nil
}

func (service *Service) enqueueLevelEvents(ctx context.Context, document content.LevelDocument, events []simulation.LevelEvent) {
	defer mon.Task()(&ctx)(nil)

	committed := service.committed.Data(ctx)
	for _, event := range events {
		if document.Level.ID == content.LevelLanternQuay && event.Section == "quay-dock" && event.Kind == content.TriggerLimbRemoved {
			service.levels.tutorialStrapReleased = true
		}
		for _, scene := range document.Scenes {
			if service.levels.seen[scene.ID] || (!matchesLevelScene(scene, event) && !restoredInspectionMatches(scene, event, committed)) {
				continue
			}
			if scene.Observation != "" && service.observationRecorded(ctx, scene.Observation) {
				service.levels.seen[scene.ID] = true
				continue
			}
			service.levels.seen[scene.ID] = true
			service.levels.queue = append(service.levels.queue, scene)
		}
	}
}

// restoredInspectionMatches is measured by the enclosing event publication.
// A durable trigger cannot be performed again after a crash, but its unread
// observation still needs to be inspectable when its section is restored.
func restoredInspectionMatches(scene content.LevelScene, event simulation.LevelEvent, committed campaign.State) bool {
	if event.Kind != content.TriggerSectionEntered || scene.Observation == "" || event.Section != scene.Trigger.Section {
		return false
	}
	switch scene.Trigger.Kind {
	case content.TriggerReceiptCommitted:
		return slices.ContainsFunc(committed.Receipts, func(receipt campaign.Receipt) bool { return receipt.Certification.Deed == scene.Trigger.Receipt })
	case content.TriggerObservationRecorded:
		return slices.ContainsFunc(committed.Observations, func(observation campaign.ObservationRecord) bool { return observation.ID == scene.Trigger.Observation })
	default:
		return false
	}
}

func matchesLevelScene(scene content.LevelScene, event simulation.LevelEvent) bool {
	trigger := scene.Trigger
	if trigger.Kind != event.Kind || trigger.Section != event.Section {
		return false
	}
	switch trigger.Kind {
	case content.TriggerRegionEntered:
		return scene.ID == event.Region
	case content.TriggerInteractionCompleted:
		return trigger.Object == event.Object
	case content.TriggerReceiptCommitted, content.TriggerReceiptRegenerated:
		return trigger.Receipt == event.Receipt
	case content.TriggerObservationRecorded:
		return trigger.Observation == event.Observation
	case content.TriggerSectionEntered, content.TriggerLimbRemoved, content.TriggerLimbReplaced:
		return true
	default:
		return false
	}
}

func (service *Service) openNextLevelScene(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	endingReread := service.policy.State() == StateEnd && service.levels.rereading
	if service.levels.current != nil || len(service.levels.queue) == 0 || service.pending != nil || (service.policy.State() != StateActive && !endingReread) {
		return nil
	}
	index := -1
	for i, scene := range service.levels.queue {
		ready, readyErr := service.levelSceneReady(ctx, scene)
		if readyErr != nil {
			return readyErr
		}
		if ready {
			index = i
			break
		}
	}
	if index < 0 {
		return nil
	}
	event := StartScene
	if endingReread {
		event = ReplayEnding
	}
	scene := service.levels.queue[index]
	if !service.levels.rereading {
		if err = service.arriveLevelSceneUnit(ctx, scene.Units[0]); err != nil {
			return err
		}
	}
	if err = service.policy.Transition(ctx, event, ""); err != nil {
		return err
	}
	service.levels.queue = slices.Delete(service.levels.queue, index, index+1)
	service.levels.current, service.levels.unit, service.levels.pressed = &scene, 0, false
	return nil
}

func (service *Service) levelSceneReady(ctx context.Context, scene content.LevelScene) (_ bool, err error) {
	defer mon.Task()(&ctx)(&err)

	if scene.Observation == "" || service.observationRecorded(ctx, scene.Observation) {
		return true, nil
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return false, err
	}
	for _, observation := range document.Observations {
		if observation.ID != scene.Observation {
			continue
		}
		met, checkErr := service.campaign.RequirementsMet(ctx, service.committed, observation.Prerequisites)
		if checkErr != nil || !met {
			return false, checkErr
		}
		for _, id := range observation.Scenes {
			if id == scene.ID {
				return true, nil
			}
			if !service.levels.inspected[id] {
				return false, nil
			}
		}
	}
	return false, fmt.Errorf("%w: scene inspection owner", ContentInvalid)
}

func (service *Service) advanceLevelScene(ctx context.Context, action levelSceneAction) (err error) {
	defer mon.Task()(&ctx)(&err)

	playback := service.levels
	if service.policy.State() != StateScene || playback.current == nil {
		return fmt.Errorf("%w: no level scene", InvalidAction)
	}
	scene := playback.current
	if action == levelSceneSkip && scene.Observation != "" && !service.observationRecorded(ctx, scene.Observation) {
		return fmt.Errorf("%w: inspect unsaved evidence in order", InvalidAction)
	}
	if action == levelSceneAdvance && playback.unit+1 < len(scene.Units) {
		if !playback.rereading {
			if err = service.arriveLevelSceneUnit(ctx, scene.Units[playback.unit+1]); err != nil {
				return err
			}
		}
		playback.unit++
		return nil
	}
	rereading := playback.rereading
	if !rereading {
		for _, actor := range scene.Departures {
			if err = service.world.CompleteDeparture(ctx, actor); err != nil {
				return err
			}
		}
		if scene.Checkpoint != "" {
			if err = service.checkpointLevelAnchor(ctx, scene.Checkpoint); err != nil {
				return err
			}
		}
		playback.inspected[scene.ID] = true
	}
	playback.current, playback.unit, playback.pressed = nil, 0, false
	playback.rereading = rereading && len(playback.queue) > 0
	if service.pending != nil {
		return nil
	}
	if len(playback.queue) == 0 && service.committed.Data(ctx).SealedEnding != "" {
		return service.policy.Transition(ctx, EndReplay, "")
	}
	if err = service.policy.Transition(ctx, FinishScene, ""); err != nil {
		return err
	}
	if service.levels.departing {
		if len(playback.queue) > 0 {
			return service.openNextLevelScene(ctx)
		}
		return service.installLevelDestination(ctx)
	}
	if rereading {
		if !playback.rereading && playback.rereadPause {
			playback.rereadPause = false
			return service.policy.Transition(ctx, OpenPause, "")
		}
		return service.openNextLevelScene(ctx)
	}
	// Authored recording policy distinguishes an inspection that attaches its
	// proof from one the player records explicitly or carries through an exit.
	if scene.Observation != "" && scene.Trigger.Kind == content.TriggerInteractionCompleted && !service.observationRecorded(ctx, scene.Observation) {
		document, contentErr := service.world.LevelContent(ctx)
		if contentErr != nil {
			return contentErr
		}
		for _, observation := range document.Observations {
			if observation.ID == scene.Observation && observation.Recording == content.ObservationRecordAfterInspection && len(observation.Scenes) > 0 && observation.Scenes[len(observation.Scenes)-1] == scene.ID {
				return service.recordLevelObservation(ctx, scene.Observation)
			}
		}
	}
	return service.collectLevel(ctx)
}

func (service *Service) levelSceneInput(ctx context.Context, input FrameInput, wasHeld bool) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.policy.State() != StateScene || service.confirmation != "" || service.levels.current == nil {
		service.levels.pressed = false
		return nil
	}
	for _, edge := range input.Edges {
		if edge.Action != settings.MenuConfirm {
			continue
		}
		if edge.Kind == Pressed && !wasHeld {
			service.levels.pressed, wasHeld = true, true
		} else if edge.Kind == Released && wasHeld {
			wasHeld = false
			if service.levels.pressed {
				service.levels.pressed = false
				return service.advanceLevelScene(ctx, levelSceneAdvance)
			}
		}
	}
	return nil
}

func (service *Service) inspectedObservation(ctx context.Context, document content.LevelDocument, id content.ObservationID) (_ campaign.ObservationCandidate, err error) {
	defer mon.Task()(&ctx)(&err)

	for _, spec := range document.Observations {
		if spec.ID != id {
			continue
		}
		if !service.observationRecorded(ctx, id) {
			view, viewErr := service.world.LevelView(ctx)
			if viewErr != nil {
				return campaign.ObservationCandidate{}, viewErr
			}
			if document.Level.ID != view.Level {
				return campaign.ObservationCandidate{}, fmt.Errorf("%w: unrecorded inspection outside this level", campaign.ErrBlocked)
			}
			for _, scene := range spec.Scenes {
				if !service.levels.inspected[scene] {
					return campaign.ObservationCandidate{}, fmt.Errorf("%w: inspection incomplete", campaign.ErrBlocked)
				}
			}
		}
		return campaign.ObservationCandidate{ID: id, Evidence: slices.Clone(spec.Evidence), Scenes: slices.Clone(spec.Scenes)}, nil
	}
	return campaign.ObservationCandidate{}, fmt.Errorf("%w: unknown observation", InvalidAction)
}

func (service *Service) recordLevelObservation(ctx context.Context, id content.ObservationID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.observationRecorded(ctx, id) {
		return nil
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return err
	}
	candidate, err := service.inspectedObservation(ctx, document, id)
	if err != nil {
		return err
	}
	view, err := service.world.LevelView(ctx)
	if err != nil {
		return err
	}
	for _, observation := range document.Observations {
		if observation.ID == id && observation.Section != view.Section {
			return fmt.Errorf("%w: observation is in another section", InvalidAction)
		}
	}
	transition, err := service.levelTransition(ctx)
	if err != nil {
		return err
	}
	transition.Observation = &candidate
	return service.prepareLevelProgress(ctx, transition, ownerLevelProgress, string(id))
}

func (service *Service) levelExitCandidate(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	view, err := service.world.LevelView(ctx)
	if err != nil || !view.Exit.Ready {
		return err
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return err
	}
	if document.Level.Exit.Checkpoint == "" {
		return nil
	}
	candidate := campaign.LevelExitCandidate{Level: document.Level.ID}
	for _, id := range document.Level.Exit.Observations {
		observation, inspectErr := service.inspectedObservation(ctx, document, id)
		if inspectErr != nil {
			return nil // Reaching the exit cannot assert an unread inspection.
		}
		candidate.Observations = append(candidate.Observations, observation)
	}
	transition, err := service.levelTransition(ctx)
	if err != nil {
		return err
	}
	transition.LevelExit = &candidate
	return service.prepareLevelProgress(ctx, transition, ownerLevelExit, string(document.Level.Exit.Checkpoint))
}

func (service *Service) prepareLevelProgress(ctx context.Context, transition campaign.Transition, owner progressOwner, label string) (err error) {
	defer mon.Task()(&ctx)(&err)

	proposal, err := service.world.PrepareLevelProgress(ctx, transition)
	if err != nil {
		return err
	}
	return service.beginCommit(ctx, proposal, OperationID{Event: fmt.Sprintf("%s/%d/%s", service.id, transition.Sequence, label), Sequence: transition.Sequence}, owner, label, service.policy.State())
}

func (service *Service) rereadObservation(ctx context.Context, id content.ObservationID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.levels.current != nil || len(service.levels.queue) != 0 {
		return fmt.Errorf("%w: scene already queued", InvalidAction)
	}
	set, err := service.manifest.LevelData(ctx)
	if err != nil {
		return err
	}
	for _, document := range set.Levels {
		for _, observation := range document.Observations {
			if observation.ID != id {
				continue
			}
			if _, err = service.inspectedObservation(ctx, document, id); err != nil {
				return err
			}
			paused := service.policy.State() == StatePause
			if paused {
				if err = service.policy.Transition(ctx, ResumeGame, ""); err != nil {
					return err
				}
			}
			service.levels.rereadPause = paused
			for _, sceneID := range observation.Scenes {
				for _, scene := range document.Scenes {
					if scene.ID == sceneID {
						service.levels.queue = append(service.levels.queue, scene)
					}
				}
			}
			service.levels.rereading = true
			return service.openNextLevelScene(ctx)
		}
	}
	return fmt.Errorf("%w: unknown observation", InvalidAction)
}

func (service *Service) selectLevelAction(ctx context.Context, selection MenuSelection) (_ bool, err error) {
	defer mon.Task()(&ctx)(&err)

	switch selection.Action {
	case ReplayLevelEnding:
		return true, service.replayLevelEnding(ctx)
	case SkipLevelScene:
		return true, service.advanceLevelScene(ctx, levelSceneSkip)
	case EnterLevelSection, RecordObservation, RereadObservation, ExitLevel, CertifyRequest, SaveCheckpoint, RecoverLimbs, RecoveryReset, CompleteDeparture:
		if service.pending != nil || service.world == nil || (service.policy.State() != StateActive && service.policy.State() != StatePause && (selection.Action != RereadObservation || service.policy.State() != StateEnd)) {
			return true, fmt.Errorf("%w: level action unavailable", InvalidAction)
		}
	default:
		return false, nil
	}
	committed := service.committed.Data(ctx)
	if selection.Action != RereadObservation && (committed.SealedEnding != "" || committed.Active == content.TaskClosingSeal) {
		return true, fmt.Errorf("%w: closing campaign", campaign.ErrBlocked)
	}
	switch selection.Action {
	case EnterLevelSection:
		if err = service.world.EnterSection(ctx, content.EncounterID(selection.Target)); err != nil {
			return true, err
		}
		// Section travel replaces the room in place, preserving the world pointer.
		// Its arena must be rebound even when that pointer has not changed.
		service.bossWorld, service.bossArena = nil, nil
		err = service.queueLevelEvents(ctx)
	case RecordObservation:
		err = service.recordLevelObservation(ctx, content.ObservationID(selection.Target))
	case RereadObservation:
		err = service.rereadObservation(ctx, content.ObservationID(selection.Target))
	case ExitLevel:
		err = service.levelExitCandidate(ctx)
	case CertifyRequest:
		err = service.prepareLevelService(ctx)
	case SaveCheckpoint:
		err = service.checkpointLevelAnchor(ctx, content.AnchorID(selection.Target))
	case RecoverLimbs:
		err = service.world.RecoverLooseLimbs(ctx, content.AnchorID(selection.Target))
	case RecoveryReset:
		if err = service.world.RequestRecoveryReset(ctx, content.AnchorID(selection.Target)); err == nil {
			err = service.prepareLevelService(ctx)
		}
	case CompleteDeparture:
		err = service.world.CompleteDeparture(ctx, content.ObjectID(selection.Target))
	}
	return true, err
}
