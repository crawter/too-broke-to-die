// Copyright (C) 2026 crawter
// All rights reserved.

package assets

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/audiogen"
	"too-broke-to-die/internal/tbtd/content"
)

func TestGlyphDiscoveryIncludesNestedEnglishAdditions(t *testing.T) {
	files := fstest.MapFS{
		"content/catalogue/en/shared.json":              &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[{"id":"TXT-TEST","text":"Quiet — now."}]}`)},
		"content/catalogue/en/audio/later/caption.json": &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[{"id":"CAP-TEST","text":"Bell… café"}]}`)},
	}

	glyphs, err := glyphInventory(t.Context(), files, &content.Manifest{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, glyph := range []rune{'—', '…', 'é'} {
		if !slices.Contains(glyphs, glyph) {
			t.Errorf("newly shipped glyph omitted: %U", glyph)
		}
	}
}

func TestBundledFontsCoverAllShippedEnglish(t *testing.T) {
	root := os.DirFS("../../../..")
	fonts, err := fs.Sub(root, "content/fonts")
	if err != nil {
		t.Fatal(err)
	}
	if err = audiogen.VerifyFonts(t.Context(), fonts); errors.Is(err, audiogen.ErrFontBundleAbsent) {
		t.Skip("real Noto Sans absent; glyph coverage awaits go run ./cmd/tbtdaudio fonts")
	} else if err != nil {
		t.Fatal(err)
	}
	glyphs, err := glyphInventory(t.Context(), root, &content.Manifest{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, face := range []struct{ name, weight string }{
		{name: "NotoSans-Regular.ttf", weight: "Regular"},
		{name: "NotoSans-Bold.ttf", weight: "Bold"},
	} {
		data, err := fs.ReadFile(fonts, face.name)
		if err != nil {
			t.Fatal(err)
		}
		if err = checkCoverage(data, glyphs); err != nil {
			t.Errorf("%s does not cover shipped English: %v", face.name, err)
		}
		if err = checkFontName(data, face.weight); err != nil {
			t.Error(err)
		}
	}

	if len(glyphs) < 95 {
		t.Fatal("glyph discovery lost the runtime ASCII vocabulary")
	}
}

func TestTwoFaceProxyFontBundleAndInvalidExport(t *testing.T) {
	files := fstest.MapFS{}
	records := []content.ManifestRecord{
		{ID: "FONT-NOTO-REGULAR", Kind: "font", LoadGroup: "shared", Status: content.AssetProxy, Font: &content.FontRequirement{Family: "Noto Sans", Weight: "Regular"}},
		{ID: "FONT-NOTO-BOLD", Kind: "font", LoadGroup: "shared", Status: content.AssetProxy, Font: &content.FontRequirement{Family: "Noto Sans", Weight: "Bold"}},
	}
	native := &fakeNative{}

	cache, err := newCache(t.Context(), files, records, func() uint64 { return 1 }, []rune{'A'}, native, content.VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cache.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})

	for _, id := range []string{"FONT-NOTO-REGULAR", "FONT-NOTO-SEMIBOLD", "FONT-NOTO-BOLD"} {
		status, err := cache.Status(t.Context(), id)
		if err != nil || status != content.AssetProxy {
			t.Fatalf("two-face development fallback: %s %s %v", id, status, err)
		}
	}
	if native.fontLoads != 0 {
		t.Fatal("proxy font was decoded as a final export")
	}
	if _, err = newCache(t.Context(), files, records, func() uint64 { return 1 }, nil, native, content.VerifyRelease); !errors.Is(err, content.ErrFinalMediaMissing) {
		t.Fatalf("release accepted proxy fonts: %v", err)
	}
	badPath := "content/fonts/broken.ttf"
	data := []byte("not a font")
	files[badPath] = &fstest.MapFile{Data: data}
	records[0].Status, records[0].Final, records[0].ExportPath, records[0].File = content.AssetAccepted, true, badPath, metadata(badPath, data)
	if _, err = newCache(t.Context(), files, records, func() uint64 { return 1 }, []rune{'A'}, native, content.VerifyDevelopmentProxy); err == nil {
		t.Fatal("invalid present font fell back silently")
	}
}
