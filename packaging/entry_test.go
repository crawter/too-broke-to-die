// Copyright (C) 2026 crawter
// All rights reserved.

package packaging

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/session"
)

// This integration test builds the actual program once and uses its extracted
// launcher, not a substituted desktop. Normal startup must acquire the product
// profile and reach the missing-display boundary with internet sockets denied;
// this establishes neither gameplay nor first-frame acceptance.
func TestExtractedEntryOfflineAndProfileIsolation(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native package entry qualification requires Linux x86-64")
	}
	buildDir := t.TempDir()
	native := filepath.Join(buildDir, "the-last-receipt")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", native, "./cmd/tbtd")
	build.Dir = ".."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOFLAGS=")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build actual package entry: %v\n%s", err, output)
	}
	binary, err := os.ReadFile(native)
	if err != nil {
		t.Fatal(err)
	}
	offline := filepath.Join(buildDir, "offline")
	compile := exec.CommandContext(ctx, "cc", "-std=c11", "-Wall", "-Werror", "testdata/offline.c", "-o", offline)
	if output, compileErr := compile.CombinedOutput(); compileErr != nil {
		t.Fatalf("compile offline boundary: %v\n%s", compileErr, output)
	}
	if output, probeErr := exec.CommandContext(ctx, offline).CombinedOutput(); probeErr != nil {
		t.Fatalf("kernel internet-socket denial probe: %v\n%s", probeErr, output)
	}

	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(mode), func(t *testing.T) {
			files, options := distributionFixture(t, mode)
			options.Executable = binary
			bundle, packageErr := New(t.Context(), files, options)
			if packageErr != nil {
				t.Fatal(packageErr)
			}
			installed := filepath.Join(t.TempDir(), "installation with spaces")
			extractFixture(t, installed, unpackArchive(t, archiveBytes(t, bundle)))
			dataHome := t.TempDir()
			legacy := filepath.Join(dataHome, "hexforge", strings.Join([]string{"too", "broke", "to", "die"}, "-"))
			if mkdirErr := os.MkdirAll(legacy, 0700); mkdirErr != nil {
				t.Fatal(mkdirErr)
			}
			oldSave := filepath.Join(legacy, "progress.a.json")
			oldBytes := []byte(`{"magic":"TBTD-SAVE","schema_version":1,"campaign_id":"00000000-0000-4000-8000-000000000001"}`)
			assertForeignSaveRefused(t, installed, oldBytes)
			if writeErr := os.WriteFile(oldSave, oldBytes, 0400); writeErr != nil {
				t.Fatal(writeErr)
			}
			legacyRoot, openErr := platform.OpenRoot(t.Context(), legacy)
			if openErr != nil {
				t.Fatal(openErr)
			}
			t.Cleanup(func() {
				if closeErr := legacyRoot.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			})
			legacyLock, lockErr := legacyRoot.LockProfile(t.Context())
			if lockErr != nil {
				t.Fatal(lockErr)
			}
			t.Cleanup(func() {
				if closeErr := legacyLock.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			})
			before, statErr := os.Stat(oldSave)
			if statErr != nil {
				t.Fatal(statErr)
			}
			legacyBefore, statErr := os.Stat(legacy)
			if statErr != nil {
				t.Fatal(statErr)
			}
			profile := filepath.Join(dataHome, "hexforge", "the-last-receipt")
			environment := append(os.Environ(), "HOME="+t.TempDir(), "XDG_DATA_HOME="+dataHome, "DISPLAY=", "WAYLAND_DISPLAY=", "HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1")
			launch := filepath.Join(installed, "launch.sh")
			childCtx, stop := context.WithTimeout(t.Context(), 10*time.Second)
			defer stop()
			help := exec.CommandContext(childCtx, offline, launch, "-h")
			help.Dir, help.Env = t.TempDir(), environment

			output, helpErr := help.CombinedOutput()
			if helpErr != nil {
				t.Fatalf("extracted executable help offline: %v\n%s", helpErr, output)
			}

			if !bytes.Contains(output, []byte("Usage of the-last-receipt:")) || !bytes.Contains(output, []byte("asset-mode")) || !bytes.Contains(output, []byte("windowed")) {
				t.Fatalf("actual entrypoint flags missing: %s", output)
			}
			if _, profileErr := os.Stat(profile); !errors.Is(profileErr, os.ErrNotExist) {
				t.Fatalf("help unexpectedly acquired a profile: %v", profileErr)
			}
			startup := exec.CommandContext(childCtx, offline, launch, "-windowed")
			startup.Dir, startup.Env = t.TempDir(), environment

			startupOutput, startupErr := startup.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(startupErr, &exit) || exit.ExitCode() != 1 || childCtx.Err() != nil {
				t.Fatalf("normal offline startup did not exit at the missing-display boundary: %v\n%s", startupErr, startupOutput)
			}

			if !bytes.Contains(startupOutput, []byte("Error class: GraphicsUnavailable.")) {
				t.Fatalf("normal startup failed before graphics acquisition: %s", startupOutput)
			}
			lockInfo, lockErr := os.Stat(filepath.Join(profile, "profile.lock"))
			if lockErr != nil || !lockInfo.Mode().IsRegular() {
				t.Fatalf("normal startup did not acquire its own profile: %v", lockErr)
			}
			operational, logErr := os.ReadFile(filepath.Join(profile, "logs", "current.jsonl"))
			if logErr != nil {
				t.Fatalf("normal startup did not initialize profile diagnostics: %v", logErr)
			}
			digest := sha256.Sum256(files["content/manifest.json"].Data)
			if !bytes.Contains(operational, []byte(`"content_digest":"`+hex.EncodeToString(digest[:])+`"`)) {
				t.Fatalf("normal startup did not load the extracted content: %s", operational)
			}
			fatalLog, logErr := os.ReadFile(filepath.Join(profile, "logs", "startup.0.log"))
			if logErr != nil || !bytes.Contains(fatalLog, []byte("Error class: GraphicsUnavailable.")) {
				t.Fatalf("missing-display failure was not recorded in the product profile: %v\n%s", logErr, fatalLog)
			}
			after, statErr := os.Stat(oldSave)
			if statErr != nil {
				t.Fatal(statErr)
			}
			unchanged, readErr := os.ReadFile(oldSave)
			if readErr != nil {
				t.Fatal(readErr)
			}
			entries, readErr := os.ReadDir(legacy)
			if readErr != nil {
				t.Fatal(readErr)
			}
			legacyAfter, statErr := os.Stat(legacy)
			if statErr != nil {
				t.Fatal(statErr)
			}
			if !bytes.Equal(unchanged, oldBytes) || !before.ModTime().Equal(after.ModTime()) || before.Mode() != after.Mode() || len(entries) != 2 || !legacyBefore.ModTime().Equal(legacyAfter.ModTime()) || legacyBefore.Mode() != legacyAfter.Mode() {
				t.Fatal("normal packaged startup changed the locked old product save/profile")
			}
		})
	}
}

func TestLauncherFixesModeAndPreservesArguments(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(mode), func(t *testing.T) {
			directory := t.TempDir()
			// This recorder substitutes only the launcher's exec boundary. The
			// offline integration test above executes the actual desktop binary.
			extractFixture(t, directory, map[string]entry{
				"launch.sh":        {data: launcher(mode), mode: 0755},
				"the-last-receipt": {data: []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), mode: 0755},
			})
			command := exec.CommandContext(t.Context(), filepath.Join(directory, "launch.sh"), "-windowed", "one argument")
			command.Dir = t.TempDir()

			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatal(err)
			}

			want := "-asset-mode=" + string(mode) + "\n-windowed\none argument\n"
			if string(output) != want {
				t.Fatalf("arguments %q; want %q", output, want)
			}
			for _, override := range []string{"-asset-mode=release", "--asset-mode", "-asset-mode"} {
				attempt := exec.CommandContext(t.Context(), filepath.Join(directory, "launch.sh"), override)
				if overrideOutput, overrideErr := attempt.CombinedOutput(); overrideErr == nil || !strings.Contains(string(overrideOutput), "fixed by this package") {
					t.Fatalf("policy override reached executable: %v %s", overrideErr, overrideOutput)
				}
			}
		})
	}
}

func assertForeignSaveRefused(t *testing.T, installation string, oldBytes []byte) {
	t.Helper()
	filesystem := os.DirFS(installation)
	definitions, _, err := content.LoadCompleteCampaign(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	service, err := campaign.New(t.Context(), definitions)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := content.GenerateManifest(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	data, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	codec, err := persistence.NewLevelCodec(t.Context(), service, definitions, persistence.Compatibility{ProductVersion: "fixture", ContentVersion: "the-last-receipt-1", ManifestDigest: hex.EncodeToString(digest[:])}, nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = codec.Decode(t.Context(), oldBytes)

	var incompatible *persistence.RevisionError
	if !errors.As(err, &incompatible) || incompatible.Code != session.ContentIncompatible {
		t.Fatalf("installed product accepted a foreign save: %v", err)
	}
}

func writeFixture(t *testing.T, directory string, files fstest.MapFS) {
	t.Helper()
	entries := make(map[string]entry)
	for name, file := range files {
		entries[name] = entry{data: file.Data, mode: 0644}
	}
	extractFixture(t, directory, entries)
}

func extractFixture(t *testing.T, directory string, entries map[string]entry) {
	t.Helper()
	for name, file := range entries {
		if !fs.ValidPath(name) {
			t.Fatalf("invalid fixture path %s", name)
		}
		filename := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, file.data, file.mode); err != nil {
			t.Fatal(err)
		}
	}
}
