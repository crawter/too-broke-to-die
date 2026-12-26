// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func englishInterface(t *testing.T) *Interface {
	t.Helper()
	filesystem := os.DirFS("../../../..")
	set, err := content.LoadLevels(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Incremental, text); err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	values := settings.Defaults(t.Context())
	sampler, err := input.New(t.Context(), values, func() uint64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	ui, err := NewLevelInterface(t.Context(), text, manifest, sampler, values)
	if err != nil {
		t.Fatal(err)
	}
	return ui
}

func TestEnglishCatalogueMenuAndSettings(t *testing.T) {
	ui := englishInterface(t)
	ui.adultSeen = true
	view := frameView(t, session.FrameViewData{State: session.StateTitle})

	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(screen.Lines, "The Last Receipt") || !slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Label == "Continue" && item.Action == "continue" }) {
		t.Fatalf("English title menu: %+v", screen)
	}
	ui.section, ui.settingsTab = "settings", 1
	screen, err = ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Target == "TXT-SET-MASTER" }) || slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Target == "TXT-SET-VOICE" }) {
		t.Fatalf("English audio controls: %+v", screen)
	}
}

func TestLevelCatalogueCheckpointAndHUD(t *testing.T) {
	ui := englishInterface(t)
	data := session.FrameViewData{State: session.StateActive, Player: session.PlayerView{Health: 100, Limbs: [4]bool{true, true, true, true}}}

	anchor, err := ui.anchor(t.Context(), "quay-start")
	if err != nil {
		t.Fatal(err)
	}
	left, right, err := ui.hudText(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}

	if anchor != "Dock" || len(left) == 0 || len(right) == 0 {
		t.Fatalf("level checkpoint or HUD unresolved: %q, %v, %v", anchor, left, right)
	}
	if _, err = ui.anchor(t.Context(), "stairs-start"); err != nil {
		t.Fatalf("saved incremental destination is not presentable: %v", err)
	}
}

func TestLevelSettingsUseCatalogueValues(t *testing.T) {
	for _, test := range []struct {
		name string
		tab  int
		id   string
		on   bool
		want string
	}{
		{name: "display enabled", tab: 0, id: "TXT-SET-VSYNC", on: true, want: "Vertical sync: On"},
		{name: "display disabled", tab: 0, id: "TXT-SET-VSYNC", on: false, want: "Vertical sync: Off"},
		{name: "captions enabled", tab: 2, id: "TXT-SET-SOUND-CAPTIONS", on: true, want: "Meaningful sound captions: On"},
		{name: "captions disabled", tab: 2, id: "TXT-SET-SOUND-CAPTIONS", on: false, want: "Meaningful sound captions: Off"},
		{name: "accessibility enabled", tab: 3, id: "TXT-SET-MONO", on: true, want: "Mono: On"},
		{name: "accessibility disabled", tab: 3, id: "TXT-SET-MONO", on: false, want: "Mono: Off"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			ui.adultSeen, ui.section, ui.settingsTab = true, "settings", test.tab
			ui.draft.Display.VSync = test.on
			ui.draft.Interface.SoundCaptions = test.on
			ui.draft.Audio.Mono = test.on
			view := frameView(t, session.FrameViewData{State: session.StatePause})

			screen, err := ui.Plan(t.Context(), view)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Target == test.id && item.Label == test.want }) {
				t.Fatalf("setting value not localized: %+v", screen)
			}
			for _, item := range screen.Items {
				if strings.ContainsFunc(item.Label+item.DisabledReason, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
					t.Fatalf("non-English setting: %+v", item)
				}
			}
		})
	}
}

func TestLevelLedgerShowsTicketsAndCommittedReceipts(t *testing.T) {
	ui := englishInterface(t)
	data := session.FrameViewData{
		State:   session.StateLedger,
		Tickets: []session.TicketView{{Deed: content.TaskFreightQuay, StateKey: content.StateSaved}},
		Progress: session.ProgressView{Receipts: []session.ReceiptView{{
			Deed: content.TaskFreightQuay,
			Text: "FREIGHT DELIVERED. Fee approved. Loan deduction recorded. Witness: Varga. Cross-reference: Pier Nine clearance.",
		}}},
	}
	var screen Screen

	err := ui.ledger(t.Context(), &screen, data)
	if err != nil {
		t.Fatal(err)
	}

	if len(screen.tickets) < 2 || screen.tickets[0].place != "Lantern Quay" || screen.tickets[0].receipt != data.Progress.Receipts[0].Text {
		t.Fatalf("level or saved receipt missing: %+v", screen)
	}
	for index, item := range screen.Items {
		if item.Action == "ui_track" && item.Target == "t-freight-quay" {
			ui.SetFocus(screen, index)
			ui.Activate(screen)
		}
	}
	screen = Screen{}
	if err := ui.ledger(t.Context(), &screen, data); err != nil {
		t.Fatal(err)
	}
	if screen.tickets[0].objective == screen.tickets[1].objective || screen.tickets[1].receipt != "" {
		t.Fatal("tracked objective or saved receipt carried over to a different ticket")
	}
	title, objective, err := ui.trackedObjective(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if title != "Freight — Lantern Quay" || objective == "" || strings.HasPrefix(objective, "TXT-") {
		t.Fatalf("tracked ticket did not resolve authored text: %q / %q", title, objective)
	}
}

func TestLedgerUsesPaperOnlyForVisibleSavedReceipt(t *testing.T) {
	ui := englishInterface(t)
	data := session.FrameViewData{State: session.StateLedger, Progress: session.ProgressView{
		Receipts: []session.ReceiptView{{Deed: content.TaskFreightQuay, Text: "FREIGHT DELIVERED. Fee approved."}},
	}}
	screen := Screen{state: session.StateLedger}
	if err := ui.ledger(t.Context(), &screen, data); err != nil {
		t.Fatal(err)
	}
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	viewport := Camera{}.Viewport(1280, 720)
	ui.values.Interface.TextSize = 150
	ui.ScrollDetails(20)

	if err := renderer.drawScreen(t.Context(), viewport, screen, data); err != nil {
		t.Fatal(err)
	}

	if len(draws[resources.pictures["ui-card-paper"].ID]) != 1 || !strings.Contains(strings.Join(surface.texts, " "), "FREIGHT DELIVERED") {
		t.Fatalf("saved receipt missing its prose or paper: %v %v", surface.texts, draws)
	}
	clear(draws)
	if err := renderer.drawInterface(t.Context(), frameView(t, session.FrameViewData{State: session.StateLedger}), viewport); err != nil {
		t.Fatal(err)
	}
	if len(draws) != 0 {
		t.Fatalf("ledger without saved receipts drew a picture: %v", draws)
	}
}

func TestLevelInterfaceRequiresControlCatalogue(t *testing.T) {
	ui := englishInterface(t)

	_, err := NewLevelInterface(t.Context(), &content.Text{}, ui.campaign, ui.sampler, ui.values)

	if !errors.Is(err, content.ErrMissingReference) {
		t.Fatalf("missing control text accepted: %v", err)
	}
}

func TestInterfaceRejectsTypedNilCatalogues(t *testing.T) {
	ui := englishInterface(t)
	for _, construct := range []func() (*Interface, error){
		func() (*Interface, error) {
			return NewLevelInterface(t.Context(), nil, ui.campaign, ui.sampler, ui.values)
		},
	} {
		_, err := construct()
		if err == nil {
			t.Fatal("typed nil catalogue accepted")
		}
	}
}
