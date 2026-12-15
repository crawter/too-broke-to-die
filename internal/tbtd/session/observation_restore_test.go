// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

func TestObservationInspectionRequiresCommittedPredecessor(t *testing.T) {
	customize := func(set *content.LevelSet) {
		for i := range set.Levels {
			document := &set.Levels[i]
			if document.Level.ID != content.LevelVault {
				continue
			}
			for j := range document.Observations {
				document.Observations[j].Section = "vault-work"
				if document.Observations[j].ID == content.ObservationVaultDeclaration {
					document.Observations[j].Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteObservation, ID: content.PrerequisiteID(content.ObservationVaultDocuments)}}
				}
			}
			for j := range document.Scenes {
				scene := &document.Scenes[j]
				scene.Trigger.Section = "vault-work"
				if scene.Observation == content.ObservationVaultDeclaration {
					scene.Trigger.Kind = content.TriggerObservationRecorded
					scene.Trigger.Observation = content.ObservationVaultDocuments
				}
			}
		}
	}
	service, store, set := levelSessionFixture(t, customize)
	before := levelProgressBefore(t, service, set, content.LevelVault)

	opening := restoreInspectionSnapshot(t, service, store, before)

	if opening.Scene.Observation != content.ObservationVaultDocuments || opening.Scene.CanSkip {
		t.Fatal("first inspection was unreachable without its own recording")
	}

	choose(t, service, "scene_advance", "")
	choose(t, service, "scene_advance", "")

	pending := choose(t, service, RecordObservation, string(content.ObservationVaultDocuments))

	if pending.Save != SavePending || !reflect.DeepEqual(before.Data(t.Context()), service.committed.Data(t.Context())) || service.levels.current != nil || len(service.levels.queue) != 0 {
		t.Fatal("unacknowledged predecessor opened its dependent inspection")
	}
	proposal := store.last()
	store.reply(ProgressResultData{ID: proposal.ID, Campaign: testID, Operation: proposal.Operation, Status: StorageFailed, Code: StorageDenied})

	failed := frame(t, service, FrameInput{})

	if failed.State != StateError || !reflect.DeepEqual(before.Data(t.Context()), service.committed.Data(t.Context())) || failed.Scene.ID != "" {
		t.Fatal("failed observation save published proof or dependent prose")
	}
	interrupted, interruptedStore, _ := levelSessionFixture(t, customize)

	uncommitted := restoreInspectionSnapshot(t, interrupted, interruptedStore, before)

	if uncommitted.Scene.Observation != content.ObservationVaultDocuments || uncommitted.Scene.Evidence != content.Evidence15 {
		t.Fatal("restored trigger treated uncommitted inspection as a prerequisite")
	}
	choose(t, service, "retry_save", "")
	resolution := store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: proposal.Operation, Status: StorageSucceeded, Revision: proposal.ExpectedRevision + 1, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: before})

	mismatched := frame(t, service, FrameInput{})

	if mismatched.Error != StorageConflict || mismatched.Scene.ID != "" || !reflect.DeepEqual(before.Data(t.Context()), service.committed.Data(t.Context())) {
		t.Fatal("mismatched observation acknowledgment opened dependent prose")
	}
	choose(t, service, "retry_save", "")

	first := acknowledgeLevelSave(t, service, store)

	if first.Scene.Observation != content.ObservationVaultDeclaration || first.Scene.Evidence != content.Evidence17 || first.Scene.CanSkip || len(first.Progress.Observations) != len(before.Data(t.Context()).Observations)+1 {
		t.Fatal("exact predecessor acknowledgment did not open the first dependent inspection")
	}
	if !reflect.DeepEqual(proposal.Proposal.Data(t.Context()), service.committed.Data(t.Context())) {
		t.Fatal("retry changed the original observation proposal")
	}
	committed := service.committed
	restored, restoredStore, _ := levelSessionFixture(t, customize)

	reopened := restoreInspectionSnapshot(t, restored, restoredStore, committed)

	if !reflect.DeepEqual(first.Scene, reopened.Scene) || !reflect.DeepEqual(first.Progress.Observations, reopened.Progress.Observations) || len(restoredStore.requests) != 1 {
		t.Fatal("committed prerequisite did not restore the unread dependent inspection without a write")
	}
	choose(t, restored, "scene_advance", "")
	choose(t, restored, RecordObservation, string(content.ObservationVaultDeclaration))

	saved := acknowledgeLevelSave(t, restored, restoredStore)

	if len(saved.Progress.Observations) != len(before.Data(t.Context()).Observations)+2 || !reflect.DeepEqual(saved.Progress.Checkpoints, before.Data(t.Context()).Checkpoints) || len(saved.Progress.Receipts) != len(before.Data(t.Context()).Receipts) {
		t.Fatal("saving restored inspection lost or duplicated committed progress")
	}
	replayed, replayStore, _ := levelSessionFixture(t, customize)

	complete := restoreInspectionSnapshot(t, replayed, replayStore, restored.committed)

	if complete.Scene.ID != "" || complete.State != StateActive || !slices.ContainsFunc(complete.Menu, func(item MenuItem) bool {
		return item.Action == RereadObservation && item.Target == string(content.ObservationVaultDeclaration)
	}) || len(replayStore.requests) != 1 {
		t.Fatal("saved inspection was repeated automatically or lost its read-only replay")
	}
}

func restoreInspectionSnapshot(t *testing.T, service *Service, store *recordingStore, snapshot campaign.Snapshot) FrameViewData {
	t.Helper()
	choose(t, service, "continue", "")
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: snapshot})
	if paused := frame(t, service, FrameInput{}); paused.State != StatePause {
		t.Fatalf("inspection restoration did not pause: %+v", paused)
	}

	return choose(t, service, "resume", "")
}
