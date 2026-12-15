// Copyright (C) 2026 crawter
// All rights reserved.

package content_test

import (
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
)

func TestBossStageAdaptationOwnsAttackOrders(t *testing.T) {
	set, err := content.LoadLevels(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}
	spec := set.Bosses[0]

	definition := spec.Definition(t.Context())
	definition.Phases[0].Attacks[0] = "mutated-order"
	definition.Attacks[0].TelegraphMS = 1

	if spec.Phases[0].Attacks[0] == "mutated-order" || spec.Attacks[0].TelegraphMS == 1 {
		t.Fatal("stage adapter shares mutable authored storage")
	}
	again := spec.Definition(t.Context())
	if again.Phases[0].Attacks[0] == "mutated-order" || again.Attacks[0].TelegraphMS == 1 {
		t.Fatal("adapting twice reused mutated stage data")
	}
}

func TestBossReleasesFitDeterministicActiveTicks(t *testing.T) {
	cases := []struct {
		name     string
		count    int
		interval int
		active   int
		valid    bool
	}{
		{name: "last release before active boundary", count: 3, interval: 9, active: 34, valid: true},
		{name: "rounded release on recovery boundary", count: 3, interval: 9, active: 27},
		{name: "subtick release interval", count: 20, interval: 1, active: 25},
	}
	// Nine milliseconds rounds to two ticks, so a three-release sequence
	// needs an active interval longer than four ticks.
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			set.Bosses[0].Attacks[1].ReleaseCount = test.count
			set.Bosses[0].Attacks[1].ReleaseIntervalMS = test.interval
			set.Bosses[0].Attacks[1].ActiveMS = test.active

			err := set.Validate(content.Incremental, text)

			if test.valid && err != nil {
				t.Fatal(err)
			}
			if !test.valid && !content.ErrInvalid.Has(err) {
				t.Fatalf("release schedule must fail validation: %v", err)
			}
		})
	}
}

func TestRestraintPhaseRequiresLearnedAttack(t *testing.T) {
	set, text := levelFixtures(t)
	var spec *content.BossSpec
	for i := range set.Bosses {
		if set.Bosses[i].ID == content.BossRook {
			spec = &set.Bosses[i]
		}
	}
	if spec == nil {
		t.Fatal("missing fixture Rook")
	}
	barrier := spec.Attacks[0]
	barrier.ID, barrier.Behavior = "restraint", content.BossRestraintBarrier
	spec.Attacks = append(spec.Attacks, barrier)
	spec.Phases[2].Attacks = []string{"restraint"}

	err := set.Validate(content.Incremental, text)

	if !content.ErrInvalid.Has(err) {
		t.Fatalf("restraint replaced the learned attacks: %v", err)
	}
	spec.Phases[2].Attacks = []string{"hook", "restraint"}
	if err = set.Validate(content.Incremental, text); err != nil {
		t.Fatalf("marked restraint alongside learned hook rejected: %v", err)
	}
}
