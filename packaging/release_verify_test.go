// Copyright (C) 2026 crawter
// All rights reserved.

package packaging

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/content"
)

func TestArchiveManifestLoadsWithoutSourceOverlay(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(mode), func(t *testing.T) {
			files, options := distributionFixture(t, mode)
			const canvas = "content/candidates/source.xcf"
			setVisualSource(t, files, canvas)
			before := bytes.Clone(files["content/manifest.json"].Data)
			bundle, err := New(t.Context(), files, options)
			if err != nil {
				t.Fatal(err)
			}
			entries := unpackArchive(t, archiveBytes(t, bundle))
			installed := make(fstest.MapFS, len(entries))
			for name, file := range entries {
				installed[name] = &fstest.MapFile{Data: bytes.Clone(file.data), Mode: file.mode}
			}
			committed := installed["content/manifest.json"]
			if committed == nil {
				t.Fatal("archive omitted the verified manifest")
			}

			manifest, err := content.LoadInstalledManifest(t.Context(), installed, committed.Data, mode)
			if err != nil {
				t.Fatal(err)
			}
			if err = content.ValidateManifest(t.Context(), installed, manifest, mode); err != nil {
				t.Fatal(err)
			}

			if _, err = fs.Stat(installed, canvas); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("editable canvas shipped: %v", err)
			}
			if _, err = content.GenerateManifest(t.Context(), installed); !errors.Is(err, content.ErrSourceOmitted) {
				t.Fatalf("source verification did not distinguish the omitted canvas: %v", err)
			}
			encoded, err := content.ManifestBytes(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, encoded) || !bytes.Equal(before, committed.Data) || !bytes.Equal(before, files["content/manifest.json"].Data) {
				t.Error("archive-to-loader handoff changed the verified source manifest")
			}
			for _, name := range []string{"content/runtime/accepted.png", "content/fixture/evidence.txt", "licenses/fixture.txt", "content/fonts/OFL.txt"} {
				if installed[name] == nil || !bytes.Equal(files[name].Data, installed[name].Data) {
					t.Errorf("runtime export, evidence or notice did not survive installation: %s", name)
				}
			}
		})
	}
}

func TestPackageRejectsCanvasRequiredAsRightsEvidence(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		for _, canvas := range []string{"content/candidates/source.xcf", "content/catalogue/canvas.json"} {
			t.Run(string(mode)+"/"+canvas, func(t *testing.T) {
				files, options := distributionFixture(t, mode)
				setVisualSource(t, files, canvas)
				register := files["content/catalogue/provenance.json"]
				changed := strings.ReplaceAll(string(register.Data), `"evidence":["content/fixture/evidence.txt"]`, `"evidence":["content/fixture/evidence.txt","`+canvas+`"]`)
				if changed == string(register.Data) {
					t.Fatal("fixture did not bind the canvas as required rights evidence")
				}
				register.Data = []byte(changed)
				commitFixture(t, files)
				before := bytes.Clone(files["content/manifest.json"].Data)
				if err := content.VerifyManifest(t.Context(), files, before, mode); err != nil {
					t.Fatal(err)
				}

				bundle, err := New(t.Context(), files, options)

				if err == nil || bundle != nil {
					t.Fatal("package omitted required rights evidence or shipped an editable canvas")
				}
				if !bytes.Equal(before, files["content/manifest.json"].Data) {
					t.Error("rejection repaired the source manifest")
				}
			})
		}
	}
}
