// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
)

var _ renderResources = (*assets.Cache)(nil)

// renderResources is the borrowed native-resource boundary. The renderer never
// creates or releases the font and texture handles returned by it.
type renderResources interface {
	Font(context.Context, string) (rl.Font, error)
	Texture(context.Context, string) ([]rl.Texture2D, error)
	Status(context.Context, string) (content.AssetStatus, error)
}

// graphicsAPI binds the immediate-mode graphics boundary. Supplying the native
// functions as a value keeps display ownership with the renderer's constructor;
// tests can inspect the same emitted primitives without opening a window.
type graphicsAPI struct {
	loadTitle    func() rl.Texture2D
	freeTitle    func(rl.Texture2D)
	line         func(rl.Vector2, rl.Vector2, float32, rl.Color)
	circle       func(rl.Vector2, float32, rl.Color)
	softOval     func(rl.Vector2, rl.Vector2, rl.Color)
	ring         func(rl.Vector2, float32, rl.Color)
	rectangle    func(rl.Rectangle, rl.Color)
	outline      func(rl.Rectangle, float32, rl.Color)
	texture      func(rl.Texture2D, rl.Rectangle, rl.Rectangle, rl.Vector2, float32, rl.Color)
	text         func(rl.Font, string, rl.Vector2, float32, float32, rl.Color)
	measure      func(rl.Font, string, float32, float32) rl.Vector2
	glyph        func(rl.Font, rune) int32
	beginScissor func(int32, int32, int32, int32)
	endScissor   func()
}

func nativeGraphics() graphicsAPI {
	return graphicsAPI{
		loadTitle:    loadTitleTexture,
		freeTitle:    rl.UnloadTexture,
		line:         rl.DrawLineEx,
		circle:       rl.DrawCircleV,
		softOval:     drawSoftOval,
		ring:         rl.DrawCircleLinesV,
		rectangle:    rl.DrawRectangleRec,
		outline:      rl.DrawRectangleLinesEx,
		texture:      rl.DrawTexturePro,
		text:         rl.DrawTextEx,
		measure:      rl.MeasureTextEx,
		glyph:        rl.GetGlyphIndex,
		beginScissor: rl.BeginScissorMode,
		endScissor:   rl.EndScissorMode,
	}
}

// drawSoftOval deforms a radial gradient without changing its alpha falloff.
// The calling atmosphere pass measures this native per-primitive work.
func drawSoftOval(center, radii rl.Vector2, inner rl.Color) {
	outer := inner
	outer.A = 0
	rl.PushMatrix()
	rl.Translatef(center.X, center.Y, 0)
	rl.Scalef(radii.X, radii.Y, 1)
	rl.DrawCircleGradient(rl.Vector2{}, 1, inner, outer)
	rl.PopMatrix()
}
