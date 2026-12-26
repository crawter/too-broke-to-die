// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateCropsPicturesBeforeManifest(t *testing.T) {
	directory := commandInputs(t)
	catalogue := filepath.Join(directory, "content", "catalogue")
	visual := `{"schema_version":1,"records":[{"ID":"ART-FIXTURE","Kind":"prop","Direction":"Synthetic picture.","Bindings":["shared"],"Keys":["ART-OBJECT-FIXTURE"],"Technical":{"ExportFormat":"RGBA PNG"}}]}`
	if err := os.WriteFile(filepath.Join(catalogue, "visuals.json"), []byte(visual), 0600); err != nil {
		t.Fatal(err)
	}
	delivery := `{"schema_version":1,"review_policy":"Synthetic picture.","deliveries":[{"asset_id":"ART-FIXTURE","export_path":"content/art/small.png"}],"sources":[]}`
	if err := os.WriteFile(filepath.Join(catalogue, "provenance.json"), []byte(delivery), 0600); err != nil {
		t.Fatal(err)
	}
	subject := color.NRGBA{R: 120, G: 90, B: 50, A: 255}
	const sidecar = `{"cutout":false,"logical_width":70,"logical_height":30}`
	for _, fixture := range []struct {
		id     string
		canvas image.Rectangle
		paint  image.Rectangle
	}{
		{id: "small", canvas: image.Rect(0, 0, 100, 80), paint: image.Rect(17, 11, 87, 41)},
		{id: "wide", canvas: image.Rect(0, 0, 3100, 90), paint: image.Rect(12, 15, 3084, 75)},
		{id: "tall", canvas: image.Rect(0, 0, 90, 3100), paint: image.Rect(15, 12, 75, 3084)},
	} {
		pixels := image.NewNRGBA(fixture.canvas)
		draw.Draw(pixels, fixture.paint, image.NewUniform(subject), image.Point{}, draw.Src)
		writePictureFixture(t, directory, fixture.id, pixels, sidecar)
	}

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	for _, output := range []struct {
		id   string
		size image.Point
	}{
		{id: "small", size: image.Pt(70, 30)},
		{id: "wide", size: image.Pt(2048, 40)},
		{id: "tall", size: image.Pt(40, 2048)},
	} {
		data := readPictureFixture(t, directory, output.id+".png")
		pixels := assertProcessedPicture(t, directory, output.id, data, output.size)
		if !pixels.Opaque() || pixels.NRGBAAt(0, 0) != subject {
			t.Errorf("%s: opaque subject was changed", output.id)
		}
	}
	commandManifest(t, directory)
	before := readPictureFixture(t, directory, "small.png")
	if err := os.WriteFile(filepath.Join(directory, "content", "art", "small.json"), []byte(sidecar), 0600); err != nil {
		t.Fatal(err)
	}

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	after := readPictureFixture(t, directory, "small.png")
	assertProcessedPicture(t, directory, "small", after, image.Pt(70, 30))
	if !bytes.Equal(before, after) {
		t.Error("recovering a lost hash altered an opaque rectangular frame")
	}
}

func TestGenerateCropsLargeSource(t *testing.T) {
	directory := commandInputs(t)
	const (
		id      = "large-cutout"
		sidecar = `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30}`
	)
	paint := color.NRGBA{R: 120, G: 90, B: 50, A: 255}
	// Indexed input keeps the >64 Mi-pixel fixture small under the race detector.
	pixels := image.NewPaletted(image.Rect(0, 0, 8192, 8193), color.Palette{color.NRGBA{}, paint, color.NRGBA{A: 2}})
	for y := 15; y < 75; y++ {
		for x := 12; x < 3084; x++ {
			pixels.SetColorIndex(x, y, 1)
		}
	}
	for y := 30; y < 60; y++ {
		clear(pixels.Pix[pixels.PixOffset(1012, y):pixels.PixOffset(2012, y)])
	}
	pixels.SetColorIndex(0, 0, 2)
	writePictureFixture(t, directory, id, pixels, sidecar)

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	data := readPictureFixture(t, directory, id+".png")
	result := assertProcessedPicture(t, directory, id, data, image.Pt(2048, 40))
	if result.NRGBAAt(0, 0) != paint || result.NRGBAAt(1000, 20).A != 0 {
		t.Error("reduction lost the paint or filled its transparent opening")
	}
	metadata := readPictureFixture(t, directory, id+".json")

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	after := readPictureFixture(t, directory, id+".png")
	assertProcessedPicture(t, directory, id, after, image.Pt(2048, 40))
	if !bytes.Equal(data, after) || !bytes.Equal(metadata, readPictureFixture(t, directory, id+".json")) {
		t.Error("repeat generation changed the large picture delivery")
	}
}

func TestGeneratePreservesFaintCutoutCoverage(t *testing.T) {
	const id = "faint-cutout"
	const sidecar = `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30}`
	paint := color.NRGBA{R: 120, G: 90, B: 50, A: 255}
	faint := color.NRGBA{R: 120, G: 90, B: 50, A: 8}
	averaged := color.NRGBA{R: 120, G: 90, B: 50, A: 4}
	for _, test := range []struct {
		name         string
		canvas       image.Point
		strong, edge []image.Rectangle
		wantSize     image.Point
		wantPixels   map[image.Point]color.NRGBA
	}{
		{
			name: "ordinary source with separate connected edges and detached residue", canvas: image.Pt(16, 12),
			strong:   []image.Rectangle{image.Rect(4, 4, 5, 5), image.Rect(8, 3, 9, 4)},
			edge:     []image.Rectangle{image.Rect(3, 4, 4, 5), image.Rect(2, 5, 3, 6), image.Rect(9, 2, 10, 3), image.Rect(11, 0, 13, 1)},
			wantSize: image.Pt(8, 4), wantPixels: map[image.Point]color.NRGBA{
				image.Pt(0, 3): faint, image.Pt(1, 2): faint, image.Pt(2, 2): paint, image.Pt(6, 1): paint, image.Pt(7, 0): faint, image.Pt(3, 1): {},
			},
		},
		{
			name: "oversized source with a faint edge after reduction", canvas: image.Pt(4100, 12),
			strong:   []image.Rectangle{image.Rect(4, 3, 4098, 7)},
			edge:     []image.Rectangle{image.Rect(2, 3, 4, 4), image.Rect(0, 0, 1, 1)},
			wantSize: image.Pt(2048, 2), wantPixels: map[image.Point]color.NRGBA{
				image.Pt(0, 0): averaged, image.Pt(0, 1): {}, image.Pt(1, 0): paint, image.Pt(2047, 1): paint,
			},
		},
		{
			name: "entirely faint subject", canvas: image.Pt(16, 12),
			edge:     []image.Rectangle{image.Rect(3, 4, 4, 5), image.Rect(7, 6, 8, 7)},
			wantSize: image.Pt(5, 3), wantPixels: map[image.Point]color.NRGBA{image.Pt(0, 0): faint, image.Pt(4, 2): faint, image.Pt(2, 1): {}},
		},
		{
			name: "faint rectangle retains transparent padding", canvas: image.Pt(16, 12),
			edge:     []image.Rectangle{image.Rect(3, 4, 7, 6)},
			wantSize: image.Pt(4, 3), wantPixels: map[image.Point]color.NRGBA{image.Pt(0, 0): faint, image.Pt(3, 1): faint, image.Pt(3, 2): {}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			pixels := image.NewNRGBA(image.Rectangle{Max: test.canvas})
			for _, area := range test.strong {
				draw.Draw(pixels, area, image.NewUniform(paint), image.Point{}, draw.Src)
			}
			for _, area := range test.edge {
				draw.Draw(pixels, area, image.NewUniform(faint), image.Point{}, draw.Src)
			}
			writePictureFixture(t, directory, id, pixels, sidecar)

			if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
				t.Fatal(err)
			}

			data := readPictureFixture(t, directory, id+".png")
			result := assertProcessedPicture(t, directory, id, data, test.wantSize)
			for point, want := range test.wantPixels {
				if got := result.NRGBAAt(point.X, point.Y); got != want {
					t.Errorf("pixel at %v = %v; want %v", point, got, want)
				}
			}
			metadata := readPictureFixture(t, directory, id+".json")
			for _, repeat := range []struct {
				name      string
				clearHash bool
			}{
				{name: "matching hash"},
				{name: "cleared hash", clearHash: true},
			} {
				t.Run(repeat.name, func(t *testing.T) {
					if repeat.clearHash {
						if err := os.WriteFile(filepath.Join(directory, "content", "art", id+".json"), []byte(sidecar), 0600); err != nil {
							t.Fatal(err)
						}
					}

					if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
						t.Fatal(err)
					}

					got := readPictureFixture(t, directory, id+".png")
					assertProcessedPicture(t, directory, id, got, test.wantSize)
					if !bytes.Equal(got, data) || !bytes.Equal(readPictureFixture(t, directory, id+".json"), metadata) {
						t.Error("regeneration changed the faint cut-out or its metadata")
					}
				})
			}
		})
	}
}

func TestGenerateRejectsEmptyCutoutWithoutMutation(t *testing.T) {
	directory := commandInputs(t)
	const id = "empty-cutout"
	const sidecar = `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30}`
	writePictureFixture(t, directory, id, image.NewNRGBA(image.Rect(0, 0, 8, 8)), sidecar)
	before := readPictureFixture(t, directory, id+".png")

	err := run(t.Context(), []string{"generate"}, directory, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "picture has no visible subject") {
		t.Fatalf("generate = %v; want empty subject rejection", err)
	}

	if !bytes.Equal(before, readPictureFixture(t, directory, id+".png")) || string(readPictureFixture(t, directory, id+".json")) != sidecar {
		t.Error("rejected cut-out or its metadata was changed")
	}
}

func TestGenerateRejectsPicturesBeyondSourceLimits(t *testing.T) {
	for _, test := range []struct {
		name          string
		width, height uint32
		length        int64
		want          string
	}{
		{name: "pixel limit before decoding", width: 16384, height: 16385, length: 33, want: "exceeds pixel limit"},
		{name: "encoded limit", width: 1, height: 1, length: 1<<30 + 1, want: "exceeds size limit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			const id = "too-large"
			const sidecar = `{"cutout":false,"logical_width":70,"logical_height":30}`
			writePictureFixture(t, directory, id, image.NewNRGBA(image.Rect(0, 0, 1, 1)), sidecar)
			path := filepath.Join(directory, "content", "art", id+".png")
			// A valid IHDR without pixel data distinguishes rejection by the
			// header from a full decode. Truncate supplies a sparse byte-limit fixture.
			header := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR\x00\x00\x00\x00\x00\x00\x00\x00\x08\x06\x00\x00\x00\x00\x00\x00\x00")
			binary.BigEndian.PutUint32(header[16:20], test.width)
			binary.BigEndian.PutUint32(header[20:24], test.height)
			binary.BigEndian.PutUint32(header[29:33], crc32.ChecksumIEEE(header[12:29]))
			if err := os.WriteFile(path, header, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, test.length); err != nil {
				t.Fatal(err)
			}

			err := run(t.Context(), []string{"generate"}, directory, io.Discard)
			if err == nil {
				t.Fatal("oversized picture accepted")
			}

			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("generate error = %v; want %q", err, test.want)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() != test.length || string(readPictureFixture(t, directory, id+".json")) != sidecar {
				t.Error("rejected picture delivery was changed")
			}
		})
	}
}

func TestGenerateCutoutsAndRecoverLostHashes(t *testing.T) {
	const (
		defaultSidecar = `{"cutout":true,"background":"#183e69","logical_width":70,"logical_height":30}`
		whiteSidecar   = `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30}`
		greenSidecar   = `{"cutout":true,"background":"#00FF00","logical_width":70,"logical_height":30}`
		fringeSidecar  = `{"cutout":true,"background":"#00FF00","logical_width":70,"logical_height":30,"clean_green_fringe":true}`
	)
	key := color.NRGBA{R: 24, G: 62, B: 105, A: 255}
	nearKey := color.NRGBA{R: 28, G: 59, B: 105, A: 255}
	subject := color.NRGBA{R: 120, G: 90, B: 50, A: 255}
	partial := color.NRGBA{R: 120, G: 90, B: 50, A: 94}
	for _, test := range []struct {
		name      string
		sidecar   string
		fill      color.NRGBA
		paint     image.Rectangle
		insertAt  image.Point
		insert    color.NRGBA
		residue   color.NRGBA
		wantSize  image.Point
		wantPoint image.Point
		wantPixel color.NRGBA
	}{
		{name: "enclosed background", fill: nearKey, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: key, wantSize: image.Pt(6, 6), wantPoint: image.Pt(2, 2)},
		{name: "subject touches original corner", fill: key, paint: image.Rect(0, 0, 6, 6), insertAt: image.Pt(3, 3), insert: key, wantSize: image.Pt(6, 6), wantPoint: image.Pt(3, 3)},
		{name: "existing alpha keeps key colored subject detail", paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: key, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: key},
		{name: "partial alpha is preserved", paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: partial, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: partial},
		{name: "faint residue does not displace translucent edge paint", paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(7, 3), insert: partial, residue: color.NRGBA{R: 198, G: 42, A: 8}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(5, 0), wantPixel: partial},
		{name: "opaque rectangle retains an alpha edge", fill: key, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: subject, wantSize: image.Pt(6, 7), wantPoint: image.Pt(5, 6)},
		{name: "off-white field and enclosed gap", sidecar: whiteSidecar, fill: color.NRGBA{R: 242, G: 244, B: 243, A: 255}, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{R: 248, G: 247, B: 240, A: 255}, wantSize: image.Pt(6, 6), wantPoint: image.Pt(2, 2)},
		{name: "white screen preserves pale enamel", sidecar: whiteSidecar, fill: color.NRGBA{R: 250, G: 250, B: 250, A: 255}, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{R: 252, G: 241, B: 214, A: 255}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: color.NRGBA{R: 252, G: 241, B: 214, A: 255}},
		{name: "off-key green field and enclosed gap", sidecar: greenSidecar, fill: color.NRGBA{R: 25, G: 215, B: 75, A: 255}, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{R: 54, G: 122, B: 58, A: 255}, wantSize: image.Pt(6, 6), wantPoint: image.Pt(2, 2)},
		{name: "green screen preserves dull green", sidecar: greenSidecar, fill: color.NRGBA{G: 255, A: 255}, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{R: 45, G: 110, B: 47, A: 255}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: color.NRGBA{R: 45, G: 110, B: 47, A: 255}},
		{name: "green fringe correction retains alpha", sidecar: fringeSidecar, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{G: 85, A: 3}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: color.NRGBA{A: 3}},
		{name: "green fringe cleanup preserves dull translucent paint", sidecar: fringeSidecar, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{R: 45, G: 110, B: 47, A: 94}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: color.NRGBA{R: 45, G: 110, B: 47, A: 94}},
		{name: "green fringe cleanup preserves opaque paint in input with alpha", sidecar: fringeSidecar, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{G: 255, A: 255}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: color.NRGBA{G: 255, A: 255}},
		{name: "green pixels in input with alpha are unchanged without opt-in", sidecar: greenSidecar, paint: image.Rect(2, 3, 8, 9), insertAt: image.Pt(4, 5), insert: color.NRGBA{G: 85, A: 3}, wantSize: image.Pt(6, 7), wantPoint: image.Pt(2, 2), wantPixel: color.NRGBA{G: 85, A: 3}},
	} {
		t.Run(test.name, func(t *testing.T) {
			sidecar := test.sidecar
			if sidecar == "" {
				sidecar = defaultSidecar
			}
			directory := commandInputs(t)
			pixels := image.NewNRGBA(image.Rect(0, 0, 10, 10))
			draw.Draw(pixels, pixels.Bounds(), image.NewUniform(test.fill), image.Point{}, draw.Src)
			draw.Draw(pixels, test.paint, image.NewUniform(subject), image.Point{}, draw.Src)
			pixels.SetNRGBA(test.insertAt.X, test.insertAt.Y, test.insert)
			if test.residue.A != 0 {
				pixels.SetNRGBA(9, 0, test.residue)
			}
			const id = "cutout"
			writePictureFixture(t, directory, id, pixels, sidecar)

			if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
				t.Fatal(err)
			}

			data := readPictureFixture(t, directory, id+".png")
			result := assertProcessedPicture(t, directory, id, data, test.wantSize)
			if got := result.NRGBAAt(0, 0); got != subject {
				t.Errorf("subject pixel = %v; want %v", got, subject)
			}
			if got := result.NRGBAAt(test.wantPoint.X, test.wantPoint.Y); got != test.wantPixel {
				t.Errorf("detail pixel = %v; want %v", got, test.wantPixel)
			}
			if result.Opaque() {
				t.Fatal("cut-out has no transparency")
			}

			// A matching noncanonical sidecar also stays byte-identical.
			metadataPath := filepath.Join(directory, "content", "art", id+".json")
			metadata := append(readPictureFixture(t, directory, id+".json"), '\n')
			if err := os.WriteFile(metadataPath, metadata, 0600); err != nil {
				t.Fatal(err)
			}

			if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(data, readPictureFixture(t, directory, id+".png")) || !bytes.Equal(metadata, readPictureFixture(t, directory, id+".json")) {
				t.Fatal("repeat generation rewrote a matching delivery")
			}
			if err := os.WriteFile(metadataPath, []byte(sidecar), 0600); err != nil {
				t.Fatal(err)
			}

			if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
				t.Fatal(err)
			}

			recovered := readPictureFixture(t, directory, id+".png")
			assertProcessedPicture(t, directory, id, recovered, test.wantSize)
			if !bytes.Equal(data, recovered) {
				t.Error("recovering a lost hash altered the processed crop")
			}
		})
	}
}

func TestGenerateCorrectsRedFringeWithoutChangingCutoutCoverage(t *testing.T) {
	directory := commandInputs(t)
	const id = "warm-portrait"
	const sidecar = `{"cutout":true,"background":"#00FF00","logical_width":70,"logical_height":30,"clean_red_fringe":true}`
	pixels := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	paint := color.NRGBA{R: 201, G: 157, B: 108, A: 255}
	red := color.NRGBA{R: 240, G: 32, B: 30, A: 255}
	draw.Draw(pixels, image.Rect(4, 4, 20, 20), image.NewUniform(paint), image.Point{}, draw.Src)
	pixels.SetNRGBA(4, 4, color.NRGBA{})
	pixels.SetNRGBA(4, 9, color.NRGBA{R: red.R, G: red.G, B: red.B, A: 96})
	pixels.SetNRGBA(4, 10, red)
	pixels.SetNRGBA(12, 12, red)
	writePictureFixture(t, directory, id, pixels, sidecar)

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	data := readPictureFixture(t, directory, id+".png")
	result := assertProcessedPicture(t, directory, id, data, image.Pt(16, 16))
	for _, test := range []struct {
		point image.Point
		want  color.NRGBA
	}{
		{point: image.Pt(0, 0)},
		{point: image.Pt(0, 5), want: color.NRGBA{R: 201, G: 157, B: 108, A: 96}},
		{point: image.Pt(0, 6), want: paint},
		{point: image.Pt(8, 8), want: red},
		{point: image.Pt(0, 7), want: paint},
	} {
		if got := result.NRGBAAt(test.point.X, test.point.Y); got != test.want {
			t.Errorf("pixel at %v = %v; want %v", test.point, got, test.want)
		}
	}
}

func TestGenerateDoesNotUseCorrectedFringeAsSourcePaint(t *testing.T) {
	directory := commandInputs(t)
	const id = "fringe"
	const sidecar = `{"cutout":true,"background":"#00FF00","logical_width":70,"logical_height":30,"clean_red_fringe":true}`
	pixels := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	paint := color.NRGBA{R: 201, G: 157, B: 108, A: 255}
	red := color.NRGBA{R: 240, G: 32, B: 30, A: 255}
	draw.Draw(pixels, image.Rect(4, 2, 16, 16), image.NewUniform(color.NRGBA{R: 201, G: 157, B: 108, A: 94}), image.Point{}, draw.Src)
	pixels.SetNRGBA(4, 2, paint)
	pixels.SetNRGBA(4, 10, red)
	pixels.SetNRGBA(4, 11, red)
	writePictureFixture(t, directory, id, pixels, sidecar)

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	result := assertProcessedPicture(t, directory, id, readPictureFixture(t, directory, id+".png"), image.Pt(12, 15))
	if got := result.NRGBAAt(0, 8); got != paint {
		t.Errorf("fringe with a clean neighbour = %v; want %v", got, paint)
	}
	fallback := color.NRGBA{R: 32, G: 32, B: 30, A: 255}
	if got := result.NRGBAAt(0, 9); got != fallback {
		t.Errorf("fringe without a clean neighbour = %v; want %v", got, fallback)
	}
}

func TestGenerateKeepsTransparentPixelsOnReducedCutout(t *testing.T) {
	directory := commandInputs(t)
	const id = "wide-timber"
	const sidecar = `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30}`
	pixels := image.NewNRGBA(image.Rect(0, 0, 2104, 9))
	paint := color.NRGBA{R: 120, G: 90, B: 50, A: 255}
	draw.Draw(pixels, pixels.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(pixels, image.Rect(2, 2, 2102, 7), image.NewUniform(paint), image.Point{}, draw.Src)
	writePictureFixture(t, directory, id, pixels, sidecar)

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	data := readPictureFixture(t, directory, id+".png")
	result := assertProcessedPicture(t, directory, id, data, image.Pt(2048, 6))
	if got := result.NRGBAAt(1000, 5); got.A != 0 {
		t.Errorf("padding opacity = %d; want 0", got.A)
	}
	paint.A = 128
	if got := result.NRGBAAt(1000, 4); got != paint {
		t.Errorf("averaged edge = %v; want %v", got, paint)
	}
	if err := os.WriteFile(filepath.Join(directory, "content", "art", id+".json"), []byte(sidecar), 0600); err != nil {
		t.Fatal(err)
	}

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	recovered := readPictureFixture(t, directory, id+".png")
	assertProcessedPicture(t, directory, id, recovered, image.Pt(2048, 6))
	if !bytes.Equal(data, recovered) {
		t.Error("a cleared hash changed the reduced cut-out")
	}
}

func TestGenerateExtractsOutlinedCutout(t *testing.T) {
	directory := commandInputs(t)
	const id = "outlined"
	const sidecar = `{"cutout":true,"background":"#000000","logical_width":70,"logical_height":30,"outline":{"width":10,"height":10,"rings":[[[2,2],[8,2],[8,8]],[[6,3],[7,3],[7,4],[6,4]]]}}`
	pixels := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	paint := color.NRGBA{R: 35, G: 22, B: 19, A: 255}
	for y := range 10 {
		for x := range 10 {
			pixels.SetNRGBA(x, y, paint)
		}
	}
	partial := color.NRGBA{R: 22, G: 14, B: 9, A: 127}
	pixels.SetNRGBA(6, 5, partial)
	pixels.SetNRGBA(7, 5, color.NRGBA{R: 6, G: 7, B: 8, A: 253})
	writePictureFixture(t, directory, id, pixels, sidecar)

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	data := readPictureFixture(t, directory, id+".png")
	result := assertProcessedPicture(t, directory, id, data, image.Pt(6, 6))
	for _, test := range []struct {
		point image.Point
		want  color.NRGBA
	}{
		{point: image.Pt(0, 4)}, // Exterior dark matte.
		{point: image.Pt(4, 1)}, // Interior gap.
		{point: image.Pt(4, 3), want: partial},
		{point: image.Pt(5, 3), want: color.NRGBA{R: 7, G: 8, B: 9, A: 253}},
		{point: image.Pt(4, 0), want: paint},
		{point: image.Pt(2, 2), want: color.NRGBA{R: 35, G: 22, B: 19, A: 159}},
	} {
		if got := result.NRGBAAt(test.point.X, test.point.Y); got != test.want {
			t.Errorf("cut-out pixel at %v = %v; want %v", test.point, got, test.want)
		}
	}
	if err := os.WriteFile(filepath.Join(directory, "content", "art", id+".json"), []byte(sidecar), 0600); err != nil {
		t.Fatal(err)
	}

	if err := run(t.Context(), []string{"generate"}, directory, io.Discard); err != nil {
		t.Fatal(err)
	}

	recovered := readPictureFixture(t, directory, id+".png")
	assertProcessedPicture(t, directory, id, recovered, image.Pt(6, 6))
	if !bytes.Equal(data, recovered) {
		t.Error("a cleared hash caused re-extraction using the original outline")
	}
}

func TestGenerateRejectsUnkeyablePicturesWithoutMutation(t *testing.T) {
	const cutout = `{"cutout":true,"background":"#183e69","logical_width":70,"logical_height":30}`
	for _, test := range []struct {
		name    string
		sidecar string
	}{
		{name: "opaque rectangle without declared key on border", sidecar: cutout},
		{name: "white screen declared on a brown border", sidecar: `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30}`},
		{name: "white screen cannot enable green fringe cleanup", sidecar: `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30,"clean_green_fringe":true}`},
		{name: "opaque frame cannot enable green fringe cleanup", sidecar: `{"cutout":false,"logical_width":70,"logical_height":30,"clean_green_fringe":true}`},
		{name: "white screen cannot enable red fringe correction", sidecar: `{"cutout":true,"background":"#FFFFFF","logical_width":70,"logical_height":30,"clean_red_fringe":true}`},
		{name: "green screen declared on a brown border", sidecar: `{"cutout":true,"background":"#00FF00","logical_width":70,"logical_height":30}`},
		{name: "outline outside source", sidecar: `{"cutout":true,"background":"#000000","logical_width":70,"logical_height":30,"outline":{"width":10,"height":10,"rings":[[[2,2],[8,2],[11,8]]]}}`},
		{name: "outline size mismatch", sidecar: `{"cutout":true,"background":"#000000","logical_width":70,"logical_height":30,"outline":{"width":9,"height":10,"rings":[[[2,2],[8,2],[8,8]]]}}`},
		{name: "missing sidecar"},
		{name: "magenta", sidecar: `{"cutout":true,"background":"#ff00ff","logical_width":70,"logical_height":30}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			pixels := image.NewNRGBA(image.Rect(0, 0, 10, 10))
			draw.Draw(pixels, pixels.Bounds(), image.NewUniform(color.NRGBA{R: 120, G: 90, B: 50, A: 255}), image.Point{}, draw.Src)
			pixels.SetNRGBA(5, 5, color.NRGBA{R: 24, G: 62, B: 105, A: 255})
			const id = "invalid"
			writePictureFixture(t, directory, id, pixels, test.sidecar)
			before := readPictureFixture(t, directory, id+".png")

			err := run(t.Context(), []string{"generate"}, directory, io.Discard)
			if err == nil {
				t.Fatal("invalid picture accepted")
			}

			if !bytes.Equal(before, readPictureFixture(t, directory, id+".png")) {
				t.Error("rejected picture changed")
			}
			if test.sidecar != "" && string(readPictureFixture(t, directory, id+".json")) != test.sidecar {
				t.Error("rejected picture sidecar changed")
			}
			if _, err = os.Stat(filepath.Join(directory, "content", "manifest.json")); !os.IsNotExist(err) {
				t.Errorf("generation reached manifest installation: %v", err)
			}
		})
	}
}

func writePictureFixture(t *testing.T, directory, id string, pixels image.Image, sidecar string) {
	t.Helper()
	art := filepath.Join(directory, "content", "art")
	if err := os.MkdirAll(art, 0755); err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(art, id+".png"), encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if sidecar != "" {
		if err := os.WriteFile(filepath.Join(art, id+".json"), []byte(sidecar), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func readPictureFixture(t *testing.T, directory, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(directory, "content", "art", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertProcessedPicture(t *testing.T, directory, id string, data []byte, size image.Point) *image.NRGBA {
	t.Helper()
	if len(data) < 26 || data[24] != 8 || data[25] != 6 {
		t.Fatal("picture is not an 8-bit RGBA PNG")
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var metadata struct {
		Width  int    `json:"logical_width"`
		Height int    `json:"logical_height"`
		SHA256 string `json:"sha256"`
	}
	if err = json.Unmarshal(readPictureFixture(t, directory, id+".json"), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Width != 70 || metadata.Height != 30 || metadata.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Errorf("output sidecar does not retain logical size and match output bytes: %+v", metadata)
	}
	if got := decoded.Bounds().Size(); got != size {
		t.Errorf("processed size = %v; want %v", got, size)
	}
	pixels, ok := decoded.(*image.NRGBA)
	if !ok {
		t.Fatalf("RGBA PNG decoded as %T", decoded)
	}
	return pixels
}
