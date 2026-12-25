// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"os"
	"runtime"
	"syscall"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

func TestNativeDirectedWorldAndWarningGeometry(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY unavailable: directed world, warning pixels and reticles remain unexecuted")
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
	bindings, err := content.NewAssetBindings(t.Context(), manifest)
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
	if err = cache.LoadLevel(t.Context(), content.LevelLanternQuay); err != nil {
		t.Fatal(err)
	}
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	renderer, err := New(t.Context(), cache, thread, ui, WithAssetResolver(bindings))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := renderer.Close(t.Context()); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	t.Run("active level without legacy background", func(t *testing.T) {
		data := quayFirstFrame(t, ui)
		view := frameView(t, data)

		image := captureWorldPixels(t, func() error {
			_, drawErr := renderer.Draw(t.Context(), view, 1280, 720, 0, ui.values.Accessibility)
			return drawErr
		})

		if rl.GetImageColor(*image, 1270, 10) == rl.Black {
			t.Fatal("active level backdrop was not drawn through the native boundary")
		}
		if !worldPixelNear(image, 407, 443, paper) {
			t.Fatal("tutorial strap line was not drawn between the crate and collar")
		}
	})
	for _, test := range []struct {
		name string
		aim  session.AimView
		x    int32
		y    int32
	}{
		{name: "mouse", aim: session.AimView{Visible: true, Reticle: session.ReticleInput{Pointer: true, Visible: true, X: 800, Y: 400}}, x: 800, y: 400},
		{name: "controller", aim: session.AimView{Visible: true, Direction: session.Point{X: 1}}, x: 551, y: 475},
	} {
		t.Run(test.name+" reticle", func(t *testing.T) {
			data := quayFirstFrame(t, ui)
			plain := frameView(t, data)
			data.Aim = test.aim
			aiming := frameView(t, data)
			baseline := captureWorldPixels(t, func() error {
				_, drawErr := renderer.Draw(t.Context(), plain, 1280, 720, 0, ui.values.Accessibility)
				return drawErr
			})

			image := captureWorldPixels(t, func() error {
				_, drawErr := renderer.Draw(t.Context(), aiming, 1280, 720, 0, ui.values.Accessibility)
				return drawErr
			})

			if rl.GetImageColor(*image, test.x, test.y) != rl.White || rl.GetImageColor(*baseline, test.x, test.y) == rl.White {
				t.Fatal("published aim did not draw its reticle at the unshaken screen position")
			}
		})
	}
	t.Run("soft weather falloff", func(t *testing.T) {
		graphics := nativeGraphics()
		center := rl.Vector2{X: 400, Y: 320}
		radii := rl.Vector2{X: 120, Y: 24}

		image := captureWorldPixels(t, func() error {
			graphics.softOval(center, radii, rl.Color{R: 240, G: 180, B: 80, A: 160})
			graphics.rectangle(rl.Rectangle{X: 600, Y: 320, Width: 8, Height: 8}, paper)
			return nil
		})

		bright := rl.GetImageColor(*image, 400, 320)
		faded := rl.GetImageColor(*image, 460, 320)
		outside := rl.GetImageColor(*image, 400, 350)
		marker := rl.GetImageColor(*image, 603, 323)
		if bright.R <= faded.R || faded.R <= outside.R || outside.R != 0 || marker != paper {
			t.Fatalf("gradient falloff or transform restoration: %v %v %v %v", bright, faded, outside, marker)
		}
	})
	t.Run("hollow immunity", func(t *testing.T) {
		view := input.Viewport{Width: 1280, Height: 720, Target: input.Point{X: 640, Y: 360}, Offset: input.Point{X: 640, Y: 360}, Zoom: 1}
		marker := session.WorldMarker{Kind: "immune", Key: content.StateProtected, Bounds: session.WorldRect{X: 100, Y: 100, Width: 120, Height: 100}}

		image := captureWorldPixels(t, func() error {
			drawMarker(view, rl.Font{}, drawItem{shape: markerFor(marker), bounds: marker.Bounds}, true)
			return nil
		})

		if rl.GetImageColor(*image, 160, 570) != rl.Black || rl.GetImageColor(*image, 160, 520) != rl.Black {
			t.Fatal("immunity has a filled or crossed rectangular interior")
		}
		if !worldPixelNear(image, 220, 570, paper) || !worldPixelNear(image, 100, 570, paper) {
			t.Fatal("immunity hexagon outline was not drawn")
		}
	})
	t.Run("danger hatching and relay ring", func(t *testing.T) {
		view := input.Viewport{Width: 1280, Height: 720, Target: input.Point{X: 640, Y: 360}, Offset: input.Point{X: 640, Y: 360}, Zoom: 1}
		bounds := session.WorldRect{X: 100, Y: 100, Width: 120, Height: 100}
		warning := captureWorldPixels(t, func() error {
			drawMarker(view, rl.Font{}, drawItem{shape: shapeSerrated, bounds: bounds}, true)
			return nil
		})

		active := captureWorldPixels(t, func() error {
			drawMarker(view, rl.Font{}, drawItem{shape: shapeActive, bounds: bounds}, true)
			return nil
		})
		relay := captureWorldPixels(t, func() error {
			drawMarker(view, rl.Font{}, drawItem{shape: shapeRelay, bounds: bounds}, true)
			return nil
		})

		if coloredInterior(active) <= coloredInterior(warning)+200 {
			t.Fatal("active danger has no non-color hatching distinction from telegraph")
		}
		if rl.GetImageColor(*relay, 160, 570) != rl.Black || !worldPixelNear(relay, 100, 570, paper) || !worldPixelNear(relay, 160, 537, paper) {
			t.Fatal("required relay is not a hollow square with an inner ring")
		}
	})
}

func captureWorldPixels(t *testing.T, draw func() error) *rl.Image {
	t.Helper()
	target := rl.LoadRenderTexture(1280, 720)
	if target.ID == 0 {
		t.Fatal("native render target unavailable")
	}
	defer rl.UnloadRenderTexture(target)
	rl.BeginTextureMode(target)
	rl.ClearBackground(rl.Black)
	err := draw()
	rl.EndTextureMode()
	if err != nil {
		t.Fatal(err)
	}
	image := rl.LoadImageFromTexture(target.Texture)
	if image == nil || image.Width != 1280 || image.Height != 720 {
		t.Fatal("native capture unavailable")
	}
	rl.ImageFlipVertical(image)
	t.Cleanup(func() { rl.UnloadImage(image) })
	return image
}

func worldPixelNear(image *rl.Image, x, y int32, want rl.Color) bool {
	for offsetY := int32(-2); offsetY <= 2; offsetY++ {
		for offsetX := int32(-2); offsetX <= 2; offsetX++ {
			if rl.GetImageColor(*image, x+offsetX, y+offsetY) == want {
				return true
			}
		}
	}
	return false
}

func coloredInterior(image *rl.Image) int {
	count := 0
	for y := int32(535); y < 605; y++ {
		for x := int32(115); x < 205; x++ {
			if rl.GetImageColor(*image, x, y) != rl.Black {
				count++
			}
		}
	}
	return count
}
