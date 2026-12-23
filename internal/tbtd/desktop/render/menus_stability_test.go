// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestMenuStabilityAcrossTransitions(t *testing.T) {
	for _, size := range []int{100, 125, 150} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			ui, _ := interfaceFixture(t)
			values := settings.Defaults(t.Context())
			values.Interface.TextSize = size
			if err := ui.SetSettings(t.Context(), values); err != nil {
				t.Fatal(err)
			}
			runMenuTransitions(t, ui, size)
		})
	}
}

func runMenuTransitions(t *testing.T, ui *Interface, size int) {
	t.Helper()
	ctx := t.Context()
	owner, err := campaign.New(ctx, ui.campaign)
	if err != nil {
		t.Fatal(err)
	}
	saved := menuProgressBefore(t, ui, owner, content.LevelCountingHouseGate)
	withSave := func(data session.FrameViewData) session.FrameView {
		t.Helper()
		view, viewErr := session.NewFrameView(ctx, data, saved, "00000000-0000-4000-8000-000000000001", 5)
		if viewErr != nil {
			t.Fatal(viewErr)
		}
		return view
	}

	title := withSave(session.FrameViewData{State: session.StateTitle})
	pause := withSave(session.FrameViewData{State: session.StatePause})
	pauseWithEvidence := withSave(session.FrameViewData{
		State: session.StatePause,
		Menu:  []session.MenuItem{{Action: session.RereadObservation, Target: string(content.ObservationBrassStairs), Label: "Brass Stairs"}},
	})
	confirm := withSave(session.FrameViewData{
		State: session.StatePause, Confirmation: "return_checkpoint",
		Warning: "Unsaved attempt work resets. Saved receipts and checkpoints remain.",
	})
	ready := withSave(session.FrameViewData{State: session.StatePause, RestorationReady: true})
	restoring := withSave(session.FrameViewData{State: session.StateRestoring})
	death := withSave(session.FrameViewData{State: session.StateDead})
	pending := session.PendingEvent{Label: "t-freight-quay"}
	saving := withSave(session.FrameViewData{
		State: session.StateSaving, Save: session.SavePending, Pending: pending,
		Texts: []session.TextView{{ID: "CAP-UI-PENDING"}},
	})
	saveError := withSave(session.FrameViewData{
		State: session.StateError, Save: session.SaveError, Error: session.StorageFull, Pending: pending,
		Choices: []session.RecoveryChoice{session.RetrySave, session.ReloadSaved, session.ExitUnsaved},
	})
	ledger := frameView(t, session.FrameViewData{
		State:   session.StateLedger,
		Tickets: []session.TicketView{{Deed: "t-freight-quay", StateKey: content.StatePending}},
	})
	reread := withSave(session.FrameViewData{
		State: session.StateScene,
		Scene: session.SceneView{ID: "stairs-paid-paper", Unit: "stairs-writ-evidence", Kind: content.UnitEvidence, Paused: true, Replay: true, CanSkip: true},
		Texts: []session.TextView{{ID: "TXT-BRASS-STAIRS-K03", Kind: content.UnitEvidence, Evidence: "k03"}},
	})
	ending := frameView(t, session.FrameViewData{State: session.StateEnd})
	closingCard := frameView(t, session.FrameViewData{
		State: session.StateScene,
		Scene: session.SceneView{ID: "seal-ending", Unit: "seal-closing-card", Kind: content.UnitDocument, Paused: true, Replay: true, CanSkip: true},
		Texts: []session.TextView{{ID: "TXT-CLOSING-SEAL-RECEIPT", Kind: content.UnitDocument}},
	})
	closingDialogue := frameView(t, session.FrameViewData{
		State: session.StateScene,
		Scene: session.SceneView{ID: "seal-ending", Unit: "seal-wren-lift", Kind: content.UnitDialogue, Paused: true, Replay: true, CanSkip: true},
		Texts: []session.TextView{{ID: "DLG-CLOSING-SEAL-WREN-01", Kind: content.UnitDialogue, Speaker: "CHR-WREN"}},
	})

	// Local navigation uses the same Interface throughout. Session-owned
	// outcomes are supplied at the FrameView boundary, without running gameplay.
	for _, frame := range []struct {
		name, visible string
		view          session.FrameView
		next          session.MenuAction
		target        string
	}{
		{name: "adult-gate", view: title, visible: "18+.", next: "ui_adult_continue"},
		{name: "title", view: title, visible: "The Last Receipt", next: "ui_settings", target: "0"},
		{name: "display", view: title, visible: "Display", next: "ui_settings_tab", target: "1"},
		{name: "audio", view: title, visible: "Audio", next: "ui_settings_tab", target: "2"},
		{name: "interface", view: title, visible: "Interface", next: "ui_settings_tab", target: "3"},
		{name: "accessibility", view: title, visible: "Accessibility", next: "ui_settings_tab", target: "4"},
		{name: "controls", view: title, visible: "Controls", next: "ui_content"},
		{name: "content-notice", view: title, visible: "18+.", next: "ui_back"},
		{name: "return-to-controls", view: title, visible: "Controls", next: "ui_back"},
		{name: "return-to-title", view: title, visible: "The Last Receipt", next: "continue"},
		{name: "continue-restoring", view: restoring, visible: "Unsaved attempt work reset"},
		{name: "restored-pause", view: ready, visible: "Recovery complete.", next: "open_ledger"},
		{name: "ledger", view: ledger, visible: "Tickets", next: "close_ledger"},
		{name: "pause-after-ledger", view: pause, visible: "Saved tickets:", next: "return_checkpoint"},
		{name: "checkpoint-confirmation", view: confirm, visible: "Unsaved attempt work resets.", next: "confirm"},
		{name: "checkpoint-restoring", view: restoring, visible: "Unsaved attempt work reset"},
		{name: "checkpoint-ready", view: ready, visible: "Recovery complete.", next: "resume"},
		{name: "death-recovery", view: death, visible: "Return to checkpoint", next: "retry_death"},
		{name: "death-restoring", view: restoring, visible: "Unsaved attempt work reset"},
		{name: "death-restored", view: ready, visible: "Recovery complete.", next: "resume"},
		{name: "saving", view: saving, visible: "Saving…"},
		{name: "save-error", view: saveError, visible: "Not enough space to save.", next: "retry_save"},
		{name: "retry-saving", view: saving, visible: "Saving…"},
		{name: "pause-with-evidence", view: pauseWithEvidence, visible: "Saved tickets:", next: "ui_evidence"},
		{name: "evidence-index", view: pauseWithEvidence, visible: "Recorded evidence", next: session.RereadObservation, target: string(content.ObservationBrassStairs)},
		{name: "evidence-reread", view: reread, visible: "K03 —", next: session.SkipLevelScene},
		{name: "pause-after-reread", view: pauseWithEvidence, visible: "Saved tickets:", next: "resume"},
		{name: "ending", view: ending, visible: "Campaign complete", next: session.ReplayLevelEnding},
		{name: "ending-card", view: closingCard, visible: "DISPUTE REGISTERED.", next: "scene_advance"},
		{name: "ending-dialogue", view: closingDialogue, visible: "Wren:", next: session.SkipLevelScene},
		{name: "ending-after-replay", view: ending, visible: "Campaign complete", next: "quit_to_title"},
		{name: "title-after-ending", view: title, visible: "The Last Receipt"},
	} {
		t.Run(frame.name, func(t *testing.T) {
			screen := assertStableMenuFrame(t, ui, frame.view, size, frame.visible, 0)
			if frame.next == "" {
				return
			}
			index := slices.IndexFunc(screen.Items, func(item Item) bool {
				return item.Action == frame.next && item.Target == frame.target && item.DisabledReason == ""
			})
			if !ui.SetFocus(screen, index) {
				t.Fatalf("missing selectable transition %s/%s: %+v", frame.next, frame.target, screen.Items)
			}

			if index != screen.Focus {
				screen = assertStableMenuFrame(t, ui, frame.view, size, frame.visible, index)
			}
			ui.Activate(screen)
		})
	}
}

func assertStableMenuFrame(t *testing.T, ui *Interface, view session.FrameView, size int, visible string, focus int) Screen {
	t.Helper()
	ctx := t.Context()
	var screens [2]Screen
	var layouts [2][]LayoutRow

	for i := range screens {
		if err := ui.Advance(ctx, view, 0); err != nil {
			t.Fatal(err)
		}
		screen, err := ui.Plan(ctx, view)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := ui.MenuLayout(ctx, screen, measuredEnglish)
		if err != nil {
			t.Fatal(err)
		}
		screens[i], layouts[i] = screen, rows
	}

	if !reflect.DeepEqual(screens[0], screens[1]) {
		t.Errorf("plan changed on unchanged frame: first %+v, repeated %+v", screens[0], screens[1])
	}
	if !slices.Equal(layouts[0], layouts[1]) {
		t.Errorf("layout changed on unchanged frame: first %+v, repeated %+v", layouts[0], layouts[1])
	}
	screen, rows := screens[0], layouts[0]
	if !slices.ContainsFunc(rows, func(row LayoutRow) bool {
		return row.ItemIndex == -1 && strings.HasPrefix(row.Text, visible)
	}) {
		t.Errorf("missing visible frame content %q: %+v", visible, rows)
	}
	switch view.Data(ctx).State {
	case session.StateSaving, session.StateRestoring:
		if len(screen.Items) != 0 {
			t.Errorf("unexpected choices during pending operation: %+v", screen.Items)
		}
	default:
		if focus >= len(screen.Items) || screen.Focus != focus || !slices.ContainsFunc(rows, func(row LayoutRow) bool {
			return row.ItemIndex == focus && row.Focused && strings.TrimSpace(row.Text) != ""
		}) {
			t.Errorf("choice %d is not visibly focused (plan focus %d): %+v", focus, screen.Focus, rows)
		}
	}
	assertMenuRowGeometry(t, rows, 24*float64(size)/100)
	return screen
}

func assertMenuRowGeometry(t *testing.T, rows []LayoutRow, size float64) {
	t.Helper()
	const (
		margin    = 24
		width     = 1280
		height    = 720
		tolerance = .0001
	)
	step := size * 1.25
	for i, row := range rows {
		right, bottom := row.X+row.Width, row.Y+step
		if !(row.X >= margin && row.Y >= margin && right <= width-margin+tolerance && bottom <= height-margin+tolerance && row.Width > 0) {
			t.Errorf("row outside logical safe area [24,1256] x [24,696]: %+v (right %.2f, bottom %.2f)", row, right, bottom)
		}
		if measuredEnglish(row.Text, size) > row.Width+tolerance {
			t.Errorf("text width %.2f exceeds row width: %+v", measuredEnglish(row.Text, size), row)
		}
		for _, other := range rows[:i] {
			if row.X < other.X+other.Width-tolerance && other.X < right-tolerance && row.Y < other.Y+step-tolerance && other.Y < bottom-tolerance {
				t.Errorf("overlapping rows (height %.2f): %+v and %+v", step, other, row)
			}
		}
	}
}
