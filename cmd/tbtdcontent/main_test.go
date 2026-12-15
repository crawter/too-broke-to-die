// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func commandInputs(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	root, err := os.OpenRoot("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, source := range []string{"content", "internal/tbtd/content/campaign.go", "internal/tbtd/campaign/story.go", "internal/tbtd/campaign/validation.go"} {
		err := fs.WalkDir(root.FS(), source, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || name == "content/manifest.json" {
				return nil
			}
			data, err := fs.ReadFile(root.FS(), name)
			if err != nil {
				return err
			}
			path := filepath.Join(directory, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			return os.WriteFile(path, data, 0600)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestGenerateCommand(t *testing.T) {
	directory := commandInputs(t)
	var output bytes.Buffer

	err := run(t.Context(), []string{"generate"}, directory, &output)
	if err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := fs.ReadFile(root.FS(), "content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := content.VerifyManifest(t.Context(), root.FS(), data, content.VerifyDevelopmentProxy); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"generate"}, directory, &output); err != nil {
		t.Fatal(err)
	}
	repeated, err := fs.ReadFile(root.FS(), "content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, repeated) {
		t.Fatal("explicit generation is not deterministic")
	}
}

func TestVerifyCommandReadOnly(t *testing.T) {
	for _, test := range []struct {
		name      string
		args      []string
		data      []byte
		canonical bool
		pass      bool
	}{
		{name: "development", args: []string{"verify", "-mode", "development-proxy"}, canonical: true, pass: true},
		{name: "release", args: []string{"verify", "-mode", "release"}, canonical: true},
		{name: "default release", args: []string{"verify"}, canonical: true},
		{name: "missing mode value", args: []string{"verify", "-mode"}, canonical: true},
		{name: "empty mode", args: []string{"verify", "-mode="}, canonical: true},
		{name: "invalid mode", args: []string{"verify", "-mode", "other"}, canonical: true},
		{name: "no subcommand", canonical: true},
		{name: "unknown subcommand", args: []string{"check"}, canonical: true},
		{name: "generate arguments", args: []string{"generate", "extra"}, canonical: true},
		{name: "verify arguments", args: []string{"verify", "extra"}, canonical: true},
		{name: "unknown flag", args: []string{"verify", "-unknown"}, canonical: true},
		{name: "malformed", args: []string{"verify", "-mode", "development-proxy"}, data: []byte("{")},
		{name: "stale", args: []string{"verify", "-mode", "development-proxy"}, data: []byte(`{"schema_version":0}`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			root, err := os.OpenRoot(directory)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			})
			data := bytes.Clone(test.data)
			if test.canonical {
				manifest, err := content.GenerateManifest(t.Context(), root.FS())
				if err != nil {
					t.Fatal(err)
				}
				data, err = content.ManifestBytes(t.Context(), manifest)
				if err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(directory, "content", "manifest.json")
			if err := os.WriteFile(path, data, 0444); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer

			err = run(t.Context(), test.args, directory, &output)

			if (err == nil) != test.pass {
				t.Fatalf("command: %v; want pass %v", err, test.pass)
			}
			if len(test.args) == 0 && output.Len() == 0 {
				t.Error("missing usage")
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, after) {
				t.Fatal("command repaired the artifact it was checking")
			}
		})
	}
}

func TestVerifyMissingArtifact(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
	}{
		{name: "verify", args: []string{"verify", "-mode", "development-proxy"}},
		{name: "no command"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			path := filepath.Join(directory, "content", "manifest.json")
			var output bytes.Buffer

			err := run(t.Context(), test.args, directory, &output)

			if err == nil {
				t.Fatal("missing artifact or command accepted")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("command created missing artifact: %v", err)
			}
		})
	}
}

func TestGenerateFailurePreservesArtifact(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
		data []byte
	}{
		{name: "invalid input", path: "content/catalogue/provenance.json", data: []byte("{")},
		{name: "occupied staging file", path: "content/.manifest.tmp", data: []byte("another generator owns this file")},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			artifact := filepath.Join(directory, "content", "manifest.json")
			before := []byte("installed manifest is preserved even when stale")
			if err := os.WriteFile(artifact, before, 0600); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(directory, filepath.FromSlash(test.path))
			if err := os.WriteFile(path, test.data, 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer

			err := run(t.Context(), []string{"generate"}, directory, &output)

			if err == nil {
				t.Fatal("generation unexpectedly succeeded")
			}
			after, err := os.ReadFile(artifact)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatal("failed generation replaced the artifact")
			}
			unchanged, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(test.data, unchanged) {
				t.Fatal("failed generation modified another file")
			}
		})
	}
}
