// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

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
	var silhouette image.Rectangle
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
	checkPaintedSilhouette(t, name, silhouette.Size())
	checkOutlinedDetails(t, name, pixels, silhouette.Min)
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
	// Envelopes are measured against the subjects, not the original canvases.
	// Allow for edge variation without allowing a wide halo or a lost extremity.
	envelopes := map[string]image.Point{
		"char-ansel-sheet.png":  image.Pt(384, 1263),
		"char-bailiff-set.png":  image.Pt(453, 1420),
		"char-quay-worker.png":  image.Pt(490, 1350),
		"char-rook-sheet.png":   image.Pt(568, 1385),
		"char-sol-sheet.png":    image.Pt(460, 1295),
		"item-crate-sealed.png": image.Pt(865, 615),
	}
	expected, ok := envelopes[name]
	if !ok {
		return
	}
	const edgeAllowance = 32
	if size.X < expected.X-edgeAllowance || size.X > expected.X+edgeAllowance ||
		size.Y < expected.Y-edgeAllowance || size.Y > expected.Y+edgeAllowance {
		t.Errorf("visible silhouette spans %v; expected within %d px of %v", size, edgeAllowance, expected)
	}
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
