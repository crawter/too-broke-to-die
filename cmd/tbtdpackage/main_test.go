// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestCommandModeSelectionAndReadOnlyVerification(t *testing.T) {
	cases := []struct {
		name        string
		environment string
		arguments   []string
		finalError  bool
	}{
		{name: "default fails closed", environment: "", arguments: nil, finalError: true},
		{name: "proxy environment", environment: "development-proxy", arguments: nil, finalError: false},
		{name: "explicit release overrides environment", environment: "development-proxy", arguments: []string{"--mode", "release"}, finalError: true},
		{name: "explicit proxy overrides environment", environment: "release", arguments: []string{"--mode", "development-proxy"}, finalError: false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("PACKAGE_MODE", test.environment)
			root := t.TempDir()
			for name, data := range map[string]string{
				"visuals":    `{"schema_version":1,"records":[]}`,
				"audio":      `{"schema_version":1,"records":[]}`,
				"fonts":      `{"schema_version":1,"records":[]}`,
				"provenance": `{"schema_version":1,"review_policy":"fixture","deliveries":[],"sources":[],"components":[]}`,
			} {
				fixtureWrite(t, root, "content/catalogue/"+name+".json", []byte(data))
			}
			filesystem := os.DirFS(root)
			manifest, err := content.GenerateManifest(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			committed, err := content.ManifestBytes(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			fixtureWrite(t, root, "content/manifest.json", committed)
			arguments := append([]string{"--root", root, "--output", t.TempDir()}, test.arguments...)

			err = run(t.Context(), arguments, io.Discard)

			if err == nil || errors.Is(err, content.ErrFinalMediaMissing) != test.finalError {
				t.Fatalf("mode selection: got %v, final-media failure expected=%v", err, test.finalError)
			}
			after, readErr := os.ReadFile(filepath.Join(root, "content/manifest.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if !bytes.Equal(after, committed) {
				t.Fatal("command rewrote the manifest")
			}
		})
	}
}

func TestCommandRejectsInvalidPolicyBeforeIO(t *testing.T) {
	t.Setenv("PACKAGE_MODE", "invalid")
	arguments := []string{"--root", filepath.Join(t.TempDir(), "absent")}

	err := run(t.Context(), arguments, io.Discard)

	if err == nil || !content.ErrInvalid.Has(err) {
		t.Fatalf("invalid mode was not rejected at input: %v", err)
	}
}

func TestNativeNoticeCollection(t *testing.T) {
	root := t.TempDir()
	fixtureWrite(t, root, "LICENSE", []byte("fixture licence"))
	fixtureWrite(t, root, "external/codec.h", []byte("/* Copyright codec author; permission is hereby granted. */\nint implementation_secret(void);\n/* ordinary explanation */"))

	notices, err := moduleNotices(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(notices, []byte("fixture licence")) || !bytes.Contains(notices, []byte("Copyright codec author")) || bytes.Contains(notices, []byte("implementation_secret")) || bytes.Contains(notices, []byte("ordinary explanation")) {
		t.Fatalf("notice extraction leaked code or lost legal text: %s", notices)
	}
}

func TestNoticeCollectionFailsWithoutLicence(t *testing.T) {
	root := t.TempDir()
	fixtureWrite(t, root, "implementation.go", []byte("package fixture"))

	_, err := moduleNotices(t.Context(), root)

	if err == nil {
		t.Fatal("dependency without notices was silently accepted")
	}
}

func fixtureWrite(t *testing.T, root, name string, data []byte) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, data, 0644); err != nil {
		t.Fatal(err)
	}
}
