// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

func (service *Service) requestService(ctx context.Context, action campaign.AttemptAction, deed content.DeedID) (err error) {
	defer mon.Task()(&ctx)(&err)
	return service.requestLevelService(ctx, action, deed)
}

func (service *Service) selectAction(ctx context.Context, selection MenuSelection) (err error) {
	defer mon.Task()(&ctx)(&err)
	state := service.policy.State()
	if service.confirmation != "" {
		switch selection.Action {
		case "cancel":
			service.confirmation, service.confirmationTarget = "", ""
			return nil
		case "confirm":
			return service.confirmAction(ctx)
		default:
			return fmt.Errorf("%w: confirmation required", InvalidAction)
		}
	}
	if state == StateSaving || state == StateRestoring || (state == StateTitle && service.pending != nil && selection.Action != "exit_game") {
		return nil
	}
	if handled, actionErr := service.selectLevelAction(ctx, selection); handled {
		return actionErr
	}
	switch selection.Action {
	case "exit_game":
		if state != StateTitle {
			return fmt.Errorf("%w: exit from title", InvalidAction)
		}
		service.exit = true
		return nil
	case "open_ledger":
		return service.policy.Transition(ctx, OpenLedger, "")
	case "close_ledger":
		return service.policy.Transition(ctx, CloseLedger, "")
	case "continue":
		if err = service.policy.Transition(ctx, ContinueGame, ""); err != nil {
			return err
		}
		return service.startLoad(ctx, LoadActive, "", 0)
	case "new_game":
		if state == StateError {
			if !service.recoveryLoadFailed() {
				return fmt.Errorf("%w: unresolved operation", InvalidAction)
			}
			service.confirmation, service.confirmationTarget = "new_game", "unknown_campaign"
			return nil
		}
		if state != StateTitle && state != StateEnd {
			return fmt.Errorf("%w: new game", InvalidAction)
		}
		if state == StateTitle && service.id == "" {
			return service.lookupNewGame(ctx)
		}
		service.confirmation = "new_game"
		return nil
	case "return_checkpoint":
		if state != StatePause {
			return fmt.Errorf("%w: checkpoint return", InvalidAction)
		}
		service.confirmation = "return_checkpoint"
		return nil
	case "quit_to_title":
		if state != StatePause && state != StateDead && state != StateEnd {
			return fmt.Errorf("%w: quit", InvalidAction)
		}
		service.confirmation = "quit_to_title"
		return nil
	case "accept_request":
		return service.requestService(ctx, campaign.AttemptAccept, content.DeedID(selection.Target))
	case "reset_request", "abandon_request":
		if (state != StateActive && state != StatePause) || service.world == nil {
			return fmt.Errorf("%w: request change", InvalidAction)
		}
		if state == StateActive {
			if err = service.policy.Transition(ctx, OpenPause, ""); err != nil {
				return err
			}
		}
		service.confirmation, service.confirmationTarget = string(selection.Action), selection.Target
		return nil
	case "retry_death":
		return service.restore(ctx, RetryDeath)
	case "retry_save":
		return service.recoverCommit(ctx, RetrySave)
	case "reload_saved", "exit_unsaved":
		if state != StateError || (service.blocked == "" && (service.pending == nil || service.pending.request.Data().Kind != CommitProgress)) {
			return fmt.Errorf("%w: no failed write", InvalidAction)
		}
		service.confirmation = string(selection.Action)
		return nil
	case "choose_older":
		return service.selectOlder(ctx, selection.Target)
	case "exit":
		if state != StateError || service.blocked != "" || (service.pending != nil && service.pending.request.Data().Kind == CommitProgress) {
			return fmt.Errorf("%w: exit", InvalidAction)
		}
		service.exit = true
		return nil
	case "scene_advance":
		return service.advanceLevelScene(ctx, levelSceneAdvance)
	default:
		return fmt.Errorf("%w: menu action %s", InvalidAction, selection.Action)
	}
}

func (service *Service) createCampaign(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = service.policy.Transition(ctx, NewGame, ""); err != nil {
		return err
	}
	return service.startLoad(ctx, CreateCampaign, createPlaceholder, 0)
}

func (service *Service) confirmAction(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	action, target := service.confirmation, service.confirmationTarget
	service.confirmation, service.confirmationTarget = "", ""
	switch action {
	case "new_game":
		if service.policy.State() == StateError {
			if target != "unknown_campaign" || !service.recoveryLoadFailed() {
				return fmt.Errorf("%w: unresolved operation", InvalidAction)
			}
			if err = service.policy.Transition(ctx, ExitWithoutSave, ""); err != nil {
				return err
			}
		} else if (service.policy.State() != StateTitle && service.policy.State() != StateEnd) || service.pending != nil || service.id == "" {
			return fmt.Errorf("%w: campaign metadata unavailable", InvalidAction)
		}
		return service.createCampaign(ctx)
	case "reset_request":
		return service.requestService(ctx, campaign.AttemptReset, content.DeedID(target))
	case "abandon_request":
		return service.requestService(ctx, campaign.AttemptAbandon, content.DeedID(target))
	case "return_checkpoint":
		service.setNotice(NoticeNone, "", "Uncertified attempt work resets; saved receipts and checkpoints remain.")
		service.noticeKey = NoticeAttemptWorkReset
		return service.restore(ctx, ReturnCheckpoint)
	case "quit_to_title":
		service.setNotice(NoticeNone, "", "Live position and uncertified work reset; saved receipts and checkpoints remain.")
		service.noticeKey = NoticeLiveWorkReset
		service.resetLevelPlayback(ctx)
		return service.policy.Transition(ctx, ReturnTitle, "")
	case "reload_saved", "exit_unsaved":
		if service.blocked != "" {
			service.setNotice(NoticeDiscarded, service.blocked, "Discarded: "+service.blocked)
			service.blocked, service.failure, service.save = "", "", SaveNone
			if action == "reload_saved" {
				return service.restore(ctx, ReloadProgress)
			}
			service.exit = true
			return service.policy.Transition(ctx, ExitWithoutSave, "")
		}
		if action == "reload_saved" {
			return service.recoverCommit(ctx, ReloadSaved)
		}
		return service.recoverCommit(ctx, ExitUnsaved)
	default:
		return fmt.Errorf("%w: confirmation", InvalidAction)
	}
}
