// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

var _ fs.FS = (*countedCatalogue)(nil)

type countedCatalogue struct {
	files fstest.MapFS
	reads int
}

func (catalogue *countedCatalogue) Open(name string) (fs.File, error) {
	if name == "content/catalogue/en/shared.json" {
		catalogue.reads++
	}
	return catalogue.files.Open(name)
}

func TestManifestCatalogueUsesOneReadForMultipleCaptions(t *testing.T) {
	files := &countedCatalogue{files: make(fstest.MapFS)}
	putJSON(t, files.files, "content/catalogue/en/shared.json", textDocument{SchemaVersion: 1, Entries: []TextEntry{
		{ID: "CAP-FIRST", Text: "First cue."},
		{ID: "CAP-SECOND", Text: "Second cue."},
	}})
	manifest := &Manifest{SchemaVersion: ManifestSchemaVersion, ContentVersion: ProductContentVersion, Records: []ManifestRecord{
		{ID: "SFX-FIRST", Kind: "effect", LoadGroup: "shared", Format: "wav", Status: AssetProxy, Provenance: &Provenance{}, Audio: &AudioRequirement{Caption: "CAP-FIRST", EventOwner: "first", Direction: "First cue.", RuntimeFormat: "wav", SourceFormat: "wav", Channels: "mono", TargetLoudness: "-22 dBFS", SampleRate: 48000, Variations: 1, Transition: "whole cue", Tail: "none"}},
		{ID: "SFX-SECOND", Kind: "effect", LoadGroup: "shared", Format: "wav", Status: AssetProxy, Provenance: &Provenance{}, Audio: &AudioRequirement{Caption: "CAP-SECOND", EventOwner: "second", Direction: "Second cue.", RuntimeFormat: "wav", SourceFormat: "wav", Channels: "mono", TargetLoudness: "-22 dBFS", SampleRate: 48000, Variations: 1, Transition: "whole cue", Tail: "none"}},
	}}

	if err := validateManifest(t.Context(), files, manifest, false, nil); err != nil {
		t.Fatal(err)
	}

	if files.reads != 1 {
		t.Fatalf("English catalogue read %d times for two captions, want one", files.reads)
	}
}

func TestManifestTextRecordCannotMaskMissingCaption(t *testing.T) {
	files, manifest := installedFixture(t)
	putJSON(t, files, "content/catalogue/en/shared.json", textDocument{SchemaVersion: 1, Entries: []TextEntry{{ID: "TXT-UNRELATED", Text: "A valid English catalogue."}}})
	for i := range manifest.Records {
		if manifest.Records[i].ID == "SFX-FIXTURE" {
			manifest.Records[i].Audio.Caption = "CAP-FIXTURE-MISSING"
		}
	}
	manifest.Records = append(manifest.Records, ManifestRecord{
		ID: "CAP-FIXTURE-MISSING", Kind: "text", LoadGroup: "shared", Format: "UTF-8", Status: AssetProxy,
		Provenance: &Provenance{Evidence: []string{}},
	})

	err := validateManifest(t.Context(), files, manifest, false, nil)

	if !ErrInvalid.Has(err) {
		t.Errorf("a manifest identity masked a missing English caption: %v", err)
	}
}

func TestManifestCatalogueBindingsWithoutTextRecords(t *testing.T) {
	for _, test := range []struct {
		name string
		omit string
		pass bool
	}{
		{name: "English caption and explicit visual text key", pass: true},
		{name: "missing caption", omit: "CAP-FIXTURE-AUDIO"},
		{name: "missing visual text", omit: "TXT-FIXTURE-VISUAL"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, _ := installedFixture(t)
			var visuals visualRegister
			if err := readLevelDocument(t.Context(), files, "content/catalogue/visuals.json", &visuals); err != nil {
				t.Fatal(err)
			}
			visuals.Records[0].Bindings = []string{"shared"}
			visuals.Records[0].Keys = []PresentationID{"TXT-FIXTURE-VISUAL"}
			putJSON(t, files, "content/catalogue/visuals.json", visuals)
			var audio mediaRegister
			if err := readLevelDocument(t.Context(), files, "content/catalogue/audio.json", &audio); err != nil {
				t.Fatal(err)
			}
			for i := range audio.Records {
				if audio.Records[i].ID == "SFX-FIXTURE" {
					audio.Records[i].Audio.Caption = "CAP-FIXTURE-AUDIO"
				}
			}
			putJSON(t, files, "content/catalogue/audio.json", audio)
			entries := []TextEntry{{ID: "CAP-FIXTURE-AUDIO", Text: "A tally weight strikes."}, {ID: "TXT-FIXTURE-VISUAL", Text: "A marked fixture."}}
			putJSON(t, files, "content/catalogue/en/shared.json", textDocument{SchemaVersion: 1, Entries: entries})
			manifest := generated(t, files)
			data := manifestBytesForTest(t, manifest)
			if test.omit != "" {
				var remaining []TextEntry
				for _, entry := range entries {
					if entry.ID != test.omit {
						remaining = append(remaining, entry)
					}
				}
				putJSON(t, files, "content/catalogue/en/shared.json", textDocument{SchemaVersion: 1, Entries: remaining})
			}

			_, generationErr := GenerateManifest(t.Context(), files)
			_, installedErr := LoadInstalledManifest(t.Context(), files, data, VerifyRelease)
			if test.pass && (generationErr != nil || installedErr != nil) {
				t.Fatalf("valid English binding rejected: %v, %v", generationErr, installedErr)
			}

			if !test.pass && (generationErr == nil || installedErr == nil) {
				t.Errorf("missing English key accepted: %v, %v", generationErr, installedErr)
			}
			for _, record := range manifest.Records {
				if record.Kind == "text" {
					t.Error("binding validation required a retired manifest text record")
				}
			}
			if test.pass {
				table, err := NewAssetBindings(t.Context(), manifest)
				if err != nil {
					t.Fatal(err)
				}
				id, proxy, ok := table.ResolveAsset("shared", "TXT-FIXTURE-VISUAL")
				if !ok || proxy || id != "ART-FIXTURE" {
					t.Errorf("explicit catalogue binding lost: %q, %v, %v", id, proxy, ok)
				}
			}
		})
	}
}
