// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

func TestManifestGenerationWithIsolatedCurrentInputs(t *testing.T) {
	inputs := isolatedManifestInputs(t)

	first, err := GenerateManifest(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	firstBytes, err := ManifestBytes(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateManifest(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := ManifestBytes(t.Context(), second)
	if err != nil {
		t.Fatal(err)
	}

	if len(firstBytes) == 0 {
		t.Fatal("manifest generation returned no bytes")
	}
	if first.SchemaVersion != 2 || second.SchemaVersion != 2 {
		t.Fatal("generation did not emit schema version 2")
	}
	for _, record := range first.Records {
		if record.Status == "" || record.Final != (record.Status == AssetAccepted) {
			t.Fatalf("ambiguous generated delivery state: %+v", record)
		}
	}
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatal("repeated generation over isolated current inputs produced different bytes")
	}
	if _, exists := inputs["content/manifest.json"]; exists {
		t.Fatal("isolated inputs include the generated artifact")
	}
}

func TestLevelDataIsNotManifestInput(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	manifest := generated(t, inputs)
	before, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	inputs["content/data/levels/lantern-quay.json"] = &fstest.MapFile{Data: []byte("not a level or a manifest input")}

	afterManifest, err := GenerateManifest(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	after, err := ManifestBytes(t.Context(), afterManifest)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("level authoring changed the asset manifest")
	}
}

// isolatedManifestInputs snapshots source bytes so generation cannot read or
// repair the checkout's manifest, or observe later changes to its input files.
func isolatedManifestInputs(t *testing.T) fstest.MapFS {
	t.Helper()
	root, err := os.OpenRoot("../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	inputs := make(fstest.MapFS)
	for _, source := range []string{
		"content",
		"internal/tbtd/content/campaign.go",
		"internal/tbtd/campaign/story.go",
		"internal/tbtd/campaign/validation.go",
	} {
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
			inputs[name] = &fstest.MapFile{Data: data, Mode: 0444}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	return inputs
}
