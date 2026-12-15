// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func interfaceFixture(t *testing.T) (*Interface, *input.Sampler) {
	t.Helper()
	ui := englishInterface(t)
	return ui, ui.sampler
}

func frameView(t *testing.T, data session.FrameViewData) session.FrameView {
	t.Helper()
	view, err := session.NewFrameView(t.Context(), data, campaign.Snapshot{}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestTextReflowAndConfirmationFocus(t *testing.T) {
	for _, size := range []int{100, 125, 150} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			ui, _ := interfaceFixture(t)
			values := settings.Defaults(t.Context())
			values.Interface.TextSize = size
			if err := ui.SetSettings(t.Context(), values); err != nil {
				t.Fatal(err)
			}
			measure := func(value string) float64 { return float64(utf8.RuneCountInString(value) * size) }

			lines, err := wrapText("Uncertified attempt work will reset", 900, measure)
			if err != nil {
				t.Fatal(err)
			}

			if len(lines) < 2 {
				t.Fatal("text did not reflow")
			}
			for _, line := range lines {
				if measure(line) > 900 {
					t.Fatalf("overflow: %q", line)
				}
			}
			view := frameView(t, session.FrameViewData{State: session.StatePause, Confirmation: "return_checkpoint", Warning: "Uncertified attempt work resets. Saved receipts remain."})
			screen, err := ui.Plan(t.Context(), view)
			if err != nil || screen.Focus != 0 || screen.Items[0].Action != "cancel" {
				t.Fatalf("confirmation: %+v %v", screen, err)
			}
			ui.MoveFocus(screen, 1)
			selection, ok := ui.Activate(screen)
			if !ok || selection.Action != "confirm" {
				t.Fatal("confirmation focus not actionable")
			}
		})
	}
}

func TestBindingPromptAndUnknownAction(t *testing.T) {
	ui, sampler := interfaceFixture(t)
	values := settings.Defaults(t.Context())
	for i := range values.Bindings {
		if values.Bindings[i].Action == settings.Interact && values.Bindings[i].Device == settings.Keyboard {
			values.Bindings[i].Control = "J"
		}
	}
	if err := sampler.SetBindings(t.Context(), values); err != nil {
		t.Fatal(err)
	}

	text, err := ui.Prompt(t.Context(), "TUT-INT", map[string]settings.Action{"interact": settings.Interact})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(text, "J") || strings.Contains(text, "{interact}") {
		t.Fatalf("prompt: %q", text)
	}
	if _, err = ui.Prompt(t.Context(), "TUT-INT", map[string]settings.Action{"interact": "unknown"}); err == nil {
		t.Fatal("accepted unbound action")
	}
}

func TestRecoveryChoicesAndPendingProgress(t *testing.T) {
	ui, _ := interfaceFixture(t)
	data := session.FrameViewData{State: session.StateError, Error: session.StorageFull, Pending: session.PendingEvent{Label: "t-freight-quay"}, Choices: []session.RecoveryChoice{session.RetrySave, session.ReloadSaved, session.ExitUnsaved}, Progress: session.ProgressView{Credits: 7}}
	view := frameView(t, data)

	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}

	if view.Data(t.Context()).Progress.Credits != 0 || len(screen.Items) != 3 || screen.Items[0].Action != "retry_save" || screen.Items[1].Action != "reload_saved" || screen.Items[2].Action != "exit_unsaved" || strings.Contains(strings.Join(screen.Lines, " "), "t-freight-quay") {
		t.Fatalf("recovery exposed a proposal or internal label: %+v", screen)
	}
	data = session.FrameViewData{State: session.StateError, Error: session.SaveCorrupt, Choices: []session.RecoveryChoice{session.ChooseOlder, session.NewCampaign, session.ExitGame}, Candidates: []session.RecoveryCandidate{{Campaign: "00000000-0000-4000-8000-000000000001", Revision: 3, Anchor: "quay-start", Credits: 1, UnknownDifference: true}}}
	screen, err = ui.Plan(t.Context(), frameView(t, data))
	if err != nil || len(screen.Items) != 3 || !strings.Contains(screen.Items[0].Label, "Difference unknown") || screen.Items[0].Target != "00000000-0000-4000-8000-000000000001:3" {
		t.Fatalf("older revision: %+v %v", screen, err)
	}
}

func TestDeathRecoveryRetainsSavedSummaryWithoutInventedFee(t *testing.T) {
	ui, _ := interfaceFixture(t)
	data := session.FrameViewData{State: session.StateDead, Progress: session.ProgressView{Anchor: "quay-start", Credits: 1}}
	var screen Screen

	err := ui.recovery(t.Context(), &screen, data)
	if err != nil {
		t.Fatal(err)
	}

	text := strings.Join(screen.Lines, " ")
	if !strings.Contains(text, "Return to checkpoint") || !strings.Contains(text, "1/7") || strings.Contains(text, "$") || screen.Items[0].Action != "retry_death" {
		t.Fatalf("death recovery: %+v", screen)
	}
}

func TestRecoveryNoticeDoesNotExposeInternalLabels(t *testing.T) {
	ui, _ := interfaceFixture(t)
	view := frameView(t, session.FrameViewData{State: session.StatePause, NoticeKey: session.NoticeEventDiscarded, NoticeEvent: "t-freight-quay", Notice: "Untrusted fallback wording"})

	err := ui.Advance(t.Context(), view, 0)
	if err != nil {
		t.Fatal(err)
	}

	screen, err := ui.Plan(t.Context(), view)
	if err != nil || !strings.Contains(screen.Notice, "Discarded") || strings.Contains(screen.Notice, "t-freight-quay") {
		t.Fatalf("recovery notice: %+v %v", screen, err)
	}
	if err = ui.Advance(t.Context(), view, 0); err != nil || len(ui.notices) != 1 {
		t.Fatal("repeated frame duplicated notice")
	}
	for _, test := range []struct {
		name     string
		key      session.NoticeKey
		event    string
		message  string
		expected string
	}{
		{name: "typed discard", key: session.NoticeEventDiscarded, event: "t-freight-quay", message: "Opaque recovery payload", expected: "Discarded: Freight — Lantern Quay"},
		{name: "typed outcome without prose", key: session.NoticeEventAlreadySaved, event: "t-freight-quay", expected: "Already saved: Freight — Lantern Quay"},
		{name: "unknown event", key: session.NoticeEventDiscarded, event: "unrecognized-technical-label", message: "Opaque recovery payload", expected: "Discarded: Progress event"},
	} {
		t.Run(test.name, func(t *testing.T) {
			presentation, _ := interfaceFixture(t)
			frame := frameView(t, session.FrameViewData{State: session.StatePause, NoticeKey: test.key, NoticeEvent: test.event, Notice: test.message})

			advanceErr := presentation.Advance(t.Context(), frame, 0)
			if advanceErr != nil {
				t.Fatal(advanceErr)
			}

			result, planErr := presentation.Plan(t.Context(), frame)
			if planErr != nil {
				t.Fatal(planErr)
			}
			if result.Notice != test.expected {
				t.Fatalf("typed recovery outcome: got %q, want %q", result.Notice, test.expected)
			}
		})
	}
}

func TestNoticeQueuePausesAndDoesNotDuplicateReceipts(t *testing.T) {
	ui, _ := interfaceFixture(t)
	after := session.ProgressView{Credits: 1, Receipts: []session.ReceiptView{{Deed: "t-freight-quay", Title: "Freight"}}}

	err := ui.enqueueProgress(t.Context(), session.ProgressView{}, after)
	if err != nil {
		t.Fatal(err)
	}

	if len(ui.notices) != 1 || !strings.Contains(ui.notices[0].text, "RECEIPT SAVED") {
		t.Fatal("saved receipt notice missing")
	}
	if err = ui.enqueueProgress(t.Context(), after, after); err != nil || len(ui.notices) != 1 {
		t.Fatal("receipt duplicated")
	}
	ui.initialized = true
	paused := frameView(t, session.FrameViewData{State: session.StateLedger})
	if err = ui.Advance(t.Context(), paused, time.Minute); err != nil || ui.notices[0].remaining != 6*time.Second {
		t.Fatal("overlay expired receipt notice")
	}
	active := frameView(t, session.FrameViewData{State: session.StateActive})
	if err = ui.Advance(t.Context(), active, 6*time.Second); err != nil || len(ui.notices) != 0 {
		t.Fatal("active notice did not expire")
	}
}

func TestSaturatedCaptionsWaitForVisibleTime(t *testing.T) {
	for _, size := range []int{100, 125, 150} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			ui, _ := interfaceFixture(t)
			values := settings.Defaults(t.Context())
			values.Interface.TextSize = size
			if err := ui.SetSettings(t.Context(), values); err != nil {
				t.Fatal(err)
			}
			measure := func(text string, size float64) float64 { return float64(utf8.RuneCountInString(text)) * size * .5 }
			cues := []session.TextView{
				{ID: "CAP-WARN-ENEMY", Direction: "left"}, {ID: "CAP-WARN-ENEMY", Direction: "right"},
				{ID: "CAP-WARN-RANGED", Direction: "left"}, {ID: "CAP-WARN-RANGED", Direction: "right"},
				{ID: "CAP-WARN-HAZARD", Direction: "above"}, {ID: "CAP-WARN-CRUSHER", Direction: "near"},
				{ID: "CAP-WARN-RANGED", Direction: "above"}, {ID: "CAP-HURT"},
			}
			active := frameView(t, session.FrameViewData{State: session.StateActive, World: session.WorldView{Generation: 1}, Texts: cues})
			empty := frameView(t, session.FrameViewData{State: session.StateActive, World: session.WorldView{Generation: 2}})
			paused := frameView(t, session.FrameViewData{State: session.StatePause, World: session.WorldView{Generation: 2}})

			err := ui.Advance(t.Context(), active, 0)
			if err != nil {
				t.Fatal(err)
			}

			screen, err := ui.Plan(t.Context(), active)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = ui.ActiveLayout(t.Context(), screen, nil, nil, measure); err != nil {
				t.Fatal(err)
			}
			if err = ui.Advance(t.Context(), paused, time.Minute); err != nil || len(ui.captions) != len(cues) {
				t.Fatal("pause discarded captions")
			}
			for _, cue := range ui.captions {
				if cue.remaining != 6*time.Second {
					t.Fatal("pause consumed caption time")
				}
			}
			if err = ui.Advance(t.Context(), empty, time.Minute); err != nil {
				t.Fatal(err)
			}
			seen := make(map[session.TextView]bool)
			for round := 0; len(ui.captions) > 0 && round < 30; round++ {
				screen, err = ui.Plan(t.Context(), empty)
				if err != nil || (screen.CaptionPriority > 0 && !strings.HasPrefix(screen.Captions[0], "Earlier: ")) {
					t.Fatalf("past warning not identified: %+v %v", screen, err)
				}
				if _, err = ui.ActiveLayout(t.Context(), screen, nil, nil, measure); err != nil {
					t.Fatal(err)
				}
				for _, cue := range ui.captions {
					if cue.visible {
						seen[cue.key] = true
					} else if cue.remaining != 6*time.Second {
						t.Fatal("hidden cue lost time")
					}
				}
				before := len(ui.captions)
				if err = ui.Advance(t.Context(), empty, 5*time.Second); err != nil || len(ui.captions) != before {
					t.Fatal("caption expired before six visible seconds")
				}
				if _, err = ui.ActiveLayout(t.Context(), screen, nil, nil, measure); err != nil {
					t.Fatal(err)
				}
				if err = ui.Advance(t.Context(), empty, time.Second); err != nil {
					t.Fatal(err)
				}
			}
			if len(ui.captions) != 0 || len(seen) != len(cues) {
				t.Fatal("lost or stuck captions")
			}
		})
	}
}

func TestLongNoticePagesGetIndependentPresentationTime(t *testing.T) {
	ui, _ := interfaceFixture(t)
	values := settings.Defaults(t.Context())
	values.Interface.TextSize = 150
	if err := ui.SetSettings(t.Context(), values); err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("Saved receipt details. ", 80)
	ui.notices = []notice{{text: text, remaining: 6 * time.Second}}
	active := frameView(t, session.FrameViewData{State: session.StateActive})
	paused := frameView(t, session.FrameViewData{State: session.StateLedger})
	measure := func(text string, size float64) float64 { return float64(utf8.RuneCountInString(text)) * size * .5 }
	want, err := wrapText(text, 300, func(text string) float64 { return measure(text, 36) })
	if err != nil {
		t.Fatal(err)
	}
	var got []string

	for round := 0; len(ui.notices) > 0 && round < 100; round++ {
		screen, planErr := ui.Plan(t.Context(), active)
		if planErr != nil {
			t.Fatal(planErr)
		}
		rows, layoutErr := ui.ActiveLayout(t.Context(), screen, nil, []string{"Saved", "Tickets"}, measure)
		if layoutErr != nil {
			t.Fatal(layoutErr)
		}
		for _, row := range rows {
			if row.X == 948 && row.Text != "Saved" && row.Text != "Tickets" {
				got = append(got, row.Text)
			}
		}
		page := ui.notices[0].page
		if err = ui.Advance(t.Context(), paused, time.Minute); err != nil || ui.notices[0].page != page {
			t.Fatal("pause advanced notice page")
		}
		if err = ui.Advance(t.Context(), active, 6*time.Second); err != nil {
			t.Fatal(err)
		}
	}

	if len(ui.notices) != 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatal("notice pages lost or duplicated text")
	}
}

func TestRecoveryDoesNotRequireWorldAssets(t *testing.T) {
	for _, test := range []struct {
		name string
		data session.FrameViewData
		want bool
	}{
		{name: "recovery without world", data: session.FrameViewData{State: session.StateError}, want: true},
		{name: "recovery with world", data: session.FrameViewData{State: session.StateError, World: session.WorldView{Background: "ART-TEST"}}, want: true},
		{name: "active without world", data: session.FrameViewData{State: session.StateActive}, want: false},
		{name: "active with world", data: session.FrameViewData{State: session.StateActive, World: session.WorldView{Background: "ART-TEST"}}, want: false},
		{name: "pause without world", data: session.FrameViewData{State: session.StatePause}, want: true},
		{name: "pause with world", data: session.FrameViewData{State: session.StatePause, World: session.WorldView{Background: "ART-TEST"}}, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := test.data

			got := interfaceOnly(data)

			if got != test.want {
				t.Fatalf("interface-only = %t, want %t", got, test.want)
			}
		})
	}
}
