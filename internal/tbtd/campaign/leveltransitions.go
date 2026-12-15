// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

func (campaign *Campaign) prepareLevel(ctx context.Context, snapshot Snapshot, transition Transition, digest string) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if snapshot.data.SealedEnding != "" {
		return Snapshot{}, fmt.Errorf("%w: campaign sealed", ErrBlocked)
	}
	count := 0
	for _, present := range []bool{transition.Attempt != nil, transition.Certification != nil, transition.Encounter != nil, transition.Observation != nil, transition.LevelExit != nil, transition.Checkpoint != "", transition.GameplayDeath, transition.ServiceFailure != nil} {
		if present {
			count++
		}
	}
	if count != 1 {
		return Snapshot{}, fmt.Errorf("%w: require one level operation", ErrInvalid)
	}
	if transition.GameplayDeath || transition.ServiceFailure != nil {
		if transition.Regrown != nil {
			return Snapshot{}, fmt.Errorf("%w: transient outcome cannot commit socket tint", ErrInvalid)
		}
		if failure := transition.ServiceFailure; failure != nil {
			attempt, active := snapshot.ActiveAttempt()
			if !active || failure.Deed != attempt.Deed || failure.Attempt != attempt.Number {
				return Snapshot{}, fmt.Errorf("%w: failure outside active attempt", ErrBlocked)
			}
		}
		// Physical work and failure presentation belong to the live world.
		// Recovery uses only this unchanged, independently owned snapshot.
		return Snapshot{data: snapshot.Data(ctx)}, nil
	}
	var proposed Snapshot
	switch {
	case transition.Attempt != nil:
		change := transition.Attempt
		switch change.Action {
		case AttemptAccept:
			proposed, err = campaign.Accept(ctx, snapshot, change.Deed)
		case AttemptReset, AttemptAbandon:
			if change.Deed == "" || change.Deed != snapshot.data.Active {
				return Snapshot{}, fmt.Errorf("%w: wrong active ticket", ErrBlocked)
			}
			if change.Action == AttemptReset {
				proposed, err = campaign.Reset(ctx, snapshot)
			} else {
				proposed, err = campaign.Abandon(ctx, snapshot)
			}
		default:
			return Snapshot{}, fmt.Errorf("%w: attempt action", ErrInvalid)
		}
	case transition.Certification != nil:
		if !transition.Certification.Completed {
			return Snapshot{}, fmt.Errorf("%w: unfinished certification", ErrBlocked)
		}
		proposed, _, err = campaign.Apply(ctx, snapshot, transition.Certification.Event)
	case transition.Encounter != nil:
		if !transition.Encounter.Completed {
			return Snapshot{}, fmt.Errorf("%w: unfinished encounter", ErrBlocked)
		}
		proposed, err = campaign.DefeatBoss(ctx, snapshot, transition.Encounter.Encounter)
	case transition.Observation != nil:
		proposed, err = campaign.Observe(ctx, snapshot, *transition.Observation)
	case transition.LevelExit != nil:
		proposed, err = campaign.ExitLevel(ctx, snapshot, *transition.LevelExit)
	case transition.Checkpoint != "":
		proposed, err = campaign.Checkpoint(ctx, snapshot, transition.Checkpoint)
	}
	if err != nil {
		return Snapshot{}, err
	}
	if transition.Regrown != nil {
		proposed.data.Regrown = *transition.Regrown
	}
	return campaign.recordNamedOperation(ctx, snapshot, proposed, transition, digest)
}

// checkLevelEvidence is a per-receipt helper measured by Apply and Validate.
// Every non-terminal binding is evidence, in authored binding order. Simulation
// proves the physical facts; this boundary checks identities, timing and payload.
func (campaign *Campaign) checkLevelEvidence(deed content.CampaignDeed, event Certification) error {
	task := campaign.levels.tasks[deed.Deed.ID]
	var evidence []content.ObjectID
	var terminal content.ObjectID
	for _, binding := range task.Bindings {
		if binding.Role == content.RoleTerminal {
			terminal = binding.Object
		} else {
			evidence = append(evidence, binding.Object)
		}
	}
	if event.Deed != task.ID || event.Attempt == 0 || event.Evidence != string(task.Evidence) || !slices.Equal(event.EvidenceObjects, evidence) || event.Trigger != deed.Trigger || terminal == "" || event.Terminal != terminal || event.HoldMilliseconds < deed.Deed.HoldMilliseconds {
		return fmt.Errorf("%w: evidence or trigger for %s", ErrInvalid, event.Deed)
	}
	if task.Timed == nil {
		if event.MeasuredTicks != 0 {
			return fmt.Errorf("%w: untimed evidence", ErrInvalid)
		}
		return nil
	}
	// Subtraction after positivity checks avoids overflow on hostile tick values.
	if event.MeasuredTicks <= 0 {
		return fmt.Errorf("%w: missing measured interval", ErrInvalid)
	}
	difference := event.MeasuredTicks - task.Timed.StampedTicks
	if difference < -task.Timed.ToleranceTicks || difference > task.Timed.ToleranceTicks {
		return fmt.Errorf("%w: measured interval outside tolerance", ErrBlocked)
	}
	return nil
}

func (campaign *Campaign) applyLevelCertification(ctx context.Context, snapshot Snapshot, event Certification) (_ Snapshot, _ Receipt, err error) {
	defer mon.Task()(&ctx)(&err)

	data := snapshot.Data(ctx)
	if index := receiptIndex(data.Receipts, event.Deed); index >= 0 {
		receipt := data.Receipts[index]
		if !sameCertification(receipt.Certification, event) {
			return Snapshot{}, Receipt{}, fmt.Errorf("%w: certification %s", ErrConflict, event.Deed)
		}
		return Snapshot{data: data}, cloneReceipt(receipt), nil
	}
	deed, exists := campaign.deeds[event.Deed]
	if !exists {
		return Snapshot{}, Receipt{}, fmt.Errorf("%w: unknown task", ErrInvalid)
	}
	if data.SealedEnding != "" || data.Active != event.Deed || event.Attempt != attemptNumber(data.Attempts, event.Deed) || deed.Location != campaign.levels.current(data) || len(missingDeed(deed.Deed, data)) != 0 {
		return Snapshot{}, Receipt{}, fmt.Errorf("%w: inactive task or missing prerequisites", ErrBlocked)
	}
	if err = campaign.checkEvidence(deed, event); err != nil {
		return Snapshot{}, Receipt{}, err
	}
	receipt := Receipt{Certification: cloneCertification(event), Title: deed.Title, TitleID: deed.Deed.Title,
		Institution: deed.Location, InstitutionName: deed.InstitutionName, Ordinal: len(data.Receipts) + 1, Anchor: deed.Deed.Anchor}
	data.Receipts = append(data.Receipts, receipt)
	data.Active, data.Anchor = "", deed.Deed.Anchor
	appendProgress(&data, content.PrerequisiteReceipt, content.PrerequisiteID(event.Deed))
	if campaign.levels.tasks[event.Deed].Kind == content.TaskClosing {
		ending := campaign.levels.levels[deed.Location].Level.Ending
		if ending == nil || ending.Closing != event.Deed {
			return Snapshot{}, Receipt{}, fmt.Errorf("%w: missing closing ending", ErrInvalid)
		}
		data.SealedEnding, data.Completed = ending.ID, true
	}
	result := Snapshot{data: data}
	if err = campaign.Validate(ctx, result); err != nil {
		return Snapshot{}, Receipt{}, err
	}
	return result, cloneReceipt(receipt), nil
}

func (campaign *Campaign) defeatLevelBoss(ctx context.Context, snapshot Snapshot, id content.EncounterID) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	data := snapshot.Data(ctx)
	boss, exists := campaign.levels.bosses[id]
	if !exists {
		return Snapshot{}, fmt.Errorf("%w: unknown boss %s", ErrInvalid, id)
	}
	if data.SealedEnding != "" {
		return Snapshot{}, fmt.Errorf("%w: campaign sealed", ErrBlocked)
	}
	if has(data.Defeated, id) {
		return Snapshot{data: data}, nil
	}
	document, installed := campaign.levels.levels[boss.Level]
	if !installed || data.Active != "" || boss.Level != campaign.levels.current(data) || !requirementsMet(boss.Prerequisites, data) || !requirementsMet(document.Level.Prerequisites, data) {
		return Snapshot{}, fmt.Errorf("%w: boss prerequisites", ErrBlocked)
	}
	data.Defeated = append(data.Defeated, id)
	data.Anchor = boss.Anchor
	appendProgress(&data, content.PrerequisiteBoss, content.PrerequisiteID(id))
	return Snapshot{data: data}, nil
}

// Observe prepares an idempotent safe inspection, never a transient scene unit.
func (campaign *Campaign) Observe(ctx context.Context, snapshot Snapshot, candidate ObservationCandidate) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if campaign.levels == nil {
		return Snapshot{}, fmt.Errorf("%w: not a level campaign", ErrInvalid)
	}
	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	data := snapshot.Data(ctx)
	if err = campaign.recordObservation(&data, candidate); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{data: data}, nil
}

// recordObservation is measured by Observe, ExitLevel and progress validation.
func (campaign *Campaign) recordObservation(data *State, candidate ObservationCandidate) error {
	if data.SealedEnding != "" {
		return fmt.Errorf("%w: campaign sealed", ErrBlocked)
	}
	spec, exists := campaign.levels.observations[candidate.ID]
	if !exists {
		return fmt.Errorf("%w: unknown observation", ErrInvalid)
	}
	if !slices.Equal(spec.Evidence, candidate.Evidence) || !slices.Equal(spec.Scenes, candidate.Scenes) {
		return fmt.Errorf("%w: inspection payload", ErrConflict)
	}
	if len(missingDurable([]content.ObservationID{candidate.ID}, nil, *data)) == 0 {
		return nil
	}
	owner := campaign.levels.owners[candidate.ID]
	if owner != campaign.levels.current(*data) || !requirementsMet(spec.Prerequisites, *data) || !requirementsMet(campaign.levels.levels[owner].Level.Prerequisites, *data) {
		return fmt.Errorf("%w: observation prerequisites", ErrBlocked)
	}
	data.Observations = append(data.Observations, cloneObservations([]ObservationRecord{candidate})[0])
	appendProgress(data, content.PrerequisiteObservation, content.PrerequisiteID(candidate.ID))
	return nil
}

// ExitLevel proposes inspections, checkpoint and the authored destination
// atomically. A rejected or unsaved proposal leaves the input unchanged.
func (campaign *Campaign) ExitLevel(ctx context.Context, snapshot Snapshot, candidate LevelExitCandidate) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if campaign.levels == nil {
		return Snapshot{}, fmt.Errorf("%w: not a level campaign", ErrInvalid)
	}
	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	data := snapshot.Data(ctx)
	document, exists := campaign.levels.levels[candidate.Level]
	if !exists || document.Level.Exit.Checkpoint == "" {
		return Snapshot{}, fmt.Errorf("%w: unknown level exit", ErrInvalid)
	}
	if data.SealedEnding != "" {
		return Snapshot{}, fmt.Errorf("%w: campaign sealed", ErrBlocked)
	}
	exit := document.Level.Exit
	if len(candidate.Observations) != len(exit.Observations) {
		return Snapshot{}, fmt.Errorf("%w: incomplete exit inspection", ErrInvalid)
	}
	for i, observation := range candidate.Observations {
		if observation.ID != exit.Observations[i] {
			return Snapshot{}, fmt.Errorf("%w: exit inspection order", ErrConflict)
		}
		if err = campaign.recordObservation(&data, observation); err != nil {
			return Snapshot{}, err
		}
	}
	if len(missingDurable(nil, []content.CheckpointID{exit.Checkpoint}, data)) == 0 {
		return Snapshot{data: data}, nil
	}
	if data.Active != "" || candidate.Level != campaign.levels.current(data) || !requirementsMet(exit.Prerequisites, data) || !requirementsMet(document.Level.Prerequisites, data) {
		return Snapshot{}, fmt.Errorf("%w: level exit prerequisites", ErrBlocked)
	}
	data.Checkpoints = append(data.Checkpoints, CheckpointRecord{ID: exit.Checkpoint, Level: candidate.Level, NextLevel: exit.NextLevel, Anchor: exit.NextAnchor})
	appendProgress(&data, content.PrerequisiteCheckpoint, content.PrerequisiteID(exit.Checkpoint))
	data.Level, data.Anchor = exit.NextLevel, exit.NextAnchor
	result := Snapshot{data: data}
	if err = campaign.Validate(ctx, result); err != nil {
		return Snapshot{}, err
	}
	return result, nil
}
