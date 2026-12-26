// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const levelInterfaceKeys = `
TXT-ACTION-ENTER TXT-ACTION-ACCEPT TXT-ACTION-CERTIFY TXT-ACTION-RESET TXT-ACTION-ABANDON TXT-ACTION-PAUSE TXT-ACTION-RECORD
TXT-SET-UNAVAILABLE TXT-SET-UNCHANGED TXT-SET-MODE TXT-SET-WINDOWED-RECOVERY TXT-SET-CYCLE-BINDING
TXT-MENU-EVIDENCE TXT-MENU-REREAD TXT-MENU-SKIP-SCENE TXT-ACTION-RECOVER
TXT-NOTICE-ATTEMPT-RESET TXT-NOTICE-LIVE-RESET TXT-NOTICE-NEXT-UNAVAILABLE TXT-NOTICE-DISCARDED TXT-NOTICE-ALREADY-SAVED
`

func (ui *Interface) levelAction(ctx context.Context, action session.MenuItem) (_ Item, err error) {
	defer mon.Task()(&ctx)(&err)

	var id string
	switch action.Action {
	case session.EnterLevelSection:
		id = "TXT-ACTION-ENTER"
	case session.RecordObservation:
		id = "TXT-ACTION-RECORD"
	case session.RecoverLimbs:
		id = "TXT-ACTION-RECOVER"
	case session.RecoveryReset:
		label, textErr := ui.text(ctx, string(action.ID), nil)
		if textErr != nil {
			return Item{}, textErr
		}
		return Item{Label: label, Action: action.Action, Target: action.Target, DisabledReason: action.DisabledReason}, nil
	case session.RereadObservation:
		label, textErr := ui.text(ctx, "TXT-MENU-REREAD", nil)
		if textErr != nil {
			return Item{}, textErr
		}
		return Item{Label: label + " — " + action.Label, Action: action.Action, Target: action.Target, DisabledReason: action.DisabledReason}, nil
	case "accept_request":
		id = "TXT-ACTION-ACCEPT"
	case session.CertifyRequest:
		id = "TXT-ACTION-CERTIFY"
	case "reset_request":
		id = "TXT-ACTION-RESET"
	case "abandon_request":
		id = "TXT-ACTION-ABANDON"
	default:
		return Item{}, content.ErrInvalid.New("unsupported level control %s", action.Action)
	}
	values := map[string]string{"target": action.Label}
	if action.Action == session.RecoverLimbs {
		values = nil
	}
	label, err := ui.text(ctx, id, values)
	if err != nil {
		return Item{}, err
	}
	return Item{Label: label, Action: action.Action, Target: action.Target, DisabledReason: action.DisabledReason}, nil
}

func (ui *Interface) levelActionHint(ctx context.Context, data session.FrameViewData) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	if len(data.Menu) == 0 {
		return "", nil
	}
	item, err := ui.levelAction(ctx, data.Menu[0])
	if err != nil {
		return "", err
	}
	prompt, err := ui.Prompt(ctx, "TXT-ACTION-PAUSE", map[string]settings.Action{"pause": settings.Pause})
	if err != nil {
		return "", err
	}
	return prompt + " " + item.Label, nil
}

func (ui *Interface) trackedTicket(data session.FrameViewData) content.DeedID {
	if ui.tracked != "" {
		return ui.tracked
	}
	return data.Tracked
}

func (ui *Interface) trackedObjective(ctx context.Context, data session.FrameViewData) (_ string, _ string, err error) {
	defer mon.Task()(&ctx)(&err)

	id := ui.trackedTicket(data)
	for _, document := range ui.levels.Levels {
		for _, task := range document.Tasks {
			if task.ID != id {
				continue
			}
			title, textErr := ui.text(ctx, string(task.Title), nil)
			if textErr != nil {
				return "", "", textErr
			}
			objective := content.PresentationID(task.Objective)
			if task.ID == data.Tracked && data.Player.ObjectiveKey != "" {
				objective = content.PresentationID(data.Player.ObjectiveKey)
			}
			for _, receipt := range data.Progress.Receipts {
				if receipt.Deed == task.ID {
					objective = "TXT-EVD-EXISTING"
				}
			}
			text, textErr := ui.text(ctx, string(objective), nil)
			return title, text, textErr
		}
	}
	if id != "" {
		return "", "", content.ErrInvalid.New("unknown tracked ticket %s", id)
	}
	return "", "", nil
}

type ledgerEntry struct {
	place     string
	objective string
	receipt   string
}

func (ui *Interface) ledger(ctx context.Context, screen *Screen, data session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	heading, err := ui.text(ctx, "TXT-LED-SERVICES", nil)
	if err != nil {
		return err
	}
	screen.Lines = append(screen.Lines, heading)
	for _, document := range ui.levels.Levels {
		name, textErr := ui.text(ctx, string(document.Level.Name), nil)
		if textErr != nil {
			return textErr
		}

		for _, task := range document.Tasks {
			if task.Kind == content.TaskClosing {
				continue
			}
			title, titleErr := ui.text(ctx, string(task.Title), nil)
			if titleErr != nil {
				return titleErr
			}
			ticket := ledgerEntry{place: name, objective: "Select to track this ticket."}
			for _, receipt := range data.Progress.Receipts {
				if receipt.Deed == task.ID {
					ticket.receipt = receipt.Text
				}
			}
			screen.tickets = append(screen.tickets, ticket)
			row := title
			for _, ticket := range data.Tickets {
				if ticket.Deed != task.ID {
					continue
				}
				status, statusErr := ui.text(ctx, string(ticket.StateKey), nil)
				if statusErr != nil {
					return statusErr
				}
				row += " — " + status
			}
			screen.Items = append(screen.Items, Item{Label: row, Action: "ui_track", Target: string(task.ID)})
		}
	}
	title, objective, err := ui.trackedObjective(ctx, data)
	if err != nil {
		return err
	}
	if title != "" {
		text, textErr := ui.text(ctx, "TXT-HUD-OBJECTIVE", map[string]string{"service": title, "action": objective})
		if textErr != nil {
			return textErr
		}
		for i, item := range screen.Items {
			if item.Target == string(ui.trackedTicket(data)) {
				screen.tickets[i].objective = text
				break
			}
		}
	}
	for _, receipt := range data.Progress.Receipts {
		if strings.TrimSpace(receipt.Text) == "" {
			return content.ErrInvalid.New("missing receipt text for %s", receipt.Deed)
		}
		// Keep the full receipt transcript available to readers of Screen.Lines.
		screen.Lines = append(screen.Lines, receipt.Text)
	}
	screen.Items = append(screen.Items, Item{Label: "Back", Action: "close_ledger"})
	return nil
}
