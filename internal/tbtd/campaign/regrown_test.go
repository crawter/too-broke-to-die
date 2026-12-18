// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestRegrownSocketsInProposalAndRestoration(t *testing.T) {
	engine, _, _ := levelFixture(t)
	cases := []struct {
		name string
		mask uint8
	}{
		{name: "original sockets", mask: 0},
		{name: "left arm", mask: 1},
		{name: "right arm", mask: 2},
		{name: "left leg", mask: 4},
		{name: "right leg", mask: 8},
		{name: "both arms", mask: 3},
		{name: "left sockets", mask: 5},
		{name: "right sockets", mask: 10},
		{name: "all sockets", mask: 15},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			mask := test.mask
			transition := Transition{CampaignID: levelCampaignID, Sequence: 1, Checkpoint: "quay-start", Regrown: &mask}
			var initial Snapshot

			proposal, err := engine.Prepare(t.Context(), initial, transition)
			if err != nil {
				t.Fatal(err)
			}

			if proposal.Data(t.Context()).Regrown != test.mask {
				t.Errorf("proposal mask = %d, want %d", proposal.data.Regrown, test.mask)
			}
			if initial.data.Regrown != 0 || initial.data.OperationSequence != 0 {
				t.Error("preparation published the proposed mask or operation")
			}
			mask = 0
			if proposal.data.Regrown != test.mask {
				t.Error("proposal aliases the request mask")
			}

			restored, err := engine.Restore(t.Context(), proposal.Data(t.Context()))
			if err != nil {
				t.Fatal(err)
			}
			plan, err := engine.RestorePlan(t.Context(), restored)
			if err != nil {
				t.Fatal(err)
			}

			if plan.Regrown != test.mask || plan.Limbs != 4 {
				t.Errorf("restoration mask/limbs = %d/%d, want %d/4", plan.Regrown, plan.Limbs, test.mask)
			}
			if !plan.ClearTransient || !plan.ClearPositions || !plan.ClearProjectiles || !plan.ClearSmears || !plan.ClearCarriedLimbs || !plan.ClearEnemyDamage || !plan.ClearPartialEvidence || !plan.RestoreObjectOrigins || !plan.ResetEnemies || !plan.ResetPartialBosses {
				t.Error("tint preservation disabled transient cleanup")
			}
		})
	}
}

func TestRegrownInvalidMasks(t *testing.T) {
	engine, _, _ := levelFixture(t)
	for _, test := range []struct {
		name string
		mask uint8
	}{
		{name: "first invalid bit", mask: 16},
		{name: "all byte bits", mask: 255},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := State{Regrown: test.mask}
			invalid := Snapshot{data: data}
			mask := test.mask
			transition := Transition{CampaignID: levelCampaignID, Sequence: 1, Checkpoint: "quay-start", Regrown: &mask}

			_, err := engine.Restore(t.Context(), data)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Restore accepted invalid mask: %v", err)
			}

			err = engine.Validate(t.Context(), invalid)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Validate accepted invalid mask: %v", err)
			}

			_, err = engine.RestorePlan(t.Context(), invalid)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("RestorePlan accepted invalid mask: %v", err)
			}

			_, err = engine.Prepare(t.Context(), Snapshot{}, transition)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Prepare accepted invalid request mask: %v", err)
			}
		})
	}
}

func TestRegrownLevelExitKeepsReplacesOrClearsMask(t *testing.T) {
	engine, _, _ := levelFixture(t)
	initial, err := engine.Restore(t.Context(), State{Regrown: 5})
	if err != nil {
		t.Fatal(err)
	}
	certified := levelCertify(t, engine, initial, content.TaskFreightQuay)
	before := certified.Data(t.Context())
	for _, test := range []struct {
		name     string
		supplied *uint8
		want     uint8
	}{
		{name: "nil keeps committed tint", want: 5},
		{name: "zero clears committed tint", supplied: new(uint8(0)), want: 0},
		{name: "replace committed tint", supplied: new(uint8(10)), want: 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			exit := exitCandidate(t, engine, content.LevelLanternQuay)
			transition := Transition{CampaignID: levelCampaignID, Sequence: certified.data.OperationSequence + 1, LevelExit: &exit, Regrown: test.supplied}

			proposal, err := engine.Prepare(t.Context(), certified, transition)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(before, certified.Data(t.Context())) {
				t.Error("level exit changed the input snapshot")
			}
			if proposal.data.Regrown != test.want || proposal.data.Level != content.LevelBrassStairs {
				t.Errorf("exit mask/level = %d/%s, want %d/brass-stairs", proposal.data.Regrown, proposal.data.Level, test.want)
			}

			restored, err := engine.Restore(t.Context(), proposal.Data(t.Context()))
			if err != nil {
				t.Fatal(err)
			}
			plan, err := engine.RestorePlan(t.Context(), restored)
			if err != nil {
				t.Fatal(err)
			}

			if plan.Regrown != test.want || plan.Location != content.LevelBrassStairs {
				t.Errorf("restored exit mask/location = %d/%s", plan.Regrown, plan.Location)
			}
		})
	}
}

func TestRegrownProposalDigestRetryAndReplay(t *testing.T) {
	engine, _, _ := levelFixture(t)
	initial, err := engine.Restore(t.Context(), State{Regrown: 1})
	if err != nil {
		t.Fatal(err)
	}
	before := initial.Data(t.Context())
	mask := uint8(5)
	transition := Transition{CampaignID: levelCampaignID, Sequence: 1, Checkpoint: "quay-start", Regrown: &mask}
	const resultJSON = `{"receipts":[],"attempts":null,"active":"","defeated":null,"campaign_id":"1b8c14d5-1e16-4f7f-8e3a-123456789abc","operation_sequence":1,"anchor":"quay-start","completed":false,"regrown":5}`
	const requestJSON = `{"campaign_id":"1b8c14d5-1e16-4f7f-8e3a-123456789abc","sequence":1,"checkpoint":"quay-start","regrown":5}`

	proposal, err := engine.Prepare(t.Context(), initial, transition)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(before, initial.Data(t.Context())) {
		t.Error("proposed tint leaked into the input snapshot")
	}
	if proposal.data.LatestOperation == nil {
		t.Fatal("mask proposal has no operation record")
	}
	if proposal.data.LatestOperation.ResultDigest != regrownFixtureDigest(resultJSON) {
		t.Error("operation result digest does not cover the proposed mask")
	}
	if proposal.data.LatestOperation.Digest != regrownFixtureDigest(requestJSON) {
		t.Error("operation request digest does not cover the supplied mask")
	}

	retry, err := engine.Prepare(t.Context(), initial, transition)
	if err != nil {
		t.Fatal(err)
	}
	committedPlan, err := engine.RestorePlan(t.Context(), initial)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(proposal.Data(t.Context()), retry.Data(t.Context())) {
		t.Error("retry from the unsaved input changed the proposal")
	}
	if committedPlan.Regrown != 1 {
		t.Error("restoration used unsaved regeneration instead of the input mask")
	}

	restored, err := engine.Restore(t.Context(), proposal.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := engine.Prepare(t.Context(), restored, transition)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(restored.Data(t.Context()), replayed.Data(t.Context())) {
		t.Error("identical operation replay changed the snapshot")
	}
}

func TestRegrownMaskOnlyChangeRecordsOperation(t *testing.T) {
	engine, _, _ := levelFixture(t)
	initial := levelProposal(t, engine, Snapshot{}, Transition{Checkpoint: "quay-start"})
	transition := Transition{Checkpoint: "quay-start", Regrown: new(uint8(8))}

	proposal := levelProposal(t, engine, initial, transition)

	if proposal.data.Regrown != 8 || proposal.data.OperationSequence != 2 {
		t.Error("mask-only change was treated as an unchanged checkpoint")
	}
	if proposal.data.LatestOperation == nil || proposal.data.LatestOperation.ResultDigest == initial.data.LatestOperation.ResultDigest {
		t.Error("mask-only change did not record a different result digest")
	}

	cleared := levelProposal(t, engine, proposal, Transition{Checkpoint: "quay-start", Regrown: new(uint8(0))})

	if cleared.data.Regrown != 0 || cleared.data.OperationSequence != 3 {
		t.Error("mask-only clear was not recorded")
	}
}

func TestRegrownOperationConflicts(t *testing.T) {
	engine, _, _ := levelFixture(t)
	transition := Transition{CampaignID: levelCampaignID, Sequence: 1, Checkpoint: "quay-start", Regrown: new(uint8(5))}
	proposal := levelProposal(t, engine, Snapshot{}, transition)
	for _, test := range []struct {
		name string
		mask *uint8
	}{
		{name: "different mask", mask: new(uint8(10))},
		{name: "omitted mask"},
		{name: "explicit clear", mask: new(uint8(0))},
	} {
		t.Run(test.name, func(t *testing.T) {
			conflict := transition
			conflict.Regrown = test.mask

			_, err := engine.Prepare(t.Context(), proposal, conflict)

			if !errors.Is(err, ErrConflict) {
				t.Errorf("changed request mask did not conflict: %v", err)
			}
		})
	}
	t.Run("nil differs from explicit zero", func(t *testing.T) {
		request := Transition{CampaignID: levelCampaignID, Sequence: 1, Checkpoint: "quay-start"}
		original := levelProposal(t, engine, Snapshot{}, request)
		request.Regrown = new(uint8(0))

		_, err := engine.Prepare(t.Context(), original, request)

		if !errors.Is(err, ErrConflict) {
			t.Errorf("nil and zero request identities collapsed: %v", err)
		}
	})
	t.Run("changed snapshot mask", func(t *testing.T) {
		data := proposal.Data(t.Context())
		data.Regrown = 4

		_, err := engine.Restore(t.Context(), data)

		if !errors.Is(err, ErrConflict) {
			t.Errorf("changed result mask passed digest verification: %v", err)
		}

		_, err = engine.Prepare(t.Context(), Snapshot{data: data}, transition)

		if !errors.Is(err, ErrConflict) {
			t.Errorf("changed result mask passed replay verification: %v", err)
		}
	})
}

func TestRegrownLegacySnapshotCompatibility(t *testing.T) {
	engine, _, _ := levelFixture(t)
	cases := []struct {
		name        string
		stateJSON   string
		requestJSON string
		transition  Transition
	}{
		{
			name:      "empty snapshot",
			stateJSON: `{"receipts":[],"attempts":null,"active":"","defeated":null,"anchor":"","completed":false}`,
		},
		{
			name:        "accepted ticket with operation",
			stateJSON:   `{"receipts":[],"attempts":[{"deed":"t-freight-quay","number":1}],"active":"t-freight-quay","defeated":null,"campaign_id":"1b8c14d5-1e16-4f7f-8e3a-123456789abc","operation_sequence":1,"anchor":"quay-start","completed":false}`,
			requestJSON: `{"campaign_id":"1b8c14d5-1e16-4f7f-8e3a-123456789abc","sequence":1,"attempt":{"action":"accept","deed":"t-freight-quay"}}`,
			transition:  Transition{CampaignID: levelCampaignID, Sequence: 1, Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var data State
			if err := json.Unmarshal([]byte(test.stateJSON), &data); err != nil {
				t.Fatal(err)
			}
			if test.requestJSON != "" {
				data.LatestOperation = &OperationRecord{Sequence: 1, Digest: regrownFixtureDigest(test.requestJSON), ResultDigest: regrownFixtureDigest(test.stateJSON)}
			}

			restored, err := engine.Restore(t.Context(), data)
			if err != nil {
				t.Fatal(err)
			}

			if restored.data.Regrown != 0 {
				t.Error("legacy snapshot acquired a regrown socket")
			}
			canonical := restored.Data(t.Context())
			canonical.LatestOperation = nil

			encoded, err := json.Marshal(canonical)
			if err != nil {
				t.Fatal(err)
			}

			if string(encoded) != test.stateJSON {
				t.Errorf("legacy result bytes changed:\ngot  %s\nwant %s", encoded, test.stateJSON)
			}
			if test.requestJSON != "" {
				replayed, err := engine.Prepare(t.Context(), restored, test.transition)
				if err != nil {
					t.Fatal(err)
				}

				if !reflect.DeepEqual(restored.Data(t.Context()), replayed.Data(t.Context())) {
					t.Error("legacy operation replay changed the snapshot")
				}
			}
		})
	}
}

func regrownFixtureDigest(encoded string) string {
	sum := sha256.Sum256([]byte(encoded))
	return hex.EncodeToString(sum[:])
}
