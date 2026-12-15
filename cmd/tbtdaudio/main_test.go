// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"too-broke-to-die/internal/tbtd/audiogen"
)

func TestGenerateReportsUnavailableStreamsAndWritesCues(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "audio")
	var output bytes.Buffer

	err := run(t.Context(), []string{"generate", "-out", directory}, &output, nil)
	if !errors.Is(err, audiogen.ErrVorbisUnavailable) {
		t.Fatalf("generation must not claim complete Ogg production: %v", err)
	}

	var inventory audiogen.Inventory
	if err := json.Unmarshal(output.Bytes(), &inventory); err != nil {
		t.Fatal(err)
	}
	if len(inventory.Exports) != 26 {
		t.Fatalf("incomplete inventory: %d", len(inventory.Exports))
	}
	for _, name := range []string{"sfx-knock.wav", "sfx-hit-lethal-warning.wav", "sfx-service-failed-save.wav", "provenance.json"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(directory, "amb-quay.wav")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("stream must not be substituted with a WAV")
	}
}

func TestMissingEncoderFailsBeforeWritingOutput(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "audio")
	executable := filepath.Join(t.TempDir(), "missing-ffmpeg")
	var output bytes.Buffer

	err := run(t.Context(), []string{"generate", "-out", directory, "-ffmpeg", executable}, &output, nil)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing requested encoder must fail: %v", err)
	}

	if output.Len() != 0 {
		t.Fatal("failed encoder construction reported a production inventory")
	}
	if _, err := os.Stat(directory); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("failed encoder construction wrote outputs")
	}
}

func TestInvalidInvocationDoesNotWrite(t *testing.T) {
	tests := [][]string{
		nil,
		{"unknown"},
		{"generate", "-unknown"},
		{"generate", "extra"},
		{"fonts", "-out", ""},
		{"fonts", "-ffmpeg", "ffmpeg"},
		{"verify-fonts", "-ffmpeg", "ffmpeg"},
	}

	for _, args := range tests {
		var output bytes.Buffer

		err := run(t.Context(), args, &output, nil)
		if err == nil {
			t.Fatalf("accepted invalid arguments %v", args)
		}

		if output.Len() != 0 {
			t.Fatal("invalid command wrote a success response")
		}
	}
}

func TestVerifyFontsDoesNotRepairMissingBundle(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "missing-fonts")
	var output bytes.Buffer

	err := run(t.Context(), []string{"verify-fonts", "-out", directory}, &output, nil)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing font bundle must fail: %v", err)
	}

	if _, err := os.Stat(directory); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("verification created the directory it checked")
	}
	if output.Len() != 0 {
		t.Fatal("verification emitted a success record")
	}
}

func TestFontDownloadRequiresInjectedClient(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "fonts")
	var output bytes.Buffer

	err := run(t.Context(), []string{"fonts", "-out", directory}, &output, nil)
	if err == nil {
		t.Fatal("font acquisition must require its HTTP dependency")
	}

	if output.Len() != 0 {
		t.Fatal("failed font acquisition reported success")
	}
	if _, err := os.Stat(directory); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("failed font acquisition wrote files")
	}
}
