// Copyright (C) 2026 crawter
// All rights reserved.

package packaging

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"too-broke-to-die/internal/tbtd/content"
)

var (
	_ io.Writer = (*rejectArchive)(nil)
	_ fs.FS     = (*revisedManifestFS)(nil)
)

var errArchiveWrite = errors.New("archive output unavailable")

// revisedManifestFS models a source manifest replaced after its first read.
type revisedManifestFS struct {
	files         fs.FS
	replacement   []byte
	manifestReads int
}

func (filesystem *revisedManifestFS) Open(name string) (fs.File, error) {
	if name == "content/manifest.json" {
		filesystem.manifestReads++
		if filesystem.manifestReads > 1 {
			replacement := fstest.MapFS{name: &fstest.MapFile{Data: filesystem.replacement}}
			return replacement.Open(name)
		}
	}
	return filesystem.files.Open(name)
}

type rejectArchive struct{}

func (*rejectArchive) Write([]byte) (int, error) { return 0, errArchiveWrite }

func TestArchiveWriteFailure(t *testing.T) {
	files, options := distributionFixture(t, content.VerifyRelease)
	bundle, err := New(t.Context(), files, options)
	if err != nil {
		t.Fatal(err)
	}

	err = bundle.Write(t.Context(), &rejectArchive{})

	if !errors.Is(err, errArchiveWrite) {
		t.Fatalf("archive write/close failure was lost: %v", err)
	}
}

func TestArchiveReproducibilityAndSelection(t *testing.T) {
	for _, policy := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(policy), func(t *testing.T) {
			files, options := distributionFixture(t, policy)
			before := bytes.Clone(files["content/manifest.json"].Data)

			bundle, err := New(t.Context(), files, options)
			if err != nil {
				t.Fatal(err)
			}

			first := archiveBytes(t, bundle)
			for _, file := range files {
				file.ModTime = time.Unix(999999, 0)
				file.Mode = 0600
			}
			rebuilt, err := New(t.Context(), files, options)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(first, archiveBytes(t, rebuilt)) {
				t.Fatal("archive depends on time, permissions or map order")
			}
			if !bytes.Equal(before, files["content/manifest.json"].Data) {
				t.Fatal("packaging rewrote the manifest")
			}
			entries := unpackArchive(t, first)
			for _, name := range []string{"the-last-receipt", "launch.sh", "README.md", "docs/release.md", "docs/steam.md", "content/manifest.json", "content/runtime/accepted.png", "content/runtime/cue.wav", "content/fonts/fixture.ttf", "content/fonts/OFL.txt", "licenses/dependency.txt", "licenses/product.txt", "packaging/steam/app_build.vdf.in", "packaging/steam/depot_build.vdf.in", "SHA256SUMS"} {
				if _, ok := entries[name]; !ok {
					t.Errorf("missing distribution entry %s", name)
				}
			}
			for _, name := range []string{"content/candidates/reference.png", "content/candidates/rejected.png", "content/candidates/proxy.png", "content/candidates/source.xcf", "content/runtime/unregistered.png", "content/audio/README.md"} {
				if _, ok := entries[name]; ok {
					t.Errorf("unapproved production input shipped: %s", name)
				}
			}
			if !bytes.Equal(entries["content/manifest.json"].data, before) || !bytes.Equal(entries["content/fonts/OFL.txt"].data, files["content/fonts/OFL.txt"].Data) {
				t.Error("manifest provenance or font notice was altered")
			}
			for _, name := range []string{"the-last-receipt", "launch.sh"} {
				if entries[name].mode != 0755 {
					t.Errorf("%s is not executable", name)
				}
			}
			if !strings.Contains(string(entries["launch.sh"].data), "-asset-mode="+string(policy)) {
				t.Error("launcher lost its literal policy")
			}
			wantName := "the-last-receipt-linux-x86_64"
			if policy == content.VerifyDevelopmentProxy {
				wantName += "-proxy"
			}
			if bundle.Name() != wantName {
				t.Errorf("archive name %q", bundle.Name())
			}
			for name, file := range entries {
				if name == "SHA256SUMS" {
					continue
				}
				sum := sha256.Sum256(file.data)
				if !bytes.Contains(entries["SHA256SUMS"].data, []byte(hex.EncodeToString(sum[:])+"  "+name+"\n")) {
					t.Errorf("inventory omitted %s", name)
				}
			}
		})
	}
}

func TestPackageRejectsInvalidDeliveryReadOnly(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(fstest.MapFS)
	}{
		{name: "missing export", mutate: func(files fstest.MapFS) { delete(files, "content/runtime/accepted.png") }},
		{name: "invalid image", mutate: func(files fstest.MapFS) { files["content/runtime/accepted.png"].Data = []byte("invalid image") }},
		{name: "missing audio", mutate: func(files fstest.MapFS) { delete(files, "content/runtime/cue.wav") }},
		{name: "invalid audio", mutate: func(files fstest.MapFS) { files["content/runtime/cue.wav"].Data = []byte("invalid WAV") }},
		{name: "missing font", mutate: func(files fstest.MapFS) { delete(files, "content/fonts/fixture.ttf") }},
		{name: "invalid font", mutate: func(files fstest.MapFS) { files["content/fonts/fixture.ttf"].Data = []byte("invalid font") }},
		{name: "missing font licence", mutate: func(files fstest.MapFS) { delete(files, "content/fonts/OFL.txt") }},
		{name: "stale manifest", mutate: func(files fstest.MapFS) { files["content/manifest.json"].Data = []byte("{}\n") }},
		{name: "incomplete campaign", mutate: func(files fstest.MapFS) { delete(files, "content/data/levels/vault.json") }},
		{name: "missing inspection", mutate: func(files fstest.MapFS) {
			data := strings.ReplaceAll(string(files["content/catalogue/provenance.json"].Data), `"pass"`, `"fail"`)
			files["content/catalogue/provenance.json"].Data = []byte(data)
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files, options := distributionFixture(t, content.VerifyRelease)
			test.mutate(files)
			before := bytes.Clone(files["content/manifest.json"].Data)

			_, err := New(t.Context(), files, options)

			if err == nil {
				t.Fatal("invalid package accepted")
			}
			if !bytes.Equal(before, files["content/manifest.json"].Data) {
				t.Fatal("failed verification repaired the manifest")
			}
		})
	}
}

func TestReleaseRejectsProxiesAndUnknownPolicy(t *testing.T) {
	files, options := distributionFixture(t, content.VerifyDevelopmentProxy)
	options.Mode = content.VerifyRelease
	before := bytes.Clone(files["content/manifest.json"].Data)

	_, err := New(t.Context(), files, options)

	if err == nil || !bytes.Equal(before, files["content/manifest.json"].Data) {
		t.Fatal("release accepted proxies or changed their manifest")
	}
	options.Mode = content.VerifyMode("unknown")
	if _, err = New(t.Context(), files, options); err == nil {
		t.Fatal("unknown policy accepted")
	}
}

func TestPlayerFacingIdentityScan(t *testing.T) {
	foreignTitle := strings.Join([]string{"TOO", "BROKE", "TO", "DIE"}, " ")
	cyrillic := string(rune(0x0421))
	for _, old := range []string{foreignTitle, "Morrow" + "molt", "Iven", "NAR-OLD", cyrillic, `{"caption":"\u004dorrowmolt"}`, `{"caption":"\u0421"}`} {
		t.Run(old, func(t *testing.T) {
			bundle := &Bundle{files: map[string]entry{"content/catalogue/en/fixture.json": {data: []byte(old)}}}

			err := bundle.scan(t.Context())

			if err == nil {
				t.Fatal("incompatible creative identity accepted")
			}
		})
	}
}

func TestPackageRefusesIncompatibleDocumentationAndEvidence(t *testing.T) {
	for _, name := range []string{"README.md", "content/fixture/evidence.txt"} {
		t.Run(name, func(t *testing.T) {
			files, options := distributionFixture(t, content.VerifyRelease)
			files[name].Data = []byte("Morrow" + "molt")

			_, err := New(t.Context(), files, options)

			if err == nil {
				t.Fatal("incompatible documentation or evidence shipped")
			}
		})
	}
}

func TestPackageRejectsWrongArchitectureAndUnsafeNotice(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Options)
	}{
		{name: "wrong architecture", mutate: func(options *Options) { binary.LittleEndian.PutUint16(options.Executable[18:20], 3) }},
		{name: "wrong operating system", mutate: func(options *Options) { options.Executable[7] = 9 }},
		{name: "non executable", mutate: func(options *Options) { options.Executable = []byte("not ELF") }},
		{name: "unsafe notice", mutate: func(options *Options) {
			options.Notices = map[string][]byte{"licenses/../launch.sh": []byte("invalid")}
		}},
		{name: "missing dependency licences", mutate: func(options *Options) { options.Notices = nil }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files, options := distributionFixture(t, content.VerifyRelease)
			test.mutate(&options)

			_, err := New(t.Context(), files, options)

			if err == nil {
				t.Fatal("invalid distribution inputs accepted")
			}
		})
	}
}

func TestPackageRetainsVisualSourceProvenance(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		for _, canvas := range []string{"content/candidates/source.xcf", "content/catalogue/canvas.json"} {
			t.Run(string(mode)+"/"+canvas, func(t *testing.T) {
				files, options := distributionFixture(t, mode)
				setVisualSource(t, files, canvas)
				before := bytes.Clone(files["content/manifest.json"].Data)
				provenance := bytes.Clone(files["content/catalogue/provenance.json"].Data)

				bundle, err := New(t.Context(), files, options)
				if err != nil {
					t.Fatal(err)
				}

				entries := unpackArchive(t, archiveBytes(t, bundle))
				if !bytes.Equal(before, entries["content/manifest.json"].data) || !bytes.Equal(before, files["content/manifest.json"].Data) {
					t.Fatal("packaging changed the verified manifest")
				}
				if !bytes.Equal(provenance, entries["content/catalogue/provenance.json"].data) {
					t.Error("packaging changed the provenance register")
				}
				for _, name := range []string{canvas, "content/candidates/reference.png", "content/candidates/rejected.png", "content/candidates/proxy.png"} {
					if _, ok := entries[name]; ok {
						t.Errorf("production-only input shipped: %s", name)
					}
				}
				if !bytes.Equal(entries["content/runtime/accepted.png"].data, files["content/runtime/accepted.png"].Data) {
					t.Error("runtime export was omitted or changed")
				}
				var manifest content.Manifest
				if err = json.Unmarshal(entries["content/manifest.json"].data, &manifest); err != nil {
					t.Fatal(err)
				}
				found := false
				for _, record := range manifest.Records {
					if record.ID != "ART-FIXTURE" {
						continue
					}
					found = true
					sourceHash := sha256.Sum256(files[canvas].Data)
					exportHash := sha256.Sum256(files["content/runtime/accepted.png"].Data)
					wantSource := content.FileMetadata{Path: canvas, Size: int64(len(files[canvas].Data)), SHA256: hex.EncodeToString(sourceHash[:])}
					wantExport := content.FileMetadata{Path: "content/runtime/accepted.png", Size: int64(len(files["content/runtime/accepted.png"].Data)), SHA256: hex.EncodeToString(exportHash[:])}
					if record.SourcePath != canvas || record.SourceFile == nil || *record.SourceFile != wantSource || record.ExportPath != wantExport.Path || record.File == nil || *record.File != wantExport {
						t.Error("source or export fingerprint was not retained")
					}
					if record.Status != content.AssetAccepted || !record.Final || record.Measurements == nil || record.Measurements.Width != 2 || record.Measurements.Height != 2 {
						t.Error("accepted identity or measured dimensions were not retained")
					}
					if record.Provenance == nil || record.Provenance.License != "fixture" || record.Provenance.Permission != "fixture" || record.Provenance.Model != "synthetic-test-model" || record.Provenance.Prompt != "Synthetic codec pixels, not delivered artwork." {
						t.Error("synthetic test provenance was not retained")
					}
					if record.Inspection == nil || record.Inspection.Result != content.InspectionPass || record.Inspection.InspectedBy != "synthetic fixture" || record.Inspection.Notes != "Test data, not actual visual approval" {
						t.Error("synthetic inspection record was not retained")
					}
				}
				if !found {
					t.Error("accepted visual record missing")
				}
			})
		}
	}
}

func TestPackageShipsVerifiedManifestSnapshot(t *testing.T) {
	files, options := distributionFixture(t, content.VerifyRelease)
	committed := bytes.Clone(files["content/manifest.json"].Data)
	source := &revisedManifestFS{files: files, replacement: []byte("{}\n")}

	bundle, err := New(t.Context(), source, options)
	if err != nil {
		t.Fatal(err)
	}

	entries := unpackArchive(t, archiveBytes(t, bundle))
	if !bytes.Equal(committed, entries["content/manifest.json"].data) {
		t.Error("archive contains a different manifest than the verified source snapshot")
	}
}

func TestPackageRejectsCanvasAsLicenceNotice(t *testing.T) {
	files, options := distributionFixture(t, content.VerifyRelease)
	setVisualSource(t, files, "licenses/fixture.txt")
	before := bytes.Clone(files["content/manifest.json"].Data)

	_, err := New(t.Context(), files, options)

	if err == nil {
		t.Error("editable canvas shipped as a licence notice")
	}
	if !bytes.Equal(before, files["content/manifest.json"].Data) {
		t.Error("rejection changed the manifest")
	}
}

func TestPackageChecksSeparateCanvasAndExportReadOnly(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(fstest.MapFS)
	}{
		{name: "missing canvas", mutate: func(files fstest.MapFS) { delete(files, "content/candidates/source.xcf") }},
		{name: "altered canvas", mutate: func(files fstest.MapFS) {
			files["content/candidates/source.xcf"].Data = []byte("Changed synthetic canvas")
		}},
		{name: "missing export", mutate: func(files fstest.MapFS) { delete(files, "content/runtime/accepted.png") }},
		{name: "invalid export", mutate: func(files fstest.MapFS) { files["content/runtime/accepted.png"].Data = []byte("Not PNG") }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files, options := distributionFixture(t, content.VerifyRelease)
			setVisualSource(t, files, "content/candidates/source.xcf")
			before := bytes.Clone(files["content/manifest.json"].Data)
			test.mutate(files)

			err := content.VerifyManifest(t.Context(), files, before, content.VerifyRelease)
			_, packageErr := New(t.Context(), files, options)

			if err == nil || packageErr == nil {
				t.Errorf("invalid source delivery accepted: verification=%v packaging=%v", err, packageErr)
			}
			if !bytes.Equal(before, files["content/manifest.json"].Data) {
				t.Error("verification repaired the manifest")
			}
		})
	}
}

func TestSelectedInstallationDoesNotBorrowRuntimeFiles(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]entry)
	}{
		{name: "missing export", mutate: func(files map[string]entry) { delete(files, "content/runtime/accepted.png") }},
		{name: "invalid export", mutate: func(files map[string]entry) {
			files["content/runtime/accepted.png"] = entry{data: []byte("Not PNG"), mode: 0644}
		}},
		{name: "missing licence", mutate: func(files map[string]entry) { delete(files, "licenses/fixture.txt") }},
		{name: "missing evidence", mutate: func(files map[string]entry) { delete(files, "content/fixture/evidence.txt") }},
		{name: "missing register", mutate: func(files map[string]entry) { delete(files, "content/catalogue/visuals.json") }},
		{name: "missing additional export", mutate: func(files map[string]entry) { delete(files, "content/fonts/OFL.txt") }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files, options := distributionFixture(t, content.VerifyRelease)
			setVisualSource(t, files, "content/candidates/source.xcf")
			bundle, err := New(t.Context(), files, options)
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := content.GenerateManifest(t.Context(), files)
			if err != nil {
				t.Fatal(err)
			}
			overlay := &sourceCanvasFS{installed: &bundleFS{files: bundle.files}, source: files, canvases: omittedVisualSources(t.Context(), manifest)}
			test.mutate(bundle.files)

			err = content.VerifyManifest(t.Context(), overlay, files["content/manifest.json"].Data, content.VerifyRelease)

			if err == nil {
				t.Fatal("source-tree copy concealed missing or invalid installed runtime input")
			}
		})
	}
}

func TestSelectedInstallationRefingerprintsCanvas(t *testing.T) {
	files, options := distributionFixture(t, content.VerifyRelease)
	setVisualSource(t, files, "content/candidates/source.xcf")
	bundle, err := New(t.Context(), files, options)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	overlay := &sourceCanvasFS{installed: &bundleFS{files: bundle.files}, source: files, canvases: omittedVisualSources(t.Context(), manifest)}
	files["content/candidates/source.xcf"].Data = []byte("Changed after selection")

	err = content.VerifyManifest(t.Context(), overlay, files["content/manifest.json"].Data, content.VerifyRelease)

	if err == nil {
		t.Fatal("post-copy verification ignored the changed source fingerprint")
	}
}

func TestCanvasOverlayNeverBorrowsSharedExportPath(t *testing.T) {
	cases := []struct {
		name       string
		additional bool
	}{
		{name: "primary export", additional: false},
		{name: "additional export", additional: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			const shared = "content/runtime/shared.png"
			visual := content.ManifestRecord{Status: content.AssetAccepted, SourcePath: shared, ExportPath: "content/runtime/visual.png", Visual: &content.VisualRecord{}}
			other := content.ManifestRecord{Status: content.AssetAccepted, ExportPath: shared}
			if test.additional {
				other.ExportPath = "content/runtime/other.png"
				other.AdditionalExports = []string{shared}
			}
			manifest := &content.Manifest{Records: []content.ManifestRecord{visual, other}}
			source := fstest.MapFS{shared: &fstest.MapFile{Data: []byte("Source-tree copy must not conceal an omitted export")}}
			overlay := &sourceCanvasFS{installed: &bundleFS{files: map[string]entry{}}, source: source, canvases: omittedVisualSources(t.Context(), manifest)}

			_, err := fs.ReadFile(overlay, shared)

			if !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("shared export borrowed from source: %v", err)
			}
		})
	}
}

func setVisualSource(t *testing.T, files fstest.MapFS, name string) {
	t.Helper()
	data := strings.ReplaceAll(string(files["content/catalogue/provenance.json"].Data), `"source_path":"content/runtime/accepted.png"`, `"source_path":"`+name+`"`)
	data = strings.ReplaceAll(data, `"evidence":["content/fixture/evidence.txt"]`, `"evidence":["content/fixture/evidence.txt","`+name+`"]`)
	files["content/catalogue/provenance.json"].Data = []byte(data)
	files[name] = &fstest.MapFile{Data: []byte(`{"purpose":"Synthetic editable canvas, not delivered artwork"}`)}
	commitFixture(t, files)
}

func TestPackageRejectsEscapingSymlink(t *testing.T) {
	files, options := distributionFixture(t, content.VerifyRelease)
	directory := t.TempDir()
	writeFixture(t, directory, files)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(directory, "content/fonts/OFL.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(directory, "content/fonts/OFL.txt")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	_, err = New(t.Context(), root.FS(), options)

	if err == nil {
		t.Fatal("out-of-root symlink followed")
	}
}

func archiveBytes(t *testing.T, bundle *Bundle) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := bundle.Write(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func unpackArchive(t *testing.T, data []byte) map[string]entry {
	t.Helper()
	zipper, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := zipper.Close(); err != nil {
			t.Error(err)
		}
	}()
	archive := tar.NewReader(zipper)
	files := make(map[string]entry)
	for {
		header, readErr := archive.Next()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			t.Fatal(readErr)
		}
		_, name, ok := strings.Cut(header.Name, "/")
		if !ok || !fs.ValidPath(name) || header.Typeflag != tar.TypeReg || header.Uid != 0 || header.Gid != 0 || header.ModTime.Unix() != 0 {
			t.Fatalf("unsafe or nondeterministic tar header %+v", header)
		}
		if _, duplicate := files[name]; duplicate {
			t.Fatalf("duplicate archive entry %s", name)
		}
		contentBytes, readErr := io.ReadAll(archive)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if header.Mode != 0644 && header.Mode != 0755 {
			t.Fatalf("unexpected permission bits %o", header.Mode)
		}
		files[name] = entry{data: contentBytes, mode: fs.FileMode(header.Mode)}
	}
	return files
}

func distributionFixture(t *testing.T, mode content.VerifyMode) (fstest.MapFS, Options) {
	t.Helper()
	files := fstest.MapFS{}
	root := os.DirFS("..")
	for _, directory := range []string{"content/data/levels", "content/data/bosses", "content/catalogue/en"} {
		if err := fs.WalkDir(root, directory, func(name string, item fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if item.IsDir() {
				return nil
			}
			data, err := fs.ReadFile(root, name)
			if err != nil {
				return err
			}
			files[name] = &fstest.MapFile{Data: data}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"README.md", "docs/release.md", "docs/steam.md", "packaging/steam/app_build.vdf.in", "packaging/steam/depot_build.vdf.in", "packaging/licenses/product.txt"} {
		data, err := fs.ReadFile(root, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	visuals := []content.VisualRecord{
		{ID: "ART-FIXTURE", Kind: "prop", Direction: "Synthetic test pixels, not delivered art.", Bindings: []string{}, Status: content.AssetProxy, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"}},
		{ID: "ART-REFERENCE", Kind: "prop", Direction: "Synthetic reference, never shipped.", Bindings: []string{}, Status: content.AssetReferenceOnly, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"}},
		{ID: "ART-REJECTED", Kind: "prop", Direction: "Synthetic rejected candidate, never shipped.", Bindings: []string{}, Status: content.AssetRejected, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"}},
	}
	if mode == content.VerifyDevelopmentProxy {
		visuals = append(visuals, content.VisualRecord{ID: "ART-PROXY", Kind: "prop", Direction: "Synthetic code proxy.", Bindings: []string{}, Status: content.AssetProxy, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"}})
	}
	putFixtureJSON(t, files, "content/catalogue/visuals.json", map[string]any{"schema_version": 1, "records": visuals})
	putFixtureJSON(t, files, "content/catalogue/audio.json", map[string]any{"schema_version": 1, "records": []content.ManifestRecord{{ID: "SFX-FIXTURE", Kind: "effect", Bindings: []string{}, Format: "PCM WAV", Status: content.AssetProxy, Audio: &content.AudioRequirement{EventOwner: "fixture", Direction: "Synthetic codec fixture, not delivered audio", Variations: 1, SourceFormat: "PCM WAV", RuntimeFormat: "PCM WAV", Channels: "mono", SampleRate: 48000, TargetLoudness: "fixture", Transition: "fixture", Tail: "fixture"}}}})
	putFixtureJSON(t, files, "content/catalogue/fonts.json", map[string]any{"schema_version": 1, "records": []content.ManifestRecord{{ID: "FONT-FIXTURE", Kind: "font", Bindings: []string{}, Format: "sfnt", Status: content.AssetProxy, Font: &content.FontRequirement{Family: "Synthetic test face, not Noto Sans", Weight: "Regular", Glyphs: "fixture", SizesPX: []int{24}, IntendedLicense: "fixture", LicenseObligation: "fixture"}}}})
	putFixtureJSON(t, files, "content/catalogue/provenance.json", map[string]any{"schema_version": 1, "review_policy": "Synthetic codec fixtures, not production rights", "deliveries": []any{}, "sources": []any{}, "components": []any{}})
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	var components []map[string]any
	for _, component := range manifest.Components {
		rights := fixtureRights()
		rights["id"], rights["kind"], rights["name"] = component.ID, component.Kind, component.Name
		components = append(components, rights)
	}
	visualRights, fontRights, soundRights := fixtureRights(), fixtureRights(), fixtureRights()
	visualRights["asset_id"], visualRights["status"], visualRights["final"] = "ART-FIXTURE", "accepted", true
	visualRights["model"], visualRights["prompt"] = "synthetic-test-model", "Synthetic codec pixels, not delivered artwork."
	fontRights["asset_id"], fontRights["status"], fontRights["final"] = "FONT-FIXTURE", "accepted", true
	fontRights["notices"] = []string{"content/fonts/OFL.txt"}
	soundRights["asset_id"], soundRights["status"], soundRights["final"] = "SFX-FIXTURE", "accepted", true
	putFixtureJSON(t, files, "content/catalogue/provenance.json", map[string]any{
		"schema_version": 1, "review_policy": "Synthetic codec fixtures, not production rights", "sources": []any{visualRights, fontRights, soundRights}, "components": components,
		"deliveries": []any{
			map[string]any{"asset_id": "ART-FIXTURE", "source_path": "content/runtime/accepted.png", "export_path": "content/runtime/accepted.png", "additional_exports": []string{}, "visual_handoff": []content.VisualHandoff{{LogicalWidth: 2, LogicalHeight: 2, Pivot: "fixture", Sockets: []content.HandoffSocket{}}}, "inspection": []content.VisualInspection{{Result: content.InspectionPass, InspectedBy: "synthetic fixture", Notes: "Test data, not actual visual approval"}}},
			map[string]any{"asset_id": "FONT-FIXTURE", "source_path": "content/fonts/fixture.ttf", "export_path": "content/fonts/fixture.ttf", "additional_exports": []string{"content/fonts/OFL.txt"}},
			map[string]any{"asset_id": "SFX-FIXTURE", "source_path": "content/fixture/master.wav", "export_path": "content/runtime/cue.wav", "additional_exports": []string{}},
		},
	})
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 100, A: 128})
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	files["content/runtime/accepted.png"] = &fstest.MapFile{Data: encoded.Bytes()}
	files["content/runtime/cue.wav"] = &fstest.MapFile{Data: syntheticWAV(16)}
	files["content/fixture/master.wav"] = &fstest.MapFile{Data: syntheticWAV(24)}
	files["content/fonts/fixture.ttf"] = &fstest.MapFile{Data: syntheticFont()}
	files["content/fonts/OFL.txt"] = &fstest.MapFile{Data: []byte("Synthetic licence inclusion fixture; not the real Noto OFL notice.")}
	files["licenses/fixture.txt"] = &fstest.MapFile{Data: []byte("Synthetic dependency notice, not production rights.")}
	files["content/fixture/evidence.txt"] = &fstest.MapFile{Data: []byte("Synthetic handoff evidence, not delivered media.")}
	for _, name := range []string{"content/candidates/reference.png", "content/candidates/rejected.png", "content/candidates/proxy.png", "content/runtime/unregistered.png", "content/candidates/source.xcf"} {
		files[name] = &fstest.MapFile{Data: []byte("Unapproved fixture; must not ship.")}
	}
	commitFixture(t, files)
	return files, Options{Mode: mode, Executable: syntheticELF(), Notices: map[string][]byte{"licenses/dependency.txt": []byte("Synthetic build licence, not production evidence.")}}
}

func fixtureRights() map[string]any {
	return map[string]any{"authorship": "fixture", "source_material": "fixture", "license": "fixture", "permission": "fixture", "performer_consent": "Not applicable: no performer", "attribution": "fixture", "evidence": []string{"content/fixture/evidence.txt"}, "notices": []string{"licenses/fixture.txt"}, "review": "Synthetic fixture, not rights approval", "review_status": "reviewed"}
}

func putFixtureJSON(t *testing.T, files fstest.MapFS, name string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files[name] = &fstest.MapFile{Data: data}
}

func commitFixture(t *testing.T, files fstest.MapFS) {
	t.Helper()
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	data, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"] = &fstest.MapFile{Data: data, Mode: 0444}
}

func TestReleaseRejectsProxyAudioAndFont(t *testing.T) {
	for _, id := range []string{"SFX-FIXTURE", "FONT-FIXTURE"} {
		t.Run(id, func(t *testing.T) {
			files, options := distributionFixture(t, content.VerifyRelease)
			var rights map[string]json.RawMessage
			if err := json.Unmarshal(files["content/catalogue/provenance.json"].Data, &rights); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"sources", "deliveries"} {
				var records []map[string]any
				if err := json.Unmarshal(rights[field], &records); err != nil {
					t.Fatal(err)
				}
				kept := make([]map[string]any, 0, len(records))
				for _, record := range records {
					if record["asset_id"] != id {
						kept = append(kept, record)
					}
				}
				data, err := json.Marshal(kept)
				if err != nil {
					t.Fatal(err)
				}
				rights[field] = data
			}
			putFixtureJSON(t, files, "content/catalogue/provenance.json", rights)
			commitFixture(t, files)
			before := bytes.Clone(files["content/manifest.json"].Data)

			_, err := New(t.Context(), files, options)

			if err == nil || !bytes.Equal(before, files["content/manifest.json"].Data) {
				t.Fatal("release accepted undelivered sound/font or rewrote its manifest")
			}
		})
	}
}

func syntheticWAV(bits uint16) []byte {
	bytesPerSample := int(bits / 8)
	data := make([]byte, 44+bytesPerSample+bytesPerSample%2)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 1)
	binary.LittleEndian.PutUint32(data[24:28], 48000)
	binary.LittleEndian.PutUint32(data[28:32], 48000*uint32(bytesPerSample))
	binary.LittleEndian.PutUint16(data[32:34], uint16(bytesPerSample))
	binary.LittleEndian.PutUint16(data[34:36], bits)
	copy(data[36:40], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(bytesPerSample))
	return data
}

func syntheticELF() []byte {
	data := make([]byte, 64)
	copy(data, "\x7fELF\x02\x01\x01")
	binary.LittleEndian.PutUint16(data[16:18], 2)
	binary.LittleEndian.PutUint16(data[18:20], 62)
	binary.LittleEndian.PutUint32(data[20:24], 1)
	binary.LittleEndian.PutUint16(data[52:54], 64)
	return data
}

func syntheticFont() []byte {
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
	}{
		{tag: "cmap", data: cmap}, {tag: "glyf", data: []byte{0}}, {tag: "head", data: head}, {tag: "hhea", data: hhea},
		{tag: "hmtx", data: make([]byte, 4)}, {tag: "loca", data: make([]byte, 4)}, {tag: "maxp", data: maxp}, {tag: "name", data: name},
	}
	data := make([]byte, 12+16*len(tables))
	binary.BigEndian.PutUint32(data[:4], 0x00010000)
	binary.BigEndian.PutUint16(data[4:6], uint16(len(tables)))
	for i, table := range tables {
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		entry := data[12+i*16 : 28+i*16]
		copy(entry, table.tag)
		binary.BigEndian.PutUint32(entry[8:12], uint32(len(data)))
		binary.BigEndian.PutUint32(entry[12:16], uint32(len(table.data)))
		data = append(data, table.data...)
	}
	return data
}
