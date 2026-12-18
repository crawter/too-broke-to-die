// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"errors"
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestRestoredEndingCanBeReplayedWithoutMutation(t *testing.T) {
	service, store, set := levelSessionFixture(t, nil)
	before := levelProgressBefore(t, service, set, content.LevelClosingSeal)
	before, err := service.campaign.DefeatBoss(t.Context(), before, content.BossInterlock)
	if err != nil {
		t.Fatal(err)
	}
	sealed := levelCertifyFixture(t, service, before, set.Levels[len(set.Levels)-1].Tasks[0])
	choose(t, service, "continue", "")
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: sealed})
	restored := frame(t, service, FrameInput{})
	if restored.State != StateEnd {
		t.Fatalf("sealed restore: %+v", restored)
	}
	requests := len(store.requests)

	view := choose(t, service, ReplayLevelEnding, "")

	if view.State != StateScene || view.Scene.ID != "seal-ending" || view.Scene.Kind != content.UnitDocument || !view.Scene.Replay || !view.Progress.Completed {
		t.Fatalf("ending did not replay: %+v", view)
	}
	view = choose(t, service, "scene_advance", "")
	if view.State != StateEnd || len(store.requests) != requests || !reflect.DeepEqual(sealed.Data(t.Context()), service.committed.Data(t.Context())) {
		t.Fatal("ending replay mutated durable progress")
	}
}

func TestEndingReplayRequiresCommittedEnding(t *testing.T) {
	service, store, _ := levelSessionFixture(t, nil)

	err := service.replayLevelEnding(t.Context())

	if !errors.Is(err, InvalidAction) || len(store.requests) != 0 || service.policy.State() != StateTitle {
		t.Fatalf("uncommitted ending was replayable: %v", err)
	}
}
