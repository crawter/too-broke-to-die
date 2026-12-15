// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

func TestCheckpointScenePreparationFailureRemainsRetryable(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, service, store, campaign.Snapshot{})
	scene := &content.LevelScene{ID: "unreached-checkpoint", Checkpoint: "quay-out"}
	service.levels.current = scene
	if err := service.policy.Transition(t.Context(), StartScene, ""); err != nil {
		t.Fatal(err)
	}
	requests := len(store.requests)

	err := service.advanceLevelScene(t.Context(), levelSceneAdvance)

	if err == nil {
		t.Fatal("unreached checkpoint was prepared")
	}
	if service.policy.State() != StateScene || service.levels.current != scene || service.levels.inspected[scene.ID] || len(store.requests) != requests {
		t.Fatal("failed checkpoint consumed its interaction scene")
	}
	if err = service.advanceLevelScene(t.Context(), levelSceneAdvance); err == nil || service.levels.current != scene {
		t.Fatal("failed checkpoint did not remain available for retry")
	}
}
