// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
)

const levelCampaignID = "1b8c14d5-1e16-4f7f-8e3a-123456789abc"

func levelFixture(t *testing.T) (*Campaign, *content.Campaign, *content.LevelSet) {
	t.Helper()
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
	engine, err := New(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	return engine, manifest, set
}

func levelProposal(t *testing.T, engine *Campaign, snapshot Snapshot, transition Transition) Snapshot {
	t.Helper()
	transition.CampaignID = levelCampaignID
	transition.Sequence = snapshot.data.OperationSequence + 1
	before := snapshot.Data(t.Context())

	proposal, err := engine.Prepare(t.Context(), snapshot, transition)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(before, snapshot.Data(t.Context())) {
		t.Fatal("Prepare changed its input")
	}
	return proposal
}

func levelEvent(t *testing.T, engine *Campaign, snapshot Snapshot, id content.DeedID) Certification {
	t.Helper()
	deed := engine.deeds[id]
	task := engine.levels.tasks[id]
	event := Certification{Deed: id, Attempt: attemptNumber(snapshot.data.Attempts, id), Evidence: string(task.Evidence), Trigger: deed.Trigger, HoldMilliseconds: 300}
	for _, binding := range task.Bindings {
		if binding.Role == content.RoleTerminal {
			event.Terminal = binding.Object
		} else {
			event.EvidenceObjects = append(event.EvidenceObjects, binding.Object)
		}
	}
	if task.Timed != nil {
		event.MeasuredTicks = task.Timed.StampedTicks
	}
	return event
}

func levelCertify(t *testing.T, engine *Campaign, snapshot Snapshot, id content.DeedID) Snapshot {
	t.Helper()
	snapshot = levelProposal(t, engine, snapshot, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: id}})
	event := levelEvent(t, engine, snapshot, id)
	return levelProposal(t, engine, snapshot, Transition{Certification: &CertificationCandidate{Completed: true, Event: event}})
}

func exitCandidate(t *testing.T, engine *Campaign, id content.LocationID) LevelExitCandidate {
	t.Helper()
	document := engine.levels.levels[id]
	result := LevelExitCandidate{Level: id}
	for _, observationID := range document.Level.Exit.Observations {
		spec := engine.levels.observations[observationID]
		result.Observations = append(result.Observations, ObservationCandidate{ID: spec.ID, Evidence: slices.Clone(spec.Evidence), Scenes: slices.Clone(spec.Scenes)})
	}
	return result
}

func levelAdvance(t *testing.T, engine *Campaign, snapshot Snapshot, document content.LevelDocument) Snapshot {
	t.Helper()
	if document.Level.Boss != "" {
		snapshot = levelProposal(t, engine, snapshot, Transition{Encounter: &EncounterCandidate{Completed: true, Encounter: document.Level.Boss}})
	}
	for _, task := range document.Tasks {
		snapshot = levelCertify(t, engine, snapshot, task.ID)
	}
	if document.Level.Exit.Checkpoint != "" {
		exit := exitCandidate(t, engine, document.Level.ID)
		snapshot = levelProposal(t, engine, snapshot, Transition{LevelExit: &exit})
	}
	return snapshot
}

func routeBefore(t *testing.T, engine *Campaign, set *content.LevelSet, level content.LocationID) Snapshot {
	t.Helper()
	var snapshot Snapshot
	for _, document := range set.Levels {
		if document.Level.ID == level {
			return snapshot
		}
		snapshot = levelAdvance(t, engine, snapshot, document)
	}
	t.Fatalf("level missing: %s", level)
	return Snapshot{}
}

func TestCampaignRequiresLevelContent(t *testing.T) {
	for _, test := range []struct {
		name     string
		manifest *content.Campaign
	}{
		{name: "nil manifest"},
		{name: "missing levels", manifest: &content.Campaign{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := New(t.Context(), test.manifest)

			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("campaign without level content accepted: %v", err)
			}
		})
	}
}

func TestLevelFamiliesAttemptLifecycle(t *testing.T) {
	cases := []struct {
		name  string
		level content.LocationID
		task  content.DeedID
	}{
		{name: "Freight", level: content.LevelLanternQuay, task: content.TaskFreightQuay},
		{name: "Deposit", level: content.LevelBrassStairs, task: content.TaskDepositStairs},
		{name: "Witnessed Act", level: content.LevelTallyLoft, task: content.TaskWitnessLoft},
		{name: "Passage", level: content.LevelPierNine, task: content.TaskPassagePier},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			engine, _, set := levelFixture(t)
			before := routeBefore(t, engine, set, test.level)
			active := levelProposal(t, engine, before, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: test.task}})
			reset := levelProposal(t, engine, active, Transition{Attempt: &AttemptChange{Action: AttemptReset, Deed: test.task}})
			abandoned := levelProposal(t, engine, reset, Transition{Attempt: &AttemptChange{Action: AttemptAbandon, Deed: test.task}})
			reaccepted := levelProposal(t, engine, abandoned, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: test.task}})
			event := levelEvent(t, engine, reaccepted, test.task)
			bad := event
			bad.Terminal = "wrong-terminal"

			_, _, err := engine.Apply(t.Context(), reaccepted, bad)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("invalid evidence: %v", err)
			}
			certified, receipt, err := engine.Apply(t.Context(), reaccepted, event)
			if err != nil {
				t.Fatal(err)
			}

			if before.data.Active != "" || abandoned.data.Active != "" || attemptNumber(reset.data.Attempts, test.task) != 2 || event.Attempt != 3 || certified.data.Active != "" || certified.Credits() != before.Credits()+1 || receipt.Certification.Deed != test.task {
				t.Fatal("attempt lifecycle or receipt")
			}
			repeated, same, err := engine.Apply(t.Context(), certified, event)
			if err != nil || !reflect.DeepEqual(receipt, same) || !reflect.DeepEqual(certified.Data(t.Context()), repeated.Data(t.Context())) {
				t.Fatalf("identical certification: %v", err)
			}
			bad = event
			bad.HoldMilliseconds++
			if _, _, err = engine.Apply(t.Context(), certified, bad); !errors.Is(err, ErrConflict) {
				t.Fatalf("conflicting certification: %v", err)
			}
		})
	}
}

func TestLevelProposalIsolationRetryAndRestore(t *testing.T) {
	engine, _, _ := levelFixture(t)
	var initial Snapshot
	accept := Transition{CampaignID: levelCampaignID, Sequence: 1, Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}}

	proposed, err := engine.Prepare(t.Context(), initial, accept)
	if err != nil {
		t.Fatal(err)
	}

	if initial.data.Active != "" || initial.data.OperationSequence != 0 || proposed.data.Active != content.TaskFreightQuay {
		t.Fatal("proposal was published into input")
	}
	// A lost/failed save leaves the same input available for the exact retry.
	retry, err := engine.Prepare(t.Context(), initial, accept)
	if err != nil || !reflect.DeepEqual(proposed.Data(t.Context()), retry.Data(t.Context())) {
		t.Fatalf("retry: %v", err)
	}
	restored, err := engine.Restore(t.Context(), proposed.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	same, err := engine.Prepare(t.Context(), restored, accept)
	if err != nil || !reflect.DeepEqual(restored.Data(t.Context()), same.Data(t.Context())) {
		t.Fatalf("latest operation replay: %v", err)
	}
	conflict := accept
	conflict.Attempt = &AttemptChange{Action: AttemptAccept, Deed: content.TaskDepositStairs}
	if _, err = engine.Prepare(t.Context(), restored, conflict); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched operation: %v", err)
	}
	state := proposed.Data(t.Context())
	state.Attempts[0].Number++
	if _, err = engine.Restore(t.Context(), state); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched result snapshot: %v", err)
	}
	if _, err = engine.Accept(t.Context(), proposed, content.TaskDepositStairs); !errors.Is(err, ErrBlocked) {
		t.Fatalf("second active ticket: %v", err)
	}
	future := accept
	future.Sequence = 3
	if _, err = engine.Prepare(t.Context(), proposed, future); !errors.Is(err, ErrConflict) {
		t.Fatalf("nonconsecutive request: %v", err)
	}
}

func TestLevelExitAtomicObservationsAndReplay(t *testing.T) {
	engine, _, _ := levelFixture(t)
	snapshot := levelCertify(t, engine, Snapshot{}, content.TaskFreightQuay)
	exit := exitCandidate(t, engine, content.LevelLanternQuay)
	bad := exit
	bad.Observations = cloneObservations(exit.Observations)
	bad.Observations[0].Evidence = []content.EvidenceID{"k02", "k01"}

	_, err := engine.ExitLevel(t.Context(), snapshot, bad)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting exit evidence: %v", err)
	}
	proposal := levelProposal(t, engine, snapshot, Transition{LevelExit: &exit})

	if len(snapshot.data.Observations) != 0 || len(snapshot.data.Checkpoints) != 0 || proposal.data.Level != "brass-stairs" || proposal.data.Anchor != "stairs-start" || len(proposal.data.Checkpoints) != 1 || len(proposal.data.Observations) != 1 || !slices.Equal(proposal.data.Observations[0].Evidence, []content.EvidenceID{"k01", "k02"}) {
		t.Fatal("exit did not atomically include destination and evidence")
	}
	restored, err := engine.Restore(t.Context(), proposal.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := engine.ExitLevel(t.Context(), restored, exit)
	if err != nil || !reflect.DeepEqual(restored.Data(t.Context()), replay.Data(t.Context())) {
		t.Fatalf("checkpoint replay: %v", err)
	}
	observed, err := engine.Observe(t.Context(), restored, exit.Observations[0])
	if err != nil || !reflect.DeepEqual(restored.Data(t.Context()), observed.Data(t.Context())) {
		t.Fatalf("observation replay: %v", err)
	}
	plan, err := engine.RestorePlan(t.Context(), restored)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Location != "brass-stairs" || plan.Anchor != "stairs-start" || len(plan.Receipts) != 1 || len(plan.Observations) != 1 || len(plan.Checkpoints) != 1 || !plan.ClearPartialEvidence {
		t.Fatalf("restoration plan: %+v", plan)
	}
	plan.Observations[0].Evidence[0] = "changed"
	if proposal.data.Observations[0].Evidence[0] != "k01" {
		t.Fatal("restoration plan aliases committed proof")
	}
}

func TestLevelCampaignBossOrderAndSealedEnding(t *testing.T) {
	engine, _, set := levelFixture(t)
	var empty Snapshot

	_, err := engine.DefeatBoss(t.Context(), empty, content.BossRook)
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("early Rook victory: %v", err)
	}

	atGate := routeBefore(t, engine, set, content.LevelCountingHouseGate)
	if _, err = engine.Accept(t.Context(), atGate, content.TaskPassageGate); !errors.Is(err, ErrBlocked) {
		t.Fatalf("Passage before committed boss: %v", err)
	}
	victory := levelProposal(t, engine, atGate, Transition{Encounter: &EncounterCandidate{Completed: true, Encounter: content.BossRook}})
	if len(atGate.data.Defeated) != 0 || len(victory.data.Defeated) != 1 || victory.Credits() != 4 {
		t.Fatal("victory requires a closure deed or grants a receipt")
	}
	postBoss := levelCertify(t, engine, victory, content.TaskPassageGate)
	if postBoss.Credits() != 5 {
		t.Fatal("emergency blocked post-boss Passage")
	}
	beforeClosing := routeBefore(t, engine, set, content.LevelClosingSeal)
	if _, err = engine.Accept(t.Context(), beforeClosing, content.TaskClosingSeal); !errors.Is(err, ErrBlocked) {
		t.Fatalf("closing before interlock victory: %v", err)
	}
	won := levelProposal(t, engine, beforeClosing, Transition{Encounter: &EncounterCandidate{Completed: true, Encounter: content.BossInterlock}})
	final := levelCertify(t, engine, won, content.TaskClosingSeal)
	if final.data.SealedEnding != "ending-dispute-registered" || !final.data.Completed || final.Credits() != 8 || len(final.data.Checkpoints) != 9 || len(final.data.Observations) != 10 {
		t.Fatalf("sealed inventory: %+v", final.data)
	}
	for _, document := range set.Levels {
		if document.Level.ID == content.LevelSutureAnnex || document.Level.ID == content.LevelCountingHouseHall {
			if len(document.Tasks) != 0 || len(missingDurable(nil, []content.CheckpointID{document.Level.Exit.Checkpoint}, final.data)) != 0 {
				t.Fatal("ticket-free checkpoint omitted")
			}
		}
	}
	mutations := []Transition{
		{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}},
		{Attempt: &AttemptChange{Action: AttemptReset, Deed: content.TaskClosingSeal}},
		{Attempt: &AttemptChange{Action: AttemptAbandon, Deed: content.TaskClosingSeal}},
		{Encounter: &EncounterCandidate{Completed: true, Encounter: content.BossInterlock}},
		{Observation: &ObservationCandidate{ID: content.ObservationVaultDeclaration}},
		{Checkpoint: "seal-start"},
		{LevelExit: &LevelExitCandidate{Level: content.LevelVault}},
	}
	for _, mutation := range mutations {
		mutation.CampaignID, mutation.Sequence = levelCampaignID, final.data.OperationSequence+1
		if _, err = engine.Prepare(t.Context(), final, mutation); !errors.Is(err, ErrBlocked) {
			t.Fatalf("sealed mutation: %v", err)
		}
	}
	restored, err := engine.Restore(t.Context(), final.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := engine.RestorePlan(t.Context(), restored)
	if err != nil || plan.SealedEnding != "ending-dispute-registered" || plan.StateKey != content.StateSealed || len(plan.Defeated) != 2 {
		t.Fatalf("sealed restoration: %+v %v", plan, err)
	}
	replay, err := engine.ReplayEnding(t.Context(), restored)
	if err != nil || !replay.ReadOnly || replay.CampaignEnding != "ending-dispute-registered" {
		t.Fatalf("ending replay: %+v %v", replay, err)
	}
}

func TestLevelGateUsesTheSuppliedSnapshot(t *testing.T) {
	engine, _, _ := levelFixture(t)
	active := levelProposal(t, engine, Snapshot{}, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}})
	event := levelEvent(t, engine, active, content.TaskFreightQuay)
	proposal := levelProposal(t, engine, active, Transition{Certification: &CertificationCandidate{Completed: true, Event: event}})

	missing, err := engine.MissingGate(t.Context(), active, "quay-toll")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(missing, []string{"t-freight-quay"}) || active.Credits() != 0 {
		t.Fatal("pending proposal opened committed toll gate")
	}
	missing, err = engine.MissingGate(t.Context(), proposal, "quay-toll")
	if err != nil || len(missing) != 0 {
		t.Fatalf("receipt proposal cannot satisfy toll gate: %v %v", missing, err)
	}
}

func TestLevelTimedEvidenceBoundariesAndRetry(t *testing.T) {
	engine, _, set := levelFixture(t)
	before := routeBefore(t, engine, set, content.LevelTallyLoft)
	active := levelProposal(t, engine, before, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskWitnessLoft}})
	event := levelEvent(t, engine, active, content.TaskWitnessLoft)
	timing := engine.levels.tasks[content.TaskWitnessLoft].Timed
	cases := []struct {
		name     string
		measured int
		wantErr  error
	}{
		{name: "lower boundary", measured: timing.StampedTicks - timing.ToleranceTicks},
		{name: "upper boundary", measured: timing.StampedTicks + timing.ToleranceTicks},
		{name: "too early", measured: timing.StampedTicks - timing.ToleranceTicks - 1, wantErr: ErrBlocked},
		{name: "too late", measured: timing.StampedTicks + timing.ToleranceTicks + 1, wantErr: ErrBlocked},
		{name: "missing interval", measured: 0, wantErr: ErrInvalid},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			trial := event
			trial.MeasuredTicks = test.measured

			result, _, err := engine.Apply(t.Context(), active, trial)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("trial: %v", err)
			}

			if test.wantErr == nil && result.Credits() != before.Credits()+1 {
				t.Fatal("valid equipment test not certified")
			}
			if active.Credits() != before.Credits() || active.data.Active != content.TaskWitnessLoft {
				t.Fatal("trial mutated input attempt")
			}
		})
	}
	reset := levelProposal(t, engine, active, Transition{Attempt: &AttemptChange{Action: AttemptReset, Deed: content.TaskWitnessLoft}})
	retry := levelEvent(t, engine, reset, content.TaskWitnessLoft)
	certified := levelProposal(t, engine, reset, Transition{Certification: &CertificationCandidate{Completed: true, Event: retry}})
	if certified.Credits() != before.Credits()+1 || retry.Attempt != 2 {
		t.Fatal("failed test was not retryable")
	}
}

func TestLevelTypedRequirementsAndRestorationValidation(t *testing.T) {
	engine, _, set := levelFixture(t)
	snapshot := routeBefore(t, engine, set, content.LevelClosingSeal)
	requirements := []content.Prerequisite{
		{Kind: content.PrerequisiteReceipt, ID: "t-freight-quay"},
		{Kind: content.PrerequisiteBoss, ID: "b-rook"},
		{Kind: content.PrerequisiteObservation, ID: "o-vault-documents"},
		{Kind: content.PrerequisiteCheckpoint, ID: "cp-vault-exit"},
	}

	met, err := engine.RequirementsMet(t.Context(), snapshot, requirements)
	if err != nil {
		t.Fatal(err)
	}

	if !met {
		t.Fatal("committed typed prerequisites not available")
	}
	met, err = engine.RequirementsMet(t.Context(), Snapshot{}, requirements)
	if err != nil || met {
		t.Fatalf("empty progress met requirements: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*State)
	}{
		{name: "forged receipt", mutate: func(data *State) { data.Receipts[0].Title = "forged" }},
		{name: "duplicate checkpoint", mutate: func(data *State) { data.Checkpoints = append(data.Checkpoints, data.Checkpoints[0]) }},
		{name: "missing observation", mutate: func(data *State) { data.Observations = data.Observations[1:] }},
		{name: "conflicting destination", mutate: func(data *State) { data.Checkpoints[0].Anchor = "wrong-anchor" }},
		{name: "premature ending", mutate: func(data *State) { data.SealedEnding = content.EndingDisputeRegistered }},
		{name: "receipt before boss", mutate: func(data *State) {
			boss, passage := -1, -1
			for i, fact := range data.Progress {
				if fact.Kind == content.PrerequisiteBoss && fact.ID == "b-rook" {
					boss = i
				}
				if fact.Kind == content.PrerequisiteReceipt && fact.ID == "t-passage-gate" {
					passage = i
				}
			}
			data.Progress[boss], data.Progress[passage] = data.Progress[passage], data.Progress[boss]
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			data := snapshot.Data(t.Context())
			test.mutate(&data)

			err := engine.Validate(t.Context(), Snapshot{data: data})

			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("invalid history accepted: %v", err)
			}
		})
	}
}

func TestLevelExitRollsBackPartialInspectionAndActiveWork(t *testing.T) {
	engine, _, set := levelFixture(t)
	atVault := routeBefore(t, engine, set, content.LevelVault)
	certified := levelCertify(t, engine, atVault, content.TaskWitnessVault)
	exit := exitCandidate(t, engine, content.LevelVault)
	before := certified.Data(t.Context())
	exit.Observations[1].Evidence = nil

	_, err := engine.ExitLevel(t.Context(), certified, exit)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("partial inspection: %v", err)
	}

	if !reflect.DeepEqual(before, certified.Data(t.Context())) {
		t.Fatal("first inspection escaped rejected exit transaction")
	}
	active := levelProposal(t, engine, Snapshot{}, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}})
	quayExit := exitCandidate(t, engine, content.LevelLanternQuay)
	if _, err = engine.ExitLevel(t.Context(), active, quayExit); !errors.Is(err, ErrBlocked) {
		t.Fatalf("exit discarded active work: %v", err)
	}
	if len(active.data.Observations) != 0 || len(active.data.Checkpoints) != 0 {
		t.Fatal("active work rejection persisted evidence")
	}
}

func TestLevelBossPrerequisiteConjunction(t *testing.T) {
	cases := []struct {
		name         string
		boss         content.EncounterID
		level        content.LocationID
		receipts     []content.DeedID
		observations []ObservationRecord
	}{
		{name: "Rook", boss: content.BossRook, level: content.LevelCountingHouseGate, receipts: []content.DeedID{"t-freight-quay", "t-deposit-stairs", "t-witness-loft", "t-passage-pier"}},
		{name: "interlock", boss: content.BossInterlock, level: content.LevelClosingSeal, receipts: []content.DeedID{"t-freight-quay", "t-deposit-stairs", "t-witness-loft", "t-passage-pier", "t-passage-gate", "t-freight-pumps", "t-witness-vault"}, observations: []ObservationRecord{{ID: "o-vault-documents"}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			engine, _, _ := levelFixture(t)
			// This policy helper consumes prerequisite facts; public restoration
			// separately checks the full receipt and observation payloads.
			data := State{Level: test.level, Observations: test.observations, Checkpoints: []CheckpointRecord{{ID: "cp-vault-exit"}}}
			for _, id := range test.receipts {
				data.Receipts = append(data.Receipts, Receipt{Certification: Certification{Deed: id}})
			}

			result, err := engine.defeatLevelBoss(t.Context(), Snapshot{data: data}, test.boss)
			if err != nil {
				t.Fatal(err)
			}

			if !has(result.data.Defeated, test.boss) || len(result.data.Receipts) != len(data.Receipts) || len(data.Defeated) != 0 {
				t.Fatal("victory did not remain a private, independent boss fact")
			}
			for i, id := range test.receipts {
				t.Run("missing-"+string(id), func(t *testing.T) {
					missing := data
					missing.Receipts = append(slices.Clone(data.Receipts[:i]), data.Receipts[i+1:]...)

					_, err := engine.defeatLevelBoss(t.Context(), Snapshot{data: missing}, test.boss)

					if !errors.Is(err, ErrBlocked) {
						t.Fatalf("missing receipt accepted: %v", err)
					}
				})
			}
			if len(test.observations) != 0 {
				missing := data
				missing.Observations = nil
				if _, err = engine.defeatLevelBoss(t.Context(), Snapshot{data: missing}, test.boss); !errors.Is(err, ErrBlocked) {
					t.Fatalf("interlock without documents: %v", err)
				}
			}
		})
	}
}

func TestLevelIncrementalDestinationSurvivesRestart(t *testing.T) {
	set, err := content.LoadLevels(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}
	set.Levels, set.Bosses = set.Levels[:1], nil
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
	engine, err := New(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	certified := levelCertify(t, engine, Snapshot{}, content.TaskFreightQuay)
	exit := exitCandidate(t, engine, content.LevelLanternQuay)
	proposal := levelProposal(t, engine, certified, Transition{LevelExit: &exit})

	restored, err := engine.Restore(t.Context(), proposal.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	plan, err := engine.RestorePlan(t.Context(), restored)
	if err != nil || plan.Location != "brass-stairs" || plan.Anchor != "stairs-start" || len(plan.Observations) != 1 || len(plan.Checkpoints) != 1 {
		t.Fatalf("absent destination lost committed proof: %+v %v", plan, err)
	}
}

func TestCampaignSnapshotContainsOnlyDurableLevelFacts(t *testing.T) {
	engine, _, set := levelFixture(t)
	before := routeBefore(t, engine, set, content.LevelClosingSeal)
	final := levelAdvance(t, engine, before, set.Levels[len(set.Levels)-1])

	encoded, err := json.Marshal(final.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage
	if err = json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	want := []string{"active", "anchor", "attempts", "campaign_id", "checkpoints", "completed", "defeated", "latest_operation", "level", "observations", "operation_sequence", "progress", "receipts", "sealed_ending"}
	if !slices.Equal(keys, want) {
		t.Fatalf("snapshot has non-level state or lost durable facts: %v", keys)
	}
}

func TestLevelOperationRequiresOneAction(t *testing.T) {
	engine, _, _ := levelFixture(t)
	for _, test := range []struct {
		name       string
		transition Transition
	}{
		{name: "empty"},
		{name: "two actions", transition: Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}, Checkpoint: "quay-start"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			transition := test.transition
			transition.CampaignID, transition.Sequence = levelCampaignID, 1

			_, err := engine.Prepare(t.Context(), Snapshot{}, transition)

			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("ambiguous operation accepted: %v", err)
			}
		})
	}
}

func TestLevelOperationMetadataValidation(t *testing.T) {
	engine, _, _ := levelFixture(t)
	active := levelProposal(t, engine, Snapshot{}, Transition{Attempt: &AttemptChange{Action: AttemptAccept, Deed: content.TaskFreightQuay}})
	for _, test := range []struct {
		name   string
		mutate func(*State)
	}{
		{name: "missing operation", mutate: func(data *State) { data.LatestOperation = nil }},
		{name: "missing sequence", mutate: func(data *State) { data.OperationSequence = 0 }},
		{name: "wrong campaign", mutate: func(data *State) { data.CampaignID = "invalid" }},
		{name: "wrong record sequence", mutate: func(data *State) { data.LatestOperation.Sequence++ }},
		{name: "invalid request digest", mutate: func(data *State) { data.LatestOperation.Digest = "invalid" }},
		{name: "invalid result digest", mutate: func(data *State) { data.LatestOperation.ResultDigest = "invalid" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := active.Data(t.Context())
			test.mutate(&data)

			_, err := engine.Restore(t.Context(), data)

			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("invalid operation metadata accepted: %v", err)
			}
		})
	}
}

func TestLevelTicketFreeCheckpointRestart(t *testing.T) {
	for _, id := range []content.LocationID{content.LevelSutureAnnex, content.LevelCountingHouseHall} {
		t.Run(string(id), func(t *testing.T) {
			engine, _, set := levelFixture(t)
			before := routeBefore(t, engine, set, id)
			exit := exitCandidate(t, engine, id)
			proposal := levelProposal(t, engine, before, Transition{LevelExit: &exit})

			restored, err := engine.Restore(t.Context(), proposal.Data(t.Context()))
			if err != nil {
				t.Fatal(err)
			}

			if restored.Credits() != before.Credits() || len(restored.data.Checkpoints) != len(before.data.Checkpoints)+1 || len(restored.data.Observations) != len(before.data.Observations)+1 {
				t.Fatal("ticket-free checkpoint lost progress or granted a receipt")
			}
			repeated, err := engine.ExitLevel(t.Context(), restored, exit)
			if err != nil || !reflect.DeepEqual(restored.Data(t.Context()), repeated.Data(t.Context())) {
				t.Fatalf("restart duplicated checkpoint: %v", err)
			}
		})
	}
}
