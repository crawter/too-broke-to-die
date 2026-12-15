// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"
)

// englishFixture uses the same repository-root layout as authored content and
// contenttest, without depending on another fixture package or player dialogue.
func englishFixture() fstest.MapFS {
	return fstest.MapFS{
		"content/catalogue/en/common.json": &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[
			{"id":"TXT-FIXTURE-SHARED","text":"Shared interface"},
			{"id":"TXT-FIXTURE-FORM","text":"For {name}: {value} / {name}"}
		]}`)},

		"content/catalogue/en/levels/vault.json": &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[
			{"id":"TXT-VAULT-DOCUMENT","text":"Equipment reading","ref":"vault"},
			{"id":"DLG-VAULT-READER","text":"Check the reading.","ref":"vault","speaker":"CHR-CLERK"},
			{"id":"TXT-VAULT-EVIDENCE","text":"Test evidence","ref":"vault"},
			{"id":"CAP-VAULT-PERCEPTION","text":"Sol hears a test sound.","ref":"vault","speaker":"CHR-SOL"}
		]}`)},
	}
}

func loadEnglishFixture(t *testing.T) *Text {
	t.Helper()
	catalogue, err := LoadEnglish(t.Context(), englishFixture())
	if err != nil {
		t.Fatal(err)
	}
	return catalogue
}

func shippedEnglish(t *testing.T) *Text {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	catalogue, err := LoadEnglish(t.Context(), os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	return catalogue
}

func TestEnglishDiscoveryAndLookup(t *testing.T) {
	files := englishFixture()
	files["content/catalogue/en/z-last.json"] = &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[{"id":"TXT-VAULT-SHARED","text":"Shared reference","ref":"vault"}]}`)}
	files["content/catalogue/en/levels/brass-stairs.json"] = &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[{"id":"TXT-BRASS-STAIRS-NAME","text":"Stairs","ref":"brass-stairs"}]}`)}

	catalogue, err := LoadEnglish(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	entry, ok := catalogue.Entry("DLG-VAULT-READER")
	if !ok || entry.Speaker != "CHR-CLERK" || entry.Reference != "vault" || entry.Text != "Check the reading." {
		t.Errorf("dialogue binding: %+v, %v", entry, ok)
	}
	entry.Text = "Mutated copy"
	if original, _ := catalogue.Entry("DLG-VAULT-READER"); original.Text != "Check the reading." {
		t.Error("Entry aliases catalogue")
	}
	if _, found := catalogue.Entry("TXT-BRASS-STAIRS-NAME"); !found {
		t.Error("per-level discovery omitted a file")
	}
	if _, found := catalogue.Entry("TXT-ABSENT"); found {
		t.Error("missing entry exists")
	}
	entries := catalogue.ForReference(t.Context(), "vault")
	var ids []string
	for _, item := range entries {
		ids = append(ids, item.ID)
	}
	want := []string{"TXT-VAULT-SHARED", "TXT-VAULT-DOCUMENT", "DLG-VAULT-READER", "TXT-VAULT-EVIDENCE", "CAP-VAULT-PERCEPTION"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("source order: got %v, want %v", ids, want)
	}
	entries[0].Text = "Mutated slice"
	if catalogue.ForReference(t.Context(), "vault")[0].Text != "Shared reference" {
		t.Error("ForReference aliases catalogue")
	}
	if got := catalogue.ForReference(t.Context(), "absent"); len(got) != 0 {
		t.Errorf("unexpected reference results: %v", got)
	}
}

func TestEnglishRender(t *testing.T) {
	catalogue := loadEnglishFixture(t)
	cases := []struct {
		name    string
		id      string
		values  map[string]string
		want    string
		missing bool
		invalid bool
	}{
		{name: "complete repeated fields", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "Sol", "value": "25"}, want: "For Sol: 25 / Sol"},
		{name: "literal", id: "TXT-FIXTURE-SHARED", want: "Shared interface"},
		{name: "missing all fields", id: "TXT-FIXTURE-FORM", invalid: true},
		{name: "missing field", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "Sol"}, invalid: true},
		{name: "extra field", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "Sol", "value": "25", "extra": "x"}, invalid: true},
		{name: "wrong field", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "Sol", "wrong": "25"}, invalid: true},
		{name: "empty field", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "", "value": "25"}, invalid: true},
		{name: "whitespace field", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": " \t", "value": "25"}, invalid: true},
		{name: "unresolved field", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "{name}", "value": "25"}, invalid: true},
		{name: "unmatched brace value", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": "Sol}", "value": "25"}, invalid: true},
		{name: "invalid utf8 value", id: "TXT-FIXTURE-FORM", values: map[string]string{"name": string([]byte{0xff}), "value": "25"}, invalid: true},
		{name: "unexpected literal field", id: "TXT-FIXTURE-SHARED", values: map[string]string{"name": "Sol"}, invalid: true},
		{name: "missing entry", id: "TXT-ABSENT", missing: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := catalogue.Render(t.Context(), test.id, test.values)
			if test.invalid || test.missing {
				if err == nil || !ErrInvalid.Has(err) {
					t.Fatalf("expected invalid render: %q, %v", got, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}

			if test.missing && !errors.Is(err, ErrMissingReference) {
				t.Errorf("lost missing-reference cause: %v", err)
			}
			if got != test.want {
				t.Errorf("render = %q, want %q", got, test.want)
			}
		})
	}
}

func TestEnglishStrictDocuments(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "unknown document field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"A"}],"unknown":1}`},
		{name: "unknown entry field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"A","unknown":1}]}`},
		{name: "duplicate document key", data: `{"schema_version":1,"schema_version":1,"entries":[{"id":"TXT-A","text":"A"}]}`},
		{name: "duplicate entry key", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"A","text":"B"}]}`},
		{name: "duplicate identities", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"A"},{"id":"TXT-A","text":"B"}]}`},
		{name: "wrong version", data: `{"schema_version":2,"entries":[{"id":"TXT-A","text":"A"}]}`},
		{name: "missing version", data: `{"entries":[{"id":"TXT-A","text":"A"}]}`},
		{name: "empty entries", data: `{"schema_version":1,"entries":[]}`},
		{name: "null entries", data: `{"schema_version":1,"entries":null}`},
		{name: "missing entries", data: `{"schema_version":1}`},
		{name: "null entry", data: `{"schema_version":1,"entries":[null]}`},
		{name: "null document", data: `null`},
		{name: "wrong type", data: `{"schema_version":"1","entries":[]}`},
		{name: "trailing data", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"A"}]} {}`},
		{name: "malformed json", data: `{"schema_version":1,`},
		{name: "surrogate", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"\ud800"}]}`},
		{name: "invalid utf8", data: "{\"schema_version\":1,\"entries\":[{\"id\":\"TXT-A\",\"text\":\"\xff\"}]}"},
		{name: "lowercase identity", data: `{"schema_version":1,"entries":[{"id":"txt-name","text":"A"}]}`},
		{name: "mixed identity", data: `{"schema_version":1,"entries":[{"id":"TXT-Name","text":"A"}]}`},
		{name: "unknown prefix", data: `{"schema_version":1,"entries":[{"id":"BAD-NAME","text":"A"}]}`},
		{name: "empty text", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":" "}]}`},
		{name: "missing text", data: `{"schema_version":1,"entries":[{"id":"TXT-A"}]}`},
		{name: "lowercase speaker", data: `{"schema_version":1,"entries":[{"id":"DLG-A","text":"A","speaker":"chr-sol"}]}`},
		{name: "wrong speaker namespace", data: `{"schema_version":1,"entries":[{"id":"DLG-A","text":"A","speaker":"TXT-SOL"}]}`},
		{name: "bare speaker", data: `{"schema_version":1,"entries":[{"id":"DLG-A","text":"A","speaker":"CHR"}]}`},
		{name: "unclosed field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"{name"}]}`},
		{name: "unmatched close", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"name}"}]}`},
		{name: "nested field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"{{name}}"}]}`},
		{name: "empty field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"{}"}]}`},
		{name: "non ascii field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"{naïve}"}]}`},
		{name: "uppercase field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"{Name}"}]}`},
		{name: "numeric field", data: `{"schema_version":1,"entries":[{"id":"TXT-A","text":"{name1}"}]}`},
		{name: "changed retained fields", data: `{"schema_version":1,"entries":[{"id":"TXT-HUD-HEALTH","text":"Health: {wrong}"}]}`},
		{name: "missing retained field", data: `{"schema_version":1,"entries":[{"id":"TXT-HUD-HEALTH","text":"Health"}]}`},
		{name: "extra retained field", data: `{"schema_version":1,"entries":[{"id":"TXT-HUD-HEALTH","text":"{count} {wrong}"}]}`},
		{name: "changed refusal", data: `{"schema_version":1,"entries":[{"id":"TXT-REASON-REGEN-EVIDENCE","text":"Regenerate first."}]}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := englishFixture()
			files["content/catalogue/en/common.json"] = &fstest.MapFile{Data: []byte(test.data)}

			catalogue, err := LoadEnglish(t.Context(), files)

			if err == nil || !ErrInvalid.Has(err) || catalogue != nil {
				t.Errorf("malformed document accepted: %v, %v", catalogue, err)
			}
		})
	}
}

func TestEnglishSpeakerPresence(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		data    string
		speaker string
		invalid bool
	}{
		{name: "shared omitted", path: "content/catalogue/en/common.json", data: `{"schema_version":1,"entries":[{"id":"DLG-FIXTURE","text":"Read it."}]}`},
		{name: "shared valid", path: "content/catalogue/en/common.json", data: `{"schema_version":1,"entries":[{"id":"DLG-FIXTURE","text":"Read it.","speaker":"CHR-SOL"}]}`, speaker: "CHR-SOL"},
		{name: "shared empty", path: "content/catalogue/en/common.json", data: `{"schema_version":1,"entries":[{"id":"DLG-FIXTURE","text":"Read it.","speaker":""}]}`, invalid: true},
		{name: "level omitted", path: "content/catalogue/en/levels/vault.json", data: `{"schema_version":1,"entries":[{"id":"DLG-FIXTURE","text":"Read it.","ref":"vault"}]}`},
		{name: "level valid", path: "content/catalogue/en/levels/vault.json", data: `{"schema_version":1,"entries":[{"id":"DLG-FIXTURE","text":"Read it.","ref":"vault","speaker":"CHR-SOL"}]}`, speaker: "CHR-SOL"},
		{name: "level empty", path: "content/catalogue/en/levels/vault.json", data: `{"schema_version":1,"entries":[{"id":"DLG-FIXTURE","text":"Read it.","ref":"vault","speaker":""}]}`, invalid: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := englishFixture()
			files[test.path] = &fstest.MapFile{Data: []byte(test.data)}

			catalogue, err := LoadEnglish(t.Context(), files)
			if !test.invalid && err != nil {
				t.Fatal(err)
			}

			if test.invalid {
				if !ErrInvalid.Has(err) || catalogue != nil {
					t.Errorf("empty authored speaker accepted: %v, %v", catalogue, err)
				}
				return
			}
			entry, exists := catalogue.Entry("DLG-FIXTURE")
			if !exists || entry.Speaker != test.speaker {
				t.Errorf("speaker = %q, exists = %v; want %q", entry.Speaker, exists, test.speaker)
			}
		})
	}
}

func TestEnglishReferenceValidation(t *testing.T) {
	cases := []struct {
		name string
		path string
		data string
	}{
		{name: "unknown shared reference", path: "content/catalogue/en/extra.json", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"A","ref":"unknown-level"}]}`},
		{name: "wrong level ref", path: "content/catalogue/en/levels/vault.json", data: `{"schema_version":1,"entries":[{"id":"TXT-VAULT-NAME","text":"A","ref":"brass-stairs"}]}`},
		{name: "missing level ref", path: "content/catalogue/en/levels/vault.json", data: `{"schema_version":1,"entries":[{"id":"TXT-VAULT-NAME","text":"A"}]}`},
		{name: "unknown filename", path: "content/catalogue/en/levels/unknown-level.json", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"A","ref":"unknown-level"}]}`},
		{name: "uppercase filename", path: "content/catalogue/en/levels/VAULT.json", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"A","ref":"vault"}]}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := englishFixture()
			files[test.path] = &fstest.MapFile{Data: []byte(test.data)}

			_, err := LoadEnglish(t.Context(), files)

			if !ErrInvalid.Has(err) || !errors.Is(err, ErrMissingReference) {
				t.Errorf("invalid reference did not fail with identity: %v", err)
			}
		})
	}
}

func TestEnglishRegisteredReferencesWithoutLevelData(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "level", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"closing-seal"}]}`},
		{name: "receipt", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"t-passage-gate"}]}`},
		{name: "boss", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"b-interlock"}]}`},
		{name: "observation", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"o-vault-documents"}]}`},
		{name: "checkpoint", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"cp-vault-exit"}]}`},
		{name: "evidence", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"k17"}]}`},
		{name: "ending", data: `{"schema_version":1,"entries":[{"id":"TXT-REF","text":"Reference","ref":"ending-dispute-registered"}]}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := englishFixture()
			files["content/catalogue/en/reference.json"] = &fstest.MapFile{Data: []byte(test.data)}

			catalogue, err := LoadEnglish(t.Context(), files)
			if err != nil {
				t.Fatal(err)
			}

			if _, exists := catalogue.Entry("TXT-REF"); !exists {
				t.Error("registered reference omitted without authored level data")
			}
		})
	}
}

func TestEnglishDuplicatesAcrossFiles(t *testing.T) {
	for _, name := range []string{"content/catalogue/en/extra.json", "content/catalogue/en/levels/brass-stairs.json"} {
		t.Run(name, func(t *testing.T) {
			files := englishFixture()
			files[name] = &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[{"id":"TXT-FIXTURE-SHARED","text":"Other","ref":"brass-stairs"}]}`)}

			catalogue, err := LoadEnglish(t.Context(), files)

			if err == nil || !ErrInvalid.Has(err) || catalogue != nil {
				t.Errorf("duplicate accepted: %v, %v", catalogue, err)
			}
		})
	}
}

func TestEnglishFilesystemBoundary(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cases := []struct {
		name    string
		ctx     context.Context
		files   fs.FS
		wantErr error
	}{
		{name: "nil filesystem", ctx: t.Context()},
		{name: "missing shared documents", ctx: t.Context(), files: fstest.MapFS{}},
		{name: "cancelled", ctx: ctx, files: englishFixture(), wantErr: context.Canceled},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := LoadEnglish(test.ctx, test.files)

			if err == nil || (test.wantErr != nil && !errors.Is(err, test.wantErr)) {
				t.Errorf("boundary error: %v", err)
			}
		})
	}
}

func TestEnglishSharedOnlyAndNamedFields(t *testing.T) {
	files := fstest.MapFS{"content/catalogue/en/common.json": &fstest.MapFile{Data: []byte(`{"schema_version":1,"entries":[{"id":"TXT-FIELD","text":"{field_name}"}]}`)}}

	catalogue, err := LoadEnglish(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	got, err := catalogue.Render(t.Context(), "TXT-FIELD", map[string]string{"field_name": "Paper"})
	if err != nil {
		t.Fatal(err)
	}

	if got != "Paper" {
		t.Errorf("underscore substitution: %q", got)
	}
}

func TestShippedEnglishCoverage(t *testing.T) {
	catalogue := shippedEnglish(t)

	err := catalogue.ValidateSharedKeys(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	entry, ok := catalogue.Entry("TXT-REASON-REGEN-EVIDENCE")
	if !ok || entry.Text != "Save the proof before regenerating." {
		t.Errorf("RF-12 wording: %+v", entry)
	}
	for _, item := range catalogue.ordered {
		for _, char := range item.Text {
			if unicode.Is(unicode.Cyrillic, char) {
				t.Errorf("non-English catalogue text in %s", item.ID)
				break
			}
		}
		if strings.Contains(item.Text, "/100") && item.ID != "TXT-HUD-HEALTH" {
			t.Errorf("obsolete receipt total in %s", item.ID)
		}
	}
	for _, obsolete := range []string{"TXT-HUD-DEBT", "TXT-LED-BATCH", "TXT-EMERGENCY", "TXT-OBJECTIVE-" + "99", "TXT-OBJECTIVE-" + "100", "TXT-ENDING-" + "TABLEAU", "TXT-SET-VOICE"} {
		if _, exists := catalogue.Entry(obsolete); exists {
			t.Errorf("obsolete interface entry retained: %s", obsolete)
		}
	}
}
