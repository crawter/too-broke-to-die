// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
	"too-broke-to-die/internal/tbtd/session"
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
	rl.SetTraceLogLevel(rl.LogWarning)
	defer rl.SetTraceLogLevel(rl.LogInfo)
	rl.InitWindow(1280, 720, "The Last Receipt")
	if !rl.IsWindowReady() {
		t.Fatal("native window unavailable")
	}
	defer rl.CloseWindow()
	filesystem := os.DirFS("../../../..")
	manifest := checkoutPictures(t)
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
	bindings, uiBindings, scheduled := scheduledPictureFixtures(t, ui.levels)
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
	access := ui.values.Accessibility
	access.ReducedMotion = true

	image := captureWorldPixels(t, func() error {
		_, drawErr := renderer.Draw(t.Context(), view, 1280, 720, time.Second/60, access)
		return drawErr
	})

	if !rl.ExportImage(*image, filepath.Join(t.TempDir(), "lantern-quay.png")) {
		t.Fatal("could not retain test-owned first frame")
	}
	// This sky pixel sees the backdrop through the Quay's full-screen grade.
	// Allow one channel step for the framebuffer's blend rounding.
	want := rl.Color{R: 38, G: 73, B: 91, A: 255}
	actual := rl.GetImageColor(*image, 1270, 10)
	if math.Abs(float64(actual.R)-float64(want.R)) > 1 || math.Abs(float64(actual.G)-float64(want.G)) > 1 || math.Abs(float64(actual.B)-float64(want.B)) > 1 {
		t.Fatalf("graded synthetic backdrop: got %v, want RGB within one step of %v", actual, want)
	}

	maps.Copy(bindings, uiBindings)
	checkNativeTitleFont(t, renderer, ui, cache)
}

func checkNativeTitleFont(t *testing.T, renderer *Renderer, ui *Interface, cache *assets.Cache) {
	t.Helper()
	ctx := t.Context()
	font, err := cache.Font(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		t.Fatal(err)
	}
	status, err := cache.Status(ctx, "FONT-NOTO-REGULAR")
	if err != nil || status != content.AssetAccepted {
		t.Fatalf("bundled Noto Sans is not active: %s %v", status, err)
	}
	ui.adultSeen = true
	title := frameView(t, session.FrameViewData{State: session.StateTitle})
	saving := frameView(t, session.FrameViewData{State: session.StateSaving, Save: session.SavePending})
	card := frameView(t, session.FrameViewData{
		State: session.StateScene,
		Scene: session.SceneView{Paused: true, Kind: content.UnitDocument},
		Texts: []session.TextView{{Kind: content.UnitDocument, Text: "Archive — Sol's copy."}},
	})
	var text []string
	original := renderer.graphics.text
	defer func() { renderer.graphics.text = original }()
	renderer.graphics.text = func(face rl.Font, value string, point rl.Vector2, size, spacing float32, color rl.Color) {
		if face.Texture.ID != font.Texture.ID {
			t.Errorf("%q was drawn without the Noto Sans atlas", value)
		}
		text = append(text, value)
		original(face, value, point, size, spacing, color)
	}

	for _, view := range []session.FrameView{title, saving, card} {
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		_, drawErr := renderer.Draw(ctx, view, 1280, 720, 0, ui.values.Accessibility)
		rl.EndDrawing()
		if drawErr != nil {
			t.Fatal(drawErr)
		}
	}

	if renderer.title.ID == 0 || !slices.Contains(text, "New Game") || !slices.Contains(text, "Saving…") || !slices.Contains(text, "Archive — Sol's copy.") {
		t.Fatalf("native interface lost authored typography: %v", text)
	}
}

func TestNativeMenuFrames(t *testing.T) {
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

	scenes := layoutScreens(t, ui)
	opening := quayFirstFrame(t, ui)
	opening.State = session.StateScene
	opening.Aim = session.AimView{Visible: true, Reticle: session.ReticleInput{Pointer: true, Visible: true, X: 800, Y: 400}}
	opening.Scene = session.SceneView{Paused: true, Kind: content.UnitDialogue, CanSkip: true}
	opening.Texts = []session.TextView{{Kind: content.UnitDialogue, Speaker: "CHR-WORKER", Text: "You need a hand?"}}
	opening.NoticeKey = session.NoticeAttemptWorkReset
	scenes = append(scenes, layoutScreenCase{name: "opening", view: frameView(t, opening)})
	var level content.LocationID = content.LevelLanternQuay
	for _, scene := range scenes {
		if scene.name == "active-hud" {
			continue
		}
		if location := scene.view.Data(t.Context()).World.Location; location != "" && location != level {
			if err := cache.LoadLevel(t.Context(), location); err != nil {
				t.Fatal(err)
			}
			level = location
		}
		for _, size := range []int{100, 125, 150} {
			frameUI := layoutInterface(t, ui, size)
			renderer.interfaceUI = frameUI
			frameUI.section, frameUI.adultSeen, frameUI.settingsTab = scene.section, scene.adult, scene.tab
			frameUI.SetWindowedRecovery(scene.windowed)
			if scene.retainPrior {
				if _, err := frameUI.Plan(t.Context(), scene.prior); err != nil {
					t.Fatal(err)
				}
			}
			if err := frameUI.SetNativeRecovery(t.Context(), scene.recovery); err != nil {
				t.Fatal(err)
			}
			t.Log(scene.name, size)
			image := readWorldPixels(t, func() error {
				_, err := renderer.Draw(t.Context(), scene.view, 1280, 720, 0, frameUI.values.Accessibility)
				return err
			})
			if scene.name == "opening" && rl.GetImageColor(*image, 800, 400) == rl.White {
				t.Error("mouse sight painted over opening dialogue")
			}
			if dir := os.Getenv("MENU_PREVIEW_DIR"); dir != "" {
				name := scene.name
				if size == 125 {
					name += "-medium"
				} else if size == 150 {
					name += "-large"
				}
				if !rl.ExportImage(*image, filepath.Join(dir, name+".png")) {
					t.Errorf("export %s", name)
				}
			}
			rl.UnloadImage(image)
		}
	}
}
