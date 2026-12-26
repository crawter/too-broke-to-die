// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

const (
	maxMarkerSegments = 128
	reticleArmLength  = 12
	reticleStroke     = 2
)

// markerShape keeps essential distinctions independent of color and audio.
type markerShape string

const (
	shapeSerrated markerShape = "serrated"
	shapeActive   markerShape = "active"
	shapeDormant  markerShape = "dormant"
	shapeSafe     markerShape = "safe"
	shapeDoorway  markerShape = "doorway"
	shapeCorners  markerShape = "corners"
	shapeRing     markerShape = "ring"
	shapeHold     markerShape = "hold-ring"
	shapeCross    markerShape = "cross"
	shapeDiamond  markerShape = "diamond"
	shapeHatch    markerShape = "hatch"
	shapeBroken   markerShape = "broken"
	shapeArrow    markerShape = "arrow"
	shapeWave     markerShape = "wave"
	shapeRelay    markerShape = "relay"
	shapeBracket  markerShape = "closed-bracket"
	shapeHexagon  markerShape = "hexagon"
	shapeDotted   markerShape = "dotted"
	shapePending  markerShape = "pending"
	shapeSaved    markerShape = "saved"
	shapeLine     markerShape = "line"
)

func markerFor(marker session.WorldMarker) markerShape {
	switch marker.Kind {
	case "danger", "hazard":
		switch marker.Key {
		case content.StateActive:
			return shapeActive
		case content.StateWaiting:
			return shapeDormant
		case content.StateRefuge:
			return shapeSafe
		case content.StateTelegraph:
			return shapeSerrated
		default:
			return ""
		}
	case "immune":
		return shapeHexagon
	case "refuge":
		return shapeDotted
	case "interaction", "interact", "limb":
		if marker.Key == content.StateProtected {
			return shapeCross
		}
		return shapeHold
	case "object", "actor":
		return shapeCorners
	case "receptor":
		return shapeRing
	case "projectile":
		return shapeArrow
	case "smear":
		return shapeWave
	case "boss", "evidence", "gate", "recovery":
		switch marker.Key {
		case content.StateProtected:
			return shapeBracket
		case content.StateExposed:
			return shapeBroken
		case content.StateRefuge:
			return shapeDotted
		case content.StateSaved, content.StateDefeated, content.StateSealed:
			return shapeSaved
		case content.StateFailed:
			return shapeCross
		case content.StatePending:
			return shapePending
		default:
			return shapeCorners
		}
	case "relay":
		if marker.Key == content.StateDefeated {
			return shapeSaved
		}
		return shapeRelay
	}
	return ""
}

func impactShape(kind string) markerShape {
	switch kind {
	case "terrain":
		return shapeCross
	case "receptor":
		return shapeRing
	case "invalid":
		return shapeDiamond
	}
	return ""
}

// Mouse coordinates stay in logical screen space. Controller aim follows
// the world projection used by the trajectory, including shake.
func reticlePoint(view input.Viewport, aim session.AimView, player session.Point) (rl.Vector2, bool) {
	if !aim.Visible || view.Width <= 0 || view.Height <= 0 {
		return rl.Vector2{}, false
	}
	scale := view.Width / LogicalWidth
	if aim.Reticle.Pointer {
		if !aim.Reticle.Visible {
			return rl.Vector2{}, false
		}
		x, y := aim.Reticle.X, aim.Reticle.Y
		if !validPoint(session.Point{X: x, Y: y}) || x < 0 || x >= LogicalWidth || y < 0 || y >= LogicalHeight {
			return rl.Vector2{}, false
		}
		return rl.Vector2{X: float32(view.X + x*scale), Y: float32(view.Y + y*scale)}, true
	}
	if !validPoint(player) || !validPoint(aim.Direction) {
		return rl.Vector2{}, false
	}
	length := math.Hypot(aim.Direction.X, aim.Direction.Y)
	if length == 0 {
		return rl.Vector2{}, false
	}
	const reticleDistance = 96
	origin := session.Point{X: player.X, Y: player.Y + 29}
	if len(aim.Trajectory) != 0 && validPoint(aim.Trajectory[0]) {
		origin = aim.Trajectory[0]
	}
	target := session.Point{X: origin.X + reticleDistance*aim.Direction.X/length, Y: origin.Y + reticleDistance*aim.Direction.Y/length}
	return clipControllerReticle(view, screenPoint(view, origin), screenPoint(view, target))
}

// clipControllerReticle shortens the projected aim segment without changing
// its angle. The inset leaves room for the whole crosshair, not just its tip.
func clipControllerReticle(view input.Viewport, origin, target rl.Vector2) (rl.Vector2, bool) {
	inset := float32((reticleArmLength + reticleStroke) * view.Width / LogicalWidth)
	left, top := float32(view.X)+inset, float32(view.Y)+inset
	right, bottom := float32(view.X+view.Width)-inset, float32(view.Y+view.Height)-inset
	if left >= right || top >= bottom {
		return rl.Vector2{}, false
	}

	dx, dy := target.X-origin.X, target.Y-origin.Y
	enter, exit := float32(0), float32(1)
	for _, axis := range [2]struct{ origin, delta, low, high float32 }{
		{origin: origin.X, delta: dx, low: left, high: right},
		{origin: origin.Y, delta: dy, low: top, high: bottom},
	} {
		if axis.delta == 0 {
			if axis.origin < axis.low || axis.origin > axis.high {
				return rl.Vector2{}, false
			}
			continue
		}
		a, b := (axis.low-axis.origin)/axis.delta, (axis.high-axis.origin)/axis.delta
		enter = max(enter, min(a, b))
		exit = min(exit, max(a, b))
	}
	if enter > exit {
		return rl.Vector2{}, false
	}
	if exit == 1 {
		return target, true
	}
	return rl.Vector2{X: origin.X + exit*dx, Y: origin.Y + exit*dy}, true
}

func drawReticle(point rl.Vector2, scale float32) {
	drawReticleOn(nativeGraphics(), point, scale)
}

func drawReticleOn(graphics graphicsAPI, point rl.Vector2, scale float32) {
	graphics.ring(point, 9*scale, rl.Black)
	graphics.ring(point, 7*scale, rl.White)
	arm := reticleArmLength * scale
	graphics.line(rl.Vector2{X: point.X - arm, Y: point.Y}, rl.Vector2{X: point.X + arm, Y: point.Y}, reticleStroke*scale, rl.White)
	graphics.line(rl.Vector2{X: point.X, Y: point.Y - arm}, rl.Vector2{X: point.X, Y: point.Y + arm}, reticleStroke*scale, rl.White)
}

// drawMarker is called only after every asset and coordinate has been checked.
// Its shapes and labels sit above actors and decorations, with no world shake.
func drawMarker(view input.Viewport, font rl.Font, item drawItem, highContrast bool) {
	drawMarkerOn(nativeGraphics(), view, font, item, highContrast)
}

func drawMarkerOn(graphics graphicsAPI, view input.Viewport, font rl.Font, item drawItem, highContrast bool) {
	label := paintMarker(graphics, view, font, item, highContrast)
	if label.text != "" {
		label.draw(graphics, font)
	}
}

type markerLabel struct {
	text          string
	box           rl.Rectangle
	at            rl.Vector2
	size, spacing float32
	color         rl.Color
}

func (label markerLabel) draw(graphics graphicsAPI, font rl.Font) {
	graphics.rectangle(label.box, rl.Black)
	graphics.text(font, label.text, label.at, label.size, label.spacing, label.color)
}

func paintMarker(graphics graphicsAPI, view input.Viewport, font rl.Font, item drawItem, highContrast bool) markerLabel {
	scale := float32(worldScale(view))
	color := paper
	if item.shape == shapeActive || item.shape == shapeSerrated {
		color = danger
	}
	thickness := 2 * scale
	if highContrast {
		thickness = 4 * scale
	}
	if len(item.path) > 0 {
		if item.shape == shapeLine {
			for i := 1; i < len(item.path); i++ {
				start, end := screenPoint(view, item.path[i-1]), screenPoint(view, item.path[i])
				graphics.line(start, end, thickness+2*scale, ink)
				graphics.line(start, end, thickness, color)
			}
			return markerLabel{}
		}
		for i, point := range item.path {
			if i%4 == 0 || i == len(item.path)-1 {
				graphics.circle(screenPoint(view, point), 2.5*scale, color)
			}
		}
		return markerLabel{}
	}
	bounds := item.bounds
	if bounds.Width == 0 && bounds.Height == 0 {
		bounds.X, bounds.Y, bounds.Width, bounds.Height = item.point.X-8, item.point.Y-8, 16, 16
	}
	if bounds.Width == 0 {
		bounds.Width = 16
	}
	if bounds.Height == 0 {
		bounds.Height = 16
	}
	top := screenPoint(view, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
	w, h := float32(bounds.Width)*scale, float32(bounds.Height)*scale
	left, right, upper, lower := top.X, top.X+w, top.Y, top.Y+h
	if left >= float32(view.X+view.Width) || right <= float32(view.X) || upper >= float32(view.Y+view.Height) || lower <= float32(view.Y) {
		if item.edgeCue {
			drawEdgeCue(graphics, view, rl.Vector2{X: left + w/2, Y: upper + h/2}, color, highContrast)
		}
		return markerLabel{}
	}
	line := func(x1, y1, x2, y2 float32) {
		start, end := rl.Vector2{X: x1, Y: y1}, rl.Vector2{X: x2, Y: y2}
		graphics.line(start, end, thickness+2*scale, ink)
		graphics.line(start, end, thickness, color)
	}
	switch item.shape {
	case shapeSerrated:
		paintMarker(graphics, view, font, drawItem{bounds: bounds, shape: shapeDormant}, highContrast)
		for i := 0; i < 4; i++ {
			x := left + float32(i+1)*w/5
			staff := float32(i+1) * 5 * scale
			line(x, lower, x, lower-staff)
		}
		if item.pulse {
			line(left, lower+4*scale, right, lower+4*scale)
		}
	case shapeActive:
		graphics.outline(rl.Rectangle{X: left, Y: upper, Width: w, Height: h}, thickness, color)
		count := min(maxMarkerSegments, max(1, int(math.Ceil(float64(w/(24*scale))))))
		for i := 0; i < count; i++ {
			x := left + float32(i)*w/float32(count)
			next := left + float32(i+1)*w/float32(count)
			line(x, upper, (x+next)/2, upper+8*scale)
			line((x+next)/2, upper+8*scale, next, upper)
		}
		stripes := min(maxMarkerSegments, max(1, int(math.Ceil(float64((w+h)/(12*scale))))))
		for i := 0; i < stripes; i++ {
			offset := float32(i) * (w + h) / float32(stripes)
			x1 := left + max(0, offset-h)
			y1 := lower - min(h, offset)
			x2 := left + min(w, offset)
			y2 := lower - max(0, offset-w)
			line(x1, y1, x2, y2)
		}
	case shapeDormant:
		xCount := min(maxMarkerSegments, max(1, int(math.Ceil(float64(w/(16*scale))))))
		yCount := min(maxMarkerSegments, max(1, int(math.Ceil(float64(h/(16*scale))))))
		for i := 0; i < xCount; i += 2 {
			x1, x2 := left+float32(i)*w/float32(xCount), left+float32(i+1)*w/float32(xCount)
			line(x1, upper, x2, upper)
			line(x1, lower, x2, lower)
		}
		for i := 0; i < yCount; i += 2 {
			y1, y2 := upper+float32(i)*h/float32(yCount), upper+float32(i+1)*h/float32(yCount)
			line(left, y1, left, y2)
			line(right, y1, right, y2)
		}
	case shapeSafe:
		graphics.outline(rl.Rectangle{X: left, Y: upper, Width: w, Height: h}, thickness, color)
		line(left, upper+h/2, right, upper+h/2)
	case shapeDoorway:
		graphics.outline(rl.Rectangle{X: left, Y: upper, Width: w, Height: h}, thickness, color)
		graphics.outline(rl.Rectangle{X: left + 4*scale, Y: upper + 4*scale, Width: max(1, w-8*scale), Height: max(1, h-8*scale)}, thickness, color)
	case shapeCorners, shapeBroken:
		corner := 8 * scale
		line(left, upper, left+corner, upper)
		line(left, upper, left, upper+corner)
		line(right, upper, right-corner, upper)
		line(right, upper, right, upper+corner)
		line(left, lower, left+corner, lower)
		line(left, lower, left, lower-corner)
		line(right, lower, right-corner, lower)
		line(right, lower, right, lower-corner)
	case shapeRing, shapeHold:
		center := rl.Vector2{X: left + w/2, Y: upper + h/2}
		radius := max(w, h) / 2
		graphics.ring(center, radius+2*scale, ink)
		graphics.ring(center, radius, color)
		if item.shape == shapeHold {
			line(center.X, center.Y-radius-4*scale, center.X, center.Y-radius+4*scale)
		}
		if item.progress > 0 {
			segments := 32
			end := max(0, min(1, item.progress)) * 2 * math.Pi
			for i := 0; i < segments; i++ {
				a := float64(i) * end / float64(segments)
				b := float64(i+1) * end / float64(segments)
				line(center.X+float32(math.Sin(a))*(radius+4*scale), center.Y-float32(math.Cos(a))*(radius+4*scale), center.X+float32(math.Sin(b))*(radius+4*scale), center.Y-float32(math.Cos(b))*(radius+4*scale))
			}
		}
	case shapeBracket:
		line(left+8*scale, upper, left, upper)
		line(left, upper, left, lower)
		line(left, lower, left+8*scale, lower)
		line(right-8*scale, upper, right, upper)
		line(right, upper, right, lower)
		line(right, lower, right-8*scale, lower)
	case shapeRelay:
		graphics.outline(rl.Rectangle{X: left, Y: upper, Width: w, Height: h}, thickness, color)
		graphics.ring(rl.Vector2{X: left + w/2, Y: upper + h/2}, min(w, h)/3, color)
	case shapeHexagon:
		for i := 0; i < 6; i++ {
			a, b := float64(i)*math.Pi/3, float64(i+1)*math.Pi/3
			line(left+w/2+float32(math.Cos(a))*w/2, upper+h/2+float32(math.Sin(a))*h/2, left+w/2+float32(math.Cos(b))*w/2, upper+h/2+float32(math.Sin(b))*h/2)
		}
	case shapeDotted:
		xCount := min(maxMarkerSegments, max(1, int(math.Ceil(float64(w/(8*scale))))))
		yCount := min(maxMarkerSegments, max(1, int(math.Ceil(float64(h/(8*scale))))))
		for i := 0; i <= xCount; i++ {
			x := left + float32(i)*w/float32(xCount)
			graphics.circle(rl.Vector2{X: x, Y: upper}, thickness+scale, ink)
			graphics.circle(rl.Vector2{X: x, Y: lower}, thickness+scale, ink)
			graphics.circle(rl.Vector2{X: x, Y: upper}, thickness, color)
			graphics.circle(rl.Vector2{X: x, Y: lower}, thickness, color)
		}
		for i := 0; i <= yCount; i++ {
			y := upper + float32(i)*h/float32(yCount)
			graphics.circle(rl.Vector2{X: left, Y: y}, thickness+scale, ink)
			graphics.circle(rl.Vector2{X: right, Y: y}, thickness+scale, ink)
			graphics.circle(rl.Vector2{X: left, Y: y}, thickness, color)
			graphics.circle(rl.Vector2{X: right, Y: y}, thickness, color)
		}
	case shapePending:
		graphics.outline(rl.Rectangle{X: left, Y: upper, Width: w, Height: h}, thickness, color)
		line(left+w/3, upper+h/4, left+w/3, lower-h/4)
		line(left+2*w/3, upper+h/4, left+2*w/3, lower-h/4)
	case shapeSaved:
		line(left, upper+h/2, left+w/3, lower)
		line(left+w/3, lower, right, upper)
	case shapeDiamond:
		line(left+w/2, upper, right, upper+h/2)
		line(right, upper+h/2, left+w/2, lower)
		line(left+w/2, lower, left, upper+h/2)
		line(left, upper+h/2, left+w/2, upper)
	case shapeCross:
		line(left, upper, right, lower)
		line(left, lower, right, upper)
	case shapeHatch:
		graphics.outline(rl.Rectangle{X: left, Y: upper, Width: w, Height: h}, thickness, color)
		line(left, lower, right, upper)
		line(left, upper, right, lower)
	case shapeArrow:
		line(left, upper+h/2, right, upper+h/2)
		line(right-6*scale, upper, right, upper+h/2)
		line(right-6*scale, lower, right, upper+h/2)
	case shapeWave:
		line(left, upper+h/2, left+w/3, upper)
		line(left+w/3, upper, left+2*w/3, lower)
		line(left+2*w/3, lower, right, upper+h/2)
	}
	if item.label != "" {
		// Warning text is attached to world geometry but read at interface scale.
		canvasScale := float32(view.Width / LogicalWidth)
		fontSize := 20 * canvasScale
		padding := 2 * canvasScale
		size := graphics.measure(font, item.label, fontSize, canvasScale)
		minX, minY := float32(view.X)+padding, float32(view.Y)+padding
		maxX := float32(view.X+view.Width) - size.X - padding
		maxY := float32(view.Y+view.Height) - size.Y - padding
		position := rl.Vector2{X: max(minX, min(maxX, left)), Y: max(minY, min(maxY, upper-size.Y-padding))}
		return markerLabel{
			text: item.label, at: position, size: fontSize, spacing: canvasScale, color: color,
			box: rl.Rectangle{X: position.X - padding, Y: position.Y, Width: size.X + 2*padding, Height: size.Y},
		}
	}
	return markerLabel{}
}

// drawWorldMarkerLabels places callouts around the HUD and any saving notice.
func drawWorldMarkerLabels(ctx context.Context, graphics graphicsAPI, view input.Viewport, font rl.Font, panels []rl.Rectangle, rows []interfaceRow, labels []markerLabel, scale float32) {
	defer mon.Task()(&ctx)(nil)

	canvas := rl.Rectangle{X: float32(view.X), Y: float32(view.Y), Width: float32(view.Width), Height: float32(view.Height)}
	occupied := make([]rl.Rectangle, 0, len(panels)+len(rows)+len(labels))
	for _, panel := range panels {
		if panel.Width > 0 && panel.Height > 0 {
			occupied = append(occupied, panel)
		}
	}
	for _, row := range rows {
		box := row.backgroundBounds(scale)
		if row.style == rowSaving {
			// The saving ring sits 13 px left of the text, with a 4 px radius.
			left := row.x - 17*scale
			box.Width += box.X - left
			box.X = left
		}
		occupied = append(occupied, box)
	}
	for _, label := range labels {
		if box, ok := nearestLabelBox(canvas, label.box, occupied, 4*scale); ok {
			label.at.X += box.X - label.box.X
			label.at.Y += box.Y - label.box.Y
			label.box = box
			label.draw(graphics, font)
			occupied = append(occupied, box)
		}
	}
}

func nearestLabelBox(canvas, anchor rl.Rectangle, occupied []rl.Rectangle, gap float32) (rl.Rectangle, bool) {
	minX, minY := canvas.X, canvas.Y
	maxX, maxY := minX+canvas.Width-anchor.Width, minY+canvas.Height-anchor.Height
	if maxX < minX || maxY < minY {
		return rl.Rectangle{}, false
	}
	clamped := anchor
	clamped.X = min(max(anchor.X, minX), maxX)
	clamped.Y = min(max(anchor.Y, minY), maxY)
	if !markerBoxBlocked(clamped, occupied) {
		return clamped, true
	}
	// Otherwise the nearest free position lies on a canvas edge or along
	// an occupied box's clearance boundary on each axis.
	xs := []float32{clamped.X, minX, maxX}
	ys := []float32{clamped.Y, minY, maxY}
	for _, box := range occupied {
		xs = append(xs, box.X-anchor.Width-gap, box.X+box.Width+gap)
		ys = append(ys, box.Y-anchor.Height-gap, box.Y+box.Height+gap)
	}
	var result rl.Rectangle
	best := float32(math.Inf(1))
	for _, x := range xs {
		if x < minX || x > maxX {
			continue
		}
		for _, y := range ys {
			dx, dy := x-anchor.X, y-anchor.Y
			distance := dx*dx + dy*dy
			if y < minY || y > maxY || distance >= best {
				continue
			}
			candidate := rl.Rectangle{X: x, Y: y, Width: anchor.Width, Height: anchor.Height}
			if !markerBoxBlocked(candidate, occupied) {
				result, best = candidate, distance
			}
		}
	}
	return result, !math.IsInf(float64(best), 1)
}

func markerBoxBlocked(candidate rl.Rectangle, occupied []rl.Rectangle) bool {
	for _, box := range occupied {
		if candidate.X < box.X+box.Width && candidate.X+candidate.Width > box.X && candidate.Y < box.Y+box.Height && candidate.Y+candidate.Height > box.Y {
			return true
		}
	}
	return false
}

// drawEdgeCue replaces completely off-screen geometry with a directional cue
// in the logical canvas, rather than moving the warning's world bounds.
func drawEdgeCue(graphics graphicsAPI, view input.Viewport, center rl.Vector2, color rl.Color, highContrast bool) {
	left, top := float32(view.X), float32(view.Y)
	right, bottom := left+float32(view.Width), top+float32(view.Height)
	scale := float32(view.Width / LogicalWidth)
	inset := 24 * scale
	tip := rl.Vector2{X: max(left+inset, min(right-inset, center.X)), Y: max(top+inset, min(bottom-inset, center.Y))}
	dx, dy := center.X-tip.X, center.Y-tip.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length == 0 {
		return
	}
	dx, dy = dx/length, dy/length
	depth, spread := 12*scale, 8*scale
	thickness := 2 * scale
	if highContrast {
		thickness = 4 * scale
	}
	for _, side := range []float32{-1, 1} {
		end := rl.Vector2{X: tip.X - depth*dx - side*spread*dy, Y: tip.Y - depth*dy + side*spread*dx}
		graphics.line(tip, end, thickness+2*scale, ink)
		graphics.line(tip, end, thickness, color)
	}
}
