// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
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

var _ renderResources = (*nativePictureResources)(nil)

type nativePictureResources struct {
	fontCache *assets.Cache
	pictures  map[string]rl.Texture2D
}

func (resources *nativePictureResources) Font(ctx context.Context, id string) (rl.Font, error) {
	return resources.fontCache.Font(ctx, id)
}

func (resources *nativePictureResources) Status(ctx context.Context, id string) (content.AssetStatus, error) {
	if _, ok := resources.pictures[id]; ok {
		return content.AssetAccepted, ctx.Err()
	}
	return resources.fontCache.Status(ctx, id)
}

func (resources *nativePictureResources) Texture(ctx context.Context, id string) ([]rl.Texture2D, error) {
	if texture, ok := resources.pictures[id]; ok {
		return []rl.Texture2D{texture}, ctx.Err()
	}
	return resources.fontCache.Texture(ctx, id)
}

func TestNativeQuayFirstFrame(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY unavailable: native texture drawing is unexecuted")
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
	bindings, scheduled := scheduledPictures(t, ui.levels)
	background := rl.Color{R: 43, G: 76, B: 98, A: 255}
	pixels := rl.GenImageColor(97, 59, background)
	if pixels == nil {
		t.Fatal("synthetic picture unavailable")
	}
	defer rl.UnloadImage(pixels)
	texture := rl.LoadTextureFromImage(pixels)
	if texture.ID == 0 {
		t.Fatal("native texture upload failed")
	}
	defer rl.UnloadTexture(texture)
	pictures := make(map[string]rl.Texture2D, len(scheduled.pictures))
	for id := range scheduled.pictures {
		pictures[id] = texture
	}
	resources := &nativePictureResources{fontCache: cache, pictures: pictures}
	renderer, err := newRenderer(t.Context(), resources, nativeGraphics(), thread, ui, WithAssetResolver(bindings))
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
	if actual := rl.GetImageColor(*image, 1270, 10); actual != background {
		t.Fatalf("synthetic backdrop was not drawn to the native framebuffer: %v", actual)
	}
}
