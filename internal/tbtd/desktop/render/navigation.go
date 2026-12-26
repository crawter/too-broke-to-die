// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

type menuNavigation struct {
	pauseRight bool
	pointer    input.Point
	pointerKey string

	choices  map[string]menuPosition
	shortcut bool
	binding  int // One-based draft slot, zero outside capture.
	prompt   string
}

type menuPosition struct {
	item  Item
	first int
	page  int
}

func (screen Screen) pauseMenu() bool {
	return screen.state == session.StatePause && screen.section == "" && !screen.confirmation
}

func (screen Screen) rootMenu() bool {
	return screen.titleMenu() || screen.pauseMenu()
}

func backItem() Item {
	return Item{Label: "Back", Action: "ui_back"}
}

// Match by intent rather than index: profile inspection and job availability
// may change the list while its child screen is open.
func (ui *Interface) positionKey(screen Screen) string {
	switch {
	case screen.contentOnly:
		return "notice"
	case screen.section == "settings" && ui.settingsTab == -1:
		return "categories"
	case screen.section != "":
		return screen.section
	default:
		return string(screen.state)
	}
}

func (ui *Interface) remember(screen Screen) {
	if ui.navigation.choices == nil {
		ui.navigation.choices = make(map[string]menuPosition)
	}
	ui.navigation.choices[ui.positionKey(screen)] = menuPosition{screen.Items[ui.focus], ui.menuStart, ui.detailPage}
}

func (ui *Interface) restoreChoice(screen Screen) {
	if screen.state == session.StateLedger || screen.confirmation || ui.navigation.binding != 0 {
		return
	}
	key := ui.positionKey(screen)
	pos, ok := ui.navigation.choices[key]
	if !ok {
		return
	}
	delete(ui.navigation.choices, key)
	for i, item := range screen.Items {
		if item.Action == pos.item.Action && item.Target == pos.item.Target {
			ui.focus, ui.menuStart, ui.detailPage = i, min(i, pos.first), pos.page
			return
		}
	}
}

func (ui *Interface) titleChoices(ctx context.Context, screen *Screen, data session.FrameViewData) error {
	screen.Lines = []string{"The Last Receipt"}
	switch {
	case data.TitleLoading:
		screen.identity = "checking"
		screen.Items = []Item{{Label: "Checking save…", Action: "continue", DisabledReason: "Please wait"}}
	case data.TitleUnavailable:
		screen.identity = "unavailable"
		screen.Lines = append(screen.Lines, "Save information is unavailable.")
		screen.Items = []Item{{Label: "Recover Save", Action: "continue"}}
	default:
		if data.TitleEmpty {
			screen.identity = "empty-profile"
		} else {
			if err := ui.savedSummary(ctx, screen, data.Progress); err != nil {
				return err
			}
			screen.Items = append(screen.Items, Item{Label: "Continue", Action: "continue"})
		}
		screen.Items = append(screen.Items, Item{Label: "New Game", Action: "new_game"})
	}
	screen.Items = append(screen.Items, Item{Label: "Settings", Action: "ui_settings", Target: "0"}, Item{Label: "Quit", Action: "exit_game"})
	return nil
}

func (ui *Interface) journal(ctx context.Context, screen *Screen, data session.FrameViewData) error {
	screen.Lines = []string{"Journal"}
	if err := ui.savedSummary(ctx, screen, data.Progress); err != nil {
		return err
	}
	for _, action := range data.Menu {
		if action.Action == session.RereadObservation && slices.ContainsFunc(data.Progress.Observations, func(saved campaign.ObservationRecord) bool { return string(saved.ID) == action.Target }) {
			continue // The evidence index exposes only published rereads.
		}
		item, err := ui.levelAction(ctx, action)
		if err != nil {
			return err
		}
		screen.Items = append(screen.Items, item)
	}
	screen.Items = append(screen.Items,
		Item{Label: "Tickets and Receipts", Action: "open_ledger"},
		Item{Label: "Recorded Evidence", Action: "ui_evidence"}, backItem())
	return nil
}

func (ui *Interface) leaveSettings() {
	if ui.settingsTab == -1 || ui.navigation.shortcut {
		ui.section = ""
		ui.navigation.shortcut = false
	}
	ui.settingsTab = -1
}

func (ui *Interface) back(screen Screen) {
	switch ui.section {
	case "changes", "reset":
		ui.section = "settings"
	case "settings":
		if ui.settingsDirty && ui.settingsTab >= 0 {
			ui.remember(screen)
			ui.section = "changes"
		} else {
			ui.leaveSettings()
		}
	case "content", "evidence":
		ui.section, ui.returnSection = ui.returnSection, ""
	default:
		ui.section = ""
	}
}

func withoutShortcuts(edges []session.ActionEdge) []session.ActionEdge {
	return slices.DeleteFunc(edges, func(edge session.ActionEdge) bool {
		return edge.Kind == session.Pressed && (edge.Action == settings.Pause || edge.Action == settings.Ledger)
	})
}

func (ui *Interface) captureBinding(ctx context.Context, frame session.FrameInput) {
	for _, edge := range frame.Edges {
		if edge.Action == settings.MenuBack && edge.Kind == session.Pressed {
			ui.navigation.binding = 0
			return
		}
	}
	key := ui.sampler.BindingPress()
	if key.Name == "" {
		return
	}
	i := ui.navigation.binding - 1
	slot := ui.draft.Bindings[i]
	if (slot.Device == settings.Controller) != (key.Device == settings.Controller) {
		ui.navigation.prompt = "Use the same device type. Escape cancels."
		return
	}
	draft := ui.draft.Clone(ctx)
	draft.Bindings[i].Device, draft.Bindings[i].Control = key.Device, key.Name
	if draft.Validate(ctx) != nil || (key.Device == settings.Mouse && key.Name == "Wheel" && slot.Action != settings.SelectPayload) {
		ui.navigation.prompt = "Control in use or unavailable. Try another."
		return
	}
	ui.draft, ui.liveSettingsDirty = draft, true
	ui.navigation.binding = 0
}
