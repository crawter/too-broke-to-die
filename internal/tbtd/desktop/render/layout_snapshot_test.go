// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const layoutFixtureDir = "testdata/layout"

var errLayoutSnapshotChanged = errors.New("layout snapshot changed")

func TestLayoutSnapshotFiles(t *testing.T) {
	root := openLayoutRoot(t, t.TempDir())
	path := filepath.Join("screens", "scene.txt")
	before := []byte("text (24, 28; 96 × 32) Continue\n")
	after := []byte("text (24, 32; 96 × 32) Continue\n")

	if err := compareLayoutSnapshot(root, path, before); err != nil {
		t.Fatal(err)
	}

	if got, err := root.ReadFile(path); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("initial fixture: got %q, %v", got, err)
	}
	if err := compareLayoutSnapshot(root, path, before); err != nil {
		t.Fatal(err)
	}
	if err := compareLayoutSnapshot(root, path, after); !errors.Is(err, errLayoutSnapshotChanged) {
		t.Fatalf("stale fixture: expected mismatch, got %v", err)
	}
	if got, err := root.ReadFile(path); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("mismatching fixture was not preserved: %q, %v", got, err)
	}
	if err := root.Remove(path); err != nil {
		t.Fatal(err)
	}

	if err := compareLayoutSnapshot(root, path, after); err != nil {
		t.Fatal(err)
	}

	if got, err := root.ReadFile(path); err != nil || !bytes.Equal(got, after) {
		t.Fatalf("expected newly drawn replacement: %q, %v", got, err)
	}
}

func compareLayoutSnapshot(root *os.Root, path string, actual []byte) error {
	expected, err := root.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = createLayoutSnapshot(root, path, actual)
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		expected, err = root.ReadFile(path)
	}
	if err != nil {
		return err
	}
	if bytes.Equal(expected, actual) {
		return nil
	}
	return layoutDifference(path, string(expected), string(actual))
}

func createLayoutSnapshot(root *os.Root, path string, actual []byte) error {
	if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(actual)
	if err = errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, root.Remove(path))
	}
	return nil
}

func layoutDifference(path, expected, actual string) error {
	oldLines, newLines := strings.Split(expected, "\n"), strings.Split(actual, "\n")
	for i := range min(len(oldLines), len(newLines)) {
		if oldLines[i] != newLines[i] {
			return fmt.Errorf("%w: %s:%d\n  want: %s\n   got: %s", errLayoutSnapshotChanged, path, i+1, oldLines[i], newLines[i])
		}
	}
	return fmt.Errorf("%w: %s has %d lines, drew %d", errLayoutSnapshotChanged, path, len(oldLines), len(newLines))
}

func openLayoutRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return root
}

func TestDrawnSnapshotReplacement(t *testing.T) {
	const name = "title"
	path := layoutFixturePath("screens", name)
	original, err := os.ReadFile(filepath.Join(layoutFixtureDir, path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	files := openLayoutRoot(t, "../../../..").FS()
	ui := englishInterface(t)
	font := loadLayoutFont(t, files)
	resources := newLayoutResources(t, files, checkoutPictures(t), font)
	scenes := layoutScreens(t, ui)
	index := slices.IndexFunc(scenes, func(scene layoutScreenCase) bool { return scene.name == name })
	if index < 0 {
		t.Fatalf("missing layout scene %q", name)
	}
	scene := scenes[index]
	if errors.Is(err, fs.ErrNotExist) {
		// The title fixture may itself be the one intentionally removed.
		// Seed the isolated exercise from a fresh draw without writing here.
		original = []byte(drawScreenSnapshot(t, ui, resources, font, scene).String())
		if t.Failed() {
			t.FailNow()
		}
	}
	record := func(t *testing.T, root *os.Root) error {
		t.Helper()
		snapshot := drawScreenSnapshot(t, ui, resources, font, scene)
		if t.Failed() {
			t.FailNow()
		}
		return compareLayoutSnapshot(root, path, []byte(snapshot.String()))
	}

	t.Run("deleted copy is redrawn", func(t *testing.T) {
		root := openLayoutRoot(t, t.TempDir())
		if err := createLayoutSnapshot(root, path, original); err != nil {
			t.Fatal(err)
		}
		if err := root.Remove(path); err != nil {
			t.Fatal(err)
		}

		if err := record(t, root); err != nil {
			t.Fatal(err)
		}

		if got, err := root.ReadFile(path); err != nil || !bytes.Equal(got, original) {
			t.Errorf("replacement differs from the committed title layout: %v", err)
		}
	})
	t.Run("mismatching copy stays intact", func(t *testing.T) {
		root := openLayoutRoot(t, t.TempDir())
		stale := append(bytes.Clone(original), "obsolete drawing\n"...)
		if err := createLayoutSnapshot(root, path, stale); err != nil {
			t.Fatal(err)
		}

		if err := record(t, root); !errors.Is(err, errLayoutSnapshotChanged) {
			t.Fatalf("expected a layout mismatch, got %v", err)
		}

		if got, err := root.ReadFile(path); err != nil || !bytes.Equal(got, stale) {
			t.Errorf("mismatching title layout was not preserved: %v", err)
		}
	})
}

func TestDrawnLayoutSnapshots(t *testing.T) {
	root := openLayoutRoot(t, layoutFixtureDir)
	files := openLayoutRoot(t, "../../../..").FS()
	ui := englishInterface(t)
	font := loadLayoutFont(t, files)
	resources := newLayoutResources(t, files, checkoutPictures(t), font)
	world, menus, _ := scheduledPictureFixtures(t, ui.levels)
	recorded := make(map[string]bool)
	retain := func(t *testing.T, category, name string, snapshot *layoutSnapshot) {
		t.Helper()
		if t.Failed() {
			return
		}
		for name := range snapshot.visiblePictures {
			recorded[name] = true
		}
		if err := compareLayoutSnapshot(root, layoutFixturePath(category, name), []byte(snapshot.String())); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("screens", func(t *testing.T) {
		for _, scene := range layoutScreens(t, ui) {
			t.Run(scene.name, func(t *testing.T) {
				snapshot := drawScreenSnapshot(t, ui, resources, font, scene)

				retain(t, "screens", scene.name, snapshot)
			})
		}
	})
	t.Run("levels", func(t *testing.T) {
		if len(ui.levels.Levels) != 10 {
			t.Fatal("expected ten campaign levels")
		}
		for _, doc := range ui.levels.Levels {
			t.Run(string(doc.Level.ID), func(t *testing.T) {
				var snapshot layoutSnapshot
				for _, section := range doc.Level.Sections {
					data := sectionPictureView(doc, section)
					data.Player.Feces, data.Player.SelectedSocket = 5, "LIM-LA"
					data.World.Tick = 73
					if section.ID == closingCounter {
						data.Entities[0].X = 630
					}
					for _, size := range []int{100, 125, 150} {
						levelUI := layoutInterface(t, ui, size)
						renderer, capture := newLayoutCapture(t, levelUI, resources, font)

						drawLayoutFrame(t, renderer, capture, frameView(t, data))

						if capture.pictures == 0 || !slices.ContainsFunc(capture.texts, func(text capturedText) bool {
							return !text.clipped && strings.HasPrefix(text.value, "Health:")
						}) {
							t.Errorf("%s at %d%%: section did not draw pictures and an unclipped HUD", section.ID, size)
						}
						if size == 100 {
							snapshot.addFrame(fmt.Sprintf("%s · %d%%", section.ID, size), capture)
						}
					}
					recordLevelPictureStates(t, ui, resources, font, doc, section, data, &snapshot)
				}
				retain(t, "levels", string(doc.Level.ID), &snapshot)
			})
		}
		t.Run("live hazard and hold", func(t *testing.T) {
			var snapshot layoutSnapshot
			for _, size := range []int{100, 125, 150} {
				capture := captureLiveMarkers(t, layoutInterface(t, ui, size), resources, font)
				snapshot.addFrame(fmt.Sprintf("hazard telegraph and interaction · %d%%", size), capture)
			}
			retain(t, "levels", "hazard-and-hold", &snapshot)
		})
	})
	checkRecordedPictureSchedule(t, files, recorded)
	for _, inventory := range []bindingFixture{world, menus} {
		for lookup, art := range inventory {
			// The two aftermath text keys identify separate authored placements
			// in the Gate rather than aliases on every appearance of the rig.
			if (lookup.key == "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED" || lookup.key == "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING") && lookup.group != "level-counting-house-gate" {
				continue
			}
			id, proxy, ok := resources.ResolveAsset(lookup.group, lookup.key)
			if !ok || proxy || id != art.id {
				t.Errorf("%s/%s: expected delivered %s, got %q (proxy=%v)", lookup.group, lookup.key, art.id, id, proxy)
			}
			if !recorded[art.id] {
				t.Errorf("scheduled %s not visible in any recorded frame", art.id)
			}
		}
	}
}

func checkRecordedPictureSchedule(t *testing.T, files fs.FS, recorded map[string]bool) {
	t.Helper()
	schedule, err := fs.ReadFile(files, "docs/the-last-receipt/asset-schedule.md")
	if err != nil {
		t.Fatal(err)
	}

	var runtimeRows int
	for _, line := range strings.Split(string(schedule), "\n") {
		fields := strings.Split(line, "|")
		if len(fields) != 12 {
			continue
		}
		id, role := strings.TrimSpace(fields[1]), strings.TrimSpace(fields[6])
		switch role {
		case "runtime":
			runtimeRows++
			if !recorded[id] {
				t.Errorf("schedule requires %s but no frame visibly draws it", id)
			}
		case "reference-only":
			if recorded[id] {
				t.Errorf("reference picture %s appeared in a runtime frame", id)
			}
		}
	}
	if runtimeRows == 0 {
		t.Fatal("no runtime rows read from the picture schedule")
	}
}

func recordLevelPictureStates(t *testing.T, ui *Interface, resources *layoutResources, font layoutFont, doc content.LevelDocument, section content.LevelSection, data session.FrameViewData, snapshot *layoutSnapshot) {
	t.Helper()
	for _, x := range []float64{630, 1180} {
		if x == data.Entities[0].X {
			continue
		}
		data.Entities[0].X = x
		renderer, capture := newLayoutCapture(t, layoutInterface(t, ui, 100), resources, font)
		drawLayoutFrame(t, renderer, capture, frameView(t, data))
		snapshot.addFrame(fmt.Sprintf("%s · camera at %g", section.ID, x), capture)
	}
	for _, object := range doc.Level.Objects {
		if object.Section == section.ID && object.Presentation == stairsReceiver {
			seated := data
			seated.Entities = slices.Clone(data.Entities)
			seated.Entities[0].X = object.Position.X + 45
			seated.Entities = append(seated.Entities, session.EntityView{ID: "seated-graft", Kind: "limb", Variant: "LIM-LA", State: string(session.LimbSeated), X: object.Position.X, Y: object.Position.Y})
			seated.Player.Limbs[0] = false
			renderer, capture := newLayoutCapture(t, layoutInterface(t, ui, 100), resources, font)
			drawLayoutFrame(t, renderer, capture, frameView(t, seated))
			snapshot.addFrame("stairs-work · graft seated in receiver", capture)
		}
		if object.Section != section.ID || (object.Presentation != "TXT-PIER-NINE-ANSEL" && object.Presentation != "TXT-COUNTING-HOUSE-GATE-ANSEL") {
			continue
		}
		data.Entities[0].X = object.Position.X
		data.World.Markers = append(data.World.Markers, session.WorldMarker{Kind: "actor", ID: string(object.ID), TextID: object.Presentation, Key: content.StateFailed})
		renderer, capture := newLayoutCapture(t, layoutInterface(t, ui, 100), resources, font)
		drawLayoutFrame(t, renderer, capture, frameView(t, data))
		snapshot.addFrame(fmt.Sprintf("%s · incapacitated Ansel", section.ID), capture)
	}
}

func captureLiveMarkers(t *testing.T, ui *Interface, resources *layoutResources, font layoutFont) *layoutCapture {
	t.Helper()
	renderer, capture := newLayoutCapture(t, ui, resources, font)
	data := quayFirstFrame(t, ui)
	viewport, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{}
	for _, marker := range []struct {
		id, kind string
		key      content.StateKey
		point    input.Point
	}{
		{id: "guard-sweep", kind: "hazard", key: content.StateTelegraph, point: input.Point{X: 27, Y: 110}},
		{id: "work-terminal", kind: "interact", key: content.StateActive, point: input.Point{X: 27, Y: 110}},
	} {
		anchor, ok := viewport.WorldPoint(t.Context(), marker.point)
		if !ok {
			t.Fatal("marker is outside the viewport")
		}
		entry, ok := ui.texts.Entry(string(marker.key))
		if !ok {
			t.Fatalf("missing marker text %s", marker.key)
		}
		labels = append(labels, entry.Text)
		data.World.Markers = append(data.World.Markers, session.WorldMarker{
			ID: marker.id, Kind: marker.kind, Key: marker.key, Label: entry.Text,
			Bounds: session.WorldRect{X: anchor.X, Y: anchor.Y - 20, Width: 30, Height: 20},
		})
	}
	data.Player.ChannelProgress = .5

	drawLayoutFrame(t, renderer, capture, frameView(t, data))

	for _, label := range labels {
		if !slices.ContainsFunc(capture.texts, func(text capturedText) bool { return !text.clipped && text.value == label }) {
			t.Errorf("live frame lost marker label %q", label)
		}
	}
	return capture
}

func TestPendingLevelSaveKeepsMarkerAndHUDReadable(t *testing.T) {
	files := openLayoutRoot(t, "../../../..").FS()
	ui := englishInterface(t)
	font := loadLayoutFont(t, files)
	resources := newLayoutResources(t, files, checkoutPictures(t), font)
	renderer, capture := newLayoutCapture(t, ui, resources, font)
	data := quayFirstFrame(t, ui)
	viewport, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
	if err != nil {
		t.Fatal(err)
	}
	// A marker here normally draws its label directly across the saving notice.
	anchor, ok := viewport.WorldPoint(t.Context(), input.Point{X: 1092, Y: 718})
	if !ok {
		t.Fatal("marker anchor is outside the play view")
	}
	const label = "Toll gate"
	data.World.Markers = append(data.World.Markers, session.WorldMarker{
		ID: "toll", Kind: "gate", Label: label,
		Bounds: session.WorldRect{X: anchor.X, Y: anchor.Y - 12, Width: 12, Height: 12},
	})
	data.State, data.Save = session.StateSaving, session.SavePending

	drawLayoutFrame(t, renderer, capture, frameView(t, data))

	for _, text := range []string{label, "Health: 100/100", "Saving…"} {
		if !slices.ContainsFunc(capture.texts, func(drawn capturedText) bool { return drawn.value == text }) {
			t.Errorf("pending save did not draw %q", text)
		}
	}
}

func layoutInterface(t *testing.T, base *Interface, size int) *Interface {
	t.Helper()
	values := settings.Defaults(t.Context())
	values.Interface.TextSize = size
	// The catalogue, level documents and sampler's binding inventory are
	// read-only here. Each frame sequence starts with independent UI state.
	return &Interface{
		texts: base.texts, levels: base.levels, campaign: base.campaign, sampler: base.sampler,
		values: values, draft: values.Clone(t.Context()),
	}
}

type layoutScreenCase struct {
	name        string
	view        session.FrameView
	prior       session.FrameView
	retainPrior bool
	adult       bool
	section     string
	tab         int
	recovery    NativeRecovery
	windowed    bool
	pages       bool
	want        string
}

func layoutScreens(t *testing.T, ui *Interface) []layoutScreenCase {
	t.Helper()
	owner, err := campaign.New(t.Context(), ui.campaign)
	if err != nil {
		t.Fatal(err)
	}
	progress := menuProgressBefore(t, ui, owner, content.LevelCountingHouseGate)
	service, _, paused := loadMenuSession(t, ui, owner, progress)
	ledger := menuFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: "open_ledger"}}})
	title := frameView(t, session.FrameViewData{State: session.StateTitle})
	withSave := func(data session.FrameViewData) session.FrameView {
		view, viewErr := session.NewFrameView(t.Context(), data, progress, "00000000-0000-4000-8000-000000000001", 5)
		if viewErr != nil {
			t.Fatal(viewErr)
		}
		return view
	}
	evidence := paused.Data(t.Context())
	for _, observation := range progress.Data(t.Context()).Observations {
		evidence.Menu = append(evidence.Menu, session.MenuItem{Action: session.RereadObservation, Target: string(observation.ID)})
	}
	quay := quayFirstFrame(t, ui)
	hud := quay
	hud.Player.Health = 17
	hud.Player.Limbs = [4]bool{true, false, true, false}
	hud.Player.RegrownLimbs = [4]bool{true, false, false, false}
	hud.Player.RejectionKey = content.RejectionRegenEvidence
	hud.Save = session.SaveConfirmed
	hud.Texts = []session.TextView{{ID: "CAP-WARN-ENEMY", Direction: "left"}, {ID: "CAP-HURT"}}
	if len(ui.levels.Bosses) == 0 {
		t.Fatal("missing campaign boss definition")
	}
	hud.Boss = session.BossView{ID: ui.levels.Bosses[0].ID, Phase: 2, Health: 67, MaximumHealth: 100, Thresholds: []int{75, 35}, Protected: true}
	closingIndex := slices.IndexFunc(ui.levels.Levels, func(doc content.LevelDocument) bool { return doc.Level.ID == content.LevelClosingSeal })
	if closingIndex < 0 {
		t.Fatal("closing level not found")
	}
	closing := ui.levels.Levels[closingIndex]
	sectionIndex := slices.IndexFunc(closing.Level.Sections, func(section content.LevelSection) bool { return section.ID == closingCounter })
	if sectionIndex < 0 {
		t.Fatal("closing counter not found")
	}
	ending := sectionPictureView(closing, closing.Level.Sections[sectionIndex])
	ending.State, ending.Entities[0].X = session.StateEnd, 630
	dead := quay
	dead.State = session.StateDead
	pause := quay
	pause.State = session.StatePause
	pause.Menu = []session.MenuItem{
		{Action: session.RecoverLimbs},
		{Action: session.RereadObservation, Label: "Freight — Lantern Quay", Target: string(content.ObservationBrassStairs)},
	}
	scene := func(kind content.SceneUnitKind, cue session.TextView) session.FrameView {
		data := quay
		data.State = session.StateScene
		data.Scene = session.SceneView{Paused: true, Kind: kind, CanSkip: true}
		data.Texts = []session.TextView{cue}
		return frameView(t, data)
	}
	return []layoutScreenCase{
		{name: "content-notice", view: title, want: "18+"},
		{name: "settings-content-notice", view: title, adult: true, section: "content", want: "18+"},
		{name: "title", view: frameView(t, session.FrameViewData{State: session.StateTitle, TitleEmpty: true}), adult: true, want: "New Game"},
		{name: "title-checking-save", adult: true, view: frameView(t, session.FrameViewData{State: session.StateTitle, TitleLoading: true}), want: "Checking save"},
		{name: "title-saved-summary", adult: true, view: withSave(session.FrameViewData{State: session.StateTitle}), want: "Saved tickets"},
		{name: "title-save-unavailable", adult: true, view: frameView(t, session.FrameViewData{State: session.StateTitle, TitleUnavailable: true}), want: "Save information is unavailable"},
		{name: "settings", view: title, adult: true, section: "settings", tab: -1, want: "Settings"},
		{name: "settings-display", view: title, adult: true, section: "settings", windowed: true, want: "Display"},
		{name: "settings-audio", view: title, adult: true, section: "settings", tab: 1, want: "Audio"},
		{name: "settings-interface", view: title, adult: true, section: "settings", tab: 2, want: "Interface"},
		{name: "settings-accessibility", view: title, adult: true, section: "settings", tab: 3, want: "Accessibility"},
		{name: "settings-controls", view: paused, section: "settings", tab: 4, want: "Controls"},
		{name: "settings-saving", view: title, adult: true, section: "settings", tab: 4, recovery: NativeRecovery{Saving: true}, want: "Saving…"},
		{name: "journal", view: withSave(pause), section: "journal", want: "Journal"},
		{name: "pause", view: withSave(pause), want: "Saved tickets"},
		{name: "ledger", view: ledger, pages: true, want: "Freight"},
		{name: "evidence-empty", view: frameView(t, session.FrameViewData{State: session.StatePause}), section: "evidence", want: "Recorded evidence"},
		{name: "evidence", view: withSave(evidence), section: "evidence", want: "K03"},
		{name: "active-hud", view: frameView(t, hud), want: "Phase:"},
		{name: "dialogue", view: scene(content.UnitDialogue, session.TextView{Kind: content.UnitDialogue, Speaker: "CHR-SOL", Text: strings.Repeat("I kept waiting for the office. ", 12)}), pages: true, want: "Sol:"},
		{name: "perceived-sound", view: scene(content.UnitCaption, session.TextView{Kind: content.UnitCaption, Perceiver: "CHR-SOL", Text: "One knock. A pause. Two knocks."}), want: "Sol — One knock."},
		{name: "document", view: scene(content.UnitDocument, session.TextView{Kind: content.UnitDocument, ID: "TUT-LANTERN-QUAY-REMOVE"}), pages: true, want: "Continue"},
		{name: "evidence-card", view: scene(content.UnitEvidence, session.TextView{Kind: content.UnitEvidence, ID: "TXT-BRASS-STAIRS-EVIDENCE", Evidence: "K1"}), want: "K1"},
		{name: "vault-comparison", view: scene(content.UnitDocument, session.TextView{Kind: content.UnitDocument, ID: "TXT-VAULT-THREE-DOCUMENTS"}), pages: true, want: "Continue"},
		{name: "confirm-new-game", adult: true, view: withSave(session.FrameViewData{State: session.StateTitle, Confirmation: "new_game", Warning: "Start a new game and replace the saved campaign?"}), want: "Start New Game"},
		{name: "confirm-checkpoint", view: withSave(session.FrameViewData{State: session.StatePause, Confirmation: "return_checkpoint", Warning: "Return to the saved checkpoint. Uncertified attempt work resets."}), want: "Restart Checkpoint"},
		{name: "confirm-discard", view: withSave(session.FrameViewData{State: session.StateError, Confirmation: "reload_saved", Pending: session.PendingEvent{Label: "t-freight-quay"}}), want: "Freight"},
		{name: "saving", adult: true, view: frameView(t, session.FrameViewData{State: session.StateSaving, Save: session.SavePending}), prior: title, retainPrior: true, want: "Saving…"},
		{name: "restoring", view: withSave(session.FrameViewData{State: session.StateRestoring}), want: "Saved tickets"},
		{name: "restoration-ready", view: withSave(session.FrameViewData{State: session.StatePause, RestorationReady: true}), want: "Recovery complete"},
		{name: "death", view: withSave(dead), want: "Retry"},
		{name: "save-failure", view: withSave(session.FrameViewData{State: session.StateError, Error: session.StorageFull, Pending: session.PendingEvent{Label: "t-freight-quay"}, Choices: []session.RecoveryChoice{session.RetrySave, session.ReloadSaved, session.ExitUnsaved}}), want: "Not enough space"},
		{name: "save-revision", view: frameView(t, session.FrameViewData{State: session.StateError, Error: session.SaveCorrupt, Choices: []session.RecoveryChoice{session.ChooseOlder, session.NewCampaign, session.ExitGame}, Candidates: []session.RecoveryCandidate{{Anchor: "quay-start", Credits: 1, Revision: 3, UnknownDifference: true}}}), want: "Difference unknown"},
		{name: "save-revisions-invalid", view: frameView(t, session.FrameViewData{State: session.StateError, Error: session.SaveCorrupt, BothRevisionsInvalid: true, Choices: []session.RecoveryChoice{session.NewCampaign, session.ExitGame}}), want: "New game"},
		{name: "graphics-recovery", view: frameView(t, session.FrameViewData{State: session.StateError, Error: session.GraphicsUnavailable, Choices: []session.RecoveryChoice{session.ExitGame}}), want: "Quit"},
		{name: "settings-recovery", view: title, recovery: NativeRecovery{Kind: RecoverySettings, Code: session.StorageFull, SaveFailed: true}, want: "Not enough space"},
		{name: "settings-load-recovery", view: title, recovery: NativeRecovery{Kind: RecoverySettings, Code: session.StorageDenied}, want: "Settings"},
		{name: "settings-pending", view: title, recovery: NativeRecovery{Kind: RecoverySettings, Pending: true}, want: "Saving…"},
		{name: "settings-retained-pending", view: title, prior: title, retainPrior: true, adult: true, section: "settings", tab: 2, recovery: NativeRecovery{Kind: RecoverySettings, Pending: true, RetainMenu: true}, want: "Saving…"},
		{name: "audio-recovery", view: title, recovery: NativeRecovery{Kind: RecoveryAudio, Code: session.AudioUnavailable}, want: "Audio is unavailable"},
		{name: "ending", view: frameView(t, ending), want: "Campaign complete"},
	}
}

func layoutFixturePath(category, name string) string {
	return filepath.Join(category, name+".txt")
}

func drawScreenSnapshot(t *testing.T, ui *Interface, resources *layoutResources, font layoutFont, scene layoutScreenCase) *layoutSnapshot {
	t.Helper()
	var snapshot layoutSnapshot
	for _, size := range []int{100, 125, 150} {
		menu := layoutInterface(t, ui, size)
		captureLayoutScreen(t, menu, resources, font, scene, size, &snapshot)
	}
	return &snapshot
}

func captureLayoutScreen(t *testing.T, ui *Interface, resources *layoutResources, font layoutFont, scene layoutScreenCase, size int, snapshot *layoutSnapshot) {
	t.Helper()
	ui.adultSeen, ui.section, ui.settingsTab = scene.adult, scene.section, scene.tab
	ui.SetWindowedRecovery(scene.windowed)
	renderer, capture := newLayoutCapture(t, ui, resources, font)
	focusView := scene.view
	if scene.retainPrior {
		focusView = scene.prior
	} else if err := ui.SetNativeRecovery(t.Context(), scene.recovery); err != nil {
		t.Fatal(err)
	}
	screen, err := ui.Plan(t.Context(), focusView)
	if err != nil {
		t.Fatal(err)
	}
	var initial []string
	for offset := range max(1, len(screen.Items)) {
		index := (screen.Focus + offset) % max(1, len(screen.Items))
		if offset > 0 && !ui.SetFocus(screen, index) {
			t.Fatalf("%d%%: cannot select item %d", size, index)
		}
		if scene.retainPrior {
			if err := ui.SetNativeRecovery(t.Context(), NativeRecovery{}); err != nil {
				t.Fatal(err)
			}
			drawLayoutFrame(t, renderer, capture, scene.prior)
			if err := ui.SetNativeRecovery(t.Context(), scene.recovery); err != nil {
				t.Fatal(err)
			}
		}
		drawLayoutFrame(t, renderer, capture, scene.view)
		checkDrawnFocus(t, capture, screen.Items, index)
		if offset == 0 {
			initial = drawnWords(capture.texts)
		}
		if offset == 0 || index == len(screen.Items)-1 {
			snapshot.addFrame(fmt.Sprintf("%d%% · focus %d", size, index), capture)
		}
	}
	if !strings.Contains(strings.Join(initial, " "), scene.want) {
		t.Errorf("%d%%: expected %q on opening frame, got %v", size, scene.want, initial)
	}
	if !scene.pages {
		return
	}
	ui.SetFocus(screen, 0)
	for page := 1; ; page++ {
		drawLayoutFrame(t, renderer, capture, scene.view)
		if !slices.ContainsFunc(capture.texts, func(text capturedText) bool {
			return strings.HasPrefix(text.value, fmt.Sprintf("Page %d/", page))
		}) {
			break
		}
		checkDrawnFocus(t, capture, screen.Items, 0)
		if screen.panel != "" {
			for _, text := range capture.texts {
				if strings.HasPrefix(text.value, "Page ") && text.ink.Y+text.ink.Height > 696 {
					t.Errorf("page control %q falls below the panel: %s", text.value, layoutRect(text.ink))
				}
			}
		}
		if page > 1 {
			snapshot.addFrame(fmt.Sprintf("%d%% · details page %d", size, page), capture)
		}
		if slices.ContainsFunc(capture.texts, func(text capturedText) bool {
			return strings.HasPrefix(text.value, fmt.Sprintf("Page %d/%d ", page, page))
		}) {
			break
		}
		ui.ScrollDetails(1)
		if page >= 128 {
			t.Fatal("document did not terminate")
		}
	}
}

func drawnWords(texts []capturedText) []string {
	var words []string
	for _, text := range texts {
		words = append(words, strings.Fields(text.value)...)
	}
	return words
}

func checkDrawnFocus(t *testing.T, capture *layoutCapture, items []Item, index int) {
	t.Helper()
	if len(items) == 0 {
		return
	}
	item := items[index]
	label := item.Label
	if item.DisabledReason != "" {
		label += " — " + item.DisabledReason
	}
	var marked []capturedText
	for _, text := range capture.texts {
		if text.focus {
			marked = append(marked, text)
		}
	}
	if got := strings.Join(drawnWords(marked), " "); got != strings.Join(strings.Fields(label), " ") {
		t.Errorf("selected item %d is not fully visible and marked: got %q, want %q", index, got, label)
	}
}

func drawLayoutFrame(t *testing.T, renderer *Renderer, capture *layoutCapture, view session.FrameView) {
	t.Helper()
	capture.trace, capture.clips = capture.trace[:0], capture.clips[:0]
	capture.texts, capture.outlines = capture.texts[:0], capture.outlines[:0]
	capture.pictures = 0
	_, err := renderer.Draw(t.Context(), view, 1280, 720, 0, renderer.interfaceUI.values.Accessibility)
	if err != nil {
		t.Fatal(err)
	}
	if capture.clipped || len(capture.trace) == 0 {
		t.Fatal("incomplete frame at the graphics boundary")
	}
}
