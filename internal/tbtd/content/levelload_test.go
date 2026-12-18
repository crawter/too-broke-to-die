// Copyright (C) 2026 crawter
// All rights reserved.

package content_test

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
)

var (
	_ fs.ReadDirFS = faultLevelFS{}
	_ fs.File      = faultLevelFile{}
)

func TestLoadLevelsDiscoversDocuments(t *testing.T) {
	filesystem := copyLevelFS(t)
	filesystem["content/data/levels/notes.txt"] = &fstest.MapFile{Data: []byte("not content")}
	filesystem["content/data/levels/archive/ignored.json"] = &fstest.MapFile{Data: []byte("not a direct child")}
	before := string(filesystem["content/data/levels/lantern-quay.json"].Data)

	set, err := content.LoadLevels(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}

	var ids []content.LocationID
	for _, document := range set.Levels {
		ids = append(ids, document.Level.ID)
	}
	want := []content.LocationID{"lantern-quay", "brass-stairs", "tally-loft", "pier-nine", "closing-seal"}
	if !reflect.DeepEqual(ids, want) || len(set.Bosses) != 2 || set.Bosses[0].ID != "b-interlock" || set.Bosses[1].ID != "b-rook" {
		t.Fatalf("unexpected discovered inventory: levels %v, bosses %v", ids, set.Bosses)
	}
	if set.ContentVersion != "the-last-receipt-1" || string(filesystem["content/data/levels/lantern-quay.json"].Data) != before {
		t.Fatal("incorrect content version or input mutated")
	}
}

func TestLoadLevelsStrictJSON(t *testing.T) {
	const levelPath = "content/data/levels/lantern-quay.json"
	const bossPath = "content/data/bosses/b-rook.json"
	cases := []struct {
		name   string
		path   string
		change func(string) string
	}{
		{name: "duplicate root", path: levelPath, change: func(s string) string {
			return strings.Replace(s, "\"schema_version\":1", "\"schema_version\":1,\"schema_version\":1", 1)
		}},
		{name: "duplicate nested", path: levelPath, change: func(s string) string { return strings.Replace(s, "\"x\":0", "\"x\":0,\"x\":0", 1) }},
		{name: "unknown nested field", path: levelPath, change: func(s string) string { return strings.Replace(s, "\"x\":0", "\"x\":0,\"depth\":1", 1) }},
		{name: "wrong field case", path: levelPath, change: func(s string) string { return strings.Replace(s, "\"schema_version\"", "\"Schema_Version\"", 1) }},
		{name: "unpaired high surrogate", path: levelPath, change: func(s string) string { return strings.Replace(s, "TXT-FIXTURE-NAME", `TXT-\ud800`, 1) }},
		{name: "unpaired low surrogate", path: levelPath, change: func(s string) string { return strings.Replace(s, "TXT-FIXTURE-NAME", `TXT-\udc00`, 1) }},
		{name: "malformed escape", path: levelPath, change: func(s string) string { return strings.Replace(s, "TXT-FIXTURE-NAME", `TXT-\uZZZZ`, 1) }},
		{name: "invalid utf8", path: levelPath, change: func(s string) string { return strings.Replace(s, "TXT-FIXTURE-NAME", "TXT-\xff", 1) }},
		{name: "trailing value", path: levelPath, change: func(s string) string { return s + " {}" }},
		{name: "trailing garbage", path: levelPath, change: func(s string) string { return s + " garbage" }},
		{name: "truncated", path: levelPath, change: func(s string) string { return s[:len(s)/2] }},
		{name: "null collection", path: levelPath, change: func(s string) string { return strings.Replace(s, "\"solids\":[]", "\"solids\":null", 1) }},
		{name: "missing required field", path: levelPath, change: func(s string) string { return strings.Replace(s, "\"schema_version\":1,", "", 1) }},
		{name: "wrong scalar type", path: levelPath, change: func(s string) string { return strings.Replace(s, "\"order\":1", "\"order\":true", 1) }},
		{name: "filename identity mismatch", path: levelPath, change: func(s string) string {
			return strings.Replace(s, "\"id\":\"lantern-quay\"", "\"id\":\"brass-stairs\"", 1)
		}},
		{name: "boss filename mismatch", path: bossPath, change: func(s string) string { return strings.Replace(s, "\"id\":\"b-rook\"", "\"id\":\"b-interlock\"", 1) }},
		{name: "short thresholds", path: bossPath, change: func(s string) string { return strings.Replace(s, "[80,40]", "[80]", 1) }},
		{name: "extra threshold", path: bossPath, change: func(s string) string { return strings.Replace(s, "[80,40]", "[80,40,10]", 1) }},
		{name: "empty phases", path: bossPath, change: func(s string) string { return s[:strings.Index(s, `"phases":`)] + `"phases":[]}` }},
		{name: "extra phase", path: bossPath, change: func(s string) string {
			return strings.Replace(s, `"required_relays":["gate-relay"]}]`, `"required_relays":["gate-relay"]},{"attacks":["hook"],"order":"repeat","required_relays":[]}]`, 1)
		}},
		{name: "unknown pointer field", path: levelPath, change: func(s string) string {
			return strings.Replace(s, `"goal":"TXT-FIXTURE-GOAL"`, `"goal":"TXT-FIXTURE-GOAL","ending":{"unexpected":true}`, 1)
		}},
		{name: "unknown hazard field", path: "content/data/levels/brass-stairs.json", change: func(s string) string {
			return strings.Replace(s, `"WarningMS":700`, `"WarningMS":700,"unexpected":true`, 1)
		}},
		{name: "unknown boss field", path: bossPath, change: func(s string) string { return strings.Replace(s, `"health":120`, `"health":120,"armor":20`, 1) }},
		{name: "unknown relay action field", path: bossPath, change: func(s string) string { return strings.Replace(s, `"health":20`, `"health":20,"enabled":true`, 1) }},
		{name: "oversized document", path: levelPath, change: func(string) string { return strings.Repeat(" ", (8<<20)+1) }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			filesystem := copyLevelFS(t)
			original := string(filesystem[test.path].Data)
			changed := test.change(original)
			if changed == original {
				t.Fatal("mutation did not change fixture")
			}
			filesystem[test.path] = &fstest.MapFile{Data: []byte(changed)}

			_, err := content.LoadLevels(t.Context(), filesystem)

			if !content.ErrInvalid.Has(err) {
				t.Fatalf("want invalid content, got %v", err)
			}
		})
	}
}

func TestLoadLevelsOptionalPointersAndInheritedHazard(t *testing.T) {
	filesystem := contenttest.FS()

	set, err := content.LoadLevels(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}

	if set.Levels[2].Tasks[0].Timed == nil || set.Levels[3].Tasks[0].Following == nil || set.Levels[4].Level.Ending == nil {
		t.Fatal("optional authored records were not decoded")
	}
	hazard := set.Levels[1].Level.Sections[1].Geometry.Hazards[0]
	if hazard.WarningMS != 700 || hazard.ActiveMS != 500 || hazard.InactiveMS != 1500 {
		t.Fatalf("inherited hazard representation not preserved: %+v", hazard)
	}
}

func TestLoadLevelsEmptyAndInvalidBoundaries(t *testing.T) {
	cases := []struct {
		name       string
		filesystem fs.FS
		canceled   bool
		wantError  bool
	}{
		{name: "empty installation", filesystem: fstest.MapFS{}},
		{name: "nil filesystem", wantError: true},
		{name: "canceled", filesystem: fstest.MapFS{}, canceled: true, wantError: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if test.canceled {
				cancel()
			}

			set, err := content.LoadLevels(ctx, test.filesystem)

			if (err != nil) != test.wantError {
				t.Fatalf("unexpected result: %v", err)
			}
			if test.canceled && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation cause lost: %v", err)
			}
			if !test.wantError && (len(set.Levels) != 0 || len(set.Bosses) != 0) {
				t.Fatal("empty installation should stay empty")
			}
		})
	}
}

func TestLoadLevelsIOFailuresPreserveCauses(t *testing.T) {
	failure := errors.New("fixture I/O failure")
	cases := []struct {
		name       string
		filesystem faultLevelFS
	}{
		{name: "directory", filesystem: faultLevelFS{directoryErr: failure}},
		{name: "open", filesystem: faultLevelFS{openErr: failure}},
		{name: "read", filesystem: faultLevelFS{readErr: failure}},
		{name: "close", filesystem: faultLevelFS{closeErr: failure}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			filesystem := test.filesystem
			filesystem.base = contenttest.FS()

			_, err := content.LoadLevels(t.Context(), filesystem)

			if !errors.Is(err, failure) || !content.Error.Has(err) {
				t.Fatalf("I/O cause lost: %v", err)
			}
		})
	}
}

func TestLoadLevelsRejectsMalformedBossDocuments(t *testing.T) {
	for _, name := range []string{"church.json", "hospital.json", "institute.json", "ministry.json", "unexpected.json"} {
		t.Run(name, func(t *testing.T) {
			filesystem := copyLevelFS(t)
			filesystem["content/data/bosses/"+name] = &fstest.MapFile{Data: []byte("invalid format")}

			_, err := content.LoadLevels(t.Context(), filesystem)

			if !content.ErrInvalid.Has(err) {
				t.Fatalf("malformed boss document was ignored: %v", err)
			}
		})
	}
}

type faultLevelFS struct {
	base         fs.FS
	directoryErr error
	openErr      error
	readErr      error
	closeErr     error
}

func (filesystem faultLevelFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if filesystem.directoryErr != nil {
		return nil, filesystem.directoryErr
	}
	return fs.ReadDir(filesystem.base, name)
}

func (filesystem faultLevelFS) Open(name string) (fs.File, error) {
	if filesystem.openErr != nil {
		return nil, filesystem.openErr
	}
	file, err := filesystem.base.Open(name)
	if err != nil {
		return nil, err
	}
	return faultLevelFile{file: file, readErr: filesystem.readErr, closeErr: filesystem.closeErr}, nil
}

type faultLevelFile struct {
	file     fs.File
	readErr  error
	closeErr error
}

func (file faultLevelFile) Stat() (fs.FileInfo, error) { return file.file.Stat() }

func (file faultLevelFile) Read(buffer []byte) (int, error) {
	if file.readErr != nil {
		return 0, file.readErr
	}
	return file.file.Read(buffer)
}

func (file faultLevelFile) Close() error {
	return errors.Join(file.file.Close(), file.closeErr)
}

func copyLevelFS(t *testing.T) fstest.MapFS {
	t.Helper()
	result := make(fstest.MapFS)
	err := fs.WalkDir(contenttest.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, err := fs.ReadFile(contenttest.FS(), name)
		if err != nil {
			return err
		}
		result[name] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
