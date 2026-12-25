// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"slices"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ renderResources = (*weatherResources)(nil)

type weatherResources struct {
	worldResources
}

func (resources *weatherResources) Status(ctx context.Context, _ string) (content.AssetStatus, error) {
	return content.AssetAccepted, ctx.Err()
}

func (resources *weatherResources) Texture(ctx context.Context, id string) ([]rl.Texture2D, error) {
	pictures := map[string]rl.Texture2D{
		"sky":   {ID: 11, Width: 1280, Height: 720},
		"floor": {ID: 12, Width: 256, Height: 32},
		"body":  {ID: 13, Width: 68, Height: 92},
	}
	return []rl.Texture2D{pictures[id]}, ctx.Err()
}

type weatherPrimitive uint8

const (
	weatherRectangle weatherPrimitive = iota
	weatherOval
	weatherLine
	weatherDot
	weatherTexture
	weatherText
	weatherWarning
)

type weatherPaint struct {
	kind       weatherPrimitive
	color      rl.Color
	rect       rl.Rectangle
	start, end rl.Vector2
	texture    uint32
}

func weatherCapture(paints *[]weatherPaint) graphicsAPI {
	graphics := (&worldSurface{}).api()
	graphics.rectangle = func(rect rl.Rectangle, color rl.Color) {
		*paints = append(*paints, weatherPaint{kind: weatherRectangle, rect: rect, color: color})
	}
	graphics.softOval = func(center, radii rl.Vector2, color rl.Color) {
		*paints = append(*paints, weatherPaint{kind: weatherOval, start: center, end: radii, color: color})
	}
	graphics.line = func(start, end rl.Vector2, _ float32, color rl.Color) {
		*paints = append(*paints, weatherPaint{kind: weatherLine, start: start, end: end, color: color})
	}
	graphics.circle = func(center rl.Vector2, _ float32, color rl.Color) {
		*paints = append(*paints, weatherPaint{kind: weatherDot, start: center, color: color})
	}
	graphics.texture = func(texture rl.Texture2D, _, dst rl.Rectangle, _ rl.Vector2, _ float32, color rl.Color) {
		*paints = append(*paints, weatherPaint{kind: weatherTexture, texture: texture.ID, rect: dst, color: color})
	}
	graphics.text = func(_ rl.Font, _ string, position rl.Vector2, _, _ float32, color rl.Color) {
		*paints = append(*paints, weatherPaint{kind: weatherText, start: position, color: color})
	}
	graphics.outline = func(rect rl.Rectangle, _ float32, color rl.Color) {
		if color == danger {
			*paints = append(*paints, weatherPaint{kind: weatherWarning, rect: rect, color: color})
		}
	}
	return graphics
}

func drawWeather(ctx context.Context, pool *effectPool, data session.FrameViewData, targetX float64, access settings.Accessibility) []weatherPaint {
	var paints []weatherPaint
	graphics := weatherCapture(&paints)
	view := input.Viewport{X: 20, Y: 30, Width: 1280, Height: 720, Target: input.Point{X: targetX, Y: 80}, Offset: input.Point{X: 640, Y: 360}, Zoom: 2.25}
	air := pool.atmosphere(ctx, data, view, access)
	air.rear(ctx, graphics, 0)
	air.front(ctx, graphics, data.World, 0)
	return paints
}

func TestAtmosphericTreatments(t *testing.T) {
	for _, test := range []struct {
		name    string
		level   content.LocationID
		section content.EncounterID
		targetX float64
		grade   rl.Color
		lamps   int
		fog     uint8
		rain    int
		panes   []rl.Rectangle
		dust    bool
	}{
		{name: "dusk and light rain", level: content.LevelLanternQuay, section: "quay-freight", targetX: 735, grade: rl.Color{R: 22, G: 62, B: 69, A: 58}, lamps: 2, rain: 54},
		{name: "blue grey and steady rain", level: content.LevelBrassStairs, section: "stairs-writ", grade: rl.Color{R: 43, G: 62, B: 82, A: 46}, lamps: 2, rain: 88},
		{name: "warm loft and wet glass only", level: content.LevelTallyLoft, section: "loft-work", grade: rl.Color{R: 104, G: 63, B: 36, A: 35}, lamps: 2, panes: []rl.Rectangle{{X: 523, Y: 392, Width: 139, Height: 121}}, dust: true},
		{name: "ash blue with dense fog and drizzle", level: content.LevelPierNine, section: "pier-old-gate", targetX: 750, grade: rl.Color{R: 44, G: 63, B: 80, A: 53}, lamps: 1, fog: 45, rain: 24},
		{name: "slate forecourt in heavy rain", level: content.LevelCountingHouseGate, section: "gate-arena", targetX: 520, grade: rl.Color{R: 54, G: 56, B: 70, A: 49}, lamps: 2, rain: 144},
		{name: "dry sheltered gate counter", level: content.LevelCountingHouseGate, section: "gate-offer", grade: rl.Color{R: 54, G: 56, B: 70, A: 49}, lamps: 2},
		{name: "flat cool dry ward", level: content.LevelSutureAnnex, section: "annex-clinic", grade: rl.Color{R: 212, G: 234, B: 228, A: 29}},
		{name: "deep teal thin mist no rain", level: content.LevelDrownedPumps, section: "pumps-notice", grade: rl.Color{R: 16, G: 53, B: 58, A: 55}, lamps: 1, fog: 24},
		{name: "plum stone with desk pool", level: content.LevelCountingHouseHall, section: "hall-office", grade: rl.Color{R: 88, G: 63, B: 70, A: 38}, lamps: 1},
		{name: "cool umber dust and reading pool", level: content.LevelVault, section: "vault-records", grade: rl.Color{R: 62, G: 58, B: 54, A: 47}, lamps: 1, dust: true},
		{name: "night plum and high wet panes", level: content.LevelClosingSeal, section: "seal-counter", grade: rl.Color{R: 43, G: 33, B: 58, A: 52}, lamps: 2, panes: []rl.Rectangle{
			{X: 105, Y: 117, Width: 102, Height: 162}, {X: 315, Y: 117, Width: 103, Height: 162},
			{X: 525, Y: 117, Width: 103, Height: 162}, {X: 739, Y: 117, Width: 100, Height: 162},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := session.FrameViewData{World: session.WorldView{Location: test.level, Encounter: test.section, Tick: 37}}

			targetX := test.targetX
			if targetX == 0 {
				targetX = 420
			}

			paints := drawWeather(t.Context(), &effectPool{}, data, targetX, settings.Accessibility{})

			var lamps, rearFog, frontFog, rain, shafts, dots int
			var grade rl.Color
			for _, paint := range paints {
				switch paint.kind {
				case weatherRectangle:
					if paint.rect != (rl.Rectangle{X: 20, Y: 30, Width: 1280, Height: 720}) {
						t.Fatalf("grade escaped letterbox: %+v", paint.rect)
					}
					grade = paint.color
				case weatherOval:
					switch paint.color.R {
					case 249:
						lamps++
					case 166:
						shafts++
					case 149:
						if paint.color.A == test.fog {
							rearFog++
						} else if paint.color.A == test.fog/3 && paint.start.Y-paint.end.Y >= 525 {
							frontFog++
						} else {
							t.Errorf("front wisp climbed past knees or lost its thin alpha: %+v", paint)
						}
					}
				case weatherDot:
					dots++
				case weatherLine:
					rain++
					if len(test.panes) != 0 && !slices.ContainsFunc(test.panes, func(pane rl.Rectangle) bool {
						return withinWorldRect(pane, float64(paint.start.X), float64(paint.start.Y)) && withinWorldRect(pane, float64(paint.end.X), float64(paint.end.Y))
					}) {
						t.Errorf("indoor rain left the glass: %+v", paint)
					}
				}
			}
			wantBands := 0
			if test.fog != 0 {
				wantBands = 5
			}
			if grade != test.grade || lamps != test.lamps || rearFog != wantBands || frontFog != wantBands || (dots > 0) != test.dust || shafts != len(test.panes) || rain != test.rain+12*len(test.panes) {
				t.Fatalf("unexpected treatment: grade %v, lamps %d, rear/front fog %d/%d, shafts %d, rain %d, dust %d", grade, lamps, rearFog, frontFog, shafts, rain, dots)
			}
		})
	}
}

func TestAtmosphereCompositesBetweenPicturesAndWarnings(t *testing.T) {
	ui := englishInterface(t)
	data, levels := directedFixture()
	data.World.Location, data.World.Encounter = content.LevelPierNine, "pier-old-gate"
	data.Entities[0].X = 800
	data.World.Terrain = []session.WorldRect{{X: 0, Y: -20, Width: 1200, Height: 20}}
	data.World.Markers = []session.WorldMarker{{Kind: "danger", Key: content.StateActive, Bounds: session.WorldRect{X: 775, Width: 50, Height: 32}}}
	levels.Levels[0].Level.ID = data.World.Location
	ui.levels = levels
	bindings := bindingFixture{
		{group: "shared", key: content.AssetBackdrop}: {id: "sky"},
		{group: "shared", key: content.AssetTerrain}:  {id: "floor"},
		{group: "shared", key: content.AssetSolCore}:  {id: "body"},
	}
	var paints []weatherPaint
	renderer, err := newRenderer(t.Context(), &weatherResources{}, weatherCapture(&paints), func() uint64 { return 1 }, ui, WithAssetResolver(bindings))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := renderer.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})
	view := frameView(t, data)

	_, err = renderer.Draw(t.Context(), view, 1280, 720, 0, settings.Accessibility{})
	if err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		name  string
		match func(weatherPaint) bool
	}{
		{name: "backdrop picture", match: func(p weatherPaint) bool { return p.texture == 11 }},
		{name: "rear fog", match: func(p weatherPaint) bool { return p.kind == weatherOval && p.color.R == 149 && p.color.A == 45 }},
		{name: "painted fixture halo", match: func(p weatherPaint) bool {
			return p.kind == weatherOval && p.color.R == 247 && p.start.X > 530 && p.start.X < 550
		}},
		{name: "terrain picture", match: func(p weatherPaint) bool { return p.texture == 12 }},
		{name: "contact shadow", match: func(p weatherPaint) bool { return p.kind == weatherOval && p.color.R == 19 }},
		{name: "actor picture", match: func(p weatherPaint) bool { return p.texture == 13 }},
		{name: "ambient grade", match: func(p weatherPaint) bool { return p.kind == weatherRectangle && p.color.A == 53 }},
		{name: "lamp pool", match: func(p weatherPaint) bool { return p.kind == weatherOval && p.color.R == 249 }},
		{name: "front fog", match: func(p weatherPaint) bool { return p.kind == weatherOval && p.color.R == 149 && p.color.A == 15 }},
		{name: "drizzle", match: func(p weatherPaint) bool { return p.kind == weatherLine && p.color.R == 185 }},
		{name: "essential warning", match: func(p weatherPaint) bool { return p.kind == weatherWarning }},
		{name: "HUD", match: func(p weatherPaint) bool { return p.kind == weatherText }},
	}
	last := -1
	for _, step := range steps {
		index := slices.IndexFunc(paints, step.match)
		if index <= last {
			t.Fatalf("%s missing or out of order: operation %d, previous operation %d", step.name, index, last)
		}
		last = index
	}
}

func TestAtmosphereReducedMotionAndSteadyLight(t *testing.T) {
	for _, test := range []struct {
		name  string
		level content.LocationID
		lines bool
		fog   bool
	}{
		{name: "outdoor rain stops, fog stays", level: content.LevelPierNine, fog: true},
		{name: "window streaks stay still", level: content.LevelTallyLoft, lines: true},
		{name: "dust stops", level: content.LevelVault},
	} {
		t.Run(test.name, func(t *testing.T) {
			first := session.FrameViewData{World: session.WorldView{Location: test.level, Tick: 20}}
			later := first
			later.World.Tick = 320
			still := settings.Accessibility{ReducedMotion: true}

			moving := drawWeather(t.Context(), &effectPool{}, first, 420, settings.Accessibility{})
			advanced := drawWeather(t.Context(), &effectPool{}, later, 420, settings.Accessibility{})
			reduced := drawWeather(t.Context(), &effectPool{}, first, 420, still)
			settled := drawWeather(t.Context(), &effectPool{}, later, 420, still)

			if slices.Equal(moving, advanced) || !slices.Equal(reduced, settled) {
				t.Fatal("decorative weather must advance normally and hold still under reduced motion")
			}
			if slices.ContainsFunc(reduced, func(p weatherPaint) bool { return p.kind == weatherOval && p.color.R == 149 }) != test.fog {
				t.Fatal("reduced motion changed whether mist is visible")
			}
			if slices.ContainsFunc(reduced, func(p weatherPaint) bool { return p.kind == weatherLine }) != test.lines || slices.ContainsFunc(reduced, func(p weatherPaint) bool { return p.kind == weatherDot }) {
				t.Fatal("reduced motion retained outdoor rain or dust, or lost the stationary glass detail")
			}
			if !slices.Equal(steadyLight(moving), steadyLight(advanced)) || !slices.Equal(steadyLight(moving), steadyLight(reduced)) {
				t.Fatal("ambient lighting must not flash or depend on the weather clock")
			}
		})
	}
}

func TestClosingSealLightFollowsAcknowledgedVictory(t *testing.T) {
	data := session.FrameViewData{
		World: session.WorldView{Location: content.LevelClosingSeal, Encounter: "seal-arena", Tick: 100},
		Boss:  session.BossView{ID: content.BossInterlock, Health: 0},
		Save:  session.SavePending,
	}
	pool, reducedPool := &effectPool{}, &effectPool{}
	still := settings.Accessibility{ReducedMotion: true}
	grade := func(pool *effectPool, access settings.Accessibility) rl.Color {
		return pool.atmosphere(t.Context(), data, input.Viewport{}, access).profile.grade
	}
	plum := rl.Color{R: 43, G: 33, B: 58, A: 52}
	amber := rl.Color{R: 151, G: 96, B: 44, A: 37}

	pending := grade(pool, settings.Accessibility{})
	grade(reducedPool, still)
	data.Save = session.SaveError
	failed := grade(pool, settings.Accessibility{})
	data.Save = session.SaveConfirmed
	data.Progress.Defeated = []content.EncounterID{content.BossInterlock}
	start := grade(pool, settings.Accessibility{})
	reduced := grade(reducedPool, still)
	data.World.Tick = 160
	midpoint := grade(pool, settings.Accessibility{})
	data.World.Tick = 220
	completed := grade(pool, settings.Accessibility{})
	data.World.Encounter, data.Save = "seal-counter", session.SaveError
	restored := grade(&effectPool{}, settings.Accessibility{})

	if pending != plum || failed != plum || start != plum || midpoint != (rl.Color{R: 97, G: 65, B: 51, A: 45}) || completed != amber || reduced != amber || restored != amber {
		t.Fatalf("victory grade sequence: pending %v failed %v start %v middle %v complete %v reduced %v restored %v", pending, failed, start, midpoint, completed, reduced, restored)
	}
}

func TestRainSplashesAndContactShadowsUseTerrain(t *testing.T) {
	view := input.Viewport{Width: 1280, Height: 720, Target: input.Point{X: 340, Y: 80}, Offset: input.Point{X: 640, Y: 360}, Zoom: 2.25}
	data := session.FrameViewData{World: session.WorldView{Location: content.LevelLanternQuay, Terrain: []session.WorldRect{{X: 0, Y: -20, Width: 800, Height: 20}}}}
	air := (&effectPool{}).atmosphere(t.Context(), data, view, settings.Accessibility{})
	items := []directedItem{
		{layer: layerActor, bounds: session.WorldRect{X: 100, Width: 28, Height: 64}},
		{layer: layerLoose, bounds: session.WorldRect{X: 100, Y: 45, Width: 28, Height: 12}},
		{layer: layerLoose, bounds: session.WorldRect{X: 810, Width: 28, Height: 12}},
	}
	var paints []weatherPaint
	graphics := weatherCapture(&paints)

	air.shadows(t.Context(), graphics, items, data.World)
	shadows := len(paints)
	air.front(t.Context(), graphics, data.World, 0)

	if shadows != 2 || paints[0].start != paints[1].start || paints[0].start.Y != 540 || paints[0].end.X >= paints[1].end.X || paints[0].color.A <= paints[1].color.A {
		t.Fatalf("shadow must stay at the deck while tightening and deepening at contact: %+v", paints[:shadows])
	}
	if !slices.ContainsFunc(paints[shadows:], func(p weatherPaint) bool {
		return p.kind == weatherOval && p.color.R == 185 && p.start.Y >= 534 && p.start.Y <= 540
	}) {
		t.Fatal("outdoor rain emitted no splash at deck height")
	}
}

func steadyLight(paints []weatherPaint) []weatherPaint {
	var light []weatherPaint
	for _, paint := range paints {
		if paint.kind == weatherRectangle || (paint.kind == weatherOval && (paint.color.R == 249 || paint.color.R == 247 || paint.color.R == 166)) {
			light = append(light, paint)
		}
	}
	return light
}
