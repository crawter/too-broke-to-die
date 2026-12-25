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
	canvas   rl.Rectangle
	frames   strings.Builder
	pictures []layoutPicture
	aliases  map[layoutPicture]int
	clips    map[string]int
}

func (snapshot *layoutSnapshot) addFrame(title string, capture *layoutCapture) {
	if snapshot.aliases == nil {
		snapshot.canvas = capture.canvas
		snapshot.aliases = make(map[layoutPicture]int)
		snapshot.clips = make(map[string]int)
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
