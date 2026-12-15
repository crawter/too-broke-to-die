// Copyright (C) 2026 crawter
// All rights reserved.

package persistence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestRegrownSaveSocketMasksAcrossExitAndRestart(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	for _, test := range []struct {
		name string
		mask uint8
	}{
		{name: "original sockets", mask: 0},
		{name: "left arm", mask: 1},
		{name: "right arm", mask: 2},
		{name: "both arms", mask: 3},
		{name: "left leg", mask: 4},
		{name: "left sockets", mask: 5},
		{name: "right arm left leg", mask: 6},
		{name: "both arms left leg", mask: 7},
		{name: "right leg", mask: 8},
		{name: "left arm right leg", mask: 9},
		{name: "right sockets", mask: 10},
		{name: "both arms right leg", mask: 11},
		{name: "both legs", mask: 12},
		{name: "left arm both legs", mask: 13},
		{name: "right arm both legs", mask: 14},
		{name: "all sockets", mask: 15},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, files, base := levelRevisionStore(t, codec)
			checkpoint := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Checkpoint: "quay-start", Regrown: &test.mask})
			base = commitLevelStep(t, store, base, checkpoint)
			task := set.Levels[0].Tasks[0]
			accept := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: task.ID}})
			base = commitLevelStep(t, store, base, accept)
			event := levelSaveCertification(t, base.Snapshot, task)
			certify := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Certification: &campaign.CertificationCandidate{Completed: true, Event: event}})
			base = commitLevelStep(t, store, base, certify)
			exit := levelSaveExit(t, set.Levels[0])
			proposal := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{LevelExit: &exit})

			committed := commitLevelStep(t, store, base, proposal)
			_, restored := restartLevelRevisions(t, files, codec)
			plan, err := service.RestorePlan(t.Context(), restored.Snapshot)
			if err != nil {
				t.Fatal(err)
			}
			encoded, _ := encode(t, codec, restored)

			if restored.Snapshot.Data(t.Context()).Regrown != test.mask || plan.Regrown != test.mask || plan.Limbs != 4 {
				t.Fatalf("socket identity lost: saved %d, restored %d, plan %+v", test.mask, restored.Snapshot.Data(t.Context()).Regrown, plan)
			}
			if !sameRevision(committed, restored) || plan.Location != content.LevelBrassStairs || len(plan.Receipts) != 1 || len(plan.Checkpoints) != 1 {
				t.Fatalf("mask did not travel with committed exit: %+v", plan)
			}
			if test.mask == 0 {
				if bytes.Contains(encoded, []byte(`"regrown"`)) {
					t.Fatal("zero mask was not omitted")
				}
			} else if !bytes.Contains(encoded, []byte(fmt.Sprintf(`"regrown":%d`, test.mask))) {
				t.Fatal("nonzero mask missing from wire state")
			}
		})
	}
}

func TestRegrownSaveFailureExactAcknowledgmentAndRetry(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	for _, test := range []struct {
		stage  string
		cancel bool
	}{
		{stage: "create"},
		{stage: "partial"},
		{stage: "sync"},
		{stage: "temporary validation"},
		{stage: "replacement"},
		{stage: "rename flush"},
		{stage: "installed sync"},
		{stage: "directory flush"},
		{stage: "installed validation"},
		{stage: "acknowledgment"},
		{stage: "canceled acknowledgment", cancel: true},
	} {
		t.Run(test.stage, func(t *testing.T) {
			store, files, initial := levelRevisionStore(t, codec)
			first := levelSaveProposal(t, service, initial.Snapshot, campaign.Transition{Checkpoint: "quay-start", Regrown: new(uint8(1))})
			base := commitLevelStep(t, store, initial, first)
			task := set.Levels[0].Tasks[0]
			accept := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: task.ID}})
			base = commitLevelStep(t, store, base, accept)
			event := levelSaveCertification(t, base.Snapshot, task)
			certify := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Certification: &campaign.CertificationCandidate{Completed: true, Event: event}})
			base = commitLevelStep(t, store, base, certify)
			exit := levelSaveExit(t, set.Levels[0])
			leave := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{LevelExit: &exit})
			base = commitLevelStep(t, store, base, leave)
			proposal := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Checkpoint: "stairs-start", Regrown: new(uint8(8))})
			other := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Checkpoint: "stairs-start", Regrown: new(uint8(4))})
			clear := levelSaveProposal(t, service, proposal.snapshot, campaign.Transition{Checkpoint: "stairs-start", Regrown: new(uint8(0))})
			commitCtx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			if test.cancel {
				store.ack = func() error {
					cancel()
					return context.Canceled
				}
			}
			files.installed, files.stage = false, test.stage

			failed, failureErr := store.Commit(commitCtx, base.Number, base.PayloadDigest, proposal.operation, proposal.snapshot)
			mismatch, mismatchErr := store.Commit(t.Context(), base.Number, base.PayloadDigest, proposal.operation, other.snapshot)
			pending, pendingErr := store.Inspect(t.Context())
			restarted, loaded := restartLevelRevisions(t, files, codec)
			plan, err := service.RestorePlan(t.Context(), loaded.Snapshot)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := restarted.Commit(t.Context(), base.Number, base.PayloadDigest, proposal.operation, proposal.snapshot)
			if err != nil {
				t.Fatal(err)
			}
			_, acknowledged := restartLevelRevisions(t, files, codec)
			restartMismatch, restartMismatchErr := restarted.Commit(t.Context(), base.Number, base.PayloadDigest, proposal.operation, other.snapshot)
			files.installed, files.stage = true, "installed sync"
			reconfirmation, reconfirmationErr := restarted.Commit(t.Context(), base.Number, base.PayloadDigest, proposal.operation, proposal.snapshot)
			_, stillAcknowledged := restartLevelRevisions(t, files, codec)
			repeated, err := restarted.Commit(t.Context(), base.Number, base.PayloadDigest, proposal.operation, proposal.snapshot)
			if err != nil {
				t.Fatal(err)
			}
			cleared, err := restarted.Commit(t.Context(), saved.Revision.Number, saved.PayloadDigest, clear.operation, clear.snapshot)
			if err != nil {
				t.Fatal(err)
			}
			_, restored := restartLevelRevisions(t, files, codec)
			encoded, _ := encode(t, codec, restored)

			if failureErr == nil || failed.Status != session.StorageAmbiguous || failed.Revision.CampaignID != "" || failed.PayloadDigest == "" {
				t.Fatalf("failed save acknowledged a mask: %+v, %v", failed, failureErr)
			}
			if test.cancel && !errors.Is(failureErr, context.Canceled) {
				t.Fatalf("cancellation cause lost: %v", failureErr)
			}
			if pendingErr != nil || !pending.Pending || pending.Slots[0].Revision.CampaignID != "" || pending.Slots[1].Revision.CampaignID != "" {
				t.Fatalf("failed proposal was exposed instead of kept pending: %+v, %v", pending, pendingErr)
			}
			if !errors.Is(mismatchErr, session.StorageConflict) || mismatch.Status != session.StorageConflicting || mismatch.Revision.CampaignID != "" {
				t.Fatalf("different mask acknowledged while pending: %+v, %v", mismatch, mismatchErr)
			}
			if !sameRevision(base, loaded) || plan.Regrown != 1 || base.Snapshot.Data(t.Context()).Regrown != 1 || plan.Location != content.LevelBrassStairs || len(plan.Receipts) != 1 || len(plan.Checkpoints) != 1 {
				t.Fatalf("failed save replaced acknowledged tint or committed progress: %+v", plan)
			}
			if saved.Status != session.StorageSucceeded || saved.PayloadDigest != failed.PayloadDigest || !sameRevision(saved.Revision, acknowledged) || acknowledged.Snapshot.Data(t.Context()).Regrown != 8 {
				t.Fatal("exact mask retry changed the proposal or failed to persist its acknowledgment")
			}
			if !errors.Is(restartMismatchErr, session.StorageConflict) || restartMismatch.Status != session.StorageConflicting || restartMismatch.Revision.CampaignID != "" {
				t.Fatalf("restart acknowledged a different mask: %+v, %v", restartMismatch, restartMismatchErr)
			}
			if !errors.Is(reconfirmationErr, errInjected) || reconfirmation.Status != session.StorageAmbiguous || reconfirmation.Revision.CampaignID != "" || !sameRevision(acknowledged, stillAcknowledged) {
				t.Fatal("failed reconfirmation rolled back acknowledged progress")
			}
			if repeated.Status != session.StorageSucceeded || !sameRevision(saved.Revision, repeated.Revision) || repeated.Revision.Snapshot.Credits() != 1 || len(repeated.Revision.Snapshot.Data(t.Context()).Checkpoints) != 1 {
				t.Fatal("retry duplicated committed progress")
			}
			if cleared.Status != session.StorageSucceeded || !sameRevision(cleared.Revision, restored) || restored.Snapshot.Data(t.Context()).Regrown != 0 || bytes.Contains(encoded, []byte(`"regrown"`)) {
				t.Fatal("explicit zero did not durably clear and omit the mask")
			}
		})
	}
}

func TestRegrownSaveRejectsDifferentStagedMask(t *testing.T) {
	codec, service, _, _ := levelSaveFixture(t)
	store, files, initial := levelRevisionStore(t, codec)
	proposal := levelSaveProposal(t, service, initial.Snapshot, campaign.Transition{Checkpoint: "quay-start", Regrown: new(uint8(1))})
	other := levelSaveProposal(t, service, initial.Snapshot, campaign.Transition{Checkpoint: "quay-start", Regrown: new(uint8(8))})
	alternate := levelSaveRevision(codec, other.snapshot, []session.OperationID{proposal.operation})
	alternate.Metadata = initial.Metadata
	staged, _ := encode(t, codec, alternate)
	store.files = &swappedFiles{revisionFiles: files, replacement: staged}

	failed, failureErr := store.Commit(t.Context(), initial.Number, initial.PayloadDigest, proposal.operation, proposal.snapshot)
	_, loaded := restartLevelRevisions(t, files, codec)
	saved, err := store.Commit(t.Context(), initial.Number, initial.PayloadDigest, proposal.operation, proposal.snapshot)
	if err != nil {
		t.Fatal(err)
	}
	_, restored := restartLevelRevisions(t, files, codec)

	if failureErr == nil || failed.Status != session.StorageAmbiguous || failed.Revision.CampaignID != "" {
		t.Fatalf("different valid staged mask acknowledged: %+v, %v", failed, failureErr)
	}
	if saved.Status != session.StorageSucceeded || loaded.Snapshot.Data(t.Context()).Regrown != 0 || loaded.Number != 0 || saved.PayloadDigest != failed.PayloadDigest || !sameRevision(saved.Revision, restored) || restored.Snapshot.Data(t.Context()).Regrown != 1 {
		t.Fatal("staged substitution published the wrong mask or prevented exact retry")
	}
}

func TestRegrownSaveRejectsAlteredOrInvalidMask(t *testing.T) {
	codec, service, _, _ := levelSaveFixture(t)
	proposal := levelSaveProposal(t, service, campaign.Snapshot{}, campaign.Transition{Checkpoint: "quay-start", Regrown: new(uint8(1))})
	encoded, _ := encode(t, codec, levelSaveRevision(codec, proposal.snapshot, []session.OperationID{proposal.operation}))
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		value string
	}{
		{name: "changed socket", value: `2`},
		{name: "cleared without operation", value: `0`},
		{name: "outside socket bits", value: `16`},
		{name: "overflow", value: `256`},
		{name: "negative", value: `-1`},
		{name: "fraction", value: `1.5`},
		{name: "string", value: `"1"`},
		{name: "null", value: `null`},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := bytes.Replace(env.Payload, []byte(`"regrown":1`), []byte(`"regrown":`+test.value), 1)
			if bytes.Equal(body, env.Payload) {
				t.Fatal("fixture did not change mask")
			}
			damaged := rawEnvelope(t, encoded, body)

			decoded, err := codec.Decode(t.Context(), damaged)

			if !errors.Is(err, session.SaveCorrupt) || decoded.CampaignID != "" {
				t.Fatalf("invalid mask or result digest accepted: %+v, %v", decoded, err)
			}
		})
	}
}

func TestRegrownLegacySaveOperationDigestsUnchanged(t *testing.T) {
	codec, service, _, _ := levelSaveFixture(t)
	const stateJSON = `{"receipts":[],"attempts":[{"deed":"t-freight-quay","number":1}],"active":"t-freight-quay","defeated":null,"campaign_id":"01234567-89ab-4cde-8fab-0123456789ab","operation_sequence":1,"anchor":"quay-start","completed":false}`
	const requestJSON = `{"campaign_id":"01234567-89ab-4cde-8fab-0123456789ab","sequence":1,"attempt":{"action":"accept","deed":"t-freight-quay"}}`
	requestSum := sha256.Sum256([]byte(requestJSON))
	resultSum := sha256.Sum256([]byte(stateJSON))
	digest, resultDigest := hex.EncodeToString(requestSum[:]), hex.EncodeToString(resultSum[:])
	var state campaign.State
	if err := json.Unmarshal([]byte(stateJSON), &state); err != nil {
		t.Fatal(err)
	}
	state.LatestOperation = &campaign.OperationRecord{Sequence: 1, Digest: digest, ResultDigest: resultDigest}
	snapshot, err := service.Restore(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	operation := session.OperationID{Event: "accepted-freight", Sequence: 1}
	encoded, _ := encode(t, codec, levelSaveRevision(codec, snapshot, []session.OperationID{operation}))
	legacy := schemaTwoProductSave(t, encoded)

	decoded, err := codec.Decode(t.Context(), legacy)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := service.Prepare(t.Context(), decoded.Snapshot, campaign.Transition{CampaignID: testCampaignID, Sequence: 1, Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: content.TaskFreightQuay}})
	if err != nil {
		t.Fatal(err)
	}
	canonical := decoded.Snapshot.Data(t.Context())
	record := canonical.LatestOperation
	canonical.LatestOperation = nil
	data, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}

	if record == nil {
		t.Fatal("legacy operation record was lost")
	}
	if bytes.Contains(legacy, []byte(`"regrown"`)) || string(data) != stateJSON || record.Digest != digest || record.ResultDigest != resultDigest || decoded.Snapshot.Data(t.Context()).Regrown != 0 {
		t.Fatal("legacy wire state or operation digests changed")
	}
	if !reflect.DeepEqual(replayed.Data(t.Context()), decoded.Snapshot.Data(t.Context())) {
		t.Fatal("legacy operation could not replay unchanged")
	}
}
