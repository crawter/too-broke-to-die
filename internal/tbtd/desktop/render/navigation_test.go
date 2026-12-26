// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"slices"
	"testing"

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
