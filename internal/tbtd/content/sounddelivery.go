// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"time"

	"too-broke-to-die/internal/tbtd/audiogen"
)

const (
	audioParameters = "content/audio/provenance.json"
	fontParameters  = "content/fonts/provenance.json"
	fontNotice      = "content/fonts/OFL.txt"
	synthesisAuthor = "Original tbtdaudio mathematical synthesis"
)

// registerSoundDelivery reads production handoffs without producing or repairing
// any media. An absent binding register permits isolated non-audio inventories.
func registerSoundDelivery(ctx context.Context, filesystem fs.FS, manifest *Manifest) (err error) {
	defer mon.Task()(&ctx)(&err)

	records, err := loadSoundRecords(ctx, filesystem)
	if err != nil {
		return err
	}
	if records == nil {
		if slices.ContainsFunc(manifest.Records, func(record ManifestRecord) bool { return record.ID == "char-sol-core" }) {
			return ErrInvalid.New("campaign sound bindings are required")
		}
		return nil
	}
	manifest.Records = append(manifest.Records, records...)
	if err = registerFontDelivery(ctx, filesystem, manifest); err != nil {
		return err
	}
	manifest.Mix = MixPolicy{
		Controls: []string{"master", "music", "SFX"}, DefaultsPercent: []int{80, 65, 90},
		Priority:       []string{"lethal warning", "save failure", "knock", "feedback", "ambience", "music"},
		WarningMusicDB: -6, WarningAmbienceDB: -8, DuckAttackMS: 50, DuckReleaseMS: 300,
		DialogueMusicDB: -60, ReferenceLUFS: -22, PeakCeilingDBTP: -1,
		Policy: "SFX controls all effects and ambience. Dialogue and the subjective knock silence background streams. Targets are not listening measurements.",
	}
	manifest.MusicPolicy = "Optional instrumental bed; silent during dialogue and Sol's subjective knock. No voiceover."
	return nil
}

func loadSoundRecords(ctx context.Context, filesystem fs.FS) (_ []ManifestRecord, err error) {
	defer mon.Task()(&ctx)(&err)

	if _, err = fs.Stat(filesystem, "content/data/audio/bindings.json"); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	bindings, err := LoadSoundBindings(ctx, filesystem)
	if err != nil {
		return nil, err
	}
	var production audiogen.AudioProvenance
	data, err := fs.ReadFile(filesystem, audioParameters)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err = json.Unmarshal(data, &production); err != nil {
			return nil, ErrInvalid.Wrap(err)
		}
		if production.Generator != "receipt-synthesis-v1" || production.Source != "original mathematical synthesis; no recordings" || production.Encoder != "FFmpeg libvorbis; quality 5; 48000 Hz mono" {
			return nil, ErrInvalid.New("unknown audio production handoff")
		}
		seen := make(map[string]bool)
		for _, export := range production.Exports {
			if seen[export.Recipe.ID] || !slices.ContainsFunc(audiogen.Recipes(), func(recipe audiogen.Recipe) bool { return reflect.DeepEqual(recipe, export.Recipe) }) {
				return nil, ErrInvalid.New("unknown or duplicate production recipe %s", export.Recipe.ID)
			}
			seen[export.Recipe.ID] = true
		}
	}
	records := make([]ManifestRecord, 0, len(bindings.Cues))
	for _, cue := range bindings.Cues {
		record, recordErr := soundRecord(ctx, filesystem, cue, production)
		if recordErr != nil {
			return nil, recordErr
		}
		records = append(records, record)
	}

	return records, nil
}

func soundRecord(ctx context.Context, filesystem fs.FS, cue SoundCue, production audiogen.AudioProvenance) (_ ManifestRecord, err error) {
	defer mon.Task()(&ctx)(&err)

	var recipe audiogen.Recipe
	for _, candidate := range audiogen.Recipes() {
		if candidate.ID == cue.ID {
			recipe = candidate
			break
		}
	}
	kind := "effect"
	switch recipe.Family {
	case audiogen.Quay, audiogen.Interior, audiogen.Pumps:
		kind = "ambience"
	case audiogen.Music:
		kind = "music"
	case audiogen.Step, audiogen.Motion, audiogen.Limb, audiogen.Hit, audiogen.Throw, audiogen.Gate, audiogen.Service, audiogen.Knock:
	}
	record := ManifestRecord{
		ID: cue.ID, Kind: kind, Bindings: slices.Clone(cue.Levels), LoadGroup: loadGroup(ctx, cue.Levels),
		Format: string(recipe.Format), Status: AssetProxy, Provenance: &Provenance{Evidence: []string{}},
		Audio: &AudioRequirement{
			EventOwner: string(cue.Event), Caption: string(cue.Caption), Direction: "Dry, material feedback; no implied unseen source or reverberation.",
			Variations: 1, SourceFormat: "tbtdaudio synthesis parameters", RuntimeFormat: string(recipe.Format), Channels: "mono", SampleRate: audiogen.SampleRate,
			TargetLoudness: fmt.Sprintf("%.0f dBFS RMS synthesis target", recipe.TargetRMSDB), Transition: "whole cue", Tail: "none",
		},
	}
	if recipe.Format == audiogen.Vorbis {
		record.Audio.DurationSeconds = int(recipe.Duration / time.Second)
	}
	data, err := fs.ReadFile(filesystem, cue.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return record, nil
	}
	if err != nil {
		return ManifestRecord{}, err
	}
	index := slices.IndexFunc(production.Exports, func(export audiogen.AudioExport) bool { return export.Recipe.ID == cue.ID })
	if index < 0 {
		return ManifestRecord{}, ErrInvalid.New("%s: present audio has no production evidence", cue.ID)
	}
	export := production.Exports[index]
	sum := sha256.Sum256(data)
	if !reflect.DeepEqual(export.Recipe, recipe) || export.File != path.Base(cue.Path) || export.SHA256 != hex.EncodeToString(sum[:]) {
		return ManifestRecord{}, ErrInvalid.New("%s: audio differs from synthesis handoff", cue.ID)
	}
	clip, err := audiogen.Decode(ctx, recipe.Format, data)
	if err != nil {
		return ManifestRecord{}, ErrInvalid.Wrap(err)
	}
	wantFrames := int(recipe.Duration * audiogen.SampleRate / time.Second)
	if clip.Channels != 1 || clip.SampleRate != audiogen.SampleRate || len(clip.Samples) != wantFrames || export.Frames != wantFrames || export.Channels != clip.Channels || export.SampleRate != clip.SampleRate {
		return ManifestRecord{}, ErrInvalid.New("%s: decoded dimensions differ from recipe", cue.ID)
	}
	if recipe.Format == audiogen.Vorbis {
		if export.LoopStart != 0 || export.LoopEnd != wantFrames {
			return ManifestRecord{}, ErrInvalid.New("%s: invalid loop handoff", cue.ID)
		}
		clip.LoopStart, clip.LoopEnd = export.LoopStart, export.LoopEnd
		start, end := int64(export.LoopStart), int64(export.LoopEnd)
		record.Audio.LoopStartSample, record.Audio.LoopEndSample = &start, &end
	}
	measurements, err := audiogen.Validate(ctx, clip)
	if err != nil {
		return ManifestRecord{}, ErrInvalid.Wrap(err)
	}
	if !reflect.DeepEqual(measurements, export.Measurements) {
		return ManifestRecord{}, ErrInvalid.New("%s: decoded measurements differ from handoff", cue.ID)
	}
	record.Status, record.Final = AssetAccepted, true
	record.ExportPath, record.SourcePath = cue.Path, audioParameters
	record.Provenance = &Provenance{
		Authorship: synthesisAuthor, SourceMaterial: "tbtdaudio recipes and measured encoded round trip", License: "Original synthesis; no third-party recordings",
		Permission: "Repository-authored synthesis", PerformerConsent: "Not applicable: no performers", Attribution: "tbtdaudio",
		Evidence: []string{audioParameters}, Review: "Recipe, digest, dimensions, decoder and signal limits verified offline; listening and device playback unverified.", ReviewStatus: "reviewed",
	}
	if record.File, err = fingerprint(ctx, filesystem, cue.Path); err != nil {
		return ManifestRecord{}, err
	}
	record.SourceFile, err = fingerprint(ctx, filesystem, audioParameters)
	if err != nil {
		return ManifestRecord{}, err
	}
	if record.File == nil || record.SourceFile == nil {
		return ManifestRecord{}, ErrInvalid.New("%s: production files disappeared during verification", cue.ID)
	}
	return record, nil
}

func registerFontDelivery(ctx context.Context, filesystem fs.FS, manifest *Manifest) (err error) {
	defer mon.Task()(&ctx)(&err)

	fonts, err := fs.Sub(filesystem, "content/fonts")
	if errors.Is(err, fs.ErrNotExist) {
		err = audiogen.ErrFontBundleAbsent
	} else if err == nil {
		err = audiogen.VerifyFonts(ctx, fonts)
	}
	absent := errors.Is(err, audiogen.ErrFontBundleAbsent)
	if err != nil && !absent {
		return ErrInvalid.Wrap(err)
	}
	for _, face := range []struct{ id, weight, path string }{
		{id: "FONT-NOTO-REGULAR", weight: "Regular", path: "content/fonts/NotoSans-Regular.ttf"},
		{id: "FONT-NOTO-BOLD", weight: "Bold", path: "content/fonts/NotoSans-Bold.ttf"},
	} {
		record := ManifestRecord{
			ID: face.id, Kind: "font", Bindings: []string{"shared"}, LoadGroup: "shared", Format: "ttf", Status: AssetProxy, Provenance: &Provenance{Evidence: []string{}},
			Font: &FontRequirement{Family: "Noto Sans", Weight: face.weight, Glyphs: "All discovered shipped English text", SizesPX: []int{18, 24, 36}, IntendedLicense: "OFL-1.1", LicenseObligation: "Bundle the unmodified OFL.txt notice"},
		}
		if !absent {
			record.Status, record.Final, record.ExportPath, record.SourcePath = AssetAccepted, true, face.path, face.path
			record.AdditionalExports = []string{fontNotice, fontParameters}
			record.Provenance = &Provenance{
				Authorship: "Noto Sans contributors", SourceMaterial: "Pinned Noto Sans primary distribution; https://notofonts.github.io/noto-docs/website/use/", License: "OFL-1.1",
				Permission: "SIL Open Font License 1.1", PerformerConsent: "Not applicable: typeface", Attribution: "Noto Sans contributors; see OFL.txt",
				Evidence: []string{fontParameters}, Notices: []string{fontNotice}, Review: "Pinned files, notice, provenance and both font decoders verified offline.", ReviewStatus: "reviewed",
			}
			if record.File, err = fingerprint(ctx, filesystem, face.path); err != nil {
				return err
			}
			if record.File == nil {
				return ErrInvalid.New("%s: font disappeared during verification", face.id)
			}
			record.SourceFile = record.File
			for _, name := range record.AdditionalExports {
				file, readErr := fingerprint(ctx, filesystem, name)
				if readErr != nil {
					return readErr
				}
				if file == nil {
					return ErrInvalid.New("%s: font handoff disappeared during verification", face.id)
				}
				record.AdditionalFiles = append(record.AdditionalFiles, file)
			}
			if err = fingerprintNotices(ctx, filesystem, record.Provenance); err != nil {
				return err
			}
		}
		manifest.Records = append(manifest.Records, record)
	}
	return nil
}

func synthesizedRecord(record ManifestRecord) bool {
	return record.Audio != nil && record.SourcePath == audioParameters && record.Provenance != nil && record.Provenance.Authorship == synthesisAuthor
}
