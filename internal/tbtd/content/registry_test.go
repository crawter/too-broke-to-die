// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestCanonicalCampaignInventory(t *testing.T) {
	levels := []LocationID{"lantern-quay", "brass-stairs", "tally-loft", "pier-nine", "counting-house-gate", "suture-annex", "drowned-pumps", "counting-house-hall", "vault", "closing-seal"}
	tasks := []TaskRegistration{
		{ID: "t-freight-quay", Level: "lantern-quay", Kind: TaskOrdinary, Family: FamilyFreight},
		{ID: "t-deposit-stairs", Level: "brass-stairs", Kind: TaskOrdinary, Family: FamilyDeposit},
		{ID: "t-witness-loft", Level: "tally-loft", Kind: TaskOrdinary, Family: FamilyWitnessedAct},
		{ID: "t-passage-pier", Level: "pier-nine", Kind: TaskOrdinary, Family: FamilyPassage},
		{ID: "t-passage-gate", Level: "counting-house-gate", Kind: TaskOrdinary, Family: FamilyPassage, Prerequisites: []Prerequisite{{Kind: PrerequisiteBoss, ID: "b-rook"}}},
		{ID: "t-freight-pumps", Level: "drowned-pumps", Kind: TaskOrdinary, Family: FamilyFreight},
		{ID: "t-witness-vault", Level: "vault", Kind: TaskOrdinary, Family: FamilyWitnessedAct},
		{ID: "t-closing-seal", Level: "closing-seal", Kind: TaskClosing, Family: FamilyClosing, Prerequisites: []Prerequisite{
			{Kind: PrerequisiteBoss, ID: "b-interlock"},
			{Kind: PrerequisiteObservation, ID: "o-vault-declaration"},
		}},
	}

	registry := CanonicalRegistry(t.Context())

	if len(registry.Levels) != 10 || len(registry.Tasks) != 8 || len(registry.Bosses) != 2 || len(registry.Observations) != 10 {
		t.Fatalf("incorrect canonical inventory: %+v", registry)
	}
	if registry.Ending != "ending-dispute-registered" || registry.Shared != "shared" || !strings.HasPrefix(ProductContentVersion, "the-last-receipt-") {
		t.Fatal("incorrect product, ending or shared group")
	}
	if !reflect.DeepEqual(tasks, registry.Tasks) {
		t.Errorf("task ownership, families or prerequisites: got %+v", registry.Tasks)
	}
	for i, level := range registry.Levels {
		checkpoint := CheckpointID("cp-" + string(levels[i]) + "-exit")
		if i == 9 {
			checkpoint = ""
		}
		if level.ID != levels[i] || level.Order != i+1 || level.LoadGroup != LoadGroupID("level-"+string(levels[i])) || level.Checkpoint != checkpoint {
			t.Errorf("level %d: %+v", i+1, level)
		}
	}
}

func TestCanonicalEvidenceAssignments(t *testing.T) {
	expected := []ObservationRegistration{
		{ID: "o-lantern-quay-evidence", Level: "lantern-quay", Evidence: []EvidenceID{"k01", "k02"}},
		{ID: "o-brass-stairs-evidence", Level: "brass-stairs", Evidence: []EvidenceID{"k03", "k04"}},
		{ID: "o-tally-loft-evidence", Level: "tally-loft", Evidence: []EvidenceID{"k05", "k06"}},
		{ID: "o-pier-nine-evidence", Level: "pier-nine", Evidence: []EvidenceID{"k07", "k08"}},
		{ID: "o-counting-house-gate-evidence", Level: "counting-house-gate", Evidence: []EvidenceID{"k09"}},
		{ID: "o-suture-annex-evidence", Level: "suture-annex", Evidence: []EvidenceID{"k10", "k11"}},
		{ID: "o-drowned-pumps-evidence", Level: "drowned-pumps", Evidence: []EvidenceID{"k12", "k13"}},
		{ID: "o-counting-house-hall-evidence", Level: "counting-house-hall", Evidence: []EvidenceID{"k14"}},
		{ID: "o-vault-documents", Level: "vault", Evidence: []EvidenceID{"k15", "k16"}},
		{ID: "o-vault-declaration", Level: "vault", Evidence: []EvidenceID{"k17"}},
	}

	registry := CanonicalRegistry(t.Context())

	if !reflect.DeepEqual(expected, registry.Observations) {
		t.Errorf("evidence assignments: got %+v", registry.Observations)
	}
	seen := make(map[EvidenceID]bool)
	for _, observation := range registry.Observations {
		for _, evidence := range observation.Evidence {
			if seen[evidence] {
				t.Errorf("duplicate evidence %s", evidence)
			}
			seen[evidence] = true
		}
	}
	if len(seen) != 17 {
		t.Errorf("got %d evidence identities", len(seen))
	}
	for i := 1; i <= 17; i++ {
		if !seen[EvidenceID(fmt.Sprintf("k%02d", i))] {
			t.Errorf("missing evidence %d", i)
		}
	}
}

func TestCanonicalBossPrerequisites(t *testing.T) {
	expected := []BossRegistration{
		{ID: "b-rook", Level: "counting-house-gate", Prerequisites: []Prerequisite{
			{Kind: PrerequisiteReceipt, ID: "t-freight-quay"},
			{Kind: PrerequisiteReceipt, ID: "t-deposit-stairs"},
			{Kind: PrerequisiteReceipt, ID: "t-witness-loft"},
			{Kind: PrerequisiteReceipt, ID: "t-passage-pier"},
		}},
		{ID: "b-interlock", Level: "closing-seal", Prerequisites: []Prerequisite{
			{Kind: PrerequisiteReceipt, ID: "t-freight-quay"},
			{Kind: PrerequisiteReceipt, ID: "t-deposit-stairs"},
			{Kind: PrerequisiteReceipt, ID: "t-witness-loft"},
			{Kind: PrerequisiteReceipt, ID: "t-passage-pier"},
			{Kind: PrerequisiteReceipt, ID: "t-passage-gate"},
			{Kind: PrerequisiteReceipt, ID: "t-freight-pumps"},
			{Kind: PrerequisiteReceipt, ID: "t-witness-vault"},
			{Kind: PrerequisiteObservation, ID: "o-vault-documents"},
		}},
	}

	registry := CanonicalRegistry(t.Context())

	if !reflect.DeepEqual(expected, registry.Bosses) {
		t.Errorf("boss requirements: got %+v", registry.Bosses)
	}
}

func TestRegistryCallsOwnNestedStorage(t *testing.T) {
	registry := CanonicalRegistry(t.Context())
	registry.Levels[0].ID = "changed"
	registry.Tasks[4].Prerequisites[0].ID = "b-changed"
	registry.Bosses[0].Prerequisites[0].ID = "t-changed"
	registry.Observations[0].Evidence[0] = "k99"

	fresh := CanonicalRegistry(t.Context())

	if fresh.Levels[0].ID != "lantern-quay" || fresh.Tasks[4].Prerequisites[0].ID != "b-rook" || fresh.Bosses[0].Prerequisites[0].ID != "t-freight-quay" || fresh.Observations[0].Evidence[0] != "k01" {
		t.Fatal("registry calls share mutable storage")
	}
}
