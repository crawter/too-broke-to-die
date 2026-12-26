// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSubjectBoundsFollowsFaintCoverage(t *testing.T) {
	for _, test := range []struct {
		name          string
		strong, faint []image.Point
		want          image.Rectangle
	}{
		{name: "connected edges of separate subjects", strong: []image.Point{{X: 1, Y: 12}, {X: 5, Y: 12}}, faint: []image.Point{{X: 0, Y: 12}, {X: -1, Y: 13}, {X: 6, Y: 11}, {X: 8, Y: 10}, {X: 9, Y: 11}}, want: image.Rect(-1, 11, 7, 14)},
		{name: "faint path inside the combined bounds", strong: []image.Point{{X: 1, Y: 11}, {X: 6, Y: 14}}, faint: []image.Point{{X: 1, Y: 12}, {X: 2, Y: 13}, {X: 2, Y: 14}, {X: 2, Y: 15}}, want: image.Rect(1, 11, 7, 16)},
		{name: "disconnected entirely faint paint", faint: []image.Point{{X: -2, Y: 11}, {X: 5, Y: 16}}, want: image.Rect(-2, 11, 6, 17)},
		{name: "empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			pixels := image.NewNRGBA(image.Rect(-3, 10, 10, 20))
			for _, point := range test.strong {
				pixels.SetNRGBA(point.X, point.Y, color.NRGBA{A: 9})
			}
			for _, point := range test.faint {
				pixels.SetNRGBA(point.X, point.Y, color.NRGBA{A: 8})
			}

			got := subjectBounds(t.Context(), pixels, true, unlimitedFaintReach)

			if got != test.want {
				t.Errorf("crop = %v; want %v", got, test.want)
			}
		})
	}
}

func TestSubjectBoundsLimitsJoinedScreenHaze(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 20, 15))
	pixels.SetNRGBA(3, 2, color.NRGBA{A: 255})
	for i := range 11 {
		pixels.SetNRGBA(4+i, 3+i, color.NRGBA{A: 8})
	}
	pixels.SetNRGBA(1, 2, color.NRGBA{A: 8})

	limited := subjectBounds(t.Context(), pixels, true, screenHazeReach)
	ordinary := subjectBounds(t.Context(), pixels, true, unlimitedFaintReach)

	if limited != image.Rect(3, 2, 12, 11) {
		t.Errorf("screen haze crop = %v; want (3,2)-(12,11)", limited)
	}
	if ordinary != image.Rect(3, 2, 15, 14) {
		t.Errorf("ordinary crop = %v; want (3,2)-(15,14)", ordinary)
	}
}

func TestPrepareCutoutRetainsNonzero16BitAlpha(t *testing.T) {
	source := image.NewNRGBA64(image.Rect(0, 0, 8, 6))
	source.SetNRGBA64(3, 2, color.NRGBA64{R: 0x7500, A: 0xffff})
	source.SetNRGBA64(2, 3, color.NRGBA64{R: 0x7500, A: 1})
	sidecar := pictureSidecar{Cutout: true, Background: "#FFFFFF", LogicalWidth: 70, LogicalHeight: 30}
	key, err := sidecar.key()
	if err != nil {
		t.Fatal(err)
	}

	prepared, err := preparePicture(t.Context(), source, sidecar, key, unlimitedFaintReach)
	if err != nil {
		t.Fatal(err)
	}

	if got := prepared.Bounds(); got != image.Rect(2, 2, 4, 4) {
		t.Errorf("bounds = %v; want (2,2)-(4,4)", got)
	}
	if got := prepared.NRGBAAt(2, 3); got != (color.NRGBA{R: 0x75, A: 1}) {
		t.Errorf("faint pixel = %v; want red 117 at alpha 1", got)
	}
}

func TestPrepareLargeIndexedCutoutWithoutExpandingCanvas(t *testing.T) {
	const width, height = 4096, 128
	paint := color.RGBA{R: 110, G: 81, B: 49, A: 255}
	detail := color.NRGBA{R: 175, G: 80, B: 32, A: 94}
	source := image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{paint, color.NRGBA{}, detail})
	for y := 16; y < 18; y++ {
		for x := 16; x < 18; x++ {
			source.SetColorIndex(x, y, 1)
			source.SetColorIndex(x+4, y, 2)
		}
	}
	sidecar := pictureSidecar{Cutout: true, Background: "#FFFFFF", LogicalWidth: 70, LogicalHeight: 30}
	key, err := sidecar.key()
	if err != nil {
		t.Fatal(err)
	}

	prepared, err := preparePicture(t.Context(), source, sidecar, key, unlimitedFaintReach)
	if err != nil {
		t.Fatal(err)
	}
	allocations := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			if _, err := preparePicture(b.Context(), source, sidecar, key, unlimitedFaintReach); err != nil {
				b.Fatal(err)
			}
		}
	})

	if got := prepared.Bounds().Size(); got != image.Pt(2048, 64) {
		t.Errorf("prepared size = %v; want (2048,64)", got)
	}
	if got := prepared.NRGBAAt(8, 8); got.A != 0 {
		t.Errorf("prepared opening has alpha %d; want 0", got.A)
	}
	if got := prepared.NRGBAAt(10, 8); got != detail {
		t.Errorf("prepared translucent detail = %v; want %v", got, detail)
	}
	if allocations.N == 0 || allocations.AllocedBytesPerOp() >= width*height*4 {
		t.Errorf("preparation allocated %d bytes per operation; must not expand the full indexed canvas", allocations.AllocedBytesPerOp())
	}
}

func TestRegisterScheduledPictureRejectsUnprocessedDelivery(t *testing.T) {
	const stem = "content/art/fixture-picture"
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, rgbaPicture{image.NewNRGBA(image.Rect(0, 0, 2, 3))}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		remove string
		stale  bool
		want   error
	}{
		{name: "processed"},
		{name: "missing picture", remove: stem + ".png", want: ErrFinalMediaMissing},
		{name: "omitted authoring sidecar", remove: stem + ".json", want: ErrSourceOmitted},
		{name: "stale sidecar", stale: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{stem + ".png": {Data: encoded.Bytes()}}
			digest := fmt.Sprintf("%x", sha256.Sum256(encoded.Bytes()))
			if tc.stale {
				digest = strings.Repeat("0", 64)
			}
			putJSON(t, files, stem+".json", pictureSidecar{Cutout: true, Background: "#FFFFFF", LogicalWidth: 18, LogicalHeight: 24, SHA256: digest})
			delete(files, tc.remove)
			record := ManifestRecord{ID: "fixture-picture", Kind: "visual", Status: AssetAccepted, Final: true}

			err := registerScheduledPicture(t.Context(), files, &record)

			if tc.stale {
				if !ErrInvalid.Has(err) {
					t.Fatalf("stale sidecar accepted: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want == nil && (record.ExportPath != stem+".png" || record.File == nil || record.File.SHA256 != digest || record.Measurements == nil || *record.Measurements != (ImageMeasurements{Width: 2, Height: 3}) || record.VisualHandoff == nil || record.VisualHandoff.LogicalWidth != 18 || record.VisualHandoff.LogicalHeight != 24) {
				t.Fatalf("incomplete processed delivery: %+v", record)
			}
		})
	}
}

func TestDeliveredPictures(t *testing.T) {
	expected := map[string]pictureSidecar{
		"bg-annex-ward-back.png":          {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-closing-seal-back.png":        {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-counting-house-gate-back.png": {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-hall-back.png":                {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-loft-back.png":                {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-pier-back.png":                {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-pumps-back.png":               {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-quay-back.png":                {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-stairs-back.png":              {LogicalWidth: 1920, LogicalHeight: 720},
		"bg-vault-back.png":               {LogicalWidth: 1920, LogicalHeight: 720},
		"char-ansel-sheet.png":            {Cutout: true, Background: "#000000", LogicalWidth: 70, LogicalHeight: 126},
		"char-bailiff-set.png":            {Cutout: true, Background: "#FFFFFF", LogicalWidth: 82, LogicalHeight: 149},
		"char-quay-worker.png":            {Cutout: true, Background: "#FFFFFF", LogicalWidth: 80, LogicalHeight: 149},
		"char-rook-sheet.png":             {Cutout: true, Background: "#FFFFFF", LogicalWidth: 108, LogicalHeight: 158},
		"char-sol-sheet.png":              {Cutout: true, Background: "#000000", LogicalWidth: 80, LogicalHeight: 144},
		"item-crate-sealed.png":           {Cutout: true, Background: "#000000", LogicalWidth: 90, LogicalHeight: 90},
		"ui-card-paper.png":               {LogicalWidth: 800, LogicalHeight: 520},
		"terrain-quay.png":                {Cutout: true, Background: "#00FF00", LogicalWidth: 288, LogicalHeight: 63, CleanGreenFringe: true},
		"terrain-stairs.png":              {Cutout: true, Background: "#FFFFFF", LogicalWidth: 288, LogicalHeight: 54},
		"terrain-loft.png":                {Cutout: true, Background: "#FFFFFF", LogicalWidth: 288, LogicalHeight: 54},
		"terrain-pier.png":                {Cutout: true, Background: "#FFFFFF", LogicalWidth: 288, LogicalHeight: 63},
		"terrain-hall.png":                {Cutout: true, Background: "#00FF00", LogicalWidth: 288, LogicalHeight: 54, CleanGreenFringe: true},
		"terrain-dropthrough.png":         {Cutout: true, Background: "#FFFFFF", LogicalWidth: 216, LogicalHeight: 18},
		"char-sol-core.png":               {Cutout: true, Background: "#000000", LogicalWidth: 68, LogicalHeight: 92},
		"char-rook-core.png":              {Cutout: true, Background: "#000000", LogicalWidth: 78, LogicalHeight: 99},
		"char-bailiff-core.png":           {Cutout: true, Background: "#000000", LogicalWidth: 67, LogicalHeight: 96},
		"char-ansel-core.png":             {Cutout: true, Background: "#000000", LogicalWidth: 61, LogicalHeight: 80},
		"char-wren-sheet.png":             {Cutout: true, Background: "#000000", LogicalWidth: 76, LogicalHeight: 140},
		"char-hale-sheet.png":             {Cutout: true, Background: "#000000", LogicalWidth: 65, LogicalHeight: 149},
		"char-thessaly-sheet.png":         {Cutout: true, Background: "#000000", LogicalWidth: 74, LogicalHeight: 144},
		"char-hall-clerk.png":             {Cutout: true, Background: "#000000", LogicalWidth: 71, LogicalHeight: 140},
		"char-annex-nurse.png":            {Cutout: true, Background: "#00FF00", LogicalWidth: 78, LogicalHeight: 99, CleanGreenFringe: true, CleanRedFringe: true},
		"item-console-registry.png":       {Cutout: true, Background: "#000000", LogicalWidth: 57, LogicalHeight: 90},
		"item-weight-block.png":           {Cutout: true, Background: "#FFFFFF", LogicalWidth: 90, LogicalHeight: 90},
		"item-switch.png":                 {Cutout: true, Background: "#00FF00", LogicalWidth: 45, LogicalHeight: 72, CleanGreenFringe: true},
		"item-tally-chest.png":            {Cutout: true, Background: "#000000", LogicalWidth: 72, LogicalHeight: 72},
		"item-gate-service-pier.png":      {Cutout: true, Background: "#00FF00", LogicalWidth: 81, LogicalHeight: 225, CleanGreenFringe: true},
		"item-gate-pier.png":              {Cutout: true, Background: "#FFFFFF", LogicalWidth: 230, LogicalHeight: 500},
		"concept-quay-l1.png":             {LogicalWidth: 1280, LogicalHeight: 720},
		"char-sol-arm-tarnished.png":      {Cutout: true, Background: "#FFFFFF", LogicalWidth: 24, LogicalHeight: 54},
		"char-sol-leg-tarnished.png":      {Cutout: true, Background: "#FFFFFF", LogicalWidth: 25, LogicalHeight: 58},
		"char-rook-arm.png":               {Cutout: true, Background: "#000000", LogicalWidth: 28, LogicalHeight: 61},
		"char-rook-leg-pale.png":          {Cutout: true, Background: "#000000", LogicalWidth: 28, LogicalHeight: 65},
		"char-rook-leg-dark.png":          {Cutout: true, Background: "#FFFFFF", LogicalWidth: 28, LogicalHeight: 65},
		"prop-rook-hook.png":              {Cutout: true, Background: "#000000", LogicalWidth: 29, LogicalHeight: 66},
		"char-bailiff-arm.png":            {Cutout: true, Background: "#000000", LogicalWidth: 25, LogicalHeight: 55},
		"char-bailiff-leg.png":            {Cutout: true, Background: "#FFFFFF", LogicalWidth: 27, LogicalHeight: 58},
		"char-ansel-leg.png":              {Cutout: true, Background: "#FFFFFF", LogicalWidth: 24, LogicalHeight: 52},
		"char-ansel-down.png":             {Cutout: true, Background: "#FFFFFF", LogicalWidth: 126, LogicalHeight: 40},
		"item-terminal-seal.png":          {Cutout: true, Background: "#FFFFFF", LogicalWidth: 59, LogicalHeight: 94},
		"item-weight-plate.png":           {Cutout: true, Background: "#FFFFFF", LogicalWidth: 135, LogicalHeight: 18},
		"item-tally-projectile.png":       {Cutout: true, Background: "#FFFFFF", LogicalWidth: 18, LogicalHeight: 18},
		"item-target-marked.png":          {Cutout: true, Background: "#FFFFFF", LogicalWidth: 51, LogicalHeight: 153},
		"item-gate-toll.png":              {Cutout: true, Background: "#FFFFFF", LogicalWidth: 110, LogicalHeight: 225},
		"clue-lock-plate-insert.png":      {Cutout: true, Background: "#FFFFFF", LogicalWidth: 72, LogicalHeight: 42},
		"prop-emergency-release.png":      {Cutout: true, Background: "#FFFFFF", LogicalWidth: 63, LogicalHeight: 108},
		"item-relay.png":                  {Cutout: true, Background: "#FFFFFF", LogicalWidth: 52, LogicalHeight: 90},
		"item-pickup-medical.png":         {Cutout: true, Background: "#FFFFFF", LogicalWidth: 57, LogicalHeight: 45},
		"item-rail-cart.png":              {Cutout: true, Background: "#00FF00", LogicalWidth: 225, LogicalHeight: 113, CleanGreenFringe: true},
		"prop-counter.png":                {Cutout: true, Background: "#FFFFFF", LogicalWidth: 164, LogicalHeight: 90},
		"item-seal-panel.png":             {Cutout: true, Background: "#FFFFFF", LogicalWidth: 110, LogicalHeight: 180},
		"item-archive-reader.png":         {Cutout: true, Background: "#FFFFFF", LogicalWidth: 92, LogicalHeight: 127},
		"item-offering-niche.png":         {Cutout: true, Background: "#FFFFFF", LogicalWidth: 130, LogicalHeight: 90},
		"item-interlock-arm.png":          {Cutout: true, Background: "#FFFFFF", LogicalWidth: 180, LogicalHeight: 40},
	}
	root, err := os.OpenRoot("../../../content/art")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	art := root.FS()

	err = visitPictures(t.Context(), art, func(_ context.Context, name string) error {
		want, scheduled := expected[name]
		delete(expected, name)
		t.Run(name, func(t *testing.T) {
			checkDeliveredPicture(t, art, name, want, scheduled)
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for name := range expected {
		t.Errorf("missing delivered picture %s", name)
	}
}

func checkDeliveredPicture(t *testing.T, art fs.FS, name string, want pictureSidecar, scheduled bool) {
	t.Helper()
	var sidecar pictureSidecar
	metadata := strings.TrimSuffix(name, path.Ext(name)) + ".json"
	if err := readLevelDocument(t.Context(), art, metadata, &sidecar); err != nil {
		t.Fatal(err)
	}
	key, err := sidecar.key()
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(art, name)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 26 || data[24] != 8 || data[25] != 6 {
		t.Fatal("expected 8-bit RGBA PNG")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width <= 0 || config.Height <= 0 || max(config.Width, config.Height) > 2048 {
		t.Fatalf("invalid delivered dimensions: %dx%d", config.Width, config.Height)
	}

	pixels, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	if digest := fmt.Sprintf("%x", sha256.Sum256(data)); sidecar.SHA256 != digest {
		t.Errorf("SHA-256 = %q; want %s", sidecar.SHA256, digest)
	}
	if scheduled {
		want.SHA256 = sidecar.SHA256
		want.Outline = sidecar.Outline
		if sidecar != want {
			t.Errorf("sidecar = %+v; want %+v", sidecar, want)
		}
	}
	mode := screenKeyMode(key)
	var silhouette, painted image.Rectangle
	var visible, transparent bool
	for y := range config.Height {
		for x := range config.Width {
			pixel, ok := color.NRGBAModel.Convert(pixels.At(x, y)).(color.NRGBA)
			if !ok {
				t.Fatal("could not read RGBA pixel")
			}
			visible = visible || pixel.A > 0
			transparent = transparent || pixel.A == 0
			if !sidecar.Cutout {
				continue
			}
			if pixel.A > 0 {
				silhouette = silhouette.Union(image.Rect(x, y, x+1, y+1))
			}
			if pixel.A >= 128 {
				painted = painted.Union(image.Rect(x, y, x+1, y+1))
			}
			if hasGreenScreenResidue(pixel) {
				t.Fatalf("green-screen residue at (%d, %d): %v", x, y, pixel)
			}
			if pixel.A > 0 && matchesScreenKey(pixel, key, mode) {
				t.Fatalf("declared background is visible at (%d, %d): %v", x, y, pixel)
			}
		}
	}
	if !visible {
		t.Error("picture has no visible subject")
	}
	if sidecar.Cutout && !transparent {
		t.Error("cut-out has no fully transparent pixels")
	}
	landmarkOrigin := silhouette.Min
	if name == "char-annex-nurse.png" {
		landmarkOrigin = checkNurseFringe(t, pixels)
	}
	if sidecar.Cutout {
		landmarkOrigin = checkCutoutBounds(t, name, painted, pixels, landmarkOrigin)
	}
	checkPaintedSilhouette(t, name, silhouette.Size())
	checkOutlinedDetails(t, name, pixels, landmarkOrigin)
	if name == "terrain-loft.png" && silhouette != painted {
		t.Errorf("loft tile silhouette %v extends beyond its paint %v", silhouette, painted)
	}
}

func checkCutoutBounds(t *testing.T, name string, painted image.Rectangle, pixels image.Image, measuredOrigin image.Point) image.Point {
	t.Helper()
	type cutoutBounds struct {
		painted        image.Rectangle
		canvas         image.Rectangle
		landmarkOrigin image.Point
	}
	// Landmarks use the same painted features before and after a crop. Their
	// recorded origin may differ from the first nonzero alpha in the export.
	expected := map[string]cutoutBounds{
		"char-annex-nurse.png":       {painted: image.Rect(7, 9, 636, 1173), canvas: image.Rect(0, 0, 641, 1182), landmarkOrigin: image.Pt(7, 9)},
		"char-ansel-core.png":        {painted: image.Rect(1, 9, 580, 1371), canvas: image.Rect(0, 0, 580, 1371), landmarkOrigin: image.Pt(0, 0)},
		"char-ansel-down.png":        {painted: image.Rect(0, 0, 1644, 528), canvas: image.Rect(0, 0, 1644, 528), landmarkOrigin: image.Pt(0, 0)},
		"char-ansel-leg.png":         {painted: image.Rect(0, 0, 391, 1214), canvas: image.Rect(0, 0, 391, 1214), landmarkOrigin: image.Pt(0, 0)},
		"char-ansel-sheet.png":       {painted: image.Rect(0, 1, 384, 1264), canvas: image.Rect(0, 0, 384, 1264), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-arm.png":       {painted: image.Rect(0, 0, 466, 1337), canvas: image.Rect(0, 0, 466, 1337), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-core.png":      {painted: image.Rect(1, 0, 595, 1462), canvas: image.Rect(0, 0, 595, 1462), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-leg.png":       {painted: image.Rect(0, 0, 413, 1344), canvas: image.Rect(0, 0, 413, 1344), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-set.png":       {painted: image.Rect(0, 0, 454, 1425), canvas: image.Rect(0, 0, 454, 1425), landmarkOrigin: image.Pt(0, 0)},
		"char-hale-sheet.png":        {painted: image.Rect(1, 1, 383, 1447), canvas: image.Rect(0, 0, 383, 1447), landmarkOrigin: image.Pt(0, 0)},
		"char-hall-clerk.png":        {painted: image.Rect(1, 1, 342, 1308), canvas: image.Rect(0, 0, 342, 1308), landmarkOrigin: image.Pt(0, 0)},
		"char-quay-worker.png":       {painted: image.Rect(0, 0, 490, 1354), canvas: image.Rect(0, 0, 490, 1354), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-arm.png":          {painted: image.Rect(0, 0, 351, 1321), canvas: image.Rect(0, 0, 351, 1322), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-core.png":         {painted: image.Rect(0, 0, 513, 1419), canvas: image.Rect(0, 0, 513, 1419), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-leg-dark.png":     {painted: image.Rect(0, 0, 471, 1236), canvas: image.Rect(0, 0, 471, 1236), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-leg-pale.png":     {painted: image.Rect(0, 0, 423, 1314), canvas: image.Rect(0, 0, 423, 1314), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-sheet.png":        {painted: image.Rect(0, 0, 569, 1386), canvas: image.Rect(0, 0, 569, 1386), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-arm-tarnished.png": {painted: image.Rect(0, 0, 299, 1348), canvas: image.Rect(0, 0, 299, 1348), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-core.png":          {painted: image.Rect(1, 0, 540, 1335), canvas: image.Rect(0, 0, 541, 1335), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-leg-tarnished.png": {painted: image.Rect(0, 0, 401, 1312), canvas: image.Rect(0, 0, 401, 1312), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-sheet.png":         {painted: image.Rect(0, 1, 458, 1291), canvas: image.Rect(0, 0, 458, 1292), landmarkOrigin: image.Pt(0, 0)},
		"char-thessaly-sheet.png":    {painted: image.Rect(0, 0, 417, 1432), canvas: image.Rect(0, 0, 418, 1433), landmarkOrigin: image.Pt(0, 0)},
		"char-wren-sheet.png":        {painted: image.Rect(0, 0, 402, 1296), canvas: image.Rect(0, 0, 403, 1296), landmarkOrigin: image.Pt(0, 0)},
		"clue-lock-plate-insert.png": {painted: image.Rect(0, 0, 1676, 684), canvas: image.Rect(0, 0, 1676, 684), landmarkOrigin: image.Pt(0, 0)},
		"item-archive-reader.png":    {painted: image.Rect(0, 0, 785, 947), canvas: image.Rect(0, 0, 785, 947), landmarkOrigin: image.Pt(0, 0)},
		"item-console-registry.png":  {painted: image.Rect(0, 0, 596, 1179), canvas: image.Rect(0, 0, 596, 1179), landmarkOrigin: image.Pt(0, 0)},
		"item-crate-sealed.png":      {painted: image.Rect(0, 0, 861, 607), canvas: image.Rect(0, 0, 861, 607), landmarkOrigin: image.Pt(0, 0)},
		"item-gate-pier.png":         {painted: image.Rect(0, 0, 829, 1596), canvas: image.Rect(0, 0, 829, 1596), landmarkOrigin: image.Pt(0, 0)},
		"item-gate-service-pier.png": {painted: image.Rect(3, 4, 638, 1968), canvas: image.Rect(0, 0, 647, 1979), landmarkOrigin: image.Pt(0, -4)},
		"item-gate-toll.png":         {painted: image.Rect(0, 0, 759, 1490), canvas: image.Rect(0, 0, 759, 1490), landmarkOrigin: image.Pt(0, 0)},
		"item-interlock-arm.png":     {painted: image.Rect(0, 0, 2048, 433), canvas: image.Rect(0, 0, 2048, 433), landmarkOrigin: image.Pt(0, 0)},
		"item-offering-niche.png":    {painted: image.Rect(0, 0, 946, 659), canvas: image.Rect(0, 0, 946, 659), landmarkOrigin: image.Pt(0, 0)},
		"item-pickup-medical.png":    {painted: image.Rect(0, 0, 981, 822), canvas: image.Rect(0, 0, 981, 822), landmarkOrigin: image.Pt(0, 0)},
		"item-rail-cart.png":         {painted: image.Rect(7, 3, 1972, 621), canvas: image.Rect(0, 0, 1980, 624), landmarkOrigin: image.Pt(-91, -58)},
		"item-relay.png":             {painted: image.Rect(0, 0, 704, 950), canvas: image.Rect(0, 0, 704, 950), landmarkOrigin: image.Pt(0, 0)},
		"item-seal-panel.png":        {painted: image.Rect(0, 0, 1121, 870), canvas: image.Rect(0, 0, 1121, 870), landmarkOrigin: image.Pt(0, 0)},
		"item-switch.png":            {painted: image.Rect(6, 4, 600, 953), canvas: image.Rect(0, 0, 604, 962), landmarkOrigin: image.Pt(-280, -224)},
		"item-tally-chest.png":       {painted: image.Rect(0, 0, 795, 694), canvas: image.Rect(0, 0, 795, 694), landmarkOrigin: image.Pt(0, 0)},
		"item-tally-projectile.png":  {painted: image.Rect(0, 0, 680, 754), canvas: image.Rect(0, 0, 680, 754), landmarkOrigin: image.Pt(0, 0)},
		"item-target-marked.png":     {painted: image.Rect(0, 0, 525, 955), canvas: image.Rect(0, 0, 525, 955), landmarkOrigin: image.Pt(0, 0)},
		"item-terminal-seal.png":     {painted: image.Rect(0, 0, 544, 1145), canvas: image.Rect(0, 0, 544, 1145), landmarkOrigin: image.Pt(0, 0)},
		"item-weight-block.png":      {painted: image.Rect(0, 0, 767, 725), canvas: image.Rect(0, 0, 767, 725), landmarkOrigin: image.Pt(0, 0)},
		"item-weight-plate.png":      {painted: image.Rect(0, 0, 1928, 242), canvas: image.Rect(0, 0, 1928, 242), landmarkOrigin: image.Pt(0, 0)},
		"prop-counter.png":           {painted: image.Rect(0, 0, 1330, 662), canvas: image.Rect(0, 0, 1330, 662), landmarkOrigin: image.Pt(0, 0)},
		"prop-emergency-release.png": {painted: image.Rect(0, 0, 751, 1004), canvas: image.Rect(0, 0, 751, 1004), landmarkOrigin: image.Pt(0, 0)},
		"prop-rook-hook.png":         {painted: image.Rect(0, 0, 668, 867), canvas: image.Rect(0, 0, 668, 867), landmarkOrigin: image.Pt(0, 0)},
		"terrain-dropthrough.png":    {painted: image.Rect(0, 0, 2016, 155), canvas: image.Rect(0, 0, 2016, 155), landmarkOrigin: image.Pt(0, 0)},
		"terrain-hall.png":           {painted: image.Rect(11, 6, 2041, 401), canvas: image.Rect(0, 0, 2048, 404), landmarkOrigin: image.Pt(-29, -139)},
		// The rectangular loft tile retains one transparent row below its paint.
		"terrain-loft.png":   {painted: image.Rect(0, 0, 2048, 362), canvas: image.Rect(0, 0, 2048, 363), landmarkOrigin: image.Pt(0, 0)},
		"terrain-pier.png":   {painted: image.Rect(0, 0, 1799, 476), canvas: image.Rect(0, 0, 1799, 476), landmarkOrigin: image.Pt(0, 0)},
		"terrain-quay.png":   {painted: image.Rect(4, 4, 1820, 347), canvas: image.Rect(0, 0, 1823, 356), landmarkOrigin: image.Pt(-29, -243)},
		"terrain-stairs.png": {painted: image.Rect(0, 0, 2048, 312), canvas: image.Rect(0, 0, 2048, 312), landmarkOrigin: image.Pt(0, 0)},
	}
	canvas := pixels.Bounds()
	want, ok := expected[name]
	if !ok || painted.Empty() || painted != want.painted || canvas != want.canvas {
		rebasedOrigin := want.landmarkOrigin.Add(painted.Min.Sub(want.painted.Min))
		t.Errorf("%s: painted bounds %v, canvas bounds %v, landmark origin %v (measured %v, rebased to paint %v); want painted bounds %v and canvas bounds %v",
			name, painted, canvas, want.landmarkOrigin, measuredOrigin, rebasedOrigin, want.painted, want.canvas)
	}
	if !ok {
		return measuredOrigin
	}

	switch name {
	case "char-annex-nurse.png", "item-gate-service-pier.png", "item-rail-cart.png", "item-switch.png", "terrain-hall.png", "terrain-quay.png":
		checkRestoredCutout(t, pixels, 8)
	case "char-hale-sheet.png", "char-sol-core.png", "char-sol-sheet.png", "char-thessaly-sheet.png", "item-gate-pier.png", "prop-counter.png":
		checkRestoredCutout(t, pixels, 0)
	}
	return want.landmarkOrigin
}

func TestRestoredCutoutsFromOriginalPaintings(t *testing.T) {
	// Source-space landmarks lie inside the inspected subjects, near extremities
	// where possible. The margin probes are in the blank field, not on the rim.
	for _, fixture := range []struct {
		export, source string
		reach          int
		paint          []image.Point
		margin         image.Point
		rim            image.Rectangle
		subjectWindow  image.Rectangle
	}{
		{
			export: "char-annex-nurse", source: "char-annex-nurse", reach: 8,
			paint:  []image.Point{{X: 513, Y: 97}, {X: 321, Y: 910}, {X: 809, Y: 1216}}, // curl, hand, boot
			margin: image.Pt(150, 650),
			rim:    image.Rect(505, 80, 529, 113),
		},
		{
			export: "char-hale-sheet", source: "char-hale-sheet",
			paint:  []image.Point{{X: 473, Y: 34}, {X: 340, Y: 817}, {X: 345, Y: 1432}}, // hair, hanging hand, toe
			margin: image.Pt(855, 760),
			rim:    image.Rect(455, 17, 480, 43),
		},
		{
			export: "char-sol-core", source: "char-sol-core",
			paint:  []image.Point{{X: 473, Y: 100}, {X: 700, Y: 606}, {X: 405, Y: 1402}}, // curls, scarf tip, hip collar
			margin: image.Pt(150, 750),
			rim:    image.Rect(461, 80, 478, 108),
		},
		{
			export: "char-sol-sheet", source: "char-sol-sheet",
			paint:  []image.Point{{X: 457, Y: 125}, {X: 694, Y: 776}, {X: 285, Y: 1382}}, // curls, fingers, boot
			margin: image.Pt(836, 900),
			rim:    image.Rect(451, 103, 468, 135),
		},
		{
			export: "char-thessaly-sheet", source: "char-thessaly-sheet",
			paint:  []image.Point{{X: 495, Y: 58}, {X: 398, Y: 144}, {X: 670, Y: 690}}, // hair, spectacles, apron tie
			margin: image.Pt(170, 770),
			rim:    image.Rect(484, 35, 499, 69),
		},
		{
			export: "item-gate-service-pier", source: "item-gate-service-pier", reach: 8,
			paint:  []image.Point{{X: 73, Y: 70}, {X: 375, Y: 410}, {X: 680, Y: 2004}}, // top rail, center bar, bottom rail
			margin: image.Pt(20, 1000),
			rim:    image.Rect(340, 50, 400, 83),
		},
		{
			export: "item-rail-cart", source: "item-rail-cart", reach: 8,
			paint:  []image.Point{{X: 125, Y: 300}, {X: 2005, Y: 93}, {X: 1570, Y: 673}}, // deck lip, end stop, wheel rim
			margin: image.Pt(1000, 45),
			rim:    image.Rect(1955, 47, 2025, 105),
		},
		{
			export: "item-switch", source: "item-switch", reach: 8,
			paint:  []image.Point{{X: 359, Y: 239}, {X: 852, Y: 325}, {X: 355, Y: 1160}}, // plate bevel, lever knob, base
			margin: image.Pt(130, 700),
			rim:    image.Rect(492, 216, 550, 246),
			// Pin the plate's source window, including the faint coverage at its
			// foot, separately from the haze beyond the silhouette.
			subjectWindow: image.Rect(280, 224, 884, 1186),
		},
		{
			export: "terrain-hall", source: "terrain-hall", reach: 8,
			paint:  []image.Point{{X: 46, Y: 180}, {X: 1100, Y: 168}, {X: 2126, Y: 550}}, // left seam, cap, right seam
			margin: image.Pt(1100, 84),
			rim:    image.Rect(1030, 130, 1130, 190),
		},
		{
			export: "terrain-quay", source: "terrain-quay", reach: 8,
			paint:  []image.Point{{X: 38, Y: 291}, {X: 942, Y: 261}, {X: 1843, Y: 594}}, // left seam, cap, right seam
			margin: image.Pt(900, 175),
			rim:    image.Rect(900, 230, 965, 280),
		},
		{
			export: "item-gate-pier", source: "item-gate-pier-repaint",
			paint:  []image.Point{{X: 428, Y: 107}, {X: 425, Y: 1082}, {X: 34, Y: 1666}}, // capstone, boarding, jamb foot
			margin: image.Pt(420, 1770),
			rim:    image.Rect(395, 85, 455, 122),
		},
		{
			export: "prop-counter", source: "prop-counter-repaint",
			paint:  []image.Point{{X: 191, Y: 173}, {X: 839, Y: 337}, {X: 1459, Y: 782}}, // worktop, brass strap, plinth
			margin: image.Pt(830, 875),
			rim:    image.Rect(560, 128, 650, 164),
		},
	} {
		t.Run(fixture.export, func(t *testing.T) {
			name, metadata := fixture.export+".png", fixture.export+".json"
			art := os.DirFS("../../../content/art")
			source := readPictureTestFile(t, os.DirFS("testdata/paintings"), fixture.source+".png")
			delivered := readPictureTestFile(t, art, name)
			recorded := readPictureTestFile(t, art, metadata)
			var sidecar pictureSidecar
			if err := json.Unmarshal(recorded, &sidecar); err != nil {
				t.Fatal(err)
			}
			if !sidecar.Cutout || sidecar.SHA256 == "" || bytes.Equal(source, delivered) {
				t.Fatal("expected an original painting and a separate prepared cut-out with a recorded hash")
			}
			original := decodeTestPainting(t, source)
			extracted := extractTestPainting(t, original, sidecar)
			crop := measureConnectedCrop(extracted, fixture.reach)
			if window := fixture.subjectWindow; !window.Empty() {
				if !window.In(extracted.Bounds()) || !crop.In(window) {
					t.Fatalf("inspected subject window %v does not contain source paint crop %v within canvas %v", window, crop, extracted.Bounds())
				}
				if tight := measureConnectedCrop(extracted.SubImage(window), fixture.reach); tight != window {
					t.Fatalf("inspected subject window %v is not tight to the source paint %v", window, tight)
				}
				crop = window
			}
			want := referencePaintingCrop(extracted, crop, fixture.reach)
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := root.MkdirAll(pictureDirectory, 0755); err != nil {
				t.Fatal(err)
			}
			picturePath, sidecarPath := path.Join(pictureDirectory, name), path.Join(pictureDirectory, metadata)
			writePictureTestFile(t, root, picturePath, source)
			writePictureTestFile(t, root, sidecarPath, recorded)

			if err := ProcessPictures(t.Context(), root); err != nil {
				t.Fatal(err)
			}

			if crop == extracted.Bounds() || fixture.margin.In(crop) {
				t.Errorf("source crop %v did not remove the blank field at %v", crop, fixture.margin)
			}
			for _, point := range fixture.paint {
				if !point.In(crop) || extracted.NRGBAAt(point.X, point.Y).A < 128 {
					t.Errorf("source feature at %v not retained in %v", point, crop)
				}
			}
			prepared := readPictureTestFile(t, root.FS(), picturePath)
			preparedSidecar := readPictureTestFile(t, root.FS(), sidecarPath)
			faintRim := fixture.reach > 0 || sidecar.Outline != nil
			projection := paintingProjection{crop: crop, size: referencePaintingSize(crop), reducedOrigin: want.Rect.Min}
			check := func(t *testing.T, data []byte) {
				t.Helper()
				got := decodeTestPainting(t, data)
				if fixture.reach > 0 {
					checkSourceAlphaRim(t, original, got, fixture.rim, projection)
				} else {
					checkSourcePaintRim(t, original, got, fixture.rim, projection, sidecar.Outline != nil)
				}
				checkOriginalPaintingPixels(t, want, got, faintRim)
			}
			t.Run("regenerated", func(t *testing.T) { check(t, prepared) })
			t.Run("delivered", func(t *testing.T) { check(t, delivered) })
			checkPictureRepeat(t, root, picturePath, sidecarPath, prepared, preparedSidecar, sidecar.Outline)
		})
	}
}

// extractTestPainting applies only the declared matte and fringe treatment, not
// preparation's crop or resize. The original canvas remains in source coordinates.
func extractTestPainting(t *testing.T, original *image.NRGBA, sidecar pictureSidecar) *image.NRGBA {
	t.Helper()
	pixels := &image.NRGBA{Pix: slices.Clone(original.Pix), Stride: original.Stride, Rect: original.Rect}
	if sidecar.Outline != nil {
		key, err := sidecar.key()
		if err != nil {
			t.Fatal(err)
		}
		if err := sidecar.Outline.apply(t.Context(), pixels, key); err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	if sidecar.CleanRedFringe {
		correctRedFringe(t.Context(), pixels)
	}
	if sidecar.CleanGreenFringe {
		correctGreenFringe(t.Context(), pixels)
	}
	if sidecar.Background == "#FFFFFF" && pixels.Opaque() {
		for y := range pixels.Rect.Dy() {
			for x := range pixels.Rect.Dx() {
				p := pixels.NRGBAAt(x, y)
				if min(p.R, p.G, p.B) >= 239 {
					pixels.SetNRGBA(x, y, color.NRGBA{})
				}
			}
		}
	}
	return pixels
}

func referencePaintingSize(crop image.Rectangle) image.Point {
	const textureLimit = 2048
	if longer := max(crop.Dx(), crop.Dy()); longer > textureLimit {
		return image.Pt(crop.Dx()*textureLimit/longer, crop.Dy()*textureLimit/longer)
	}
	return crop.Size()
}

func referencePaintingCrop(source *image.NRGBA, crop image.Rectangle, reach int) *image.NRGBA {
	size := referencePaintingSize(crop)
	if size != crop.Size() {
		width, height := size.X, size.Y
		reduced := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := range height {
			for x := range width {
				bin := image.Rect(x*crop.Dx()/width, y*crop.Dy()/height, (x+1)*crop.Dx()/width, (y+1)*crop.Dy()/height).Add(crop.Min)
				reduced.SetNRGBA(x, y, referencePaintingAverage(source, bin))
			}
		}
		return reduced.SubImage(measureConnectedCrop(reduced, reach)).(*image.NRGBA)
	}
	return source.SubImage(crop).(*image.NRGBA)
}

func referencePaintingAverage(source *image.NRGBA, bin image.Rectangle) color.NRGBA {
	var sums [3]int
	var alpha int
	for y := bin.Min.Y; y < bin.Max.Y; y++ {
		for x := bin.Min.X; x < bin.Max.X; x++ {
			p := source.NRGBAAt(x, y)
			alpha += int(p.A)
			for i, channel := range [...]uint8{p.R, p.G, p.B} {
				sums[i] += int(channel) * int(p.A)
			}
		}
	}
	if alpha == 0 {
		return color.NRGBA{}
	}
	area := bin.Dx() * bin.Dy()
	coverage := 255
	if alpha < 255*area {
		coverage = max(1, min(254, (alpha+area/2)/area))
	}
	return color.NRGBA{
		R: uint8((sums[0] + alpha/2) / alpha),
		G: uint8((sums[1] + alpha/2) / alpha),
		B: uint8((sums[2] + alpha/2) / alpha),
		A: uint8(coverage),
	}
}

type paintingProjection struct {
	crop          image.Rectangle
	size          image.Point
	reducedOrigin image.Point
}

func (projection paintingProjection) pixel(sourcePoint image.Point) (image.Point, image.Rectangle) {
	if !sourcePoint.In(projection.crop) {
		return image.Pt(-1, -1), image.Rectangle{}
	}
	if projection.size == projection.crop.Size() {
		return sourcePoint.Sub(projection.crop.Min), image.Rectangle{Min: sourcePoint, Max: sourcePoint.Add(image.Pt(1, 1))}
	}

	width, height := projection.crop.Dx(), projection.crop.Dy()
	local := sourcePoint.Sub(projection.crop.Min)
	// Invert the integer bin boundaries of the proportional reduction.
	x := ((local.X+1)*projection.size.X - 1) / width
	y := ((local.Y+1)*projection.size.Y - 1) / height
	bin := image.Rect(x*width/projection.size.X, y*height/projection.size.Y,
		(x+1)*width/projection.size.X, (y+1)*height/projection.size.Y).Add(projection.crop.Min)
	return image.Pt(x, y).Sub(projection.reducedOrigin), bin
}

func checkSourceAlphaRim(t *testing.T, original, export *image.NRGBA, rim image.Rectangle, projection paintingProjection) {
	t.Helper()
	const (
		bodyAlpha = 128
		rimDepth  = 2
	)
	var partial int
	for x := rim.Min.X; x < rim.Max.X; x++ {
		for y := rim.Min.Y; y < rim.Max.Y; y++ {
			if original.NRGBAAt(x, y).A < bodyAlpha {
				continue
			}
			// Follow the painted upper edge outward from its visible body,
			// stopping before any detached specks in the adjoining field.
			for dy := 0; dy <= rimDepth; dy++ {
				point := image.Pt(x, y-dy)
				alpha := original.NRGBAAt(point.X, point.Y).A
				if alpha == 0 {
					break
				}
				if alpha < bodyAlpha {
					partial++
				}
				at, bin := projection.pixel(point)
				if bin.Empty() || !at.In(export.Bounds()) {
					t.Fatalf("source rim pixel %v with alpha %d fell outside the export", point, alpha)
				}
				if bin.Size() != image.Pt(1, 1) {
					alpha = referencePaintingAverage(original, bin).A
				}
				if got := export.NRGBAAt(at.X, at.Y).A; got != alpha {
					t.Fatalf("source rim pixel %v maps to %v with alpha %d; want %d", point, at, got, alpha)
				}
			}
			break
		}
	}
	if partial == 0 {
		t.Fatalf("no partial coverage sampled along the inspected source rim %v", rim)
	}
}

func checkSourcePaintRim(t *testing.T, original, export *image.NRGBA, rim image.Rectangle, projection paintingProjection, traced bool) {
	t.Helper()
	const (
		visibleContrast    = 24
		traceTolerance     = 5
		minimumExportAlpha = 16
	)
	var tolerance int
	if traced {
		// The hand-traced boundary approximates the brush edge at source
		// resolution. Require local coverage without demanding identical AA.
		tolerance = traceTolerance
	}
	var sampled int
	for x := rim.Min.X; x < rim.Max.X; x++ {
		for y := rim.Min.Y; y < rim.Max.Y; y++ {
			p := original.NRGBAAt(x, y)
			contrast := (255 - int(min(p.R, p.G, p.B))) * int(p.A) / 255
			if contrast < visibleContrast {
				continue
			}
			sampled++
			var retained bool
			for offset := 0; offset <= tolerance; offset++ {
				at, _ := projection.pixel(image.Pt(x, y+offset))
				if export.NRGBAAt(at.X, at.Y).A >= minimumExportAlpha {
					retained = true
					break
				}
			}
			if !retained {
				t.Fatalf("painted source rim at (%d,%d) has no export coverage within %d pixels", x, y, tolerance)
			}
			break
		}
	}
	if sampled < rim.Dx()/2 {
		t.Fatalf("inspected source rim %v sampled only %d columns of paint", rim, sampled)
	}
}

func checkOriginalPaintingPixels(t *testing.T, want, got *image.NRGBA, faintRim bool) {
	t.Helper()
	if got.Rect.Size() != want.Rect.Size() {
		t.Fatalf("prepared canvas %v; want the crop of the painting %v", got.Rect.Size(), want.Rect)
	}
	var clearPixel, partialPixel bool
	for y := range want.Rect.Dy() {
		for x := range want.Rect.Dx() {
			source := want.NRGBAAt(want.Rect.Min.X+x, want.Rect.Min.Y+y)
			actual := got.NRGBAAt(x, y)
			clearPixel = clearPixel || source.A == 0
			partialPixel = partialPixel || (source.A > 0 && source.A < 128)
			if actual.A != source.A || (source.A != 0 && actual != source) {
				t.Fatalf("pixel (%d,%d) = %v; want painting pixel %v (source crop %v)", x, y, actual, source, want.Rect)
			}
		}
	}
	if !clearPixel {
		t.Error("cut-out has no transparent surroundings")
	}
	if faintRim && !partialPixel {
		t.Error("cut-out has no low-coverage pixels from the painting's rim")
	}
}

func checkPictureRepeat(t *testing.T, root *os.Root, picturePath, sidecarPath string, prepared, recorded []byte, outline *pictureOutline) {
	t.Helper()
	if err := ProcessPictures(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(prepared, readPictureTestFile(t, root.FS(), picturePath)) || !bytes.Equal(recorded, readPictureTestFile(t, root.FS(), sidecarPath)) {
		t.Fatal("reprocessing with the recorded hash changed the picture or sidecar")
	}

	if outline != nil {
		bounds := decodeTestPainting(t, prepared).Bounds()
		if bounds.Dx() >= outline.Width || bounds.Dy() >= outline.Height {
			return // The source-sized outline cannot be used on this export without its digest.
		}
	}
	var sidecar pictureSidecar
	if err := json.Unmarshal(recorded, &sidecar); err != nil {
		t.Fatal(err)
	}
	sidecar.SHA256 = ""
	cleared, err := json.Marshal(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	writePictureTestFile(t, root, sidecarPath, cleared)
	if err := ProcessPictures(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(prepared, readPictureTestFile(t, root.FS(), picturePath)) || !bytes.Equal(recorded, readPictureTestFile(t, root.FS(), sidecarPath)) {
		t.Fatal("reprocessing without the recorded hash changed the picture or did not restore its sidecar")
	}
}

func readPictureTestFile(t *testing.T, filesystem fs.FS, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(filesystem, name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writePictureTestFile(t *testing.T, root *os.Root, name string, data []byte) {
	t.Helper()
	if err := root.WriteFile(name, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func decodeTestPainting(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if straight, ok := decoded.(*image.NRGBA); ok {
		return straight
	}
	pixels := image.NewNRGBA(decoded.Bounds())
	for y := range pixels.Rect.Dy() {
		for x := range pixels.Rect.Dx() {
			pixel := decoded.At(x, y)
			if straight, ok := pixel.(color.NRGBA); ok {
				pixels.SetNRGBA(x, y, straight)
				continue
			}
			p := color.NRGBA64Model.Convert(pixel).(color.NRGBA64)
			alpha := uint8(p.A >> 8)
			if p.A > 0 && alpha == 0 {
				alpha = 1
			}
			pixels.SetNRGBA(x, y, color.NRGBA{R: uint8(p.R >> 8), G: uint8(p.G >> 8), B: uint8(p.B >> 8), A: alpha})
		}
	}
	return pixels
}

func checkRestoredCutout(t *testing.T, pixels image.Image, reach int) {
	t.Helper()
	crop := measureConnectedCrop(pixels, reach)
	canvas := pixels.Bounds()
	if crop != canvas {
		// A rectangular subject without an alpha-zero pixel may keep one
		// transparent row or column; no other margin belongs in the export.
		strip := (crop.Dx() == canvas.Dx() && crop.Dy()+1 == canvas.Dy()) ||
			(crop.Dy() == canvas.Dy() && crop.Dx()+1 == canvas.Dx())
		if !strip || !crop.In(canvas) || !rectangularPaint(pixels, crop) {
			t.Errorf("canvas %v is not tight to connected subject bounds %v", canvas, crop)
		}
	}
}

func rectangularPaint(pixels image.Image, area image.Rectangle) bool {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			_, _, _, alpha := pixels.At(x, y).RGBA()
			if alpha == 0 {
				return false
			}
		}
	}
	return true
}

func measureConnectedCrop(pixels image.Image, reach int) image.Rectangle {
	// Use a breadth-first wave from stronger paint as an independent check
	// on the delivered crop. Layers also provide the shortest faint path.
	canvas := pixels.Bounds()
	steps := [...]image.Point{{X: -1, Y: -1}, {X: -1}, {X: -1, Y: 1}, {Y: -1}, {Y: 1}, {X: 1, Y: -1}, {X: 1}, {X: 1, Y: 1}}
	alpha := func(point image.Point) uint32 {
		if !point.In(canvas) {
			return 0
		}
		_, _, _, a := pixels.At(point.X, point.Y).RGBA()
		return a / 257
	}
	var visible, strong image.Rectangle
	var queue []image.Point
	distance := make(map[image.Point]int)
	for y := canvas.Min.Y; y < canvas.Max.Y; y++ {
		for x := canvas.Min.X; x < canvas.Max.X; x++ {
			point := image.Pt(x, y)
			a := alpha(point)
			if a == 0 {
				continue
			}
			pixel := image.Rect(x, y, x+1, y+1)
			visible = visible.Union(pixel)
			if a > 8 {
				strong = strong.Union(pixel)
				continue
			}
			for _, step := range steps {
				if alpha(point.Add(step)) > 8 {
					distance[point] = 1
					queue = append(queue, point)
					break
				}
			}
		}
	}
	if strong.Empty() {
		return visible
	}
	full, local := strong, strong
	for i := 0; i < len(queue); i++ {
		point := queue[i]
		pixel := image.Rect(point.X, point.Y, point.X+1, point.Y+1)
		full = full.Union(pixel)
		if distance[point] <= reach {
			local = local.Union(pixel)
		}
		for _, step := range steps {
			neighbor := point.Add(step)
			if a := alpha(neighbor); a == 0 || a > 8 || distance[neighbor] != 0 {
				continue
			}
			distance[neighbor] = distance[point] + 1
			queue = append(queue, neighbor)
		}
	}
	if reach != 0 && !full.In(strong.Inset(-reach)) {
		return local
	}
	return full
}

func checkNurseFringe(t *testing.T, pixels image.Image) image.Point {
	t.Helper()
	cutout, ok := pixels.(*image.NRGBA)
	if !ok {
		t.Fatalf("nurse cut-out decoded as %T; want straight RGBA", pixels)
	}

	// Faint antialiasing pixels can extend past the painted figure and must
	// not shift its landmarks. Still check every pixel for fringe colour.
	var solid image.Rectangle
	for y := cutout.Rect.Min.Y; y < cutout.Rect.Max.Y; y++ {
		for x := cutout.Rect.Min.X; x < cutout.Rect.Max.X; x++ {
			pixel := cutout.NRGBAAt(x, y)
			if hasRedFringe(cutout, x, y, pixel) {
				t.Fatalf("red fringe on nurse at (%d, %d): %v", x, y, pixel)
			}
			if pixel.A >= 128 {
				solid = solid.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if solid.Empty() {
		t.Fatal("nurse has no solid paint")
	}
	return solid.Min
}

func checkOutlinedDetails(t *testing.T, name string, pixels image.Image, origin image.Point) {
	t.Helper()
	landmarks := map[string]struct {
		paint []image.Point
		gaps  []image.Point
	}{
		"char-ansel-sheet.png": {
			paint: []image.Point{image.Pt(100, 110), image.Pt(36, 465), image.Pt(233, 755), image.Pt(260, 1240)},
			gaps:  []image.Point{image.Pt(180, 1180), image.Pt(35, 320)},
		},
		"char-sol-sheet.png": {
			paint: []image.Point{image.Pt(219, 119), image.Pt(233, 213), image.Pt(426, 657), image.Pt(92, 1267), image.Pt(364, 1267)},
			gaps:  []image.Point{image.Pt(198, 1000), image.Pt(320, 110)},
		},
		"item-crate-sealed.png": {
			paint: []image.Point{image.Pt(50, 65), image.Pt(440, 300), image.Pt(815, 550)},
			gaps:  []image.Point{image.Pt(240, 12), image.Pt(380, 607)},
		},
		"char-annex-nurse.png": {
			// Face, forearm, hands and boot, measured from the solid paint bounds.
			paint: []image.Point{image.Pt(251, 163), image.Pt(269, 727), image.Pt(109, 870), image.Pt(555, 1100)},
			gaps:  []image.Point{image.Pt(110, 260), image.Pt(592, 165)},
		},
		"char-hale-sheet.png": {
			paint: []image.Point{image.Pt(150, 130), image.Pt(147, 1385), image.Pt(266, 1400)},
			gaps:  []image.Point{image.Pt(222, 1220)},
		},
		"char-hall-clerk.png": {
			paint: []image.Point{image.Pt(200, 145), image.Pt(124, 1040), image.Pt(245, 1070)},
			gaps:  []image.Point{image.Pt(185, 1030)},
		},
		"char-thessaly-sheet.png": {
			paint: []image.Point{image.Pt(127, 110), image.Pt(168, 1210), image.Pt(300, 1210)},
			gaps:  []image.Point{image.Pt(230, 1240)},
		},
		"char-sol-core.png": {
			paint: []image.Point{image.Pt(240, 60), image.Pt(185, 595), image.Pt(175, 1220)},
			gaps:  []image.Point{image.Pt(80, 370), image.Pt(480, 150)},
		},
		"item-console-registry.png": {
			paint: []image.Point{image.Pt(165, 172), image.Pt(547, 281), image.Pt(180, 1125)},
			gaps:  []image.Point{image.Pt(460, 300), image.Pt(175, 45)},
		},
		"item-gate-pier.png": {
			// Capstone, arch, the boarding across the center, and both jamb feet.
			paint: []image.Point{image.Pt(410, 30), image.Pt(410, 250), image.Pt(155, 685), image.Pt(410, 685), image.Pt(675, 685), image.Pt(410, 1000), image.Pt(55, 1530), image.Pt(770, 1530)},
			gaps:  []image.Point{image.Pt(90, 80), image.Pt(740, 80)},
		},
		"prop-counter.png": {
			// Pale worktop, both front panels, brass straps and plinth.
			paint: []image.Point{image.Pt(670, 19), image.Pt(75, 200), image.Pt(380, 315), image.Pt(635, 200), image.Pt(945, 315), image.Pt(1255, 200), image.Pt(670, 605)},
			gaps:  []image.Point{image.Pt(15, 285), image.Pt(1310, 285)},
		},
		"item-gate-service-pier.png": {
			paint: []image.Point{image.Pt(35, 400), image.Pt(318, 1150)},
			gaps:  []image.Point{image.Pt(110, 400), image.Pt(250, 1150), image.Pt(390, 1700)},
		},
		"item-tally-chest.png": {
			paint: []image.Point{image.Pt(390, 195), image.Pt(90, 650), image.Pt(715, 665)},
			gaps:  []image.Point{image.Pt(400, 665), image.Pt(30, 25)},
		},
		"terrain-dropthrough.png": {
			paint: []image.Point{image.Pt(65, 85), image.Pt(500, 25)},
			gaps:  []image.Point{image.Pt(120, 85), image.Pt(620, 85)},
		},
		"char-rook-arm.png": {
			paint: []image.Point{image.Pt(220, 42), image.Pt(165, 800), image.Pt(115, 1278)},
			gaps:  []image.Point{image.Pt(60, 1210), image.Pt(325, 80)},
		},
		"char-rook-leg-pale.png": {
			paint: []image.Point{image.Pt(228, 220), image.Pt(248, 455), image.Pt(78, 1270)},
			gaps:  []image.Point{image.Pt(80, 1040), image.Pt(298, 1299)},
		},
		"prop-rook-hook.png": {
			paint: []image.Point{image.Pt(550, 52), image.Pt(457, 210), image.Pt(228, 802)},
			gaps:  []image.Point{image.Pt(237, 664), image.Pt(385, 548)},
		},
		"char-bailiff-arm.png": {
			paint: []image.Point{image.Pt(305, 35), image.Pt(250, 740), image.Pt(93, 1300)},
			gaps:  []image.Point{image.Pt(55, 410), image.Pt(280, 1145)},
		},
		"item-gate-toll.png": {
			paint: []image.Point{image.Pt(50, 180), image.Pt(145, 180), image.Pt(370, 870)},
			gaps:  []image.Point{image.Pt(100, 180), image.Pt(390, 430), image.Pt(480, 1280)},
		},
		"item-pickup-medical.png": {
			paint: []image.Point{image.Pt(490, 45), image.Pt(495, 480)},
			gaps:  []image.Point{image.Pt(495, 160)},
		},
		"item-archive-reader.png": {
			paint: []image.Point{image.Pt(195, 140), image.Pt(620, 315)},
			gaps:  []image.Point{image.Pt(240, 213)},
		},
	}
	for _, point := range landmarks[name].paint {
		x, y := point.X+origin.X, point.Y+origin.Y
		if _, _, _, alpha := pixels.At(x, y).RGBA(); alpha < 0x8000 {
			t.Errorf("painted landmark at %v has lost opacity", point)
		}
	}
	for _, point := range landmarks[name].gaps {
		x, y := point.X+origin.X, point.Y+origin.Y
		if _, _, _, alpha := pixels.At(x, y).RGBA(); alpha > 0 {
			t.Errorf("matte residue in silhouette gap at %v", point)
		}
	}
}

func checkPaintedSilhouette(t *testing.T, name string, size image.Point) {
	t.Helper()
	if expected, allowance, ok := paintedSilhouetteEnvelope(name, size); !ok {
		t.Errorf("visible silhouette spans %v; expected within %d px of %v", size, allowance, expected)
	}
}

func paintedSilhouetteEnvelope(name string, size image.Point) (expected image.Point, allowance int, ok bool) {
	// Envelopes are measured against the subjects, not the original canvases.
	// Allow for edge variation without allowing a wide halo or a lost extremity.
	envelopes := map[string]image.Point{
		"char-ansel-sheet.png":      image.Pt(384, 1263),
		"char-bailiff-set.png":      image.Pt(453, 1420),
		"char-quay-worker.png":      image.Pt(490, 1350),
		"char-rook-sheet.png":       image.Pt(568, 1385),
		"char-sol-sheet.png":        image.Pt(460, 1295),
		"item-crate-sealed.png":     image.Pt(865, 615),
		"char-ansel-core.png":       image.Pt(581, 1371),
		"char-bailiff-core.png":     image.Pt(595, 1462),
		"char-hale-sheet.png":       image.Pt(383, 1447),
		"char-hall-clerk.png":       image.Pt(341, 1308),
		"char-rook-core.png":        image.Pt(513, 1419),
		"char-sol-core.png":         image.Pt(541, 1335),
		"char-thessaly-sheet.png":   image.Pt(419, 1433),
		"char-wren-sheet.png":       image.Pt(403, 1296),
		"item-console-registry.png": image.Pt(597, 1179),
		"item-tally-chest.png":      image.Pt(795, 694),
		"char-rook-arm.png":         image.Pt(351, 1322),
		"char-rook-leg-pale.png":    image.Pt(424, 1314),
		"prop-rook-hook.png":        image.Pt(668, 867),
		"char-bailiff-arm.png":      image.Pt(466, 1337),
		"item-gate-pier.png":        image.Pt(829, 1596),
		"item-gate-toll.png":        image.Pt(758, 1488),
		"prop-counter.png":          image.Pt(1330, 662),
		"item-pickup-medical.png":   image.Pt(980, 820),
		"item-archive-reader.png":   image.Pt(784, 946),
	}
	expected, found := envelopes[name]
	if !found {
		return image.Point{}, 0, true
	}
	const edgeAllowance = 32
	return expected, edgeAllowance, size.X >= expected.X-edgeAllowance && size.X <= expected.X+edgeAllowance &&
		size.Y >= expected.Y-edgeAllowance && size.Y <= expected.Y+edgeAllowance
}

func TestGreenScreenResidue(t *testing.T) {
	for _, test := range []struct {
		name  string
		pixel color.NRGBA
		want  bool
	}{
		{name: "off-key green", pixel: color.NRGBA{R: 21, G: 165, B: 75, A: 255}, want: true},
		{name: "dull subject green", pixel: color.NRGBA{R: 45, G: 110, B: 47, A: 255}},
		{name: "at margin with partial alpha", pixel: color.NRGBA{R: 36, G: 100, B: 34, A: 1}, want: true},
		{name: "transparent green", pixel: color.NRGBA{R: 21, G: 165, B: 75}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := hasGreenScreenResidue(test.pixel); got != test.want {
				t.Errorf("residue = %v; want %v", got, test.want)
			}
		})
	}
}
