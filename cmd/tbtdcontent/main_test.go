// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func commandFixture(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	source := os.DirFS("../..")
	err := fs.WalkDir(source, "content", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || name == "content/manifest.json" {
			return nil
		}
		copyCommandInput(t, source, directory, name)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"internal/tbtd/content/campaign.go",
		"internal/tbtd/campaign/story.go",
		"internal/tbtd/campaign/validation.go",
	} {
		copyCommandInput(t, source, directory, name)
	}
	return directory
}

func copyCommandInput(t *testing.T, source fs.FS, directory, name string) {
	t.Helper()
	data, err := fs.ReadFile(source, name)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, filepath.FromSlash(name))
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func commandFiles(t *testing.T, directory string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, walkErr error) error {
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
		files[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestGenerate(t *testing.T) {
	directory := commandFixture(t)
	manifest, err := content.GenerateManifest(t.Context(), os.DirFS(directory))
	if err != nil {
		t.Fatal(err)
	}
	want, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}

	err = run(t.Context(), []string{"generate"}, directory, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(directory, "content", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("generate did not write canonical bytes")
	}
}

func TestVerifyAndUsageNeverWrite(t *testing.T) {
	for _, test := range []struct {
		name      string
		args      []string
		committed []byte
		missing   bool
		wantError bool
	}{
		{name: "development", args: []string{"verify", "-mode", "development-proxy"}},
		{name: "release", args: []string{"verify", "-mode", "release"}, wantError: true},
		{name: "default release", args: []string{"verify"}, wantError: true},
		{name: "missing flag value", args: []string{"verify", "-mode"}, wantError: true},
		{name: "empty mode", args: []string{"verify", "-mode="}, wantError: true},
		{name: "unknown mode", args: []string{"verify", "-mode", "strict"}, wantError: true},
		{name: "no subcommand", wantError: true},
		{name: "unknown subcommand", args: []string{"check"}, wantError: true},
		{name: "generate rejects mode", args: []string{"generate", "-mode", "release"}, wantError: true},
		{name: "extra argument", args: []string{"verify", "-mode", "development-proxy", "extra"}, wantError: true},
		{name: "stale", args: []string{"verify", "-mode", "development-proxy"}, committed: []byte("{}\n"), wantError: true},
		{name: "malformed", args: []string{"verify", "-mode", "development-proxy"}, committed: []byte("{"), wantError: true},
		{name: "missing artifact", args: []string{"verify", "-mode", "development-proxy"}, missing: true, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandFixture(t)
			manifest, err := content.GenerateManifest(t.Context(), os.DirFS(directory))
			if err != nil {
				t.Fatal(err)
			}
			data, err := content.ManifestBytes(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			if test.committed != nil {
				data = test.committed
			}
			if !test.missing {
				if err = os.WriteFile(filepath.Join(directory, "content", "manifest.json"), data, 0444); err != nil {
					t.Fatal(err)
				}
			}
			before := commandFiles(t, directory)
			var output bytes.Buffer

			err = run(t.Context(), test.args, directory, &output)

			if (err != nil) != test.wantError {
				t.Fatalf("command returned %v; want error %v", err, test.wantError)
			}
			if !reflect.DeepEqual(before, commandFiles(t, directory)) {
				t.Fatal("read-only command changed files")
			}
			if len(test.args) == 0 && (err == nil || !strings.Contains(err.Error(), "usage:")) {
				t.Fatal("missing command did not report usage")
			}
		})
	}
}

func TestVerifyInvalidFinalExportsNeverWrite(t *testing.T) {
	for _, mode := range []string{"development-proxy", "release"} {
		for _, missing := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/missing=%v", mode, missing), func(t *testing.T) {
				directory := commandFixture(t)
				fixture := filepath.Join(directory, "content", "fixture")
				if err := os.MkdirAll(fixture, 0700); err != nil {
					t.Fatal(err)
				}
				var picture bytes.Buffer
				if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
					t.Fatal(err)
				}
				for name, data := range map[string][]byte{"source": []byte("fixture source"), "final.png": picture.Bytes()} {
					if err := os.WriteFile(filepath.Join(fixture, name), data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				rights := []byte(`{"schema_version":1,"review_policy":"fixture only","deliveries":[{"asset_id":"ART-END-TABLEAU","source_path":"content/fixture/source","export_path":"content/fixture/final.png"}],"sources":[{"asset_id":"ART-END-TABLEAU","final":true}]}`)
				if err := os.WriteFile(filepath.Join(directory, "content", "catalogue", "provenance.json"), rights, 0600); err != nil {
					t.Fatal(err)
				}
				manifest, err := content.GenerateManifest(t.Context(), os.DirFS(directory))
				if err != nil {
					t.Fatal(err)
				}
				data, err := content.ManifestBytes(t.Context(), manifest)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(directory, "content", "manifest.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
				if missing {
					err = os.Remove(filepath.Join(fixture, "final.png"))
				} else {
					err = os.WriteFile(filepath.Join(fixture, "final.png"), []byte("invalid PNG"), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
				before := commandFiles(t, directory)

				err = run(t.Context(), []string{"verify", "-mode", mode}, directory, io.Discard)

				if err == nil || !reflect.DeepEqual(before, commandFiles(t, directory)) {
					t.Fatal("invalid final export accepted or verification wrote files")
				}
			})
		}
	}
}

func TestCommandExitStatus(t *testing.T) {
	if os.Getenv("TBTDCONTENT_COMMAND_HELPER") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{"tbtdcontent"}, os.Args[i+1:]...)
				main()
				return
			}
		}
		t.Fatal("missing command arguments")
	}
	t.Setenv("TBTDCONTENT_COMMAND_HELPER", "1")
	for _, test := range []struct {
		name string
		args []string
		exit int
	}{
		{name: "development", args: []string{"verify", "-mode", "development-proxy"}},
		{name: "default release", args: []string{"verify"}, exit: 1},
		{name: "bare invocation", exit: 1},
		{name: "invalid mode", args: []string{"verify", "-mode", "invalid"}, exit: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := commandFixture(t)
			manifest, err := content.GenerateManifest(t.Context(), os.DirFS(directory))
			if err != nil {
				t.Fatal(err)
			}
			data, err := content.ManifestBytes(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(directory, "content", "manifest.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			before := commandFiles(t, directory)
			args := append([]string{"-test.run=^TestCommandExitStatus$", "--"}, test.args...)
			command := exec.CommandContext(t.Context(), os.Args[0], args...)
			command.Dir = directory

			output, err := command.CombinedOutput()

			exit := 0
			if err != nil {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					t.Fatal(err)
				}
				exit = exitErr.ExitCode()
			}
			if exit != test.exit || !reflect.DeepEqual(before, commandFiles(t, directory)) {
				t.Fatalf("exit %d, want %d; command must not write: %s", exit, test.exit, output)
			}
			if len(test.args) == 0 && !bytes.Contains(output, []byte("usage:")) {
				t.Fatal("bare invocation did not print usage")
			}
		})
	}
}

func TestGenerateInvalidInputDoesNotReplaceArtifact(t *testing.T) {
	directory := commandFixture(t)
	path := filepath.Join(directory, "content", "manifest.json")
	if err := os.WriteFile(path, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "content", "catalogue", "provenance.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	before := commandFiles(t, directory)

	err := run(t.Context(), []string{"generate"}, directory, io.Discard)

	if err == nil || !reflect.DeepEqual(before, commandFiles(t, directory)) {
		t.Fatal("invalid input was accepted or replaced files")
	}
}
