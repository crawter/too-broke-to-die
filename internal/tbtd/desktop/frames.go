// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ frameDevice = (*raylibFrames)(nil)

// frameDevice is the external window's sampled input and presentation boundary.
// Draw polls events for the next Sample; Screen never polls or edge-detects them.
type frameDevice interface {
	Screen(context.Context) (frameScreen, error)
	LoadLevel(context.Context, content.LocationID) error
	Sample(context.Context, input.Frame) (session.FrameCommand, error)
	Measure(string, float64) float64
	Draw(context.Context, session.FrameView, int, int, time.Duration, settings.Accessibility) (input.Viewport, error)
	SetFPS(int32)
}

type frameScreen struct {
	width, height int
	close         bool
	focused       bool
	hidden        bool
}

type raylibFrames struct {
	program    *Program
	font       rl.Font
	fontStatus content.AssetStatus
}

func (native *raylibFrames) Screen(ctx context.Context) (_ frameScreen, err error) {
	defer mon.Task()(&ctx)(&err)

	// GLFW's poll resets its close flag for the next frame. Consecutive
	// true samples are distinct requests, including a retry after Cancel.
	return frameScreen{
		width:   rl.GetScreenWidth(),
		height:  rl.GetScreenHeight(),
		close:   rl.WindowShouldClose(),
		focused: rl.IsWindowFocused(),
		hidden:  rl.IsWindowMinimized() || rl.IsWindowHidden(),
	}, nil
}

func (native *raylibFrames) LoadLevel(ctx context.Context, location content.LocationID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if location == "" {
		return native.program.cache.LoadShared(ctx)
	}
	return native.program.cache.LoadLevel(ctx, location)
}

func (native *raylibFrames) Sample(ctx context.Context, frame input.Frame) (_ session.FrameCommand, err error) {
	defer mon.Task()(&ctx)(&err)

	return native.program.sampler.Sample(ctx, frame)
}

func (native *raylibFrames) Measure(text string, size float64) float64 {
	if native.fontStatus == content.AssetProxy {
		text = render.ProxyText(text)
	}
	return float64(rl.MeasureTextEx(native.font, text, float32(size), 1).X)
}

func (native *raylibFrames) Draw(ctx context.Context, view session.FrameView, width, height int, elapsed time.Duration, access settings.Accessibility) (_ input.Viewport, err error) {
	defer mon.Task()(&ctx)(&err)

	rl.BeginDrawing()
	rl.ClearBackground(rl.Black)
	viewport, err := native.program.renderer.Draw(ctx, view, width, height, elapsed, access)
	if native.program.assetMode == content.VerifyDevelopmentProxy {
		rl.DrawText("DEV PROXY ART", 12, 12, 20, rl.White)
	}
	// EndDrawing is the sole event poll. Polling again before Sample would
	// replace the edge state and consume input before the sampler sees it.
	rl.EndDrawing()
	return viewport, err
}

func (native *raylibFrames) SetFPS(fps int32) {
	rl.SetTargetFPS(fps)
}
