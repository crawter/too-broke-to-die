// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestSettingsDraftRequiresExplicitApply(t *testing.T) {
	ctx := context.Background()
	ui, _ := interfaceFixture(t)
	ui.section, ui.settingsTab = "settings", 2
	view := frameView(t, session.FrameViewData{State: session.StatePause})
	screen, err := ui.Plan(ctx, view)
	if err != nil {
		t.Fatal(err)
	}
	for index, item := range screen.Items {
		if item.Target == "TXT-SET-TEXT-SIZE" {
			ui.SetFocus(screen, index)
			ui.Activate(screen)
			break
		}
	}
	if ui.draft.Interface.TextSize != 125 || ui.values.Interface.TextSize != 100 {
		t.Fatalf("draft leaked to live settings: %+v", ui.draft.Interface)
	}
	if _, ready := ui.TakeSettingsDraft(ctx); ready {
		t.Fatal("draft submitted without apply")
	}
	screen, err = ui.Plan(ctx, view)
	if err != nil {
		t.Fatal(err)
	}
	for index, item := range screen.Items {
		if item.Action == "ui_settings_apply" {
			ui.SetFocus(screen, index)
			ui.Activate(screen)
			break
		}
	}
	draft, ready := ui.TakeSettingsDraft(ctx)
	if !ready || draft.Interface.TextSize != 125 || draft.Validate(ctx) != nil {
		t.Fatalf("apply draft: %+v", draft)
	}
	if _, ready = ui.TakeSettingsDraft(ctx); ready {
		t.Fatal("apply emitted twice")
	}
	if err = ui.SetSettings(ctx, draft); err != nil || ui.values.Interface.TextSize != 125 {
		t.Fatalf("confirmed settings: %+v %v", ui.values.Interface, err)
	}
	ui.draft.Audio.Music = 95
	ui.changeSetting("TXT-SET-MUSIC")
	if ui.draft.Audio.Music != 0 || ui.draft.Validate(ctx) != nil {
		t.Fatal("volume step exceeded the allowed range")
	}
	invalid := draft.Clone(ctx)
	invalid.Interface.TextSize = 101
	if err = ui.SetSettings(ctx, invalid); err == nil || ui.values.Interface.TextSize != 125 {
		t.Fatal("invalid settings changed the confirmed view")
	}
}

func TestLiveSettingsMenuKeepsUnappliedAudioDraft(t *testing.T) {
	ctx := t.Context()
	ui, _ := interfaceFixture(t)
	ui.section, ui.settingsTab = "settings", 1
	view := frameView(t, session.FrameViewData{State: session.StatePause})
	activate := func(target string) {
		t.Helper()
		screen, err := ui.Plan(ctx, view)
		if err != nil {
			t.Fatal(err)
		}
		for index, item := range screen.Items {
			if item.Target == target && item.DisabledReason == "" && ui.SetFocus(screen, index) {
				ui.Activate(screen)
				return
			}
		}
		t.Fatalf("missing editable row %s", target)
	}
	activate("TXT-SET-MASTER")
	ui.settingsTab = 0 // Simulate a live display edit while the audio draft is retained.

	activate("TXT-SET-VSYNC")
	live, ready := ui.TakeLiveSettings(ctx)
	if !ready || live.Display.VSync || live.Validate(ctx) != nil {
		t.Fatalf("display change was not handed off immediately: %+v", live.Display)
	}
	ui.ConfirmSettings(settings.Defaults(ctx))

	if _, submitted := ui.TakeSettingsDraft(ctx); submitted || ui.values.Audio.Master != 80 || ui.draft.Audio.Master != 90 || !ui.settingsDirty {
		t.Fatal("immediate display change submitted or discarded the unapplied audio edit")
	}
	if _, ready = ui.TakeLiveSettings(ctx); ready {
		t.Fatal("the live edit was handed off twice")
	}
}

func TestMenuNavigationAcrossDevices(t *testing.T) {
	ctx := context.Background()
	ui, sampler := interfaceFixture(t)
	view := frameView(t, session.FrameViewData{State: session.StateTitle})
	measure := func(text string, size float64) float64 { return float64(utf8.RuneCountInString(text)) * size * .5 }
	screen, err := ui.Plan(ctx, view)
	if err != nil || !strings.Contains(strings.Join(screen.Lines, " "), "18+") {
		t.Fatalf("adult notice: %+v %v", screen, err)
	}
	sample := func(snapshot input.Snapshot, pointer input.Point) session.FrameInput {
		t.Helper()
		command, sampleErr := sampler.SampleSnapshot(ctx, input.Frame{}, snapshot)
		if sampleErr != nil {
			t.Fatal(sampleErr)
		}
		command, sampleErr = ui.Navigate(ctx, view, command, pointer, measure)
		if sampleErr != nil {
			t.Fatal(sampleErr)
		}
		return command.Data(ctx)
	}
	keyboard := input.Snapshot{Focused: true, Buttons: map[input.Control]bool{{Device: settings.Keyboard, Name: "Enter"}: true}}
	if len(sample(keyboard, input.Point{}).Selections) != 0 {
		t.Fatal("confirmed before release")
	}
	keyboard.Buttons = nil
	if len(sample(keyboard, input.Point{}).Selections) != 0 || !ui.adultSeen {
		t.Fatal("notice continuation was not handled locally")
	}
	controller := input.Snapshot{Focused: true, Connected: true, Buttons: map[input.Control]bool{{Device: settings.Controller, Name: "DPadDown"}: true}}
	sample(controller, input.Point{})
	screen, err = ui.Plan(ctx, view)
	if err != nil || screen.Focus != 1 || screen.Items[1].Action != "new_game" {
		t.Fatalf("controller focus: %+v %v", screen, err)
	}
	controller.Buttons = nil
	sample(controller, input.Point{})
	controller.Buttons = map[input.Control]bool{{Device: settings.Controller, Name: "A"}: true}
	sample(controller, input.Point{})
	controller.Buttons = nil
	selected := sample(controller, input.Point{})
	if len(selected.Selections) != 1 || selected.Selections[0].Action != "new_game" {
		t.Fatalf("controller selection: %+v", selected.Selections)
	}
	screen, err = ui.Plan(ctx, view)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ui.MenuLayout(ctx, screen, measure)
	if err != nil {
		t.Fatal(err)
	}
	var pointer input.Point
	for _, row := range rows {
		if row.ItemIndex == 2 {
			pointer = input.Point{X: row.X + 1, Y: row.Y + 1}
			break
		}
	}
	mouse := input.Snapshot{Focused: true, Connected: true, Pointer: pointer, Buttons: map[input.Control]bool{{Device: settings.Mouse, Name: "Left"}: true}}
	sample(mouse, pointer)
	mouse.Buttons = nil
	sample(mouse, pointer)
	if ui.section != "settings" {
		t.Fatal("mouse did not open settings")
	}
	screen, err = ui.Plan(ctx, view)
	if err != nil || len(screen.Items) < 7 {
		t.Fatalf("settings screen: %+v %v", screen, err)
	}
	ui.settingsTab = 4
	screen, err = ui.Plan(ctx, view)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range screen.Items {
		if strings.Contains(item.Label, "Interact / retrieve / replace (Keyboard): E") && item.Action == "ui_binding" && item.DisabledReason == "" {
			found = true
		}
	}
	if !found {
		t.Fatal("controls screen lacks an editable keyboard binding")
	}
}

func TestMenuViewportFollowsNavigation(t *testing.T) {
	for _, test := range []struct {
		name    string
		state   session.AppState
		section string
		tab     int
		scroll  bool
	}{
		{name: "title", state: session.StateTitle},
		{name: "pause", state: session.StatePause},
		{name: "display", state: session.StateTitle, section: "settings"},
		{name: "audio", state: session.StateTitle, section: "settings", tab: 1},
		{name: "interface", state: session.StateTitle, section: "settings", tab: 2},
		{name: "accessibility", state: session.StateTitle, section: "settings", tab: 3},
		{name: "controls", state: session.StatePause, section: "settings", tab: 4, scroll: true},
	} {
		for _, device := range []struct {
			name    string
			control input.Control
			wheel   float64
		}{
			{name: "keyboard", control: input.Control{Device: settings.Keyboard, Name: "Down"}},
			{name: "controller", control: input.Control{Device: settings.Controller, Name: "DPadDown"}},
			{name: "pointer", control: input.Control{Device: settings.Mouse, Name: "Left"}},
			{name: "mouse wheel", wheel: -1},
		} {
			t.Run(test.name+"/"+device.name, func(t *testing.T) {
				ctx := t.Context()
				ui, sampler := interfaceFixture(t)
				ui.adultSeen, ui.section, ui.settingsTab = true, test.section, test.tab
				values := settings.Defaults(ctx)
				values.Interface.TextSize = 150
				if err := ui.SetSettings(ctx, values); err != nil {
					t.Fatal(err)
				}
				view := frameView(t, session.FrameViewData{State: test.state})
				first, err := ui.Plan(ctx, view)
				if err != nil || len(first.Items) < 3 {
					t.Fatalf("menu unavailable: %+v, %v", first, err)
				}
				measure := measuredEnglish
				frame := input.Frame{View: (Camera{}).Viewport(1280, 720)}
				seen := make(map[int]bool)

				for index := range first.Items {
					screen, err := ui.Plan(ctx, view)
					if err != nil {
						t.Fatal(err)
					}
					rows, err := ui.MenuLayout(ctx, screen, measure)
					if err != nil {
						t.Fatal(err)
					}

					assertReadableRows(t, rows, 36)
					if screen.Focus != index || !slices.ContainsFunc(rows, func(row LayoutRow) bool { return row.Focused && row.ItemIndex == index }) {
						t.Fatalf("choice %d is not selected and visible: %+v", index, rows)
					}
					var pointer input.Point
					for _, row := range rows {
						if row.ItemIndex >= 0 {
							seen[row.ItemIndex] = true
						}
						if device.name == "pointer" && (row.ItemIndex == -4 || row.ItemIndex == (index+1)%len(screen.Items)) {
							pointer = input.Point{X: row.X + 1, Y: row.Y + 1}
						}
					}
					if index == 0 && (len(seen) < 3 || (test.scroll && len(seen) >= len(screen.Items))) {
						t.Fatalf("first window shows %d of %d choices", len(seen), len(screen.Items))
					}
					snapshot := input.Snapshot{Focused: true, Connected: true, Pointer: pointer, Wheel: device.wheel}
					if device.wheel == 0 {
						snapshot.Buttons = map[input.Control]bool{device.control: true}
					}
					samples := []input.Snapshot{snapshot, {Focused: true, Connected: true, Pointer: pointer}}
					for n, sample := range samples {
						command, err := sampler.SampleSnapshot(ctx, frame, sample)
						if err != nil {
							t.Fatal(err)
						}
						if n == 1 && device.name == "pointer" {
							// Release off the row to exercise targeting without entering it.
							pointer = input.Point{X: -1, Y: -1}
						}
						command, err = ui.Navigate(ctx, view, command, pointer, measure)
						if err != nil || len(command.Data(ctx).Selections) != 0 {
							t.Fatalf("moving focus activated a choice: %v", err)
						}
					}
				}

				if len(seen) != len(first.Items) || ui.focus != 0 {
					t.Fatalf("navigation did not expose and wrap all %d choices: %v", len(first.Items), seen)
				}
			})
		}
	}
}

func TestSavingRetainsMenuFocusAndBlocksInput(t *testing.T) {
	ctx := t.Context()
	ui, _ := interfaceFixture(t)
	ui.adultSeen = true
	title := frameView(t, session.FrameViewData{State: session.StateTitle})
	before, err := ui.Plan(ctx, title)
	if err != nil {
		t.Fatal(err)
	}
	ui.MoveFocus(before, 1)
	if selection, ok := ui.Activate(before); !ok || selection.Action != "new_game" {
		t.Fatalf("could not start from New Game: %+v", selection)
	}
	before, err = ui.Plan(ctx, title)
	if err != nil {
		t.Fatal(err)
	}
	saving := frameView(t, session.FrameViewData{State: session.StateSaving, Save: session.SavePending})
	measure := func(text string, size float64) float64 { return float64(utf8.RuneCountInString(text)) * size / 2 }

	screen, err := ui.Plan(ctx, saving)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ui.MenuLayout(ctx, screen, measure)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(screen.Items, before.Items) || !slices.Equal(screen.Lines, before.Lines) || screen.Focus != 1 {
		t.Fatalf("save replaced the menu or focus: %+v", screen)
	}
	var pointer input.Point
	for _, row := range rows {
		if row.ItemIndex == 1 && row.Focused {
			pointer = input.Point{X: row.X + 1, Y: row.Y + 1}
		}
	}
	if pointer == (input.Point{}) || !slices.ContainsFunc(rows, func(row LayoutRow) bool {
		return row.Text == "Saving…" && row.TextSize > 0 && row.TextSize < 24 && row.X > 1000 && row.Y > 650 && row.X+row.Width <= 1280 && row.Y+row.TextSize <= 720
	}) {
		t.Fatalf("save did not show the focused item and a small corner notice: %+v", rows)
	}
	for _, action := range []settings.Action{settings.MenuDown, settings.MenuSelect, settings.MenuConfirm, settings.MenuBack} {
		for _, kind := range []session.EdgeKind{session.Pressed, session.Released} {
			command, err := session.NewFrameCommand(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: action, Kind: kind}}})
			if err != nil {
				t.Fatal(err)
			}
			command, err = ui.Navigate(ctx, saving, command, pointer, measure)
			if err != nil || len(command.Data(ctx).Selections) != 0 || ui.focus != 1 {
				t.Fatalf("save allowed %s input: %v", action, err)
			}
		}
	}
	if _, ok := ui.Activate(screen); ok {
		t.Fatal("inactive screen activated New Game")
	}
}

func TestMenuLayoutKeepsWarningAndFocusedChoiceInsideSafeArea(t *testing.T) {
	ctx := context.Background()
	ui, _ := interfaceFixture(t)
	measure := func(text string, size float64) float64 { return float64(utf8.RuneCountInString(text)) * size * .55 }
	for _, size := range []int{100, 125, 150} {
		values := settings.Defaults(ctx)
		values.Interface.TextSize = size
		if err := ui.SetSettings(ctx, values); err != nil {
			t.Fatal(err)
		}
		screen := Screen{Warning: "Warning: marked hazard ahead", Lines: []string{strings.Repeat("Saved recovery information. ", 30)}, Items: []Item{{Label: strings.Repeat("Load an earlier save. ", 30), Action: "choose_older"}}, Focus: 0}
		for page := 0; page < 10; page++ {
			ui.detailPage = page
			rows, err := ui.MenuLayout(ctx, screen, measure)
			if err != nil {
				t.Fatal(err)
			}
			warning, focus := false, false
			for _, row := range rows {
				if row.X < 24 || row.X+row.Width > 1256 || row.Y < 24 || row.Y+24*float64(size)/100*1.2 > 696 {
					t.Fatalf("size %d page %d out of bounds: %+v", size, page, row)
				}
				warning = warning || strings.Contains(row.Text, "Warning")
				focus = focus || (row.Focused && row.ItemIndex == 0)
			}
			if !warning || !focus {
				t.Fatalf("size %d page %d hid warning or focus", size, page)
			}
		}
	}
}
