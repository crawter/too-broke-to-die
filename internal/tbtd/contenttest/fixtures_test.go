// Copyright (C) 2026 crawter
// All rights reserved.

package contenttest_test

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
)

func TestEmbeddedFamilyFixtures(t *testing.T) {
	set, err := content.LoadLevels(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}

	if len(set.Levels) != 5 || len(set.Bosses) != 2 {
		t.Fatalf("unexpected embedded inventory: %d levels, %d bosses", len(set.Levels), len(set.Bosses))
	}
	want := map[content.TaskFamily]bool{content.FamilyFreight: false, content.FamilyDeposit: false, content.FamilyPassage: false, content.FamilyWitnessedAct: false, content.FamilyClosing: false}
	for _, document := range set.Levels {
		for _, task := range document.Tasks {
			want[task.Family] = true
		}
	}
	for family, found := range want {
		if !found {
			t.Errorf("missing fixture family %s", family)
		}
	}
}

func TestCompleteFixturesAreIndependent(t *testing.T) {
	first, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	first.Levels[0].Tasks[0].Bindings[0].Object = "changed"
	delete(text, "TXT-FIXTURE-GOAL")
	second, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	freshText, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	err = second.Validate(content.Complete, freshText)
	if err != nil {
		t.Fatal(err)
	}

	if len(second.Levels) != 10 {
		t.Fatalf("want ten synthetic levels, got %d", len(second.Levels))
	}
	ordinary, closing, observations, endings := 0, 0, 0, 0
	for _, document := range second.Levels {
		for _, task := range document.Tasks {
			switch task.Kind {
			case content.TaskOrdinary:
				ordinary++
			case content.TaskClosing:
				closing++
			}
		}
		observations += len(document.Observations)
		if document.Level.Ending != nil {
			endings++
		}
	}
	if ordinary != 7 || closing != 1 || observations != 10 || endings != 1 {
		t.Fatalf("incorrect synthetic campaign: ordinary=%d closing=%d observations=%d endings=%d", ordinary, closing, observations, endings)
	}
}

func TestFixtureEnglishDocumentFormat(t *testing.T) {
	filesystem := contenttest.FS()
	seen := make(map[string]bool)
	var paths []string
	err := fs.WalkDir(filesystem, "content/catalogue/en", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr == nil && !entry.IsDir() {
			paths = append(paths, name)
		}
		return walkErr
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range paths {
		data, err := fs.ReadFile(filesystem, name)
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			SchemaVersion int                 `json:"schema_version"`
			Entries       []content.TextEntry `json:"entries"`
		}
		if err = json.Unmarshal(data, &document); err != nil {
			t.Fatal(err)
		}
		if document.SchemaVersion != 1 || len(document.Entries) == 0 {
			t.Fatalf("invalid fixture text document %s", name)
		}
		for _, entry := range document.Entries {
			if seen[entry.ID] || entry.ID != strings.ToUpper(entry.ID) || entry.Text == "" || strings.ContainsAny(entry.Text, "{}") {
				t.Errorf("invalid fixture entry %+v", entry)
			}
			seen[entry.ID] = true
			if entry.Speaker != "" && (!strings.HasPrefix(entry.Speaker, "CHR-") || entry.Speaker != strings.ToUpper(entry.Speaker)) {
				t.Errorf("invalid fixture speaker %s", entry.Speaker)
			}
		}
	}

	if !seen["TXT-LANTERN-QUAY-EVIDENCE"] || !seen["TXT-FIXTURE-GOAL"] {
		t.Fatal("shared or per-level English fixture document is missing")
	}
}
