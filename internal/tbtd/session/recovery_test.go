// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"reflect"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/settings"
)

func failedCommit(t *testing.T) (*Service, *recordingStore, campaign.Snapshot, campaign.Snapshot, ProgressInput) {
	t.Helper()
	service, store := sessionFixture(t)
	committed, proposal := preparedCertification(t)
	loadFixture(t, service, store, committed)
	operation := OperationID{Event: "t-freight-quay", Sequence: 1}
	if err := service.beginCommit(t.Context(), proposal, operation, ownerClosing, "t-freight-quay", StateActive); err != nil {
		t.Fatal(err)
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: operation, Status: StorageAmbiguous, Code: StorageFull, PayloadDigest: newDigest})
	if view := frame(t, service, FrameInput{}); view.State != StateError || view.Progress.Credits != 0 || view.Error != StorageFull {
		t.Fatalf("failure: %+v", view)
	}
	return service, store, committed, proposal, request
}

func TestRecoveryReloadAndExitRequireResolutionAndConfirmation(t *testing.T) {
	for _, choice := range []MenuAction{"reload_saved", "exit_unsaved"} {
		t.Run(string(choice), func(t *testing.T) {
			service, store, committed, _, original := failedCommit(t)

			view := choose(t, service, choice, "")

			if view.Confirmation != string(choice) || view.Pending.Label != "t-freight-quay" || len(store.requests) != 2 {
				t.Fatal("missing discard confirmation")
			}
			choose(t, service, "confirm", "")
			resolution := store.last()
			if resolution.Kind != ResolveProgress || resolution.ID != original.ID || resolution.Operation != original.Operation || resolution.ExpectedDigest != original.ExpectedDigest || !reflect.DeepEqual(resolution.Proposal.Data(t.Context()), original.Proposal.Data(t.Context())) {
				t.Fatal("recovery changed prepared operation")
			}
			store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: original.Operation, Status: StorageNotInstalled, PayloadDigest: newDigest})
			if got := frame(t, service, FrameInput{}); got.State != StateSaving || got.Progress.Credits != 0 {
				t.Fatal("resolution published uninstalled progress")
			}
			if choice == "reload_saved" {
				load := store.last()
				if load.Kind != LoadActive || store.discards != 0 {
					t.Fatal("reload did not revalidate the active revision")
				}
				store.reply(ProgressResultData{ID: load.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: committed})
				view = frame(t, service, FrameInput{})
				if view.State != StatePause || view.Progress.Credits != 0 || view.Notice != "Discarded: t-freight-quay" || view.Player.Health != 100 {
					t.Fatalf("reload: %+v", view)
				}
			} else {
				if store.discards != 1 || store.last().Kind != ResolveProgress {
					t.Fatal("exit did not recheck discard")
				}
				store.reply(ProgressResultData{ID: original.ID, Campaign: testID, Operation: original.Operation, Status: StorageNotInstalled, PayloadDigest: newDigest})
				view = frame(t, service, FrameInput{})
				if view.State != StateTitle || !view.ExitRequested || view.Progress.Credits != 0 || view.Notice != "Discarded: t-freight-quay" {
					t.Fatalf("exit: %+v", view)
				}
			}
		})
	}
}

func TestRecoveryReportsInstalledRatherThanDiscarding(t *testing.T) {
	service, store, _, proposal, original := failedCommit(t)
	choose(t, service, "exit_unsaved", "")
	choose(t, service, "confirm", "")
	store.reply(ProgressResultData{ID: original.ID, Campaign: testID, Operation: original.Operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: proposal})

	view := frame(t, service, FrameInput{Elapsed: time.Millisecond})

	if view.ExitRequested || view.Progress.Credits != 1 || view.Notice != "Already saved: t-freight-quay" || store.discards != 0 {
		t.Fatalf("installed result was misreported: %+v", view)
	}
}

func TestResolutionRejectsChangedDigest(t *testing.T) {
	service, store, _, proposal, original := failedCommit(t)
	choose(t, service, "retry_save", "")
	store.reply(ProgressResultData{ID: original.ID, Campaign: testID, Operation: original.Operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: proposal})

	view := frame(t, service, FrameInput{})

	if view.State != StateError || view.Error != StorageConflict || view.Progress.Credits != 0 || len(view.Events) != 0 {
		t.Fatal("resolution accepted a different digest")
	}
}

func TestRetryReusesIdentityAfterNotInstalled(t *testing.T) {
	service, store, _, proposal, original := failedCommit(t)
	choose(t, service, "retry_save", "")
	store.reply(ProgressResultData{ID: original.ID, Campaign: testID, Operation: original.Operation, Status: StorageNotInstalled, PayloadDigest: newDigest})

	frame(t, service, FrameInput{})

	retry := store.last()
	if retry.Kind != CommitProgress || retry.ID != original.ID || retry.Operation != original.Operation || retry.ExpectedRevision != original.ExpectedRevision || retry.ExpectedDigest != original.ExpectedDigest || !reflect.DeepEqual(retry.Proposal.Data(context.Background()), original.Proposal.Data(context.Background())) {
		t.Fatal("retry changed original payload")
	}
	store.reply(ProgressResultData{ID: retry.ID, Campaign: testID, Operation: original.Operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: proposal})
	if view := frame(t, service, FrameInput{}); view.Progress.Credits != 1 {
		t.Fatal("retry lost receipt")
	}
}

func TestOlderRecoveryAndIncompatibleSaves(t *testing.T) {
	for _, status := range []StorageStatus{StorageCorrupt, StorageTooNew, StorageIncompatible} {
		t.Run(string(status), func(t *testing.T) {
			service, store := sessionFixture(t)
			choose(t, service, "continue", "")
			request := store.last()
			candidate := RecoveryCandidate{Campaign: testID, Revision: 0, Anchor: "quay-start", UnknownDifference: true}
			store.reply(ProgressResultData{ID: request.ID, Status: status, Candidates: []RecoveryCandidate{candidate}})

			view := frame(t, service, FrameInput{})

			if view.State != StateError || view.Progress.Credits != 0 {
				t.Fatal("bad load published progress")
			}
			if status != StorageCorrupt {
				if len(view.Choices) != 1 || view.Choices[0] != ExitGame || view.Error == SaveCorrupt {
					t.Fatal("incompatible save classified as corruption")
				}
				return
			}
			choose(t, service, "choose_older", string(testID)+":0")
			load := store.last()
			if load.Kind != LoadRevision || load.ExpectedRevision != 0 || load.Campaign != testID {
				t.Fatal("wrong recovery request")
			}
			store.reply(ProgressResultData{ID: load.ID, Campaign: testID, Status: StorageSucceeded, Revision: 0, RevisionKnown: true, PayloadDigest: oldDigest})
			if view = frame(t, service, FrameInput{}); view.State != StatePause || view.Progress.Credits != 0 {
				t.Fatal("older revision did not restore")
			}
		})
	}
}

func TestVoluntaryReturnResetsExcursionWithoutWriting(t *testing.T) {
	service, store := sessionFixture(t)
	loadFixture(t, service, store, campaign.Snapshot{})
	_, initial := service.world.Snapshot(t.Context()).Data(t.Context())
	frame(t, service, FrameInput{Elapsed: 50 * time.Millisecond, Values: []ActionValue{{Action: settings.MoveRight, X: 1}}})
	frame(t, service, FrameInput{Edges: []ActionEdge{{Action: settings.Pause, Kind: Pressed}}})
	view := choose(t, service, "return_checkpoint", "")
	if view.Confirmation != "return_checkpoint" || view.Warning == "" {
		t.Fatal("missing rollback warning")
	}

	view = choose(t, service, "confirm", "")

	_, restored := service.world.Snapshot(t.Context()).Data(t.Context())
	if view.State != StatePause || restored.Player.Bounds != initial.Player.Bounds || restored.Tick != 0 || view.Player.Feces != 5 || len(store.requests) != 1 {
		t.Fatal("return failed to restore the committed checkpoint without a write")
	}
}

func TestBothInvalidRequiresExplicitSeparateNewGame(t *testing.T) {
	service, store := sessionFixture(t)
	choose(t, service, "continue", "")
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageCorrupt})
	view := frame(t, service, FrameInput{})
	if view.State != StateError || len(view.Candidates) != 0 || len(view.Choices) != 2 || view.Choices[0] != NewCampaign {
		t.Fatal("both-invalid recovery missing")
	}
	choose(t, service, "new_game", "")
	if len(store.requests) != 1 {
		t.Fatal("new game started before confirmation")
	}

	choose(t, service, "confirm", "")

	request = store.last()
	if request.Kind != CreateCampaign {
		t.Fatal("new game did not request a separate identity")
	}
	other := CampaignID("12345678-90ab-4cde-8fab-0123456789ab")
	store.reply(ProgressResultData{ID: request.ID, Campaign: other, Status: StorageSucceeded, Revision: 0, RevisionKnown: true, PayloadDigest: newDigest})
	view = frame(t, service, FrameInput{})
	if view.State != StatePause || view.Progress.Campaign != other || view.Progress.Credits != 0 {
		t.Fatal("separate campaign identity lost")
	}
}
