// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func openJournal(t *testing.T, ui *Interface, view session.FrameView) {
	t.Helper()
	screen, err := ui.Plan(t.Context(), view)
	if err != nil || len(screen.Items) != 5 || screen.Items[1].Action != "ui_journal" || !ui.SetFocus(screen, 1) {
		t.Fatalf("journal unreachable: %+v %v", screen, err)
	}
	if _, sent := ui.Activate(screen); sent || ui.section != "journal" {
		t.Fatal("opening the journal must stay in pause")
	}
}

func TestMenuFirstChoiceAndBack(t *testing.T) {
	ui, _ := interfaceFixture(t)
	ui.adultSeen = true
	ctx := t.Context()
	for _, test := range []struct {
		data session.FrameViewData
		want []string
	}{
		{session.FrameViewData{State: session.StateTitle, TitleEmpty: true}, []string{"New Game", "Settings", "Quit"}},
		{session.FrameViewData{State: session.StateTitle}, []string{"Continue", "New Game", "Settings", "Quit"}},
		{session.FrameViewData{State: session.StateTitle, TitleUnavailable: true}, []string{"Recover Save", "Settings", "Quit"}},
		{session.FrameViewData{State: session.StatePause}, []string{"Resume", "Journal", "Settings", "Restart Checkpoint", "Main Menu"}},
	} {
		view := frameView(t, test.data)
		screen, err := ui.Plan(ctx, view)
		if err != nil || screen.Focus != 0 || len(screen.Items) != len(test.want) {
			t.Fatalf("unexpected root choices %+v: %v", screen, err)
		}
		for _, size := range []int{100, 125, 150} {
			ui.values.Interface.TextSize = size
			rows, err := ui.MenuLayout(ctx, screen, measuredEnglish)
			if err != nil {
				t.Fatal(err)
			}
			for i, label := range test.want {
				if screen.Items[i].Label != label || !slices.ContainsFunc(rows, func(row LayoutRow) bool { return row.ItemIndex == i }) {
					t.Fatalf("%d%%: missing %s", size, label)
				}
			}
			if slices.ContainsFunc(rows, func(row LayoutRow) bool { return row.ItemIndex < -1 }) {
				t.Fatal("root menu requires paging")
			}
		}
	}
	pause := frameView(t, session.FrameViewData{State: session.StatePause})
	openJournal(t, ui, pause)
	for i := range 2 {
		command, err := session.NewFrameCommand(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Pause, Kind: session.Pressed}, {Action: settings.MenuBack, Kind: session.Pressed}}})
		if err != nil {
			t.Fatal(err)
		}
		command, err = ui.Navigate(ctx, pause, command, input.Point{}, measuredEnglish)
		if err != nil {
			t.Fatal(err)
		}
		result := command.Data(ctx)
		if len(result.Edges) != 1 || len(result.Selections) != i || (i == 1 && result.Selections[0].Action != "resume") {
			t.Fatalf("Back crossed more than one boundary: %+v", result)
		}
		screen, err := ui.Plan(ctx, pause)
		if err != nil || screen.Focus != 1 {
			t.Fatalf("lost journal focus: %+v %v", screen, err)
		}
	}
}

func TestMenuSettingsReturnAndCapture(t *testing.T) {
	ctx := t.Context()
	ui, sampler := interfaceFixture(t)
	ui.adultSeen = true
	view := frameView(t, session.FrameViewData{State: session.StateTitle, TitleEmpty: true})
	plan := func() Screen {
		t.Helper()
		screen, err := ui.Plan(ctx, view)
		if err != nil {
			t.Fatal(err)
		}
		return screen
	}
	choose := func(label string) {
		t.Helper()
		screen := plan()
		for index, item := range screen.Items {
			if item.Label == label && ui.SetFocus(screen, index) {
				if _, sent := ui.Activate(screen); sent {
					t.Fatal("local settings operation reached the session")
				}
				return
			}
		}
		t.Fatalf("missing %q in %+v", label, screen.Items)
	}
	choose("Settings")
	choose("Audio")
	ui.changeSetting("TXT-SET-MASTER")
	choose("Back")
	choose("Stay")
	choose("Back")
	choose("Discard")
	if ui.settingsDirty || ui.draft.Audio != ui.values.Audio {
		t.Fatal("discard leaked a volume change")
	}
	categories := plan()
	if categories.Items[categories.Focus].Label != "Audio" {
		t.Fatal("category focus lost")
	}
	choose("Controls")
	screen := plan()
	index := slices.IndexFunc(screen.Items, func(item Item) bool { return item.Action == "ui_binding" && item.Target == "0" })
	if index < 0 || !ui.SetFocus(screen, index) {
		t.Fatal("first keyboard binding unavailable")
	}
	ui.Activate(screen)
	key := func(name string) {
		t.Helper()
		command, err := sampler.SampleSnapshot(ctx, input.Frame{}, input.Snapshot{Focused: true, Buttons: map[input.Control]bool{{Device: settings.Keyboard, Name: name}: true}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = ui.Navigate(ctx, view, command, input.Point{}, measuredEnglish); err != nil {
			t.Fatal(err)
		}
	}
	key("D")
	if ui.navigation.binding == 0 || ui.liveSettingsDirty {
		t.Fatal("duplicate binding was accepted")
	}
	key("P")
	live, ok := ui.TakeLiveSettings(ctx)
	if !ok || live.Bindings[0].Control != "P" || live.Validate(ctx) != nil {
		t.Fatal("free keyboard input was not captured")
	}
	choose("Back")
	choose("Back")
	title := plan()
	if !title.titleMenu() || title.Items[title.Focus].Label != "Settings" {
		t.Fatal("title focus lost")
	}
}

func TestPauseDuringCaptionKeepsSceneAndNoticeSeparate(t *testing.T) {
	ui := englishInterface(t)
	data := quayFirstFrame(t, ui)
	data.Scene = session.SceneView{Kind: content.UnitCaption, Paused: true}
	const line = "Sol feels a freight strap catch her graft collar."
	data.Texts = []session.TextView{{ID: "CAP-LANTERN-QUAY-STRAP", Kind: content.UnitCaption, Perceiver: "CHR-SOL", Text: line}}
	data.NoticeKey = session.NoticeAttemptWorkReset
	for _, state := range []session.AppState{session.StateScene, session.StatePause, session.StateScene} {
		data.State = state
		view := frameView(t, data)
		if err := ui.Advance(t.Context(), view, 0); err != nil {
			t.Fatal(err)
		}
		screen, err := ui.Plan(t.Context(), view)
		if err != nil {
			t.Fatal(err)
		}
		if len(screen.Captions) != 0 || len(ui.notices) != 1 || slices.Contains(screen.Lines, ui.notices[0].text) {
			t.Fatalf("unexpected overlay or lost notice in %v: %+v", state, screen)
		}
		if state == session.StateScene && !slices.Equal(screen.Lines, []string{line}) {
			t.Fatalf("expected the original caption once, got %q", screen.Lines)
		}
	}
}
