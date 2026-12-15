// Copyright (C) 2026 crawter
// All rights reserved.

// Package session defines adapter-independent frame and storage contracts.
package session

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

// Service owns one level session and its transient world. One frame loop calls
// it serially; the caller owns the asynchronous store's worker and lifecycle.
type Service struct {
	campaign *campaign.Campaign

	manifest *content.Campaign

	store ProgressStore

	policy *FramePolicy

	world *simulation.World

	bossWorld *simulation.World

	bossArena *simulation.BossArena

	worldGeneration uint64

	committed campaign.Snapshot

	id CampaignID

	revision uint64

	digest string

	serial uint64

	pending *pendingProgress

	save SaveIndicator

	failure ErrorCode

	candidates []RecoveryCandidate

	bothRevisionsInvalid bool

	restorationReady bool

	confirmation string

	confirmationTarget string

	closePending bool

	titleInspected bool

	titleUnavailable bool

	blocked string

	notice      string
	noticeKey   NoticeKey
	noticeKind  NoticeKind
	noticeEvent string

	exit bool

	levels *levelSession

	events []SemanticEvent
}

type pendingProgress struct {
	request ProgressRequest

	active ProgressRequest

	inFlight bool

	resolving bool

	discarding bool

	choice RecoveryChoice

	destination AppState

	owner progressOwner

	label string

	digest string

	evidenceAttempt campaign.Attempt

	evidenceProposal simulation.EvidenceProposalID

	elapsed time.Duration
}

func (service *Service) nextID(ctx context.Context) (_ RequestID, err error) {
	defer mon.Task()(&ctx)(&err)
	if service.serial == math.MaxUint64 {
		return "", fmt.Errorf("%w: request sequence exhausted", Internal)
	}
	service.serial++
	return RequestID(fmt.Sprintf("session-%d", service.serial)), nil
}

func (service *Service) setNotice(kind NoticeKind, event, text string) {
	service.notice, service.noticeKind, service.noticeEvent = text, kind, event
	service.noticeKey = NoticeNoMessage
	switch kind {
	case NoticeDiscarded:
		service.noticeKey = NoticeEventDiscarded
	case NoticeAlreadySaved:
		service.noticeKey = NoticeEventAlreadySaved
	case NoticeNone:
	}
}

// HandleFrame polls storage before applying focus and menu changes, then steps
// at most the policy's permitted tick budget. Required saves remain private
// until storage acknowledges their exact snapshot.
func (service *Service) HandleFrame(ctx context.Context, command FrameCommand) (_ FrameView, err error) {
	defer mon.Task()(&ctx)(&err)
	if service == nil {
		return FrameView{}, fmt.Errorf("%w: nil session", InvalidAction)
	}
	service.setNotice(NoticeNone, "", "")
	service.events = nil
	if service.policy.State() == StateTitle && !service.titleInspected && service.pending == nil && len(command.Data(ctx).Selections) == 0 {
		service.titleInspected = true
		if err = service.startLoad(ctx, InspectActive, "", 0); err != nil {
			return FrameView{}, err
		}
		if !service.pending.inFlight {
			service.clearTitleLookup()
		}
	}
	if service.pending != nil && service.pending.inFlight {
		elapsed := command.Data(ctx).Elapsed
		if elapsed > 0 && service.pending.elapsed < 5*time.Second {
			service.pending.elapsed = min(5*time.Second, service.pending.elapsed+min(elapsed, 5*time.Second))
		}
		if err = service.poll(ctx); err != nil {
			return FrameView{}, err
		}
		if service.pending != nil && service.pending.label == string(InspectActive) && !service.pending.inFlight {
			service.clearTitleLookup()
		}
	}
	if len(command.Data(ctx).Selections) > 1 {
		return FrameView{}, fmt.Errorf("%w: one menu selection per frame", InvalidAction)
	}
	if service.confirmation != "" {
		input := command.Data(ctx)
		input.Selections = slices.DeleteFunc(input.Selections, func(selection MenuSelection) bool { return selection.Action == "resume" })
		input.Edges = slices.DeleteFunc(input.Edges, func(edge ActionEdge) bool {
			return edge.Kind == Pressed && (edge.Action == settings.Pause || edge.Action == settings.Ledger)
		})
		command, err = NewFrameCommand(ctx, input)
		if err != nil {
			return FrameView{}, err
		}
	}
	beforeState := service.policy.State()
	confirmHeld := service.policy.input.held[settings.MenuConfirm]
	decision, err := service.policy.BeginFrame(ctx, command)
	if err != nil {
		return FrameView{}, err
	}
	if decision.CloseRequested && service.pending != nil {
		service.closePending = true
	}
	if service.closePending && service.pending == nil {
		decision.CloseRequested = true
		service.closePending = false
	}
	if decision.CloseRequested && service.pending == nil {
		switch service.policy.State() {
		case StateActive, StateScene:
			if err = service.policy.Transition(ctx, OpenPause, ""); err != nil {
				return FrameView{}, err
			}
			service.confirmationTarget = service.confirmation
			service.confirmation = "quit_to_title"
		case StatePause, StateDead:
			if service.confirmation != "quit_to_title" {
				service.confirmationTarget = service.confirmation
			}
			service.confirmation = "quit_to_title"
		}
	}
	if !decision.Interrupted {
		for _, selection := range decision.Selections {
			if selection.Action == "resume" {
				continue
			}
			if err = service.selectAction(ctx, selection); err != nil {
				service.policy.game.Interrupt()
				service.policy.scene.Freeze()
				return FrameView{}, err
			}
		}
	}
	if service.policy.State() == StateActive || service.policy.State() == StateScene || service.policy.State() == StateTitle {
		service.restorationReady = false
	}
	if !decision.Interrupted && beforeState == StateScene && decision.State == StateScene && len(decision.Selections) == 0 {
		if err = service.levelSceneInput(ctx, command.Data(ctx), confirmHeld); err != nil {
			service.policy.scene.Freeze()
			return FrameView{}, err
		}
	} else if beforeState == StateScene && decision.State != StateScene {
		service.levels.pressed = false
	}
	if service.confirmation != "" && service.policy.State() == StateScene {
		service.policy.scene.Freeze()
	}
	if service.policy.State() == StateActive {
		if err = service.openNextLevelScene(ctx); err != nil {
			return FrameView{}, err
		}
	}
	var stepErr error
	for {
		kind, input, ok := service.policy.NextTick(ctx)
		if !ok {
			break
		}
		if kind != GameplayTick {
			continue
		}
		if err = service.step(ctx, input); err != nil {
			service.policy.game.Interrupt()
			if service.blocked == "" {
				service.blocked = "unsubmitted simulation event"
			}
			if transitionErr := service.policy.Transition(ctx, BeginSave, ""); transitionErr != nil {
				return FrameView{}, fmt.Errorf("step: %w; suspend: %v", err, transitionErr)
			}
			service.fail(ctx, Internal)
			stepErr = err
			break
		}
	}
	if beforeState != StateTitle && service.policy.State() == StateTitle {
		service.titleInspected = false
	}
	view, err := service.view(ctx)
	if err != nil {
		return FrameView{}, err
	}
	return view, stepErr
}

func (service *Service) bindBossArena(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	// Section travel can replace the world's contents without changing its pointer.
	hasBoss := service.world != nil && service.world.Boss(ctx).Encounter != ""
	if service.world == service.bossWorld && hasBoss == (service.bossArena != nil) {
		return nil
	}
	var arena *simulation.BossArena
	if service.world != nil && service.world.Boss(ctx).Encounter != "" {
		arena, err = simulation.NewBossArena(ctx, service.world)
		if err != nil {
			return fmt.Errorf("boss arena: %w", err)
		}
	}
	if service.worldGeneration == math.MaxUint64 {
		return fmt.Errorf("%w: world generation exhausted", Internal)
	}
	service.bossWorld, service.bossArena = service.world, arena
	service.worldGeneration++
	return nil
}

func (service *Service) step(ctx context.Context, input simulation.PlayerCommand) (err error) {
	defer mon.Task()(&ctx)(&err)
	if service.world == nil {
		return fmt.Errorf("%w: no restored world", Internal)
	}
	return service.stepLevel(ctx, input)
}

func (service *Service) view(ctx context.Context) (_ FrameView, err error) {
	defer mon.Task()(&ctx)(&err)
	return service.levelFrameView(ctx)
}
