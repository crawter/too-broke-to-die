// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
)

func TestNativeQuayFirstFrame(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY unavailable: native first-frame evidence and human visual approval remain unexecuted")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.InitWindow(1280, 720, "The Last Receipt")
	if !rl.IsWindowReady() {
		t.Fatal("native window unavailable")
	}
	defer rl.CloseWindow()
	filesystem := os.DirFS("../../../..")
	manifest, err := content.GenerateManifest(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	thread := func() uint64 { return uint64(syscall.Gettid()) }
	cache, err := assets.NewWithMode(t.Context(), filesystem, manifest, thread, nil, content.VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := cache.Close(t.Context()); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	ui := englishInterface(t)
	renderer, err := New(t.Context(), cache, thread, ui)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := renderer.Close(t.Context()); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	data := quayFirstFrame(t, ui)
	view := frameView(t, data)

	rl.BeginDrawing()
	rl.ClearBackground(rl.Black)
	_, drawErr := renderer.Draw(t.Context(), view, 1280, 720, time.Second/60, ui.values.Accessibility)
	if drawErr != nil {
		rl.EndDrawing()
		t.Fatal(drawErr)
	}
	image := rl.LoadImageFromScreen()
	rl.EndDrawing()

	if image == nil || image.Width != 1280 || image.Height != 720 {
		t.Fatal("first frame capture unavailable")
	}
	defer rl.UnloadImage(image)
	if !rl.ExportImage(*image, filepath.Join(t.TempDir(), "lantern-quay.png")) {
		t.Fatal("could not retain test-owned first frame")
	}
	if rl.GetImageColor(*image, 1270, 10) == rl.Black {
		t.Fatal("proxy backdrop was not drawn")
	}
}
