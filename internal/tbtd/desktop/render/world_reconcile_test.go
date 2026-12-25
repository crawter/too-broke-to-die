// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/levels"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ renderResources = (*worldResources)(nil)

func worldPresentationBindings(t *testing.T) *content.AssetBindings {
	t.Helper()
	manifest, err := content.GenerateManifest(t.Context(), os.DirFS("../../../.."))
	if err != nil {
		t.Fatal(err)
	}
	bindings, err := content.NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	return bindings
}

func TestDirectedLevelWithoutLegacyBackground(t *testing.T) {
	for _, test := range []struct {
		name     string
		location content.LocationID
		invalid  bool
	}{
		{name: "bound level", location: content.LevelLanternQuay},
		{name: "unknown level", location: "unavailable-level", invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			data := quayFirstFrame(t, ui)
			data.World.Location = test.location
			bindings := worldPresentationBindings(t)

			frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
			if test.invalid {
				if !content.ErrInvalid.Has(err) {
					t.Fatalf("unknown level accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			if interfaceOnly(data) || data.World.Background != "" || frame.items[0].art.id != "bg-quay-back" {
				t.Fatalf("active level did not use its explicit backdrop: %+v", frame.items[0])
			}
			if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
				return item.layer == layerTerrain && item.art.id == "terrain-quay"
			}) {
				t.Fatal("level terrain binding was not consumed")
			}
		})
	}
}

func TestActiveLevelRenderingBoundaryWithoutDisplay(t *testing.T) {
	unavailable := errors.New("font unavailable")
	for _, test := range []struct {
		name        string
		resourceErr error
		released    bool
	}{
		{name: "valid level without legacy background"},
		{name: "released tutorial strap", released: true},
		{name: "resource failure", resourceErr: unavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			renderer, ui, surface := worldDrawingFixture(t, test.resourceErr)
			data := quayFirstFrame(t, ui)
			data.World.TutorialStrapReleased = test.released
			view := frameView(t, data)

			viewport, err := renderer.Draw(t.Context(), view, 1280, 720, 0, ui.values.Accessibility)
			if err != nil && test.resourceErr == nil {
				t.Fatal(err)
			}

			if !errors.Is(err, test.resourceErr) {
				t.Fatalf("resource failure was not preserved: %v", err)
			}
			gradedBackdrop := rl.Color{R: 30, G: 58, B: 64, A: 255}
			if test.resourceErr == nil && (viewport.Width != 1280 || surface.colorAt(1270, 10) != gradedBackdrop || len(surface.texts) == 0) {
				t.Fatal("active Draw did not paint the bound level and HUD without a legacy background")
			}
			if slices.Contains(surface.texts, "DEV PROXY ART") {
				t.Fatal("missing assets must not put a development label over the game")
			}
			if test.resourceErr == nil && (surface.colorAt(407, 443) == paper) == test.released {
				t.Fatal("drawn strap did not follow the published tutorial release")
			}
		})
	}
}

func TestInterfaceWithoutAcceptedPicturesDoesNotDrawDevelopmentLabel(t *testing.T) {
	renderer, ui, surface := worldDrawingFixture(t, nil)
	data := session.FrameViewData{State: session.StateTitle}

	_, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
	if err != nil {
		t.Fatal(err)
	}

	if len(surface.texts) == 0 || slices.Contains(surface.texts, "DEV PROXY ART") {
		t.Fatal("the title must draw usable text without a development label")
	}
}

func TestDirectedEncounterWarningsConsumePublishedGeometry(t *testing.T) {
	for _, test := range []struct {
		name       string
		dangerKey  content.StateKey
		relayKey   content.StateKey
		wantDanger markerShape
		wantRelay  markerShape
	}{
		{name: "preparing", dangerKey: content.StateTelegraph, relayKey: content.StateProtected, wantDanger: shapeSerrated, wantRelay: shapeRelay},
		{name: "active and relay disabled", dangerKey: content.StateActive, relayKey: content.StateDefeated, wantDanger: shapeActive, wantRelay: shapeSaved},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, documents := directedFixture()
			warning := session.WorldRect{X: 120, Y: 30, Width: 230, Height: 160}
			relay := session.WorldRect{X: 400, Y: 0, Width: 20, Height: 40}
			data.World.Markers = []session.WorldMarker{
				{ID: "b-rook:danger:0", Kind: "danger", Key: test.dangerKey, Bounds: warning},
				{ID: "relay", Kind: "relay", Key: test.relayKey, Bounds: relay},
			}

			frame, err := directedPlan(t.Context(), data, documents, nil)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
				return item.layer == layerEssential && item.marker.shape == test.wantDanger && item.marker.bounds == warning
			}) || !slices.ContainsFunc(frame.items, func(item directedItem) bool {
				return item.layer == layerEssential && item.marker.shape == test.wantRelay && item.marker.bounds == relay
			}) {
				t.Fatal("published danger and relay states lack distinct geometry")
			}
		})
	}
}

func TestImmunityOutlineDrawingWithoutDisplay(t *testing.T) {
	for _, test := range []struct {
		name     string
		contrast bool
	}{
		{name: "standard"},
		{name: "high contrast", contrast: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			surface := &worldSurface{}
			viewport := Camera{X: 640, Y: 360}.Viewport(1280, 720)
			viewport.Zoom = 1
			marker := session.WorldMarker{Kind: "immune", Key: content.StateProtected, Bounds: session.WorldRect{X: 100, Y: 100, Width: 120, Height: 100}}
			item := drawItem{shape: markerFor(marker), bounds: marker.Bounds}

			drawMarkerOn(surface.api(), viewport, rl.Font{}, item, test.contrast)

			if surface.colorAt(160, 570) != rl.Black || surface.colorAt(160, 520) != rl.Black {
				t.Fatal("immunity painted a crossed or filled rectangle")
			}
			for _, point := range [][2]float64{{220, 570}, {100, 570}, {190, 613}, {130, 527}} {
				if surface.colorAt(point[0], point[1]) != paper {
					t.Fatalf("immunity outline missing at %v", point)
				}
			}
		})
	}
}

func TestDirectedReticleDrawingWithoutDisplay(t *testing.T) {
	for _, test := range []struct {
		name          string
		width, height int
		aim           session.AimView
		x, y          float64
		want          rl.Color
	}{
		{name: "mouse over health row", width: 1280, height: 720, aim: session.AimView{Visible: true, Reticle: session.ReticleInput{Pointer: true, Visible: true, X: 100, Y: 35}}, x: 100, y: 35, want: rl.White},
		{name: "letterboxed mouse over health row", width: 1600, height: 1200, aim: session.AimView{Visible: true, Reticle: session.ReticleInput{Pointer: true, Visible: true, X: 100, Y: 35}}, x: 125, y: 193.75, want: rl.White},
		{name: "controller", width: 1280, height: 720, aim: session.AimView{Visible: true, Direction: session.Point{X: 1}}, x: 551, y: 474.75, want: rl.White},
		{name: "letterboxed controller", width: 1600, height: 1200, aim: session.AimView{Visible: true, Direction: session.Point{X: 1}}, x: 688.75, y: 743.4375, want: rl.White},
		{name: "hidden pointer", width: 1280, height: 720, aim: session.AimView{Visible: true, Reticle: session.ReticleInput{Pointer: true, X: 100, Y: 35}}, x: 100, y: 35, want: ink},
	} {
		t.Run(test.name, func(t *testing.T) {
			renderer, ui, surface := worldDrawingFixture(t, nil)
			data := quayFirstFrame(t, ui)
			data.Aim = test.aim
			view := frameView(t, data)

			_, err := renderer.Draw(t.Context(), view, test.width, test.height, 0, ui.values.Accessibility)
			if err != nil {
				t.Fatal(err)
			}

			if surface.colorAt(test.x, test.y) != test.want {
				t.Fatalf("reticle visibility at published screen position: got %v, want %v", surface.colorAt(test.x, test.y), test.want)
			}
		})
	}
}

func TestBossHUDUsesPublishedAuthoredThresholds(t *testing.T) {
	for _, test := range []struct {
		name       string
		thresholds []int
		want       string
		notches    []int
		invalid    bool
	}{
		{name: "Rook", thresholds: []int{80, 40}, want: "Phase thresholds: 80, 40 / 120", notches: []int{733, 547}},
		{name: "different authored health", thresholds: []int{90, 30}, want: "Phase thresholds: 90, 30 / 120", notches: []int{780, 500}},
		{name: "absent"},
		{name: "zero", thresholds: []int{80, 0}, invalid: true},
		{name: "above maximum", thresholds: []int{121, 40}, invalid: true},
		{name: "duplicate", thresholds: []int{80, 80}, invalid: true},
		{name: "ascending", thresholds: []int{40, 80}, invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			data := session.FrameViewData{State: session.StateActive, Boss: session.BossView{ID: content.BossRook, Health: 100, MaximumHealth: 120, Phase: 1, Protected: true, Thresholds: test.thresholds}}

			boss, _, err := ui.hudExtras(t.Context(), data)
			if test.invalid {
				if !content.ErrInvalid.Has(err) {
					t.Fatalf("invalid published thresholds accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			if test.want != "" && !slices.Contains(boss, test.want) {
				t.Fatalf("authored values missing: %v", boss)
			}
			_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
			renderer, surface, _ := interfaceDrawingFixture(t, ui, bindings, resources)
			if drawErr := renderer.drawInterface(t.Context(), frameView(t, data), Camera{}.Viewport(1280, 720)); drawErr != nil {
				t.Fatal(drawErr)
			}
			if !slices.Contains(surface.texts, "100 / 120") {
				t.Fatalf("boss meter lost its numbers: %v", surface.texts)
			}
			for i := range 20 {
				want := ink
				if i < 17 {
					want = lamp
				}
				if got := surface.colorAt(float64(373+28*i), 32); got != want {
					t.Errorf("health segment %d: %v, want %v", i, got, want)
				}
			}
			for x := 360; x < 920; x++ {
				want := slices.ContainsFunc(test.notches, func(notch int) bool { return x >= notch-1 && x <= notch+1 })
				if surface.colorAt(float64(x), 28) == paper && !want {
					t.Errorf("unexpected threshold notch at x=%d", x)
				}
			}
			for _, x := range test.notches {
				if surface.colorAt(float64(x), 28) != paper {
					t.Errorf("missing threshold notch at x=%d", x)
				}
			}
			if test.want == "" && len(boss) != 2 {
				t.Fatalf("thresholds invented: %v", boss)
			}
			if strings.Contains(strings.Join(boss, " "), "70%") || strings.Contains(strings.Join(boss, " "), "35%") {
				t.Fatal("fixed percentage thresholds retained")
			}
		})
	}
}

func TestBossThresholdHUDLayoutWhenMuted(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	ui.values.Interface.TextSize = 150
	data := session.FrameViewData{Boss: session.BossView{ID: content.BossRook, Health: 100, MaximumHealth: 120, Phase: 1, Protected: true, Thresholds: []int{80, 40}}}
	boss, _, err := ui.hudExtras(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}

	rows, err := ui.ActiveLayout(t.Context(), Screen{Boss: boss}, nil, nil, measuredEnglish)
	if err != nil {
		t.Fatal(err)
	}

	assertReadableRows(t, rows, 36)
	var text []string
	for _, row := range rows {
		text = append(text, row.Text)
	}
	if !strings.Contains(strings.Join(text, " "), "Phase thresholds: 80, 40 / 120") {
		t.Fatalf("authored thresholds are not on the visible HUD page: %v", text)
	}
}

func TestDirectedCommittedRookUsesActorPresentationBinding(t *testing.T) {
	ui := englishInterface(t)
	bindings, _ := scheduledPictures(t, ui.levels)
	data := session.FrameViewData{
		State: session.StateActive,
		World: session.WorldView{Location: content.LevelCountingHouseGate, Encounter: "gate-passage", Fraction: 1, Markers: []session.WorldMarker{
			{ID: "gate-rook-winded", Kind: "actor", Key: content.StateWaiting, TextID: "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED", Bounds: session.WorldRect{X: 250}},
		}},
		Entities: []session.EntityView{{ID: "player", Kind: "player", X: 80}},
	}
	withoutActor := data
	withoutActor.World.Markers = nil

	frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(frame.items, func(item directedItem) bool { return item.key == "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED" })
	if index < 0 {
		t.Fatal("published post-fight actor omitted")
	}
	rook := frame.items[index]
	parts := directedRigParts(rook)
	before, err := directedPlan(t.Context(), withoutActor, ui.levels, bindings)
	if err != nil {
		t.Fatal(err)
	}

	if rook.actor != actorRook || rook.art.id != "char-rook-core" || rook.art.proxy {
		t.Fatalf("placed presentation lost its scoped Rook binding: %+v", rook)
	}
	if !slices.ContainsFunc(parts, func(part rigPart) bool { return part.slot == slotWrit }) || slices.ContainsFunc(parts, func(part rigPart) bool { return part.slot == slotHook }) {
		t.Fatal("winded Rook must hold the writ, with the hook separately placed")
	}
	if !slices.ContainsFunc(parts, func(part rigPart) bool { return part.slot == slotHead && part.bounds.Y < 40 }) {
		t.Fatal("winded Rook retained the standing posture")
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.prop == propRestingHook && item.art.id == "prop-rook-hook" && item.bounds.X+item.bounds.Width+48 < rook.bounds.X
	}) {
		t.Fatal("separately bound resting hook is not out of reach")
	}
	if slices.ContainsFunc(before.items, func(item directedItem) bool { return item.actor == actorRook }) {
		t.Fatal("post-fight actor appeared without published presence")
	}
	posed := worldPictures(t.Context(), frame, bindings, data, false)
	var hooks, writs int
	for _, item := range posed {
		if item.art.id == "prop-rook-hook" && !item.art.proxy {
			hooks++
			if item.bounds.X+item.bounds.Width+48 >= rook.bounds.X || item.angle == 0 {
				t.Fatal("pictured hook is not resting out of reach")
			}
		}
		if item.layer == layerActor && item.writ && item.art.id == "" {
			writs++
		}
	}
	if hooks != 1 || writs != 1 {
		t.Fatalf("winded composition drew %d hooks and %d writs", hooks, writs)
	}
}

func TestDirectedActorMarkerPresentationOverridesObjectKey(t *testing.T) {
	data, documents := directedFixture()
	documents.Levels[0].Level.Objects = []content.LevelObject{{ID: "placed-person", Section: "quay-dock", Role: content.RoleActor, Presentation: "TXT-OTHER", Bounds: content.Rect{Width: 28, Height: 64}}}
	data.World.Markers = []session.WorldMarker{{ID: "placed-person", Kind: "actor", TextID: "TXT-PIER-NINE-ANSEL", Key: content.StateRefuge, Bounds: session.WorldRect{X: 300}}}
	resolver := bindingFixture{{group: "level-lantern-quay", key: "TXT-PIER-NINE-ANSEL"}: {id: "char-ansel-core", proxy: true}}

	frame, err := directedPlan(t.Context(), data, documents, resolver)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.actor == actorAnsel && item.art.id == "char-ansel-core" && item.key == "TXT-PIER-NINE-ANSEL"
	}) {
		t.Fatal("actor marker TextID was ignored in favor of an object or state binding")
	}
}

func TestDirectedAnselRefugeAndGrilleAreSeparate(t *testing.T) {
	ui := englishInterface(t)
	bindings := worldPresentationBindings(t)
	data := session.FrameViewData{
		State: session.StateActive,
		World: session.WorldView{Location: content.LevelCountingHouseGate, Encounter: "gate-passage", Fraction: 1, Markers: []session.WorldMarker{
			{ID: "gate-ansel", Kind: "actor", Key: content.StateRefuge, TextID: "TXT-COUNTING-HOUSE-GATE-ANSEL", Bounds: session.WorldRect{X: 820}},
		}},
		Entities: []session.EntityView{{ID: "player", Kind: "player", X: 80}},
	}

	frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.actor == actorAnsel && item.state == content.StateRefuge && item.art.id == "char-ansel-core"
	}) {
		t.Fatal("Ansel at refuge resolved by state instead of actor identity")
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.layer == layerEssential && item.marker.shape == shapeDotted && item.marker.bounds == (session.WorldRect{X: 780, Width: 100, Height: 120})
	}) {
		t.Fatal("refuge has no independent dotted boundary")
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.role == content.RoleGate && item.bounds.X == 400 && item.actor == ""
	}) {
		t.Fatal("service grille was replaced by the refuge actor or boundary")
	}
}

func TestScheduledCrateTracksItsPublishedObjectBounds(t *testing.T) {
	ui := englishInterface(t)
	bindings, _ := scheduledPictures(t, ui.levels)
	bounds := session.WorldRect{X: 952, Width: 40, Height: 40}
	data := session.FrameViewData{
		World: session.WorldView{Location: content.LevelLanternQuay, Encounter: "quay-freight", Fraction: 1, Markers: []session.WorldMarker{
			{ID: "quay-crate:object", Kind: "object", Key: content.StateActive, TextID: "TXT-LANTERN-QUAY-CRATE", Bounds: bounds},
		}},
		Entities: []session.EntityView{{ID: "quay-crate", Kind: "TROLLEY", X: 760}},
	}

	frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
	if err != nil {
		t.Fatal(err)
	}
	pictures := worldPictures(t.Context(), frame, bindings, data, false)

	if !slices.ContainsFunc(pictures, func(item directedItem) bool {
		return item.art.id == "item-crate-sealed" && !item.art.proxy && item.bounds == bounds
	}) {
		t.Fatal("crate art did not reach its live delivery position")
	}
}

func TestTutorialStrapConnectsCrateToPublishedCollar(t *testing.T) {
	for _, test := range []struct {
		name     string
		released bool
		noPlayer bool
		invalid  bool
	}{
		{name: "caught"},
		{name: "released", released: true},
		{name: "missing collar", noPlayer: true, invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			data := quayFirstFrame(t, ui)
			data.Entities[0].PreviousX, data.Entities[0].X = 80, 100
			data.World.Fraction = .5
			data.World.TutorialStrapReleased = test.released
			if test.noPlayer {
				data.Entities = nil
			}
			bindings := worldPresentationBindings(t)

			frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
			if test.invalid {
				if !content.ErrInvalid.Has(err) {
					t.Fatalf("strap with a missing collar anchor accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			index := slices.IndexFunc(frame.items, func(item directedItem) bool { return item.marker.shape == shapeLine })
			if test.released {
				if index >= 0 {
					t.Fatal("released strap remained attached to Sol")
				}
				return
			}
			if index < 0 {
				t.Fatal("tutorial strap is not line geometry")
			}
			strap := frame.items[index]
			if strap.art.id != "" || !slices.Equal(strap.marker.path, []session.Point{{X: 130, Y: 40}, {X: 104, Y: 46}}) {
				t.Fatalf("strap must connect crate to interpolated collar without a crate texture: %+v", strap)
			}
		})
	}
}

func TestTutorialStrapReleasePublishedAfterRemovalAndRegrowth(t *testing.T) {
	ctx := t.Context()
	route := levels.NewHarness(ctx, t, os.DirFS("../../../.."), levels.NewMemoryStore(ctx))
	route.Start(ctx)
	route.ReadScenes(ctx)
	caught := route.View(ctx)

	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	route.ReadScenes(ctx)
	released := route.View(ctx)
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	route.ReadScenes(ctx)
	regrown := route.View(ctx)

	if caught.World.TutorialStrapReleased || !released.World.TutorialStrapReleased || !regrown.World.TutorialStrapReleased {
		t.Fatal("published tutorial pose did not retain strap release after freeing Sol's coat")
	}
	if regrown.Player.Limbs != [4]bool{true, true, true, true} {
		t.Fatal("route did not exercise the intact body after regeneration")
	}
}

// worldResources substitutes only the native asset boundary, not the renderer.
type worldResources struct {
	err error
}

func (resources *worldResources) Font(ctx context.Context, _ string) (rl.Font, error) {
	if err := ctx.Err(); err != nil {
		return rl.Font{}, err
	}
	return rl.Font{Texture: rl.Texture2D{ID: 1}, CharsCount: 1}, resources.err
}

func (resources *worldResources) Status(ctx context.Context, _ string) (content.AssetStatus, error) {
	return content.AssetProxy, ctx.Err()
}

func (resources *worldResources) Texture(ctx context.Context, _ string) ([]rl.Texture2D, error) {
	return []rl.Texture2D{{ID: 1, Width: 64, Height: 64}}, ctx.Err()
}

func worldDrawingFixture(t *testing.T, resourceErr error) (*Renderer, *Interface, *worldSurface) {
	t.Helper()
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	surface := &worldSurface{}
	renderer, err := newRenderer(t.Context(), &worldResources{err: resourceErr}, surface.api(), func() uint64 { return 1 }, ui, WithAssetResolver(worldPresentationBindings(t)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := renderer.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})
	return renderer, ui, surface
}

type worldPaint struct {
	contains func(float64, float64) bool
	color    rl.Color
}

// worldSurface records graphics primitives and samples their composited coverage.
// Font metrics and glyph availability are controlled external responses; these
// tests establish composition and geometry, not native font rasterization.
type worldSurface struct {
	paints   []worldPaint
	texts    []string
	clip     rl.Rectangle
	clipping bool
}

func (surface *worldSurface) api() graphicsAPI {
	return graphicsAPI{
		line: surface.line,
		softOval: func(center, radii rl.Vector2, color rl.Color) {
			surface.paint(func(x, y float64) bool {
				return math.Hypot((x-float64(center.X))/float64(radii.X), (y-float64(center.Y))/float64(radii.Y)) < 1
			}, color)
		},
		circle: func(center rl.Vector2, radius float32, color rl.Color) {
			surface.paint(func(x, y float64) bool {
				return math.Hypot(x-float64(center.X), y-float64(center.Y)) <= float64(radius)
			}, color)
		},
		ring: func(center rl.Vector2, radius float32, color rl.Color) {
			surface.paint(func(x, y float64) bool {
				return math.Abs(math.Hypot(x-float64(center.X), y-float64(center.Y))-float64(radius)) <= 1
			}, color)
		},
		rectangle: surface.rectangle,
		outline: func(rect rl.Rectangle, thickness float32, color rl.Color) {
			surface.rectangle(rl.Rectangle{X: rect.X, Y: rect.Y, Width: rect.Width, Height: thickness}, color)
			surface.rectangle(rl.Rectangle{X: rect.X, Y: rect.Y + rect.Height - thickness, Width: rect.Width, Height: thickness}, color)
			surface.rectangle(rl.Rectangle{X: rect.X, Y: rect.Y, Width: thickness, Height: rect.Height}, color)
			surface.rectangle(rl.Rectangle{X: rect.X + rect.Width - thickness, Y: rect.Y, Width: thickness, Height: rect.Height}, color)
		},
		texture: func(_ rl.Texture2D, _ rl.Rectangle, destination rl.Rectangle, _ rl.Vector2, _ float32, color rl.Color) {
			surface.rectangle(destination, color)
		},
		text: func(_ rl.Font, text string, _ rl.Vector2, _, _ float32, _ rl.Color) {
			surface.texts = append(surface.texts, text)
		},
		measure: func(_ rl.Font, text string, size, _ float32) rl.Vector2 {
			return rl.Vector2{X: float32(utf8.RuneCountInString(text)) * size * .6, Y: size}
		},
		glyph: func(_ rl.Font, codepoint rune) int32 { return codepoint },
		beginScissor: func(x, y, width, height int32) {
			surface.clip = rl.Rectangle{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)}
			surface.clipping = true
		},
		endScissor: func() { surface.clipping = false },
	}
}

func (surface *worldSurface) paint(contains func(float64, float64) bool, color rl.Color) {
	clip, clipping := surface.clip, surface.clipping
	surface.paints = append(surface.paints, worldPaint{color: color, contains: func(x, y float64) bool {
		return (!clipping || withinWorldRect(clip, x, y)) && contains(x, y)
	}})
}

func (surface *worldSurface) rectangle(rect rl.Rectangle, color rl.Color) {
	surface.paint(func(x, y float64) bool { return withinWorldRect(rect, x, y) }, color)
}

func (surface *worldSurface) line(start, end rl.Vector2, width float32, color rl.Color) {
	dx, dy := float64(end.X-start.X), float64(end.Y-start.Y)
	length := dx*dx + dy*dy
	surface.paint(func(x, y float64) bool {
		fraction := 0.0
		if length > 0 {
			fraction = max(0, min(1, ((x-float64(start.X))*dx+(y-float64(start.Y))*dy)/length))
		}
		return math.Hypot(x-float64(start.X)-fraction*dx, y-float64(start.Y)-fraction*dy) <= float64(width)/2
	}, color)
}

func (surface *worldSurface) colorAt(x, y float64) rl.Color {
	result := rl.Black
	for _, paint := range surface.paints {
		if !paint.contains(x, y) {
			continue
		}
		weight := int(paint.color.A)
		mix := func(under, over uint8) uint8 {
			return uint8((int(under)*(255-weight) + int(over)*weight + 127) / 255)
		}
		result = rl.Color{R: mix(result.R, paint.color.R), G: mix(result.G, paint.color.G), B: mix(result.B, paint.color.B), A: 255}
	}
	return result
}

func withinWorldRect(rect rl.Rectangle, x, y float64) bool {
	return x >= float64(rect.X) && x < float64(rect.X+rect.Width) && y >= float64(rect.Y) && y < float64(rect.Y+rect.Height)
}
