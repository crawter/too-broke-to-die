// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"errors"
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestFailurePreparationRetainsCommittedProgressAndRestoration(t *testing.T) {
	for _, test := range []struct {
		name       string
		active     bool
		transition Transition
	}{
		{name: "death without ticket", transition: Transition{GameplayDeath: true}},
		{name: "death during ticket", active: true, transition: Transition{GameplayDeath: true}},
		{name: "failed active service", active: true, transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskDepositStairs, Attempt: 1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine, _, set := levelFixture(t)
			snapshot := routeBefore(t, engine, set, content.LevelBrassStairs)
			mask := uint8(9)
			snapshot = levelProposal(t, engine, snapshot, Transition{Checkpoint: "stairs-start", Regrown: &mask})
			if test.active {
				snapshot = levelProposal(t, engine, snapshot, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskDepositStairs}})
			}
			before := snapshot.Data(t.Context())
			transition := test.transition
			transition.CampaignID, transition.Sequence = levelCampaignID, before.OperationSequence+1

			prepared, err := engine.Prepare(t.Context(), snapshot, transition)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(before, snapshot.Data(t.Context())) || !reflect.DeepEqual(before, prepared.Data(t.Context())) {
				t.Fatal("transient failure published work or consumed a durable operation identity")
			}

			retry, err := engine.Prepare(t.Context(), snapshot, transition)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := engine.Restore(t.Context(), prepared.Data(t.Context()))
			if err != nil {
				t.Fatal(err)
			}
			plan, err := engine.RestorePlan(t.Context(), restored)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(before, retry.Data(t.Context())) || !reflect.DeepEqual(before, restored.Data(t.Context())) {
				t.Fatal("failure retry or restoration duplicated durable progress")
			}
			if plan.Location != content.LevelBrassStairs || plan.Anchor != "stairs-start" || plan.Regrown != 9 || plan.Limbs != 4 || len(plan.Receipts) != 1 || len(plan.Checkpoints) != 1 || !plan.ClearTransient || !plan.ClearPartialEvidence {
				t.Fatalf("failure recovery lost committed progress or retained physical work: %+v", plan)
			}
			if (test.active && plan.ActiveTicket != content.TaskDepositStairs) || (!test.active && plan.ActiveTicket != "") {
				t.Fatal("failure recovery changed the active ticket")
			}
			prepared.data.Receipts[0].Title = "private copy"
			if !reflect.DeepEqual(before, snapshot.Data(t.Context())) {
				t.Fatal("prepared failure aliases committed receipts")
			}
		})
	}
}

func TestFailurePreparationLeavesNextDurableOperationRetryable(t *testing.T) {
	for _, test := range []struct {
		name       string
		transition Transition
	}{
		{name: "death", transition: Transition{GameplayDeath: true}},
		{name: "service failure", transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay, Attempt: 1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine, _, _ := levelFixture(t)
			mask := uint8(6)
			snapshot := levelProposal(t, engine, Snapshot{}, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}, Regrown: &mask})
			transition := test.transition
			transition.CampaignID, transition.Sequence = levelCampaignID, 2
			prepared, err := engine.Prepare(t.Context(), snapshot, transition)
			if err != nil {
				t.Fatal(err)
			}
			reset := Transition{CampaignID: levelCampaignID, Sequence: 2, Attempt: &AttemptChange{Action: AttemptReset, Deed: content.TaskFreightQuay}}

			proposal, err := engine.Prepare(t.Context(), prepared, reset)
			if err != nil {
				t.Fatal(err)
			}

			attempt, active := proposal.ActiveAttempt()
			if !active || attempt.Number != 2 || proposal.data.OperationSequence != 2 || proposal.data.Regrown != 6 || proposal.Credits() != 0 || len(proposal.data.Checkpoints) != 0 {
				t.Fatal("transient failure prevented the next private reset proposal")
			}
			if original, ok := snapshot.ActiveAttempt(); !ok || original.Number != 1 || snapshot.data.OperationSequence != 1 {
				t.Fatal("preparation published the reset into committed progress")
			}

			retry, err := engine.Prepare(t.Context(), prepared, reset)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(proposal.Data(t.Context()), retry.Data(t.Context())) {
				t.Fatal("unacknowledged reset could not be retried exactly after failure")
			}
		})
	}
}

func TestFailurePreparationRejectsInvalidAttemptOrMixedOutcome(t *testing.T) {
	for _, test := range []struct {
		name       string
		active     bool
		transition Transition
		want       error
	}{
		{name: "failure without ticket", transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay, Attempt: 1}}, want: ErrBlocked},
		{name: "wrong ticket", active: true, transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskDepositStairs, Attempt: 1}}, want: ErrBlocked},
		{name: "wrong attempt", active: true, transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay, Attempt: 2}}, want: ErrBlocked},
		{name: "missing attempt", active: true, transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay}}, want: ErrBlocked},
		{name: "two failures", active: true, transition: Transition{GameplayDeath: true, ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay, Attempt: 1}}, want: ErrInvalid},
		{name: "death with checkpoint", transition: Transition{GameplayDeath: true, Checkpoint: "quay-start"}, want: ErrInvalid},
		{name: "failure with reset", active: true, transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay, Attempt: 1}, Attempt: &AttemptChange{Action: AttemptReset, Deed: content.TaskFreightQuay}}, want: ErrInvalid},
		{name: "death with unsaved tint", transition: Transition{GameplayDeath: true, Regrown: new(uint8(1))}, want: ErrInvalid},
		{name: "failure with cleared tint", active: true, transition: Transition{ServiceFailure: &AttemptFailure{Deed: content.TaskFreightQuay, Attempt: 1}, Regrown: new(uint8(0))}, want: ErrInvalid},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine, _, _ := levelFixture(t)
			var snapshot Snapshot
			if test.active {
				snapshot = levelProposal(t, engine, snapshot, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}})
			}
			before := snapshot.Data(t.Context())
			transition := test.transition
			transition.CampaignID, transition.Sequence = levelCampaignID, before.OperationSequence+1

			_, err := engine.Prepare(t.Context(), snapshot, transition)

			if !errors.Is(err, test.want) {
				t.Fatalf("invalid failure outcome: got %v, want %v", err, test.want)
			}
			if !reflect.DeepEqual(before, snapshot.Data(t.Context())) {
				t.Fatal("rejected failure changed committed progress")
			}
		})
	}
}
