// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"image/png"
	"io/fs"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
)

var (
	_ renderResources = (*layoutResources)(nil)
	_ AssetResolver   = (*layoutResources)(nil)
)

// Raylib rasterizes the game's face at 32 px before scaling glyphs to the
// requested draw size. LoadFontData performs that same CPU step without GL.
const layoutFontBase = 32

// Render tests share validated checkout metadata. The manifest is read-only;
// each renderer still owns its resources and drawing state.
var prepareCheckoutPictures = sync.OnceValues(func() (*content.Manifest, error) {
	return content.GenerateManifest(context.Background(), os.DirFS("../../../.."))
})

func checkoutPictures(t *testing.T) *content.Manifest {
	t.Helper()
	manifest, err := prepareCheckoutPictures()
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

type layoutFont map[rune]rl.GlyphInfo

func loadLayoutFont(t *testing.T, files fs.FS) layoutFont {
	t.Helper()
	body, err := fs.ReadFile(files, "content/fonts/NotoSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	catalogues, err := content.EnglishCatalogueFiles(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	codepoints := make(map[rune]bool)
	for r := rune(' '); r <= '~'; r++ {
		codepoints[r] = true
	}
	for _, r := range "…—–’‘“”×" {
		codepoints[r] = true
	}
	for _, name := range catalogues {
		data, readErr := fs.ReadFile(files, name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		for _, r := range string(data) {
			if unicode.IsGraphic(r) {
				codepoints[r] = true
			}
		}
	}
	chars := slices.Sorted(maps.Keys(codepoints))
	if len(chars) > math.MaxInt32 {
		t.Fatal("Noto Sans glyph inventory too large")
	}
	glyphs := rl.LoadFontData(body, layoutFontBase, chars, int32(len(chars)), rl.FontDefault)
	if len(glyphs) == 0 {
		t.Fatal("could not read Noto Sans metrics")
	}
	defer rl.UnloadFontData(glyphs)
	metrics := make(layoutFont, len(glyphs))
	for _, glyph := range glyphs {
		glyph.Image.Data = nil
		metrics[rune(glyph.Value)] = glyph
	}
	return metrics
}

func (font layoutFont) lookup(value rune) rl.GlyphInfo {
	if glyph, ok := font[value]; ok {
		return glyph
	}
	return font['?']
}

// measure mirrors MeasureTextEx's line advances and spacing for the layout
// callback; ink also accounts for bearings and glyph overhang when testing clips.
func (font layoutFont) measure(text string, size, spacing float32) rl.Vector2 {
	if text == "" {
		return rl.Vector2{}
	}
	var maxAdvance float32
	var longest int
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		var advance float32
		var count int
		for _, r := range line {
			glyph := font.lookup(r)
			width := glyph.AdvanceX
			if width <= 0 {
				width = glyph.Image.Width + glyph.OffsetX
			}
			advance += float32(width)
			count++
		}
		maxAdvance, longest = max(maxAdvance, advance), max(longest, count)
	}
	return rl.Vector2{X: maxAdvance*(size/layoutFontBase) + float32(max(0, longest-1))*spacing, Y: size + float32(len(lines)-1)*(size+2)}
}

func (font layoutFont) ink(text string, at rl.Vector2, size, spacing float32) rl.Rectangle {
	scale := size / layoutFontBase
	left, top, right, bottom := at.X, at.Y, at.X, at.Y
	x, y := at.X, at.Y
	found := false
	for _, r := range text {
		if r == '\n' {
			x, y = at.X, y+size+2
			continue
		}
		glyph := font.lookup(r)
		if r != ' ' && r != '\t' && glyph.Image.Width > 0 && glyph.Image.Height > 0 {
			gx, gy := x+float32(glyph.OffsetX)*scale, y+float32(glyph.OffsetY)*scale
			if !found {
				left, top, right, bottom = gx, gy, gx, gy
				found = true
			}
			left, top = min(left, gx), min(top, gy)
			right, bottom = max(right, gx+float32(glyph.Image.Width)*scale), max(bottom, gy+float32(glyph.Image.Height)*scale)
		}
		advance := glyph.AdvanceX
		if advance == 0 {
			advance = glyph.Image.Width
		}
		x += float32(advance)*scale + spacing
	}
	return layoutBox(left, top, right, bottom)
}

type layoutResources struct {
	*scheduledResources
	actual *content.AssetBindings
	names  map[uint32]string
	font   rl.Font
}

func newLayoutResources(t *testing.T, files fs.FS, manifest *content.Manifest, font layoutFont) *layoutResources {
	t.Helper()
	actual, err := content.NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	resources := &layoutResources{
		scheduledResources: &scheduledResources{pictures: make(map[string]rl.Texture2D)},
		actual:             actual, names: make(map[uint32]string),
		font: rl.Font{BaseSize: layoutFontBase, CharsCount: int32(len(font)), Texture: rl.Texture2D{ID: 1}},
	}
	var lastHandle uint32
	for _, record := range manifest.Records {
		if record.Kind != "visual" || record.Status != content.AssetAccepted || record.Format != "RGBA PNG" || len(record.AdditionalExports) != 0 {
			continue
		}
		width, height := layoutPNGSize(t, files, record.ExportPath)
		lastHandle++
		resources.pictures[record.ID] = rl.Texture2D{ID: lastHandle, Width: width, Height: height}
		resources.names[lastHandle] = record.ID
	}
	return resources
}

func layoutPNGSize(t *testing.T, files fs.FS, path string) (int32, int32) {
	t.Helper()
	file, err := files.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	config, err := png.DecodeConfig(file)
	if err != nil || min(config.Width, config.Height) <= 0 || max(config.Width, config.Height) > math.MaxInt32 {
		t.Fatalf("invalid picture dimensions %s: %v, %v", path, config, err)
	}
	return int32(config.Width), int32(config.Height)
}

func (resources *layoutResources) ResolveAsset(group string, key content.PresentationID) (string, bool, bool) {
	return resources.actual.ResolveAsset(group, key)
}

func (resources *layoutResources) Font(ctx context.Context, _ string) (rl.Font, error) {
	return resources.font, ctx.Err()
}

func (resources *layoutResources) Status(ctx context.Context, id string) (content.AssetStatus, error) {
	if id == "FONT-NOTO-REGULAR" {
		return content.AssetAccepted, ctx.Err()
	}
	return resources.scheduledResources.Status(ctx, id)
}

func newLayoutCapture(t *testing.T, ui *Interface, resources *layoutResources, font layoutFont) (*Renderer, *layoutCapture) {
	t.Helper()
	capture := &layoutCapture{t: t, fonts: font, names: resources.names, canvas: rl.Rectangle{Width: 1280, Height: 720}}
	api := capture.api()
	api.loadTitle = func() rl.Texture2D {
		width, height := layoutPNGSize(t, os.DirFS("."), "title.png")
		const handle = 1000000
		resources.names[handle] = "title-illustration"
		return rl.Texture2D{ID: handle, Width: width, Height: height}
	}
	renderer, err := newRenderer(t.Context(), resources, api, func() uint64 { return 1 }, ui, WithAssetResolver(resources))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := renderer.Close(t.Context()); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return renderer, capture
}
