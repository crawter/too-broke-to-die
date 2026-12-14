// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type fileSnapshot struct {
	Digest   [sha256.Size]byte
	Mode     fs.FileMode
	Modified time.Time
}

func snapshotFiles(t *testing.T, root string) map[string]fileSnapshot {
	t.Helper()
	files := make(map[string]fileSnapshot)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files[path] = fileSnapshot{Digest: sha256.Sum256(data), Mode: info.Mode(), Modified: info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func contentFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, directory := range []string{"catalogue", "data"} {
		source := os.DirFS(filepath.Join("..", "..", "content", directory))
		err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			target := filepath.Join(root, "content", directory, filepath.FromSlash(name))
			if entry.IsDir() {
				return os.MkdirAll(target, 0755)
			}
			data, err := fs.ReadFile(source, name)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{
		"internal/tbtd/content/campaign.go",
		"internal/tbtd/campaign/story.go",
		"internal/tbtd/campaign/validation.go",
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(source)))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, filepath.FromSlash(source))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func contentCommand(t *testing.T, binary string, args ...string) ([]byte, error) {
	t.Helper()
	command := exec.CommandContext(t.Context(), binary, args...)
	command.Dir = t.TempDir()
	return command.CombinedOutput()
}

func TestContentCommands(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "tbtdcontent")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, output)
	}

	t.Run("generation is explicit and deterministic", func(t *testing.T) {
		root := contentFixture(t)
		manifestPath := filepath.Join(root, "content", "manifest.json")

		output, err := contentCommand(t, binary, "generate", "-root", root)
		if err != nil {
			t.Fatalf("generate: %v: %s", err, output)
		}

		first, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(first) {
			t.Fatal("generation did not write JSON")
		}
		output, err = contentCommand(t, binary, "generate", "-root", root)
		if err != nil {
			t.Fatalf("repeat generation: %v: %s", err, output)
		}
		second, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, second) {
			t.Fatal("generation is not deterministic")
		}
		matches, err := filepath.Glob(filepath.Join(root, "content", ".manifest-*.tmp"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatal("generation leaked temporary files")
		}
	})

	for _, test := range []struct {
		name      string
		args      []string
		generate  bool
		mutate    func(*testing.T, string)
		wantError bool
	}{
		{name: "no implicit generation", wantError: true},
		{name: "missing artifact is not repaired", args: []string{"verify", "-mode", "dev-proxy"}, wantError: true},
		{name: "development proxies", args: []string{"verify", "-mode", "dev-proxy"}, generate: true},
		{name: "release rejects proxies and missing finals", args: []string{"verify", "-mode", "release"}, generate: true, wantError: true},
		{name: "verification mode required", args: []string{"verify"}, generate: true, wantError: true},
		{name: "unknown verification mode", args: []string{"verify", "-mode", "invalid"}, generate: true, wantError: true},
		{name: "extra arguments rejected", args: []string{"verify", "-mode", "dev-proxy", "extra"}, generate: true, wantError: true},
		{name: "altered export is not repaired", args: []string{"verify", "-mode", "dev-proxy"}, generate: true, mutate: func(t *testing.T, root string) {
			t.Helper()
			path := filepath.Join(root, "content", "data", "ru-interface.json")
			file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, writeErr := file.WriteString("\n")
			closeErr := file.Close()
			if writeErr != nil || closeErr != nil {
				t.Fatalf("alter export: %v, %v", writeErr, closeErr)
			}
		}, wantError: true},
		{name: "missing export is not repaired", args: []string{"verify", "-mode", "dev-proxy"}, generate: true, mutate: func(t *testing.T, root string) {
			t.Helper()
			if err := os.Remove(filepath.Join(root, "content", "data", "ru-interface.json")); err != nil {
				t.Fatal(err)
			}
		}, wantError: true},
		{name: "failed generation preserves artifact", args: []string{"generate"}, generate: true, mutate: func(t *testing.T, root string) {
			t.Helper()
			path := filepath.Join(root, "content", "catalogue", "audio.json")
			if err := os.WriteFile(path, []byte("{"), 0644); err != nil {
				t.Fatal(err)
			}
		}, wantError: true},
		{name: "invalid metadata is not repaired", args: []string{"verify", "-mode", "dev-proxy"}, generate: true, mutate: func(t *testing.T, root string) {
			t.Helper()
			path := filepath.Join(root, "content", "manifest.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data = bytes.Replace(data, []byte(`"schema_version": 1`), []byte(`"schema_version": 99`), 1)
			if err := os.WriteFile(path, data, 0644); err != nil {
				t.Fatal(err)
			}
		}, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := contentFixture(t)
			if test.generate {
				if output, err := contentCommand(t, binary, "generate", "-root", root); err != nil {
					t.Fatalf("generate fixture: %v: %s", err, output)
				}
			}
			if test.mutate != nil {
				test.mutate(t, root)
			}
			before := snapshotFiles(t, root)
			args := append(append([]string(nil), test.args...), "-root", root)

			output, err := contentCommand(t, binary, args...)

			if (err != nil) != test.wantError {
				t.Fatalf("command %v: error %v, want error %v: %s", args, err, test.wantError, output)
			}
			if !reflect.DeepEqual(before, snapshotFiles(t, root)) {
				t.Fatal("verification or refused command changed files, modes or modification times")
			}
		})
	}
}
