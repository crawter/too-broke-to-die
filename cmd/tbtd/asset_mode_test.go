// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestAssetModeParsing(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		mode content.VerifyMode
		fail bool
	}{
		{name: "default release", mode: content.VerifyRelease},
		{name: "explicit release", args: []string{"-asset-mode", "release"}, mode: content.VerifyRelease},
		{name: "explicit proxy", args: []string{"-asset-mode=development-proxy"}, mode: content.VerifyDevelopmentProxy},
		{name: "missing value", args: []string{"-asset-mode"}, fail: true},
		{name: "empty value", args: []string{"-asset-mode="}, fail: true},
		{name: "unknown value", args: []string{"-asset-mode", "proxy"}, fail: true},
		{name: "case sensitive", args: []string{"-asset-mode", "Release"}, fail: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer

			options, err := parseFlags(t.Context(), test.args, &output)
			if (err != nil) != test.fail {
				t.Fatalf("parse %v: %v", test.args, err)
			}

			if !test.fail && options.assetMode != test.mode {
				t.Fatalf("mode %q, want %q", options.assetMode, test.mode)
			}
		})
	}
}

func TestLaunchConfigUsesProductProfileAndForwardsMode(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux profile resolution; Windows resolution is covered by platform tests")
	}
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	oldProfile := filepath.Join(root, "hexforge", strings.Join([]string{"too", "broke", "to", "die"}, "-"))
	if err := os.MkdirAll(oldProfile, 0700); err != nil {
		t.Fatal(err)
	}
	oldSave := filepath.Join(oldProfile, "progress.a.json")
	original := []byte("old profile must not be opened for writing")
	if err := os.WriteFile(oldSave, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(mode), func(t *testing.T) {
			var output bytes.Buffer
			options, err := parseFlags(t.Context(), []string{"-asset-mode", string(mode), "-windowed"}, &output)
			if err != nil {
				t.Fatal(err)
			}

			config, err := launchConfig(t.Context(), options, filepath.Join(root, "bin", "the-last-receipt"), "test-user")
			if err != nil {
				t.Fatal(err)
			}

			if config.AssetMode != mode || !config.Windowed || config.DataDir != filepath.Join(root, "hexforge", "the-last-receipt") {
				t.Fatalf("launch configuration: %+v", config)
			}
			if _, err = os.Stat(config.DataDir); !os.IsNotExist(err) {
				t.Fatalf("resolution created or inspected a writable profile: %v", err)
			}
			data, err := os.ReadFile(oldSave)
			if err != nil || !bytes.Equal(data, original) {
				t.Fatalf("old profile changed: %q, %v", data, err)
			}
		})
	}
}
