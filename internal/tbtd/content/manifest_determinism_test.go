// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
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

func TestManifestReducedInputs(t *testing.T) {
	inputs := isolatedManifestInputs(t)

	manifest, err := GenerateManifest(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}

	if len(manifest.Campaign) != 0 || len(manifest.Records) != 92 {
		t.Fatal("generation did not preserve the visual, sound and font inventory")
	}
	for name := range inputs {
		if name == "content/manifest.json" || strings.HasPrefix(name, "content/data/levels/") || strings.HasPrefix(name, "content/catalogue/en/levels/") {
			t.Fatalf("manifest generation depends on an artifact or level source: %s", name)
		}
	}
}

func TestManifestAuthoredOrdering(t *testing.T) {
	files := manifestFS()
	first := visualRequirement()
	first.ID = "ART-FIRST"
	second := visualRequirement()
	second.ID = "ART-SECOND"
	putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{second, first}})
	before, err := ManifestBytes(t.Context(), generated(t, files))
	if err != nil {
		t.Fatal(err)
	}
	putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{first, second}})

	after, err := ManifestBytes(t.Context(), generated(t, files))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("authored record order changed canonical bytes")
	}
}

// isolatedManifestInputs snapshots media registers and the complete English
// vocabulary. Locale entries are flattened because manifest tests exercise key
// resolution, while the level loader owns locale-file scoping. No generated
// artifact or level geometry is copied into the isolated filesystem.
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
	catalogue, err := LoadEnglish(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	putJSON(t, inputs, "content/catalogue/en/shared.json", textDocument{SchemaVersion: 1, Entries: catalogue.ordered})
	for _, name := range []string{
		"content/catalogue/audio.json",
		"content/catalogue/fonts.json",
		"content/catalogue/provenance.json",
		"content/data/audio/bindings.json",
	} {
		data, err := fs.ReadFile(root.FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		inputs[name] = &fstest.MapFile{Data: data, Mode: 0444}
	}

	// This isolated fixture exercises generation without any delivered media.
	visuals, err := LoadVisualAssets(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	records := visuals.Records(t.Context())
	for i := range records {
		if records[i].Status == AssetAccepted {
			records[i].Status = AssetProxy
		}
	}
	putJSON(t, inputs, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 2, Records: records})

	return inputs
}
