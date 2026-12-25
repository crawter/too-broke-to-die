// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/qualification"
	"too-broke-to-die/packaging"
)

// These routes consume only archive entries: the session cannot fall back to
// the source filesystem. The executable is real but is not executed by these
// routes. TestExtractedEntryOfflineAndProfileIsolation covers that other boundary.
func TestPackagedCampaignQualification(t *testing.T) {
	installed := qualificationInstallation(t)

	t.Run("quay detach replace freight acknowledgment restart and inspection", func(t *testing.T) {
		RunLanternQuay(t.Context(), t, installed)
	})
	t.Run("continuous campaign and storage recovery", func(t *testing.T) {
		route := NewHarness(t.Context(), t, installed, NewMemoryStore(t.Context()))
		route.Start(t.Context())

		manifestBytes, err := fs.ReadFile(installed, "content/manifest.json")
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := content.LoadInstalledRuntimeManifest(t.Context(), installed, manifestBytes, content.VerifyRelease)
		if err != nil {
			t.Fatal(err)
		}
		bindings, err := content.NewAssetBindings(t.Context(), manifest)
		if err != nil {
			t.Fatal(err)
		}
		backdrops := map[content.LocationID]string{
			content.LevelLanternQuay: "bg-quay-back", content.LevelBrassStairs: "bg-stairs-back",
			content.LevelTallyLoft: "bg-loft-back", content.LevelPierNine: "bg-pier-back",
			content.LevelCountingHouseGate: "bg-counting-house-gate-back", content.LevelSutureAnnex: "bg-annex-ward-back",
			content.LevelDrownedPumps: "bg-pumps-back", content.LevelCountingHouseHall: "bg-hall-back",
			content.LevelVault: "bg-vault-back", content.LevelClosingSeal: "bg-closing-seal-back",
		}

		playCampaignObserved(t, route, func(level content.LocationID) {
			id, proxy, ok := bindings.ResolveAsset("level-"+string(level), content.AssetBackdrop)
			if !ok || proxy || id != backdrops[level] {
				t.Fatalf("%s: archive playback did not select its delivered backdrop: %q", level, id)
			}
			if _, err := fs.Stat(installed, "content/art/"+id+".png"); err != nil {
				t.Fatal(err)
			}
		})

		state := route.store.Snapshot().Data(t.Context())
		checkRoute(t, len(state.Receipts) == 8 && len(state.Defeated) == 2 && len(state.Checkpoints) == 9 && state.Completed && state.SealedEnding == "ending-dispute-registered", "archive campaign did not commit the complete fixed ending")
		verifyCampaignScreenplay(t, route)
		verifyCampaignReceipts(t, route)
		verifyCampaignSealed(t, route)
		verifyCampaignCrashCuts(t, route)
	})
}

func qualificationInstallation(t *testing.T) fs.FS {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("archive-backed native build requires Linux x86-64; scripted evidence remains unexecuted")
	}
	root, err := os.OpenRoot("../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	original, err := root.ReadFile("content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	files := make(fstest.MapFS)
	for _, directory := range []string{"content", "packaging"} {
		if err = fs.WalkDir(root.FS(), directory, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			data, readErr := root.ReadFile(name)
			if readErr != nil {
				return readErr
			}
			files[name] = &fstest.MapFile{Data: data}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"README.md", "docs/release.md", "docs/steam.md"} {
		data, readErr := root.ReadFile(name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	// A stale committed artifact must be reported, not silently repaired in the
	// checkout or mistaken for a successfully packaged candidate. This fixture
	// independently encodes current inputs in memory to test archive selection.
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		verifyErr := content.VerifyManifest(t.Context(), root.FS(), original, mode)
		logQualificationProbe(t, qualification.Completed("source working tree", qualification.Release, []string{"read-only committed manifest verification", string(mode)}, verifyErr))
	}
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"] = &fstest.MapFile{Data: encoded}
	binary := qualificationBinary(t)
	// The Go notice is real. This fixture does not claim the complete production
	// dependency-notice collection performed by cmd/tbtdpackage.
	noticeCtx, cancelNotice := context.WithTimeout(t.Context(), time.Minute)
	goRoot, err := exec.CommandContext(noticeCtx, "go", "env", "GOROOT").Output()
	cancelNotice()
	if err != nil {
		t.Fatal(err)
	}
	notice, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goRoot)), "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	options := packaging.Options{Mode: content.VerifyDevelopmentProxy, Executable: binary, Notices: map[string][]byte{"licenses/go.txt": notice}}
	bundle, err := packaging.New(t.Context(), files, options)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err = bundle.Write(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	installed := qualificationArchive(t, bundle.Name(), output.Bytes())
	installedBytes, err := fs.ReadFile(installed, "content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installedBytes, encoded) {
		t.Fatal("archive manifest differs from the verified source inventory")
	}
	if _, err = content.LoadInstalledManifest(t.Context(), installed, installedBytes, content.VerifyDevelopmentProxy); err != nil {
		t.Fatal(err)
	}
	verifyQualificationArchive(t, installed, installedBytes, files, manifest)
	if _, _, err = content.LoadCompleteCampaign(t.Context(), installed); err != nil {
		t.Fatal(err)
	}
	for _, record := range manifest.Records {
		if record.Status != content.AssetReferenceOnly && record.Status != content.AssetRejected {
			continue
		}
		for _, name := range []string{record.SourcePath, record.ExportPath} {
			if name == "" {
				continue
			}
			if _, statErr := fs.Stat(installed, name); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("reference/rejected image entered runtime archive: %s (%v)", name, statErr)
			}
		}
	}
	after, err := root.ReadFile("content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) || !bytes.Equal(files["content/manifest.json"].Data, encoded) {
		t.Fatal("qualification changed the source or isolated manifest")
	}
	t.Logf("archive fixture only: executable sha256=%x; isolated manifest sha256=%x; archive sha256=%x; explicit development-proxy; not a release package or native gameplay result", sha256.Sum256(binary), sha256.Sum256(encoded), sha256.Sum256(output.Bytes()))
	return installed
}

func verifyQualificationArchive(t *testing.T, installed fstest.MapFS, committed []byte, source fstest.MapFS, manifest *content.Manifest) {
	t.Helper()
	// Regenerate from the extracted registers and runtime files. Only the
	// scheduled authoring sidecars, deliberately omitted from the archive,
	// come from source; a missing archive export must not fall back to source.
	verification := maps.Clone(installed)
	for _, record := range manifest.Records {
		if name := record.PictureSidecarPath(); name != "" {
			if installed[name] != nil || source[name] == nil {
				t.Fatalf("expected %s only in source", name)
			}
			verification[name] = source[name]
		}
	}

	if err := content.VerifyManifest(t.Context(), verification, committed, content.VerifyDevelopmentProxy); err != nil {
		t.Fatalf("extracted archive cannot reproduce its committed manifest: %v", err)
	}

	t.Run("stale archive register is rejected", func(t *testing.T) {
		const register = "content/catalogue/visuals.json"
		original, err := fs.ReadFile(verification, register)
		if err != nil {
			t.Fatal(err)
		}
		changed := bytes.Replace(original, []byte("Quay gantries and estuary."), []byte("Quay gantries and distant estuary."), 1)
		if bytes.Equal(changed, original) {
			t.Fatal("archive fixture has no Quay direction to change")
		}
		modified := maps.Clone(verification)
		modified[register] = &fstest.MapFile{Data: changed}

		err = content.VerifyManifest(t.Context(), modified, committed, content.VerifyDevelopmentProxy)

		if !content.ErrInvalid.Has(err) || !strings.Contains(err.Error(), "committed manifest differs from generated bytes") {
			t.Fatalf("archive with stale authored inventory was not rejected: %v", err)
		}
	})
}

func qualificationBinary(t *testing.T) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	filename := filepath.Join(t.TempDir(), "the-last-receipt")
	command := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", filename, "./cmd/tbtd")
	command.Dir = "../../.."
	command.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOFLAGS=")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("archive fixture executable build: %v\n%s", err, output)
	}
	binary, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return binary
}

func qualificationArchive(t *testing.T, prefix string, data []byte) fstest.MapFS {
	t.Helper()
	compressed, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := compressed.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	reader := tar.NewReader(compressed)
	installed := make(fstest.MapFS)
	for {
		header, readErr := reader.Next()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			t.Fatal(readErr)
		}
		name, ok := strings.CutPrefix(header.Name, prefix+"/")
		if !ok || !fs.ValidPath(name) || header.Typeflag != tar.TypeReg || installed[name] != nil || (header.Mode != 0644 && header.Mode != 0755) {
			t.Fatalf("unsafe or duplicate archive entry %q", header.Name)
		}
		payload, readErr := io.ReadAll(reader)
		if readErr != nil {
			t.Fatal(readErr)
		}
		installed[name] = &fstest.MapFile{Data: payload, Mode: fs.FileMode(header.Mode)}
	}
	return installed
}

func logQualificationProbe(t *testing.T, result qualification.Result) {
	t.Helper()
	var log bytes.Buffer
	if err := result.Write(t.Context(), &log); err != nil {
		t.Fatal(err)
	}
	t.Logf("observed verification (not an aggregate pass): %s", log.String())
}
