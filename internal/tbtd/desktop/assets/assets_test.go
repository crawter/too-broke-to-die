// Copyright (C) 2026 crawter
// All rights reserved.

package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
)

var _ nativeResources = (*fakeNative)(nil)

type fakeNative struct {
	next       uint32
	fail       string
	loads      []string
	unloads    []uint32
	fontLoads  int
	targetFail bool
}

func (fake *fakeNative) texture(data []byte) (rl.Texture2D, error) {
	fake.loads = append(fake.loads, "texture")
	if fake.fail == "texture" {
		return rl.Texture2D{}, errors.New("injected texture failure")
	}
	fake.next++
	return rl.Texture2D{ID: fake.next}, nil
}

func (fake *fakeNative) font(_ string, _ []byte, _ []rune) (rl.Font, error) {
	fake.fontLoads++
	if fake.fail == "font" && fake.fontLoads == 2 {
		return rl.Font{}, errors.New("injected font failure")
	}
	fake.next++
	return rl.Font{Texture: rl.Texture2D{ID: fake.next}}, nil
}

func (fake *fakeNative) defaultFont() (rl.Font, error) {
	if fake.fail == "default-font" {
		return rl.Font{}, errors.New("injected default font failure")
	}
	return rl.Font{Texture: rl.Texture2D{ID: 1000}}, nil
}

func (fake *fakeNative) target(_, _ int32) (rl.RenderTexture2D, error) {
	if fake.targetFail {
		return rl.RenderTexture2D{}, errors.New("injected target failure")
	}
	fake.next++
	return rl.RenderTexture2D{ID: fake.next}, nil
}

func (fake *fakeNative) unloadTexture(texture rl.Texture2D) {
	fake.unloads = append(fake.unloads, texture.ID)
}

func (fake *fakeNative) unloadFont(font rl.Font) {
	fake.unloads = append(fake.unloads, font.Texture.ID)
}
func (fake *fakeNative) unloadTarget(target rl.RenderTexture2D) {
	fake.unloads = append(fake.unloads, target.ID)
}

func fontFixture(weight string) []byte {
	data := make([]byte, 44+60)
	copy(data, "\x00\x01\x00\x00")
	binary.BigEndian.PutUint16(data[4:], 2)
	copy(data[12:], "cmap")
	binary.BigEndian.PutUint32(data[20:], 44)
	binary.BigEndian.PutUint32(data[24:], 52)
	copy(data[28:], "maxp")
	binary.BigEndian.PutUint32(data[36:], 96)
	binary.BigEndian.PutUint32(data[40:], 8)
	binary.BigEndian.PutUint16(data[46:], 1)
	binary.BigEndian.PutUint16(data[48:], 3)
	binary.BigEndian.PutUint16(data[50:], 10)
	binary.BigEndian.PutUint32(data[52:], 12)
	binary.BigEndian.PutUint16(data[56:], 12)
	binary.BigEndian.PutUint32(data[60:], 40)
	binary.BigEndian.PutUint32(data[68:], 2)
	binary.BigEndian.PutUint32(data[72:], 32)
	binary.BigEndian.PutUint32(data[76:], 126)
	binary.BigEndian.PutUint32(data[80:], 1)
	binary.BigEndian.PutUint32(data[84:], 0x400)
	binary.BigEndian.PutUint32(data[88:], 0x4ff)
	binary.BigEndian.PutUint32(data[92:], 100)
	binary.BigEndian.PutUint16(data[100:], 400)
	// Add a name table with test-only ASCII family and style records.
	result := append(append([]byte(nil), data[:44]...), make([]byte, 16)...)
	result = append(result, data[44:]...)
	binary.BigEndian.PutUint16(result[4:], 3)
	binary.BigEndian.PutUint32(result[20:], 60)
	binary.BigEndian.PutUint32(result[36:], 112)
	copy(result[44:], "name")
	binary.BigEndian.PutUint32(result[52:], uint32(len(result)))
	names := make([]byte, 30)
	binary.BigEndian.PutUint16(names[2:], 2)
	binary.BigEndian.PutUint16(names[4:], 30)
	binary.BigEndian.PutUint16(names[6:], 1)
	binary.BigEndian.PutUint16(names[12:], 1)
	binary.BigEndian.PutUint16(names[14:], uint16(len("Noto Sans")))
	binary.BigEndian.PutUint16(names[18:], 1)
	binary.BigEndian.PutUint16(names[24:], 2)
	binary.BigEndian.PutUint16(names[26:], uint16(len(weight)))
	binary.BigEndian.PutUint16(names[28:], uint16(len("Noto Sans")))
	names = append(names, []byte("Noto Sans"+weight)...)
	binary.BigEndian.PutUint32(result[56:], uint32(len(names)))
	return append(result, names...)
}

func pngFixture(t *testing.T, red uint8) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: red, A: 254})
	var output bytes.Buffer
	if err := png.Encode(&output, img); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func metadata(path string, data []byte) *content.FileMetadata {
	sum := sha256.Sum256(data)
	return &content.FileMetadata{Path: path, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

func fixture(t *testing.T) (fstest.MapFS, []content.ManifestRecord) {
	t.Helper()
	files := fstest.MapFS{}
	var records []content.ManifestRecord
	for _, weight := range []string{"Regular", "SemiBold", "Bold"} {
		id := "FONT-NOTO-" + strings.ToUpper(weight)
		font := fontFixture(weight)
		path := "content/fonts/" + id + ".ttf"
		files[path] = &fstest.MapFile{Data: font}
		records = append(records, content.ManifestRecord{ID: id, Kind: "font", LoadGroup: "shared", ExportPath: path, File: metadata(path, font), Status: content.AssetAccepted, Final: true, Font: &content.FontRequirement{Family: "Noto Sans", Weight: weight}})
	}
	for i, item := range []struct{ id, group string }{{"UI-TEST", "shared"}, {"art-quay", "level-lantern-quay"}, {"art-vault", "level-vault"}, {"art-closing", "level-closing-seal"}} {
		path := "content/art/" + item.id + ".png"
		data := pngFixture(t, uint8(i))
		files[path] = &fstest.MapFile{Data: data}
		records = append(records, content.ManifestRecord{ID: item.id, Kind: "visual", LoadGroup: item.group, Format: "RGBA PNG", ExportPath: path, File: metadata(path, data), Status: content.AssetAccepted, Final: true})
	}
	return files, records
}

func newFixture(t *testing.T) (*Cache, fstest.MapFS, *fakeNative, *uint64) {
	t.Helper()
	files, records := fixture(t)
	native := &fakeNative{}
	thread := uint64(7)
	cache, err := newCache(t.Context(), files, records, func() uint64 { return thread }, []rune{'A', 'Y', 'Z'}, native, content.VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		thread = 7
		if err := cache.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return cache, files, native, &thread
}

func TestGroupsAndOwnership(t *testing.T) {
	cache, _, native, thread := newFixture(t)
	ctx := t.Context()
	ui, err := cache.Texture(ctx, "UI-TEST")
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.LoadLevel(ctx, "lantern-quay"); err != nil {
		t.Fatal(err)
	}
	quay, err := cache.Texture(ctx, "art-quay")
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.LoadLevel(ctx, "vault"); err != nil {
		t.Fatal(err)
	}
	again, err := cache.Texture(ctx, "UI-TEST")
	if err != nil || ui[0].ID != again[0].ID {
		t.Fatalf("shared texture not reused: %v", err)
	}
	if _, err := cache.Texture(ctx, "art-quay"); err == nil {
		t.Fatal("old group still exposed")
	}
	if len(native.unloads) != 1 || native.unloads[0] != quay[0].ID {
		t.Fatalf("obsolete handle not released: %v", native.unloads)
	}
	if _, err := cache.Font(ctx, "FONT-NOTO-REGULAR"); err != nil {
		t.Fatal(err)
	}
	*thread = 8
	if err := cache.Close(ctx); !errors.Is(err, ErrThread) {
		t.Fatalf("wrong-thread close: %v", err)
	}
	if err := cache.LoadLevel(ctx, "closing-seal"); !errors.Is(err, ErrThread) {
		t.Fatalf("wrong-thread load: %v", err)
	}
	*thread = 7
	if err := cache.LoadLevel(ctx, "closing-seal"); err != nil {
		t.Fatal(err)
	}
	if err := cache.Close(ctx); err != nil {
		t.Fatal(err)
	}
	count := len(native.unloads)
	if err := cache.Close(ctx); err != nil || len(native.unloads) != count {
		t.Fatalf("repeated close unloaded again: %v", err)
	}
	if _, err := cache.Font(ctx, "FONT-NOTO-REGULAR"); !errors.Is(err, ErrClosed) {
		t.Fatalf("borrow after close: %v", err)
	}
}

func TestSharedExportReuseAndMetadataIsolation(t *testing.T) {
	files, records := fixture(t)
	for _, record := range records {
		if record.ID == "art-quay" {
			record.ID = "art-quay-SECOND"
			records = append(records, record)
			break
		}
	}
	native := &fakeNative{}
	cache, err := newCache(t.Context(), files, records, func() uint64 { return 1 }, []rune{'A'}, native, content.VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close(context.Background()) })
	// Mutating the caller's metadata after construction must not alter the cache.
	for i := range records {
		if records[i].ID == "art-quay" {
			records[i].File.Size++
		}
	}
	if err := cache.LoadLevel(t.Context(), "lantern-quay"); err != nil {
		t.Fatal(err)
	}
	first, err := cache.Texture(t.Context(), "art-quay")
	if err != nil {
		t.Fatal(err)
	}
	second, err := cache.Texture(t.Context(), "art-quay-SECOND")
	if err != nil || first[0].ID != second[0].ID || len(native.loads) != 2 {
		t.Fatalf("shared export was not reused: %v", err)
	}
	if err := cache.LoadLevel(t.Context(), "../unknown"); err == nil {
		t.Fatal("unknown group accepted")
	}
}

func TestRetainedSharedTextureStillChecksCurrentBytes(t *testing.T) {
	cache, files, _, _ := newFixture(t)
	ctx := t.Context()
	const path = "content/art/UI-TEST.png"
	original := files[path]
	shared, err := cache.Texture(ctx, "UI-TEST")
	if err != nil || len(shared) != 1 {
		t.Fatalf("shared texture setup: %v, %d textures", err, len(shared))
	}
	changed := bytes.Clone(original.Data)
	changed[len(changed)-1] ^= 1
	files[path] = &fstest.MapFile{Data: changed}

	err = cache.LoadLevel(ctx, "lantern-quay")
	if err == nil || !strings.Contains(err.Error(), "UI-TEST") {
		t.Fatalf("retained texture accepted changed bytes: %v", err)
	}

	files[path] = original
	if err := cache.LoadLevel(ctx, "lantern-quay"); err != nil {
		t.Fatal(err)
	}
	retained, err := cache.Texture(ctx, "UI-TEST")
	if err != nil || len(retained) != 1 || retained[0].ID != shared[0].ID {
		t.Fatalf("restoring the original bytes did not preserve the shared texture: %v", err)
	}
}

func TestGroupFailuresRetainOldResources(t *testing.T) {
	for _, change := range []string{"missing", "size", "digest", "format", "corrupt", "native"} {
		t.Run(change, func(t *testing.T) {
			cache, files, native, _ := newFixture(t)
			if err := cache.LoadLevel(t.Context(), "lantern-quay"); err != nil {
				t.Fatal(err)
			}
			old, _ := cache.Texture(t.Context(), "art-quay")
			var record *content.ManifestRecord
			for i := range cache.records {
				if cache.records[i].ID == "art-vault" {
					record = &cache.records[i]
				}
			}
			switch change {
			case "missing":
				delete(files, record.ExportPath)
			case "size":
				record.File.Size++
			case "digest":
				record.File.SHA256 = strings.Repeat("0", 64)
			case "format":
				record.Format = "JPEG"
			case "corrupt":
				files[record.ExportPath] = &fstest.MapFile{Data: []byte("not a PNG")}
				record.File = metadata(record.ExportPath, files[record.ExportPath].Data)
			case "native":
				native.fail = "texture"
			}
			if err := cache.LoadLevel(t.Context(), "vault"); err == nil || !strings.Contains(err.Error(), "art-vault") {
				t.Fatalf("expected identified failure: %v", err)
			}
			after, err := cache.Texture(t.Context(), "art-quay")
			if err != nil || after[0].ID != old[0].ID {
				t.Fatalf("old group lost: %v", err)
			}
		})
	}
}

func TestPartialAcquisitionRollback(t *testing.T) {
	files, records := fixture(t)
	native := &fakeNative{fail: "font"}
	_, err := newCache(t.Context(), files, records, func() uint64 { return 3 }, []rune{'A'}, native, content.VerifyRelease)
	if err == nil || !strings.Contains(err.Error(), "FONT-NOTO-SEMIBOLD") || len(native.unloads) != 1 {
		t.Fatalf("font rollback: %v, unloaded %v", err, native.unloads)
	}
	cache, files, native, _ := newFixture(t)
	data := pngFixture(t, 37)
	files["content/art/extra.png"] = &fstest.MapFile{Data: data}
	cache.records = append(cache.records, content.ManifestRecord{ID: "ART-FIRST", Kind: "visual", LoadGroup: "level-lantern-quay", Format: "RGBA PNG", ExportPath: "content/art/extra.png", File: metadata("content/art/extra.png", data), Status: content.AssetAccepted, Final: true})
	cache.records = append(cache.records, content.ManifestRecord{ID: "ART-MISSING", Kind: "visual", LoadGroup: "level-lantern-quay", Format: "RGBA PNG", Status: content.AssetAccepted, Final: true})
	if err := cache.LoadLevel(t.Context(), "lantern-quay"); err == nil {
		t.Fatal("missing export accepted")
	}
	if len(native.unloads) != 2 {
		t.Fatalf("partial textures leaked: %v", native.unloads)
	}
}

func TestNativeFontAcquisition(t *testing.T) {
	// Pin Go-owned fixture arrays while the real raylib glyph lookup reads them.
	// No native device or window is initialized by these lookup functions.
	entries := []rl.GlyphInfo{{Value: '?'}, {Value: 'A'}, {Value: 'z'}}
	rectangles := make([]rl.Rectangle, len(entries))
	var pins runtime.Pinner
	pins.Pin(&entries[0])
	pins.Pin(&rectangles[0])
	t.Cleanup(pins.Unpin)
	font := rl.Font{BaseSize: 32, CharsCount: int32(len(entries)), Chars: &entries[0], Recs: &rectangles[0], Texture: rl.Texture2D{ID: 10}}

	for _, test := range []struct {
		name          string
		defaultID     uint32
		font          rl.Font
		data          []byte
		glyphs        []rune
		wantError     string
		wantLoads     int
		wantUnloads   int
		wantGlyphCall int
	}{
		{name: "complete including first glyph", defaultID: 100, font: font, data: []byte{1}, glyphs: []rune{'?', 'A', 'z'}, wantLoads: 1, wantGlyphCall: 3},
		{name: "fallback is not coverage", defaultID: 100, font: font, data: []byte{1}, glyphs: []rune{'?', 'X'}, wantError: "U+0058", wantLoads: 1, wantUnloads: 1, wantGlyphCall: 2},
		{name: "missing question mark is not index zero", defaultID: 100, font: rl.Font{BaseSize: 32, CharsCount: 2, Chars: &entries[1], Recs: &rectangles[1], Texture: font.Texture}, data: []byte{1}, glyphs: []rune{'?'}, wantError: "U+003F", wantLoads: 1, wantUnloads: 1, wantGlyphCall: 1},
		{name: "zero texture with allocated glyphs", defaultID: 100, font: rl.Font{BaseSize: font.BaseSize, CharsCount: font.CharsCount, Chars: font.Chars, Recs: font.Recs}, data: []byte{1}, glyphs: []rune{'A'}, wantError: "allocation failed", wantLoads: 1, wantUnloads: 1},
		{name: "invalid font with allocations", defaultID: 100, font: rl.Font{CharsCount: font.CharsCount, Chars: font.Chars, Recs: font.Recs, Texture: font.Texture}, data: []byte{1}, glyphs: []rune{'A'}, wantError: "allocation failed", wantLoads: 1, wantUnloads: 1},
		{name: "default font is borrowed", defaultID: 100, font: rl.Font{Texture: rl.Texture2D{ID: 100}}, data: []byte{1}, glyphs: []rune{'A'}, wantError: "default font", wantLoads: 1},
		{name: "uninitialized default prevents acquisition", defaultID: 0, font: font, data: []byte{1}, glyphs: []rune{'A'}, wantError: "not initialized"},
		{name: "empty data", defaultID: 100, font: font, glyphs: []rune{'A'}, wantError: "empty"},
		{name: "empty glyph inventory", defaultID: 100, font: font, data: []byte{1}, wantError: "empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var loads, glyphCalls int
			var unloaded []rl.Font
			native := fontFunctions{
				defaultFont: func() rl.Font { return rl.Font{Texture: rl.Texture2D{ID: test.defaultID}} },
				load: func(extension string, data []byte, size int32, glyphs []rune) rl.Font {
					loads++
					if extension != ".ttf" || size != 32 || !bytes.Equal(data, test.data) || !slices.Equal(glyphs, test.glyphs) {
						t.Error("native load received incorrect inputs")
					}
					return test.font
				},
				validFont:    rl.IsFontValid,
				validTexture: func(texture rl.Texture2D) bool { return texture.ID != 0 },
				glyphInfo: func(font rl.Font, codepoint rune) rl.GlyphInfo {
					glyphCalls++
					return rl.GetGlyphInfo(font, codepoint)
				},
				unload: func(font rl.Font) { unloaded = append(unloaded, font) },
			}
			got, err := loadNativeFont(".ttf", test.data, test.glyphs, native)
			if (test.wantError == "" && err != nil) || (test.wantError != "" && (err == nil || !strings.Contains(err.Error(), test.wantError))) {
				t.Fatalf("unexpected result: %v", err)
			}
			if loads != test.wantLoads || len(unloaded) != test.wantUnloads || glyphCalls != test.wantGlyphCall {
				t.Fatalf("loads=%d unloads=%d glyph checks=%d", loads, len(unloaded), glyphCalls)
			}
			if len(unloaded) > 0 && (unloaded[0].Chars != test.font.Chars || unloaded[0].Recs != test.font.Recs || unloaded[0].Texture.ID != test.font.Texture.ID) {
				t.Fatal("cleanup did not receive the complete acquired font")
			}
			if err == nil && got.Texture.ID != test.font.Texture.ID {
				t.Fatal("successful acquisition did not transfer the font")
			}
		})
	}
}

func TestFontCoverageAndTargets(t *testing.T) {
	data := fontFixture("Regular")
	if err := checkFontName(data, "Regular"); err != nil {
		t.Fatal(err)
	}
	if err := checkFontName(data, "Bold"); err == nil {
		t.Fatal("wrong font weight accepted")
	}
	if err := checkCoverage(data, []rune{'A', 'Y', 'Z'}); err != nil {
		t.Fatal(err)
	}
	if err := checkCoverage(data, []rune{'₽'}); err == nil {
		t.Fatal("missing glyph accepted")
	}
	for _, length := range []int{0, 20, 57, len(data) - 1} {
		if err := checkCoverage(data[:length], []rune{'A'}); err == nil {
			t.Fatalf("accepted truncated font %d", length)
		}
	}
	cache, _, native, _ := newFixture(t)
	first, err := cache.ReplaceTarget(t.Context(), "screen", 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	native.targetFail = true
	if _, err := cache.ReplaceTarget(t.Context(), "screen", 1920, 1080); err == nil || cache.targets["screen"].ID != first.ID {
		t.Fatalf("failed replacement lost target: %v", err)
	}
	native.targetFail = false
	if _, err := cache.ReplaceTarget(t.Context(), "screen", 1920, 1080); err != nil {
		t.Fatal(err)
	}
	if len(native.unloads) != 1 || native.unloads[0] != first.ID {
		t.Fatalf("old target not unloaded: %v", native.unloads)
	}
}

func inventoryFixture() (fstest.MapFS, *content.Manifest, map[string]string) {
	files := fstest.MapFS{}
	manifest := &content.Manifest{}
	ids := make(map[string]string)
	for _, item := range []struct{ name, id, text string }{
		{"interface", "TXT-INTERFACE", "α"},
		{"dialogue", "DLG-DIALOGUE", "β"},
		{"tutorials", "TUT-TUTORIAL", "γ"},
		{"captions", "CAP-CAPTION", "δ"},
		{"signs", "TXT-SIGN", "ε"},
	} {
		path := "content/data/" + item.name + ".json"
		data := []byte(`{"entries":[{"text":"` + item.text + `"}],"☃":1}`)
		files[path] = &fstest.MapFile{Data: data}
		ids[path] = item.id
		manifest.Records = append(manifest.Records, content.ManifestRecord{ID: item.id, Kind: "text", Status: content.AssetAccepted, Final: true, ExportPath: path, File: metadata(path, data)})
	}
	servicePath := "content/catalogue/en/levels/lantern-quay.json"
	service := []byte(`{"entries":[{"text":"Ω"}]}`)
	files[servicePath] = &fstest.MapFile{Data: service}
	ids[servicePath] = "TXT-QUAY"
	manifest.Records = append(manifest.Records, content.ManifestRecord{ID: ids[servicePath], Kind: "text", Status: content.AssetAccepted, Final: true, ExportPath: servicePath, File: metadata(servicePath, service)})
	return files, manifest, ids
}

func TestGlyphInventorySources(t *testing.T) {
	files, manifest, _ := inventoryFixture()
	// Several records can share a text export; the inventory must remain a set.
	manifest.Records = append(manifest.Records, manifest.Records[0])
	manifest.Records = append(manifest.Records, content.ManifestRecord{ID: "ART-IGNORED", Kind: "visual"})
	manifest.Campaign = append(manifest.Campaign, content.CampaignIdentity{ID: "OTHER", SourceFiles: []*content.FileMetadata{nil, {Path: "content/data/other.json"}}})
	extra := []string{"binding ★\n\t", "★"}
	glyphs, err := glyphInventory(t.Context(), files, manifest, extra)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []rune{'α', 'β', 'γ', 'δ', 'ε', 'Ω', '★', '$'} {
		if !slices.Contains(glyphs, r) {
			t.Errorf("missing source glyph %U", r)
		}
	}
	for _, r := range []rune{'\n', '\t', '☃'} {
		if slices.Contains(glyphs, r) {
			t.Errorf("unexpected control or JSON key glyph %U", r)
		}
	}
	if !slices.IsSorted(glyphs) {
		t.Fatal("glyph inventory is not sorted")
	}
	for i := 1; i < len(glyphs); i++ {
		if glyphs[i-1] == glyphs[i] {
			t.Fatalf("duplicate glyph %U", glyphs[i])
		}
	}
	reordered := *manifest
	order := append([]content.ManifestRecord(nil), manifest.Records...)
	slices.Reverse(order)
	reordered.Records = order
	other, err := glyphInventory(t.Context(), files, &reordered, extra)
	if err != nil || !slices.Equal(glyphs, other) {
		t.Fatalf("inventory changes with record order: %v", err)
	}
}

func TestGlyphInventoryEnglishAndNonRuntimeText(t *testing.T) {
	path := "content/catalogue/en/interface.json"
	data := []byte(`{"entries":[{"text":"Sol’s receipt — saved."}]}`)
	files := fstest.MapFS{path: &fstest.MapFile{Data: data}}
	manifest := &content.Manifest{
		Campaign: []content.CampaignIdentity{{ID: "t-freight-quay"}},
		Records: []content.ManifestRecord{
			{ID: "TXT-TEST", Kind: "text", Status: content.AssetAccepted, Final: true, ExportPath: path, File: metadata(path, data)},
			{ID: "TXT-REFERENCE", Kind: "text", Status: content.AssetReferenceOnly},
			{ID: "TXT-REJECTED", Kind: "text", Status: content.AssetRejected},
		},
	}

	glyphs, err := glyphInventory(t.Context(), files, manifest, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, r := range []rune{'’', '—'} {
		if !slices.Contains(glyphs, r) {
			t.Fatalf("English catalogue glyph missing: %U", r)
		}
	}
}

func TestGlyphInventorySourceFailures(t *testing.T) {
	_, _, paths := inventoryFixture()
	for path, id := range paths {
		for _, failure := range []string{"missing", "corrupt JSON", "size mismatch", "digest mismatch"} {
			t.Run(id+"/"+failure, func(t *testing.T) {
				files, manifest, _ := inventoryFixture()
				var file *content.FileMetadata
				for _, record := range manifest.Records {
					if record.ExportPath == path {
						file = record.File
					}
				}
				if file == nil {
					t.Fatal("fixture metadata missing")
				}
				switch failure {
				case "missing":
					delete(files, path)
				case "corrupt JSON":
					data := []byte("{")
					files[path] = &fstest.MapFile{Data: data}
					*file = *metadata(path, data)
				case "size mismatch":
					file.Size++
				case "digest mismatch":
					file.SHA256 = strings.Repeat("0", 64)
				}
				_, err := glyphInventory(t.Context(), files, manifest, nil)
				if err == nil || !content.ErrInvalid.Has(err) || !strings.Contains(err.Error(), id) {
					t.Fatalf("expected identified content failure for %s: %v", id, err)
				}
			})
		}
	}
	files, manifest, _ := inventoryFixture()
	manifest.Records[0].File = nil

	_, err := glyphInventory(t.Context(), files, manifest, nil)
	if err == nil || !content.ErrInvalid.Has(err) || !strings.Contains(err.Error(), "TXT-INTERFACE") {
		t.Fatalf("missing text metadata accepted: %v", err)
	}

	cancel, stop := context.WithCancel(t.Context())
	stop()
	if _, err := glyphInventory(cancel, files, manifest, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation not preserved: %v", err)
	}
}

func TestGlyphInventoryShippedText(t *testing.T) {
	root, err := os.OpenRoot("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	filesystem := root.FS()
	manifest, err := content.GenerateManifest(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	glyphs, err := glyphInventory(t.Context(), filesystem, manifest, []string{"binding ★"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(glyphs, '★') {
		t.Fatal("additional binding text missing")
	}
	var checkValues func(any)
	checkValues = func(value any) {
		switch value := value.(type) {
		case string:
			for _, r := range value {
				if !unicode.IsControl(r) && !slices.Contains(glyphs, r) {
					t.Errorf("shipped text glyph %U missing", r)
				}
			}
		case []any:
			for _, item := range value {
				checkValues(item)
			}
		case map[string]any:
			for _, item := range value {
				checkValues(item)
			}
		}
	}
	var paths []string
	for _, pattern := range []string{"content/catalogue/en/*.json", "content/catalogue/en/levels/*.json"} {
		matches, err := fs.Glob(filesystem, pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) == 0 {
			t.Fatalf("no shipped English catalogue files match %s", pattern)
		}
		paths = append(paths, matches...)
	}

	for _, path := range paths {
		data, err := fs.ReadFile(filesystem, path)
		if err != nil {
			t.Fatal(err)
		}
		var value any
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatal(err)
		}
		checkValues(value)
	}
}

func TestReadExportBoundaries(t *testing.T) {
	data := []byte("test")
	files := fstest.MapFS{"content/test": &fstest.MapFile{Data: data}}
	meta := metadata("content/test", data)
	if got, err := readExport(t.Context(), files, "ART-TEST", "content/test", meta); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("valid export: %v", err)
	}
	for _, path := range []string{"../test", "outside/test", "content/missing"} {
		bad := *meta
		bad.Path = path
		if _, err := readExport(t.Context(), files, "ART-TEST", path, &bad); err == nil {
			t.Fatalf("accepted %s", path)
		}
	}
	cancel, stop := context.WithCancel(t.Context())
	stop()
	if _, err := readExport(cancel, files, "ART-TEST", "content/test", meta); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestConfinedFilesystem(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "content"), 0700); err != nil {
		t.Fatal(err)
	}
	data := pngFixture(t, 11)
	if err := os.WriteFile(filepath.Join(directory, "content", "sprite.png"), data, 0600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(directory, "content", "escape.png")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	path := "content/sprite.png"
	if _, err := readExport(t.Context(), root.FS(), "ART-TEST", path, metadata(path, data)); err != nil {
		t.Fatal(err)
	}
	path = "content/escape.png"
	if _, err := readExport(t.Context(), root.FS(), "ART-TEST", path, metadata(path, data)); err == nil {
		t.Fatal("followed symlink outside content root")
	}
}

func proxyRecords() []content.ManifestRecord {
	var records []content.ManifestRecord
	for _, weight := range []string{"Regular", "SemiBold", "Bold"} {
		records = append(records, content.ManifestRecord{ID: "FONT-NOTO-" + strings.ToUpper(weight), Kind: "font", LoadGroup: "shared", Status: content.AssetProxy, Font: &content.FontRequirement{Family: "Noto Sans", Weight: weight}})
	}
	return append(records,
		content.ManifestRecord{ID: "UI-PROXY", Kind: "visual", LoadGroup: "shared", Status: content.AssetProxy},
		content.ManifestRecord{ID: "ART-QUAY", Kind: "visual", LoadGroup: "level-lantern-quay", Status: content.AssetProxy},
		content.ManifestRecord{ID: "ART-VAULT", Kind: "visual", LoadGroup: "level-vault", Status: content.AssetProxy},
		content.ManifestRecord{ID: "ART-REFERENCE", Kind: "visual", LoadGroup: "shared", Status: content.AssetReferenceOnly},
		content.ManifestRecord{ID: "ART-REJECTED", Kind: "visual", LoadGroup: "shared", Status: content.AssetRejected},
	)
}

func TestProxyModesAndFontFallback(t *testing.T) {
	for _, test := range []struct {
		name string
		mode content.VerifyMode
		fail string
		pass bool
	}{
		{name: "development", mode: content.VerifyDevelopmentProxy, pass: true},
		{name: "release", mode: content.VerifyRelease},
		{name: "empty"},
		{name: "unknown", mode: content.VerifyMode("other")},
		{name: "default font unavailable", mode: content.VerifyDevelopmentProxy, fail: "default-font"},
	} {
		t.Run(test.name, func(t *testing.T) {
			native := &fakeNative{fail: test.fail}

			cache, err := newCache(t.Context(), fstest.MapFS{}, proxyRecords(), func() uint64 { return 1 }, []rune{'A'}, native, test.mode)
			if (err == nil) != test.pass {
				t.Fatalf("construction = %v; want pass %v", err, test.pass)
			}
			if cache != nil {
				t.Cleanup(func() {
					if err := cache.Close(t.Context()); err != nil {
						t.Error(err)
					}
				})
			}

			if native.fontLoads != 0 || len(native.loads) != 0 || len(native.unloads) != 0 {
				t.Fatal("proxy path loaded final media or released a borrowed font")
			}
			if !test.pass {
				return
			}
			for _, id := range []string{"FONT-NOTO-REGULAR", "FONT-NOTO-SEMIBOLD", "FONT-NOTO-BOLD"} {
				font, err := cache.Font(t.Context(), id)
				if err != nil || font.Texture.ID != 1000 {
					t.Fatalf("built-in fallback = %+v: %v", font, err)
				}
				status, err := cache.Status(t.Context(), id)
				if err != nil || status != content.AssetProxy {
					t.Fatalf("fallback misrepresented as final media: %q: %v", status, err)
				}
			}
			for _, id := range []string{"ART-REFERENCE", "ART-REJECTED", "ART-VAULT"} {
				if _, err := cache.Status(t.Context(), id); err == nil {
					t.Fatalf("non-runtime or inactive asset loaded: %s", id)
				}
			}
			if err := cache.Close(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := cache.Close(t.Context()); err != nil || len(native.unloads) != 0 {
				t.Fatalf("borrowed default font released: %v; %v", native.unloads, err)
			}
		})
	}
}

func TestAcceptedFontNeverFallsBack(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		for _, test := range []struct {
			name    string
			corrupt bool
		}{
			{name: "missing"},
			{name: "invalid", corrupt: true},
		} {
			t.Run(string(mode)+"/"+test.name, func(t *testing.T) {
				files, records := fixture(t)
				font := &records[0]
				delete(files, font.ExportPath)
				if test.corrupt {
					data := []byte("not a font")
					files[font.ExportPath] = &fstest.MapFile{Data: data}
					font.File = metadata(font.ExportPath, data)
				}
				native := &fakeNative{}

				cache, err := newCache(t.Context(), files, records, func() uint64 { return 1 }, []rune{'A'}, native, mode)

				if err == nil || cache != nil {
					t.Fatal("accepted font failure became a built-in fallback")
				}
				if native.fontLoads != 0 || len(native.loads) != 0 || len(native.unloads) != 0 {
					t.Fatal("invalid accepted font acquired native media")
				}
			})
		}
	}
}

func TestNonRuntimeRecordsExcluded(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(mode), func(t *testing.T) {
			files, records := fixture(t)
			records = append(records,
				content.ManifestRecord{ID: "ART-REFERENCE", Kind: "visual", LoadGroup: "shared", Status: content.AssetReferenceOnly, SourcePath: "content/not-for-runtime.png"},
				content.ManifestRecord{ID: "ART-REJECTED", Kind: "visual", LoadGroup: "shared", Status: content.AssetRejected, SourcePath: "content/not-for-runtime.png"},
			)
			native := &fakeNative{}

			cache, err := newCache(t.Context(), files, records, func() uint64 { return 1 }, []rune{'A'}, native, mode)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cache.Close(t.Context()) })

			if len(native.loads) != 1 || native.fontLoads != 3 {
				t.Fatal("non-runtime sources were loaded")
			}
			for _, id := range []string{"ART-REFERENCE", "ART-REJECTED"} {
				if _, err := cache.Texture(t.Context(), id); err == nil {
					t.Fatalf("non-runtime texture exposed: %s", id)
				}
				if _, err := cache.Status(t.Context(), id); err == nil {
					t.Fatalf("non-runtime status exposed: %s", id)
				}
			}
		})
	}
}

func TestLevelGroupReplacement(t *testing.T) {
	files, records := fixture(t)
	records = append(records, proxyRecords()[3:]...)
	for i := range records {
		if records[i].ID == "art-quay" {
			records[i].LoadGroup = "level-lantern-quay"
		}
		if records[i].ID == "art-vault" {
			records[i].LoadGroup = "level-vault"
		}
	}
	native := &fakeNative{}
	cache, err := newCache(t.Context(), files, records, func() uint64 { return 1 }, []rune{'A'}, native, content.VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close(t.Context()) })

	err = cache.LoadLevel(t.Context(), "lantern-quay")
	if err != nil {
		t.Fatal(err)
	}

	quay, err := cache.Texture(t.Context(), "art-quay")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := cache.Texture(t.Context(), "UI-TEST")
	if err != nil {
		t.Fatal(err)
	}
	if status, err := cache.Status(t.Context(), "ART-QUAY"); err != nil || status != content.AssetProxy {
		t.Fatalf("proxy unavailable: %q: %v", status, err)
	}
	if status, err := cache.Status(t.Context(), "art-quay"); err != nil || status != content.AssetAccepted {
		t.Fatalf("accepted status unavailable: %q: %v", status, err)
	}
	if _, err := cache.Texture(t.Context(), "ART-QUAY"); err == nil {
		t.Fatal("code proxy fabricated a texture")
	}
	if err := cache.LoadLevel(t.Context(), "vault"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"art-quay", "ART-QUAY", "ART-REFERENCE", "ART-REJECTED"} {
		if _, err := cache.Status(t.Context(), id); err == nil {
			t.Fatalf("retired or non-runtime asset exposed: %s", id)
		}
	}
	again, err := cache.Texture(t.Context(), "UI-TEST")
	if err != nil || again[0].ID != shared[0].ID || !slices.Contains(native.unloads, quay[0].ID) {
		t.Fatalf("shared not retained or old level not released: %v", err)
	}
	if status, err := cache.Status(t.Context(), "ART-VAULT"); err != nil || status != content.AssetProxy {
		t.Fatalf("new level proxy unavailable: %q: %v", status, err)
	}
	for _, level := range []content.LocationID{"", "../vault", "level/vault", "Vault", "9vault", "-vault", "vault-", "vault--room"} {
		if err := cache.LoadLevel(t.Context(), level); err == nil {
			t.Fatalf("invalid level accepted: %s", level)
		}
	}
	if _, err := cache.Texture(t.Context(), "art-vault"); err != nil {
		t.Fatalf("invalid request retired the current group: %v", err)
	}
}

func TestProxyAndAcceptedGroupRollback(t *testing.T) {
	cache, _, _, _ := newFixture(t)
	cache.mode = content.VerifyDevelopmentProxy
	cache.records = append(cache.records,
		content.ManifestRecord{ID: "ART-QUAY-PROXY", Kind: "visual", LoadGroup: "level-lantern-quay", Status: content.AssetProxy},
		content.ManifestRecord{ID: "ART-VAULT-PROXY", Kind: "visual", LoadGroup: "level-vault", Status: content.AssetProxy},
		content.ManifestRecord{ID: "ART-VAULT-FINAL", Kind: "visual", LoadGroup: "level-vault", Status: content.AssetAccepted, Final: true, Format: "RGBA PNG", ExportPath: "content/missing.png"},
	)
	if err := cache.LoadLevel(t.Context(), "lantern-quay"); err != nil {
		t.Fatal(err)
	}

	err := cache.LoadLevel(t.Context(), "vault")

	if err == nil {
		t.Fatal("missing accepted export was replaced with a proxy")
	}
	if _, err := cache.Status(t.Context(), "ART-QUAY-PROXY"); err != nil {
		t.Fatalf("failed replacement lost the old status: %v", err)
	}
	if _, err := cache.Status(t.Context(), "ART-VAULT-PROXY"); err == nil {
		t.Fatal("partial replacement published a new proxy")
	}
}

func TestProxyMetadataIsolation(t *testing.T) {
	records := proxyRecords()
	records[3].Provenance = &content.Provenance{}
	cache, err := newCache(t.Context(), fstest.MapFS{}, records, func() uint64 { return 1 }, []rune{'A'}, &fakeNative{}, content.VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close(t.Context()) })
	records[3].Provenance.Authorship = "mutated caller-owned metadata"
	records[4].Status = content.AssetRejected

	err = cache.LoadLevel(t.Context(), "lantern-quay")
	if err != nil {
		t.Fatal(err)
	}

	if status, err := cache.Status(t.Context(), "ART-QUAY"); err != nil || status != content.AssetProxy {
		t.Fatalf("caller changed cache state: %q: %v", status, err)
	}
}

func TestEmptyFontRegisterModes(t *testing.T) {
	for _, test := range []struct {
		name    string
		mode    content.VerifyMode
		fail    string
		records []content.ManifestRecord
		pass    bool
	}{
		{name: "development", mode: content.VerifyDevelopmentProxy, pass: true},
		{name: "release", mode: content.VerifyRelease},
		{name: "unavailable built-in font", mode: content.VerifyDevelopmentProxy, fail: "default-font"},
		{name: "partial inventory", mode: content.VerifyDevelopmentProxy, records: []content.ManifestRecord{{ID: "FONT-NOTO-REGULAR", Kind: "font", LoadGroup: "shared", Status: content.AssetProxy, Font: &content.FontRequirement{Family: "Noto Sans", Weight: "Regular"}}}},
		{name: "wrong record kind", mode: content.VerifyDevelopmentProxy, records: []content.ManifestRecord{{ID: "FONT-NOTO-REGULAR", Kind: "visual", LoadGroup: "shared", Status: content.AssetProxy}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			native := &fakeNative{fail: test.fail}

			cache, err := newCache(t.Context(), fstest.MapFS{}, test.records, func() uint64 { return 1 }, nil, native, test.mode)

			if (err == nil) != test.pass {
				t.Fatalf("empty font register: %v; want pass %v", err, test.pass)
			}
			if cache != nil {
				t.Cleanup(func() {
					if err := cache.Close(t.Context()); err != nil {
						t.Error(err)
					}
				})
				if len(cache.records) != 0 {
					t.Fatal("fallback synthesized manifest records")
				}
				for _, id := range []string{"FONT-NOTO-REGULAR", "FONT-NOTO-SEMIBOLD", "FONT-NOTO-BOLD"} {
					font, err := cache.Font(t.Context(), id)
					if err != nil || font.Texture.ID != 1000 {
						t.Fatalf("built-in face unavailable: %+v: %v", font, err)
					}
					status, err := cache.Status(t.Context(), id)
					if err != nil || status != content.AssetProxy {
						t.Fatalf("fallback not marked proxy: %q: %v", status, err)
					}
				}
				if err := cache.Close(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if len(native.unloads) != 0 || native.fontLoads != 0 {
				t.Fatal("built-in font was loaded as owned media or unloaded")
			}
		})
	}
}

func TestGlyphInventoryIndependentOfManifest(t *testing.T) {
	files := fstest.MapFS{
		"content/catalogue/en/interface.json":           &fstest.MapFile{Data: []byte(`{"entries":[{"text":"Saving\u2026"}]}`)},
		"content/catalogue/en/levels/lantern-quay.json": &fstest.MapFile{Data: []byte(`{"entries":[{"text":"Freight \u2014 Lantern Quay"}]}`)},
	}

	glyphs, err := glyphInventory(t.Context(), files, &content.Manifest{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(glyphs, '\u2026') || !slices.Contains(glyphs, '\u2014') {
		t.Fatal("English catalogue glyphs still require manifest text records")
	}
	files["content/catalogue/en/interface.json"] = &fstest.MapFile{Data: []byte("{")}
	if _, err := glyphInventory(t.Context(), files, &content.Manifest{}, nil); !content.ErrInvalid.Has(err) {
		t.Fatalf("invalid English catalogue accepted: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := glyphInventory(ctx, files, &content.Manifest{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("catalogue glyph discovery lost cancellation: %v", err)
	}
}

func TestCampaignInventoryLoadsOnlyRuntimeGroups(t *testing.T) {
	root, err := os.OpenRoot("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	manifest, err := content.GenerateManifest(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	absent, err := content.ValidateRuntimeManifest(t.Context(), root.FS(), manifest, content.VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}
	records := slices.DeleteFunc(slices.Clone(manifest.Records), func(record content.ManifestRecord) bool { return absent[record.ID] })
	native := &fakeNative{}

	cache, err := newCache(t.Context(), root.FS(), records, func() uint64 { return 1 }, []rune{'A'}, native, content.VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cache.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})

	for _, level := range []content.LocationID{"lantern-quay", "brass-stairs", "tally-loft", "pier-nine", "counting-house-gate", "suture-annex", "drowned-pumps", "counting-house-hall", "vault", "closing-seal"} {
		if err := cache.LoadLevel(t.Context(), level); err != nil {
			t.Fatal(err)
		}
		for _, record := range manifest.Records {
			status, err := cache.Status(t.Context(), record.ID)
			graphicsResource := record.Kind == "visual" || record.Kind == "font"
			wantLoaded := graphicsResource && record.Status.Runtime() && (record.LoadGroup == "shared" || record.LoadGroup == "level-"+string(level))
			if wantLoaded {
				if err != nil || status != record.Status {
					t.Errorf("%s %s not loaded in %s: %s, %v", record.Status, record.ID, level, status, err)
				}
				if record.Kind == "visual" {
					textures, textureErr := cache.Texture(t.Context(), record.ID)
					if status != content.AssetAccepted || textureErr != nil || len(textures) != 1 || textures[0].ID == 0 {
						t.Errorf("%s has no delivered texture in %s: %v", record.ID, level, textureErr)
					}
				} else if _, fontErr := cache.Font(t.Context(), record.ID); fontErr != nil {
					t.Errorf("font %s is unavailable in %s: %v", record.ID, level, fontErr)
				}
			} else if err == nil {
				t.Errorf("reference or other level's asset %s was loaded in %s", record.ID, level)
			}
		}
	}
	hasAcceptedVisual := slices.ContainsFunc(manifest.Records, func(record content.ManifestRecord) bool {
		return record.Kind == "visual" && record.Status == content.AssetAccepted
	})
	hasAcceptedFont := slices.ContainsFunc(manifest.Records, func(record content.ManifestRecord) bool {
		return record.Kind == "font" && record.Status == content.AssetAccepted
	})
	if (len(native.loads) != 0) != hasAcceptedVisual || (native.fontLoads != 0) != hasAcceptedFont {
		t.Fatal("native media acquisition did not match accepted graphics delivery")
	}
}

func TestProductionDefaultsToRelease(t *testing.T) {
	root, err := os.OpenRoot("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	filesystem := root.FS()
	manifest, err := content.GenerateManifest(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	// A proxy in the place of a delivered picture must fail before native acquisition.
	index := slices.IndexFunc(manifest.Records, func(record content.ManifestRecord) bool { return record.ID == "bg-quay-back" })
	if index < 0 || manifest.Records[index].Status != content.AssetAccepted {
		t.Fatal("missing accepted quay backdrop for the default-mode boundary")
	}
	manifest.Records[index] = content.ManifestRecord{ID: "bg-quay-back", Kind: "visual", Status: content.AssetProxy}

	_, err = New(t.Context(), filesystem, manifest, func() uint64 { return 1 }, nil)

	if !errors.Is(err, content.ErrFinalMediaMissing) || !content.ErrInvalid.Has(err) {
		t.Fatalf("default loader accepted a substituted proxy before native acquisition: %v", err)
	}
}
