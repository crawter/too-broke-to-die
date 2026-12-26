// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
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
	names, err := content.EnglishCatalogueFiles(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	const exportedPicture = "item-tally-projectile"
	visuals, err := content.LoadVisualAssets(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	records := visuals.Records(t.Context())
	for i := range records {
		// Command tests exercise a real processed PNG without copying and
		// decoding a whole campaign to check the command's file semantics.
		if records[i].Status == content.AssetAccepted && records[i].ID != exportedPicture {
			records[i].Status = content.AssetProxy
		}
	}
	register, err := json.Marshal(struct {
		SchemaVersion int                    `json:"schema_version"`
		Records       []content.VisualRecord `json:"records"`
	}{SchemaVersion: 2, Records: records})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(names, []string{
		"content/art/" + exportedPicture + ".png",
		"content/art/" + exportedPicture + ".json",
		"content/catalogue/audio.json",
		"content/catalogue/fonts.json",
		"content/catalogue/provenance.json",
		"content/data/audio/bindings.json",
	}...) {
		data, err := fs.ReadFile(root.FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(directory, "content", "catalogue", "visuals.json"), register, 0600); err != nil {
		t.Fatal(err)
	}
	return directory
}

func commandManifest(t *testing.T, directory string) []byte {
	t.Helper()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	data, err := fs.ReadFile(root.FS(), "content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := content.VerifyManifest(t.Context(), root.FS(), data, content.VerifyDevelopmentProxy); err != nil {
		t.Fatal(err)
	}
	return data
}

func assertCommandStaging(t *testing.T, directory string, want map[string]string) {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(directory, "content", ".manifest*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != len(want) {
		t.Errorf("staging files = %v; want %d files", names, len(want))
	}
	for _, name := range names {
		expected, ok := want[filepath.Base(name)]
		if !ok {
			t.Errorf("unexpected staging file %s", name)
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != expected {
			t.Errorf("staging file %s = %q; want %q", name, data, expected)
		}
	}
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
	assertCommandStaging(t, directory, nil)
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
			staging := map[string]string{
				".manifest.tmp":        "incomplete legacy manifest",
				".manifest-active.tmp": "incomplete active manifest",
			}
			for name, partial := range staging {
				if err := os.WriteFile(filepath.Join(directory, "content", name), []byte(partial), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var output bytes.Buffer

			err = run(t.Context(), test.args, directory, &output)
			if (err == nil) != test.pass {
				t.Fatalf("command: %v; want pass %v", err, test.pass)
			}

			assertCommandStaging(t, directory, staging)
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

func TestVerifyProxyCommandReadOnly(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		pass bool
	}{
		{name: "explicit development", args: []string{"verify", "-mode", "development-proxy"}, pass: true},
		{name: "explicit release", args: []string{"verify", "-mode", "release"}},
		{name: "default release", args: []string{"verify"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			register := struct {
				SchemaVersion int                    `json:"schema_version"`
				Records       []content.VisualRecord `json:"records"`
			}{SchemaVersion: 1, Records: []content.VisualRecord{{ID: "ART-FIXTURE", Kind: "prop", Direction: "synthetic fixture", Bindings: []string{}, States: []string{}, Palette: []string{}, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"}}}}
			data, err := json.Marshal(register)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "content", "catalogue", "visuals.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := run(t.Context(), []string{"generate"}, directory, &output); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(directory, "content", "manifest.json")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			err = run(t.Context(), test.args, directory, &output)
			if (err == nil) != test.pass {
				t.Fatalf("proxy command = %v; want pass %v", err, test.pass)
			}
			if !test.pass && !errors.Is(err, content.ErrFinalMediaMissing) {
				t.Fatalf("release failed for a reason other than proxy refusal: %v", err)
			}

			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatal("proxy verification rewrote the artifact")
			}
			assertCommandStaging(t, directory, nil)
		})
	}
}

func TestVerifyValidationFailureReadOnly(t *testing.T) {
	directory := commandInputs(t)
	var output bytes.Buffer
	if err := run(t.Context(), []string{"generate"}, directory, &output); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(directory, "content", "manifest.json")
	before, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "content", "catalogue", "fonts.json"), []byte(`{"schema_version":0,"records":[]}`), 0600); err != nil {
		t.Fatal(err)
	}

	err = run(t.Context(), []string{"verify", "-mode", "development-proxy"}, directory, &output)

	if !content.ErrInvalid.Has(err) {
		t.Fatalf("invalid authored register accepted: %v", err)
	}
	after, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("failed validation rewrote the artifact")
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

func TestGenerateInterruptedStaging(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
	}{
		{name: "fixed staging", path: ".manifest.tmp"},
		{name: "unique staging", path: ".manifest-interrupted.tmp"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			partial := `{"schema_version":`
			if err := os.WriteFile(filepath.Join(directory, "content", test.path), []byte(partial), 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer

			err := run(t.Context(), []string{"generate"}, directory, &output)
			if err != nil {
				t.Fatal(err)
			}

			commandManifest(t, directory)
			assertCommandStaging(t, directory, map[string]string{test.path: partial})
		})
	}
}

func TestGenerateActiveStaging(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
	}{
		{name: "fixed staging", path: ".manifest.tmp"},
		{name: "unique staging", path: ".manifest-active.tmp"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			path := filepath.Join(directory, "content", test.path)
			writer, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := writer.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := writer.WriteString("partial"); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer

			err = run(t.Context(), []string{"generate"}, directory, &output)
			if err != nil {
				t.Fatal(err)
			}

			commandManifest(t, directory)
			assertCommandStaging(t, directory, map[string]string{test.path: "partial"})
			// The other writer must be able to finish through its original handle.
			if _, err := writer.WriteString(" complete"); err != nil {
				t.Fatal(err)
			}
			assertCommandStaging(t, directory, map[string]string{test.path: "partial complete"})
		})
	}
}

func TestGenerateFailurePreservesArtifact(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
		data []byte
	}{
		{name: "malformed input", path: "content/catalogue/provenance.json", data: []byte("{")},
		{name: "invalid register", path: "content/catalogue/fonts.json", data: []byte(`{"schema_version":0,"records":[]}`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandInputs(t)
			var output bytes.Buffer
			if err := run(t.Context(), []string{"generate"}, directory, &output); err != nil {
				t.Fatal(err)
			}
			before := commandManifest(t, directory)
			artifact := filepath.Join(directory, "content", "manifest.json")
			path := filepath.Join(directory, filepath.FromSlash(test.path))
			if err := os.WriteFile(path, test.data, 0600); err != nil {
				t.Fatal(err)
			}
			staging := map[string]string{
				".manifest.tmp":             "interrupted legacy manifest",
				".manifest-interrupted.tmp": "interrupted unique manifest",
			}
			for name, partial := range staging {
				if err := os.WriteFile(filepath.Join(directory, "content", name), []byte(partial), 0600); err != nil {
					t.Fatal(err)
				}
			}

			err := run(t.Context(), []string{"generate"}, directory, &output)
			if err == nil {
				t.Fatal("generation unexpectedly succeeded")
			}

			after, err := os.ReadFile(artifact)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatal("failed generation replaced the valid installed manifest")
			}
			unchanged, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(test.data, unchanged) {
				t.Fatal("failed generation modified another file")
			}
			assertCommandStaging(t, directory, staging)
		})
	}
}

func TestGenerateInstallFailureCleansStaging(t *testing.T) {
	directory := commandInputs(t)
	if err := os.Mkdir(filepath.Join(directory, "content", "manifest.json"), 0755); err != nil {
		t.Fatal(err)
	}
	staging := map[string]string{".manifest-active.tmp": "another generator's partial output"}
	for name, partial := range staging {
		if err := os.WriteFile(filepath.Join(directory, "content", name), []byte(partial), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var output bytes.Buffer

	err := run(t.Context(), []string{"generate"}, directory, &output)
	if err == nil {
		t.Fatal("generation replaced a directory with a manifest")
	}

	assertCommandStaging(t, directory, staging)
	info, err := os.Stat(filepath.Join(directory, "content", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatal("failed installation modified its destination")
	}
}

func TestHelpNeedsNoCheckout(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"generate", "-h"}, {"verify", "--help"}} {
		var output bytes.Buffer
		err := run(t.Context(), args, filepath.Join(t.TempDir(), "absent"), &output)
		if err != nil && !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%v: %v", args, err)
		}
		if !bytes.Contains(output.Bytes(), []byte("verify")) {
			t.Errorf("%v: missing usage in %q", args, output.String())
		}
	}
}
