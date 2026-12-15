// Copyright (C) 2026 crawter
// All rights reserved.

package content_test

import (
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
)

func TestLevelCampaignTranslationAndIsolation(t *testing.T) {
	set, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Complete, text); err != nil {
		t.Fatal(err)
	}

	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}

	deeds := manifest.Deeds(t.Context())
	if len(deeds) != 8 {
		t.Fatal("level campaign inserted tasks")
	}
	if deeds[0].Deed.ID != "t-freight-quay" || deeds[0].Family != "SUP" || deeds[7].Family != "END" {
		t.Fatal("task order or retained family binding")
	}
	closing := deeds[7].Deed
	if !slices.Equal(closing.Defeated, []content.EncounterID{"b-interlock"}) || !slices.Equal(closing.Observations, []content.ObservationID{"o-vault-declaration"}) || !slices.Equal(closing.Checkpoints, []content.CheckpointID{"cp-vault-exit"}) {
		t.Fatalf("closing prerequisite split: %+v", closing)
	}
	set.Levels[0].Tasks[0].Bindings[0].Object = "changed-source"
	deeds[7].Deed.Observations[0] = "changed-copy"
	copied, err := manifest.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	copied.Levels[0].Level.SafeAnchors[0].ID = "changed-anchor"
	fresh, err := manifest.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Levels[0].Level.SafeAnchors[0].ID != "quay-start" || fresh.Levels[0].Tasks[0].Bindings[0].Object != "quay-crate" || manifest.Deeds(t.Context())[7].Deed.Observations[0] != "o-vault-declaration" {
		t.Fatal("campaign aliases mutable input or exported slices")
	}
}

func TestLevelCampaignIncrementalExitAndInvalidInput(t *testing.T) {
	set, err := content.LoadLevels(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}
	set.Levels = set.Levels[:1]
	set.Bosses = nil
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Incremental, text); err != nil {
		t.Fatal(err)
	}

	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}

	if len(manifest.Deeds(t.Context())) != 1 {
		t.Fatal("incremental campaign expanded absent levels")
	}
	if _, err = content.NewLevelCampaign(t.Context(), nil); err == nil {
		t.Fatal("nil level data accepted")
	}
	set.Levels[0].Tasks[0].ReceiptKey = "wrong-key"
	if _, err = content.NewLevelCampaign(t.Context(), set); err == nil {
		t.Fatal("conflicting receipt identity accepted")
	}
}

func TestLevelCampaignRouteGates(t *testing.T) {
	set, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Complete, text); err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		gate     content.GateID
		progress content.CampaignProgress
		open     bool
		invalid  bool
	}{
		{name: "unsaved receipt", gate: "quay-toll"},
		{name: "committed receipt", gate: "quay-toll", progress: content.CampaignProgress{Certified: []content.DeedID{"t-freight-quay"}}, open: true},
		{name: "duplicate proof", gate: "quay-toll", progress: content.CampaignProgress{Certified: []content.DeedID{"t-freight-quay", "t-freight-quay"}}, invalid: true},
		{name: "unknown proof", gate: "quay-toll", progress: content.CampaignProgress{Certified: []content.DeedID{"t-unknown"}}, invalid: true},
		{name: "unknown gate", gate: "absent-gate", invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			progress := test.progress

			open, err := manifest.GateOpen(t.Context(), test.gate, progress)
			if test.invalid {
				if !content.ErrInvalid.Has(err) {
					t.Fatalf("invalid progress or gate accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			if open != test.open {
				t.Fatalf("gate open = %v, want %v", open, test.open)
			}
		})
	}
}

func TestLevelCampaignBindingCopies(t *testing.T) {
	set, err := content.LoadLevels(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Incremental, text); err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	gates := manifest.Gates(t.Context())
	objects := manifest.Objects(t.Context())
	if len(gates) == 0 || len(objects) == 0 || len(gates[0].Deeds) == 0 {
		t.Fatal("fixture lacks gate and object bindings")
	}
	objects[0].ID = "changed-object"
	gates[0].Deeds[0] = "t-changed-receipt"

	open, err := manifest.GateOpen(t.Context(), "quay-toll", content.CampaignProgress{Certified: []content.DeedID{"t-freight-quay"}})
	if err != nil {
		t.Fatal(err)
	}

	if !open || manifest.Objects(t.Context())[0].ID == "changed-object" {
		t.Fatal("exported bindings alias the campaign")
	}
}

func TestLevelCampaignPrerequisiteQueries(t *testing.T) {
	set, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Complete, text); err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	progress := content.CampaignProgress{Level: content.LevelClosingSeal, Defeated: []content.EncounterID{content.BossInterlock}, Checkpoints: []content.CheckpointID{content.CheckpointVault}}

	eligible, err := manifest.CanCertify(t.Context(), content.TaskClosingSeal, progress)
	if err != nil {
		t.Fatal(err)
	}

	if eligible {
		t.Fatal("closing ignored declaration requirement")
	}
	progress.Observations = []content.ObservationID{content.ObservationVaultDeclaration}
	eligible, err = manifest.CanCertify(t.Context(), content.TaskClosingSeal, progress)
	if err != nil || !eligible {
		t.Fatalf("closing after prerequisites: %v", err)
	}
	progress.SealedEnding = content.EndingDisputeRegistered
	eligible, err = manifest.CanCertify(t.Context(), content.TaskClosingSeal, progress)
	if err != nil || eligible {
		t.Fatalf("sealed campaign offered certification: %v", err)
	}
	progress.Observations = append(progress.Observations, content.ObservationVaultDeclaration)
	if _, err = manifest.CanCertify(t.Context(), content.TaskClosingSeal, progress); err == nil {
		t.Fatal("duplicate progress accepted")
	}
}
