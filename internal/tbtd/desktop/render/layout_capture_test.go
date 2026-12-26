// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type layoutCapture struct {
	underline rl.Rectangle

	t        *testing.T
	fonts    layoutFont
	names    map[uint32]string
	canvas   rl.Rectangle
	clip     rl.Rectangle
	clipped  bool
	trace    []layoutOp
	clips    []layoutClip
	texts    []capturedText
	outlines []rl.Rectangle
	pictures int
}

type layoutOp struct {
	line    string
	picture layoutPicture
	visible bool
}

type layoutPicture struct {
	name          string
	width, height int32
}

type layoutClip struct {
	start, end int
	area       rl.Rectangle
}

type capturedText struct {
	value   string
	ink     rl.Rectangle
	focus   bool
	clipped bool
}

func (capture *layoutCapture) api() graphicsAPI {
	return graphicsAPI{
		line: func(from, to rl.Vector2, width float32, color rl.Color) {
			// DrawLineEx is a quad with perpendicular thickness and flat ends.
			length := math.Hypot(float64(to.X-from.X), float64(to.Y-from.Y))
			var dx, dy float32
			if length > 0 {
				dx = float32(math.Abs(float64(to.Y-from.Y))/length) * width / 2
				dy = float32(math.Abs(float64(to.X-from.X))/length) * width / 2
			}
			bounds := layoutBox(min(from.X, to.X)-dx, min(from.Y, to.Y)-dy, max(from.X, to.X)+dx, max(from.Y, to.Y)+dy)
			capture.checkShape("line", bounds)
			capture.record("line %s→%s %s stroke=%s", layoutPoint(from), layoutPoint(to), layoutColor(color), layoutNumber(width))
		},
		circle: func(at rl.Vector2, radius float32, color rl.Color) {
			capture.oval("circle", at, rl.Vector2{X: radius, Y: radius}, color)
		},
		ring: func(at rl.Vector2, radius float32, color rl.Color) {
			capture.oval("ring", at, rl.Vector2{X: radius, Y: radius}, color)
		},
		softOval:  func(at, radii rl.Vector2, color rl.Color) { capture.oval("soft-oval", at, radii, color) },
		rectangle: func(rect rl.Rectangle, color rl.Color) {
			capture.shape("rectangle", rect, color, "")
			if color == lamp && rect.Height == 2 {
				capture.underline = rect
			}
		},
		outline: func(rect rl.Rectangle, stroke float32, color rl.Color) {
			capture.shape("outline", rect, color, " stroke="+layoutNumber(stroke))
			if color == lamp || color == paper {
				capture.outlines = append(capture.outlines, rect)
			}
		},
		texture: capture.picture,
		text:    capture.text,
		measure: func(_ rl.Font, text string, size, spacing float32) rl.Vector2 {
			return capture.fonts.measure(text, size, spacing)
		},
		glyph: func(_ rl.Font, value rune) int32 { return int32(capture.fonts.lookup(value).Value) },
		beginScissor: func(x, y, width, height int32) {
			if capture.clipped {
				capture.t.Error("nested scissor would replace the active raylib scissor")
				return
			}
			capture.clipped = true
			capture.clip = rl.Rectangle{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)}
			capture.checkBounds("scissor", capture.clip, capture.canvas)
			capture.clips = append(capture.clips, layoutClip{start: len(capture.trace), area: capture.clip})
		},
		endScissor: func() {
			if !capture.clipped {
				capture.t.Error("scissor ended without beginning")
				return
			}
			capture.clipped = false
			capture.clips[len(capture.clips)-1].end = len(capture.trace)
		},
	}
}

func (capture *layoutCapture) text(_ rl.Font, text string, at rl.Vector2, size, spacing float32, color rl.Color) {
	measured := capture.fonts.measure(text, size, spacing)
	logical := rl.Rectangle{X: at.X, Y: at.Y, Width: measured.X, Height: measured.Y}
	ink := capture.fonts.ink(text, at, size, spacing)
	capture.checkBounds(fmt.Sprintf("text %q", text), ink, capture.visibleArea())
	rule := capture.underline
	focused := rule.X == at.X && rule.Y == at.Y+size*1.2 && rule.Width == measured.X && rule.Height > 0
	capture.underline = rl.Rectangle{}
	for _, outline := range capture.outlines {
		if math.Abs(float64(outline.X+4-at.X)) < layoutEpsilon && math.Abs(float64(outline.Y-at.Y)) < layoutEpsilon &&
			math.Abs(float64(outline.Height-size*1.2)) < layoutEpsilon && layoutContains(outline, ink) && layoutContains(capture.visibleArea(), outline) {
			focused = true
		}
	}
	entry := capturedText{value: text, ink: ink, focus: focused, clipped: capture.clipped}
	for _, earlier := range capture.texts {
		if overlap := layoutIntersection(earlier.ink, ink); overlap.Width > layoutEpsilon && overlap.Height > layoutEpsilon {
			capture.t.Errorf("text %q at %s overlaps %q at %s", text, layoutRect(ink), earlier.value, layoutRect(earlier.ink))
		}
	}
	capture.texts = append(capture.texts, entry)
	mark := ""
	if focused {
		mark = " focused"
	}
	capture.record("text %s ink=%s size=%s spacing=%s %s%s %q",
		layoutRect(logical), layoutRect(ink), layoutNumber(size), layoutNumber(spacing), layoutColor(color), mark, text)
}

func (capture *layoutCapture) picture(texture rl.Texture2D, source, dest rl.Rectangle, origin rl.Vector2, angle float32, color rl.Color) {
	name := capture.names[texture.ID]
	if name == "" {
		capture.t.Errorf("unregistered picture handle %d", texture.ID)
	}
	capture.pictures++
	crop := source
	crop.Width = float32(math.Abs(float64(crop.Width)))
	crop.Height = float32(math.Abs(float64(crop.Height)))
	if min(crop.Width, crop.Height, dest.Width, dest.Height) <= 0 ||
		math.Abs(float64(dest.Width/crop.Width-dest.Height/crop.Height)) > 0.0001*float64(dest.Width/crop.Width) {
		capture.t.Errorf("distorted picture %s: source %s, destination %s", name, layoutRect(source), layoutRect(dest))
	}
	full := rl.Rectangle{Width: float32(texture.Width), Height: float32(texture.Height)}
	capture.checkBounds("source crop "+name, crop, full)
	bounds := layoutRotatedBounds(dest, origin, angle)
	capture.checkShape("picture "+name, bounds)

	var detail strings.Builder
	detail.WriteString(layoutRect(dest))
	if source != full {
		fmt.Fprintf(&detail, " src=%s", layoutRect(source))
	}
	if origin != (rl.Vector2{}) || angle != 0 {
		fmt.Fprintf(&detail, " pivot=%s rot=%s bounds=%s", layoutPoint(origin), layoutNumber(angle), layoutRect(bounds))
	}
	if color != rl.White {
		fmt.Fprintf(&detail, " %s", layoutColor(color))
	}
	area := layoutIntersection(capture.canvas, capture.visibleArea())
	capture.trace = append(capture.trace, layoutOp{
		line:    detail.String(),
		picture: layoutPicture{name: name, width: texture.Width, height: texture.Height},
		visible: color.A != 0 && layoutPictureIntersects(dest, origin, angle, bounds, area),
	})
}

func layoutPictureIntersects(dest rl.Rectangle, origin rl.Vector2, angle float32, bounds, area rl.Rectangle) bool {
	overlap := layoutIntersection(bounds, area)
	if overlap.Width <= layoutEpsilon || overlap.Height <= layoutEpsilon {
		return false
	}
	if angle == 0 {
		return true
	}

	// Bounds test the screen axes. Also compare projections on the two
	// picture axes so an empty corner of the rotated bounds cannot count.
	sin, cos := math.Sincos(float64(angle) * math.Pi / 180)
	dx := float64(area.X) + float64(area.Width)/2 - float64(dest.X)
	dy := float64(area.Y) + float64(area.Height)/2 - float64(dest.Y)
	halfWidth, halfHeight := float64(area.Width)/2, float64(area.Height)/2
	for _, axis := range [2]struct {
		x, y, pivot, extent float64
	}{
		{x: cos, y: sin, pivot: float64(origin.X), extent: float64(dest.Width)},
		{x: -sin, y: cos, pivot: float64(origin.Y), extent: float64(dest.Height)},
	} {
		center := dx*axis.x + dy*axis.y + axis.pivot
		radius := halfWidth*math.Abs(axis.x) + halfHeight*math.Abs(axis.y)
		if min(axis.extent, center+radius)-max(0, center-radius) <= layoutEpsilon {
			return false
		}
	}
	return true
}

func (capture *layoutCapture) oval(kind string, at, radii rl.Vector2, color rl.Color) {
	capture.shape(kind, layoutBox(at.X-radii.X, at.Y-radii.Y, at.X+radii.X, at.Y+radii.Y), color, "")
}

func (capture *layoutCapture) shape(kind string, rect rl.Rectangle, color rl.Color, detail string) {
	capture.checkShape(kind, rect)
	capture.record("%s %s %s%s", kind, layoutRect(rect), layoutColor(color), detail)
}

func (capture *layoutCapture) checkShape(kind string, rect rl.Rectangle) {
	capture.checkBounds(kind, rect, rect)
	if !capture.clipped {
		capture.checkBounds(kind, rect, capture.canvas)
	}
}

func (capture *layoutCapture) record(format string, args ...any) {
	capture.trace = append(capture.trace, layoutOp{line: fmt.Sprintf(format, args...)})
}

func (capture *layoutCapture) checkBounds(name string, rect, area rl.Rectangle) {
	if !layoutContains(area, rect) || rect.Width < 0 || rect.Height < 0 {
		capture.t.Errorf("%s bounds %s outside %s", name, layoutRect(rect), layoutRect(area))
	}
}

func (capture *layoutCapture) visibleArea() rl.Rectangle {
	if capture.clipped {
		return capture.clip
	}
	return capture.canvas
}

const layoutEpsilon = .01

func layoutContains(area, rect rl.Rectangle) bool {
	return rect.X >= area.X-layoutEpsilon && rect.Y >= area.Y-layoutEpsilon &&
		rect.X+rect.Width <= area.X+area.Width+layoutEpsilon && rect.Y+rect.Height <= area.Y+area.Height+layoutEpsilon
}

func layoutIntersection(a, b rl.Rectangle) rl.Rectangle {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	right, bottom := min(a.X+a.Width, b.X+b.Width), min(a.Y+a.Height, b.Y+b.Height)
	if right <= x || bottom <= y {
		return rl.Rectangle{}
	}
	return layoutBox(x, y, right, bottom)
}

func layoutRotatedBounds(dest rl.Rectangle, origin rl.Vector2, angle float32) rl.Rectangle {
	sin, cos := math.Sincos(float64(angle) * math.Pi / 180)
	left, top, right, bottom := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, x := range []float32{-origin.X, dest.Width - origin.X} {
		for _, y := range []float32{-origin.Y, dest.Height - origin.Y} {
			px := dest.X + float32(float64(x)*cos-float64(y)*sin)
			py := dest.Y + float32(float64(x)*sin+float64(y)*cos)
			left, top, right, bottom = min(left, px), min(top, py), max(right, px), max(bottom, py)
		}
	}
	return layoutBox(left, top, right, bottom)
}

func layoutBox(x, y, right, bottom float32) rl.Rectangle {
	return rl.Rectangle{X: x, Y: y, Width: right - x, Height: bottom - y}
}

func layoutRect(rect rl.Rectangle) string {
	return layoutNumber(rect.X) + "," + layoutNumber(rect.Y) + " " + layoutNumber(rect.Width) + "×" + layoutNumber(rect.Height)
}

func layoutPoint(point rl.Vector2) string {
	return layoutNumber(point.X) + "," + layoutNumber(point.Y)
}

func layoutNumber(number float32) string {
	decimal := strings.TrimRight(strconv.FormatFloat(float64(number), 'f', 3, 32), "0")
	decimal = strings.TrimSuffix(decimal, ".")
	if decimal == "-0" {
		return "0"
	}
	return decimal
}

func layoutColor(color rl.Color) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", color.R, color.G, color.B, color.A)
}
