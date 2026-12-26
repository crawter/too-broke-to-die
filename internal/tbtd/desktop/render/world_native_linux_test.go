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
	rl.SetTraceLogLevel(rl.LogWarning)
	defer rl.SetTraceLogLevel(rl.LogInfo)
	rl.InitWindow(1280, 720, "The Last Receipt")
	if !rl.IsWindowReady() {
		t.Fatal("native window unavailable")
	}
	defer rl.CloseWindow()
	filesystem := os.DirFS("../../../..")
	manifest := checkoutPictures(t)
	bindings, err := content.NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	thread := func() uint64 { return uint64(syscall.Gettid()) }
	cache, err := assets.New(t.Context(), filesystem, manifest, thread, nil)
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

	// Raylib owns a context on this locked thread. Named cases cannot use
	// t.Run, which calls their functions on other goroutines.
	run := func(name string, draw func(*testing.T)) {
		t.Log(name)
		draw(t)
	}
	run("active level without legacy background", func(t *testing.T) {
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
		run(test.name+" reticle", func(t *testing.T) {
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
	run("soft weather falloff", func(t *testing.T) {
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
	run("hollow immunity", func(t *testing.T) {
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
	run("danger hatching and relay ring", func(t *testing.T) {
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
	run("painted campaign level entries", func(t *testing.T) {
		ctx := t.Context()
		if len(ui.levels.Levels) != 10 {
			t.Fatal("expected ten authored levels")
		}
		for _, doc := range ui.levels.Levels {
			run(string(doc.Level.ID), func(t *testing.T) {
				if err := cache.LoadLevel(ctx, doc.Level.ID); err != nil {
					t.Fatal(err)
				}
				id, proxy, ok := bindings.ResolveAsset(string(doc.Level.LoadGroup), content.AssetBackdrop)
				if !ok || proxy {
					t.Fatal("level has no accepted backdrop")
				}
				textures, err := cache.Texture(ctx, id)
				if err != nil || len(textures) != 1 || textures[0].ID == 0 {
					t.Fatalf("backdrop %s not uploaded: %v", id, err)
				}
				view := frameView(t, sectionPictureView(doc, doc.Level.Sections[0]))
				paint := renderer.graphics.texture
				defer func() { renderer.graphics.texture = paint }()
				drawn := false
				renderer.graphics.texture = func(texture rl.Texture2D, source, dest rl.Rectangle, origin rl.Vector2, rotation float32, tint rl.Color) {
					drawn = drawn || (texture.ID == textures[0].ID && dest.Width >= 1280 && dest.Height >= 720)
					paint(texture, source, dest, origin, rotation, tint)
				}

				captureWorldPixels(t, func() error {
					_, err := renderer.Draw(ctx, view, 1280, 720, 0, ui.values.Accessibility)
					return err
				})

				if !drawn {
					t.Errorf("native frame did not use delivered backdrop %s", id)
				}
			})
		}
	})
}

func TestNativePaintedCollars(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY unavailable: painted collar pixels remain unexecuted")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetTraceLogLevel(rl.LogWarning)
	defer rl.SetTraceLogLevel(rl.LogInfo)
	rl.InitWindow(1280, 720, "The Last Receipt")
	if !rl.IsWindowReady() {
		t.Fatal("native window unavailable")
	}
	defer rl.CloseWindow()
	ctx := t.Context()
	manifest := checkoutPictures(t)
	bindings, err := content.NewAssetBindings(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := assets.New(ctx, os.DirFS("../../../.."), manifest, func() uint64 { return uint64(syscall.Gettid()) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := cache.Close(ctx); err != nil {
			t.Error(err)
		}
	}()
	if err := cache.LoadLevel(ctx, content.LevelLanternQuay); err != nil {
		t.Fatal(err)
	}
	view := Camera{X: 100, Y: 60}.Viewport(1280, 720)
	graphics := nativeGraphics()
	for _, test := range []struct {
		actor  actorKind
		facing int
		socket int
		x, y   float64
	}{
		{actor: actorSol, facing: 1, socket: 1, x: .351, y: .45},
		{actor: actorSol, facing: 1, socket: 3, x: .322, y: .915},
		{actor: actorRook, facing: -1, socket: 0, x: .71, y: .38},
		{actor: actorRook, facing: -1, socket: 2, x: .60, y: .93},
		{actor: actorGuard, facing: -1, socket: 0, x: .64, y: .40},
		{actor: actorGuard, facing: -1, socket: 2, x: .55, y: .91},
	} {
		var fitted, empty, withoutGraft *rl.Image
		var fittedAt, emptyAt rl.Vector2
		for _, occupied := range []bool{true, false} {
			actor := directedItem{actor: test.actor, layer: layerActor, facing: test.facing, art: resolvedArt{proxy: true}, bounds: session.WorldRect{X: 86, Width: 28}}
			// Keep a supporting leg in both captures to hold the torso at play height.
			if test.actor == actorSol {
				actor.mask[2] = true
			} else {
				actor.mask[3] = true
			}
			actor.mask[test.socket] = occupied
			parts := appendRigPictures(nil, bindings, "level-lantern-quay", actor, 0, true)
			textures := make(map[string]rl.Texture2D)
			for _, part := range parts {
				if part.art.proxy {
					t.Fatalf("%s: missing painted part %s", test.actor, part.key)
				}
				uploads, loadErr := cache.Texture(ctx, part.art.id)
				if loadErr != nil || len(uploads) != 1 || uploads[0].ID == 0 {
					t.Fatalf("%s: missing texture %s: %v", test.actor, part.art.id, loadErr)
				}
				textures[part.art.id] = uploads[0]
			}
			fitPictureRigs(ctx, parts, textures)
			var collar rl.Vector2
			pixels := captureWorldPixels(t, func() error {
				for _, part := range parts {
					if part.joints != nil {
						collar = screenPoint(view, (picturePoint{test.x, test.y}).world(part.bounds))
					}
					drawWorldPicture(graphics, view, textures[part.art.id], part)
				}
				return nil
			})

			if occupied {
				fitted, fittedAt = pixels, collar
				graftIndex := -1
				for _, part := range parts {
					if part.joints != nil {
						graftIndex = part.joints.parts[test.socket]
					}
				}
				if graftIndex < 0 {
					t.Fatalf("%s socket %d has no painted graft", test.actor, test.socket)
				}
				withoutGraft = captureWorldPixels(t, func() error {
					for i, part := range parts {
						if i != graftIndex {
							drawWorldPicture(graphics, view, textures[part.art.id], part)
						}
					}
					return nil
				})
			} else {
				empty, emptyAt = pixels, collar
			}
		}

		x, y := int32(emptyAt.X), int32(emptyAt.Y)
		if x < 10 || x >= 1270 || y < 10 || y >= 696 {
			t.Fatalf("%s socket %d outside capture: %v", test.actor, test.socket, emptyAt)
		}
		recess := rl.Color{R: 42, G: 34, B: 30, A: 255}
		rim := rl.Color{R: 191, G: 151, B: 98, A: 255}
		if rl.GetImageColor(*empty, x, y) != recess || !worldPixelNear(empty, x+5, y, rim) || !worldPixelNear(empty, x-5, y, rim) {
			t.Errorf("%s socket %d has no readable open rim and recess", test.actor, test.socket)
		}
		fx, fy := int32(fittedAt.X), int32(fittedAt.Y)
		// Check continuity down from the pin into the graft, beyond the rim.
		for _, row := range []int32{1, 4, 8, 12} {
			changed := 0
			for dx := int32(-5); dx <= 5; dx++ {
				paint := rl.GetImageColor(*fitted, fx+dx, fy+row)
				if paint != rl.Black && paint != rl.GetImageColor(*withoutGraft, fx+dx, fy+row) {
					changed++
				}
			}
			if changed < 2 {
				t.Errorf("%s socket %d has no continuous fitted paint %d pixels below the collar", test.actor, test.socket, row)
			}
		}
	}
}

func captureWorldPixels(t *testing.T, draw func() error) *rl.Image {
	t.Helper()
	image := readWorldPixels(t, draw)
	t.Cleanup(func() { rl.UnloadImage(image) })
	return image
}

// The caller releases the image before capturing another frame.
func readWorldPixels(t *testing.T, draw func() error) *rl.Image {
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
