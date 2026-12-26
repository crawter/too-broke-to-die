// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"too-broke-to-die/internal/tbtd/audiogen"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func putInstalledJSON(t *testing.T, files fstest.MapFS, name string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files[name] = &fstest.MapFile{Data: data}
}

func canvasContent(t *testing.T) fstest.MapFS {
	t.Helper()
	// The fixture supplies its own visual register and export, so checkout art
	// is not part of any of its installed or source-omission cases.
	files := checkoutContentFiles(t, "content/audio", "content/catalogue", "content/data", "content/fonts", "internal/tbtd/content", "internal/tbtd/campaign")
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	files["content/fixture/image.png"] = &fstest.MapFile{Data: picture.Bytes()}
	files["content/fixture/canvas"] = &fstest.MapFile{Data: []byte("editable synthetic test canvas, not production media")}
	files["content/fixture/evidence"] = &fstest.MapFile{Data: []byte("synthetic rights evidence, not production approval")}
	files["licenses/fixture.txt"] = &fstest.MapFile{Data: []byte("synthetic test notice")}
	putInstalledJSON(t, files, "content/catalogue/visuals.json", struct {
		SchemaVersion int                    `json:"schema_version"`
		Records       []content.VisualRecord `json:"records"`
	}{SchemaVersion: 1, Records: []content.VisualRecord{{
		ID: "ART-FIXTURE", Kind: "prop", Direction: "Synthetic loader fixture, not final art.",
		Bindings: []string{}, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"},
	}}})
	putInstalledJSON(t, files, "content/catalogue/provenance.json", map[string]any{
		"schema_version": 1, "review_policy": "Synthetic loader fixture, not production approval.",
		"deliveries": []any{map[string]any{
			"asset_id": "ART-FIXTURE", "source_path": "content/fixture/canvas", "export_path": "content/fixture/image.png", "additional_exports": []string{},
			"visual_handoff": []content.VisualHandoff{{LogicalWidth: 1, LogicalHeight: 1, Pivot: "fixture", Sockets: []content.HandoffSocket{}}},
			"inspection":     []content.VisualInspection{{Result: content.InspectionPass, InspectedBy: "test fixture", Notes: "Synthetic inspection, not human approval."}},
		}},
		"sources": []any{map[string]any{
			"asset_id": "ART-FIXTURE", "status": content.AssetAccepted, "final": true,
			"authorship": "fixture", "source_material": "fixture", "license": "fixture", "permission": "fixture", "performer_consent": "not applicable: no performer", "attribution": "fixture",
			"evidence": []string{"content/fixture/evidence"}, "notices": []string{"licenses/fixture.txt"},
			"review": "fixture", "review_status": "reviewed", "model": "synthetic-fixture", "prompt": "Synthetic loader test, not delivered artwork.",
		}},
		"components": fixtureComponentRights(),
	})
	putInstalledJSON(t, files, "content/catalogue/audio.json", struct {
		SchemaVersion int                      `json:"schema_version"`
		Records       []content.ManifestRecord `json:"records"`
	}{SchemaVersion: 1, Records: []content.ManifestRecord{
		{ID: "SFX-REFERENCE", Kind: "effect", Bindings: []string{}, LoadGroup: "shared", Format: "PCM WAV", Status: content.AssetReferenceOnly, Audio: &content.AudioRequirement{}},
		{ID: "SFX-REJECTED", Kind: "effect", Bindings: []string{}, LoadGroup: "shared", Format: "PCM WAV", Status: content.AssetRejected, Audio: &content.AudioRequirement{}},
	}})
	return files
}

func fixtureComponentRights() []map[string]any {
	components := []struct{ id, kind, name string }{
		{"COMP-DECODERS", "decoder", "bundled decoders"},
		{"COMP-ERRS", "dependency", "errs"},
		{"COMP-GLFW", "dependency", "GLFW"},
		{"COMP-MONKIT", "dependency", "monkit"},
		{"COMP-RAYLIB", "dependency", "raylib"},
		{"COMP-RAYLIB-GO", "dependency", "raylib Go binding"},
		{"COMP-XSYS", "dependency", "golang.org/x/sys"},
	}
	rights := make([]map[string]any, 0, len(components))
	for _, component := range components {
		rights = append(rights, map[string]any{
			"id": component.id, "kind": component.kind, "name": component.name,
			"authorship": "fixture", "source_material": "fixture", "license": "fixture",
			"permission": "fixture", "performer_consent": "not applicable: no performer", "attribution": "fixture",
			"evidence": []string{"content/fixture/evidence"}, "notices": []string{"licenses/fixture.txt"},
			"review": "Synthetic test data, not component approval.", "review_status": "reviewed",
		})
	}
	return rights
}

func installedCanvasContent(t *testing.T) (fstest.MapFS, []byte) {
	t.Helper()
	files := canvasContent(t)
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	if err = content.ValidateManifest(t.Context(), files, manifest, content.VerifyDevelopmentProxy); err != nil {
		t.Fatal(err)
	}
	data, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(data)}
	delete(files, "content/fixture/canvas")
	if _, err = content.GenerateManifest(t.Context(), files); !errors.Is(err, content.ErrSourceOmitted) {
		t.Fatalf("fixture does not reach the omitted canvas boundary: %v", err)
	}
	return files, data
}

const startupCuePath = "content/audio/sfx-service-accept.wav"

func releaseCanvasContent(t *testing.T) fstest.MapFS {
	t.Helper()
	files := canvasContent(t)
	fonts, err := fs.Sub(files, "content/fonts")
	if err != nil {
		t.Fatal(err)
	}
	if err = audiogen.VerifyFonts(t.Context(), fonts); errors.Is(err, audiogen.ErrFontBundleAbsent) {
		t.Skip("pinned Noto Sans bundle absent; release startup fixture requires the prepared fonts")
	} else if err != nil {
		t.Fatal(err)
	}
	for name := range files {
		if strings.HasPrefix(name, "content/audio/") && name != "content/audio/README.md" {
			delete(files, name)
		}
	}
	return files
}

func removeFixtureFonts(files fstest.MapFS) {
	for _, name := range []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "OFL.txt", "provenance.json"} {
		delete(files, "content/fonts/"+name)
	}
}

func addStartupCue(t *testing.T, files fstest.MapFS) {
	t.Helper()
	index := slices.IndexFunc(audiogen.Recipes(), func(recipe audiogen.Recipe) bool { return recipe.ID == "sfx-service-accept" })
	if index < 0 {
		t.Fatal("acceptance cue recipe missing")
	}
	recipe := audiogen.Recipes()[index]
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
	digest := sha256.Sum256(data)
	files[startupCuePath] = &fstest.MapFile{Data: data}
	putInstalledJSON(t, files, "content/audio/provenance.json", audiogen.AudioProvenance{
		Generator: "receipt-synthesis-v1", Source: "original mathematical synthesis; no recordings", Encoder: "FFmpeg libvorbis; quality 5; 48000 Hz mono",
		Exports: []audiogen.AudioExport{{Recipe: recipe, File: "sfx-service-accept.wav", SHA256: hex.EncodeToString(digest[:]), Frames: len(decoded.Samples), SampleRate: decoded.SampleRate, Channels: decoded.Channels, Measurements: measurements}},
	})
}

func commitInstalledFixture(t *testing.T, files fstest.MapFS) []byte {
	t.Helper()
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	data, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"] = &fstest.MapFile{Data: data}
	delete(files, "content/fixture/canvas")
	return data
}

func TestDefaultInstalledStartupAcceptsMixedCueDelivery(t *testing.T) {
	files := releaseCanvasContent(t)
	addStartupCue(t, files)
	committed := commitInstalledFixture(t, files)
	config := testConfig(t)
	config.ContentDir = contentDirectory(t, files)

	program := composedProgram(t, config)
	encoded, err := content.ManifestBytes(t.Context(), program.manifest)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(committed, encoded) {
		t.Fatal("default startup changed the canonical installed inventory")
	}
}

func TestDefaultInstalledStartupRejectsPresentCueBehindCommittedProxy(t *testing.T) {
	files := releaseCanvasContent(t)
	commitInstalledFixture(t, files)
	addStartupCue(t, files)
	config := testConfig(t)
	config.ContentDir = contentDirectory(t, files)
	window := &recordingWindow{}

	program, err := testNew(t.Context(), config, window)
	if program != nil {
		if closeErr := program.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}

	if !content.ErrInvalid.Has(err) || program != nil || window.opened != 0 {
		t.Fatalf("startup ignored a delivered cue not represented by the installed manifest: %v", err)
	}
}

func TestInstalledStartupPreservesManifestAndCompatibility(t *testing.T) {
	files, committed := installedCanvasContent(t)
	config := testConfig(t)
	config.AssetMode = content.VerifyDevelopmentProxy
	config.ContentDir = contentDirectory(t, files)

	program := composedProgram(t, config)
	encoded, err := content.ManifestBytes(t.Context(), program.manifest)
	if err != nil {
		t.Fatal(err)
	}
	mixer, err := audio.NewWithMode(t.Context(), program.contentRoot.FS(), program.manifest, func() uint64 { return 1 }, "shared", config.AssetMode)
	if err != nil {
		t.Fatal(err)
	}
	if err = mixer.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	created := drainProgress(t, program, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})

	if !bytes.Equal(committed, encoded) {
		t.Fatal("installed manifest was rewritten or lost source provenance")
	}
	unchanged, err := os.ReadFile(filepath.Join(config.ContentDir, "content", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(unchanged, committed) {
		t.Fatal("startup modified committed bytes")
	}
	data, err := os.ReadFile(filepath.Join(config.DataDir, "campaigns", string(created.Campaign), "progress.a.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Compatibility persistence.Compatibility `json:"compatibility"`
	}
	if err = json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(committed)
	if envelope.Compatibility.ManifestDigest != hex.EncodeToString(digest[:]) {
		t.Fatal("installed save compatibility did not use canonical committed bytes")
	}
}

func changeInstalledManifest(t *testing.T, files fstest.MapFS, change func(*content.Manifest)) {
	t.Helper()
	var manifest content.Manifest
	if err := json.Unmarshal(files["content/manifest.json"].Data, &manifest); err != nil {
		t.Fatal(err)
	}
	change(&manifest)
	data, err := content.ManifestBytes(t.Context(), &manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"].Data = data
}

func TestInstalledStartupRejectsInvalidDelivery(t *testing.T) {
	for _, test := range []struct {
		name   string
		mode   content.VerifyMode
		change func(*testing.T, fstest.MapFS)
	}{
		{name: "missing export", mode: content.VerifyDevelopmentProxy, change: func(_ *testing.T, files fstest.MapFS) { delete(files, "content/fixture/image.png") }},
		{name: "invalid export", mode: content.VerifyDevelopmentProxy, change: func(_ *testing.T, files fstest.MapFS) {
			files["content/fixture/image.png"].Data = []byte("not an image")
		}},
		{name: "changed notice", mode: content.VerifyDevelopmentProxy, change: func(_ *testing.T, files fstest.MapFS) { files["licenses/fixture.txt"].Data = []byte("changed") }},
		{name: "missing rights evidence", mode: content.VerifyDevelopmentProxy, change: func(_ *testing.T, files fstest.MapFS) { delete(files, "content/fixture/evidence") }},
		{name: "malformed source digest", mode: content.VerifyDevelopmentProxy, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			changeInstalledManifest(t, files, func(manifest *content.Manifest) {
				for i := range manifest.Records {
					if manifest.Records[i].ID == "ART-FIXTURE" {
						manifest.Records[i].SourceFile.SHA256 = "not-a-digest"
					}
				}
			})
		}},
		{name: "invalid header", mode: content.VerifyDevelopmentProxy, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			changeInstalledManifest(t, files, func(manifest *content.Manifest) { manifest.SchemaVersion = 0 })
		}},
		{name: "unsafe provenance", mode: content.VerifyDevelopmentProxy, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			changeInstalledManifest(t, files, func(manifest *content.Manifest) {
				for i := range manifest.Records {
					if manifest.Records[i].ID == "ART-FIXTURE" {
						manifest.Records[i].SourcePath = "../canvas"
					}
				}
			})
		}},
		{name: "noncanonical committed bytes", mode: content.VerifyDevelopmentProxy, change: func(_ *testing.T, files fstest.MapFS) {
			files["content/manifest.json"].Data = append(files["content/manifest.json"].Data, '\n')
		}},
		{name: "missing committed manifest", mode: content.VerifyDevelopmentProxy, change: func(_ *testing.T, files fstest.MapFS) { delete(files, "content/manifest.json") }},
		{name: "release refuses proxies", mode: content.VerifyRelease, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			changeInstalledManifest(t, files, func(manifest *content.Manifest) {
				for i, record := range manifest.Records {
					if record.ID == "FONT-NOTO-BOLD" {
						manifest.Records[i] = content.ManifestRecord{
							ID: record.ID, Kind: record.Kind, Format: record.Format, Bindings: record.Bindings,
							LoadGroup: record.LoadGroup, Font: record.Font, Status: content.AssetProxy,
						}
					}
				}
			})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, _ := installedCanvasContent(t)
			if test.change != nil {
				test.change(t, files)
			}
			config := testConfig(t)
			config.AssetMode, config.ContentDir = test.mode, contentDirectory(t, files)
			window := &recordingWindow{}

			program, err := testNew(t.Context(), config, window)
			if program != nil {
				if closeErr := program.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			}

			if err == nil || program != nil || window.opened != 0 {
				t.Fatalf("invalid installed delivery reached the window: %v", err)
			}
		})
	}
}

func TestStartupDoesNotFallbackForOtherGenerationErrors(t *testing.T) {
	for _, test := range []struct {
		name    string
		missing bool
	}{
		{name: "malformed register"},
		{name: "missing register", missing: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, _ := installedCanvasContent(t)
			if test.missing {
				delete(files, "content/catalogue/audio.json")
			} else {
				files["content/catalogue/audio.json"].Data = []byte(`{"schema_version":1,"records":false}`)
			}
			config := testConfig(t)
			config.AssetMode, config.ContentDir = content.VerifyDevelopmentProxy, contentDirectory(t, files)
			window := &recordingWindow{}
			if _, err := content.LoadInstalledManifest(t.Context(), files, files["content/manifest.json"].Data, config.AssetMode); err != nil {
				t.Fatal(err)
			}

			program, err := testNew(t.Context(), config, window)

			if err == nil || program != nil || window.opened != 0 {
				t.Fatalf("non-canvas generation failure was hidden by valid committed bytes: %v", err)
			}
			if test.missing && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("filesystem generation cause lost: %v", err)
			}
			if !test.missing && !content.ErrInvalid.Has(err) {
				t.Fatalf("invalid-content generation cause lost: %v", err)
			}
		})
	}
}

func TestDesktopInputConstructionWithoutNativeWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	program := recoveryProgram(t)
	values := settings.Defaults(t.Context())
	sampler, err := input.NewNative(t.Context(), values, nativeThreadID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sampler.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	ui, err := render.NewLevelInterface(t.Context(), program.texts, program.definitions, sampler, values)
	if err != nil {
		t.Fatal(err)
	}
	program.sampler, program.ui = sampler, ui
	device := &queuedFrames{program: program, packets: []nativePacket{
		{}, {buttons: map[input.Control]bool{{Device: settings.Keyboard, Name: "Enter"}: true}}, {}, {close: true},
	}}

	err = program.runFramesWith(t.Context(), device)
	if err != nil {
		t.Fatal(err)
	}

	if len(device.screens) != 3 || !slices.ContainsFunc(device.screens[2].Items, func(item render.Item) bool { return item.Action == "continue" }) {
		t.Fatal("native attachment unavailable: polling did not reach desktop navigation")
	}
}

// init owns the native probe's initial OS thread. No native handles or media
// are acquired in the parent test process.
func init() {
	if os.Getenv("TBTD_INSTALLED_STARTUP_PROBE") != "1" {
		return
	}
	runtime.LockOSThread()
	err := probeInstalledStartup(context.Background(), os.Getenv("TBTD_INSTALLED_CONTENT"), os.Getenv("TBTD_INSTALLED_PROFILE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func probeInstalledStartup(ctx context.Context, directory, profile string) (err error) {
	config := Config{ContentDir: directory, DataDir: profile, ProductVersion: "installed-probe", Sensitive: []string{"qualification"}, Windowed: true, AssetMode: content.VerifyDevelopmentProxy, DrainBudget: 5 * time.Second}
	program, err := New(ctx, config, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, program.Close()) }()
	if program.cache == nil || program.mixer == nil || program.sampler == nil || program.renderer == nil {
		return errors.New("installed native construction is incomplete")
	}
	committed, err := fs.ReadFile(program.contentRoot.FS(), "content/manifest.json")
	if err != nil {
		return err
	}
	encoded, err := content.ManifestBytes(ctx, program.manifest)
	if err != nil {
		return err
	}
	if !bytes.Equal(committed, encoded) {
		return errors.New("native loaders changed the installed manifest")
	}
	return nil
}

func TestNativeInstalledStartup(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY absent; installed native asset/audio/input startup unexecuted")
	}
	files, _ := installedCanvasContent(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TBTD_INSTALLED_STARTUP_PROBE", "1")
	t.Setenv("TBTD_INSTALLED_CONTENT", contentDirectory(t, files))
	t.Setenv("TBTD_INSTALLED_PROFILE", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	output, err := exec.CommandContext(ctx, executable, "-test.run=^$").CombinedOutput()

	if err != nil {
		t.Fatalf("installed native startup: %v\n%s", err, output)
	}
}
