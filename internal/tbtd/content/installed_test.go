// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var _ fs.FS = (*canvasGuardFS)(nil)

type canvasGuardFS struct {
	filesystem fs.FS
	canvas     string
	opens      int
}

func (guard *canvasGuardFS) Open(name string) (fs.File, error) {
	if name == guard.canvas {
		guard.opens++
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return guard.filesystem.Open(name)
}

func TestInstalledManifestOmittedCanvasAndMarker(t *testing.T) {
	for _, mode := range []VerifyMode{VerifyDevelopmentProxy, VerifyRelease} {
		t.Run(string(mode), func(t *testing.T) {
			files, manifest := installedFixture(t)
			data := manifestBytesForTest(t, manifest)
			before := bytes.Clone(data)
			delete(files, "content/fixture/canvas")
			files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}
			guard := &canvasGuardFS{filesystem: files, canvas: "content/fixture/canvas"}

			loaded, err := LoadInstalledManifest(t.Context(), guard, data, mode)
			if err != nil {
				t.Fatal(err)
			}
			if err = ValidateManifest(t.Context(), guard, loaded, mode); err != nil {
				t.Fatal(err)
			}

			if guard.opens != 0 {
				t.Error("installed validation opened the editable canvas")
			}
			encoded := manifestBytesForTest(t, loaded)
			if !bytes.Equal(before, encoded) || !bytes.Equal(before, data) || !bytes.Equal(before, files["content/manifest.json"].Data) {
				t.Error("installed marker was serialized or read-only validation changed committed bytes")
			}
			var callerBuilt Manifest
			if err = json.Unmarshal(encoded, &callerBuilt); err != nil {
				t.Fatal(err)
			}
			if err = ValidateManifest(t.Context(), guard, &callerBuilt, mode); !errors.Is(err, ErrSourceOmitted) {
				t.Errorf("unmarked caller bypassed source verification: %v", err)
			}
			if guard.opens == 0 {
				t.Error("unmarked validation did not read source inputs")
			}
		})
	}
}

func TestInstalledManifestRejectsMissingSceneBinding(t *testing.T) {
	ctx := t.Context()
	root, err := os.OpenRoot("../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	files := root.FS()
	body, err := fs.ReadFile(files, "content/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := decodeInstalledManifest(ctx, body)
	if err != nil {
		t.Fatal(err)
	}
	const key PresentationID = "TXT-PIER-NINE-BOARDED"
	index := slices.IndexFunc(manifest.Records, func(record ManifestRecord) bool { return record.ID == "item-gate-pier" })
	if index < 0 || manifest.Records[index].Visual == nil || !slices.Contains(manifest.Records[index].Visual.Keys, key) {
		t.Fatal("committed gate binding is missing from test input")
	}
	visual := manifest.Records[index].Visual
	visual.Keys = slices.DeleteFunc(visual.Keys, func(candidate PresentationID) bool { return candidate == key })
	changed := manifestBytesForTest(t, manifest)

	_, err = LoadInstalledManifest(ctx, files, changed, VerifyDevelopmentProxy)

	if !ErrInvalid.Has(err) || !strings.Contains(err.Error(), "required visual binding is absent: pier-nine/TXT-PIER-NINE-BOARDED") {
		t.Fatalf("missing installed scene binding was not rejected: %v", err)
	}
}

func TestReleaseAcceptsPictureWithoutApprovalRecords(t *testing.T) {
	files, _, rights := finalManifestFixture(t)
	picture := visualRequirement()
	picture.Bindings = []string{"shared"}
	picture.Keys = []PresentationID{"ART-OBJECT-FIXTURE"}
	reference := visualRequirement()
	reference.ID, reference.Kind, reference.Status = "ART-REFERENCE", "reference", AssetReferenceOnly
	putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{picture, reference}})
	for i, source := range rights.Sources {
		if source.AssetID == "ART-FIXTURE" {
			rights.Sources = append(rights.Sources[:i], rights.Sources[i+1:]...)
			break
		}
	}
	for i := range rights.Deliveries {
		delivery := &rights.Deliveries[i]
		if delivery.AssetID == "ART-FIXTURE" {
			delivery.SourcePath, delivery.Inspection = "", nil
		}
	}
	putJSON(t, files.files, "content/catalogue/provenance.json", rights)

	manifest, err := GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	if err = VerifyManifest(t.Context(), files, manifestBytesForTest(t, manifest), VerifyRelease); err != nil {
		t.Fatal(err)
	}
	record := visualManifestRecord(t, manifest)
	if record.Status != AssetAccepted || !record.Final || record.SourceFile != nil || record.Inspection != nil || record.File == nil {
		t.Fatalf("invalid picture delivery: %+v", record)
	}

	// Installations do not need even an empty provenance object for a picture.
	record.Provenance = nil
	data := manifestBytesForTest(t, manifest)

	loaded, err := LoadInstalledManifest(t.Context(), files, data, VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}
	bindings, err := NewAssetBindings(t.Context(), loaded)
	if err != nil {
		t.Fatal(err)
	}

	if id, proxy, ok := bindings.ResolveAsset("level-lantern-quay", "ART-OBJECT-FIXTURE"); !ok || proxy || id != "ART-FIXTURE" {
		t.Fatalf("picture not available in release bindings: (%q, %v, %v)", id, proxy, ok)
	}
	if reference := manifestEntry(t, loaded, "ART-REFERENCE"); reference.Status.Runtime() || reference.File != nil {
		t.Fatalf("reference entered runtime inventory: %+v", reference)
	}

	rights.Deliveries = append(rights.Deliveries, deliveryEntry{AssetID: "ART-REFERENCE", ExportPath: "content/fixture/image"})
	putJSON(t, files.files, "content/catalogue/provenance.json", rights)

	_, err = GenerateManifest(t.Context(), files)

	if !ErrInvalid.Has(err) {
		t.Fatalf("explicit export promoted a reference to runtime: %v", err)
	}
}

func TestInstalledManifestStrictCanonicalBytes(t *testing.T) {
	files, manifest := installedFixture(t)
	canonical := manifestBytesForTest(t, manifest)
	var compact bytes.Buffer
	if err := json.Compact(&compact, canonical); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		data []byte
	}{
		{name: "compact", data: compact.Bytes()},
		{name: "extra newline", data: append(bytes.Clone(canonical), '\n')},
		{name: "trailing value", data: append(bytes.Clone(canonical), '{', '}')},
		{name: "malformed", data: []byte(`{"schema_version":`)},
		{name: "unknown marker", data: bytes.Replace(canonical, []byte("{\n"), []byte("{\n  \"installed\": true,\n"), 1)},
		{name: "unknown nested field", data: bytes.Replace(canonical, []byte(`"logical_width": 1`), []byte(`"logical_width": 1, "depth": 2`), 1)},
		{name: "duplicate field", data: bytes.Replace(canonical, []byte(`"schema_version": 2`), []byte(`"schema_version": 2, "schema_version": 2`), 1)},
		{name: "invalid UTF8", data: []byte("{\"\xff\":1}")},
		{name: "unpaired surrogate", data: bytes.Replace(canonical, []byte(ProductContentVersion), []byte(`\ud800`), 1)},
		{name: "null", data: []byte("null\n")},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			before := bytes.Clone(test.data)

			_, err := LoadInstalledManifest(t.Context(), files, test.data, VerifyDevelopmentProxy)

			if !ErrInvalid.Has(err) {
				t.Errorf("noncanonical or invalid manifest accepted: %v", err)
			}
			if !bytes.Equal(before, test.data) {
				t.Error("loader repaired its input")
			}
		})
	}
}

func TestInstalledManifestSourceMetadata(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ManifestRecord)
	}{
		{name: "missing source path", mutate: func(record *ManifestRecord) { record.SourcePath = "" }},
		{name: "missing source metadata", mutate: func(record *ManifestRecord) { record.SourceFile = nil }},
		{name: "traversal", mutate: func(record *ManifestRecord) {
			record.SourcePath = "content/../canvas"
			record.SourceFile.Path = record.SourcePath
		}},
		{name: "absolute path", mutate: func(record *ManifestRecord) {
			record.SourcePath = "/content/canvas"
			record.SourceFile.Path = record.SourcePath
		}},
		{name: "backslash", mutate: func(record *ManifestRecord) {
			record.SourcePath = `content\canvas`
			record.SourceFile.Path = record.SourcePath
		}},
		{name: "path mismatch", mutate: func(record *ManifestRecord) { record.SourceFile.Path = "content/other" }},
		{name: "zero size", mutate: func(record *ManifestRecord) { record.SourceFile.Size = 0 }},
		{name: "negative size", mutate: func(record *ManifestRecord) { record.SourceFile.Size = -1 }},
		{name: "short digest", mutate: func(record *ManifestRecord) { record.SourceFile.SHA256 = "abcd" }},
		{name: "nonhex digest", mutate: func(record *ManifestRecord) { record.SourceFile.SHA256 = strings.Repeat("z", 64) }},
		{name: "uppercase digest", mutate: func(record *ManifestRecord) { record.SourceFile.SHA256 = strings.Repeat("A", 64) }},
	}
	for _, test := range cases {
		for _, mode := range []VerifyMode{VerifyDevelopmentProxy, VerifyRelease} {
			t.Run(test.name+"/"+string(mode), func(t *testing.T) {
				files, manifest := installedFixture(t)
				test.mutate(visualManifestRecord(t, manifest))
				data := manifestBytesForTest(t, manifest)
				delete(files, "content/fixture/canvas")

				_, err := LoadInstalledManifest(t.Context(), files, data, mode)

				if err == nil {
					t.Error("invalid source provenance accepted")
				}
			})
		}
	}
}

func TestInstalledManifestRuntimeAndRightsValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(fstest.MapFS, *Manifest)
	}{
		{name: "missing export", mutate: func(files fstest.MapFS, _ *Manifest) { delete(files, "content/fixture/image") }},
		{name: "missing final audio export metadata", mutate: func(files fstest.MapFS, manifest *Manifest) {
			delete(files, "content/fixture/one")
			for i := range manifest.Records {
				if manifest.Records[i].ID == "SFX-FIXTURE" {
					manifest.Records[i].ExportPath = ""
					manifest.Records[i].File = nil
				}
			}
		}},
		{name: "altered export", mutate: func(files fstest.MapFS, _ *Manifest) { files["content/fixture/image"].Data = []byte("not a PNG") }},
		{name: "invalid export with matching digest", mutate: func(files fstest.MapFS, manifest *Manifest) {
			data := []byte("not a PNG")
			files["content/fixture/image"].Data = data
			sum := sha256.Sum256(data)
			visualManifestRecord(t, manifest).File = &FileMetadata{Path: "content/fixture/image", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
		}},
		{name: "missing notice", mutate: func(files fstest.MapFS, _ *Manifest) { delete(files, "licenses/fixture.txt") }},
		{name: "altered notice", mutate: func(files fstest.MapFS, _ *Manifest) { files["licenses/fixture.txt"].Data = []byte("changed notice") }},
		{name: "missing evidence", mutate: func(files fstest.MapFS, _ *Manifest) { delete(files, "content/fixture/evidence") }},
		{name: "unsafe evidence", mutate: func(_ fstest.MapFS, manifest *Manifest) {
			visualManifestRecord(t, manifest).Provenance.Evidence = []string{"../evidence"}
		}},
		{name: "absent picture export metadata", mutate: func(_ fstest.MapFS, manifest *Manifest) {
			record := visualManifestRecord(t, manifest)
			record.ExportPath, record.File = "", nil
		}},
		{name: "invalid header", mutate: func(_ fstest.MapFS, manifest *Manifest) { manifest.SchemaVersion = 1 }},
		{name: "incompatible content", mutate: func(_ fstest.MapFS, manifest *Manifest) { manifest.ContentVersion = "incompatible" }},
	}
	for _, test := range cases {
		for _, mode := range []VerifyMode{VerifyDevelopmentProxy, VerifyRelease} {
			t.Run(test.name+"/"+string(mode), func(t *testing.T) {
				files, manifest := installedFixture(t)
				test.mutate(files, manifest)
				data := manifestBytesForTest(t, manifest)
				before := bytes.Clone(data)
				delete(files, "content/fixture/canvas")

				_, err := LoadInstalledManifest(t.Context(), files, data, mode)

				if err == nil {
					t.Error("invalid runtime delivery or rights evidence accepted")
				}
				if !bytes.Equal(data, before) {
					t.Error("failed validation rewrote manifest bytes")
				}
			})
		}
	}
}

func TestInstalledManifestModesAndCancellation(t *testing.T) {
	files := manifestFS()
	putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{visualRequirement()}})
	data := manifestBytesForTest(t, generated(t, files))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, developmentErr := LoadInstalledManifest(t.Context(), files, data, VerifyDevelopmentProxy)
	_, releaseErr := LoadInstalledManifest(t.Context(), files, data, VerifyRelease)
	_, unknownErr := LoadInstalledManifest(t.Context(), files, data, VerifyMode("installed"))
	_, nilErr := LoadInstalledManifest(t.Context(), nil, data, VerifyDevelopmentProxy)
	_, canceledErr := LoadInstalledManifest(ctx, files, data, VerifyDevelopmentProxy)

	if developmentErr != nil {
		t.Error(developmentErr)
	}
	if !errors.Is(releaseErr, ErrFinalMediaMissing) {
		t.Errorf("release accepted runtime proxy: %v", releaseErr)
	}
	if !ErrInvalid.Has(unknownErr) || !ErrInvalid.Has(nilErr) {
		t.Errorf("invalid loader boundary accepted: %v, %v", unknownErr, nilErr)
	}
	if !errors.Is(canceledErr, context.Canceled) {
		t.Errorf("cancellation cause lost: %v", canceledErr)
	}
}

func TestInstalledManifestRightsModes(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Manifest)
	}{
		{name: "pending review", mutate: func(manifest *Manifest) { manifest.Components[0].Provenance.ReviewStatus = "pending" }},
		{name: "unresolved component notice", mutate: func(manifest *Manifest) {
			manifest.Components[0].Provenance.Notices = []string{"licenses/unresolved.txt"}
			manifest.Components[0].Provenance.NoticeFiles = []*FileMetadata{nil}
		}},
	} {
		for _, mode := range []VerifyMode{VerifyDevelopmentProxy, VerifyRelease} {
			t.Run(test.name+"/"+string(mode), func(t *testing.T) {
				files, manifest := installedFixture(t)
				test.mutate(manifest)
				data := manifestBytesForTest(t, manifest)
				delete(files, "content/fixture/canvas")

				_, err := LoadInstalledManifest(t.Context(), files, data, mode)

				if (err == nil) != (mode == VerifyDevelopmentProxy) {
					t.Errorf("rights verification mode %s: %v", mode, err)
				}
			})
		}
	}
}

func TestSourceVerificationRequiresUnchangedCanvas(t *testing.T) {
	for _, missing := range []bool{false, true} {
		for _, mode := range []VerifyMode{VerifyDevelopmentProxy, VerifyRelease} {
			name := "altered/" + string(mode)
			if missing {
				name = "missing/" + string(mode)
			}
			t.Run(name, func(t *testing.T) {
				files, manifest := installedFixture(t)
				data := manifestBytesForTest(t, manifest)
				before := bytes.Clone(data)
				files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}
				if missing {
					delete(files, "content/fixture/canvas")
				} else {
					files["content/fixture/canvas"].Data = []byte("altered editable canvas")
				}

				_, generationErr := GenerateManifest(t.Context(), files)
				verificationErr := VerifyManifest(t.Context(), files, data, mode)
				validationErr := ValidateManifest(t.Context(), files, manifest, mode)

				if missing {
					for _, err := range []error{generationErr, verificationErr, validationErr} {
						if !errors.Is(err, ErrSourceOmitted) || err == ErrSourceOmitted {
							t.Errorf("missing canvas did not return wrapped sentinel: %v", err)
						}
					}
				} else {
					if generationErr != nil {
						t.Errorf("generation could not fingerprint the altered source: %v", generationErr)
					}
					if !ErrInvalid.Has(verificationErr) || !ErrInvalid.Has(validationErr) {
						t.Errorf("changed source passed verification: %v, %v", verificationErr, validationErr)
					}
				}
				if !bytes.Equal(before, data) || !bytes.Equal(before, files["content/manifest.json"].Data) {
					t.Error("source verification repaired the committed manifest")
				}
			})
		}
	}
}

func installedFixture(t *testing.T) (fstest.MapFS, *Manifest) {
	t.Helper()
	source, _, rights := finalManifestFixture(t)
	files := make(fstest.MapFS)
	err := fs.WalkDir(source.base, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, readErr := fs.ReadFile(source.base, name)
		if readErr == nil {
			files[name] = &fstest.MapFile{Data: data}
		}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range source.files {
		copyFile := *file
		copyFile.Data = bytes.Clone(file.Data)
		files[name] = &copyFile
	}
	files["content/fixture/canvas"] = &fstest.MapFile{Data: []byte("editable synthetic canvas, not production media")}
	for i := range rights.Deliveries {
		if rights.Deliveries[i].AssetID == "ART-FIXTURE" {
			rights.Deliveries[i].SourcePath = "content/fixture/canvas"
		}
	}
	putJSON(t, files, "content/catalogue/provenance.json", rights)

	return files, generated(t, files)
}

func manifestBytesForTest(t *testing.T, manifest *Manifest) []byte {
	t.Helper()
	data, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func visualManifestRecord(t *testing.T, manifest *Manifest) *ManifestRecord {
	t.Helper()
	for i := range manifest.Records {
		if manifest.Records[i].ID == "ART-FIXTURE" {
			return &manifest.Records[i]
		}
	}
	t.Fatal("missing synthetic visual record")
	return nil
}
