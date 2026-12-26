// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"testing/fstest"
)

func TestCombinedRegistrationsRequireExplicitManifestRefresh(t *testing.T) {
	files := isolatedManifestInputs(t)
	original := manifestBytesForTest(t, generated(t, files))
	files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(original), Mode: 0444}
	var visuals visualRegister
	if err := json.Unmarshal(files["content/catalogue/visuals.json"].Data, &visuals); err != nil {
		t.Fatal(err)
	}
	visualChanged := false
	for i := range visuals.Records {
		if visuals.Records[i].ID == "bg-quay-back" {
			visuals.Records[i].Direction = "Synthetic direction change for manifest verification, not delivered artwork."
			visualChanged = true
		}
	}
	if !visualChanged {
		t.Fatal("combined inventory lacks the quay backdrop")
	}
	putJSON(t, files, "content/catalogue/visuals.json", visuals)
	putJSON(t, files, "content/catalogue/audio.json", mediaRegister{SchemaVersion: 1, Records: []ManifestRecord{{
		ID: "SFX-HANDOFF", Kind: "effect", Bindings: []string{}, Format: "PCM WAV", Status: AssetProxy,
		Audio: &AudioRequirement{EventOwner: "fixture", Direction: "Synthetic registration, not delivered audio.", Variations: 1, SourceFormat: "PCM WAV", RuntimeFormat: "PCM WAV", Channels: "mono", SampleRate: 48000, TargetLoudness: "fixture", Transition: "fixture", Tail: "fixture"},
	}}})
	putJSON(t, files, "content/catalogue/fonts.json", mediaRegister{SchemaVersion: 1, Records: []ManifestRecord{{
		ID: "FONT-HANDOFF", Kind: "font", Bindings: []string{}, Format: "sfnt", Status: AssetProxy,
		Font: &FontRequirement{Family: "Synthetic requirement, not Noto Sans", Weight: "Regular", Glyphs: "fixture", SizesPX: []int{24}, IntendedLicense: "fixture", LicenseObligation: "fixture"},
	}}})

	manifest, err := GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	fresh := manifestBytesForTest(t, manifest)
	staleErr := VerifyManifest(t.Context(), files, original, VerifyDevelopmentProxy)

	if bytes.Equal(original, fresh) || !ErrInvalid.Has(staleErr) {
		t.Fatalf("combined registration changes did not invalidate the prior artifact: %v", staleErr)
	}
	if !bytes.Equal(original, files["content/manifest.json"].Data) {
		t.Fatal("generation or stale verification repaired the stored artifact")
	}
	counts := struct{ visual, audio, font int }{}
	for _, record := range manifest.Records {
		switch {
		case record.Visual != nil:
			counts.visual++
		case record.Audio != nil:
			counts.audio++
		case record.Font != nil:
			counts.font++
		}
	}
	if counts.visual != 64 || counts.audio != 27 || counts.font != 3 {
		t.Fatalf("generation lost authored or automatic registrations: %+v", counts)
	}
	if record := manifestEntry(t, manifest, "bg-quay-back"); record.Visual == nil || record.Visual.Direction != "Synthetic direction change for manifest verification, not delivered artwork." {
		t.Error("generation ignored the changed visual registration")
	}
	for _, id := range []string{"bg-quay-back", "SFX-HANDOFF", "FONT-HANDOFF", "sfx-hit-lethal-warning", "FONT-NOTO-REGULAR", "FONT-NOTO-BOLD"} {
		record := manifestEntry(t, manifest, id)
		if record.Status != AssetProxy || record.Final || record.File != nil || record.ExportPath != "" {
			t.Errorf("undelivered registration claims final media: %+v", record)
		}
	}

	t.Run("explicit fixture refresh verifies without further writes", func(t *testing.T) {
		files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(fresh), Mode: 0444}
		before := make(map[string][]byte, len(files))
		for name, file := range files {
			before[name] = bytes.Clone(file.Data)
		}

		developmentErr := VerifyManifest(t.Context(), files, fresh, VerifyDevelopmentProxy)
		releaseErr := VerifyManifest(t.Context(), files, fresh, VerifyRelease)
		repeated := manifestBytesForTest(t, generated(t, files))

		if developmentErr != nil {
			t.Error(developmentErr)
		}
		if !errors.Is(releaseErr, ErrFinalMediaMissing) {
			t.Errorf("release accepted combined undelivered registrations: %v", releaseErr)
		}
		if !bytes.Equal(fresh, repeated) || len(before) != len(files) {
			t.Error("generation changed bytes or created files")
		}
		for name, data := range before {
			if files[name] == nil || !bytes.Equal(data, files[name].Data) {
				t.Errorf("read-only verification changed %s", name)
			}
		}
	})
}
