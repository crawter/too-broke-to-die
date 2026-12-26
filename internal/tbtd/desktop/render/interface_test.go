// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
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

func TestScheduledMenuPicturesAtSupportedTextSizes(t *testing.T) {
	ui := englishInterface(t)
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	files := openLayoutRoot(t, "../../../..").FS()
	delivered := newLayoutResources(t, files, checkoutPictures(t), nil)

	t.Run("synthetic proportions", func(t *testing.T) {
		checkScheduledMenuPictures(t, bindings, resources)
	})
	t.Run("delivered pictures", func(t *testing.T) {
		checkScheduledMenuPictures(t, delivered, delivered.scheduledResources)
	})
}

func checkScheduledMenuPictures(t *testing.T, bindings AssetResolver, resources *scheduledResources) {
	t.Helper()
	titlePictures := []string{"bg-quay-back", "terrain-quay", "char-sol-core", "char-sol-arm-tarnished", "char-sol-leg-tarnished", "item-crate-sealed", "item-console-registry"}
	for _, test := range []struct {
		name     string
		data     session.FrameViewData
		adult    bool
		section  string
		tab      int
		last     bool
		pictures []string
		label    string
		recovery bool
	}{
		{name: "title", data: session.FrameViewData{State: session.StateTitle}, adult: true, pictures: titlePictures, label: "The Last Receipt"},
		{name: "adult notice", data: session.FrameViewData{State: session.StateTitle}, pictures: []string{"bg-quay-back"}, label: "Continue"},
		{name: "settings", data: session.FrameViewData{State: session.StateTitle}, adult: true, section: "settings", pictures: titlePictures, label: "Audio"},
		{name: "scrolled controls", data: session.FrameViewData{State: session.StateTitle}, adult: true, section: "settings", tab: 4, last: true, pictures: titlePictures, label: "Cancel"},
		{name: "recovery", data: session.FrameViewData{State: session.StateError, Error: session.StorageFull, Choices: []session.RecoveryChoice{session.RetrySave}}, label: "Not enough space to save.", recovery: true},
		{name: "document", data: session.FrameViewData{State: session.StateScene, Scene: session.SceneView{Paused: true, Kind: content.UnitDocument}, Texts: []session.TextView{{Kind: content.UnitDocument, Text: "Work order — keep this copy."}}}, pictures: []string{"ui-card-paper"}, label: "Work order - keep this copy."},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			ui.adultSeen, ui.section, ui.settingsTab = test.adult, test.section, test.tab
			renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
			view := frameView(t, test.data)
			if test.last {
				screen, err := ui.Plan(t.Context(), view)
				if err != nil || !ui.SetFocus(screen, len(screen.Items)-1) {
					t.Fatalf("focus final control: %v", err)
				}
			}
			viewport := Camera{}.Viewport(1600, 1000)
			var textBounds []rl.Rectangle
			drawText := renderer.graphics.text
			renderer.graphics.text = func(font rl.Font, text string, at rl.Vector2, size, spacing float32, color rl.Color) {
				measured := renderer.graphics.measure(font, text, size, spacing)
				textBounds = append(textBounds, rl.Rectangle{X: at.X, Y: at.Y, Width: measured.X, Height: measured.Y})
				drawText(font, text, at, size, spacing, color)
			}
			for _, size := range []int{100, 125, 150} {
				ui.values.Interface.TextSize = size
				clear(draws)
				surface.texts, surface.paints, textBounds = nil, nil, nil

				err := renderer.drawInterface(t.Context(), view, viewport)
				if err != nil {
					t.Fatalf("text size %d: %v", size, err)
				}

				if len(draws) != len(test.pictures) || !strings.Contains(strings.Join(surface.texts, " "), test.label) || slices.Contains(surface.texts, "DEV PROXY ART") {
					t.Fatalf("text size %d: pictures %v, text %v", size, draws, surface.texts)
				}
				for _, id := range test.pictures {
					if len(draws[resources.pictures[id].ID]) == 0 {
						t.Errorf("text size %d: %s was not drawn", size, id)
					}
				}
				if slices.Contains(test.pictures, "terrain-quay") {
					// The title is letterboxed to 1600×900. Its walking line
					// is three quarters down the logical scene, not the window.
					const deckTop, deckBottom = 725, 950
					for _, tile := range draws[resources.pictures["terrain-quay"].ID] {
						if !nearPicturePixel(tile.Y, deckTop) || !nearPicturePixel(tile.Y+tile.Height, deckBottom) {
							t.Errorf("title deck leaves the walking line or bottom exposed: %+v", tile)
						}
					}
					for _, id := range []string{"char-sol-leg-tarnished", "item-crate-sealed", "item-console-registry"} {
						for _, part := range draws[resources.pictures[id].ID] {
							if !nearPicturePixel(part.Y+part.Height, deckTop) {
								t.Errorf("title %s is not seated on the deck: %+v", id, part)
							}
						}
					}
				}
				if test.recovery && surface.colorAt(335, 170) != lamp {
					t.Errorf("text size %d: recovery panel is missing its cross", size)
				}
				for i, rect := range textBounds {
					if rect.X < 0 || rect.X+rect.Width > 1600 || rect.Y < 50 || rect.Y+rect.Height > 950 {
						t.Errorf("text size %d: clipped %q at %+v", size, surface.texts[i], rect)
					}
					for j, other := range textBounds[:i] {
						if rect.X < other.X+other.Width && other.X < rect.X+rect.Width && rect.Y < other.Y+other.Height && other.Y < rect.Y+rect.Height {
							t.Errorf("text size %d: %q overlaps %q", size, surface.texts[i], surface.texts[j])
						}
					}
				}
			}
		})
	}
}

func TestEndingMenuReusesClosingWorldPictures(t *testing.T) {
	ui := englishInterface(t)
	files := openLayoutRoot(t, "../../../..").FS()
	delivered := newLayoutResources(t, files, checkoutPictures(t), nil)
	resources := delivered.scheduledResources
	renderer, surface, draws := interfaceDrawingFixture(t, ui, delivered, resources)
	index := slices.IndexFunc(ui.levels.Levels, func(doc content.LevelDocument) bool { return doc.Level.ID == content.LevelClosingSeal })
	if index < 0 {
		t.Fatal("missing closing level")
	}
	doc := ui.levels.Levels[index]
	index = slices.IndexFunc(doc.Level.Sections, func(section content.LevelSection) bool { return section.ID == "seal-counter" })
	if index < 0 {
		t.Fatal("missing closing counter")
	}
	data := sectionPictureView(doc, doc.Level.Sections[index])
	data.State = session.StateEnd
	data.Entities[0].X = 630
	facing := make(map[uint32]bool)
	draw := renderer.graphics.texture
	renderer.graphics.texture = func(texture rl.Texture2D, src, dest rl.Rectangle, origin rl.Vector2, angle float32, color rl.Color) {
		facing[texture.ID] = src.Width < 0
		draw(texture, src, dest, origin, angle, color)
	}

	_, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"bg-closing-seal-back", "terrain-hall", "prop-counter", "item-terminal-seal", "char-sol-core"} {
		if len(draws[resources.pictures[id].ID]) == 0 {
			t.Errorf("ending did not draw %s", id)
		}
	}
	for id, mirrored := range map[string]bool{
		"char-sol-core": false, "char-sol-arm-tarnished": false, "char-sol-leg-tarnished": false,
		"char-rook-core": true, "char-rook-leg-pale": true, "char-rook-leg-dark": true, "prop-rook-hook": true,
		"char-ansel-core": false, "char-ansel-leg": false,
	} {
		if got, ok := facing[resources.pictures[id].ID]; !ok || got != mirrored {
			t.Errorf("ending lost %s or its facing: drawn=%v mirrored=%v", id, ok, got)
		}
	}
	if len(draws[resources.pictures["bg-quay-back"].ID]) != 0 || !slices.Contains(surface.texts, "Campaign complete") || !slices.Contains(surface.texts, "Replay ending") {
		t.Fatalf("ending lost its world or menu: %v %v", draws, surface.texts)
	}
}

func TestVaultComparisonDrawsThreeScrollableCards(t *testing.T) {
	for _, size := range []int{100, 125, 150} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			ui := englishInterface(t)
			ui.values.Interface.TextSize = size
			_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
			renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
			data := session.FrameViewData{
				State: session.StateScene,
				Scene: session.SceneView{ID: "vault-inspect-documents", Unit: "vault-three-documents", Paused: true, Kind: content.UnitDocument, CanSkip: true},
				Texts: []session.TextView{{ID: "TXT-VAULT-THREE-DOCUMENTS", Kind: content.UnitDocument}},
			}
			view := frameView(t, data)
			viewport := Camera{}.Viewport(1280, 720)
			folio, err := ui.text(t.Context(), "TXT-VAULT-THREE-DOCUMENTS", nil)
			if err != nil {
				t.Fatal(err)
			}
			paperID := resources.pictures["ui-card-paper"].ID
			var prose []string
			var markers int
			text := renderer.graphics.text
			renderer.graphics.text = func(font rl.Font, value string, at rl.Vector2, size, spacing float32, color rl.Color) {
				text(font, value, at, size, spacing, color)
				if at.X == 240 && at.Y < 580 {
					prose = append(prose, value)
				}
			}
			renderer.graphics.line = func(from, to rl.Vector2, _ float32, _ rl.Color) {
				if from.X < 240 && to.X < 240 && max(from.Y, to.Y) < 580 {
					markers++
				}
			}

			var cards, pages, largestPage int
			for page := range 5 {
				clear(draws)
				surface.texts = nil
				markers = 0
				if err = renderer.drawInterface(t.Context(), view, viewport); err != nil {
					t.Fatal(err)
				}
				layout, layoutErr := ui.MenuLayout(t.Context(), ui.lastScreen, measuredEnglish)
				if layoutErr != nil {
					t.Fatal(layoutErr)
				}

				pages++
				pictures := draws[paperID]
				cards += len(pictures)
				largestPage = max(largestPage, len(pictures))
				for i, rect := range pictures {
					if rect.X != 224 || rect.Width != 800 || rect.Y < 84 || rect.Y+rect.Height > 608 || (i > 0 && pictures[i-1].Y+pictures[i-1].Height >= rect.Y) {
						t.Errorf("page %d: overlapping or misplaced document cards: %v", page+1, pictures)
					}
				}
				if len(pictures) > 0 && markers != 2 {
					t.Errorf("page %d: expected one reading pointer, saw %d strokes", page+1, markers)
				}
				if !slices.Contains(surface.texts, "Continue") || !slices.Contains(surface.texts, "Skip scene") {
					t.Errorf("page %d lost its fixed controls: %v", page+1, surface.texts)
				}
				if !slices.ContainsFunc(layout, func(row LayoutRow) bool { return row.ItemIndex == -2 && !row.LastPage }) {
					break
				}
				ui.ScrollDetails(1)
			}
			if cards != 3 || (size == 100 && largestPage < 2) || (size == 150 && pages < 2) {
				t.Errorf("expected three distinct cards in a scrolling column, got %d draws over %d pages (at most %d per page)", cards, pages, largestPage)
			}
			// The synthetic drawing fixture uses the fallback font's ASCII punctuation.
			want := strings.Join(strings.Fields(strings.ReplaceAll(folio, " — ", " - ")), " ")
			if got := strings.Join(prose, " "); got != want {
				t.Errorf("comparison omitted or reordered folio text:\ngot  %q\nwant %q", got, want)
			}
		})
	}
}

func TestComparisonReadingMarkerFollowsNavigation(t *testing.T) {
	ui, _ := interfaceFixture(t)
	view := frameView(t, session.FrameViewData{
		State: session.StateScene,
		Scene: session.SceneView{ID: "vault-inspect-documents", Kind: content.UnitDocument, Paused: true},
		Texts: []session.TextView{{ID: "TXT-VAULT-THREE-DOCUMENTS", Kind: content.UnitDocument}},
	})
	measure := func(text string, size float64) float64 { return float64(utf8.RuneCountInString(text)) * size / 4 }
	ctx := t.Context()
	command, err := session.NewFrameCommand(ctx, session.FrameInput{
		Edges: []session.ActionEdge{{Action: settings.MenuRight, Kind: session.Pressed}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = ui.Navigate(ctx, view, command, input.Point{X: -1, Y: -1}, measure); err != nil {
		t.Fatal(err)
	}
	rows, err := ui.MenuLayout(ctx, ui.lastScreen, measure)
	if err != nil {
		t.Fatal(err)
	}

	for _, row := range rows {
		if row.Focused && row.paperCard != 0 {
			if row.paperCard != 2 {
				t.Fatalf("reading marker stayed on card %d", row.paperCard)
			}
			return
		}
	}
	t.Fatal("selected comparison card has no reading marker")
}

func TestUnacceptedDocumentPictureKeepsReadablePaper(t *testing.T) {
	ui := englishInterface(t)
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	bindings[bindingLookup{group: "shared", key: "ART-UI-CARD-PAPER"}] = resolvedArt{id: "ui-card-paper", proxy: true}
	renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	view := frameView(t, session.FrameViewData{
		State: session.StateScene,
		Scene: session.SceneView{Paused: true, Kind: content.UnitDocument},
		Texts: []session.TextView{{Kind: content.UnitDocument, Text: "Keep this copy."}},
	})

	err := renderer.drawInterface(t.Context(), view, Camera{}.Viewport(1280, 720))
	if err != nil {
		t.Fatal(err)
	}

	if len(draws) != 0 || !slices.Contains(surface.texts, "Keep this copy.") || surface.colorAt(640, 400) != paper {
		t.Fatalf("unaccepted paper hid the document: %v %v", draws, surface.texts)
	}
}

func TestTitleSaveRetainsSceneAndFocusMarker(t *testing.T) {
	ui := englishInterface(t)
	ui.adultSeen = true
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	title := frameView(t, session.FrameViewData{State: session.StateTitle})
	saving := frameView(t, session.FrameViewData{State: session.StateSaving, Save: session.SavePending})
	viewport := Camera{}.Viewport(1280, 720)
	var pointers []rl.Vector2
	renderer.graphics.line = func(from, to rl.Vector2, _ float32, color rl.Color) {
		if color == lamp && from.X < 104 && to.X < 104 {
			pointers = append(pointers, from)
		}
	}
	screen, err := ui.Plan(t.Context(), title)
	if err != nil || !ui.SetFocus(screen, 1) {
		t.Fatalf("select New game: %v", err)
	}

	if err = renderer.drawInterface(t.Context(), title, viewport); err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(pointers)
	pointers, surface.texts = nil, nil
	clear(draws)
	if err = renderer.drawInterface(t.Context(), saving, viewport); err != nil {
		t.Fatal(err)
	}

	if len(before) != 2 || !slices.Equal(before, pointers) || len(draws[resources.pictures["bg-quay-back"].ID]) != 1 ||
		!slices.Contains(surface.texts, "Saving...") || !slices.Contains(surface.texts, "The Last Receipt") {
		t.Fatalf("pending save lost its title scene, focus or notice: %v %v %v", pointers, draws, surface.texts)
	}
}

func interfaceDrawingFixture(t *testing.T, ui *Interface, bindings AssetResolver, resources *scheduledResources) (*Renderer, *worldSurface, map[uint32][]rl.Rectangle) {
	t.Helper()
	surface := &worldSurface{}
	graphics := surface.api()
	draws := make(map[uint32][]rl.Rectangle)
	graphics.texture = func(texture rl.Texture2D, source, dest rl.Rectangle, origin rl.Vector2, angle float32, _ rl.Color) {
		width := math.Abs(float64(source.Width))
		if width == 0 || min(source.Height, dest.Width, dest.Height) <= 0 || math.Abs(width/float64(source.Height)-float64(dest.Width/dest.Height)) > .0001 {
			t.Errorf("texture %d distorted: source %+v, destination %+v", texture.ID, source, dest)
		}
		draws[texture.ID] = append(draws[texture.ID], layoutRotatedBounds(dest, origin, angle))
	}
	renderer, err := newRenderer(t.Context(), resources, graphics, func() uint64 { return 1 }, ui, WithAssetResolver(bindings))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := renderer.Close(t.Context()); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return renderer, surface, draws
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
