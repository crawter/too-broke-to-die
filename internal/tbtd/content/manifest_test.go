// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

var _ fs.FS = overlayFS{}

type overlayFS struct {
	base  fs.FS
	files fstest.MapFS
}

func (overlay overlayFS) Open(name string) (fs.File, error) {
	if _, ok := overlay.files[name]; ok {
		return overlay.files.Open(name)
	}
	return overlay.base.Open(name)
}

func manifestFS() overlayFS {
	return overlayFS{base: fstest.MapFS{
		"content/catalogue/visuals.json":    &fstest.MapFile{Data: []byte(`{"schema_version":1,"records":[]}`)},
		"content/catalogue/audio.json":      &fstest.MapFile{Data: []byte(`{"schema_version":1,"records":[]}`)},
		"content/catalogue/fonts.json":      &fstest.MapFile{Data: []byte(`{"schema_version":1,"records":[]}`)},
		"content/catalogue/provenance.json": &fstest.MapFile{Data: []byte(`{"schema_version":1,"review_policy":"fixture","deliveries":[],"sources":[],"components":[]}`)},
	}, files: fstest.MapFS{}}
}

// Read-only checkout tests share a full validation of the delivered media.
var prepareCampaignManifest = sync.OnceValues(func() (*Manifest, error) {
	return GenerateManifest(context.Background(), os.DirFS("../../.."))
})

func campaignManifestForTest(t *testing.T) *Manifest {
	t.Helper()
	manifest, err := prepareCampaignManifest()
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func generated(t *testing.T, filesystem fs.FS) *Manifest {
	t.Helper()
	manifest, err := GenerateManifest(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func manifestEntry(t *testing.T, manifest *Manifest, id string) ManifestRecord {
	t.Helper()
	for _, record := range manifest.Records {
		if record.ID == id {
			return record
		}
	}
	t.Fatalf("missing record %s", id)
	return ManifestRecord{}
}

func TestGenerateManifestArtifact(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	manifest := generated(t, inputs)
	data, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	inputs["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data), Mode: 0444}

	err = VerifyManifest(t.Context(), inputs, data, VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(inputs["content/manifest.json"].Data, data) {
		t.Fatal("verification changed the isolated artifact")
	}
	if manifest.SchemaVersion != 2 || manifest.ContentVersion != "the-last-receipt-1" || len(manifest.Campaign) != 0 || len(manifest.Records) != 92 {
		t.Fatalf("visual inventory differs from the authored campaign: %+v", manifest)
	}
	for _, component := range manifest.Components {
		if component.Kind == "font" {
			t.Fatal("font provenance synthesized without a registered font")
		}
	}
	if !errors.Is(ValidateManifest(t.Context(), inputs, manifest, VerifyRelease), ErrFinalMediaMissing) {
		t.Fatal("empty registers were treated as completed release assets")
	}
}

func TestManifestRejectsPreviousSchema(t *testing.T) {
	files := manifestFS()
	manifest := generated(t, files)
	manifest.SchemaVersion = 1

	err := validateManifest(t.Context(), files, manifest, false, nil)

	if !ErrInvalid.Has(err) {
		t.Fatalf("previous schema accepted: %v", err)
	}
}

func TestManifestAssetStatuses(t *testing.T) {
	for _, test := range []struct {
		name   string
		record ManifestRecord
		mode   VerifyMode
		pass   bool
	}{
		{name: "proxy development", record: ManifestRecord{Status: AssetProxy}, mode: VerifyDevelopmentProxy, pass: true},
		{name: "proxy release", record: ManifestRecord{Status: AssetProxy}, mode: VerifyRelease},
		{name: "reference", record: ManifestRecord{Status: AssetReferenceOnly}, mode: VerifyRelease, pass: true},
		{name: "rejected", record: ManifestRecord{Status: AssetRejected}, mode: VerifyRelease, pass: true},
		{name: "accepted", record: ManifestRecord{Status: AssetAccepted, Final: true}, mode: VerifyRelease, pass: true},
		{name: "missing status", mode: VerifyDevelopmentProxy},
		{name: "unknown status", record: ManifestRecord{Status: AssetStatus("candidate")}, mode: VerifyDevelopmentProxy},
		{name: "accepted not final", record: ManifestRecord{Status: AssetAccepted}, mode: VerifyDevelopmentProxy},
		{name: "final proxy", record: ManifestRecord{Status: AssetProxy, Final: true}, mode: VerifyDevelopmentProxy},
		{name: "final reference", record: ManifestRecord{Status: AssetReferenceOnly, Final: true}, mode: VerifyDevelopmentProxy},
		{name: "final rejected", record: ManifestRecord{Status: AssetRejected, Final: true}, mode: VerifyDevelopmentProxy},
		{name: "proxy path", record: ManifestRecord{Status: AssetProxy, ExportPath: "content/missing"}, mode: VerifyDevelopmentProxy},
		{name: "proxy file", record: ManifestRecord{Status: AssetProxy, File: &FileMetadata{}}, mode: VerifyDevelopmentProxy},
		{name: "proxy additional export", record: ManifestRecord{Status: AssetProxy, AdditionalExports: []string{"content/missing"}}, mode: VerifyDevelopmentProxy},
		{name: "proxy additional metadata", record: ManifestRecord{Status: AssetProxy, AdditionalFiles: []*FileMetadata{nil}}, mode: VerifyDevelopmentProxy},
		{name: "proxy authorship", record: ManifestRecord{Status: AssetProxy, Provenance: &Provenance{Authorship: "claim"}}, mode: VerifyDevelopmentProxy},
		{name: "proxy rights", record: ManifestRecord{Status: AssetProxy, Provenance: &Provenance{License: "claim"}}, mode: VerifyDevelopmentProxy},
		{name: "proxy evidence", record: ManifestRecord{Status: AssetProxy, Provenance: &Provenance{Evidence: []string{"content/claim"}}}, mode: VerifyDevelopmentProxy},
		{name: "proxy reviewed", record: ManifestRecord{Status: AssetProxy, Provenance: &Provenance{ReviewStatus: "reviewed"}}, mode: VerifyDevelopmentProxy},
		{name: "reference export", record: ManifestRecord{Status: AssetReferenceOnly, ExportPath: "content/missing"}, mode: VerifyDevelopmentProxy},
		{name: "rejected export", record: ManifestRecord{Status: AssetRejected, ExportPath: "content/missing"}, mode: VerifyDevelopmentProxy},
		{name: "reference additional export", record: ManifestRecord{Status: AssetReferenceOnly, AdditionalExports: []string{"content/missing"}}, mode: VerifyDevelopmentProxy},
		{name: "rejected metadata", record: ManifestRecord{Status: AssetRejected, File: &FileMetadata{}}, mode: VerifyDevelopmentProxy},
	} {
		t.Run(test.name, func(t *testing.T) {
			record := test.record
			record.ID = "ART-FIXTURE"

			err := record.ValidateStatus(test.mode)

			if (err == nil) != test.pass {
				t.Fatalf("validation = %v; want pass %v", err, test.pass)
			}
		})
	}
}

func TestManifestStatusRegister(t *testing.T) {
	for _, status := range []AssetStatus{AssetProxy, AssetReferenceOnly, AssetRejected, AssetStatus("unknown")} {
		t.Run(string(status), func(t *testing.T) {
			files := manifestFS()
			putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{visualRequirement()}})
			putJSON(t, files.files, "content/catalogue/provenance.json", provenanceSource{SchemaVersion: 1, ReviewPolicy: "fixture", Deliveries: []deliveryEntry{}, Sources: []provenanceEntry{{AssetID: "ART-FIXTURE", Status: status, Evidence: []string{}}}})

			manifest, err := GenerateManifest(t.Context(), files)

			if status == AssetStatus("unknown") {
				if !ErrInvalid.Has(err) {
					t.Fatalf("unknown authored status accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if record := manifestEntry(t, manifest, "ART-FIXTURE"); record.Status != status || record.Final || record.ExportPath != "" {
				t.Fatalf("incorrect generated state: %+v", record)
			}
		})
	}
}

func TestManifestInvalidRegisters(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
		data string
	}{
		{name: "unknown provenance asset", path: "provenance", data: `{"schema_version":1,"review_policy":"fixture","deliveries":[],"sources":[{"asset_id":"ART-UNKNOWN"}]}`},
		{name: "unknown field", path: "provenance", data: `{"schema_version":1,"review_policy":"fixture","deliveries":[],"sources":[],"other":true}`},
		{name: "duplicate key", path: "provenance", data: `{"schema_version":1,"schema_version":1,"review_policy":"fixture","deliveries":[],"sources":[]}`},
		{name: "audio schema", path: "audio", data: `{"schema_version":0,"records":[]}`},
		{name: "missing audio records", path: "audio", data: `{"schema_version":1}`},
		{name: "null fonts", path: "fonts", data: `{"schema_version":1,"records":null}`},
		{name: "unknown font field", path: "fonts", data: `{"schema_version":1,"records":[],"family":"unregistered"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := manifestFS()
			files.files["content/catalogue/"+test.path+".json"] = &fstest.MapFile{Data: []byte(test.data)}

			_, err := GenerateManifest(t.Context(), files)

			if !ErrInvalid.Has(err) {
				t.Fatalf("malformed register accepted: %v", err)
			}
		})
	}
}

func TestManifestDeliveredFileAndProvenance(t *testing.T) {
	files, manifest, _ := finalManifestFixture(t)
	record := manifestEntry(t, manifest, "SFX-FIXTURE")
	sum := sha256.Sum256(files.files["content/fixture/one"].Data)

	err := ValidateManifest(t.Context(), files, manifest, VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}

	if record.File == nil || record.File.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("bad delivered digest: %+v", record.File)
	}
	for i := range manifest.Records {
		if manifest.Records[i].ID == record.ID {
			manifest.Records[i].File.Size++
		}
	}
	if err := ValidateManifest(t.Context(), files, manifest, VerifyDevelopmentProxy); err == nil {
		t.Fatal("forged metadata accepted")
	}
}

func TestManifestInventoryAndReferences(t *testing.T) {
	files, manifest, _ := finalManifestFixture(t)
	original := manifest.Records[0]

	err := ValidateManifest(t.Context(), files, manifest, VerifyDevelopmentProxy)
	if err != nil {
		t.Fatal(err)
	}

	manifest.Records[0].Bindings = []string{"CAP-UNRESOLVED"}
	if err := validateManifest(t.Context(), files, manifest, false, nil); err == nil {
		t.Fatal("dangling presentation reference accepted")
	}
	if reflect.DeepEqual(original.Bindings, manifest.Records[0].Bindings) {
		t.Fatal("fixture did not change")
	}
	manifest.Records[0] = original
	manifest.Records = append(manifest.Records, original)
	if err := ValidateManifest(t.Context(), files, manifest, VerifyDevelopmentProxy); err == nil {
		t.Fatal("duplicate record accepted")
	}
}

func TestConfinedFileReferences(t *testing.T) {
	rootPath := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(rootPath, "content")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})

	_, err = fingerprint(t.Context(), root.FS(), "content/secret")

	if err == nil {
		t.Fatal("symlink escaped the root")
	}
}

func waveFixture(bits uint16) []byte {
	payload := int(bits / 8)
	data := make([]byte, 44+payload)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 1)
	binary.LittleEndian.PutUint32(data[24:28], 48000)
	binary.LittleEndian.PutUint32(data[28:32], 48000*uint32(payload))
	binary.LittleEndian.PutUint16(data[32:34], uint16(payload))
	binary.LittleEndian.PutUint16(data[34:36], bits)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(payload))
	return data
}

// These containers are synthetic test fixtures, not production media.
type vorbisBits struct {
	data []byte
	bits uint
}

func (bits *vorbisBits) put(value uint32, count uint) {
	for i := uint(0); i < count; i++ {
		if bits.bits%8 == 0 {
			bits.data = append(bits.data, 0)
		}
		bits.data[len(bits.data)-1] |= byte((value >> i) & 1 << (bits.bits % 8))
		bits.bits++
	}
}

func oggFixture() []byte {
	return oggFixtureWithGranule(96)
}

func oggFixtureWithGranule(granule uint64) []byte {
	ident := make([]byte, 30)
	copy(ident, "\x01vorbis")
	ident[11] = 2
	binary.LittleEndian.PutUint32(ident[12:16], 48000)
	block := byte(6)
	if granule > 97 {
		block = 13
	}
	ident[28], ident[29] = block<<4|block, 1
	comment := append([]byte("\x03vorbis"), make([]byte, 8)...)
	comment = append(comment, 1)
	var bits vorbisBits
	bits.put(0, 8)
	bits.put(0x564342, 24)
	bits.put(1, 16)
	bits.put(1, 24)
	bits.put(0, 1)
	bits.put(0, 1)
	bits.put(0, 5)
	bits.put(0, 4)
	bits.put(0, 6)
	bits.put(0, 16)
	bits.put(0, 6)
	bits.put(1, 16)
	bits.put(0, 5)
	bits.put(0, 2)
	bits.put(0, 4)
	bits.put(0, 6)
	bits.put(0, 16)
	bits.put(0, 24)
	bits.put(0, 24)
	bits.put(0, 24)
	bits.put(0, 6)
	bits.put(0, 8)
	bits.put(0, 3)
	bits.put(0, 1)
	bits.put(0, 6)
	bits.put(0, 16)
	bits.put(0, 1)
	bits.put(0, 1)
	bits.put(0, 2)
	bits.put(0, 8)
	bits.put(0, 8)
	bits.put(0, 8)
	bits.put(0, 6)
	bits.put(0, 1)
	bits.put(0, 16)
	bits.put(0, 16)
	bits.put(0, 8)
	bits.put(1, 1)
	setup := append([]byte("\x05vorbis"), bits.data...)
	var stream []byte
	pages := []struct {
		flags   byte
		granule uint64
		packets [][]byte
	}{
		{2, 0, [][]byte{ident}},
		{0, 0, [][]byte{comment, setup}},
	}
	count := 4
	if block == 13 {
		count = int((granule+4095)/4096) + 1
	}
	for done := 0; done < count; {
		n := min(255, count-done)
		packets := make([][]byte, n)
		for i := range packets {
			packets[i] = []byte{0}
		}
		done += n
		flags := byte(0)
		position := uint64(done-1) * (uint64(1) << (block - 1))
		if done == count {
			flags, position = 4, granule
		}
		pages = append(pages, struct {
			flags   byte
			granule uint64
			packets [][]byte
		}{flags: flags, granule: position, packets: packets})
	}
	for sequence, page := range pages {
		header := make([]byte, 27+len(page.packets))
		copy(header, "OggS")
		header[5] = page.flags
		binary.LittleEndian.PutUint64(header[6:14], page.granule)
		binary.LittleEndian.PutUint32(header[14:18], 1)
		binary.LittleEndian.PutUint32(header[18:22], uint32(sequence))
		header[26] = byte(len(page.packets))
		for i, packet := range page.packets {
			header[27+i] = byte(len(packet))
			header = append(header, packet...)
		}
		var crc uint32
		for _, value := range header {
			crc ^= uint32(value) << 24
			for bit := 0; bit < 8; bit++ {
				if crc&0x80000000 != 0 {
					crc = crc<<1 ^ 0x04c11db7
				} else {
					crc <<= 1
				}
			}
		}
		binary.LittleEndian.PutUint32(header[22:26], crc)
		stream = append(stream, header...)
	}
	return stream
}

func fontFixture() []byte {
	cmap := make([]byte, 274)
	binary.BigEndian.PutUint16(cmap[2:4], 1)
	binary.BigEndian.PutUint16(cmap[4:6], 3)
	binary.BigEndian.PutUint16(cmap[6:8], 1)
	binary.BigEndian.PutUint32(cmap[8:12], 12)
	binary.BigEndian.PutUint16(cmap[14:16], 262)
	head := make([]byte, 54)
	binary.BigEndian.PutUint32(head[:4], 0x00010000)
	binary.BigEndian.PutUint32(head[12:16], 0x5f0f3cf5)
	binary.BigEndian.PutUint16(head[18:20], 1000)
	hhea := make([]byte, 36)
	binary.BigEndian.PutUint32(hhea[:4], 0x00010000)
	binary.BigEndian.PutUint16(hhea[34:36], 1)
	maxp := make([]byte, 32)
	binary.BigEndian.PutUint32(maxp[:4], 0x00010000)
	binary.BigEndian.PutUint16(maxp[4:6], 1)
	name := make([]byte, 6)
	binary.BigEndian.PutUint16(name[4:6], 6)
	tables := []struct {
		tag  string
		data []byte
	}{{"cmap", cmap}, {"glyf", []byte{0}}, {"head", head}, {"hhea", hhea}, {"hmtx", make([]byte, 4)}, {"loca", make([]byte, 4)}, {"maxp", maxp}, {"name", name}}
	data := make([]byte, 12+16*len(tables))
	binary.BigEndian.PutUint32(data[:4], 0x00010000)
	binary.BigEndian.PutUint16(data[4:6], uint16(len(tables)))
	for i, item := range tables {
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		entry := data[12+i*16 : 28+i*16]
		copy(entry, item.tag)
		binary.BigEndian.PutUint32(entry[8:12], uint32(len(data)))
		binary.BigEndian.PutUint32(entry[12:16], uint32(len(item.data)))
		data = append(data, item.data...)
	}
	return data
}

func finalManifestFixture(t *testing.T) (overlayFS, *Manifest, provenanceSource) {
	t.Helper()
	files := manifestFS()
	for name, data := range map[string][]byte{
		"one": waveFixture(16), "master": waveFixture(24), "source": []byte("synthetic source"),
		"font": fontFixture(), "ogg": oggFixtureWithGranule(48000), "evidence": []byte("synthetic evidence"),
	} {
		files.files["content/fixture/"+name] = &fstest.MapFile{Data: data}
	}
	files.files["licenses/fixture.txt"] = &fstest.MapFile{Data: []byte("fixture notice, not production rights")}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	files.files["content/fixture/image"] = &fstest.MapFile{Data: picture.Bytes()}
	putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{visualRequirement()}})
	audio := AudioRequirement{EventOwner: "fixture", Direction: "fixture", Variations: 1, SourceFormat: "PCM WAV", RuntimeFormat: "PCM WAV", Channels: "mono", SampleRate: 48000, TargetLoudness: "fixture", Transition: "fixture", Tail: "fixture"}
	music := audio
	music.RuntimeFormat = "Ogg Vorbis"
	music.Channels = "stereo"
	music.DurationSeconds = 1
	music.Markers = []TransitionMarker{{Name: "transition"}}
	putJSON(t, files.files, "content/catalogue/audio.json", mediaRegister{SchemaVersion: 1, Records: []ManifestRecord{
		{ID: "SFX-FIXTURE", Kind: "effect", Bindings: []string{}, LoadGroup: "shared", Format: "PCM WAV", Status: AssetProxy, Audio: &audio},
		{ID: "MUS-FIXTURE", Kind: "music", Bindings: []string{}, LoadGroup: "shared", Format: "Ogg Vorbis", Status: AssetProxy, Audio: &music},
	}})
	putJSON(t, files.files, "content/catalogue/fonts.json", mediaRegister{SchemaVersion: 1, Records: []ManifestRecord{{ID: "FONT-FIXTURE", Kind: "font", Bindings: []string{}, LoadGroup: "shared", Format: "sfnt", Status: AssetProxy, Font: &FontRequirement{Family: "fixture", Weight: "Regular", Glyphs: "fixture", SizesPX: []int{24}, IntendedLicense: "fixture", LicenseObligation: "fixture"}}}})
	manifest := generated(t, files)
	rights := provenanceSource{SchemaVersion: 1, ReviewPolicy: "isolated fixtures, not production evidence", Deliveries: []deliveryEntry{}, Sources: []provenanceEntry{}, Components: []componentEntry{}}
	for _, component := range manifest.Components {
		rights.Components = append(rights.Components, componentEntry{ID: component.ID, Kind: component.Kind, Name: component.Name, Authorship: "fixture", SourceMaterial: "fixture", License: "fixture", Permission: "fixture", PerformerConsent: "not applicable: no performer", Attribution: "fixture", Evidence: []string{"content/fixture/evidence"}, Notices: []string{"licenses/fixture.txt"}, Review: "fixture", ReviewStatus: "reviewed"})
	}
	for _, record := range manifest.Records {
		entry := provenanceEntry{AssetID: record.ID, Status: AssetAccepted, Final: true, Authorship: "fixture", SourceMaterial: "fixture", License: "fixture", Permission: "fixture", PerformerConsent: "not applicable: no performer", Attribution: "fixture", Evidence: []string{"content/fixture/evidence"}, Review: "fixture", ReviewStatus: "reviewed"}
		delivery := deliveryEntry{AssetID: record.ID, SourcePath: "content/fixture/source", ExportPath: "content/fixture/one", AdditionalExports: []string{}}
		switch record.Kind {
		case "visual":
			entry.Model = "synthetic-fixture-model"
			entry.Prompt = "Synthetic codec test, not delivered artwork."
			delivery.Inspection = []VisualInspection{{Result: InspectionPass, InspectedBy: "test fixture", Notes: "Synthetic inspection data, not human approval."}}
			delivery.ExportPath = "content/fixture/image"
			delivery.VisualHandoff = []VisualHandoff{{LogicalWidth: 1, LogicalHeight: 1, Pivot: "fixture", Sockets: []HandoffSocket{}}}
		case "font":
			delivery.ExportPath = "content/fixture/font"
			entry.Notices = []string{"licenses/fixture.txt"}
		case "effect":
			delivery.SourcePath = "content/fixture/master"
		case "music":
			delivery.SourcePath = "content/fixture/master"
			delivery.ExportPath = "content/fixture/ogg"
			delivery.LoopEndSample = 48000
			delivery.Markers = []TransitionMarker{{Name: "transition", Sample: 1, Resolved: true}}
		}
		rights.Sources = append(rights.Sources, entry)
		rights.Deliveries = append(rights.Deliveries, delivery)
	}
	putJSON(t, files.files, "content/catalogue/provenance.json", rights)

	return files, generated(t, files), rights
}

func TestStrictInventoryWithIsolatedFixtures(t *testing.T) {
	files, manifest, _ := finalManifestFixture(t)

	err := ValidateManifest(t.Context(), files, manifest, VerifyRelease)
	if err != nil {
		t.Fatal(err)
	}

	delete(files.files, "licenses/fixture.txt")
	missing := generated(t, files)
	if err := ValidateManifest(t.Context(), files, missing, VerifyDevelopmentProxy); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManifest(t.Context(), files, missing, VerifyRelease); err == nil {
		t.Fatal("missing licence notice accepted")
	}
}

func TestDeclaredPictureRecordsAtGenerationAndInstallation(t *testing.T) {
	passing := VisualInspection{Result: InspectionPass, InspectedBy: "fixture", Notes: "Synthetic inspection."}
	for _, test := range []struct {
		name       string
		generation Provenance
		inspection VisualInspection
		want       string
	}{
		{name: "prompt only", generation: Provenance{Model: "fixture-model", Prompt: "Draw a fixture."}, inspection: passing},
		{name: "references only", generation: Provenance{Model: "fixture-model", ReferenceIDs: []string{"char-sol-sheet"}}, inspection: passing},
		{name: "missing model", generation: Provenance{Prompt: "Draw a fixture."}, inspection: passing, want: "declared image generation requires a model and a prompt or references"},
		{name: "missing inputs", generation: Provenance{Model: "fixture-model", Prompt: " "}, inspection: passing, want: "declared image generation requires a model and a prompt or references"},
		{name: "invalid reference", generation: Provenance{Model: "fixture-model", ReferenceIDs: []string{"../anchor"}}, inspection: passing, want: "invalid or duplicate image reference identity"},
		{name: "duplicate reference", generation: Provenance{Model: "fixture-model", ReferenceIDs: []string{"char-sol-sheet", "char-sol-sheet"}}, inspection: passing, want: "invalid or duplicate image reference identity"},
		{name: "missing declared evidence", generation: Provenance{Evidence: []string{"content/fixture/absent"}}, inspection: passing, want: "missing declared image evidence content/fixture/absent"},
		{name: "failed inspection", inspection: VisualInspection{Result: InspectionFail, InspectedBy: "fixture", Notes: "Synthetic refusal."}, want: "declared image inspection"},
		{name: "missing inspector", inspection: VisualInspection{Result: InspectionPass, InspectedBy: " ", Notes: "Synthetic inspection."}, want: "declared image inspection"},
		{name: "missing inspection notes", inspection: VisualInspection{Result: InspectionPass, InspectedBy: "fixture"}, want: "declared image inspection"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, manifest, rights := finalManifestFixture(t)
			declaration := test.generation
			for i := range rights.Sources {
				if rights.Sources[i].AssetID == "ART-FIXTURE" {
					rights.Sources[i] = provenanceEntry{
						AssetID: "ART-FIXTURE", Status: AssetAccepted, Final: true, Model: declaration.Model,
						Prompt: declaration.Prompt, ReferenceIDs: declaration.ReferenceIDs, Evidence: append([]string{}, declaration.Evidence...),
					}
				}
			}
			for i := range rights.Deliveries {
				if rights.Deliveries[i].AssetID == "ART-FIXTURE" {
					rights.Deliveries[i].Inspection = []VisualInspection{test.inspection}
				}
			}
			putJSON(t, files.files, "content/catalogue/provenance.json", rights)
			record := visualManifestRecord(t, manifest)
			record.Provenance, record.Inspection = &declaration, &test.inspection
			committed := manifestBytesForTest(t, manifest)

			_, generationErr := GenerateManifest(t.Context(), files)
			_, installedErr := LoadInstalledManifest(t.Context(), files, committed, VerifyRelease)

			for _, result := range []struct {
				boundary string
				err      error
			}{{boundary: "generation", err: generationErr}, {boundary: "installed loading", err: installedErr}} {
				if test.want == "" {
					if result.err != nil {
						t.Errorf("%s rejected valid picture records: %v", result.boundary, result.err)
					}
				} else if !ErrInvalid.Has(result.err) || !strings.Contains(result.err.Error(), "ART-FIXTURE: "+test.want) {
					t.Errorf("%s did not reject the declared picture record for %q: %v", result.boundary, test.want, result.err)
				}
			}
		})
	}
}

func TestReferencePictureDeclarationsAtGenerationAndInstallation(t *testing.T) {
	const referenceID = "ART-REFERENCE"
	for _, test := range []struct {
		name          string
		provenance    *Provenance
		inspection    *VisualInspection
		want          string
		wantInstalled string
	}{
		{name: "no optional records"},
		{name: "valid generation and evidence", provenance: &Provenance{Model: "fixture-model", ReferenceIDs: []string{"char-sol-sheet"}, Evidence: []string{"content/fixture/evidence"}}},
		{name: "missing model", provenance: &Provenance{Prompt: "Draw a fixture."}, want: "declared image generation requires a model"},
		{name: "missing inputs", provenance: &Provenance{Model: "fixture-model"}, want: "declared image generation requires a model"},
		{name: "invalid reference", provenance: &Provenance{Model: "fixture-model", ReferenceIDs: []string{"../anchor"}}, want: "invalid or duplicate image reference identity"},
		{name: "duplicate reference", provenance: &Provenance{Model: "fixture-model", ReferenceIDs: []string{"char-sol-sheet", "char-sol-sheet"}}, want: "invalid or duplicate image reference identity"},
		{name: "missing evidence", provenance: &Provenance{Evidence: []string{"content/fixture/absent"}}, want: "missing declared image evidence"},
		{name: "failed installed inspection", inspection: &VisualInspection{Result: InspectionFail, InspectedBy: "fixture", Notes: "Synthetic refusal."}, wantInstalled: "declared image inspection"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, _, rights := finalManifestFixture(t)
			reference := visualRequirement()
			reference.ID, reference.Kind, reference.Status = referenceID, "reference", AssetReferenceOnly
			putJSON(t, files.files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: []VisualRecord{visualRequirement(), reference}})
			manifest := generated(t, files)
			for i := range manifest.Records {
				if manifest.Records[i].ID == referenceID {
					manifest.Records[i].Provenance = test.provenance
					manifest.Records[i].Inspection = test.inspection
				}
			}
			committed := manifestBytesForTest(t, manifest)
			if p := test.provenance; p != nil {
				rights.Sources = append(rights.Sources, provenanceEntry{
					AssetID: referenceID, Status: AssetReferenceOnly, Model: p.Model, Prompt: p.Prompt,
					ReferenceIDs: p.ReferenceIDs, Evidence: append([]string{}, p.Evidence...),
				})
				putJSON(t, files.files, "content/catalogue/provenance.json", rights)
			}

			_, generationErr := GenerateManifest(t.Context(), files)
			_, installedErr := LoadInstalledManifest(t.Context(), files, committed, VerifyRelease)

			installedWant := test.want
			if test.wantInstalled != "" {
				installedWant = test.wantInstalled
			}
			for _, result := range []struct {
				boundary string
				err      error
				want     string
			}{{boundary: "generation", err: generationErr, want: test.want}, {boundary: "installed loading", err: installedErr, want: installedWant}} {
				if result.want == "" {
					if result.err != nil {
						t.Errorf("%s rejected reference picture: %v", result.boundary, result.err)
					}
				} else if !ErrInvalid.Has(result.err) || !strings.Contains(result.err.Error(), referenceID+": "+result.want) {
					t.Errorf("%s did not reject reference picture for %q: %v", result.boundary, result.want, result.err)
				}
			}
		})
	}
}

func TestManifestDeliveryRequirements(t *testing.T) {
	for _, test := range []struct {
		name       string
		mutate     func(*provenanceSource)
		generation bool
		cause      error
	}{
		{name: "missing source", generation: true, cause: ErrSourceOmitted, mutate: func(rights *provenanceSource) {
			for i := range rights.Deliveries {
				if rights.Deliveries[i].AssetID == "ART-FIXTURE" {
					rights.Deliveries[i].SourcePath = "content/missing"
				}
			}
		}},
		{name: "missing loop", mutate: func(rights *provenanceSource) {
			for i := range rights.Deliveries {
				if rights.Deliveries[i].AssetID == "MUS-FIXTURE" {
					rights.Deliveries[i].LoopEndSample = 0
				}
			}
		}},
		{name: "short loop", mutate: func(rights *provenanceSource) {
			for i := range rights.Deliveries {
				if rights.Deliveries[i].AssetID == "MUS-FIXTURE" {
					rights.Deliveries[i].LoopStartSample = 1
				}
			}
		}},
		{name: "unresolved marker", mutate: func(rights *provenanceSource) {
			for i := range rights.Deliveries {
				if rights.Deliveries[i].AssetID == "MUS-FIXTURE" {
					rights.Deliveries[i].Markers = nil
				}
			}
		}},
		{name: "missing declared picture evidence", generation: true, mutate: func(rights *provenanceSource) {
			for i := range rights.Sources {
				if rights.Sources[i].AssetID == "ART-FIXTURE" {
					rights.Sources[i].Evidence = []string{"content/missing"}
				}
			}
		}},
		{name: "missing font evidence in release", mutate: func(rights *provenanceSource) {
			for i := range rights.Sources {
				if rights.Sources[i].AssetID == "FONT-FIXTURE" {
					rights.Sources[i].Evidence = []string{"content/missing"}
				}
			}
		}},
		{name: "missing font notice", mutate: func(rights *provenanceSource) {
			for i := range rights.Sources {
				if rights.Sources[i].AssetID == "FONT-FIXTURE" {
					rights.Sources[i].Notices = nil
				}
			}
		}},
		{name: "rights review pending", mutate: func(rights *provenanceSource) {
			for i := range rights.Sources {
				rights.Sources[i].ReviewStatus = "pending"
			}
		}},
		{name: "loop beyond samples", generation: true, mutate: func(rights *provenanceSource) {
			for i := range rights.Deliveries {
				if rights.Deliveries[i].AssetID == "MUS-FIXTURE" {
					rights.Deliveries[i].LoopEndSample++
				}
			}
		}},
		{name: "unsafe export", generation: true, mutate: func(rights *provenanceSource) { rights.Deliveries[0].ExportPath = "content/../outside" }},
		{name: "duplicate delivery", generation: true, mutate: func(rights *provenanceSource) { rights.Deliveries = append(rights.Deliveries, rights.Deliveries[0]) }},
		{name: "unsafe notice", generation: true, mutate: func(rights *provenanceSource) { rights.Sources[0].Notices = []string{"licenses/../outside"} }},
		{name: "duplicate component", generation: true, mutate: func(rights *provenanceSource) { rights.Components = append(rights.Components, rights.Components[0]) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, _, rights := finalManifestFixture(t)
			test.mutate(&rights)
			putJSON(t, files.files, "content/catalogue/provenance.json", rights)

			manifest, err := GenerateManifest(t.Context(), files)

			if test.generation {
				if test.cause != nil {
					if !errors.Is(err, test.cause) {
						t.Errorf("delivery failure lost cause: %v", err)
					}
				} else if !ErrInvalid.Has(err) {
					t.Errorf("invalid delivery accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateManifest(t.Context(), files, manifest, VerifyDevelopmentProxy); err != nil {
				t.Fatal(err)
			}
			if err := ValidateManifest(t.Context(), files, manifest, VerifyRelease); err == nil {
				t.Fatal("incomplete release delivery accepted")
			}
		})
	}
}

func TestDeliveredTechnicalBoundaries(t *testing.T) {
	ctx := context.Background()
	files := manifestFS()
	ogg := oggFixture()
	files.files["content/fixture/complete.ogg"] = &fstest.MapFile{Data: ogg}

	samples, err := vorbisSamples(ctx, files, "content/fixture/complete.ogg")
	if err != nil {
		t.Fatal(err)
	}

	if samples != 96 {
		t.Fatalf("complete Ogg sample count = %d", samples)
	}
	files.files["content/fixture/forged.ogg"] = &fstest.MapFile{Data: oggFixtureWithGranule(97)}
	if _, err := vorbisSamples(ctx, files, "content/fixture/forged.ogg"); err == nil {
		t.Fatal("accepted granule exceeding packet capacity")
	}
	if err := checkVorbisPacket([]byte("\x05vorbis\x01"), 2); err == nil {
		t.Fatal("accepted incomplete setup")
	}
	secondPage := 27 + int(ogg[26]) + int(ogg[27])
	setupStart := secondPage + 27 + int(ogg[secondPage+26]) + int(ogg[secondPage+27])
	setup := ogg[setupStart : setupStart+int(ogg[secondPage+28])]
	if err := checkVorbisPacket(setup, 2); err != nil {
		t.Fatal(err)
	}
	for length := 7; length < len(setup); length++ {
		if err := checkVorbisPacket(setup[:length], 2); err == nil {
			t.Errorf("accepted setup truncated to %d bytes", length)
		}
	}
	for _, length := range []int{27, 58, len(ogg) - 1} {
		files.files["content/fixture/truncated.ogg"] = &fstest.MapFile{Data: ogg[:length]}
		if _, err := vorbisSamples(ctx, files, "content/fixture/truncated.ogg"); err == nil {
			t.Errorf("accepted Ogg truncated to %d bytes", length)
		}
	}
	corrupt := bytes.Clone(ogg)
	corrupt[len(corrupt)-1] ^= 1
	files.files["content/fixture/corrupt.ogg"] = &fstest.MapFile{Data: corrupt}
	if _, err := vorbisSamples(ctx, files, "content/fixture/corrupt.ogg"); err == nil {
		t.Fatal("accepted corrupt Ogg checksum")
	}
	font := fontFixture()
	if err := validateFont(font); err != nil {
		t.Fatal(err)
	}
	for _, length := range []int{12, 64, len(font) - 1} {
		if err := validateFont(font[:length]); err == nil {
			t.Errorf("accepted font truncated to %d bytes", length)
		}
	}
	wav := append(waveFixture(16)[:44], make([]byte, 96000)...)
	binary.LittleEndian.PutUint32(wav[4:8], 96036)
	binary.LittleEndian.PutUint32(wav[40:44], 96000)
	files.files["content/fixture/stinger.wav"] = &fstest.MapFile{Data: wav}

	if err := validateMediaHeader(ctx, files, "content/fixture/stinger.wav", "stinger", false); err != nil {
		t.Fatal(err)
	}
	bad := bytes.Clone(wav)
	binary.LittleEndian.PutUint32(bad[28:32], 1)
	files.files["content/fixture/bad.wav"] = &fstest.MapFile{Data: bad}
	if err := validateMediaHeader(ctx, files, "content/fixture/bad.wav", "effect", false); err == nil {
		t.Fatal("bad PCM rate accepted")
	}
}
