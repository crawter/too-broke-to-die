// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"fmt"
	"strings"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type layoutSnapshot struct {
	canvas          rl.Rectangle
	frames          strings.Builder
	pictures        []layoutPicture
	visiblePictures map[string]bool
	aliases         map[layoutPicture]int
	clips           map[string]int
}

func (snapshot *layoutSnapshot) addFrame(title string, capture *layoutCapture) {
	if snapshot.aliases == nil {
		snapshot.canvas = capture.canvas
		snapshot.aliases = make(map[layoutPicture]int)
		snapshot.clips = make(map[string]int)
		snapshot.visiblePictures = make(map[string]bool)
	}
	fmt.Fprintf(&snapshot.frames, "\n%s\n", title)
	start := 0
	for _, clip := range capture.clips {
		snapshot.writeOps(&snapshot.frames, capture.trace[start:clip.start], "")
		var body strings.Builder
		snapshot.writeOps(&body, capture.trace[clip.start:clip.end], "  ")
		area := layoutRect(clip.area)
		// Include the scissor rectangle in the key: a different clip changes
		// visibility even if every operation inside it is unchanged.
		key := area + "\n" + body.String()
		if id, ok := snapshot.clips[key]; ok {
			fmt.Fprintf(&snapshot.frames, "reuse clip %d\n", id)
		} else {
			id := len(snapshot.clips) + 1
			snapshot.clips[key] = id
			fmt.Fprintf(&snapshot.frames, "clip %d %s\n%send clip\n", id, area, body.String())
		}
		start = clip.end
	}
	snapshot.writeOps(&snapshot.frames, capture.trace[start:], "")
}

func (snapshot *layoutSnapshot) writeOps(dst *strings.Builder, ops []layoutOp, indent string) {
	for _, op := range ops {
		if op.picture == (layoutPicture{}) {
			fmt.Fprintf(dst, "%s%s\n", indent, op.line)
			continue
		}
		if op.visible {
			snapshot.visiblePictures[op.picture.name] = true
		}
		id, ok := snapshot.aliases[op.picture]
		if !ok {
			snapshot.pictures = append(snapshot.pictures, op.picture)
			id = len(snapshot.pictures)
			snapshot.aliases[op.picture] = id
		}
		fmt.Fprintf(dst, "%sp%d %s\n", indent, id, op.line)
	}
}

func (snapshot *layoutSnapshot) String() string {
	var text strings.Builder
	fmt.Fprintf(&text, "viewport %s\n", layoutRect(snapshot.canvas))
	for index, picture := range snapshot.pictures {
		fmt.Fprintf(&text, "p%d %s %d×%d\n", index+1, picture.name, picture.width, picture.height)
	}
	text.WriteString(snapshot.frames.String())
	return text.String()
}

func TestLayoutSnapshotCountsOnlyVisiblePictures(t *testing.T) {
	canvas := rl.Rectangle{Width: 100, Height: 100}
	texture := rl.Texture2D{ID: 7, Width: 10, Height: 10}
	source := rl.Rectangle{Width: 10, Height: 10}
	for _, tc := range []struct {
		name        string
		x, y        float32
		clipHeight  int32
		origin      rl.Vector2
		angle       float32
		tint        rl.Color
		wantVisible bool
	}{
		{name: "outside viewport", x: 105, y: 20, clipHeight: 100, tint: rl.White},
		{name: "outside scissor", x: 25, y: 20, clipHeight: 19, tint: rl.White},
		{name: "touching viewport edge", x: 100, y: 20, clipHeight: 100, tint: rl.White},
		{name: "partially visible", x: 95, y: 20, clipHeight: 25, tint: rl.White, wantVisible: true},
		{name: "only rotated bounds overlap", x: 103, clipHeight: 2, angle: 45, tint: rl.White},
		{name: "rotates into view about pivot", x: 105, y: 20, clipHeight: 100, origin: rl.Vector2{X: 5, Y: 2}, angle: 90, tint: rl.White, wantVisible: true},
		{name: "fully transparent tint", x: 25, y: 20, clipHeight: 100, tint: rl.Color{R: 255, G: 255, B: 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const name = "painted-tile"
			capture := &layoutCapture{t: t, names: map[uint32]string{7: name}, canvas: canvas}
			api := capture.api()
			dest := rl.Rectangle{X: tc.x, Y: tc.y, Width: 10, Height: 10}
			var snapshot layoutSnapshot

			api.beginScissor(0, 0, 100, tc.clipHeight)
			api.texture(texture, source, dest, tc.origin, tc.angle, tc.tint)
			api.endScissor()
			snapshot.addFrame("scene", capture)

			if got := snapshot.visiblePictures[name]; got != tc.wantVisible {
				t.Errorf("picture visibility = %v, want %v", got, tc.wantVisible)
			}
			if !strings.Contains(snapshot.String(), "  p1 ") {
				t.Error("visibility filtering removed the draw from the layout snapshot")
			}
		})
	}
}

func TestLayoutSnapshotCompactDrawing(t *testing.T) {
	capture := &layoutCapture{t: t, names: map[uint32]string{7: "tile [synthetic]"}, canvas: rl.Rectangle{Width: 1280, Height: 720}}
	api := capture.api()
	texture := rl.Texture2D{ID: 7, Width: 12, Height: 8}
	var snapshot layoutSnapshot
	draw := func(title string, clipWidth int32, x float32) {
		capture.trace, capture.clips = capture.trace[:0], capture.clips[:0]
		api.rectangle(rl.Rectangle{Width: 1280, Height: 720}, rl.Black)
		api.beginScissor(0, 0, clipWidth, 20)
		api.texture(texture, rl.Rectangle{Width: 12, Height: 8}, rl.Rectangle{X: x, Y: 1, Width: 24, Height: 16}, rl.Vector2{}, 0, rl.White)
		api.texture(texture, rl.Rectangle{X: 2, Width: -8, Height: 4}, rl.Rectangle{X: 4, Y: 5, Width: 16, Height: 8}, rl.Vector2{X: 2}, 90, rl.Black)
		api.line(rl.Vector2{X: 1, Y: 2}, rl.Vector2{X: 3, Y: 4}, 1, rl.White)
		api.endScissor()
		snapshot.addFrame(title, capture)
	}

	draw("opening", 20, 2)
	draw("same draw", 20, 2)
	draw("different clip", 19, 2)
	draw("different position", 20, 3.25)

	const want = `viewport 0,0 1280×720
p1 tile [synthetic] 12×8

opening
rectangle 0,0 1280×720 #000000ff
clip 1 0,0 20×20
  p1 2,1 24×16
  p1 4,5 16×8 src=2,0 -8×4 pivot=2,0 rot=90 bounds=-4,3 8×16 #000000ff
  line 1,2→3,4 #ffffffff stroke=1
end clip

same draw
rectangle 0,0 1280×720 #000000ff
reuse clip 1

different clip
rectangle 0,0 1280×720 #000000ff
clip 2 0,0 19×20
  p1 2,1 24×16
  p1 4,5 16×8 src=2,0 -8×4 pivot=2,0 rot=90 bounds=-4,3 8×16 #000000ff
  line 1,2→3,4 #ffffffff stroke=1
end clip

different position
rectangle 0,0 1280×720 #000000ff
clip 3 0,0 20×20
  p1 3.25,1 24×16
  p1 4,5 16×8 src=2,0 -8×4 pivot=2,0 rot=90 bounds=-4,3 8×16 #000000ff
  line 1,2→3,4 #ffffffff stroke=1
end clip
`
	if got := snapshot.String(); got != want {
		t.Error(layoutDifference("compact drawing", want, got))
	}
}
