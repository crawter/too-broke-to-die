// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"cmp"
	"context"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

var _ renderResources = (*scheduledResources)(nil)

type scheduledResources struct {
	worldResources
	pictures map[string]rl.Texture2D
}

func (resources *scheduledResources) Status(ctx context.Context, id string) (content.AssetStatus, error) {
	if id == "FONT-NOTO-REGULAR" {
		return content.AssetProxy, ctx.Err()
	}
	if _, ok := resources.pictures[id]; !ok {
		return "", content.ErrInvalid.New("%s: not a runtime picture", id)
	}
	return content.AssetAccepted, ctx.Err()
}

func (resources *scheduledResources) Texture(ctx context.Context, id string) ([]rl.Texture2D, error) {
	picture, ok := resources.pictures[id]
	if !ok {
		return nil, content.ErrInvalid.New("%s: not a runtime picture", id)
	}
	return []rl.Texture2D{picture}, ctx.Err()
}

func scheduledPictures(t *testing.T, levels *content.LevelSet) (bindingFixture, *scheduledResources) {
	t.Helper()
	world, _, resources := scheduledPictureFixtures(t, levels)
	return world, resources
}

func scheduledPictureFixtures(t *testing.T, levels *content.LevelSet) (bindingFixture, bindingFixture, *scheduledResources) {
	t.Helper()
	body, err := os.ReadFile("../../../../docs/the-last-receipt/asset-schedule.md")
	if err != nil {
		t.Fatal(err)
	}
	bindings, uiBindings := bindingFixture{}, bindingFixture{}
	resources := &scheduledResources{pictures: make(map[string]rl.Texture2D)}
	var handle uint32
	for _, line := range strings.Split(string(body), "\n") {
		columns := strings.Split(line, "|")
		if len(columns) < 11 || strings.TrimSpace(columns[6]) != "runtime" {
			continue
		}
		id := strings.TrimSpace(columns[1])
		handle++
		// Unequal source dimensions deliberately differ from the drawing envelopes.
		resources.pictures[id] = rl.Texture2D{ID: handle, Width: 113, Height: 79}
		places := strings.Split(columns[4], ",")
		for _, key := range strings.Split(columns[5], ",") {
			key = strings.TrimSpace(key)
			if strings.HasPrefix(key, "ART-UI-") {
				uiBindings[bindingLookup{group: "shared", key: content.PresentationID(key)}] = resolvedArt{id: id}
			}
		}
		for _, doc := range levels.Levels {
			if !slices.ContainsFunc(places, func(place string) bool {
				place = strings.TrimSpace(place)
				return place == "campaign" || place == string(doc.Level.ID)
			}) {
				continue
			}
			for _, key := range strings.Split(columns[5], ",") {
				key = strings.TrimSpace(key)
				if !strings.HasPrefix(key, "ART-UI-") {
					bindings[bindingLookup{group: string(doc.Level.LoadGroup), key: content.PresentationID(key)}] = resolvedArt{id: id}
				}
			}
		}
	}
	return bindings, uiBindings, resources
}

func sectionPictureView(doc content.LevelDocument, section content.LevelSection) session.FrameViewData {
	floor := session.WorldRect(section.Geometry.Floor)
	data := session.FrameViewData{
		State:        session.StateActive,
		World:        session.WorldView{Location: doc.Level.ID, Encounter: section.ID, Fraction: 1, Terrain: []session.WorldRect{floor}},
		Player:       session.PlayerView{Health: 100, Grounded: true, Facing: 1, Limbs: [4]bool{true, true, true, true}},
		Entities:     []session.EntityView{{ID: "player", Kind: "player", X: 80, Y: floor.Y + floor.Height}},
		ObjectiveKey: doc.Level.Goal,
	}
	for _, rect := range section.Geometry.Solids {
		data.World.Terrain = append(data.World.Terrain, session.WorldRect(rect))
	}
	for _, rect := range section.Geometry.OneWay {
		data.World.Terrain = append(data.World.Terrain, session.WorldRect(rect))
	}
	for _, object := range doc.Level.Objects {
		if object.Role == content.RoleActor && object.Section == section.ID {
			data.Entities = append(data.Entities, session.EntityView{ID: string(object.ID), Kind: "actor", X: object.Position.X, Y: object.Position.Y})
		}
	}
	for _, pickup := range section.Pickups {
		data.World.Markers = append(data.World.Markers, session.WorldMarker{ID: string(pickup.ID), Kind: "pickup", Key: content.StateActive, Bounds: session.WorldRect(pickup.Bounds)})
	}
	return data
}

func TestScheduledPicturesDrawInEveryLevel(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	files := openLayoutRoot(t, "../../../..").FS()
	delivered := newLayoutResources(t, files, checkoutPictures(t), nil)

	t.Run("synthetic proportions", func(t *testing.T) {
		checkCampaignPicturePlacement(t, ui, bindings, bindings, resources, false)
	})
	t.Run("delivered pictures", func(t *testing.T) {
		checkCampaignPicturePlacement(t, ui, delivered, bindings, delivered.scheduledResources, true)
	})
}

func checkCampaignPicturePlacement(t *testing.T, ui *Interface, resolver AssetResolver, bindings bindingFixture, resources *scheduledResources, fullSize bool) {
	t.Helper()
	expected := map[content.LocationID]string{
		content.LevelLanternQuay:       "bg-quay-back terrain-quay terrain-dropthrough char-quay-worker item-crate-sealed char-bailiff-core char-hall-clerk item-console-registry item-terminal-seal item-gate-toll prop-counter char-rook-core prop-rook-hook",
		content.LevelBrassStairs:       "bg-stairs-back terrain-stairs terrain-dropthrough char-rook-core char-bailiff-core item-offering-niche item-switch item-console-registry item-terminal-seal item-rail-cart item-gate-service-pier",
		content.LevelTallyLoft:         "bg-loft-back terrain-loft char-bailiff-core char-wren-sheet char-ansel-core char-ansel-leg item-tally-chest item-target-marked item-console-registry item-terminal-seal item-switch item-weight-plate item-weight-block item-gate-service-pier",
		content.LevelPierNine:          "bg-pier-back terrain-pier char-ansel-core item-gate-pier clue-lock-plate-insert prop-emergency-release item-gate-service-pier item-weight-plate item-switch item-console-registry item-terminal-seal",
		content.LevelCountingHouseGate: "bg-counting-house-gate-back terrain-stairs terrain-hall char-hall-clerk char-rook-core char-wren-sheet char-ansel-core item-relay prop-rook-hook item-pickup-medical item-tally-chest item-gate-service-pier item-weight-block item-weight-plate item-switch item-console-registry item-terminal-seal prop-counter",
		content.LevelSutureAnnex:       "bg-annex-ward-back terrain-hall char-annex-nurse char-ansel-core char-thessaly-sheet item-pickup-medical prop-counter item-gate-service-pier item-weight-block item-weight-plate item-switch",
		content.LevelDrownedPumps:      "bg-pumps-back terrain-pier char-quay-worker char-wren-sheet char-ansel-core item-weight-block item-console-registry item-terminal-seal item-gate-service-pier",
		content.LevelCountingHouseHall: "bg-hall-back terrain-hall terrain-dropthrough char-quay-worker char-hall-clerk char-bailiff-core char-hale-sheet char-rook-core prop-counter",
		content.LevelVault:             "bg-vault-back terrain-hall char-hall-clerk char-wren-sheet char-ansel-core char-thessaly-sheet item-archive-reader item-target-marked item-tally-chest item-weight-plate item-weight-block item-gate-service-pier item-console-registry item-terminal-seal prop-counter",
		content.LevelClosingSeal:       "bg-closing-seal-back terrain-hall char-wren-sheet char-ansel-core char-rook-core char-hall-clerk char-hale-sheet item-seal-panel item-interlock-arm item-relay item-gate-service-pier item-pickup-medical item-tally-chest item-terminal-seal prop-counter",
	}
	if len(ui.levels.Levels) != len(expected) {
		t.Fatal("fixture does not contain the ten campaign levels")
	}
	campaignSeen := make(map[uint32]bool)
	for _, doc := range ui.levels.Levels {
		t.Run(string(doc.Level.ID), func(t *testing.T) {
			surface := &worldSurface{}
			seen := make(map[uint32][]rl.Rectangle)
			drawn := make(map[uint32][]rl.Rectangle)
			graphics := surface.api()
			graphics.texture = func(texture rl.Texture2D, source, dest rl.Rectangle, origin rl.Vector2, _ float32, _ rl.Color) {
				if source.Height <= 0 || source.Width == 0 || dest.Width <= 0 || dest.Height <= 0 || math.Abs(math.Abs(float64(source.Width))/float64(source.Height)-float64(dest.Width)/float64(dest.Height)) > .0001 {
					t.Errorf("texture %d distorted: source %+v, destination %+v", texture.ID, source, dest)
				}
				seen[texture.ID] = append(seen[texture.ID], dest)
				campaignSeen[texture.ID] = true
				dest.X -= origin.X
				dest.Y -= origin.Y
				drawn[texture.ID] = append(drawn[texture.ID], dest)
			}
			renderer, err := newRenderer(t.Context(), resources, graphics, func() uint64 { return 1 }, ui, WithAssetResolver(resolver))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if closeErr := renderer.Close(t.Context()); closeErr != nil {
					t.Error(closeErr)
				}
			})

			for _, section := range doc.Level.Sections {
				data := sectionPictureView(doc, section)
				data.Entities = append(data.Entities, session.EntityView{ID: "flight", Kind: "projectile", X: 200, Y: 75})
				for i, x := range []float64{80, 630, 1180} {
					data.Entities[0].X = x
					data.Player.Facing = 1 - 2*(i%2)
					if section.ID == closingCounter {
						data.Player.Facing = 1
					}
					renderer.camera = Camera{}
					clear(drawn)
					viewport, drawErr := renderer.Draw(t.Context(), frameView(t, data), 1600, 1000, 0, ui.values.Accessibility)
					if drawErr != nil {
						t.Fatalf("%s: %v", section.ID, drawErr)
					}
					checkScheduledObjectPlacements(t, doc, section, bindings, resources, drawn, viewport)
					if fullSize {
						feet := screenPoint(viewport, session.Point{X: x, Y: data.Entities[0].Y})
						if !slices.ContainsFunc(drawn[resources.pictures["char-sol-core"].ID], func(core rl.Rectangle) bool {
							return nearPicturePixel(core.X+core.Width/2, feet.X) && nearPicturePixel(feet.Y-core.Y, 180)
						}) {
							t.Errorf("%s: no 144-logical-pixel standing Sol at X=%g", section.ID, x)
						}
					}
					if section.ID == "seal-counter" {
						checkClosingFloor(t, resources, drawn, viewport, x)
					}
				}
				for _, object := range doc.Level.Objects {
					if object.Section != section.ID || (object.Presentation != "TXT-PIER-NINE-ANSEL" && object.Presentation != "TXT-COUNTING-HOUSE-GATE-ANSEL") {
						continue
					}
					data.World.Markers = append(data.World.Markers, session.WorldMarker{Kind: "actor", ID: string(object.ID), Key: content.StateFailed})
					clear(drawn)
					viewport, drawErr := renderer.Draw(t.Context(), frameView(t, data), 1600, 1000, 0, ui.values.Accessibility)
					if drawErr != nil {
						t.Fatal(drawErr)
					}
					anchor := screenPoint(viewport, session.Point(object.Position))
					if !slices.ContainsFunc(drawn[resources.pictures["char-ansel-down"].ID], func(dest rl.Rectangle) bool {
						return nearPicturePixel(dest.X+dest.Width/2, anchor.X) && nearPicturePixel(dest.Y+dest.Height, anchor.Y)
					}) {
						t.Errorf("%s: scheduled down pose absent at %s", section.ID, object.ID)
					}
				}
			}

			for _, id := range strings.Fields(expected[doc.Level.ID] + " char-sol-core char-sol-arm-tarnished char-sol-leg-tarnished") {
				if len(seen[resources.pictures[id].ID]) == 0 {
					t.Errorf("scheduled %s never reached the graphics boundary", id)
				}
			}
			if slices.Contains(surface.texts, "DEV PROXY ART") {
				t.Fatal("development label drawn over world or HUD")
			}
			backdrop := strings.Fields(expected[doc.Level.ID])[0]
			for _, dest := range seen[resources.pictures[backdrop].ID] {
				if dest != (rl.Rectangle{Y: 50, Width: 1600, Height: 900}) {
					t.Errorf("backdrop does not cover the letterboxed viewport: %+v", dest)
				}
			}
		})
	}
	missing := make(map[string]bool)
	for _, picture := range bindings {
		if !campaignSeen[resources.pictures[picture.id].ID] {
			missing[picture.id] = true
		}
	}
	if len(missing) != 0 {
		t.Errorf("scheduled world pictures never drawn: %v", missing)
	}
}

func checkScheduledObjectPlacements(t *testing.T, doc content.LevelDocument, section content.LevelSection, bindings bindingFixture, resources *scheduledResources, drawn map[uint32][]rl.Rectangle, viewport input.Viewport) {
	t.Helper()
	group := string(doc.Level.LoadGroup)
	for _, object := range doc.Level.Objects {
		picture, scheduled := bindings[bindingLookup{group: group, key: object.Presentation}]
		if object.Section != section.ID || !scheduled {
			continue
		}
		destinations := drawn[resources.pictures[picture.id].ID]
		if object.Role == content.RolePlate {
			checkScheduledPlatePlacement(t, section.ID, object, destinations, viewport)
			continue
		}
		nearFace := propIdentity(object.Presentation, picture.id) == propHistoricalGate
		x := object.Bounds.X + object.Bounds.Width/2
		switch {
		case nearFace:
			x = object.Bounds.X
		case object.Role == content.RoleActor:
			x = object.Position.X
		}
		anchor := screenPoint(viewport, session.Point{X: x, Y: object.Bounds.Y})
		if anchor.X < float32(viewport.X) || anchor.X >= float32(viewport.X+viewport.Width) || anchor.Y < float32(viewport.Y) || anchor.Y >= float32(viewport.Y+viewport.Height) {
			continue
		}
		if !slices.ContainsFunc(destinations, func(dest rl.Rectangle) bool {
			if nearFace {
				return nearPicturePixel(dest.X, anchor.X)
			}
			return nearPicturePixel(dest.X+dest.Width/2, anchor.X)
		}) {
			t.Errorf("%s: no %s texture at the authored %s anchor X=%g (a fallback does not count)", section.ID, picture.id, object.ID, x)
		}
	}
	floor := section.Geometry.Floor
	floorKey := content.AssetTerrain
	if doc.Level.ID == content.LevelSutureAnnex || doc.Level.ID == content.LevelCountingHouseHall || doc.Level.ID == content.LevelVault || doc.Level.ID == content.LevelClosingSeal || section.ID == "gate-offer" {
		floorKey = "ART-WORLD-HALL-TERRAIN"
	}
	for _, surface := range append([]content.Rect{floor}, section.Geometry.OneWay...) {
		key := floorKey
		if surface != floor {
			key = "ART-WORLD-DROPTHROUGH"
		}
		picture := bindings[bindingLookup{group: group, key: key}]
		top := screenPoint(viewport, session.Point{X: surface.X, Y: surface.Y + surface.Height})
		right := screenPoint(viewport, session.Point{X: surface.X + surface.Width}).X
		left := max(top.X, float32(viewport.X))
		right = min(right, float32(viewport.X+viewport.Width))
		bottom := screenPoint(viewport, session.Point{Y: surface.Y}).Y
		if surface == floor {
			left, right = float32(viewport.X), float32(viewport.X+viewport.Width)
			bottom = max(bottom, float32(viewport.Y+viewport.Height))
		}
		if left >= right || top.Y >= float32(viewport.Y+viewport.Height) || top.Y < float32(viewport.Y) {
			continue
		}
		tiles := slices.Clone(drawn[resources.pictures[picture.id].ID])
		slices.SortFunc(tiles, func(a, b rl.Rectangle) int { return cmp.Compare(a.X, b.X) })
		covered := left
		for _, tile := range tiles {
			if !nearPicturePixel(tile.Y, top.Y) || !nearPicturePixel(tile.Y+tile.Height, bottom) || tile.X > covered+.01 {
				continue
			}
			covered = max(covered, tile.X+tile.Width)
		}
		if covered < right-.01 {
			t.Errorf("%s: %s covers [%g, %g], want [%g, %g] from Y=%g to %g", section.ID, key, left, covered, left, right, top.Y, bottom)
		}
	}
}

func checkScheduledPlatePlacement(t *testing.T, section content.EncounterID, object content.LevelObject, destinations []rl.Rectangle, viewport input.Viewport) {
	t.Helper()
	bounds := object.Bounds
	topLeft := screenPoint(viewport, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
	bottomRight := screenPoint(viewport, session.Point{X: bounds.X + bounds.Width, Y: bounds.Y})
	left := max(topLeft.X, float32(viewport.X))
	right := min(bottomRight.X, float32(viewport.X+viewport.Width))
	if left >= right || bottomRight.Y <= float32(viewport.Y) || topLeft.Y >= float32(viewport.Y+viewport.Height) {
		return
	}

	// A cropped tile can cover the plate's center without being centered there.
	// Check the visible span for gaps and keep the tiles inside the authored strip.
	tiles := slices.Clone(destinations)
	slices.SortFunc(tiles, func(a, b rl.Rectangle) int { return cmp.Compare(a.X, b.X) })
	covered := left
	for _, tile := range tiles {
		end := tile.X + tile.Width
		insideLeft := tile.X >= topLeft.X || nearPicturePixel(tile.X, topLeft.X)
		insideRight := end <= bottomRight.X || nearPicturePixel(end, bottomRight.X)
		if !insideLeft || !insideRight || !nearPicturePixel(tile.Y, topLeft.Y) || !nearPicturePixel(tile.Y+tile.Height, bottomRight.Y) {
			continue
		}
		if tile.X > covered && !nearPicturePixel(tile.X, covered) {
			break
		}
		covered = max(covered, end)
		if covered >= right || nearPicturePixel(covered, right) {
			return
		}
	}
	t.Errorf("%s: scheduled texture tiles cover [%g, %g] of visible %s plate span [%g, %g]", section, left, covered, object.ID, left, right)
}

func checkClosingFloor(t *testing.T, resources *scheduledResources, drawn map[uint32][]rl.Rectangle, viewport input.Viewport, solX float64) {
	t.Helper()
	for _, subject := range []struct {
		picture string
		x       float64
		legs    bool
	}{
		{picture: "item-terminal-seal", x: 260},
		{picture: "char-sol-leg-tarnished", x: solX, legs: true},
		{picture: "prop-counter", x: 312},
		{picture: "char-hall-clerk", x: 360},
		{picture: "char-hale-sheet", x: 450},
		{picture: "char-wren-sheet", x: 580},
		{picture: "char-ansel-leg", x: 690, legs: true},
		{picture: "char-rook-leg-pale", x: 800, legs: true},
	} {
		anchor := screenPoint(viewport, session.Point{X: subject.x})
		maxGap := float32(.01)
		if subject.legs {
			// The feet can be staggered about the body anchor. Keep the
			// same world-space allowance at every display scale.
			const maxFootOffset = 9.6
			maxGap = float32(maxFootOffset * worldScale(viewport))
		}
		if !slices.ContainsFunc(drawn[resources.pictures[subject.picture].ID], func(dest rl.Rectangle) bool {
			return math.Abs(float64(dest.X+dest.Width/2-anchor.X)) <= float64(maxGap) && nearPicturePixel(dest.Y+dest.Height, anchor.Y)
		}) {
			t.Errorf("%s does not stand on the filing floor at X=%g", subject.picture, subject.x)
		}
	}
}

func nearPicturePixel(a, b float32) bool {
	return math.Abs(float64(a-b)) < .01
}

func TestStairStoneCanUseItsScheduledAlias(t *testing.T) {
	ui := englishInterface(t)
	data := session.FrameViewData{World: session.WorldView{Location: content.LevelBrassStairs, Encounter: "stairs-writ", Terrain: []session.WorldRect{{Y: -20, Width: 800, Height: 20}}}}
	bindings := bindingFixture{
		{group: "level-brass-stairs", key: content.AssetTerrain}: {id: "stone-proxy", proxy: true},
		{group: "level-brass-stairs", key: "ART-WORLD-STAIRS"}:   {id: "stair-stone"},
	}

	frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.layer == layerTerrain && item.art.id == "stair-stone" && !item.art.proxy && item.bounds == data.World.Terrain[0]
	}) {
		t.Fatal("accepted stair stone was masked by the generic terrain proxy")
	}
}

func TestPictureGeometryAnchorsAndCropsWithoutStretching(t *testing.T) {
	viewport := Camera{X: 640, Y: 360}.Viewport(1280, 720)
	letterbox := Camera{X: 640, Y: 360}.Viewport(1600, 1000)
	viewport.Zoom, letterbox.Zoom = 1, 1
	texture := rl.Texture2D{ID: 7, Width: 120, Height: 60}
	for _, test := range []struct {
		name        string
		fit         pictureFit
		bounds      session.WorldRect
		view        input.Viewport
		last        rl.Rectangle
		sourceWidth float32
		count       int
		mirror      bool
		pin         picturePoint
	}{
		{name: "body turns at the same anchor", fit: pictureContain, bounds: session.WorldRect{X: 30, Y: 100, Width: 48, Height: 70}, view: viewport, last: rl.Rectangle{X: 30, Y: 596, Width: 48, Height: 24}, sourceWidth: -120, count: 1, mirror: true},
		{name: "bottom anchored", fit: pictureContain, bounds: session.WorldRect{X: 30, Y: 100, Width: 48, Height: 70}, view: viewport, last: rl.Rectangle{X: 30, Y: 596, Width: 48, Height: 24}, sourceWidth: 120, count: 1},
		{name: "left edge stays anchored when the envelope is wider than the fit", fit: pictureContainLeft, bounds: session.WorldRect{X: 30, Y: 100, Width: 48, Height: 18}, view: viewport, last: rl.Rectangle{X: 30, Y: 602, Width: 36, Height: 18}, sourceWidth: 120, count: 1},
		{name: "letterboxed joint", fit: picturePinned, bounds: session.WorldRect{X: 30, Y: 146, Width: 48, Height: 24}, view: letterbox, last: rl.Rectangle{X: 52.5, Y: 745, Width: 60, Height: 30}, sourceWidth: 120, count: 1, pin: picturePoint{.25, .25}},
		{name: "terrain edge and cropped last tile", fit: pictureTilesAcross, bounds: session.WorldRect{X: 30, Y: 100, Width: 105, Height: 20}, view: viewport, last: rl.Rectangle{X: 110, Y: 600, Width: 25, Height: 20}, sourceWidth: 75, count: 3},
		{name: "subpixel tiles cover the thin strip", fit: pictureTilesAcross, bounds: session.WorldRect{X: 30, Y: 100, Width: 120, Height: .25}, view: viewport, last: rl.Rectangle{X: 30, Y: 619.75, Width: 120, Height: .25}, sourceWidth: 120, count: 1},
		{name: "tall barrier and cropped last tile", fit: pictureTilesUp, bounds: session.WorldRect{X: 30, Y: 100, Width: 40, Height: 45}, view: viewport, last: rl.Rectangle{X: 30, Y: 615, Width: 40, Height: 5}, sourceWidth: 120, count: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			var dest, source rl.Rectangle
			count := 0
			graphics := graphicsAPI{texture: func(_ rl.Texture2D, src, dst rl.Rectangle, _ rl.Vector2, _ float32, _ rl.Color) {
				count++
				dest, source = dst, src
			}}

			drawWorldPicture(graphics, test.view, texture, directedItem{layer: layerInteractive, fit: test.fit, bounds: test.bounds, mirror: test.mirror, pin: test.pin})

			if count != test.count || dest != test.last || source.Width != test.sourceWidth || math.Abs(math.Abs(float64(source.Width/source.Height))-float64(dest.Width/dest.Height)) > .0001 {
				t.Fatalf("draws=%d source=%+v destination=%+v", count, source, dest)
			}
		})
	}
}

func TestScheduledPropStatesAndLoosePictures(t *testing.T) {
	ui := englishInterface(t)
	bindings, _ := scheduledPictures(t, ui.levels)
	bounds := session.WorldRect{X: 200, Y: 10, Width: 24, Height: 110}
	for _, test := range []struct {
		key   content.PresentationID
		group string
		role  content.ObjectRole
		prop  propKind
		state content.StateKey
		id    string
		y     float64
		angle float32
	}{
		{key: "TXT-PIER-NINE-BOARDED", group: "level-pier-nine", role: content.RoleGate, prop: propHistoricalGate, state: content.StateSaved, id: "item-gate-pier", y: 10},
		{key: "TXT-PIER-NINE-MAINTENANCE", group: "level-pier-nine", role: content.RoleGate, prop: propGrille, state: content.StatePending, id: "item-gate-service-pier", y: 10},
		{key: "TXT-PIER-NINE-MAINTENANCE", group: "level-pier-nine", role: content.RoleGate, prop: propGrille, state: content.StateExposed, id: "item-gate-service-pier", y: 120},
		{key: "TXT-LANTERN-QUAY-TOLL", group: "level-lantern-quay", role: content.RoleGate, state: content.StateSaved, id: "item-gate-toll", y: 120},
		{key: "TXT-PIER-NINE-WEIGHT-PLATE", group: "level-pier-nine", role: content.RolePlate, state: content.StateActive, id: "item-weight-plate", y: 7},
		{key: "TXT-BRASS-STAIRS-SWITCH", group: "level-brass-stairs", role: content.RoleSwitch, state: content.StateActive, id: "item-switch", y: 10, angle: -9},
		{key: "TXT-VAULT-TARGET", group: "level-vault", role: content.RoleCamera, state: content.StateActive, id: "item-target-marked", y: 10, angle: -9},
	} {
		t.Run(string(test.key)+"/"+string(test.state), func(t *testing.T) {
			item := directedItem{key: test.key, role: test.role, art: resolvedArt{proxy: true}, prop: test.prop, state: test.state, bounds: bounds}

			got := appendPropPictures(nil, bindings, test.group, item)

			if len(got) != 1 || got[0].art.proxy || got[0].art.id != test.id || got[0].bounds.Y != test.y || got[0].angle != test.angle {
				t.Fatalf("wrong placed prop: %+v", got)
			}
		})
	}
	data := session.FrameViewData{World: session.WorldView{Location: content.LevelBrassStairs, Encounter: "stairs-work", Tick: 7, Fraction: 1}, Entities: []session.EntityView{
		{Kind: "limb", Variant: "LIM-LA", State: string(session.LimbSeated), X: 410, Y: 118},
		{Kind: "limb", Variant: "LIM-RL", State: string(session.LimbInFlight), X: 390, Y: 130},
		{Kind: "projectile", X: 380, Y: 140},
	}}

	frame, err := directedPlan(t.Context(), data, ui.levels, bindings)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"char-sol-arm-tarnished", "char-sol-leg-tarnished", "item-tally-projectile"}
	var loose []directedItem
	for _, item := range frame.items {
		if item.layer == layerLoose {
			loose = append(loose, item)
		}
	}
	if len(loose) != len(want) {
		t.Fatalf("loose pictures: %+v", loose)
	}
	for i, id := range want {
		if loose[i].art.proxy || loose[i].art.id != id {
			t.Errorf("wanted %s: %+v", id, loose[i])
		}
	}
	if loose[0].angle != 0 || loose[0].bounds.Y != 118 || loose[1].angle != 84 {
		t.Fatal("seated and flying grafts lost their distinct poses")
	}
}

func TestBoardedGateKeepsItsPaintedJambs(t *testing.T) {
	files := openLayoutRoot(t, "../../../..").FS()
	delivered := newLayoutResources(t, files, checkoutPictures(t), nil)
	gate := directedItem{layer: layerStatic, prop: propHistoricalGate, key: "TXT-PIER-NINE-BOARDED", state: content.StateSaved, bounds: session.WorldRect{X: 290, Width: 20, Height: 400}, art: resolvedArt{proxy: true}}
	texture := delivered.pictures["item-gate-pier"]
	if texture.Width <= 0 || texture.Height <= 0 {
		t.Fatal("missing delivered gate texture")
	}
	view := Camera{X: 300, Y: 160}.Viewport(1280, 720)
	var source, dest rl.Rectangle
	graphics := (&worldSurface{}).api()
	graphics.texture = func(_ rl.Texture2D, src, dst rl.Rectangle, _ rl.Vector2, _ float32, _ rl.Color) {
		source, dest = src, dst
	}

	parts := appendPropPictures(nil, delivered, "level-pier-nine", gate)
	if len(parts) != 1 || parts[0].art.id != "item-gate-pier" {
		t.Fatalf("missing historical gate: %+v", parts)
	}
	drawWorldPicture(graphics, view, texture, parts[0])

	near := screenPoint(view, session.Point{X: gate.bounds.X, Y: gate.bounds.Y})
	farX := screenPoint(view, session.Point{X: gate.bounds.X + gate.bounds.Width}).X
	if source != (rl.Rectangle{Width: float32(texture.Width), Height: float32(texture.Height)}) || !nearPicturePixel(dest.Y+dest.Height, near.Y) {
		t.Errorf("gate lost its surround or ground contact: source %+v, destination %+v", source, dest)
	}
	if !nearPicturePixel(dest.X, near.X) || dest.X+dest.Width <= farX || !nearPicturePixel(dest.Width, 230) {
		t.Errorf("gate %+v must fit at its original width from the near face %g past the far face %g", dest, near.X, farX)
	}
	if !nearPicturePixel(dest.Width*float32(texture.Height)/float32(texture.Width), dest.Height) {
		t.Errorf("gate painting was stretched: source %+v, destination %+v", source, dest)
	}
}

func TestPierNineBoardedGateCoversSolJump(t *testing.T) {
	ctx := t.Context()
	ui := englishInterface(t)
	levelIndex := slices.IndexFunc(ui.levels.Levels, func(doc content.LevelDocument) bool {
		return doc.Level.ID == content.LevelPierNine
	})
	if levelIndex < 0 {
		t.Fatal("Pier Nine is missing")
	}
	doc := ui.levels.Levels[levelIndex]
	gateIndex := slices.IndexFunc(doc.Level.Objects, func(object content.LevelObject) bool {
		return object.ID == "pier-boarded-gate"
	})
	if gateIndex < 0 {
		t.Fatal("Pier Nine boarded gate is missing")
	}
	gate := doc.Level.Objects[gateIndex]
	sectionIndex := slices.IndexFunc(doc.Level.Sections, func(section content.LevelSection) bool {
		return section.ID == gate.Section
	})
	if sectionIndex < 0 {
		t.Fatal("Pier Nine boarded gate section is missing")
	}
	section := doc.Level.Sections[sectionIndex]
	manifest, err := content.NewLevelCampaign(ctx, &content.LevelSet{ContentVersion: ui.levels.ContentVersion, Levels: []content.LevelDocument{doc}})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}
	world, err := simulation.NewLevelWorld(ctx, owner, manifest, campaign.Snapshot{})
	if err != nil {
		t.Fatal(err)
	}
	step := func(command simulation.PlayerCommand) simulation.Body {
		t.Helper()
		// Advance the live section's movement and collision without triggering
		// the unrelated tide or interactions on the way to the gate.
		if err := world.StepPlayer(ctx, command); err != nil {
			t.Fatal(err)
		}
		body, _ := world.PlayerState(ctx)
		return body
	}
	walk := simulation.PlayerCommand{Move: 1}
	body, _ := world.PlayerState(ctx)
	var approaching simulation.Body
	for range 600 {
		approaching = body
		body = step(walk)
		if body.Bounds.X+body.Bounds.Width >= gate.Bounds.X-.01 {
			break
		}
	}
	if body.Support == "" || math.Abs(body.Bounds.X+body.Bounds.Width-gate.Bounds.X) > .01 {
		t.Fatalf("Sol did not reach the closed gate on foot: %+v", body)
	}
	files := openLayoutRoot(t, "../../../..").FS()
	font := loadLayoutFont(t, files)
	delivered := newLayoutResources(t, files, checkoutPictures(t), font)
	texture := delivered.pictures["item-gate-pier"]
	if texture.ID == 0 {
		t.Fatal("missing delivered boarded gate picture")
	}
	core := delivered.pictures["char-sol-core"].ID
	arm := delivered.pictures["char-sol-arm-tarnished"].ID
	leg := delivered.pictures["char-sol-leg-tarnished"].ID
	if core == 0 || arm == 0 || leg == 0 {
		t.Fatal("missing delivered Sol rig pictures")
	}
	var painted rl.Rectangle
	var rigTop float32
	var cores, arms, legs, tilted, clips int
	var inWorld bool
	surface := &worldSurface{}
	graphics := surface.api()
	begin, end := graphics.beginScissor, graphics.endScissor
	graphics.beginScissor = func(x, y, width, height int32) {
		// The first clip is the world; the HUD also draws Sol's textures.
		inWorld = clips == 0
		clips++
		begin(x, y, width, height)
	}
	graphics.endScissor = func() {
		inWorld = false
		end()
	}
	graphics.texture = func(textureDrawn rl.Texture2D, _, dest rl.Rectangle, origin rl.Vector2, angle float32, _ rl.Color) {
		if !inWorld {
			return
		}
		switch textureDrawn.ID {
		case texture.ID:
			painted = layoutRotatedBounds(dest, origin, angle)
			return
		case core:
			cores++
		case arm:
			arms++
		case leg:
			legs++
		default:
			return
		}
		if angle != 0 {
			tilted++
		}
		rigTop = min(rigTop, layoutRotatedBounds(dest, origin, angle).Y)
	}
	renderer, err := newRenderer(ctx, delivered, graphics, func() uint64 { return 1 }, ui, WithAssetResolver(delivered))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := renderer.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	data := sectionPictureView(doc, section)
	drawClearance := func(body simulation.Body, stopped bool) float32 {
		t.Helper()
		*surface = worldSurface{}
		painted = rl.Rectangle{}
		rigTop = float32(math.Inf(1))
		cores, arms, legs, tilted, clips = 0, 0, 0, 0, 0
		data.World.Tick++
		data.Player.Grounded = body.Support != ""
		data.Player.Velocity = session.Point{X: body.Velocity.X, Y: body.Velocity.Y}
		data.Entities[0].X, data.Entities[0].Y = body.Bounds.X+body.Bounds.Width/2, body.Bounds.Y

		viewport, drawErr := renderer.Draw(ctx, frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
		if drawErr != nil {
			t.Fatal(drawErr)
		}

		near := screenPoint(viewport, session.Point{X: gate.Bounds.X, Y: gate.Bounds.Y})
		if painted.Height <= 0 || !nearPicturePixel(painted.Y+painted.Height, near.Y) {
			t.Fatalf("gate picture %+v is not grounded at Y=%g", painted, near.Y)
		}
		if !nearPicturePixel(painted.X, near.X) {
			t.Fatalf("gate picture starts at X=%g, want barrier near face X=%g", painted.X, near.X)
		}
		leadingX := screenPoint(viewport, session.Point{X: body.Bounds.X + body.Bounds.Width}).X
		if (stopped && !nearPicturePixel(leadingX, painted.X)) || (!stopped && leadingX >= painted.X) {
			t.Fatalf("Sol's leading edge X=%g does not match the expected contact with painted edge X=%g (stopped: %t)", leadingX, painted.X, stopped)
		}
		if cores != 1 || arms != 2 || legs != 2 || (!data.Player.Grounded && tilted != 4) {
			t.Fatalf("incomplete live Sol rig: %d cores, %d arms, %d legs, %d tilted parts (grounded: %t)", cores, arms, legs, tilted, data.Player.Grounded)
		}
		return rigTop - painted.Y
	}

	drawClearance(approaching, false)
	clearance := drawClearance(body, true)
	body = step(walk)
	clearance = min(clearance, drawClearance(body, true))

	jump := simulation.PlayerCommand{Move: 1, Edges: []simulation.PlayerEdge{{Action: settings.Jump, Pressed: true}}}
	body = step(jump)
	if body.Support != "" || body.Velocity.Y <= 0 {
		t.Fatalf("Sol did not take off: %+v", body)
	}
	// Holding jump with both legs attached gives the highest arc on this floor.
	var peak float64
	for range 240 {
		peak = max(peak, body.Bounds.Y+body.Bounds.Height)
		clearance = min(clearance, drawClearance(body, true))
		if body.Bounds.X+body.Bounds.Width > gate.Bounds.X+.01 {
			t.Fatalf("Sol crossed the boarded gate during the jump: %+v", body)
		}
		if body.Support != "" {
			break
		}
		body = step(walk)
	}

	if body.Support == "" || peak-gate.Bounds.Y < 180 || gate.Bounds.Height != 400 {
		t.Fatalf("expected a completed full-height jump against a 400-unit barrier: peak=%g gate=%+v body=%+v", peak, gate.Bounds, body)
	}
	if clearance < 0 {
		t.Errorf("Sol's drawn jump rig rises %.3f pixels above the painted gate", -clearance)
	}

	t.Run("limb thrown above the capstone during a held jump", func(t *testing.T) {
		checkPierNineGateThrow(t, world, data, gate, delivered, ui)
	})
}

func checkPierNineGateThrow(t *testing.T, world *simulation.World, data session.FrameViewData, gate content.LevelObject, delivered *layoutResources, ui *Interface) {
	t.Helper()
	ctx := t.Context()
	step := func(player simulation.PlayerCommand) (simulation.Body, simulation.LimbView) {
		t.Helper()
		command := simulation.LimbCommand{Combat: simulation.CombatCommand{Player: player, Visible: simulation.Rect{Width: 1100, Height: 500}}}
		if err := world.StepLimbs(ctx, command); err != nil {
			t.Fatal(err)
		}
		body, _ := world.PlayerState(ctx)
		return body, world.LimbView(ctx)
	}
	for range 120 {
		body, _ := step(simulation.PlayerCommand{Move: -1})
		if body.Bounds.X < gate.Bounds.X-100 {
			break
		}
	}
	step(simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Jump, Pressed: false}}})
	for range 20 {
		step(simulation.PlayerCommand{})
	}
	step(simulation.PlayerCommand{Edges: []simulation.PlayerEdge{
		{Action: settings.SelectLeftArm, Pressed: true},
		{Action: settings.RemoveLimb, Pressed: true},
	}})
	var limbs simulation.LimbView
	for range 45 {
		_, limbs = step(simulation.PlayerCommand{})
	}
	if limbs.Carried == "" || !limbs.LimbPayload {
		t.Fatal("Sol did not ready her detached arm")
	}
	armID := limbs.Carried
	jumping, _ := step(simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Jump, Pressed: true}}})
	if jumping.Support != "" || jumping.Velocity.Y <= 0 {
		t.Fatalf("throw setup did not begin a fresh jump: %+v", jumping)
	}
	for range 30 {
		step(simulation.PlayerCommand{})
	}
	aim := simulation.PlayerCommand{Aim: simulation.Vector{X: .6, Y: 1}}
	throw := aim
	throw.Edges = []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}
	var impact simulation.LimbObject
	var releasedInAir bool
	for tick := range 120 {
		command := aim
		if tick == 0 {
			command = throw
		}
		body, flight := step(command)
		for _, event := range flight.Events {
			if event.Object != armID {
				continue
			}
			if event.Kind == "released" {
				releasedInAir = body.Support == ""
			}
			if event.Kind != "impact" {
				continue
			}
			if event.Target != "closed:"+string(gate.ID) {
				t.Fatalf("arm hit %s instead of the boarded gate", event.Target)
			}
			i := slices.IndexFunc(flight.Objects, func(object simulation.LimbObject) bool { return object.ID == armID })
			if i < 0 {
				t.Fatal("impact lost the thrown arm")
			}
			impact = flight.Objects[i]
		}
		if impact.ID != "" {
			break
		}
	}
	if !releasedInAir || !impact.Bounced || impact.Velocity.X >= 0 || math.Abs(impact.Position.X-gate.Bounds.X) > .01 {
		t.Fatalf("expected an airborne release and bounce at the gate's near face: %+v", impact)
	}

	frame, err := directedPlan(ctx, data, ui.levels, delivered)
	if err != nil {
		t.Fatal(err)
	}
	parts := worldPictures(ctx, frame, delivered, data, false)
	i := slices.IndexFunc(parts, func(part directedItem) bool { return part.art.id == "item-gate-pier" })
	if i < 0 {
		t.Fatal("missing actual Pier Nine gate placement")
	}
	viewport := Camera{X: gate.Bounds.X, Y: impact.Position.Y}.Viewport(1280, 720)
	var painted rl.Rectangle
	var masonry []rl.Rectangle
	graphics := (&worldSurface{}).api()
	graphics.texture = func(_ rl.Texture2D, _, dest rl.Rectangle, _ rl.Vector2, _ float32, _ rl.Color) { painted = dest }
	graphics.rectangle = func(rect rl.Rectangle, _ rl.Color) { masonry = append(masonry, rect) }
	drawWorldPicture(graphics, viewport, delivered.pictures["item-gate-pier"], parts[i])

	hit := screenPoint(viewport, session.Point(impact.Position))
	barrierTop := screenPoint(viewport, session.Point{X: gate.Bounds.X, Y: gate.Bounds.Y + gate.Bounds.Height})
	farFace := screenPoint(viewport, session.Point{X: gate.Bounds.X + gate.Bounds.Width}).X
	if painted.Height <= 0 || hit.Y >= painted.Y {
		t.Fatalf("upper impact %v did not exercise the extension above the painting %+v", hit, painted)
	}
	if !nearPicturePixel(hit.X, painted.X) {
		t.Errorf("impact X=%g is not on the painted gate's near face X=%g", hit.X, painted.X)
	}
	if !slices.ContainsFunc(masonry, func(rect rl.Rectangle) bool {
		bottom := rect.Y + rect.Height
		return nearPicturePixel(rect.X, hit.X) && nearPicturePixel(rect.X+rect.Width, farFace) &&
			nearPicturePixel(rect.Y, barrierTop.Y) && rect.Y <= hit.Y && hit.Y < bottom && bottom > painted.Y
	}) {
		t.Errorf("upper impact %v at the blocking plane has no continuous masonry backing", hit)
	}
}

func TestBrassStairsCradleArmAndCartPlacement(t *testing.T) {
	ctx := t.Context()
	ui := englishInterface(t)
	files := openLayoutRoot(t, "../../../..").FS()
	resources := newLayoutResources(t, files, checkoutPictures(t), nil)
	index := slices.IndexFunc(ui.levels.Levels, func(doc content.LevelDocument) bool { return doc.Level.ID == content.LevelBrassStairs })
	if index < 0 {
		t.Fatal("Brass Stairs is missing")
	}
	doc := ui.levels.Levels[index]
	for _, test := range []struct {
		section content.EncounterID
		x       float64
		seated  bool
	}{
		{section: "stairs-work", x: 410, seated: true},
		{section: "stairs-crossing", x: 650},
	} {
		t.Run(string(test.section), func(t *testing.T) {
			i := slices.IndexFunc(doc.Level.Sections, func(section content.LevelSection) bool { return section.ID == test.section })
			if i < 0 {
				t.Fatal("missing Brass Stairs section")
			}
			data := sectionPictureView(doc, doc.Level.Sections[i])
			if test.seated {
				data.Entities = append(data.Entities, session.EntityView{ID: "test-arm", Kind: "limb", Variant: "LIM-LA", State: string(session.LimbSeated), X: 410, Y: 118})
			}
			view := Camera{X: test.x, Y: 140}.Viewport(1280, 720)
			var cradle, arm, cart rl.Rectangle
			var armPin rl.Vector2
			var armAngle float32
			var rail []rl.Rectangle
			graphics := (&worldSurface{}).api()
			graphics.rectangle = func(rect rl.Rectangle, _ rl.Color) { rail = append(rail, rect) }
			graphics.texture = func(texture rl.Texture2D, _ rl.Rectangle, dest rl.Rectangle, origin rl.Vector2, angle float32, _ rl.Color) {
				switch texture.ID {
				case resources.pictures["item-offering-niche"].ID:
					cradle = dest
				case resources.pictures["char-sol-arm-tarnished"].ID:
					arm, armPin, armAngle = dest, origin, angle
				case resources.pictures["item-rail-cart"].ID:
					cart = dest
				}
			}

			frame, err := directedPlan(ctx, data, ui.levels, resources)
			if err != nil {
				t.Fatal(err)
			}
			parts := worldPictures(ctx, frame, resources, data, false)
			fitPictureRigs(ctx, parts, resources.pictures)
			for _, part := range parts {
				if part.key == stairsReceiver || part.key == stairsCart || part.looseState == session.LimbSeated {
					drawWorldPicture(graphics, view, resources.pictures[part.art.id], part)
				}
			}

			if test.seated {
				floor := screenPoint(view, session.Point{Y: 88}).Y
				if !nearPicturePixel(cradle.Width, 129.2) || !nearPicturePixel(cradle.Height, 90) || !nearPicturePixel(cradle.Y+cradle.Height, floor) || !nearPicturePixel(cradle.Width*659/946, cradle.Height) {
					t.Errorf("cradle %+v does not stand at deck height %g with a uniform 130×90 fit", cradle, floor)
				}
				if armAngle != 180 || arm.Height < 50 || !nearPicturePixel(armPin.Y/arm.Height, .11) || !nearPicturePixel(arm.X, cradle.X+cradle.Width*.50) || !nearPicturePixel(arm.Y, cradle.Y+cradle.Height*.34) {
					t.Errorf("arm %+v (pivot %v, angle %g) misses the cradle's painted ring in %+v", arm, armPin, armAngle, cradle)
				}
				return
			}
			if cart.Width <= 0 || !slices.ContainsFunc(rail, func(rect rl.Rectangle) bool {
				return nearPicturePixel(rect.Y, cart.Y+cart.Height) && rect.Height >= 2 && rect.X < cart.X && rect.X+rect.Width > cart.X+cart.Width
			}) {
				t.Errorf("cart %+v has no rail meeting both wheels and extending past them: %v", cart, rail)
			}
		})
	}
}

func TestLoftBlockPictureUsesScheduledSizeAtLivePosition(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	var block rl.Rectangle
	graphics := (&worldSurface{}).api()
	graphics.texture = func(texture rl.Texture2D, _, dest rl.Rectangle, _ rl.Vector2, _ float32, _ rl.Color) {
		if texture.ID == resources.pictures["item-weight-block"].ID {
			block = dest
		}
	}
	renderer, err := newRenderer(t.Context(), resources, graphics, func() uint64 { return 1 }, ui, WithAssetResolver(bindings))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := renderer.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})
	data := session.FrameViewData{
		State:    session.StateActive,
		World:    session.WorldView{Location: content.LevelTallyLoft, Encounter: "loft-cellar", Fraction: 1, Markers: []session.WorldMarker{{ID: "loft-cellar-block:object", Kind: "object", Key: content.StateActive, Bounds: session.WorldRect{X: 680, Y: 8, Width: 40, Height: 24}}}},
		Player:   session.PlayerView{Grounded: true},
		Entities: []session.EntityView{{ID: "player", Kind: "player", X: 640}},
	}

	viewport, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
	if err != nil {
		t.Fatal(err)
	}

	anchor := screenPoint(viewport, session.Point{X: 700, Y: 8})
	// At the logical display size, the 90-pixel envelope fits this wide
	// source by width. Its height follows the source's aspect ratio.
	if !nearPicturePixel(block.X+block.Width/2, anchor.X) || !nearPicturePixel(block.Y+block.Height, anchor.Y) || !nearPicturePixel(block.Width, 90) || !nearPicturePixel(block.Height, 90*79.0/113) {
		t.Fatalf("scheduled block did not fit its 90×90 envelope above the live contact: %+v", block)
	}
}

func TestFittedSolJointsAndCarriedGraftStayAttached(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	for _, facing := range []int{-1, 1} {
		t.Run(map[int]string{-1: "left", 1: "right"}[facing], func(t *testing.T) {
			var arms, legs []rl.Rectangle
			var torso, resting rl.Rectangle
			var armOrigin rl.Vector2
			graphics := (&worldSurface{}).api()
			graphics.texture = func(texture rl.Texture2D, _, dest rl.Rectangle, origin rl.Vector2, angle float32, _ rl.Color) {
				switch texture.ID {
				case resources.pictures["char-sol-arm-tarnished"].ID:
					if angle == 90 {
						resting = dest
						return
					}
					if len(arms) == 0 {
						armOrigin = origin
					}
					arms = append(arms, dest)
				case resources.pictures["char-sol-leg-tarnished"].ID:
					dest.X -= origin.X
					dest.Y -= origin.Y
					legs = append(legs, dest)
				case resources.pictures["char-sol-core"].ID:
					torso = dest
				}
			}
			renderer, err := newRenderer(t.Context(), resources, graphics, func() uint64 { return 1 }, ui, WithAssetResolver(bindings))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := renderer.Close(t.Context()); err != nil {
					t.Error(err)
				}
			})
			data := sectionPictureView(ui.levels.Levels[0], ui.levels.Levels[0].Level.Sections[0])
			data.Player.Facing, data.Player.Limbs = facing, [4]bool{false, true, true, true}
			data.Entities = append(data.Entities,
				session.EntityView{ID: "held-arm", Kind: "limb", Variant: "LIM-LA", State: string(session.LimbCarried), X: 80, Y: 32},
				session.EntityView{ID: "resting-arm", Kind: "limb", Variant: "LIM-RA", State: string(session.LimbResting), X: 240},
			)

			viewport, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, 0, ui.values.Accessibility)
			if err != nil {
				t.Fatal(err)
			}

			if len(legs) != 2 || len(arms) != 2 || torso.Width <= 0 {
				t.Fatalf("expected two legs, one attached arm and one carried graft, got %d legs, %d arms and torso %+v", len(legs), len(arms), torso)
			}
			feet := screenPoint(viewport, session.Point{X: 80})
			for _, leg := range legs {
				if !nearPicturePixel(leg.Y+leg.Height, feet.Y) || leg.Y > torso.Y+torso.Height {
					t.Errorf("leg does not join the torso from the ground: leg %+v torso %+v", leg, torso)
				}
			}
			ground := screenPoint(viewport, session.Point{X: 240})
			if resting.Width <= 0 || !nearPicturePixel(resting.X, ground.X) || !nearPicturePixel(resting.Y+resting.Width/2, ground.Y) {
				t.Errorf("resting graft did not lie on the ground after fitting and rotation: %+v", resting)
			}
			arm, carried := arms[0], arms[1]
			collarX, gripX := float32(190.0/541), float32(.67)
			if facing < 0 {
				collarX, gripX = 1-collarX, .33
			}
			if !nearPicturePixel(arm.X, torso.X+collarX*torso.Width) || !nearPicturePixel(arm.Y, torso.Y+.45*torso.Height) {
				t.Errorf("arm socket misses the painted collar: arm %+v torso %+v", arm, torso)
			}
			if !nearPicturePixel(carried.X+carried.Width/2, arm.X-armOrigin.X+gripX*arm.Width) || !nearPicturePixel(carried.Y+carried.Height/2, arm.Y-armOrigin.Y+.85*arm.Height) {
				t.Errorf("graft did not follow the remaining hand: facing %d, arm %+v graft %+v", facing, arm, carried)
			}
		})
	}
}

func TestInterlockKeepsHousingAndArmAtTheSameHinge(t *testing.T) {
	ui := englishInterface(t)
	bindings, _ := scheduledPictures(t, ui.levels)
	for _, test := range []struct {
		state, attack content.StateKey
		wantAngle     float32
	}{
		{state: content.StateProtected, attack: content.StateActive, wantAngle: -32},
		{state: content.StateExposed, wantAngle: -5},
		{state: content.StatePending, wantAngle: -5},
		{state: content.StateDefeated, wantAngle: -70},
	} {
		t.Run(string(test.state), func(t *testing.T) {
			item := directedItem{layer: layerInteractive, prop: propInterlock, key: "TXT-CLOSING-SEAL-HOUSING", art: resolvedArt{proxy: true}, state: test.state, attackPose: test.attack, attackKey: "TXT-CLOSING-SEAL-SWEEP", bounds: session.WorldRect{X: 860, Width: 40, Height: 80}}

			parts := appendPropPictures(nil, bindings, "level-closing-seal", item)

			if len(parts) != 2 || parts[0].actor != "" || parts[1].actor != "" || parts[0].art.proxy || parts[1].art.proxy || parts[0].art.id != "item-interlock-arm" || parts[1].art.id != "item-seal-panel" {
				t.Fatalf("wrong interlock composition: %+v", parts)
			}
			textures := map[string]rl.Texture2D{
				"item-seal-panel":    {Width: 1121, Height: 870},
				"item-interlock-arm": {Width: 2048, Height: 433},
			}
			fitPictureRigs(t.Context(), parts, textures)
			view := Camera{X: 880, Y: 160}.Viewport(1280, 720)
			var axle, origin rl.Vector2
			var armWidth, armHeight float32
			graphics := graphicsAPI{texture: func(_ rl.Texture2D, _ rl.Rectangle, dest rl.Rectangle, pivot rl.Vector2, angle float32, _ rl.Color) {
				axle, origin = rl.Vector2{X: dest.X, Y: dest.Y}, pivot
				armWidth, armHeight = dest.Width, dest.Height
				if angle != test.wantAngle {
					t.Errorf("interlock angle = %g, want %g", angle, test.wantAngle)
				}
			}}

			drawWorldPicture(graphics, view, textures["item-interlock-arm"], parts[0])

			base := screenPoint(view, session.Point{X: 880})
			if !nearPicturePixel(axle.X, base.X-40.04) || !nearPicturePixel(axle.Y, base.Y-110*870.0/1121*.784) || !nearPicturePixel(origin.X, armWidth*.902) || !nearPicturePixel(origin.Y, armHeight/2) {
				t.Fatalf("arm axle %v and origin %v miss the painted joint above %v", axle, origin, base)
			}
		})
	}
}

func TestScheduledPoseChangesKeepTheSameRig(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	player := directedItem{actor: actorSol, facing: 1, mask: [4]bool{true, false, true, true}, art: resolvedArt{proxy: true}}
	standing := appendRigPictures(nil, bindings, "level-lantern-quay", player, 0, false)
	player.pose = "AN-PLAYER-THROW"
	ansel := directedItem{actor: actorAnsel, state: content.StateFailed, art: resolvedArt{proxy: true}, bounds: session.WorldRect{X: 100, Y: 7, Width: 20, Height: 60}}

	throwing := appendRigPictures(nil, bindings, "level-lantern-quay", player, 0, false)
	fitPictureRigs(t.Context(), standing, resources.pictures)
	fitPictureRigs(t.Context(), throwing, resources.pictures)
	down := appendRigPictures(nil, bindings, "level-pier-nine", ansel, 0, false)
	wren := appendRigPictures(nil, bindings, "level-tally-loft", directedItem{actor: actorWren, facing: 1, art: resolvedArt{proxy: true}}, 0, false)

	if len(wren) != 1 || wren[0].art.proxy || wren[0].art.id != "char-wren-sheet" || wren[0].mirror {
		t.Fatal("Wren must retain her single fixed pose and never mirror her pinned sleeve")
	}
	if len(standing) != 4 || len(throwing) != 4 || standing[1].art.id != throwing[1].art.id || standing[1].angle != 0 || throwing[1].angle != -65 || standing[1].bounds != throwing[1].bounds {
		t.Fatal("throw must rotate the fitted arm around the same socket without adding a second arm")
	}
	if len(down) != 1 || down[0].art.proxy || down[0].art.id != "char-ansel-down" || down[0].bounds.Y != 7 || down[0].bounds.Width <= down[0].bounds.Height {
		t.Fatal("Ansel's lying export must replace, not cover, his standing rig")
	}
}

func TestRookWeightTelegraphKeepsTheWeightInHerFreeHand(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	view := Camera{X: 640, Y: 360}.Viewport(1280, 720)
	for _, test := range []struct {
		name   string
		facing int
		angle  float32
	}{
		{name: "left", facing: -1, angle: -100},
		{name: "right", facing: 1, angle: 100},
	} {
		t.Run(test.name, func(t *testing.T) {
			rook := directedItem{
				layer: layerActor, actor: actorRook, facing: test.facing, mask: [4]bool{true, true, true, true},
				art: resolvedArt{proxy: true}, bounds: session.WorldRect{X: 86, Width: 28},
				attackPose: content.StateTelegraph, attackKey: "TXT-COUNTING-HOUSE-GATE-WEIGHT-WARNING",
			}
			var arm, weight rl.Rectangle
			var origin rl.Vector2
			var weightCount int
			graphics := graphicsAPI{texture: func(texture rl.Texture2D, _, dest rl.Rectangle, pivot rl.Vector2, angle float32, _ rl.Color) {
				switch texture.ID {
				case resources.pictures["char-rook-arm"].ID:
					if angle == test.angle {
						arm, origin = dest, pivot
					}
				case resources.pictures["item-tally-projectile"].ID:
					weight, weightCount = dest, weightCount+1
				}
			}}

			parts := appendRigPictures(nil, bindings, "level-counting-house-gate", rook, 0, false)
			fitPictureRigs(t.Context(), parts, resources.pictures)
			for _, part := range parts {
				if !part.art.proxy {
					drawWorldPicture(graphics, view, resources.pictures[part.art.id], part)
				}
			}

			center := screenPoint(view, session.Point{X: 100}).X
			if arm.Height <= 0 || (arm.X < center) != (test.facing > 0) || weightCount != 1 {
				t.Fatalf("expected a raised left arm holding one weight, got arm %+v and %d weights", arm, weightCount)
			}
			angle := float64(test.angle) * math.Pi / 180
			tipX := float32(.31)
			if test.facing > 0 {
				tipX = .69
			}
			dx, dy := arm.Width*tipX-origin.X, arm.Height*.89-origin.Y
			handX := arm.X + float32(math.Cos(angle))*dx - float32(math.Sin(angle))*dy
			handY := arm.Y + float32(math.Sin(angle))*dx + float32(math.Cos(angle))*dy
			if !nearPicturePixel(weight.X+weight.Width/2, handX) || !nearPicturePixel(weight.Y+weight.Height/2, handY) {
				t.Errorf("weight %+v is not centered on the rotated hand at (%g, %g)", weight, handX, handY)
			}
		})
	}
}

func TestRookHookPivotsInHerRightHand(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	view := Camera{X: 100, Y: 160}.Viewport(1280, 720)
	for _, test := range []struct {
		name   string
		facing int
		pose   content.StateKey
		angle  float32
		gripX  float32
	}{
		{name: "hanging left", facing: -1, angle: -33, gripX: .31},
		{name: "warning right", facing: 1, pose: content.StateTelegraph, angle: 67, gripX: .69},
		{name: "sweep left", facing: -1, pose: content.StateActive, angle: 27, gripX: .31},
	} {
		t.Run(test.name, func(t *testing.T) {
			rook := directedItem{layer: layerActor, actor: actorRook, facing: test.facing, mask: [4]bool{false, true, true, true}, art: resolvedArt{proxy: true}, bounds: session.WorldRect{X: 86, Width: 28}, attackKey: "TXT-COUNTING-HOUSE-GATE-HOOK-WARNING", attackPose: test.pose}
			var hand, axle rl.Vector2
			var hookAngle float32
			graphics := (&worldSurface{}).api()
			graphics.texture = func(texture rl.Texture2D, _ rl.Rectangle, dest rl.Rectangle, origin rl.Vector2, angle float32, _ rl.Color) {
				switch texture.ID {
				case resources.pictures["char-rook-arm"].ID:
					hand = rl.Vector2{X: dest.X - origin.X + test.gripX*dest.Width, Y: dest.Y - origin.Y + .89*dest.Height}
				case resources.pictures["prop-rook-hook"].ID:
					axle, hookAngle = rl.Vector2{X: dest.X, Y: dest.Y}, angle
				}
			}

			parts := appendRigPictures(nil, bindings, "level-counting-house-gate", rook, 0, false)
			fitPictureRigs(t.Context(), parts, resources.pictures)
			for _, part := range parts {
				drawWorldPicture(graphics, view, resources.pictures[part.art.id], part)
			}

			if hand == (rl.Vector2{}) || !nearPicturePixel(hand.X, axle.X) || !nearPicturePixel(hand.Y, axle.Y) || hookAngle != test.angle {
				t.Errorf("hook at %v (%g°) missed Rook's right hand at %v", axle, hookAngle, hand)
			}
		})
	}
}

func TestAcceptedRigsRespectAllSocketMasksAndFacing(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	view := Camera{X: 100, Y: 160}.Viewport(1280, 720)
	for _, test := range []struct {
		actor   actorKind
		group   string
		core    string
		native  int
		ids     [4]string
		collars [4][2]float32
		order   [4]int
	}{
		{actor: actorSol, group: "level-lantern-quay", core: "char-sol-core", native: 1, ids: [4]string{"char-sol-arm-tarnished", "char-sol-arm-tarnished", "char-sol-leg-tarnished", "char-sol-leg-tarnished"}, collars: [4][2]float32{{66.0 / 541, .40}, {190.0 / 541, .45}, {492.0 / 541, .88}, {174.0 / 541, .915}}, order: [4]int{2, 0, 3, 1}},
		{actor: actorRook, group: "level-lantern-quay", core: "char-rook-core", native: -1, ids: [4]string{"char-rook-arm", "char-rook-arm", "char-rook-leg-pale", "char-rook-leg-dark"}, collars: [4][2]float32{{.71, .38}, {.82, .32}, {.60, .93}, {.82, .89}}, order: [4]int{3, 1, 2, 0}},
		{actor: actorGuard, group: "level-lantern-quay", core: "char-bailiff-core", native: -1, ids: [4]string{"char-bailiff-arm", "char-bailiff-arm", "char-bailiff-leg", "char-bailiff-leg"}, collars: [4][2]float32{{.64, .40}, {.92, .39}, {.55, .91}, {.81, .88}}, order: [4]int{3, 1, 2, 0}},
		{actor: actorAnsel, group: "level-tally-loft", core: "char-ansel-core", native: -1, ids: [4]string{2: "char-ansel-leg", 3: "char-ansel-leg"}, collars: [4][2]float32{2: {.40, .99}, 3: {.72, .94}}, order: [4]int{3, 1, 2, 0}},
	} {
		t.Run(string(test.actor), func(t *testing.T) {
			for mask := range 16 {
				if test.actor == actorAnsel && mask != 12 {
					continue // His arms are part of the torso, not detachable pieces.
				}
				for _, facing := range []int{-1, 1} {
					item := directedItem{layer: layerActor, actor: test.actor, facing: facing, art: resolvedArt{proxy: true}, bounds: session.WorldRect{X: 86, Width: 28}, bright: [4]bool{true}, pose: "AN-PLAYER-RUN"}
					for i := range item.mask {
						item.mask[i] = mask&(1<<i) != 0
					}
					var torso rl.Rectangle
					var drawOrder []int
					var fitted [4]bool
					type limbDraw struct {
						id     uint32
						anchor rl.Vector2
						tint   rl.Color
					}
					var limbs []limbDraw
					coreOrder, hooks := -1, 0
					graphics := (&worldSurface{}).api()
					graphics.texture = func(texture rl.Texture2D, src, dest rl.Rectangle, _ rl.Vector2, _ float32, tint rl.Color) {
						if texture.ID == resources.pictures["prop-rook-hook"].ID {
							hooks++
							return
						}
						if (src.Width < 0) != (facing != test.native) {
							t.Errorf("mask %04b facing %d: wrong source orientation", mask, facing)
						}
						if texture.ID == resources.pictures[test.core].ID {
							torso, coreOrder = dest, len(limbs)
							return
						}
						limbs = append(limbs, limbDraw{id: texture.ID, anchor: rl.Vector2{X: dest.X, Y: dest.Y}, tint: tint})
					}

					parts := appendRigPictures(nil, bindings, test.group, item, 0, false)
					fitPictureRigs(t.Context(), parts, resources.pictures)
					for _, part := range parts {
						if !part.art.proxy {
							drawWorldPicture(graphics, view, resources.pictures[part.art.id], part)
						}
					}

					if torso.Height <= 0 {
						t.Fatalf("mask %04b lost its torso and open collars", mask)
					}
					if hooks > 1 || (hooks == 1) != (test.actor == actorRook && item.mask[1]) {
						t.Errorf("mask %04b: right-hand hook drew %d times", mask, hooks)
					}
					for _, limb := range limbs {
						matched := false
						for i, collar := range test.collars {
							if facing != test.native {
								collar[0] = 1 - collar[0]
							}
							if limb.id != resources.pictures[test.ids[i]].ID || !nearPicturePixel(limb.anchor.X, torso.X+torso.Width*collar[0]) || !nearPicturePixel(limb.anchor.Y, torso.Y+torso.Height*collar[1]) {
								continue
							}
							if fitted[i] || (test.actor == actorSol && (limb.tint.R == 255) != (i == 0)) {
								t.Errorf("mask %04b: socket %d duplicated or lost its tint", mask, i)
							}
							drawOrder = append(drawOrder, i)
							fitted[i], matched = true, true
							break
						}
						if !matched {
							t.Errorf("mask %04b: limb misses its painted collar at %v", mask, limb.anchor)
						}
					}
					var wantOrder []int
					wantCore := 0
					for depth, i := range test.order {
						if !item.mask[i] {
							continue
						}
						wantOrder = append(wantOrder, i)
						if depth < 2 {
							wantCore++
						}
					}
					if fitted != item.mask || !slices.Equal(drawOrder, wantOrder) || coreOrder != wantCore {
						t.Errorf("mask %04b facing %d: fitted %v, draw order %v with core at %d; want %v with core at %d", mask, facing, fitted, drawOrder, coreOrder, wantOrder, wantCore)
					}
				}
			}
		})
	}
}
