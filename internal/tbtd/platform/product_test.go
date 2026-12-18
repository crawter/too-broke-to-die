// Copyright (C) 2026 crawter
// All rights reserved.

package platform

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProductProfileIsolation(t *testing.T) {
	base := t.TempDir()
	inputs := DirectoryInputs{
		Getenv:       func(string) string { return base },
		HomeDir:      func() (string, error) { return "", errors.New("unexpected home lookup") },
		LocalAppData: func() (string, error) { return base, nil },
	}
	legacy := filepath.Join(base, "hexforge", strings.Join([]string{"too", "broke", "to", "die"}, "-"))
	if runtime.GOOS == "windows" {
		legacy = filepath.Join(base, "Hexforge", strings.Join([]string{"Too", "Broke", "To", "Die"}, ""))
	}
	if err := os.MkdirAll(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	oldSave := filepath.Join(legacy, "progress.a.json")
	oldBytes := []byte("foreign product save must remain untouched")
	if err := os.WriteFile(oldSave, oldBytes, 0400); err != nil {
		t.Fatal(err)
	}
	oldInfo, err := os.Stat(oldSave)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "hexforge", "the-last-receipt")
	if runtime.GOOS == "windows" {
		want = filepath.Join(base, "Hexforge", "TheLastReceipt")
	}

	path, err := ProductDataDirectory(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}

	if path != want || path == legacy {
		t.Fatalf("profile identity: %q, want %q", path, want)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("directory lookup created the profile: %v", err)
	}
	root, err := CreateRoot(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	lock, err := root.LockProfile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := lock.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if _, err = root.ReadFile(t.Context(), "progress.a.json", 1024); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("product profile read a foreign save: %v", err)
	}
	data, err := os.ReadFile(oldSave)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(oldSave)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, oldBytes) || !info.ModTime().Equal(oldInfo.ModTime()) || info.Mode() != oldInfo.Mode() || len(entries) != 1 || entries[0].Name() != "progress.a.json" {
		t.Fatal("new profile access altered the old profile or save")
	}
}
