// Copyright (C) 2026 crawter
// All rights reserved.

package content_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/content"
)

var _ content.TextResolver = incompleteEnglish{}

type incompleteEnglish struct {
	source content.TextResolver
	omit   content.PresentationID
}

func (resolver incompleteEnglish) Entry(id string) (content.TextEntry, bool) {
	if id == string(resolver.omit) {
		return content.TextEntry{}, false
	}
	return resolver.source.Entry(id)
}

func TestCompleteShippedCampaign(t *testing.T) {
	ctx := t.Context()

	definitions, text, err := content.LoadCompleteCampaign(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}

	set, err := definitions.LevelData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Levels) != 10 || len(set.Bosses) != 2 {
		t.Fatalf("incomplete shipped inventory: %d levels, %d bosses", len(set.Levels), len(set.Bosses))
	}
	var ordinary, closing, endings int
	for _, document := range set.Levels {
		for _, task := range document.Tasks {
			switch task.Kind {
			case content.TaskOrdinary:
				ordinary++
			case content.TaskClosing:
				closing++
			}
		}
		if document.Level.Ending != nil {
			endings++
			if document.Level.Ending.ID != "ending-dispute-registered" {
				t.Fatal("unexpected ending")
			}
		}
	}
	if ordinary != 7 || closing != 1 || endings != 1 {
		t.Fatalf("unexpected certification inventory: %d ordinary, %d closing, %d endings", ordinary, closing, endings)
	}
	if err = set.Validate(content.Complete, text); err != nil {
		t.Fatal(err)
	}
}

func TestCompleteRequiresEveryAuthoredRecord(t *testing.T) {
	definitions, text, err := content.LoadCompleteCampaign(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	original, err := definitions.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	changes := []struct {
		name   string
		change func(*content.LevelSet)
	}{
		{name: "sealed ending", change: func(set *content.LevelSet) { set.Levels[9].Level.Ending = nil }},
		{name: "unknown destination", change: func(set *content.LevelSet) { set.Levels[0].Level.Exit.NextLevel = "unknown-quay" }},
		{name: "unresolved destination anchor", change: func(set *content.LevelSet) { set.Levels[0].Level.Exit.NextAnchor = "unknown-anchor" }},
		{name: "unknown prerequisite", change: func(set *content.LevelSet) {
			set.Levels[0].Level.Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteReceipt, ID: "t-unknown"}}
		}},
	}
	for index, document := range original.Levels {
		changes = append(changes, struct {
			name   string
			change func(*content.LevelSet)
		}{name: string(document.Level.ID), change: func(set *content.LevelSet) {
			set.Levels = slices.Delete(set.Levels, index, index+1)
		}})
		for taskIndex, task := range document.Tasks {
			changes = append(changes, struct {
				name   string
				change func(*content.LevelSet)
			}{name: string(task.ID), change: func(set *content.LevelSet) {
				set.Levels[index].Tasks = slices.Delete(set.Levels[index].Tasks, taskIndex, taskIndex+1)
				set.Levels[index].Level.TaskIDs = nil
			}})
		}
		for observationIndex, observation := range document.Observations {
			changes = append(changes, struct {
				name   string
				change func(*content.LevelSet)
			}{name: string(observation.ID), change: func(set *content.LevelSet) {
				set.Levels[index].Observations = slices.Delete(set.Levels[index].Observations, observationIndex, observationIndex+1)
			}})
		}
	}
	for index, boss := range original.Bosses {
		changes = append(changes, struct {
			name   string
			change func(*content.LevelSet)
		}{name: string(boss.ID), change: func(set *content.LevelSet) { set.Bosses = slices.Delete(set.Bosses, index, index+1) }})
	}
	for _, test := range changes {
		t.Run(test.name, func(t *testing.T) {
			set, loadErr := definitions.LevelData(t.Context())
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			test.change(set)

			err := set.Validate(content.Complete, text)

			if err == nil {
				t.Fatal("incomplete or unresolved campaign accepted")
			}
		})
	}
}

func TestCompleteRequiresEnglishAndConfinedFollowing(t *testing.T) {
	definitions, text, err := content.LoadCompleteCampaign(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	set, err := definitions.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, document := range set.Levels {
		for _, scene := range document.Scenes {
			for _, unit := range scene.Units {
				t.Run(string(unit.Text), func(t *testing.T) {
					resolver := incompleteEnglish{source: text, omit: unit.Text}

					err := set.Validate(content.Complete, resolver)

					if !errors.Is(err, content.ErrMissingReference) {
						t.Fatalf("missing scene key accepted: %v", err)
					}
				})
			}
		}
		for _, task := range document.Tasks {
			if task.Family == content.FamilyPassage {
				continue
			}
			t.Run(string(task.ID), func(t *testing.T) {
				changed, loadErr := definitions.LevelData(t.Context())
				if loadErr != nil {
					t.Fatal(loadErr)
				}
				for i := range changed.Levels {
					for j := range changed.Levels[i].Tasks {
						if changed.Levels[i].Tasks[j].ID == task.ID {
							changed.Levels[i].Tasks[j].Following = &content.PassageFollowing{Actor: "unbound-actor"}
						}
					}
				}

				err := changed.Validate(content.Complete, text)

				if err == nil {
					t.Fatal("following enabled outside Passage")
				}
			})
		}
	}
}

func TestCompleteLoaderFailsClosedWithoutRepair(t *testing.T) {
	for _, test := range []struct {
		name string
		omit string
	}{
		{name: "later level", omit: "content/data/levels/vault.json"},
		{name: "boss", omit: "content/data/bosses/b-rook.json"},
		{name: "English", omit: "content/catalogue/en/levels/brass-stairs.json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := completeFiles(t)
			delete(files, test.omit)
			before := len(files)

			definitions, text, err := content.LoadCompleteCampaign(t.Context(), files)

			if err == nil || definitions != nil || text != nil || len(files) != before {
				t.Fatalf("partial load published or repaired content: %v", err)
			}
		})
	}
}

func completeFiles(t *testing.T) fstest.MapFS {
	t.Helper()
	root := os.DirFS("../../..")
	files := make(fstest.MapFS)
	for _, pattern := range []string{"content/data/levels/*.json", "content/data/bosses/*.json", "content/catalogue/en/*.json", "content/catalogue/en/levels/*.json"} {
		names, err := fs.Glob(root, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			data, readErr := fs.ReadFile(root, name)
			if readErr != nil {
				t.Fatal(readErr)
			}
			files[name] = &fstest.MapFile{Data: data}
		}
	}
	return files
}

func TestCompletePrerequisiteContracts(t *testing.T) {
	definitions, text, err := content.LoadCompleteCampaign(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []struct {
		id           string
		requirements []content.Prerequisite
	}{
		{id: "b-rook", requirements: []content.Prerequisite{
			{Kind: content.PrerequisiteReceipt, ID: "t-freight-quay"},
			{Kind: content.PrerequisiteReceipt, ID: "t-deposit-stairs"},
			{Kind: content.PrerequisiteReceipt, ID: "t-witness-loft"},
			{Kind: content.PrerequisiteReceipt, ID: "t-passage-pier"},
		}},
		{id: "t-passage-gate", requirements: []content.Prerequisite{{Kind: content.PrerequisiteBoss, ID: "b-rook"}}},
		{id: "b-interlock", requirements: []content.Prerequisite{
			{Kind: content.PrerequisiteReceipt, ID: "t-freight-quay"},
			{Kind: content.PrerequisiteReceipt, ID: "t-deposit-stairs"},
			{Kind: content.PrerequisiteReceipt, ID: "t-witness-loft"},
			{Kind: content.PrerequisiteReceipt, ID: "t-passage-pier"},
			{Kind: content.PrerequisiteReceipt, ID: "t-passage-gate"},
			{Kind: content.PrerequisiteReceipt, ID: "t-freight-pumps"},
			{Kind: content.PrerequisiteReceipt, ID: "t-witness-vault"},
			{Kind: content.PrerequisiteObservation, ID: "o-vault-documents"},
		}},
		{id: "t-closing-seal", requirements: []content.Prerequisite{
			{Kind: content.PrerequisiteBoss, ID: "b-interlock"},
			{Kind: content.PrerequisiteObservation, ID: "o-vault-declaration"},
		}},
	} {
		for _, requirement := range contract.requirements {
			t.Run(contract.id+"/"+string(requirement.ID), func(t *testing.T) {
				set, loadErr := definitions.LevelData(t.Context())
				if loadErr != nil {
					t.Fatal(loadErr)
				}
				removed := false
				remove := func(requirements []content.Prerequisite) []content.Prerequisite {
					return slices.DeleteFunc(requirements, func(candidate content.Prerequisite) bool {
						if candidate == requirement {
							removed = true
							return true
						}
						return false
					})
				}
				for i := range set.Bosses {
					if string(set.Bosses[i].ID) == contract.id {
						set.Bosses[i].Prerequisites = remove(set.Bosses[i].Prerequisites)
					}
				}
				for i := range set.Levels {
					for j := range set.Levels[i].Tasks {
						if string(set.Levels[i].Tasks[j].ID) == contract.id {
							set.Levels[i].Tasks[j].Prerequisites = remove(set.Levels[i].Tasks[j].Prerequisites)
						}
					}
				}
				if !removed {
					t.Fatal("shipped data omitted the required durable prerequisite")
				}

				err := set.Validate(content.Complete, text)

				if err == nil {
					t.Fatal("complete validation accepted a bypass of the required order")
				}
			})
		}
	}
}

// TestCompleteCampaignQueryIsolation checks every nested pointer and slice in
// shipped content, including scene arrivals, recovery routes and boss relays.
// Callers can edit a returned document without altering another frame's input.
func TestCompleteCampaignQueryIsolation(t *testing.T) {
	ctx := t.Context()
	source, err := content.LoadLevels(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}

	definitions, err := content.NewLevelCampaign(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	first, err := definitions.LevelData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := definitions.LevelData(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(source, first) || !reflect.DeepEqual(source, second) {
		t.Fatal("content copying changed authored values or nil/empty distinctions")
	}
	checkIndependentContent(t, reflect.ValueOf(source), reflect.ValueOf(first), "constructor input")
	checkIndependentContent(t, reflect.ValueOf(first), reflect.ValueOf(second), "campaign copies")
	for _, document := range source.Levels {
		t.Run(string(document.Level.ID), func(t *testing.T) {
			got, found := definitions.LevelDocument(ctx, document.Level.ID)
			repeated, foundAgain := definitions.LevelDocument(ctx, document.Level.ID)

			if !found || !foundAgain || !reflect.DeepEqual(document, got) || !reflect.DeepEqual(got, repeated) {
				t.Fatal("targeted query lost authored level content")
			}
			checkIndependentContent(t, reflect.ValueOf(got), reflect.ValueOf(repeated), "level copies")
		})
	}
	for _, boss := range source.Bosses {
		t.Run(string(boss.ID), func(t *testing.T) {
			got, found := definitions.LevelBoss(ctx, boss.Level, boss.Section)
			repeated, foundAgain := definitions.LevelBoss(ctx, boss.Level, boss.Section)

			if !found || !foundAgain || !reflect.DeepEqual(boss, got) || !reflect.DeepEqual(got, repeated) {
				t.Fatal("targeted query lost authored encounter content")
			}
			checkIndependentContent(t, reflect.ValueOf(got), reflect.ValueOf(repeated), "boss copies")
		})
	}
}

// Reflection deliberately walks the actual schema so a new mutable field is
// checked without maintaining a second field list alongside the copy code.
func checkIndependentContent(t *testing.T, first, second reflect.Value, location string) {
	t.Helper()
	switch first.Kind() {
	case reflect.Pointer:
		if first.IsNil() {
			return
		}
		if first.Pointer() == second.Pointer() {
			t.Fatalf("shared mutable pointer at %s", location)
		}
		checkIndependentContent(t, first.Elem(), second.Elem(), location)
	case reflect.Slice:
		if first.Len() > 0 && first.Pointer() == second.Pointer() {
			t.Fatalf("shared slice storage at %s", location)
		}
		for i := range first.Len() {
			checkIndependentContent(t, first.Index(i), second.Index(i), fmt.Sprintf("%s[%d]", location, i))
		}
	case reflect.Array:
		for i := range first.Len() {
			checkIndependentContent(t, first.Index(i), second.Index(i), fmt.Sprintf("%s[%d]", location, i))
		}
	case reflect.Struct:
		for i := range first.NumField() {
			checkIndependentContent(t, first.Field(i), second.Field(i), location+"."+first.Type().Field(i).Name)
		}
	}
}

func TestCompleteCampaignQueriesWithoutMatch(t *testing.T) {
	ctx := t.Context()
	definitions, _, err := content.LoadCompleteCampaign(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}

	document, found := definitions.LevelDocument(ctx, "unknown-level")
	boss, hasBoss := definitions.LevelBoss(ctx, content.LevelBrassStairs, "stairs-work")
	misbound, hasMisbound := definitions.LevelBoss(ctx, content.LevelBrassStairs, "gate-arena")
	empty := &content.Campaign{}
	emptyDocument, emptyFound := empty.LevelDocument(ctx, content.LevelLanternQuay)
	emptyBoss, emptyHasBoss := empty.LevelBoss(ctx, content.LevelCountingHouseGate, "gate-arena")
	emptySet, err := empty.LevelData(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if found || !reflect.DeepEqual(document, content.LevelDocument{}) || emptyFound || !reflect.DeepEqual(emptyDocument, content.LevelDocument{}) || emptySet != nil {
		t.Fatal("unknown or absent level returned authored content")
	}
	if hasBoss || hasMisbound || emptyHasBoss || !reflect.DeepEqual(boss, content.BossSpec{}) || !reflect.DeepEqual(misbound, content.BossSpec{}) || !reflect.DeepEqual(emptyBoss, content.BossSpec{}) {
		t.Fatal("non-boss section or mismatched level returned an encounter")
	}
}

func BenchmarkCompleteCampaignContentQueries(b *testing.B) {
	ctx := b.Context()
	definitions, _, err := content.LoadCompleteCampaign(ctx, os.DirFS("../../.."))
	if err != nil {
		b.Fatal(err)
	}
	set, err := definitions.LevelData(ctx)
	if err != nil {
		b.Fatal(err)
	}
	boss := set.Bosses[0]

	b.Run("campaign", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := definitions.LevelData(b.Context()); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("level", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, found := definitions.LevelDocument(b.Context(), content.LevelBrassStairs); !found {
				b.Fatal("missing level")
			}
		}
	})
	b.Run("boss", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, found := definitions.LevelBoss(b.Context(), boss.Level, boss.Section); !found {
				b.Fatal("missing boss")
			}
		}
	})
	b.Run("non-boss section", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, found := definitions.LevelBoss(b.Context(), content.LevelBrassStairs, "stairs-work"); found {
				b.Fatal("unexpected boss")
			}
		}
	})
}

func TestCompleteObservationPolicyAndEvidence(t *testing.T) {
	definitions, text, err := content.LoadCompleteCampaign(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		change func(*content.LevelSet)
	}{
		{name: "unknown recording policy", change: func(set *content.LevelSet) {
			set.Levels[8].Observations[0].Recording = "unknown-policy"
		}},
		{name: "automatic recording without interaction", change: func(set *content.LevelSet) {
			set.Levels[0].Observations[0].Recording = content.ObservationRecordAfterInspection
		}},
		{name: "documents missing k16", change: func(set *content.LevelSet) {
			set.Levels[8].Observations[0].Evidence = []content.EvidenceID{"k15"}
		}},
		{name: "declaration claiming documents", change: func(set *content.LevelSet) {
			set.Levels[8].Observations[1].Evidence = []content.EvidenceID{"k15", "k16"}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			set, loadErr := definitions.LevelData(t.Context())
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			test.change(set)

			err := set.Validate(content.Complete, text)

			if err == nil {
				t.Fatal("invalid observation policy or evidence passed complete validation")
			}
		})
	}
}
