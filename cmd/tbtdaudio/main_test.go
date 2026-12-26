// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"too-broke-to-die/internal/tbtd/audiogen"
)

func TestCommandUsageDoesNotWrite(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "no command"},
		{name: "unknown", args: []string{"unknown"}},
		{name: "missing encoder", args: []string{"generate"}},
		{name: "unknown option", args: []string{"generate", "-unexpected"}},
		{name: "extra argument", args: []string{"fonts", "extra"}},
		{name: "empty directory", args: []string{"verify-fonts", "-out", ""}},
		{name: "wrong command option", args: []string{"verify-fonts", "-ffmpeg", "ffmpeg"}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := run(t.Context(), test.args)

			if err == nil {
				t.Fatal("invalid command returned success")
			}
		})
	}
}

func TestVerifyFontsIsReadOnlyAndFailsOnMissingOrPartial(t *testing.T) {
	cases := []struct {
		name    string
		partial bool
		absent  bool
	}{
		{name: "missing directory", absent: true},
		{name: "empty directory"},
		{name: "partial bundle", partial: true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			if test.absent {
				directory = filepath.Join(directory, "missing")
			}
			if test.partial {
				if err := os.WriteFile(filepath.Join(directory, "NotoSans-Bold.ttf"), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			}

			err := run(t.Context(), []string{"verify-fonts", "-out", directory})

			if err == nil || (!test.partial && !errors.Is(err, audiogen.ErrFontBundleAbsent)) || (test.partial && errors.Is(err, audiogen.ErrFontBundleAbsent)) {
				t.Fatalf("wrong verification result: %v", err)
			}
			entries, readErr := os.ReadDir(directory)
			if test.absent {
				if !errors.Is(readErr, os.ErrNotExist) {
					t.Fatal("verification created missing directory")
				}
				return
			}
			if readErr != nil {
				t.Fatal(readErr)
			}
			want := 0
			if test.partial {
				want = 1
				data, fileErr := os.ReadFile(filepath.Join(directory, "NotoSans-Bold.ttf"))
				if fileErr != nil || string(data) != "corrupt" {
					t.Fatal("verification repaired the corrupt font")
				}
			}
			if len(entries) != want {
				t.Fatal("verification wrote bundle artifacts")
			}
		})
	}
}

func TestGenerateMissingFFmpegDoesNotSubstitute(t *testing.T) {
	directory := t.TempDir()
	encoder := filepath.Join(directory, "missing-ffmpeg")

	err := run(t.Context(), []string{"generate", "-ffmpeg", encoder, "-out", directory})

	if err == nil {
		t.Fatal("generation succeeded without its Ogg encoder")
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatal("failed command wrote media or provenance")
	}
}

func TestGenerateCommandProducesBundle(t *testing.T) {
	encoder, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("successful Ogg command unexecuted: FFmpeg with libvorbis is not installed")
	}
	directory := filepath.Join(t.TempDir(), "exports")

	err = run(t.Context(), []string{"generate", "-ffmpeg", encoder, "-out", directory})
	if err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 27 {
		t.Fatalf("command did not publish the complete bundle at -out: %d files", len(entries))
	}
}

func TestVerifyCommandAcceptsBundledFontsWithoutMutation(t *testing.T) {
	directory := filepath.Join("..", "..", "content", "fonts")
	if err := audiogen.VerifyFonts(t.Context(), os.DirFS(directory)); errors.Is(err, audiogen.ErrFontBundleAbsent) {
		t.Skip("successful font command awaits manual Noto Sans acquisition")
	} else if err != nil {
		t.Fatal(err)
	}
	before := make(map[string][]byte)
	for _, name := range []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "OFL.txt", "provenance.json"} {
		data, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		before[name] = data
	}

	err := run(t.Context(), []string{"verify-fonts", "-out", directory})
	if err != nil {
		t.Fatal(err)
	}

	for name, data := range before {
		after, readErr := os.ReadFile(filepath.Join(directory, name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !bytes.Equal(data, after) {
			t.Fatalf("successful verification changed %s", name)
		}
	}
}

func TestFontsHonorsCanceledCommand(t *testing.T) {
	directory := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := run(ctx, []string{"fonts", "-out", directory})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("font command lost cancellation: %v", err)
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatal("canceled font command wrote files")
	}
}

func TestHelpWriteReportsOutputFailure(t *testing.T) {
	output, err := os.Create(filepath.Join(t.TempDir(), "help.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}

	err = writeHelp(t.Context(), output)

	if !errors.Is(err, os.ErrClosed) {
		t.Errorf("write help returned %v; want the output error", err)
	}
}

func TestHelpStopsBeforeAcquisitionOrEncoding(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"generate", "-h"}, {"fonts", "--help"}, {"verify-fonts", "-h"}} {
		if err := run(t.Context(), args); !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%v: expected help, got %v", args, err)
		}
	}
}
