// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"testing/fstest"
)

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

	err = VerifyManifest(t.Context(), filesystem, data, VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, data) {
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

	err = VerifyManifest(t.Context(), filesystem, missingBytes, VerifyRelease)

	if !errors.Is(err, ErrFinalMediaMissing) || !bytes.Equal(missingBefore, missingBytes) {
		t.Fatalf("missing final export: %v; bytes must remain unchanged", err)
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

	err = VerifyManifest(t.Context(), filesystem, data, VerifyRelease)

	if !ErrInvalid.Has(err) || !bytes.Equal(before, data) {
		t.Fatalf("invalid final export: %v; bytes must remain unchanged", err)
	}
	// Generation itself validates media before comparing any committed bytes.
	if _, err := GenerateManifest(t.Context(), filesystem); err == nil {
		t.Fatal("invalid export was only rejected as a stale artifact")
	}
}
