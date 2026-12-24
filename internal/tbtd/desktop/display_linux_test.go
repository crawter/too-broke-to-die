// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"os"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/settings"
)

func TestNativeDisplayAppliesChangesWithoutReopening(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY unavailable for native display settings")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx := t.Context()
	window := raylibWindow{}
	if err := window.Open(ctx, WindowTitle); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := window.Close(ctx); err != nil {
			t.Error(err)
		}
	}()

	for _, display := range []settings.Display{
		{Mode: settings.Borderless, Width: 1280, Height: 720, VSync: true},
		{Mode: settings.Fullscreen, Width: 1280, Height: 720, VSync: false},
		{Mode: settings.Windowed, Width: 1600, Height: 900, VSync: false},
		{Mode: settings.Windowed, Width: 1280, Height: 720, VSync: true},
	} {
		if err := window.Apply(ctx, display); err != nil {
			t.Fatal(err)
		}

		if rl.IsWindowState(rl.FlagFullscreenMode) != (display.Mode == settings.Fullscreen) ||
			rl.IsWindowState(rl.FlagBorderlessWindowedMode) != (display.Mode == settings.Borderless) ||
			rl.IsWindowState(rl.FlagVsyncHint) != display.VSync {
			t.Fatalf("window mode or VSync did not change to %+v", display)
		}
		if display.Mode == settings.Windowed && (rl.GetScreenWidth() != display.Width || rl.GetScreenHeight() != display.Height) {
			t.Fatalf("window did not resize to %dx%d", display.Width, display.Height)
		}
	}
}
