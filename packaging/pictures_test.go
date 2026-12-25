// Copyright (C) 2026 crawter
// All rights reserved.

package packaging

import (
	"os"
	"path"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestSelectContentShipsOnlyRuntimePictures(t *testing.T) {
	root, err := os.OpenRoot("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	manifest, err := content.GenerateManifest(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := root.ReadFile("docs/the-last-receipt/asset-schedule.md")
	if err != nil {
		t.Fatal(err)
	}
	bundle := &Bundle{files: make(map[string]entry)}

	if err := bundle.selectContent(t.Context(), root.FS(), manifest); err != nil {
		t.Fatal(err)
	}
	committed, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	installed := &bundleFS{files: bundle.files}
	verification := &sourceCanvasFS{installed: installed, source: root.FS(), canvases: omittedVisualSources(t.Context(), manifest)}
	if err = content.VerifyManifest(t.Context(), verification, committed, content.VerifyDevelopmentProxy); err != nil {
		t.Fatalf("selected pictures cannot be verified without shipping their sidecars: %v", err)
	}

	for _, line := range strings.Split(string(schedule), "\n") {
		fields := strings.Split(line, "|")
		if len(fields) != 12 {
			continue
		}
		name, role := strings.TrimSpace(fields[2]), strings.TrimSpace(fields[6])
		if role != "runtime" && role != "reference-only" {
			continue
		}
		if _, ok := bundle.files[name]; ok != (role == "runtime") {
			t.Errorf("%s (%s): shipped=%t", name, role, ok)
		}
		if _, ok := bundle.files[strings.TrimSuffix(name, path.Ext(name))+".json"]; ok {
			t.Errorf("%s: authoring sidecar shipped", name)
		}
	}
}
