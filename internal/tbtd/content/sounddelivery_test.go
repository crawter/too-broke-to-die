// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/audiogen"
)

func TestSoundInventoryProxyAndReadOnlyVerification(t *testing.T) {
	files := isolatedManifestInputs(t)
	manifest := generated(t, files)
	before, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(before), Mode: 0444}

	err = VerifyManifest(t.Context(), files, before, VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}

	audio, fonts := 0, 0
	for _, record := range manifest.Records {
		if record.Audio != nil {
			audio++
			if record.Status != AssetProxy || record.ExportPath != "" || record.File != nil || record.Final {
				t.Fatalf("absent cue claims acceptance: %+v", record)
			}
			if err := record.ValidateStatus(VerifyRelease); !errors.Is(err, ErrFinalMediaMissing) {
				t.Fatalf("release accepted absent cue %s: %v", record.ID, err)
			}
		}
		if record.Font != nil {
			fonts++
			if record.Status != AssetProxy || record.ExportPath != "" || record.Final {
				t.Fatalf("absent font claims acceptance: %+v", record)
			}
			if err := record.ValidateStatus(VerifyRelease); !errors.Is(err, ErrFinalMediaMissing) {
				t.Fatalf("release accepted proxy font %s: %v", record.ID, err)
			}
		}
	}
	if audio != 26 || fonts != 2 {
		t.Fatalf("incomplete sound or font inventory: %d, %d", audio, fonts)
	}
	if err := VerifyManifest(t.Context(), files, before, VerifyRelease); !errors.Is(err, ErrFinalMediaMissing) {
		t.Fatalf("release accepted production proxies: %v", err)
	}
	stale := append(bytes.Clone(before), ' ')
	if err := VerifyManifest(t.Context(), files, stale, VerifyDevelopmentProxy); err == nil {
		t.Fatal("stale canonical bytes verified")
	}
	if !bytes.Equal(files["content/manifest.json"].Data, before) {
		t.Fatal("verification silently repaired its input")
	}
	if !slices.Equal(manifest.Mix.Controls, []string{"master", "music", "SFX"}) {
		t.Fatal("mix group contract differs")
	}
}

func TestSoundBindingsRejectAmbiguityAndMissingCaptions(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*SoundBindings)
	}{
		{name: "duplicate event", change: func(bindings *SoundBindings) { bindings.Cues[1].Event = bindings.Cues[0].Event }},
		{name: "duplicate recipe", change: func(bindings *SoundBindings) { bindings.Cues[1].ID = bindings.Cues[0].ID }},
		{name: "missing recipe", change: func(bindings *SoundBindings) { bindings.Cues = bindings.Cues[1:] }},
		{name: "wrong format", change: func(bindings *SoundBindings) { bindings.Cues[0].Path = "content/audio/amb-quay.wav" }},
		{name: "missing caption", change: func(bindings *SoundBindings) { bindings.Cues[0].Caption = "CAP-ABSENT" }},
		{name: "unknown group", change: func(bindings *SoundBindings) { bindings.Cues[0].Levels = []string{"unknown"} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := isolatedManifestInputs(t)
			bindings, err := LoadSoundBindings(t.Context(), files)
			if err != nil {
				t.Fatal(err)
			}
			test.change(bindings)
			putJSON(t, files, "content/data/audio/bindings.json", bindings)

			_, err = LoadSoundBindings(t.Context(), files)

			if err == nil {
				t.Fatal("invalid sound binding accepted")
			}
		})
	}
}

func deliveredWAV(t *testing.T, files fstest.MapFS) {
	t.Helper()
	var recipe audiogen.Recipe
	for _, candidate := range audiogen.Recipes() {
		if candidate.ID == "sfx-service-accept" {
			recipe = candidate
		}
	}
	clip, err := audiogen.Synthesize(t.Context(), recipe)
	if err != nil {
		t.Fatal(err)
	}
	data, err := audiogen.WAVBytes(t.Context(), clip)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := audiogen.Decode(t.Context(), audiogen.WAV, data)
	if err != nil {
		t.Fatal(err)
	}
	measurements, err := audiogen.Validate(t.Context(), decoded)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	files["content/audio/sfx-service-accept.wav"] = &fstest.MapFile{Data: data}
	putJSON(t, files, audioParameters, audiogen.AudioProvenance{
		Generator: "receipt-synthesis-v1", Source: "original mathematical synthesis; no recordings", Encoder: "FFmpeg libvorbis; quality 5; 48000 Hz mono",
		Exports: []audiogen.AudioExport{{Recipe: recipe, File: "sfx-service-accept.wav", SHA256: hex.EncodeToString(sum[:]), Frames: 14400, SampleRate: 48000, Channels: 1, Measurements: measurements}},
	})
}

func TestPresentAudioRequiresVerifiedProductionEvidence(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(fstest.MapFS)
		pass   bool
	}{
		{name: "valid WAV", change: func(fstest.MapFS) {}, pass: true},
		{name: "changed bytes", change: func(files fstest.MapFS) { files["content/audio/sfx-service-accept.wav"].Data[0] = 'X' }},
		{name: "missing evidence", change: func(files fstest.MapFS) { delete(files, audioParameters) }},
		{name: "invalid evidence", change: func(files fstest.MapFS) { files[audioParameters].Data = []byte(`{}`) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := isolatedManifestInputs(t)
			deliveredWAV(t, files)
			test.change(files)

			manifest, err := GenerateManifest(t.Context(), files)
			if !test.pass {
				if err == nil {
					t.Fatal("unverified media accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			record := manifestEntry(t, manifest, "sfx-service-accept")
			if record.Status != AssetAccepted || !record.Final || record.File == nil || record.Audio.RuntimeFormat != "wav" || record.Provenance.Authorship != "Original tbtdaudio mathematical synthesis" {
				t.Fatalf("valid production was not registered: %+v", record)
			}
			media := &Manifest{SchemaVersion: 2, ContentVersion: ProductContentVersion, Records: []ManifestRecord{record}}
			if err = validateManifest(t.Context(), files, media, true, nil); err != nil {
				t.Fatalf("verified WAV rejected for release: %v", err)
			}
			delete(files, "content/audio/sfx-service-accept.wav")
			if err = validateManifest(t.Context(), files, media, true, nil); err == nil {
				t.Fatal("accepted record survived missing export")
			}
		})
	}
}

func TestAudioDecoderRejectsRetaggedGarbage(t *testing.T) {
	files := isolatedManifestInputs(t)
	deliveredWAV(t, files)
	var production audiogen.AudioProvenance
	if err := json.Unmarshal(files[audioParameters].Data, &production); err != nil {
		t.Fatal(err)
	}
	files["content/audio/sfx-service-accept.wav"].Data[0] = 'X'
	sum := sha256.Sum256(files["content/audio/sfx-service-accept.wav"].Data)
	production.Exports[0].SHA256 = hex.EncodeToString(sum[:])
	putJSON(t, files, audioParameters, production)

	_, err := GenerateManifest(t.Context(), files)

	if err == nil {
		t.Fatal("a matching digest bypassed the native WAV decoder")
	}
}

func TestCampaignRequiresSoundBindings(t *testing.T) {
	files := isolatedManifestInputs(t)
	delete(files, "content/data/audio/bindings.json")

	_, err := GenerateManifest(t.Context(), files)

	if err == nil {
		t.Fatal("complete visual inventory silently lost required audio and fonts")
	}
}

func TestFontHandoffRejectsPartialBundle(t *testing.T) {
	files := isolatedManifestInputs(t)
	files["content/fonts/NotoSans-Regular.ttf"] = &fstest.MapFile{Data: []byte("invalid font")}

	_, err := GenerateManifest(t.Context(), files)

	if err == nil {
		t.Fatal("partial font bundle fell back silently")
	}
}

func TestProductionMediaWhenPresent(t *testing.T) {
	root := os.DirFS("../../..")
	fonts, err := fs.Sub(root, "content/fonts")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("Noto Sans", func(t *testing.T) {
		err := audiogen.VerifyFonts(t.Context(), fonts)
		if errors.Is(err, audiogen.ErrFontBundleAbsent) {
			t.Skip("Noto Sans bundle absent; fonts handoff remains outstanding")
		}
		if err != nil {
			t.Fatal(err)
		}
		manifest := campaignManifestForTest(t)
		for _, id := range []string{"FONT-NOTO-REGULAR", "FONT-NOTO-BOLD"} {
			record := manifestEntry(t, manifest, id)
			if record.Status != AssetAccepted || !slices.Contains(record.AdditionalExports, "content/fonts/OFL.txt") || record.Provenance.License != "OFL-1.1" {
				t.Fatalf("verified font handoff not registered: %+v", record)
			}
			media := &Manifest{SchemaVersion: 2, ContentVersion: ProductContentVersion, Records: []ManifestRecord{record}}
			if err := validateManifest(t.Context(), root, media, true, nil); err != nil {
				t.Fatalf("verified Noto Sans and notice rejected for release: %v", err)
			}
		}
	})
	t.Run("cue files", func(t *testing.T) {
		bindings, err := LoadSoundBindings(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		present := false
		for _, cue := range bindings.Cues {
			_, err := fs.Stat(root, cue.Path)
			if err == nil {
				present = true
			} else if !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
		}
		if !present {
			t.Skip("cue production absent; no FFmpeg generation or listening is claimed")
		}
		manifest := campaignManifestForTest(t)
		for _, cue := range bindings.Cues {
			if _, err := fs.Stat(root, cue.Path); err == nil && manifestEntry(t, manifest, cue.ID).Status != AssetAccepted {
				t.Fatalf("present verified cue did not register: %s", cue.ID)
			}
		}
	})
}
