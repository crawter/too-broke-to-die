// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"errors"
	"testing"
)

func localeLevelFixture() *LevelSet {
	return &LevelSet{
		Levels: []LevelDocument{{
			Level: Level{
				ID:   LevelVault,
				Name: "TXT-VAULT-DOCUMENT",
				Goal: ObjectiveInspect,

				Sections: []LevelSection{{Name: "TXT-VAULT-DOCUMENT", Risk: "TXT-VAULT-DOCUMENT"}},
				Objects:  []LevelObject{{Presentation: "TXT-VAULT-DOCUMENT", State: StateWaiting}},
				Ending:   &LevelEnding{Text: "TXT-VAULT-DOCUMENT"},
			},
			Tasks:        []TaskSpec{{Title: "TXT-VAULT-DOCUMENT", Objective: ObjectiveInspect, ReceiptText: "TXT-VAULT-DOCUMENT"}},
			Observations: []ObservationSpec{{Title: "TXT-VAULT-EVIDENCE"}},
			Scenes: []LevelScene{{ID: "vault-reading", Units: []LevelSceneUnit{
				{Kind: UnitDialogue, Text: "DLG-VAULT-READER", Speaker: "CHR-CLERK"},
				{Kind: UnitDocument, Text: "TXT-VAULT-DOCUMENT"},
				{Kind: UnitEvidence, Text: "TXT-VAULT-EVIDENCE"},
				{Kind: UnitCaption, Text: "CAP-VAULT-PERCEPTION", Perceiver: "CHR-SOL"},
			}}},
		}},
		Bosses: []BossSpec{{
			ID: BossInterlock, Level: LevelVault, Name: "TXT-VAULT-DOCUMENT",

			Attacks: []BossAttackSpec{{Marker: "TXT-VAULT-DOCUMENT"}},
			Relays:  []BossRelaySpec{{Marker: "TXT-VAULT-DOCUMENT"}},
		}},
	}
}

func localeCatalogueFixture(t *testing.T) *Text {
	t.Helper()
	catalogue := loadEnglishFixture(t)
	catalogue.entries[string(ObjectiveInspect)] = TextEntry{ID: string(ObjectiveInspect), Text: "Inspect"}
	catalogue.entries[string(StateWaiting)] = TextEntry{ID: string(StateWaiting), Text: "Waiting"}
	return catalogue
}

func TestLocaleCanonicalTaskReferences(t *testing.T) {
	for _, test := range []struct {
		name      string
		reference string
		pass      bool
	}{
		{name: "owning canonical task", reference: "t-witness-vault", pass: true},
		{name: "owning level", reference: "vault", pass: true},
		{name: "unscoped shared entry", pass: true},
		{name: "another canonical task", reference: "t-freight-quay"},
		{name: "another level", reference: "brass-stairs"},
		{name: "unregistered task", reference: "t-unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := englishFixture()
			putJSON(t, files, "content/catalogue/en/task.json", textDocument{SchemaVersion: 1, Entries: []TextEntry{{ID: "TXT-TASK-SHARED", Text: "Equipment record", Reference: test.reference}}})
			levels := &LevelSet{Levels: []LevelDocument{{Level: Level{ID: LevelVault, Name: "TXT-TASK-SHARED", Goal: "TXT-TASK-SHARED"}}}}

			catalogue, err := LoadEnglish(t.Context(), files)
			if err == nil {
				err = catalogue.ValidateLevelKeys(t.Context(), levels)
			}
			if test.pass && err != nil {
				t.Fatal(err)
			}

			if !test.pass && !errors.Is(err, ErrMissingReference) {
				t.Errorf("invalid locale reference accepted or cause lost: %v", err)
			}
		})
	}
}

func TestLocaleLevelKeys(t *testing.T) {
	catalogue := localeCatalogueFixture(t)
	levels := localeLevelFixture()

	err := catalogue.ValidateLevelKeys(t.Context(), levels)
	if err != nil {
		t.Fatal(err)
	}

	if levels.Levels[0].Scenes[0].Units[0].Speaker != "CHR-CLERK" {
		t.Error("validation mutated input")
	}
}

func TestLocaleMissingLevelKeys(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*LevelSet)
	}{
		{name: "level name", mutate: func(set *LevelSet) { set.Levels[0].Level.Name = "TXT-ABSENT" }},
		{name: "level goal", mutate: func(set *LevelSet) { set.Levels[0].Level.Goal = "TXT-ABSENT" }},
		{name: "section name", mutate: func(set *LevelSet) { set.Levels[0].Level.Sections[0].Name = "TXT-ABSENT" }},
		{name: "section risk", mutate: func(set *LevelSet) { set.Levels[0].Level.Sections[0].Risk = "TXT-ABSENT" }},
		{name: "object presentation", mutate: func(set *LevelSet) { set.Levels[0].Level.Objects[0].Presentation = "TXT-ABSENT" }},
		{name: "object state", mutate: func(set *LevelSet) { set.Levels[0].Level.Objects[0].State = "TXT-ABSENT" }},
		{name: "task title", mutate: func(set *LevelSet) { set.Levels[0].Tasks[0].Title = "TXT-ABSENT" }},
		{name: "task objective", mutate: func(set *LevelSet) { set.Levels[0].Tasks[0].Objective = "TXT-ABSENT" }},
		{name: "task receipt", mutate: func(set *LevelSet) { set.Levels[0].Tasks[0].ReceiptText = "TXT-ABSENT" }},
		{name: "observation title", mutate: func(set *LevelSet) { set.Levels[0].Observations[0].Title = "TXT-ABSENT" }},
		{name: "ending", mutate: func(set *LevelSet) { set.Levels[0].Level.Ending.Text = "TXT-ABSENT" }},
		{name: "dialogue", mutate: func(set *LevelSet) { set.Levels[0].Scenes[0].Units[0].Text = "TXT-ABSENT" }},
		{name: "document", mutate: func(set *LevelSet) { set.Levels[0].Scenes[0].Units[1].Text = "TXT-ABSENT" }},
		{name: "evidence", mutate: func(set *LevelSet) { set.Levels[0].Scenes[0].Units[2].Text = "TXT-ABSENT" }},
		{name: "caption", mutate: func(set *LevelSet) { set.Levels[0].Scenes[0].Units[3].Text = "TXT-ABSENT" }},
		{name: "boss name", mutate: func(set *LevelSet) { set.Bosses[0].Name = "TXT-ABSENT" }},
		{name: "attack marker", mutate: func(set *LevelSet) { set.Bosses[0].Attacks[0].Marker = "TXT-ABSENT" }},
		{name: "relay marker", mutate: func(set *LevelSet) { set.Bosses[0].Relays[0].Marker = "TXT-ABSENT" }},
		{name: "empty required key", mutate: func(set *LevelSet) { set.Levels[0].Level.Name = "" }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			catalogue := localeCatalogueFixture(t)
			levels := localeLevelFixture()
			test.mutate(levels)

			err := catalogue.ValidateLevelKeys(t.Context(), levels)

			if !errors.Is(err, ErrMissingReference) || !ErrInvalid.Has(err) {
				t.Errorf("missing key lost cause: %v", err)
			}
		})
	}
}

func TestLocaleSceneBindings(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*LevelSet)
	}{
		{name: "wrong level", mutate: func(set *LevelSet) { set.Levels[0].Level.ID = LevelBrassStairs }},
		{name: "wrong speaker", mutate: func(set *LevelSet) { set.Levels[0].Scenes[0].Units[0].Speaker = "CHR-SOL" }},
		{name: "wrong perceiver", mutate: func(set *LevelSet) { set.Levels[0].Scenes[0].Units[3].Perceiver = "CHR-CLERK" }},
		{name: "wrong boss level", mutate: func(set *LevelSet) { set.Bosses[0].Level = LevelClosingSeal }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			catalogue := localeCatalogueFixture(t)
			levels := localeLevelFixture()
			test.mutate(levels)

			err := catalogue.ValidateLevelKeys(t.Context(), levels)

			if err == nil || !ErrInvalid.Has(err) {
				t.Errorf("invalid locale binding accepted: %v", err)
			}
		})
	}
}

func TestLocaleTypedKeys(t *testing.T) {
	cases := []struct {
		name       string
		objectives []ObjectiveKey
		rejections []RejectionKey
		states     []StateKey
		missing    bool
	}{
		{name: "published states", objectives: []ObjectiveKey{ObjectiveExit}, rejections: []RejectionKey{RejectionRegenEvidence}, states: []StateKey{StatePending, StateFailed, StateSaved, StateProtected}},
		{name: "custom objective", objectives: []ObjectiveKey{"TXT-ABSENT"}, missing: true},
		{name: "custom rejection", rejections: []RejectionKey{"TXT-ABSENT"}, missing: true},
		{name: "custom state", states: []StateKey{"TXT-ABSENT"}, missing: true},
		{name: "empty objective", objectives: []ObjectiveKey{""}, missing: true},
		{name: "empty rejection", rejections: []RejectionKey{""}, missing: true},
		{name: "empty state", states: []StateKey{""}, missing: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			catalogue := shippedEnglish(t)

			err := catalogue.ValidateKeys(t.Context(), test.objectives, test.rejections, test.states)

			if test.missing {
				if !errors.Is(err, ErrMissingReference) || !ErrInvalid.Has(err) {
					t.Errorf("missing typed key accepted: %v", err)
				}
			} else if err != nil {
				t.Error(err)
			}
		})
	}
}

func TestLocaleSharedCoverageFailures(t *testing.T) {
	for _, id := range []string{"TXT-SET-DISPLAY", string(ObjectiveExit), string(RejectionRegenEvidence), string(StatePending)} {
		t.Run(id, func(t *testing.T) {
			catalogue := shippedEnglish(t)
			delete(catalogue.entries, id)

			err := catalogue.ValidateSharedKeys(t.Context())

			if !errors.Is(err, ErrMissingReference) {
				t.Errorf("missing required key accepted: %v", err)
			}
		})
	}
}

func TestLocaleValidationBoundary(t *testing.T) {
	cases := []struct {
		name string
		call func(*Text) error
	}{
		{name: "nil level set", call: func(text *Text) error { return text.ValidateLevelKeys(t.Context(), nil) }},
		{name: "nil level catalogue", call: func(_ *Text) error {
			var text *Text
			return text.ValidateLevelKeys(t.Context(), &LevelSet{})
		}},
		{name: "nil typed catalogue", call: func(_ *Text) error {
			var text *Text
			return text.ValidateKeys(t.Context(), nil, nil, nil)
		}},
		{name: "nil shared catalogue", call: func(_ *Text) error {
			var text *Text
			return text.ValidateSharedKeys(t.Context())
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			catalogue := localeCatalogueFixture(t)

			err := test.call(catalogue)

			if err == nil || !ErrInvalid.Has(err) {
				t.Errorf("invalid validation input accepted: %v", err)
			}
		})
	}
}

func TestLocaleOptionalStateAndEnding(t *testing.T) {
	catalogue := localeCatalogueFixture(t)
	levels := localeLevelFixture()
	levels.Levels[0].Level.Objects[0].State = ""
	levels.Levels[0].Level.Ending = nil

	err := catalogue.ValidateLevelKeys(t.Context(), levels)

	if err != nil {
		t.Errorf("absent optional keys rejected: %v", err)
	}
}
