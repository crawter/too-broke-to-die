// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

func TestDeliveredPictures(t *testing.T) {
	root, err := os.OpenRoot("../../../content/art")
	if errors.Is(err, fs.ErrNotExist) {
		t.Log("no delivered picture directory")
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	art := root.FS()
	count := 0

	err = visitPictures(t.Context(), art, func(_ context.Context, name string) error {
		count++
		t.Run(name, func(t *testing.T) {
			checkDeliveredPicture(t, art, name)
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if count == 0 {
		t.Log("no delivered pictures in content/art")
	}
}

func checkDeliveredPicture(t *testing.T, art fs.FS, name string) {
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
	var visible, transparent bool
	for y := range config.Height {
		for x := range config.Width {
			pixel, ok := color.NRGBAModel.Convert(pixels.At(x, y)).(color.NRGBA)
			if !ok {
				t.Fatal("could not read RGBA pixel")
			}
			visible = visible || pixel.A > 0
			transparent = transparent || pixel.A < 255
			if sidecar.Cutout && pixel.A > 0 && matchesBackground(pixel, key) {
				t.Fatalf("declared background is visible at (%d, %d)", x, y)
			}
		}
	}
	if !visible {
		t.Error("picture has no visible subject")
	}
	if sidecar.Cutout && !transparent {
		t.Error("cut-out has no transparency")
	}
}
