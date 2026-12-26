// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"math"
	"slices"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const (
	drizzleDrops = 24
	lightDrops   = 54
	steadyDrops  = 88
	heavyDrops   = 144
	paneDrops    = 12

	weatherTicksPerSecond = 120
	weatherCycleSeconds   = 480
	closingGradeTicks     = weatherTicksPerSecond
	kneeHeight            = 20

	quayFreight      content.EncounterID = "quay-freight"
	stairsWork       content.EncounterID = "stairs-work"
	stairsCrossing   content.EncounterID = "stairs-crossing"
	loftCellar       content.EncounterID = "loft-cellar"
	loftExit         content.EncounterID = "loft-exit"
	pierGrille       content.EncounterID = "pier-grille"
	gateOffer        content.EncounterID = "gate-offer"
	gatePassage      content.EncounterID = "gate-passage"
	pumpsNotice      content.EncounterID = "pumps-notice"
	pumpsCrossing    content.EncounterID = "pumps-crossing"
	hallOffice       content.EncounterID = "hall-office"
	hallInterview    content.EncounterID = "hall-interview"
	vaultCompare     content.EncounterID = "vault-compare"
	vaultDeclaration content.EncounterID = "vault-declaration"
	sealArena        content.EncounterID = "seal-arena"
)

type weatherProfile struct {
	grade    rl.Color
	fog      uint8
	drops    int
	dust     bool
	windows  []rainWindow
	fixtures []rl.Vector2
	lamps    []lampPool
}

// rainWindow locates the glass on the backdrop. Rows and columns keep
// streaks off the mullions; the loft's curved top is outside the rain grid.
type rainWindow struct {
	glass         rl.Rectangle
	columns, rows int
}

// A pool is placed relative to a fixed scene anchor, not to the player or aim.
// Its reach is a world-space radius so it follows the play plane as it scrolls.
type lampPool struct {
	point session.Point
	reach float32
	alpha uint8
}

func weatherFor(ctx context.Context, level content.LocationID, section content.EncounterID) weatherProfile {
	defer mon.Task()(&ctx)(nil)

	var weather weatherProfile
	switch level {
	case content.LevelLanternQuay:
		weather.grade = rl.Color{R: 22, G: 62, B: 69, A: 58}
		weather.drops = lightDrops
		switch section {
		case quayFreight:
			weather.lamps = []lampPool{poolAt(525, 55, 115, 48), poolAt(945, 58, 100, 39)}
		case quayLookout:
			weather.lamps = []lampPool{poolAt(470, 235, 108, 47)}
		default:
			weather.lamps = []lampPool{poolAt(170, 59, 126, 53)}
		}
	case content.LevelBrassStairs:
		weather.grade = rl.Color{R: 43, G: 62, B: 82, A: 46}
		weather.drops = steadyDrops
		weather.fixtures = []rl.Vector2{{X: .354, Y: .432}, {X: .613, Y: .240}, {X: .633, Y: .407}, {X: .875, Y: .139}, {X: .927, Y: .339}}
		switch section {
		case stairsWork:
			weather.lamps = []lampPool{poolAt(190, 134, 96, 42), poolAt(800, 135, 100, 42)}
		case stairsCrossing:
			weather.lamps = []lampPool{poolAt(545, 61, 103, 41), poolAt(1000, 59, 94, 40)}
		default:
			weather.lamps = []lampPool{poolAt(260, 57, 102, 42), poolAt(600, 61, 99, 42)}
		}
	case content.LevelTallyLoft:
		weather.grade = rl.Color{R: 104, G: 63, B: 36, A: 35}
		weather.dust = true
		weather.windows = []rainWindow{{glass: rl.Rectangle{X: .393, Y: .504, Width: .108, Height: .164}, columns: 3, rows: 2}}
		weather.fixtures = []rl.Vector2{{X: .103, Y: .693}, {X: .680, Y: .325}}
		switch section {
		case loftCellar:
			weather.lamps = []lampPool{poolAt(475, 57, 106, 48)}
		case loftExit:
			weather.lamps = []lampPool{poolAt(240, 48, 98, 47)}
		default:
			weather.lamps = []lampPool{poolAt(96, 28, 112, 54), poolAt(655, 65, 125, 52)}
		}
	case content.LevelPierNine:
		weather.grade = rl.Color{R: 44, G: 63, B: 80, A: 53}
		weather.fog, weather.drops = 45, drizzleDrops
		weather.fixtures = []rl.Vector2{{X: .424, Y: .396}}
		if section == pierGrille {
			weather.lamps = []lampPool{poolAt(1040, 58, 94, 27)}
		} else {
			weather.lamps = []lampPool{poolAt(870, 64, 95, 27)}
		}
	case content.LevelCountingHouseGate:
		weather.grade = rl.Color{R: 54, G: 56, B: 70, A: 49}
		weather.drops = heavyDrops
		weather.fixtures = []rl.Vector2{{X: .462, Y: .422}, {X: .911, Y: .422}}
		switch section {
		case gateOffer:
			weather.drops = 0
			weather.lamps = []lampPool{poolAt(175, 50, 100, 45), poolAt(470, 67, 112, 40)}
		case gatePassage:
			weather.lamps = []lampPool{poolAt(135, 54, 103, 43), poolAt(840, 58, 128, 49)}
		default:
			weather.lamps = []lampPool{poolAt(275, 70, 110, 43), poolAt(785, 75, 123, 44)}
		}
	case content.LevelSutureAnnex:
		weather.grade = rl.Color{R: 212, G: 234, B: 228, A: 29}
	case content.LevelDrownedPumps:
		weather.grade = rl.Color{R: 16, G: 53, B: 58, A: 55}
		weather.fog = 24
		weather.fixtures = []rl.Vector2{{X: .208, Y: .194}, {X: .515, Y: .194}, {X: .797, Y: .194}}
		switch section {
		case pumpsNotice:
			weather.lamps = []lampPool{poolAt(180, 59, 125, 51)}
		case pumpsCrossing:
			weather.lamps = []lampPool{poolAt(140, 57, 100, 43), poolAt(640, 59, 107, 44)}
		default:
			weather.lamps = []lampPool{poolAt(175, 63, 117, 49), poolAt(385, 62, 103, 45)}
		}
	case content.LevelCountingHouseHall:
		weather.grade = rl.Color{R: 88, G: 63, B: 70, A: 38}
		weather.fixtures = []rl.Vector2{{X: .045, Y: .791}, {X: .098, Y: .708}, {X: .268, Y: .786}, {X: .312, Y: .707}, {X: .447, Y: .787}, {X: .534, Y: .723}, {X: .681, Y: .788}}
		switch section {
		case hallOffice:
			weather.lamps = []lampPool{poolAt(230, 193, 91, 48)}
		case hallInterview:
			weather.lamps = []lampPool{poolAt(290, 48, 93, 47)}
		default:
			weather.lamps = []lampPool{poolAt(290, 49, 93, 47)}
		}
	case content.LevelVault:
		weather.grade = rl.Color{R: 62, G: 58, B: 54, A: 47}
		weather.dust = true
		x := 650.0
		switch section {
		case vaultCompare:
			x = 430
		case vaultDeclaration:
			x = 450
		}
		weather.lamps = []lampPool{poolAt(x, 54, 113, 54)}
	case content.LevelClosingSeal:
		weather.grade = rl.Color{R: 43, G: 33, B: 58, A: 52}
		weather.fixtures = []rl.Vector2{{X: .208, Y: .325}, {X: .542, Y: .325}, {X: .733, Y: .325}}
		weather.windows = []rainWindow{
			{glass: rl.Rectangle{X: .067, Y: .122, Width: .078, Height: .223}, columns: 4, rows: 4},
			{glass: rl.Rectangle{X: .231, Y: .122, Width: .079, Height: .223}, columns: 4, rows: 4},
			{glass: rl.Rectangle{X: .395, Y: .122, Width: .079, Height: .223}, columns: 4, rows: 4},
			{glass: rl.Rectangle{X: .562, Y: .122, Width: .077, Height: .223}, columns: 4, rows: 4},
		}
		switch section {
		case sealArena:
			weather.lamps = []lampPool{poolAt(880, 63, 124, 42)}
		case closingCounter:
			weather.lamps = []lampPool{poolAt(312, 53, 136, 54), poolAt(665, 50, 126, 36)}
		default:
			weather.lamps = []lampPool{poolAt(290, 159, 125, 47)}
		}
	}
	return weather
}

func poolAt(x, y float64, reach float32, alpha uint8) lampPool {
	return lampPool{point: session.Point{X: x, Y: y}, reach: reach, alpha: alpha}
}

type atmosphere struct {
	profile weatherProfile
	view    input.Viewport
	clock   float64
	still   bool
}

func (pool *effectPool) atmosphere(ctx context.Context, data session.FrameViewData, view input.Viewport, access settings.Accessibility) atmosphere {
	defer mon.Task()(&ctx)(nil)

	profile := weatherFor(ctx, data.World.Location, data.World.Encounter)
	if data.World.Location == content.LevelClosingSeal {
		confirmed := slices.Contains(data.Progress.Defeated, content.BossInterlock)
		amber := pool.closingLight(ctx, data.World.Tick, confirmed, access)
		profile.grade = blendWeatherColor(profile.grade, rl.Color{R: 151, G: 96, B: 44, A: 37}, amber)
	}
	var clock float64
	if !access.ReducedMotion {
		clock = float64(data.World.Tick%(weatherTicksPerSecond*weatherCycleSeconds)) / weatherTicksPerSecond
	}
	return atmosphere{profile: profile, view: view, clock: clock, still: access.ReducedMotion}
}

func (air atmosphere) rear(ctx context.Context, graphics graphicsAPI, floor float64) {
	defer mon.Task()(&ctx)(nil)

	if air.profile.fog != 0 {
		air.fog(graphics, floor, false)
	}
	frame := air.backdropRect(rl.Rectangle{Width: 1, Height: 1})
	for _, fixture := range air.profile.fixtures {
		center := rl.Vector2{X: frame.X + fixture.X*frame.Width, Y: frame.Y + fixture.Y*frame.Height}
		graphics.softOval(center, rl.Vector2{X: frame.Height * .058, Y: frame.Height * .075}, rl.Color{R: 247, G: 169, B: 80, A: 72})
	}
	// Pane coordinates are normalized to the stationary backdrop, not the
	// magnified play plane. Draw the glass effects before any foreground art.
	for index, window := range air.profile.windows {
		glass := air.backdropRect(window.glass)
		graphics.softOval(rl.Vector2{X: glass.X + glass.Width*.55, Y: glass.Y + glass.Height*.85},
			rl.Vector2{X: glass.Width * .65, Y: glass.Height * 1.4}, rl.Color{R: 166, G: 184, B: 184, A: 22})
		air.paneStreaks(graphics, glass, window.columns, window.rows, index)
	}
}

func (air atmosphere) shadows(ctx context.Context, graphics graphicsAPI, items []directedItem, world session.WorldView) {
	defer mon.Task()(&ctx)(nil)

	scale := float32(worldScale(air.view))
	for _, item := range items {
		if item.layer < layerStatic || item.layer > layerLoose || item.writ || item.bounds.Width <= 0 || item.bounds.Height <= 0 {
			continue
		}
		x := item.bounds.X + item.bounds.Width/2
		y, found := weatherSurface(world.Terrain, x, item.bounds.Y+1)
		if !found {
			continue
		}
		gap := max(0, item.bounds.Y-y)
		const shadowReach = 90
		if gap >= shadowReach {
			continue
		}
		strength := 1 - gap/shadowReach
		radius := float32(min(42, item.bounds.Width/2+gap*.10)) * scale
		position := screenPoint(air.view, session.Point{X: x, Y: y})
		graphics.softOval(position, rl.Vector2{X: radius, Y: scale * float32(2+gap*.065)}, rl.Color{R: 19, G: 16, B: 22, A: uint8(68 * strength)})
	}
}

func (air atmosphere) front(ctx context.Context, graphics graphicsAPI, world session.WorldView, floor float64) {
	defer mon.Task()(&ctx)(nil)

	frame := air.backdropRect(rl.Rectangle{Width: 1, Height: 1})
	graphics.rectangle(frame, air.profile.grade)
	for _, lamp := range air.profile.lamps {
		position := screenPoint(air.view, lamp.point)
		reach := lamp.reach * float32(worldScale(air.view))
		if position.X+reach < frame.X || position.X-reach > frame.X+frame.Width {
			continue
		}
		graphics.softOval(position, rl.Vector2{X: reach, Y: reach}, rl.Color{R: 249, G: 181, B: 88, A: lamp.alpha})
	}
	if air.profile.dust && !air.still {
		air.dust(graphics, frame)
	}
	if air.profile.fog != 0 {
		air.fog(graphics, floor, true)
	}
	if air.profile.drops != 0 && !air.still {
		sheltered := world.Encounter == gatePassage
		air.rain(graphics, frame, sheltered)
		air.splashes(graphics, world.Terrain, sheltered)
	}
}

// Sky and glass use the viewport's letterbox; pools and shadows use its world
// transform. These helpers are measured by the enclosing draw passes.
func (air atmosphere) backdropRect(area rl.Rectangle) rl.Rectangle {
	view := air.view
	return rl.Rectangle{
		X: float32(view.X) + area.X*float32(view.Width), Y: float32(view.Y) + area.Y*float32(view.Height),
		Width: area.Width * float32(view.Width), Height: area.Height * float32(view.Height),
	}
}

func (air atmosphere) fog(graphics graphicsAPI, floor float64, front bool) {
	frame := air.backdropRect(rl.Rectangle{Width: 1, Height: 1})
	floorY := screenPoint(air.view, session.Point{Y: floor}).Y
	const bands = 5
	for i := range bands {
		phase := float64(i)*1.83 + air.clock*(2*math.Pi/48)
		x := frame.X + frame.Width*(.25*float32(i)+.12*float32(math.Sin(phase)))
		y := floorY - frame.Height*(.025+.08*float32(i%3))
		radius := rl.Vector2{X: frame.Width * (.24 + .05*float32(i%2)), Y: frame.Height * (.075 + .013*float32(i))}
		color := rl.Color{R: 149, G: 179, B: 183, A: air.profile.fog}
		if front {
			scale := float32(worldScale(air.view))
			y = floorY - scale*float32(5+i%3*2)
			radius.X *= .65
			radius.Y = scale * (kneeHeight / 4)
			color.A /= 3
		}
		graphics.softOval(rl.Vector2{X: x, Y: y}, radius, color)
	}
}

func (air atmosphere) rain(graphics graphicsAPI, region rl.Rectangle, sheltered bool) {
	color := rl.Color{R: 185, G: 213, B: 220, A: 53}
	for i := range air.profile.drops {
		// Each drop has a repeatable phase; motion has no random frame-to-frame flicker.
		seed := float64(i*117%263) / 263
		x := math.Mod(seed+air.clock*.0625, 1)
		if rainShadow(sheltered, x, i) {
			continue
		}
		speed := .625 + .125*float64(i%4)
		phase := math.Mod(float64(i*83%199)/199+air.clock*speed, 1)
		air.streak(graphics, region, x, phase, .021+.005*float64(i%3), .16, color)
	}
}

func (air atmosphere) paneStreaks(graphics graphicsAPI, glass rl.Rectangle, columns, rows, window int) {
	if columns <= 0 || rows <= 0 {
		return
	}
	color := rl.Color{R: 185, G: 213, B: 220, A: 53}
	width, height := glass.Width/float32(columns), glass.Height/float32(rows)
	for i := range paneDrops {
		seed := i + window*paneDrops
		cell := seed * 7 % (columns * rows)
		pane := rl.Rectangle{
			X: glass.X + width*(float32(cell%columns)+.12), Y: glass.Y + height*(float32(cell/columns)+.10),
			Width: width * .76, Height: height * .80,
		}
		x := float64(seed*117%263) / 263
		phase := math.Mod(float64(seed*83%199)/199+air.clock*.125, 1)
		air.streak(graphics, pane, x, phase, .38, .008, color)
	}
}

func (air atmosphere) streak(graphics graphicsAPI, region rl.Rectangle, x, phase, length, slant float64, color rl.Color) {
	y := phase*(1+length) - length
	x *= 1 - slant*length
	fromY, toY := max(0, y), min(1, y+length)
	start := rl.Vector2{X: region.X + region.Width*float32(x+(fromY-y)*slant), Y: region.Y + region.Height*float32(fromY)}
	end := rl.Vector2{X: region.X + region.Width*float32(x+(toY-y)*slant), Y: region.Y + region.Height*float32(toY)}
	graphics.line(start, end, float32(air.view.Width/LogicalWidth), color)
}

func rainShadow(sheltered bool, x float64, index int) bool {
	return sheltered && x < .25 && index%3 != 0
}

func (air atmosphere) splashes(graphics graphicsAPI, terrain []session.WorldRect, sheltered bool) {
	scale := worldScale(air.view)
	if scale <= 0 {
		return
	}
	color := rl.Color{R: 185, G: 213, B: 220, A: 45}
	left := air.view.Target.X - air.view.Offset.X/air.view.Zoom
	width := air.view.Width / scale
	for i := range air.profile.drops / 8 {
		xFraction := float64(i*73%149) / 149
		if rainShadow(sheltered, xFraction, i) {
			continue
		}
		x := left + width*xFraction
		y, found := weatherSurface(terrain, x, math.Inf(1))
		if !found {
			continue
		}
		phase := math.Mod(air.clock*1.25+float64(i)*.371, 1)
		if phase > .18 {
			continue
		}
		point := screenPoint(air.view, session.Point{X: x, Y: y + phase*14})
		graphics.softOval(point, rl.Vector2{X: float32(scale * (1 + phase*14)), Y: float32(scale * .8)}, color)
	}
}

func (air atmosphere) dust(graphics graphicsAPI, frame rl.Rectangle) {
	const motes = 18
	color := rl.Color{R: 223, G: 193, B: 150, A: 48}
	scale := float32(air.view.Width / LogicalWidth)
	for i := range motes {
		x := .12 + .75*float32(i*17%motes)/motes + .05*float32(math.Sin(air.clock*(2*math.Pi/32)+float64(i)))
		y := .24 + .46*float32(i*11%motes)/motes + .025*float32(math.Cos(air.clock*(2*math.Pi/40)+float64(i)))
		graphics.circle(rl.Vector2{X: frame.X + frame.Width*x, Y: frame.Y + frame.Height*y}, scale*(.7+.35*float32(i%3)), color)
	}
}

func weatherSurface(terrain []session.WorldRect, x, ceiling float64) (float64, bool) {
	var surface float64
	found := false
	for _, solid := range terrain {
		y := solid.Y + solid.Height
		if x >= solid.X && x <= solid.X+solid.Width && y <= ceiling && (!found || y > surface) {
			surface, found = y, true
		}
	}
	return surface, found
}

func blendWeatherColor(from, to rl.Color, fraction float64) rl.Color {
	channel := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*fraction))
	}
	return rl.Color{R: channel(from.R, to.R), G: channel(from.G, to.G), B: channel(from.B, to.B), A: channel(from.A, to.A)}
}
