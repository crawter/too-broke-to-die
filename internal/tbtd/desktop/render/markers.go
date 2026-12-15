// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

const maxMarkerSegments = 128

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

// reticlePoint uses the unshaken viewport; mouse coordinates stay fixed in
// logical screen space, while controller aim is projected from the player.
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
	target := session.Point{X: player.X + 96*aim.Direction.X/length, Y: player.Y + 29 + 96*aim.Direction.Y/length}
	point := screenPoint(view, target)
	if float64(point.X) < view.X || float64(point.X) >= view.X+view.Width || float64(point.Y) < view.Y || float64(point.Y) >= view.Y+view.Height {
		return rl.Vector2{}, false
	}
	return point, true
}

func drawReticle(point rl.Vector2, scale float32) {
	drawReticleOn(nativeGraphics(), point, scale)
}

func drawReticleOn(graphics graphicsAPI, point rl.Vector2, scale float32) {
	graphics.ring(point, 9*scale, rl.Black)
	graphics.ring(point, 7*scale, rl.White)
	graphics.line(rl.Vector2{X: point.X - 12*scale, Y: point.Y}, rl.Vector2{X: point.X + 12*scale, Y: point.Y}, 2*scale, rl.White)
	graphics.line(rl.Vector2{X: point.X, Y: point.Y - 12*scale}, rl.Vector2{X: point.X, Y: point.Y + 12*scale}, 2*scale, rl.White)
}

// drawMarker is called only after every asset and coordinate has been checked.
// Its shapes and labels sit above actors and decorations, with no world shake.
func drawMarker(view input.Viewport, font rl.Font, item drawItem, highContrast bool) {
	drawMarkerOn(nativeGraphics(), view, font, item, highContrast)
}

func drawMarkerOn(graphics graphicsAPI, view input.Viewport, font rl.Font, item drawItem, highContrast bool) {
	scale := float32(view.Width / LogicalWidth)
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
			return
		}
		for i, point := range item.path {
			if i%4 == 0 || i == len(item.path)-1 {
				graphics.circle(screenPoint(view, point), 2.5*scale, color)
			}
		}
		return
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
	line := func(x1, y1, x2, y2 float32) {
		start, end := rl.Vector2{X: x1, Y: y1}, rl.Vector2{X: x2, Y: y2}
		graphics.line(start, end, thickness+2*scale, ink)
		graphics.line(start, end, thickness, color)
	}
	switch item.shape {
	case shapeSerrated:
		drawMarkerOn(graphics, view, font, drawItem{bounds: bounds, shape: shapeDormant}, highContrast)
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
		position := rl.Vector2{X: left, Y: upper - 22*scale}
		size := graphics.measure(font, item.label, 20*scale, scale)
		graphics.rectangle(rl.Rectangle{X: position.X - 2*scale, Y: position.Y, Width: size.X + 4*scale, Height: size.Y}, rl.Black)
		graphics.text(font, item.label, position, 20*scale, scale, color)
	}
}
