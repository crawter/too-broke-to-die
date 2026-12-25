// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
)

var (
	_ ProgressStore     = (*recordingStore)(nil)
	_ ProgressDiscarder = (*recordingStore)(nil)
)

const (
	oldDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	newDigest = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type recordingStore struct {
	requests  []ProgressRequest
	results   map[RequestID]ProgressResult
	discards  int
	submitErr error
}

func (store *recordingStore) Submit(_ context.Context, request ProgressRequest) error {
	if store.submitErr != nil {
		return store.submitErr
	}
	store.requests = append(store.requests, request)
	return nil
}

func (store *recordingStore) DiscardProgress(ctx context.Context, request ProgressRequest) error {
	store.discards++
	return store.Submit(ctx, request)
}

func (store *recordingStore) Poll(ctx context.Context, id RequestID) (ProgressResult, error) {
	result, ok := store.results[id]
	if !ok {
		return NewProgressResult(ctx, ProgressResultData{ID: id, Status: StoragePending}), nil
	}
	delete(store.results, id)
	return result, nil
}

func (store *recordingStore) last() ProgressInput {
	return store.requests[len(store.requests)-1].Data()
}

func (store *recordingStore) reply(data ProgressResultData) {
	if store.results == nil {
		store.results = make(map[RequestID]ProgressResult)
	}
	store.results[data.ID] = NewProgressResult(context.Background(), data)
}

func sessionFixture(t *testing.T) (*Service, *recordingStore) {
	t.Helper()
	service, store, _ := levelSessionFixture(t, nil)
	return service, store
}

func frame(t *testing.T, service *Service, input FrameInput) FrameViewData {
	t.Helper()
	command, err := NewFrameCommand(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.HandleFrame(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}
	return view.Data(t.Context())
}

func choose(t *testing.T, service *Service, action MenuAction, target string) FrameViewData {
	t.Helper()
	return frame(t, service, FrameInput{Selections: []MenuSelection{{Action: action, Target: target}}})
}

func loadFixture(t *testing.T, service *Service, store *recordingStore, snapshot campaign.Snapshot) {
	t.Helper()
	if got := choose(t, service, "continue", ""); got.State != StateRestoring {
		t.Fatalf("continue: %+v", got)
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: snapshot})
	if got := frame(t, service, FrameInput{}); got.State != StatePause || got.Progress.Revision != 7 || got.Player.Health != 100 || got.Player.Feces != 5 {
		t.Fatalf("restoration: %+v", got)
	}
	if got := choose(t, service, "resume", ""); got.State != StateActive {
		t.Fatalf("resume: %+v", got)
	}
}

func TestNewGameLooksUpSavedProgressBeforeConfirmation(t *testing.T) {
	service, store := sessionFixture(t)
	_, saved := preparedCertification(t)

	view := choose(t, service, "new_game", "")

	if view.Confirmation != "" || view.State != StateTitle || len(store.requests) != 1 || store.last().Kind != LoadActive {
		t.Fatalf("confirmation preceded lookup: %+v", view)
	}
	choose(t, service, "new_game", "")
	if len(store.requests) != 1 {
		t.Fatal("started a second lookup")
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: saved})
	view = frame(t, service, FrameInput{})
	if view.State != StateTitle || view.Confirmation != "new_game" || view.Progress.Campaign != testID || view.Progress.Credits != 1 || !strings.Contains(view.Warning, "1") {
		t.Fatalf("wrong saved progress: %+v", view)
	}
	choose(t, service, "cancel", "")
	if len(store.requests) != 1 || service.pending != nil {
		t.Fatal("cancel initiated another operation")
	}
	choose(t, service, "new_game", "")

	view = choose(t, service, "confirm", "")

	creation := store.last()
	if view.State != StateSaving || view.Progress.Campaign != testID || creation.Kind != CreateCampaign || creation.Campaign == testID {
		t.Fatalf("confirmed New game did not request a separate campaign: %+v", view)
	}
}

func TestNewGameLookupPreservesNonemptyProfileFailures(t *testing.T) {
	for _, test := range []struct {
		status StorageStatus
		code   ErrorCode
		choice RecoveryChoice
	}{
		{status: StorageCorrupt, code: SaveCorrupt, choice: NewCampaign},
		{status: StorageTooNew, code: SaveTooNew, choice: ExitGame},
		{status: StorageIncompatible, code: ContentIncompatible, choice: ExitGame},
		{status: StorageAmbiguous, code: StorageConflict, choice: ExitGame},
	} {
		t.Run(string(test.status), func(t *testing.T) {
			service, store := sessionFixture(t)
			choose(t, service, "new_game", "")
			store.reply(ProgressResultData{ID: store.last().ID, Status: test.status, Code: test.code})

			view := frame(t, service, FrameInput{})

			if view.State != StateError || view.Error != test.code || view.Confirmation != "" || len(store.requests) != 1 || len(view.Choices) == 0 || view.Choices[0] != test.choice {
				t.Fatalf("failed lookup did not retain explicit recovery: %+v", view)
			}
		})
	}
}

func TestNewGameLookupRejectsUnacceptedOrMismatchedResults(t *testing.T) {
	for _, submitFailure := range []bool{true, false} {
		t.Run(map[bool]string{true: "submit", false: "mismatch"}[submitFailure], func(t *testing.T) {
			service, store := sessionFixture(t)
			if submitFailure {
				store.submitErr = ErrStoreBusy
			}

			view := choose(t, service, "new_game", "")

			if !submitFailure {
				request := store.last()
				store.reply(ProgressResultData{ID: "wrong", Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest})
				store.results[request.ID] = store.results["wrong"]
				view = frame(t, service, FrameInput{})
			}
			if view.State != StateError || view.Confirmation != "" || service.id != "" {
				t.Fatalf("lookup claimed an unverified profile: %+v", view)
			}
		})
	}
}

func TestSessionCommitAcknowledgmentAndTickFreeze(t *testing.T) {
	service, store := sessionFixture(t)
	committed, proposal := preparedCertification(t)
	loadFixture(t, service, store, committed)
	operation := OperationID{Event: "t-freight-quay", Sequence: 1}

	err := service.beginCommit(t.Context(), proposal, operation, ownerClosing, "t-freight-quay", StateActive)
	if err != nil {
		t.Fatal(err)
	}

	request := store.last()
	_, before := service.world.Snapshot(t.Context()).Data(t.Context())
	view := frame(t, service, FrameInput{Elapsed: 5 * time.Second})
	_, after := service.world.Snapshot(t.Context()).Data(t.Context())
	if view.State != StateSaving || !view.Slow || view.Progress.Credits != 0 || after.Tick != before.Tick {
		t.Fatalf("pending leaked progress or ticks: %+v", view)
	}
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: OperationID{Event: "wrong", Sequence: 1}, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: proposal})
	view = frame(t, service, FrameInput{Elapsed: time.Second})
	if view.State != StateError || view.Progress.Credits != 0 || view.Error != StorageConflict || len(view.Choices) != 3 {
		t.Fatalf("mismatched result published: %+v", view)
	}
	choose(t, service, "retry_save", "")
	resolved := store.last()
	if resolved.Kind != ResolveProgress || resolved.Operation != operation || resolved.ExpectedRevision != 7 || resolved.ExpectedDigest != oldDigest || !reflect.DeepEqual(resolved.Proposal.Data(t.Context()), proposal.Data(t.Context())) {
		t.Fatal("retry changed request")
	}
	store.reply(ProgressResultData{ID: resolved.ID, Campaign: testID, Operation: operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: proposal})
	view = frame(t, service, FrameInput{})
	if view.Progress.Credits != 1 || view.Progress.Revision != 8 || len(view.Events) != 1 || !view.Events[0].Durable {
		t.Fatalf("acknowledgment: %+v", view)
	}
	view.Progress.Receipts[0].Title = "changed"
	if got := frame(t, service, FrameInput{}); got.Progress.Receipts[0].Title == "changed" || len(got.Events) != 0 {
		t.Fatal("published view aliases state or replayed a cue")
	}
}

func TestCorruptCommitCannotBeReplacedByNewGame(t *testing.T) {
	service, store, _, _, original := failedCommit(t)

	command, err := NewFrameCommand(t.Context(), FrameInput{Selections: []MenuSelection{{Action: "new_game"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.HandleFrame(t.Context(), command)

	if !errors.Is(err, InvalidAction) || service.pending == nil || !reflect.DeepEqual(service.pending.request.Data(), original) || len(store.requests) != 2 {
		t.Fatal("unresolved commit was replaced")
	}
}
