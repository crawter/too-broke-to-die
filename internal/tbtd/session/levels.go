// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"
	"math"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

// levelSession holds transient inspection and playback, never a second journal.
type levelSession struct {
	text *content.Text

	queue []content.LevelScene

	current *content.LevelScene

	unit int

	pressed bool

	rereading bool

	rereadPause bool

	departing bool

	tutorialStrapReleased bool

	seen map[string]bool

	inspected map[string]bool
}

// NewWithLevels constructs a title-screen session from a frozen level campaign.
// The manifest is the result of NewLevelCampaign; its LevelSet is validated
// against the English catalogue here as well as at the authored-data boundary.
// The caller owns the store's worker and shutdown lifecycle.
func NewWithLevels(ctx context.Context, owner *campaign.Campaign, manifest *content.Campaign, store ProgressStore, text *content.Text) (_ *Service, err error) {
	defer mon.Task()(&ctx)(&err)

	if owner == nil || manifest == nil || store == nil || text == nil {
		return nil, fmt.Errorf("%w: missing level session dependencies", InvalidAction)
	}
	set, err := manifest.LevelData(ctx)
	if err != nil {
		return nil, err
	}
	if set == nil {
		return nil, fmt.Errorf("%w: not a level campaign", ContentInvalid)
	}
	if err = set.Validate(content.Incremental, text); err != nil {
		return nil, err
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		return nil, err
	}
	if err = text.ValidateKeys(ctx,
		[]content.ObjectiveKey{content.ObjectiveInspect, content.ObjectiveExit, content.ObjectiveClosing},
		[]content.RejectionKey{content.RejectionRegenEvidence, content.RejectionPrerequisite, content.RejectionActiveTicket, content.RejectionSealed},
		[]content.StateKey{content.StatePending, content.StateFailed, content.StateSaved, content.StateProtected, content.StateExposed, content.StateRefuge, content.StateEvidenceReady, content.StateWaiting, content.StateFollowing, content.StateDeparting, content.StateTelegraph, content.StateActive, content.StateRecovery, content.StateDefeated, content.StateSealed}); err != nil {
		return nil, err
	}
	return &Service{campaign: owner, manifest: manifest, store: store, policy: NewFramePolicy(), levels: &levelSession{text: text}}, nil
}

func (service *Service) newWorld(ctx context.Context, snapshot campaign.Snapshot) (_ *simulation.World, err error) {
	defer mon.Task()(&ctx)(&err)

	return simulation.NewLevelWorld(ctx, service.campaign, service.manifest, snapshot)
}

func (service *Service) restoreLevel(ctx context.Context, event StateEvent) (err error) {
	defer mon.Task()(&ctx)(&err)

	world, err := service.newWorld(ctx, service.committed)
	if err != nil {
		service.fail(ctx, ContentInvalid)
		return nil
	}
	service.world = world
	if err = service.policy.BindWorld(ctx, world); err != nil {
		return err
	}
	service.resetLevelPlayback(ctx)
	if service.committed.Data(ctx).SealedEnding != "" {
		return service.policy.Transition(ctx, RestoreCompleted, "")
	}
	if err = service.queueLevelEvents(ctx); err != nil {
		return err
	}
	service.restorationReady = true
	return service.policy.Transition(ctx, event, "")
}

func (service *Service) resetLevelPlayback(ctx context.Context) {
	defer mon.Task()(&ctx)(nil)

	service.levels.queue, service.levels.current = nil, nil
	service.levels.unit, service.levels.pressed = 0, false
	service.levels.rereading, service.levels.departing = false, false
	service.levels.tutorialStrapReleased = false
	service.levels.seen = make(map[string]bool)
	service.levels.inspected = make(map[string]bool)
}

func (service *Service) levelTransition(ctx context.Context) (_ campaign.Transition, err error) {
	defer mon.Task()(&ctx)(&err)

	sequence := service.committed.Data(ctx).OperationSequence
	if sequence == math.MaxUint64 || service.committed.Data(ctx).SealedEnding != "" {
		return campaign.Transition{}, fmt.Errorf("%w: sealed campaign or exhausted sequence", campaign.ErrBlocked)
	}
	regrown := uint8(service.world.LimbView(ctx).Regrown)
	return campaign.Transition{CampaignID: string(service.id), Sequence: sequence + 1, Regrown: &regrown}, nil
}

// prepareLevelFailure validates a transient outcome without saving or publishing
// a campaign result. Recovery still reconstructs the last acknowledged snapshot.
func (service *Service) prepareLevelFailure(ctx context.Context, transition campaign.Transition) (err error) {
	defer mon.Task()(&ctx)(&err)

	sequence := service.committed.Data(ctx).OperationSequence
	if sequence == math.MaxUint64 {
		return fmt.Errorf("%w: exhausted sequence", campaign.ErrConflict)
	}
	transition.CampaignID, transition.Sequence = string(service.id), sequence+1
	_, err = service.campaign.Prepare(ctx, service.committed, transition)
	return err
}

func (service *Service) stepLevel(ctx context.Context, input simulation.PlayerCommand) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.committed.Data(ctx).SealedEnding != "" {
		return fmt.Errorf("%w: sealed campaign", campaign.ErrBlocked)
	}
	view, err := service.world.LevelView(ctx)
	if err != nil {
		return err
	}
	if view.Exit.Exited {
		return service.policy.Transition(ctx, OpenPause, "")
	}
	previousService := service.world.ServiceView(ctx).Status
	_, state := service.world.Snapshot(ctx).Data(ctx)
	body := state.Player.Bounds
	command := simulation.ObjectCommand{Feces: simulation.FecesCommand{Limb: simulation.LimbCommand{Combat: simulation.CombatCommand{Player: input, Visible: simulation.Rect{X: body.X - 640, Y: body.Y - 360, Width: 1280, Height: 720}}}}}
	if service.world.Boss(ctx).Encounter != "" {
		if err = service.bindBossArena(ctx); err != nil {
			return err
		}
		err = service.bossArena.Step(ctx, command)
	} else {
		err = service.world.StepLevel(ctx, simulation.ServiceCommand{Objects: command})
	}
	if err != nil {
		return err
	}
	service.collectSoundEvents(ctx)
	if service.world.PlayerStatus().Dead {
		if err = service.prepareLevelFailure(ctx, campaign.Transition{GameplayDeath: true}); err != nil {
			return err
		}
		return service.policy.Transition(ctx, PlayerDefeated, "")
	}
	if failed := service.world.ServiceView(ctx); failed.Status == simulation.ServiceFailed && previousService != simulation.ServiceFailed {
		transition := campaign.Transition{ServiceFailure: &campaign.AttemptFailure{Deed: failed.Deed, Attempt: failed.Attempt}}
		if err = service.prepareLevelFailure(ctx, transition); err != nil {
			return err
		}
	}
	return service.collectLevel(ctx)
}

func (service *Service) collectLevel(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.world.Boss(ctx).Pending != nil {
		transition, transitionErr := service.levelTransition(ctx)
		if transitionErr != nil {
			return transitionErr
		}
		proposal, prepareErr := service.world.PrepareBoss(ctx, service.campaign, service.committed, transition)
		if prepareErr != nil {
			return prepareErr
		}
		return service.beginCommit(ctx, proposal, OperationID{Event: string(service.world.Boss(ctx).Encounter), Sequence: transition.Sequence}, ownerBoss, "boss victory", StateActive)
	}
	if err = service.queueLevelEvents(ctx); err != nil {
		return err
	}
	if err = service.openNextLevelScene(ctx); err != nil || service.policy.State() != StateActive {
		return err
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return err
	}
	view, err := service.world.LevelView(ctx)
	if err != nil {
		return err
	}
	for _, event := range view.Events {
		if event.Kind != content.TriggerInteractionCompleted {
			continue
		}
		for _, task := range document.Tasks {
			for _, binding := range task.Bindings {
				if binding.Role != content.RoleTerminal || binding.Object != event.Object {
					continue
				}
				if task.Kind == content.TaskClosing {
					met, checkErr := service.campaign.RequirementsMet(ctx, service.committed, task.Prerequisites)
					if checkErr != nil || !met {
						return checkErr
					}
					return service.prepareClosing(ctx, task)
				}
				return service.policy.Transition(ctx, OpenPause, "")
			}
		}
	}
	return service.levelExitCandidate(ctx)
}

func (service *Service) requestLevelService(ctx context.Context, action campaign.AttemptAction, id content.DeedID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.world == nil || service.pending != nil || (service.policy.State() != StateActive && service.policy.State() != StatePause) || service.committed.Data(ctx).SealedEnding != "" {
		return fmt.Errorf("%w: level request unavailable", InvalidAction)
	}
	if attempt, active := service.committed.ActiveAttempt(); action == campaign.AttemptAccept && active && attempt.Deed == id {
		return nil
	}
	receipt, err := service.world.RequestLevelService(ctx, action, id)
	if err != nil || receipt != nil {
		return err
	}
	return service.prepareLevelService(ctx)
}

func (service *Service) prepareLevelService(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	transition, err := service.levelTransition(ctx)
	if err != nil {
		return err
	}
	proposal, err := service.world.PrepareLevelService(ctx, transition)
	if err != nil {
		return err
	}
	return service.beginCommit(ctx, proposal, OperationID{Event: fmt.Sprintf("%s/%d/service", service.id, transition.Sequence), Sequence: transition.Sequence}, ownerService, "ticket", service.policy.State())
}

func (service *Service) prepareClosing(ctx context.Context, task content.TaskSpec) (err error) {
	defer mon.Task()(&ctx)(&err)

	transition, err := service.levelTransition(ctx)
	if err != nil {
		return err
	}
	if attempt, active := service.committed.ActiveAttempt(); active {
		if attempt.Deed != task.ID {
			return fmt.Errorf("%w: another active ticket", campaign.ErrBlocked)
		}
		var terminal content.ObjectID
		for _, binding := range task.Bindings {
			if binding.Role == content.RoleTerminal {
				terminal = binding.Object
			}
		}
		var hold int64
		for _, deed := range service.manifest.Deeds(ctx) {
			if deed.Deed.ID == task.ID {
				hold = deed.Deed.HoldMilliseconds
			}
		}
		transition.Certification = &campaign.CertificationCandidate{Completed: true, Event: campaign.Certification{Deed: task.ID, Attempt: attempt.Number, Evidence: string(task.Evidence), Trigger: string(task.ReceiptText), Terminal: terminal, HoldMilliseconds: hold}}
	} else {
		transition.Attempt = &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: task.ID}
	}
	proposal, err := service.campaign.Prepare(ctx, service.committed, transition)
	if err != nil {
		return err
	}
	return service.beginCommit(ctx, proposal, OperationID{Event: fmt.Sprintf("%s/%d/closing", service.id, transition.Sequence), Sequence: transition.Sequence}, ownerClosing, string(task.ID), service.policy.State())
}

func (service *Service) acknowledgeLevel(ctx context.Context, data ProgressResultData, ack simulation.ServiceAcknowledgment) (err error) {
	defer mon.Task()(&ctx)(&err)

	pending := service.pending
	input := pending.request.Data()
	switch pending.owner {
	case ownerService:
		if err = service.world.AcknowledgeLevelService(ctx, ack); err != nil {
			return err
		}
		if pending.evidenceProposal != "" {
			if err = service.world.AckEvidenceSaved(ctx, pending.evidenceAttempt, pending.evidenceProposal); err != nil {
				return err
			}
		}
	case ownerLevelProgress, ownerLevelExit:
		if err = service.world.AcknowledgeLevelProgress(ctx, ack); err != nil {
			return err
		}
	case ownerBoss:
		if err = service.world.AcknowledgeBoss(ctx, service.campaign, ack); err != nil {
			return err
		}
	case ownerClosing:
	default:
		return fmt.Errorf("%w: unknown level proposal owner", Internal)
	}
	before := service.committed.Data(ctx)
	service.committed, service.revision, service.digest = input.Proposal, data.Revision, data.PayloadDigest
	service.pending, service.failure, service.save = nil, "", SaveConfirmed
	service.events = []SemanticEvent{{Kind: "saved", Durable: true, Revision: data.Revision, Operation: input.Operation}}
	if pending.choice != "" && pending.choice != RetrySave {
		service.setNotice(NoticeAlreadySaved, pending.label, "Already saved: "+pending.label)
	}
	if service.policy.State() == StateError {
		if err = service.policy.Transition(ctx, RetryOperation, ""); err != nil {
			return err
		}
	}
	if err = service.policy.Transition(ctx, SaveSuccess, pending.destination); err != nil {
		return err
	}
	if pending.owner == ownerLevelExit {
		service.levels.departing = true
		if err = service.queueLevelEvents(ctx); err != nil {
			return err
		}
		if len(service.levels.queue) > 0 {
			return service.openNextLevelScene(ctx)
		}
		return service.installLevelDestination(ctx)
	}
	if pending.owner == ownerClosing {
		document, contentErr := service.world.LevelContent(ctx)
		if contentErr != nil {
			return contentErr
		}
		active := service.committed.Data(ctx).Active
		if active != "" && before.Active == "" {
			for _, task := range document.Tasks {
				if task.ID == active && task.Kind == content.TaskClosing {
					return service.prepareClosing(ctx, task)
				}
			}
		}
		for _, receipt := range service.committed.Data(ctx).Receipts {
			if slices.ContainsFunc(before.Receipts, func(old campaign.Receipt) bool { return old.Certification.Deed == receipt.Certification.Deed }) {
				continue
			}
			service.enqueueLevelEvents(ctx, document, []simulation.LevelEvent{{Kind: content.TriggerReceiptCommitted, Section: receiptSection(ctx, document, receipt.Certification.Deed), Receipt: receipt.Certification.Deed}})
		}
	}
	if err = service.queueLevelEvents(ctx); err != nil {
		return err
	}
	return service.openNextLevelScene(ctx)
}

func receiptSection(ctx context.Context, document content.LevelDocument, id content.DeedID) content.EncounterID {
	defer mon.Task()(&ctx)(nil)

	for _, task := range document.Tasks {
		if task.ID == id {
			return task.Section
		}
	}
	return ""
}

func (service *Service) installLevelDestination(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	service.levels.departing = false
	set, err := service.manifest.LevelData(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(set.Levels, func(document content.LevelDocument) bool {
		return document.Level.ID == service.committed.Data(ctx).Level
	}) {
		service.setNotice(NoticeNone, "", "The next level is not installed. Your exit is saved.")
		service.noticeKey = NoticeNextLevelUnavailable
		if service.policy.State() == StateActive {
			return service.policy.Transition(ctx, OpenPause, "")
		}
		return nil
	}
	world, err := service.newWorld(ctx, service.committed)
	if err != nil {
		return err
	}
	service.world = world
	service.resetLevelPlayback(ctx)
	if err = service.policy.BindWorld(ctx, world); err != nil {
		return err
	}
	return service.queueLevelEvents(ctx)
}
