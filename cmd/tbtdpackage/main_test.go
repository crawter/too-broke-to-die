// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/content"
)

func TestCommandModeSelectionAndReadOnlyVerification(t *testing.T) {
	cases := []struct {
		name        string
		environment string
		arguments   []string
		finalError  bool
	}{
		{name: "default fails closed", environment: "", arguments: nil, finalError: true},
		{name: "proxy environment", environment: "development-proxy", arguments: nil, finalError: false},
		{name: "explicit release overrides environment", environment: "development-proxy", arguments: []string{"--mode", "release"}, finalError: true},
		{name: "explicit proxy overrides environment", environment: "release", arguments: []string{"--mode", "development-proxy"}, finalError: false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("PACKAGE_MODE", test.environment)
			root := t.TempDir()
			for name, data := range map[string]string{
				"visuals":    `{"schema_version":1,"records":[]}`,
				"audio":      `{"schema_version":1,"records":[]}`,
				"fonts":      `{"schema_version":1,"records":[]}`,
				"provenance": `{"schema_version":1,"review_policy":"fixture","deliveries":[],"sources":[],"components":[]}`,
			} {
				fixtureWrite(t, root, "content/catalogue/"+name+".json", []byte(data))
			}
			filesystem := os.DirFS(root)
			manifest, err := content.GenerateManifest(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			committed, err := content.ManifestBytes(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			fixtureWrite(t, root, "content/manifest.json", committed)
			arguments := append([]string{"--root", root, "--output", t.TempDir()}, test.arguments...)

			err = run(t.Context(), arguments, io.Discard)

			if err == nil || errors.Is(err, content.ErrFinalMediaMissing) != test.finalError {
				t.Fatalf("mode selection: got %v, final-media failure expected=%v", err, test.finalError)
			}
			after, readErr := os.ReadFile(filepath.Join(root, "content/manifest.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if !bytes.Equal(after, committed) {
				t.Fatal("command rewrote the manifest")
			}
		})
	}
}

func TestCommandRejectsInvalidPolicyBeforeIO(t *testing.T) {
	t.Setenv("PACKAGE_MODE", "invalid")
	arguments := []string{"--root", filepath.Join(t.TempDir(), "absent")}

	err := run(t.Context(), arguments, io.Discard)

	if err == nil || !content.ErrInvalid.Has(err) {
		t.Fatalf("invalid mode was not rejected at input: %v", err)
	}
}

func TestNativeNoticeCollection(t *testing.T) {
	root := t.TempDir()
	fixtureWrite(t, root, "LICENSE", []byte("fixture licence"))
	fixtureWrite(t, root, "external/codec.h", []byte("/* Copyright codec author; permission is hereby granted. */\nint implementation_secret(void);\n/* ordinary explanation */"))

	notices, err := moduleNotices(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(notices, []byte("fixture licence")) || !bytes.Contains(notices, []byte("Copyright codec author")) || bytes.Contains(notices, []byte("implementation_secret")) || bytes.Contains(notices, []byte("ordinary explanation")) {
		t.Fatalf("notice extraction leaked code or lost legal text: %s", notices)
	}
}

func TestNoticeCollectionFailsWithoutLicence(t *testing.T) {
	root := t.TempDir()
	fixtureWrite(t, root, "implementation.go", []byte("package fixture"))

	_, err := moduleNotices(t.Context(), root)

	if err == nil {
		t.Fatal("dependency without notices was silently accepted")
	}
}

func TestSourcePreflightChecksSeparateCanvasReadOnly(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(fstest.MapFS)
		valid  bool
	}{
		{name: "valid separate canvas", mutate: func(fstest.MapFS) {}, valid: true},
		{name: "missing canvas", mutate: func(files fstest.MapFS) { delete(files, "content/source/visual.xcf") }, valid: false},
		{name: "altered canvas", mutate: func(files fstest.MapFS) { files["content/source/visual.xcf"].Data = []byte("Changed synthetic canvas") }, valid: false},
		{name: "missing export", mutate: func(files fstest.MapFS) { delete(files, "content/runtime/visual.png") }, valid: false},
		{name: "invalid export", mutate: func(files fstest.MapFS) { files["content/runtime/visual.png"].Data = []byte("Not PNG") }, valid: false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := commandVisualFixture(t)
			committed := bytes.Clone(files["content/manifest.json"].Data)
			test.mutate(files)

			err := verifySource(t.Context(), files, content.VerifyRelease)

			if (err == nil) != test.valid {
				t.Errorf("pre-build source verification: %v; valid=%v", err, test.valid)
			}
			if !bytes.Equal(committed, files["content/manifest.json"].Data) {
				t.Error("pre-build verification rewrote the manifest")
			}
		})
	}
}

// commandVisualFixture supplies synthetic codec and rights data, not accepted
// production artwork. No checked-out manifest or generated media is used.
func commandVisualFixture(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	putCommandJSON(t, files, "content/catalogue/visuals.json", map[string]any{
		"schema_version": 1,
		"records":        []content.VisualRecord{{ID: "ART-FIXTURE", Kind: "prop", Direction: "Synthetic codec fixture, not delivered artwork.", Bindings: []string{}, Status: content.AssetProxy, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"}}},
	})
	for _, register := range []string{"audio", "fonts"} {
		putCommandJSON(t, files, "content/catalogue/"+register+".json", map[string]any{"schema_version": 1, "records": []any{}})
	}
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 100, A: 128})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	files["content/runtime/visual.png"] = &fstest.MapFile{Data: encoded.Bytes()}
	files["content/source/visual.xcf"] = &fstest.MapFile{Data: []byte("Synthetic editable canvas, not production artwork")}
	files["content/fixture/evidence.txt"] = &fstest.MapFile{Data: []byte("Synthetic rights fixture, not actual approval")}
	files["licenses/fixture.txt"] = &fstest.MapFile{Data: []byte("Synthetic licence inclusion fixture, not production rights")}
	rights := func() map[string]any {
		return map[string]any{"authorship": "fixture", "source_material": "fixture", "license": "fixture", "permission": "fixture", "performer_consent": "Not applicable: no performer", "attribution": "fixture", "evidence": []string{"content/fixture/evidence.txt"}, "notices": []string{"licenses/fixture.txt"}, "review": "Synthetic fixture, not rights approval", "review_status": "reviewed"}
	}
	visualRights := rights()
	visualRights["asset_id"], visualRights["status"], visualRights["final"] = "ART-FIXTURE", "accepted", true
	visualRights["model"], visualRights["prompt"] = "synthetic-test-model", "Synthetic pixels, not delivered artwork."
	provenance := map[string]any{
		"schema_version": 1, "review_policy": "Synthetic fixture, not production approval", "sources": []any{visualRights}, "components": []any{},
		"deliveries": []any{map[string]any{
			"asset_id": "ART-FIXTURE", "source_path": "content/source/visual.xcf", "export_path": "content/runtime/visual.png", "additional_exports": []string{},
			"visual_handoff": []content.VisualHandoff{{LogicalWidth: 2, LogicalHeight: 2, Pivot: "fixture", Sockets: []content.HandoffSocket{}}},
			"inspection":     []content.VisualInspection{{Result: content.InspectionPass, InspectedBy: "synthetic fixture", Notes: "Test data, not actual visual approval"}},
		}},
	}
	putCommandJSON(t, files, "content/catalogue/provenance.json", provenance)
	manifest, err := content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	components := make([]map[string]any, 0, len(manifest.Components))
	for _, component := range manifest.Components {
		entry := rights()
		entry["id"], entry["kind"], entry["name"] = component.ID, component.Kind, component.Name
		components = append(components, entry)
	}
	provenance["components"] = components
	putCommandJSON(t, files, "content/catalogue/provenance.json", provenance)
	manifest, err = content.GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["content/manifest.json"] = &fstest.MapFile{Data: committed}
	return files
}

func putCommandJSON(t *testing.T, files fstest.MapFS, name string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files[name] = &fstest.MapFile{Data: data}
}

func fixtureWrite(t *testing.T, root, name string, data []byte) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, data, 0644); err != nil {
		t.Fatal(err)
	}
}
