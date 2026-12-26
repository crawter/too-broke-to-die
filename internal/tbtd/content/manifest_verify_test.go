// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"os"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestManifestVerificationPreservesEveryInput(t *testing.T) {
	filesystem, _, _ := finalManifestFixture(t)
	manifest := generated(t, filesystem)
	canonical, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	filesystem.files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(canonical), Mode: 0444}
	before := make(fstest.MapFS, len(filesystem.files))
	for name, file := range filesystem.files {
		snapshot := *file
		snapshot.Data = bytes.Clone(file.Data)
		before[name] = &snapshot
	}

	regenerated, err := GenerateManifest(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := ManifestBytes(t.Context(), regenerated)
	if err != nil {
		t.Fatal(err)
	}
	if err = VerifyManifest(t.Context(), filesystem, canonical, VerifyRelease); err != nil {
		t.Fatal(err)
	}
	staleErr := VerifyManifest(t.Context(), filesystem, append(bytes.Clone(canonical), '\n'), VerifyDevelopmentProxy)
	invalidErr := VerifyManifest(t.Context(), filesystem, []byte("{"), VerifyDevelopmentProxy)

	if !bytes.Equal(canonical, repeated) || !ErrInvalid.Has(staleErr) || !ErrInvalid.Has(invalidErr) {
		t.Fatalf("generation/verification disagreement: stale %v, invalid %v", staleErr, invalidErr)
	}
	if !reflect.DeepEqual(before, filesystem.files) {
		t.Fatal("generation or read-only verification changed an input, export or committed artifact")
	}
}

func TestVerifyManifestModesAndBytes(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	manifest := generated(t, inputs)
	canonical, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		mode VerifyMode
		data []byte
		pass bool
	}{
		{name: "development", mode: VerifyDevelopmentProxy, data: canonical, pass: true},
		{name: "release missing deliveries", mode: VerifyRelease, data: canonical},
		{name: "empty mode", data: canonical},
		{name: "unknown mode", mode: VerifyMode("other"), data: canonical},
		{name: "missing bytes", mode: VerifyDevelopmentProxy},
		{name: "malformed bytes", mode: VerifyDevelopmentProxy, data: []byte("{")},
		{name: "stale bytes", mode: VerifyDevelopmentProxy, data: []byte(`{"schema_version":0}`)},
		{name: "previous schema", mode: VerifyDevelopmentProxy, data: bytes.Replace(canonical, []byte(`"schema_version": 2`), []byte(`"schema_version": 1`), 1)},
		{name: "different whitespace", mode: VerifyDevelopmentProxy, data: append(bytes.Clone(canonical), '\n')},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := bytes.Clone(test.data)
			inputs["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(test.data), Mode: 0444}

			err := VerifyManifest(t.Context(), inputs, test.data, test.mode)

			if (err == nil) != test.pass {
				t.Fatalf("verification: %v; want pass %v", err, test.pass)
			}
			if !bytes.Equal(before, test.data) || !bytes.Equal(before, inputs["content/manifest.json"].Data) {
				t.Fatal("verification mutated supplied or stored bytes")
			}
		})
	}
}

func TestVerifyManifestProxyRefusal(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	putJSON(t, inputs, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{visualRequirement()}})
	manifest := generated(t, inputs)
	data, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(data)
	inputs["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}

	err = VerifyManifest(t.Context(), inputs, data, VerifyRelease)

	if !errors.Is(err, ErrFinalMediaMissing) {
		t.Fatalf("release did not identify proxy runtime delivery: %v", err)
	}
	if !bytes.Equal(before, data) || !bytes.Equal(before, inputs["content/manifest.json"].Data) {
		t.Fatal("proxy refusal changed committed bytes")
	}
}

func TestValidateManifestRejectsUnknownMode(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	manifest := generated(t, inputs)

	err := ValidateManifest(t.Context(), inputs, manifest, VerifyMode("other"))

	if !ErrInvalid.Has(err) {
		t.Fatalf("unknown validation mode: %v", err)
	}
}

func TestVerifyManifestFinalDelivery(t *testing.T) {
	filesystem, manifest, _ := finalManifestFixture(t)
	data, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(data)
	filesystem.files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}

	err = VerifyManifest(t.Context(), filesystem, data, VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, data) || !bytes.Equal(before, filesystem.files["content/manifest.json"].Data) {
		t.Fatal("release verification changed bytes")
	}
	// Missing font bytes are represented honestly in a freshly generated inventory,
	// so release rejection cannot be explained by stale committed bytes.
	delete(filesystem.files, "content/fixture/font")
	missing := generated(t, filesystem)
	missingBytes, err := ManifestBytes(t.Context(), missing)
	if err != nil {
		t.Fatal(err)
	}
	missingBefore := bytes.Clone(missingBytes)
	filesystem.files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(missingBytes), Mode: 0444}

	err = VerifyManifest(t.Context(), filesystem, missingBytes, VerifyRelease)

	if !errors.Is(err, ErrFinalMediaMissing) || !bytes.Equal(missingBefore, missingBytes) || !bytes.Equal(missingBefore, filesystem.files["content/manifest.json"].Data) {
		t.Fatalf("missing final export: %v; bytes must remain unchanged", err)
	}
}

func TestVerifyManifestVisualExportFormat(t *testing.T) {
	for _, test := range []struct {
		name      string
		alpha     byte
		colorType byte
		pass      bool
	}{
		{name: "RGBA", alpha: 0, colorType: 6, pass: true},
		{name: "RGB", alpha: 255, colorType: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			filesystem, manifest, _ := finalManifestFixture(t)
			picture := image.NewNRGBA(image.Rect(0, 0, 1, 1))
			picture.Pix[3] = test.alpha
			var encoded bytes.Buffer
			if err := png.Encode(&encoded, picture); err != nil {
				t.Fatal(err)
			}
			pixels := encoded.Bytes()
			if len(pixels) < 26 || pixels[25] != test.colorType {
				t.Fatal("fixture does not have the specified PNG color type")
			}
			if _, err := png.Decode(bytes.NewReader(pixels)); err != nil {
				t.Fatalf("fixture is not a valid PNG: %v", err)
			}
			filesystem.files["content/fixture/image"] = &fstest.MapFile{Data: pixels}
			sum := sha256.Sum256(pixels)
			for i := range manifest.Records {
				record := &manifest.Records[i]
				if record.ExportPath == "content/fixture/image" {
					record.File = &FileMetadata{Path: record.ExportPath, Size: int64(len(pixels)), SHA256: hex.EncodeToString(sum[:])}
				}
			}
			data, err := ManifestBytes(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			before := bytes.Clone(data)
			filesystem.files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}

			err = VerifyManifest(t.Context(), filesystem, data, VerifyRelease)

			if test.pass {
				if err != nil {
					t.Fatalf("valid RGBA delivery rejected: %v", err)
				}
			} else {
				if !ErrInvalid.Has(err) {
					t.Fatalf("RGB delivery declared as RGBA was not rejected as invalid: %v", err)
				}
				if _, generationErr := GenerateManifest(t.Context(), filesystem); !ErrInvalid.Has(generationErr) {
					t.Fatalf("RGB delivery was only rejected as stale manifest bytes: %v", generationErr)
				}
			}
			if !bytes.Equal(before, data) || !bytes.Equal(before, filesystem.files["content/manifest.json"].Data) {
				t.Fatal("format verification changed supplied or stored manifest bytes")
			}
		})
	}
}

func TestPNGExportConfirmsDecodedBytes(t *testing.T) {
	const imagePath = "content/art/example.png"
	imageBytes := func(red byte) []byte {
		t.Helper()
		picture := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		picture.Pix[0], picture.Pix[3] = red, 128
		var encoded bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.NoCompression}
		if err := encoder.Encode(&encoded, picture); err != nil {
			t.Fatal(err)
		}
		return encoded.Bytes()
	}
	original := imageBytes(42)
	replacement := imageBytes(43)
	if len(original) != len(replacement) || bytes.Equal(original, replacement) {
		t.Fatal("fixture must contain two distinct images of the same size")
	}
	const pngEndChunkSize = 12
	truncated := original[:len(original)-pngEndChunkSize]
	if _, err := png.DecodeConfig(bytes.NewReader(truncated)); err != nil {
		t.Fatalf("fixture must retain a valid PNG header: %v", err)
	}
	originalDigest := sha256.Sum256(original)
	truncatedDigest := sha256.Sum256(truncated)
	for _, tc := range []struct {
		name   string
		pixels []byte
		digest [sha256.Size]byte
		valid  bool
	}{
		{name: "matching PNG", pixels: original, digest: originalDigest, valid: true},
		{name: "different PNG of the same size", pixels: replacement, digest: originalDigest},
		{name: "matching digest but incomplete PNG", pixels: truncated, digest: truncatedDigest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{imagePath: {Data: tc.pixels}}
			metadata := &FileMetadata{Path: imagePath, Size: int64(len(tc.pixels)), SHA256: hex.EncodeToString(tc.digest[:])}

			err := verifyPNGExport(t.Context(), files, metadata)

			if tc.valid && err != nil {
				t.Fatalf("matching PNG rejected: %v", err)
			}
			if !tc.valid && !ErrInvalid.Has(err) {
				t.Fatalf("invalid PNG payload accepted: %v", err)
			}
		})
	}
}

func BenchmarkValidateRuntimePictures(b *testing.B) {
	root, err := os.OpenRoot("../../..")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			b.Error(closeErr)
		}
	})
	filesystem := root.FS()
	manifest, err := GenerateManifest(b.Context(), filesystem)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ValidateRuntimeManifest(b.Context(), filesystem, manifest, VerifyDevelopmentProxy); err != nil {
			b.Fatal(err)
		}
	}
}

func TestVerifyManifestInvalidExportIsNotStaleness(t *testing.T) {
	filesystem, manifest, _ := finalManifestFixture(t)
	bad := []byte("not a font")
	filesystem.files["content/fixture/font"] = &fstest.MapFile{Data: bad}
	sum := sha256.Sum256(bad)
	for i := range manifest.Records {
		record := &manifest.Records[i]
		if record.ExportPath == "content/fixture/font" {
			record.File = &FileMetadata{Path: record.ExportPath, Size: int64(len(bad)), SHA256: hex.EncodeToString(sum[:])}
		}
	}
	data, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(data)
	filesystem.files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}

	err = VerifyManifest(t.Context(), filesystem, data, VerifyRelease)

	if !ErrInvalid.Has(err) || !bytes.Equal(before, data) || !bytes.Equal(before, filesystem.files["content/manifest.json"].Data) {
		t.Fatalf("invalid final export: %v; bytes must remain unchanged", err)
	}
	// Generation itself validates media before comparing any committed bytes.
	if _, err := GenerateManifest(t.Context(), filesystem); err == nil {
		t.Fatal("invalid export was only rejected as a stale artifact")
	}
}
