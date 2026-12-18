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
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/session"
)

var _ revisionFiles = (*swappedFiles)(nil)

// swappedFiles substitutes a valid but different staged revision, exercising
// proposal comparison independently of checksum and semantic validation.
type swappedFiles struct {
	revisionFiles
	replacement []byte
}

func (files *swappedFiles) ReadFile(ctx context.Context, name string, max int64) ([]byte, error) {
	if files.replacement != nil && strings.HasPrefix(filepath.Base(name), ".tmp-") {
		data := files.replacement
		files.replacement = nil
		return data, nil
	}
	return files.revisionFiles.ReadFile(ctx, name, max)
}

type levelSaveStep struct {
	transition campaign.Transition
	snapshot   campaign.Snapshot
	operation  session.OperationID
}

func levelSaveFixture(t *testing.T) (*Codec, *campaign.Campaign, *content.Campaign, *content.LevelSet) {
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
	service, err := campaign.New(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	current := Compatibility{ProductVersion: "the-last-receipt-test", ContentVersion: content.ProductContentVersion, ManifestDigest: strings.Repeat("a", 64)}
	codec, err := NewLevelCodec(t.Context(), service, manifest, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	return codec, service, manifest, set
}

func levelSaveProposal(t *testing.T, service *campaign.Campaign, before campaign.Snapshot, transition campaign.Transition) levelSaveStep {
	t.Helper()
	transition.CampaignID = testCampaignID
	transition.Sequence = before.Data(t.Context()).OperationSequence + 1
	snapshot, err := service.Prepare(t.Context(), before, transition)
	if err != nil {
		t.Fatal(err)
	}
	return levelSaveStep{transition: transition, snapshot: snapshot, operation: session.OperationID{Event: fmt.Sprintf("level-operation-%d", transition.Sequence), Sequence: transition.Sequence}}
}

func levelSaveCertification(t *testing.T, snapshot campaign.Snapshot, task content.TaskSpec) campaign.Certification {
	t.Helper()
	event := campaign.Certification{Deed: task.ID, Evidence: string(task.Evidence), Trigger: string(task.ReceiptText), HoldMilliseconds: 300}
	for _, attempt := range snapshot.Data(t.Context()).Attempts {
		if attempt.Deed == task.ID {
			event.Attempt = attempt.Number
		}
	}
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

func levelSaveExit(t *testing.T, document content.LevelDocument) campaign.LevelExitCandidate {
	t.Helper()
	candidate := campaign.LevelExitCandidate{Level: document.Level.ID}
	for _, id := range document.Level.Exit.Observations {
		found := false
		for _, observation := range document.Observations {
			if observation.ID == id {
				candidate.Observations = append(candidate.Observations, campaign.ObservationCandidate{ID: id, Evidence: slices.Clone(observation.Evidence), Scenes: slices.Clone(observation.Scenes)})
				found = true
			}
		}
		if !found {
			t.Fatalf("missing inspection %s", id)
		}
	}
	return candidate
}

// levelSaveRoute supplies aggregate proposals, not a simulation playthrough.
func levelSaveRoute(t *testing.T, service *campaign.Campaign, set *content.LevelSet) []levelSaveStep {
	t.Helper()
	var snapshot campaign.Snapshot
	var steps []levelSaveStep
	add := func(transition campaign.Transition) {
		step := levelSaveProposal(t, service, snapshot, transition)
		steps = append(steps, step)
		snapshot = step.snapshot
	}
	for _, document := range set.Levels {
		if document.Level.Boss != "" {
			add(campaign.Transition{Encounter: &campaign.EncounterCandidate{Completed: true, Encounter: document.Level.Boss}})
		}
		for _, task := range document.Tasks {
			add(campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: task.ID}})
			if task.ID == content.TaskFreightQuay {
				add(campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptReset, Deed: task.ID}})
				add(campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptAbandon, Deed: task.ID}})
				add(campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: task.ID}})
			}
			event := levelSaveCertification(t, snapshot, task)
			add(campaign.Transition{Certification: &campaign.CertificationCandidate{Completed: true, Event: event}})
		}
		if document.Level.Exit.Checkpoint != "" {
			exit := levelSaveExit(t, document)
			if document.Level.ID == content.LevelVault {
				observation := exit.Observations[0]
				add(campaign.Transition{Observation: &observation})
			}
			add(campaign.Transition{LevelExit: &exit})
		}
	}
	return steps
}

func levelSaveRevision(codec *Codec, snapshot campaign.Snapshot, operations []session.OperationID) Revision {
	value := Revision{CampaignID: testCampaignID, Number: uint64(len(operations)), Compatibility: codec.current, Snapshot: snapshot, Operations: slices.Clone(operations), Metadata: Metadata{LastWriteUTC: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC), BuildDescription: "level persistence test"}}
	if len(operations) != 0 {
		value.Operation = operations[len(operations)-1]
	}
	return value
}

// schemaTwoProductSave supplies the empty wire fields emitted by the product's
// schema-2 writer. Its fields are specified independently of persistence DTOs.
func schemaTwoProductSave(t *testing.T, encoded []byte) []byte {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(env.Payload, &body); err != nil {
		t.Fatal(err)
	}
	for object, fields := range map[string]map[string]json.RawMessage{
		"recovery": {"scene_entry": json.RawMessage(`""`)},
		"order": {
			"consequences":     json.RawMessage(`null`),
			"emergencies":      json.RawMessage(`null`),
			"encounter_events": json.RawMessage(`null`),
			"incidents":        json.RawMessage(`null`),
			"critical_items":   json.RawMessage(`null`),
		},
	} {
		var record map[string]json.RawMessage
		if err := json.Unmarshal(body[object], &record); err != nil {
			t.Fatal(err)
		}
		for key, value := range fields {
			record[key] = value
		}
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		body[object] = data
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return rawEnvelope(t, encoded, data)
}

func TestLevelSaveSchemaTwoRestartAndAcknowledgment(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	steps := levelSaveRoute(t, service, set)
	revisions := []Revision{levelSaveRevision(codec, campaign.Snapshot{}, nil)}
	var operations []session.OperationID
	for _, step := range steps {
		operations = append(operations, step.operation)
		revisions = append(revisions, levelSaveRevision(codec, step.snapshot, operations))
		if step.transition.LevelExit != nil {
			break
		}
	}

	for index, revision := range revisions {
		t.Run(fmt.Sprintf("revision-%d", revision.Number), func(t *testing.T) {
			store, files, _ := levelRevisionStore(t, codec)
			encoded, _ := encode(t, codec, revision)
			installed := schemaTwoProductSave(t, encoded)
			previous := revision
			if index > 0 {
				previous = revisions[index-1]
			}
			previousBytes, _ := encode(t, codec, previous)
			previousBytes = schemaTwoProductSave(t, previousBytes)
			var previousEnvelope envelope
			if err := json.Unmarshal(previousBytes, &previousEnvelope); err != nil {
				t.Fatal(err)
			}
			slots := [][]byte{previousBytes, installed}
			for slot, data := range slots {
				temp, err := files.WriteTemp(t.Context(), store.dir, data, MaxRevisionBytes)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = files.ReplaceFile(t.Context(), temp, store.slotName(slot)); err != nil {
					t.Fatal(err)
				}
			}

			restarted, loaded := restartLevelRevisions(t, files, codec)
			plan, err := service.RestorePlan(t.Context(), loaded.Snapshot)
			if err != nil {
				t.Fatal(err)
			}

			if loaded.Number != revision.Number || loaded.Operation != revision.Operation || !slices.Equal(loaded.Operations, revision.Operations) || !reflect.DeepEqual(loaded.Snapshot.Data(t.Context()), revision.Snapshot.Data(t.Context())) {
				t.Fatal("restart changed committed progress or operation history")
			}
			if index == len(revisions)-1 && (plan.Location != "brass-stairs" || plan.Anchor != "stairs-start" || len(plan.Receipts) != 1 || len(plan.Observations) != 1 || len(plan.Checkpoints) != 1) {
				t.Fatalf("exit proof and recovery destination were not restored together: %+v", plan)
			}
			if index > 0 {
				other := levelSaveProposal(t, service, previous.Snapshot, campaign.Transition{Checkpoint: "quay-out"})
				conflict, conflictErr := restarted.Commit(t.Context(), previous.Number, previousEnvelope.PayloadDigest, revision.Operation, other.snapshot)
				if !errors.Is(conflictErr, session.StorageConflict) || conflict.Status != session.StorageConflicting || conflict.Revision.CampaignID != "" {
					t.Fatalf("different proposal acknowledged after restart: %+v, %v", conflict, conflictErr)
				}
				files.stage = "installed sync"
				failed, failedErr := restarted.Commit(t.Context(), previous.Number, previousEnvelope.PayloadDigest, revision.Operation, revision.Snapshot)
				if !errors.Is(failedErr, errInjected) || failed.Status != session.StorageAmbiguous || failed.PayloadDigest != loaded.PayloadDigest || failed.Revision.CampaignID != "" {
					t.Fatalf("failed acknowledgment published progress: %+v, %v", failed, failedErr)
				}
				conflict, conflictErr = restarted.Commit(t.Context(), previous.Number, previousEnvelope.PayloadDigest, revision.Operation, other.snapshot)
				if !errors.Is(conflictErr, session.StorageConflict) || conflict.Status != session.StorageConflicting || conflict.Revision.CampaignID != "" {
					t.Fatalf("different pending proposal acknowledged: %+v, %v", conflict, conflictErr)
				}
				replayed, replayErr := restarted.Commit(t.Context(), previous.Number, previousEnvelope.PayloadDigest, revision.Operation, revision.Snapshot)
				if replayErr != nil || replayed.Status != session.StorageSucceeded || !sameRevision(loaded, replayed.Revision) {
					t.Fatalf("exact saved proposal could not be acknowledged: %+v, %v", replayed, replayErr)
				}
			}
			for slot, expected := range slots {
				data, readErr := files.ReadFile(t.Context(), store.slotName(slot), MaxRevisionBytes)
				if readErr != nil || !bytes.Equal(data, expected) {
					t.Fatalf("restart or acknowledgment rewrote saved bytes: %v", readErr)
				}
			}
			var nextAnchor content.AnchorID
			switch plan.Location {
			case content.LevelLanternQuay:
				nextAnchor = "quay-out"
			case content.LevelBrassStairs:
				nextAnchor = "stairs-out"
			default:
				t.Fatalf("unexpected recovery level %s", plan.Location)
			}
			next := levelSaveProposal(t, service, loaded.Snapshot, campaign.Transition{Checkpoint: nextAnchor})
			if next.snapshot.Data(t.Context()).OperationSequence != loaded.Snapshot.Data(t.Context()).OperationSequence+1 {
				t.Fatal("continuation did not prepare a new checkpoint operation")
			}
			committed := commitLevelStep(t, restarted, loaded, next)
			_, restored := restartLevelRevisions(t, files, codec)
			if !sameRevision(committed, restored) || restored.Snapshot.Data(t.Context()).Anchor != nextAnchor {
				t.Fatal("could not continue from the schema-2 save")
			}
		})
	}
}

func TestLevelSaveSchemaTwoReservedOrdering(t *testing.T) {
	codec, _, _, _ := levelSaveFixture(t)
	encoded, _ := encode(t, codec, levelSaveRevision(codec, campaign.Snapshot{}, nil))
	encoded = schemaTwoProductSave(t, encoded)
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"consequences", "emergencies", "encounter_events", "incidents", "critical_items"} {
		for _, test := range []struct {
			name  string
			value string
			valid bool
		}{
			{name: "empty array", value: `[]`, valid: true},
			{name: "populated array", value: `[0]`, valid: false},
			{name: "wrong type", value: `"invalid"`, valid: false},
			{name: "fractional index", value: `[0.5]`, valid: false},
		} {
			t.Run(field+"/"+test.name, func(t *testing.T) {
				body := bytes.Replace(env.Payload, []byte(`"`+field+`":null`), []byte(`"`+field+`":`+test.value), 1)
				if bytes.Equal(body, env.Payload) {
					t.Fatal("fixture did not change the reserved field")
				}
				data := rawEnvelope(t, encoded, body)

				decoded, err := codec.Decode(t.Context(), data)

				if test.valid {
					if err != nil || decoded.CampaignID != testCampaignID {
						t.Fatalf("empty compatibility field rejected: %v", err)
					}
				} else if !errors.Is(err, session.SaveCorrupt) || decoded.CampaignID != "" {
					t.Fatalf("invalid reserved field accepted: %+v, %v", decoded, err)
				}
			})
		}
	}
}

func TestLevelSaveRoundTripAndExactReplay(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	steps := levelSaveRoute(t, service, set)
	var operations []session.OperationID
	var restored Revision

	for _, step := range steps {
		operations = append(operations, step.operation)
		before := step.snapshot.Data(t.Context())
		encoded, written := encode(t, codec, levelSaveRevision(codec, step.snapshot, operations))
		decoded, err := codec.Decode(t.Context(), encoded)
		if err != nil {
			t.Fatal(err)
		}
		replayed, err := service.Prepare(t.Context(), decoded.Snapshot, step.transition)
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(before, decoded.Snapshot.Data(t.Context())) || !reflect.DeepEqual(before, replayed.Data(t.Context())) || !reflect.DeepEqual(before, step.snapshot.Data(t.Context())) || !sameRevision(written, decoded) || !slices.Equal(operations, decoded.Operations) {
			t.Fatalf("snapshot or retry identity changed at operation %d", step.operation.Sequence)
		}
		if step.transition.LevelExit != nil {
			exited, exitErr := service.ExitLevel(t.Context(), decoded.Snapshot, *step.transition.LevelExit)
			if exitErr != nil || !reflect.DeepEqual(before, exited.Data(t.Context())) {
				t.Fatalf("checkpoint duplicated on replay: %v", exitErr)
			}
		}
		if step.transition.Certification != nil {
			repeated, receipt, repeatErr := service.Apply(t.Context(), decoded.Snapshot, step.transition.Certification.Event)
			if repeatErr != nil || repeated.Credits() != decoded.Snapshot.Credits() || !reflect.DeepEqual(receipt, before.Receipts[len(before.Receipts)-1]) {
				t.Fatalf("receipt duplicated or changed on replay: %v", repeatErr)
			}
		}
		restored = decoded
	}
	state := restored.Snapshot.Data(t.Context())
	if state.SealedEnding != "ending-dispute-registered" || !state.Completed || len(state.Receipts) != 8 || len(state.Observations) != 10 || len(state.Checkpoints) != 9 || !slices.Equal(state.Defeated, []content.EncounterID{"b-rook", "b-interlock"}) || state.Receipts[0].Certification.Attempt != 3 {
		t.Fatalf("restored inventory: %+v", state)
	}
	plan, err := service.RestorePlan(t.Context(), restored.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Location != "closing-seal" || plan.SealedEnding != "ending-dispute-registered" || !plan.ClearPartialEvidence {
		t.Fatalf("sealed restoration: %+v", plan)
	}
}

func TestLevelSaveRejectsDamagedCampaignState(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	steps := levelSaveRoute(t, service, set)
	operations := make([]session.OperationID, 0, len(steps))
	for _, step := range steps {
		operations = append(operations, step.operation)
	}
	encoded, _ := encode(t, codec, levelSaveRevision(codec, steps[len(steps)-1].snapshot, operations))
	cases := []struct {
		name   string
		change func(*payload)
	}{
		{name: "duplicate observation", change: func(value *payload) {
			value.State.Observations = append(value.State.Observations, value.State.Observations[0])
		}},
		{name: "changed evidence", change: func(value *payload) { value.State.Observations[0].Evidence[0] = "k17" }},
		{name: "changed inspection", change: func(value *payload) { value.State.Observations[0].Scenes[0] = "unknown-inspection" }},
		{name: "duplicate checkpoint", change: func(value *payload) {
			value.State.Checkpoints = append(value.State.Checkpoints, value.State.Checkpoints[0])
		}},
		{name: "forged destination", change: func(value *payload) { value.State.Checkpoints[0].NextLevel = content.LevelVault }},
		{name: "forged anchor", change: func(value *payload) { value.State.Checkpoints[0].Anchor = "vault-start" }},
		{name: "missing boss", change: func(value *payload) { value.State.Defeated = nil; value.Order.Defeated = nil }},
		{name: "unknown boss", change: func(value *payload) { value.State.Defeated[0] = "unknown-boss" }},
		{name: "reordered progress", change: func(value *payload) { slices.Reverse(value.State.Progress) }},
		{name: "missing closing", change: func(value *payload) { value.State.SealedEnding = "" }},
		{name: "unknown ending", change: func(value *payload) { value.State.SealedEnding = "ending-unknown" }},
		{name: "operation mismatch", change: func(value *payload) { value.Operation.Sequence++ }},
		{name: "changed result", change: func(value *payload) { value.State.LatestOperation.ResultDigest = strings.Repeat("0", 64) }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			damaged := rewrap(t, encoded, test.change)

			decoded, err := codec.Decode(t.Context(), damaged)

			if !errors.Is(err, session.SaveCorrupt) || decoded.CampaignID != "" {
				t.Fatalf("published invalid state: %+v, %v", decoded, err)
			}
		})
	}
}

func TestLevelSaveProductCompatibility(t *testing.T) {
	codec, service, manifest, _ := levelSaveFixture(t)
	encoded, _ := encode(t, codec, levelSaveRevision(codec, campaign.Snapshot{}, nil))
	cases := []struct {
		name   string
		change func(*envelope)
		want   error
	}{
		{name: "old magic", change: func(value *envelope) { value.Magic = "TBTD-SAVE" }, want: session.ContentIncompatible},
		{name: "old schema", change: func(value *envelope) { value.Schema = 1 }, want: session.ContentIncompatible},
		{name: "future schema", change: func(value *envelope) { value.Schema = 3 }, want: session.SaveTooNew},
		{name: "old content", change: func(value *envelope) { value.Compatibility.ContentVersion = "campaign-1" }, want: session.ContentIncompatible},
		{name: "unknown digest", change: func(value *envelope) { value.Compatibility.ManifestDigest = strings.Repeat("b", 64) }, want: session.ContentIncompatible},
		{name: "unknown migration", change: func(value *envelope) { value.Compatibility.RequiredMigration++ }, want: session.ContentIncompatible},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var env envelope
			if err := json.Unmarshal(encoded, &env); err != nil {
				t.Fatal(err)
			}
			test.change(&env)
			data, err := json.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
			before := slices.Clone(data)

			decoded, err := codec.Decode(t.Context(), data)

			if !errors.Is(err, test.want) || decoded.CampaignID != "" || !bytes.Equal(before, data) {
				t.Fatalf("compatibility refusal mutated or loaded data: %+v, %v", decoded, err)
			}
		})
	}
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	if env.Magic != "THE-LAST-RECEIPT-SAVE" || env.Schema != 2 || env.Compatibility.ContentVersion != "the-last-receipt-1" {
		t.Fatalf("product identity: %+v", env)
	}
	old := codec.current
	old.ContentVersion = "campaign-1"
	if _, err := NewLevelCodec(t.Context(), service, manifest, old, nil); err == nil {
		t.Fatal("accepted old write content")
	}
	if _, err := NewLevelCodec(t.Context(), service, manifest, codec.current, []ContentIdentity{contentIdentity(old)}); err == nil {
		t.Fatal("enabled old content through a compatibility alias")
	}
	alias := codec.current
	alias.ManifestDigest = strings.Repeat("b", 64)
	mapped, err := NewLevelCodec(t.Context(), service, manifest, codec.current, []ContentIdentity{contentIdentity(alias)})
	if err != nil {
		t.Fatal(err)
	}
	aliased := bytes.Replace(encoded, []byte(codec.current.ManifestDigest), []byte(alias.ManifestDigest), 1)
	if _, err = mapped.Decode(t.Context(), aliased); err != nil {
		t.Fatalf("explicit same-content alias refused: %v", err)
	}
}

func levelRevisionStore(t *testing.T, codec *Codec) (*Revisions, *faultFiles, Revision) {
	t.Helper()
	root, err := platform.OpenRoot(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	lock, err := root.LockProfile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := lock.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	files := &faultFiles{Root: root}
	store, err := newRevisions(t.Context(), files, codec, testCampaignID, afterInstall(func() error {
		if files.stage == "acknowledgment" {
			files.stage = ""
			return errInjected
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.Initialize(t.Context(), levelSaveRevision(codec, campaign.Snapshot{}, nil))
	if err != nil {
		t.Fatal(err)
	}
	return store, files, result.Revision
}

func commitLevelStep(t *testing.T, store *Revisions, before Revision, step levelSaveStep) Revision {
	t.Helper()
	result, err := store.Commit(t.Context(), before.Number, before.PayloadDigest, step.operation, step.snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != session.StorageSucceeded || result.Revision.Operation != step.operation || !reflect.DeepEqual(step.snapshot.Data(t.Context()), result.Revision.Snapshot.Data(t.Context())) {
		t.Fatalf("commit did not acknowledge the exact proposal: %+v", result)
	}
	return result.Revision
}

func restartLevelRevisions(t *testing.T, files revisionFiles, codec *Codec) (*Revisions, Revision) {
	t.Helper()
	store, err := newRevisions(t.Context(), files, codec, testCampaignID)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := store.Inspect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	selected, err := store.selectSlot(t.Context(), inspection)
	if err != nil {
		t.Fatal(err)
	}
	return store, inspection.Slots[selected].Revision
}

func TestLevelExitInterruptedCommitRetryAndRestart(t *testing.T) {
	cases := []struct {
		stage     string
		installed bool
	}{
		{stage: "create"}, {stage: "partial"}, {stage: "sync"}, {stage: "temporary validation"}, {stage: "replacement"},
		{stage: "rename flush", installed: true}, {stage: "installed sync", installed: true}, {stage: "directory flush", installed: true}, {stage: "installed validation", installed: true}, {stage: "acknowledgment", installed: true},
	}
	for _, test := range cases {
		t.Run(test.stage, func(t *testing.T) {
			codec, service, _, set := levelSaveFixture(t)
			steps := levelSaveRoute(t, service, set)
			store, files, base := levelRevisionStore(t, codec)
			var exit levelSaveStep
			for _, step := range steps {
				if step.transition.LevelExit != nil {
					exit = step
					break
				}
				base = commitLevelStep(t, store, base, step)
			}
			before := base.Snapshot.Data(t.Context())
			files.installed, files.stage = false, test.stage

			failed, err := store.Commit(t.Context(), base.Number, base.PayloadDigest, exit.operation, exit.snapshot)

			if err == nil || failed.Status != session.StorageAmbiguous || failed.Revision.CampaignID != "" || failed.PayloadDigest == "" || !reflect.DeepEqual(before, base.Snapshot.Data(t.Context())) {
				t.Fatalf("failure published progress: %+v, %v", failed, err)
			}
			pending, inspectErr := store.Inspect(t.Context())
			if inspectErr != nil || !pending.Pending || pending.Slots[0].Revision.CampaignID != "" {
				t.Fatalf("pending snapshot exposed: %+v, %v", pending, inspectErr)
			}
			restarted, loaded := restartLevelRevisions(t, files, codec)
			state := loaded.Snapshot.Data(t.Context())
			wantCheckpoints := 0
			if test.installed {
				wantCheckpoints = 1
			}
			if len(state.Receipts) != 1 || len(state.Checkpoints) != wantCheckpoints || len(state.Observations) != wantCheckpoints {
				t.Fatalf("restart mixed exit and evidence: %+v", state)
			}
			retried := commitLevelStep(t, restarted, base, exit)
			repeated := commitLevelStep(t, restarted, base, exit)
			if retried.PayloadDigest != failed.PayloadDigest || repeated.PayloadDigest != retried.PayloadDigest || len(repeated.Snapshot.Data(t.Context()).Checkpoints) != 1 || repeated.Snapshot.Credits() != 1 {
				t.Fatal("retry duplicated a committed receipt or checkpoint")
			}
			if test.installed && loaded.PayloadDigest != retried.PayloadDigest {
				t.Fatal("lost acknowledgment changed installed proposal")
			}
			_, final := restartLevelRevisions(t, files, codec)
			data := final.Snapshot.Data(t.Context())
			if data.Level != "brass-stairs" || data.Anchor != "stairs-start" || data.Checkpoints[0].ID != "cp-lantern-quay-exit" || !slices.Equal(data.Observations[0].Evidence, []content.EvidenceID{"k01", "k02"}) {
				t.Fatalf("exit and proof not restored together: %+v", data)
			}
		})
	}
}

func TestLevelCommitRejectsMismatchedProposalAndStagedBytes(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	steps := levelSaveRoute(t, service, set)
	store, files, initial := levelRevisionStore(t, codec)
	original := steps[0]
	other := levelSaveProposal(t, service, initial.Snapshot, campaign.Transition{Checkpoint: "quay-out"})
	alternate := levelSaveRevision(codec, other.snapshot, []session.OperationID{original.operation})
	alternate.Metadata = initial.Metadata
	staged, _ := encode(t, codec, alternate)
	store.files = &swappedFiles{revisionFiles: files, replacement: staged}

	failed, err := store.Commit(t.Context(), initial.Number, initial.PayloadDigest, original.operation, original.snapshot)

	if err == nil || failed.Status != session.StorageAmbiguous || failed.Revision.CampaignID != "" {
		t.Fatalf("acknowledged different valid staged bytes: %+v, %v", failed, err)
	}
	mismatch, err := store.Commit(t.Context(), initial.Number, initial.PayloadDigest, original.operation, other.snapshot)
	if !errors.Is(err, session.StorageConflict) || mismatch.Status != session.StorageConflicting || mismatch.Revision.CampaignID != "" {
		t.Fatalf("acknowledged a different pending proposal: %+v, %v", mismatch, err)
	}
	saved := commitLevelStep(t, store, initial, original)
	restarted, restored := restartLevelRevisions(t, files, codec)
	mismatch, err = restarted.Commit(t.Context(), initial.Number, initial.PayloadDigest, original.operation, other.snapshot)
	if !errors.Is(err, session.StorageConflict) || mismatch.Status != session.StorageConflicting || mismatch.Revision.CampaignID != "" || !sameRevision(saved, restored) {
		t.Fatalf("acknowledged a different proposal after restart: %+v, %v", mismatch, err)
	}
}

func TestLevelCommitPreservesObservationsAndCheckpoints(t *testing.T) {
	for _, exitCheckpoint := range []bool{false, true} {
		t.Run(fmt.Sprintf("exit-checkpoint-%t", exitCheckpoint), func(t *testing.T) {
			codec, service, _, set := levelSaveFixture(t)
			store, _, base := levelRevisionStore(t, codec)
			task := set.Levels[0].Tasks[0]
			accept := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: task.ID}})
			base = commitLevelStep(t, store, base, accept)
			event := levelSaveCertification(t, base.Snapshot, task)
			certify := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Certification: &campaign.CertificationCandidate{Completed: true, Event: event}})
			base = commitLevelStep(t, store, base, certify)
			exit := levelSaveExit(t, set.Levels[0])
			transition := campaign.Transition{Observation: &exit.Observations[0]}
			if exitCheckpoint {
				transition = campaign.Transition{LevelExit: &exit}
			}
			recorded := levelSaveProposal(t, service, base.Snapshot, transition)
			committed := commitLevelStep(t, store, base, recorded)
			branchTransition := campaign.Transition{Checkpoint: "quay-out"}
			nextAnchor := content.AnchorID("quay-start")
			if exitCheckpoint {
				branchTransition = campaign.Transition{Observation: &exit.Observations[0]}
				nextAnchor = "quay-out"
			}
			branch := levelSaveProposal(t, service, base.Snapshot, branchTransition)
			proposal := levelSaveProposal(t, service, branch.snapshot, campaign.Transition{Checkpoint: nextAnchor})

			result, err := store.Commit(t.Context(), committed.Number, committed.PayloadDigest, proposal.operation, proposal.snapshot)

			if !errors.Is(err, session.StorageConflict) || result.Status != session.StorageConflicting || result.Revision.CampaignID != "" {
				t.Fatalf("committed proof was lost to a divergent proposal: %+v, %v", result, err)
			}
		})
	}
}

func TestLevelCommitPreservesProgressChronology(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	steps := levelSaveRoute(t, service, set)
	store, _, base := levelRevisionStore(t, codec)
	var victory levelSaveStep
	for _, step := range steps {
		if step.transition.Encounter != nil {
			victory = step
			break
		}
		base = commitLevelStep(t, store, base, step)
	}
	won := commitLevelStep(t, store, base, victory)
	exit := levelSaveExit(t, set.Levels[4])
	observation := exit.Observations[0]
	inspected := levelSaveProposal(t, service, won.Snapshot, campaign.Transition{Observation: &observation})
	committed := commitLevelStep(t, store, won, inspected)
	branch := levelSaveProposal(t, service, base.Snapshot, campaign.Transition{Observation: &observation})
	branchVictory := levelSaveProposal(t, service, branch.snapshot, victory.transition)
	proposal := levelSaveProposal(t, service, branchVictory.snapshot, campaign.Transition{Checkpoint: "gate-start"})

	result, err := store.Commit(t.Context(), committed.Number, committed.PayloadDigest, proposal.operation, proposal.snapshot)

	if !errors.Is(err, session.StorageConflict) || result.Status != session.StorageConflicting || result.Revision.CampaignID != "" {
		t.Fatalf("committed chronology was replaced: %+v, %v", result, err)
	}
}

// rebindLevelResult simulates a semantically valid but unsolicited snapshot;
// storage must enforce history even when all checksums have been recomputed.
func rebindLevelResult(t *testing.T, service *campaign.Campaign, state campaign.State) campaign.Snapshot {
	t.Helper()
	record := *state.LatestOperation
	state.LatestOperation = nil
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	record.ResultDigest = hex.EncodeToString(sum[:])
	state.LatestOperation = &record
	snapshot, err := service.Restore(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestLevelCommitSealsEndingAcrossRestart(t *testing.T) {
	codec, service, _, set := levelSaveFixture(t)
	steps := levelSaveRoute(t, service, set)
	store, files, base := levelRevisionStore(t, codec)
	var predecessor Revision
	for _, step := range steps {
		predecessor = base
		base = commitLevelStep(t, store, base, step)
	}
	restarted, restored := restartLevelRevisions(t, files, codec)
	last := steps[len(steps)-1]
	changed := restored.Snapshot.Data(t.Context())
	changed.OperationSequence++
	changed.LatestOperation.Sequence++
	changed.Anchor = set.Levels[len(set.Levels)-1].Level.SafeAnchors[0].ID
	forged := rebindLevelResult(t, service, changed)
	operation := session.OperationID{Event: "unsolicited-after-ending", Sequence: changed.OperationSequence}

	result, err := restarted.Commit(t.Context(), restored.Number, restored.PayloadDigest, operation, forged)

	if !errors.Is(err, session.StorageConflict) || result.Status != session.StorageConflicting || result.Revision.CampaignID != "" {
		t.Fatalf("sealed campaign mutated: %+v, %v", result, err)
	}
	replayed := commitLevelStep(t, restarted, predecessor, last)
	if !sameRevision(base, restored) || !sameRevision(base, replayed) || replayed.Snapshot.Credits() != 8 {
		t.Fatal("ending retry or restart changed committed progress")
	}
}

func TestLevelSaveRefusalNeverReplacesForeignSlots(t *testing.T) {
	codec, service, _, _ := levelSaveFixture(t)
	productBytes, _ := encode(t, codec, levelSaveRevision(codec, campaign.Snapshot{}, nil))
	productBytes = schemaTwoProductSave(t, productBytes)
	oldBytes := bytes.Replace(productBytes, []byte(`"magic":"THE-LAST-RECEIPT-SAVE"`), []byte(`"magic":"TBTD-SAVE"`), 1)
	cases := []struct {
		name     string
		data     []byte
		revision uint64
	}{
		{name: "old product", data: oldBytes},
		{name: "old schema", data: bytes.Replace(productBytes, []byte(`"schema_version":2`), []byte(`"schema_version":1`), 1)},
		{name: "old content", data: bytes.Replace(productBytes, []byte(`"content_version":"the-last-receipt-1"`), []byte(`"content_version":"campaign-1"`), 1)},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			store, files, initial := levelRevisionStore(t, codec)
			if bytes.Equal(test.data, productBytes) {
				t.Fatal("fixture did not change the product envelope")
			}
			for i := 0; i < 2; i++ {
				temp, err := files.WriteTemp(t.Context(), store.dir, test.data, MaxRevisionBytes)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = files.ReplaceFile(t.Context(), temp, store.slotName(i)); err != nil {
					t.Fatal(err)
				}
			}
			proposal := levelSaveProposal(t, service, campaign.Snapshot{}, campaign.Transition{Checkpoint: "quay-start"})

			result, err := store.Commit(t.Context(), 0, initial.PayloadDigest, proposal.operation, proposal.snapshot)

			if !errors.Is(err, session.ContentIncompatible) || result.Status != session.StorageIncompatible || result.Revision.CampaignID != "" {
				t.Fatalf("foreign save loaded: %+v, %v", result, err)
			}
			if _, err = store.AcceptRecovery(t.Context(), test.revision); !errors.Is(err, session.ContentIncompatible) {
				t.Fatalf("foreign save offered for recovery: %v", err)
			}
			if result, err = store.Initialize(t.Context(), levelSaveRevision(codec, campaign.Snapshot{}, nil)); !errors.Is(err, session.StorageConflict) || result.Status == session.StorageSucceeded {
				t.Fatalf("foreign save replaced by initialization: %+v, %v", result, err)
			}
			for i := 0; i < 2; i++ {
				data, readErr := files.ReadFile(t.Context(), store.slotName(i), MaxRevisionBytes)
				if readErr != nil || !bytes.Equal(data, test.data) {
					t.Fatalf("foreign save bytes altered: %v", readErr)
				}
			}
		})
	}
}
