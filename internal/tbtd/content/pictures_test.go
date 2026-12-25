// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
	"testing/fstest"
)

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

	prepared, err := preparePicture(t.Context(), source, sidecar, key)
	if err != nil {
		t.Fatal(err)
	}
	allocations := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			if _, err := preparePicture(b.Context(), source, sidecar, key); err != nil {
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
		"item-offering-niche.png":         {Cutout: true, Background: "#FFFFFF", LogicalWidth: 90, LogicalHeight: 135},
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
		"char-annex-nurse.png":       {painted: image.Rect(1, 1, 630, 1165), canvas: image.Rect(0, 0, 631, 1166), landmarkOrigin: image.Pt(1, 1)},
		"char-ansel-core.png":        {painted: image.Rect(1, 9, 580, 1371), canvas: image.Rect(0, 0, 580, 1371), landmarkOrigin: image.Pt(0, 0)},
		"char-ansel-down.png":        {painted: image.Rect(0, 0, 1644, 528), canvas: image.Rect(0, 0, 1644, 528), landmarkOrigin: image.Pt(0, 0)},
		"char-ansel-leg.png":         {painted: image.Rect(0, 0, 391, 1214), canvas: image.Rect(0, 0, 391, 1214), landmarkOrigin: image.Pt(0, 0)},
		"char-ansel-sheet.png":       {painted: image.Rect(0, 1, 384, 1264), canvas: image.Rect(0, 0, 384, 1264), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-arm.png":       {painted: image.Rect(0, 0, 466, 1337), canvas: image.Rect(0, 0, 466, 1337), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-core.png":      {painted: image.Rect(1, 0, 595, 1462), canvas: image.Rect(0, 0, 595, 1462), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-leg.png":       {painted: image.Rect(0, 0, 413, 1344), canvas: image.Rect(0, 0, 413, 1344), landmarkOrigin: image.Pt(0, 0)},
		"char-bailiff-set.png":       {painted: image.Rect(0, 0, 454, 1425), canvas: image.Rect(0, 0, 454, 1425), landmarkOrigin: image.Pt(0, 0)},
		"char-hale-sheet.png":        {painted: image.Rect(0, 1, 382, 1447), canvas: image.Rect(0, 0, 382, 1447), landmarkOrigin: image.Pt(-1, 0)},
		"char-hall-clerk.png":        {painted: image.Rect(1, 1, 342, 1308), canvas: image.Rect(0, 0, 342, 1308), landmarkOrigin: image.Pt(0, 0)},
		"char-quay-worker.png":       {painted: image.Rect(0, 0, 490, 1354), canvas: image.Rect(0, 0, 490, 1354), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-arm.png":          {painted: image.Rect(0, 0, 351, 1321), canvas: image.Rect(0, 0, 351, 1322), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-core.png":         {painted: image.Rect(0, 0, 513, 1419), canvas: image.Rect(0, 0, 513, 1419), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-leg-dark.png":     {painted: image.Rect(0, 0, 471, 1236), canvas: image.Rect(0, 0, 471, 1236), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-leg-pale.png":     {painted: image.Rect(0, 0, 423, 1314), canvas: image.Rect(0, 0, 423, 1314), landmarkOrigin: image.Pt(0, 0)},
		"char-rook-sheet.png":        {painted: image.Rect(0, 0, 569, 1386), canvas: image.Rect(0, 0, 569, 1386), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-arm-tarnished.png": {painted: image.Rect(0, 0, 299, 1348), canvas: image.Rect(0, 0, 299, 1348), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-core.png":          {painted: image.Rect(1, 0, 540, 1335), canvas: image.Rect(0, 0, 540, 1335), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-leg-tarnished.png": {painted: image.Rect(0, 0, 401, 1312), canvas: image.Rect(0, 0, 401, 1312), landmarkOrigin: image.Pt(0, 0)},
		"char-sol-sheet.png":         {painted: image.Rect(0, 0, 458, 1290), canvas: image.Rect(0, 0, 458, 1290), landmarkOrigin: image.Pt(0, -1)},
		"char-thessaly-sheet.png":    {painted: image.Rect(0, 0, 417, 1432), canvas: image.Rect(0, 0, 418, 1432), landmarkOrigin: image.Pt(0, 0)},
		"char-wren-sheet.png":        {painted: image.Rect(0, 0, 402, 1296), canvas: image.Rect(0, 0, 403, 1296), landmarkOrigin: image.Pt(0, 0)},
		"clue-lock-plate-insert.png": {painted: image.Rect(0, 0, 1676, 684), canvas: image.Rect(0, 0, 1676, 684), landmarkOrigin: image.Pt(0, 0)},
		"item-archive-reader.png":    {painted: image.Rect(0, 0, 785, 947), canvas: image.Rect(0, 0, 785, 947), landmarkOrigin: image.Pt(0, 0)},
		"item-console-registry.png":  {painted: image.Rect(0, 0, 596, 1179), canvas: image.Rect(0, 0, 596, 1179), landmarkOrigin: image.Pt(0, 0)},
		"item-crate-sealed.png":      {painted: image.Rect(0, 0, 861, 607), canvas: image.Rect(0, 0, 861, 607), landmarkOrigin: image.Pt(0, 0)},
		"item-gate-pier.png":         {painted: image.Rect(0, 0, 829, 1596), canvas: image.Rect(0, 0, 829, 1596), landmarkOrigin: image.Pt(0, 0)},
		"item-gate-service-pier.png": {painted: image.Rect(1, 1, 636, 1965), canvas: image.Rect(0, 0, 637, 1968), landmarkOrigin: image.Pt(-2, -7)},
		"item-gate-toll.png":         {painted: image.Rect(0, 0, 759, 1490), canvas: image.Rect(0, 0, 759, 1490), landmarkOrigin: image.Pt(0, 0)},
		"item-interlock-arm.png":     {painted: image.Rect(0, 0, 2048, 433), canvas: image.Rect(0, 0, 2048, 433), landmarkOrigin: image.Pt(0, 0)},
		"item-offering-niche.png":    {painted: image.Rect(0, 0, 946, 659), canvas: image.Rect(0, 0, 946, 659), landmarkOrigin: image.Pt(0, 0)},
		"item-pickup-medical.png":    {painted: image.Rect(0, 0, 981, 822), canvas: image.Rect(0, 0, 981, 822), landmarkOrigin: image.Pt(0, 0)},
		"item-rail-cart.png":         {painted: image.Rect(1, 1, 1854, 583), canvas: image.Rect(0, 0, 1855, 584), landmarkOrigin: image.Pt(-97, -60)},
		"item-relay.png":             {painted: image.Rect(0, 0, 704, 950), canvas: image.Rect(0, 0, 704, 950), landmarkOrigin: image.Pt(0, 0)},
		"item-seal-panel.png":        {painted: image.Rect(0, 0, 1121, 870), canvas: image.Rect(0, 0, 1121, 870), landmarkOrigin: image.Pt(0, 0)},
		"item-switch.png":            {painted: image.Rect(2, 1, 596, 950), canvas: image.Rect(0, 0, 597, 951), landmarkOrigin: image.Pt(-284, -227)},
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
		"terrain-hall.png":           {painted: image.Rect(3, 1, 2004, 390), canvas: image.Rect(0, 0, 2007, 391), landmarkOrigin: image.Pt(-37, -144)},
		// The rectangular loft tile retains one transparent row below its paint.
		"terrain-loft.png":   {painted: image.Rect(0, 0, 2048, 362), canvas: image.Rect(0, 0, 2048, 363), landmarkOrigin: image.Pt(0, 0)},
		"terrain-pier.png":   {painted: image.Rect(0, 0, 1799, 476), canvas: image.Rect(0, 0, 1799, 476), landmarkOrigin: image.Pt(0, 0)},
		"terrain-quay.png":   {painted: image.Rect(1, 3, 1817, 346), canvas: image.Rect(0, 0, 1818, 347), landmarkOrigin: image.Pt(-32, -244)},
		"terrain-stairs.png": {painted: image.Rect(0, 0, 2048, 312), canvas: image.Rect(0, 0, 2048, 312), landmarkOrigin: image.Pt(0, 0)},
	}
	canvas := pixels.Bounds()
	want, ok := expected[name]
	if !ok || painted.Empty() || painted != want.painted || canvas != want.canvas {
		t.Errorf("%s: painted bounds %v, canvas bounds %v, landmark origin %v (measured %v), proposed crop %v; want painted bounds %v and canvas bounds %v",
			name, painted, canvas, want.landmarkOrigin, measuredOrigin, subjectBounds(t.Context(), pixels, true), want.painted, want.canvas)
	}
	if !ok {
		return measuredOrigin
	}
	return want.landmarkOrigin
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
