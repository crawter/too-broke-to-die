// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func regenerateSockets(t *testing.T, service *Service, mask simulation.LimbMask) {
	t.Helper()
	levelSettle(t, service)
	for _, socket := range []struct {
		mask   simulation.LimbMask
		action settings.Action
	}{
		{mask: simulation.LeftArm, action: settings.SelectLeftArm},
		{mask: simulation.RightArm, action: settings.SelectRightArm},
		{mask: simulation.LeftLeg, action: settings.SelectLeftLeg},
		{mask: simulation.RightLeg, action: settings.SelectRightLeg},
	} {
		if mask&socket.mask == 0 {
			continue
		}
		levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: socket.action, Pressed: true}, {Action: settings.RemoveLimb}, {Action: settings.RemoveLimb, Pressed: true}}})
		for range 41 {
			levelSessionTick(t, service, simulation.PlayerCommand{})
		}
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb}, {Action: settings.Regenerate, Pressed: true}}})
	for range 179 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate}}})
	if limbs := service.world.LimbView(t.Context()); limbs.Regrown&mask != mask || limbs.Attached != simulation.AllLimbs {
		t.Fatalf("regeneration did not fit requested sockets: %+v", limbs)
	}
}

func committedTint(t *testing.T, service *Service, snapshot campaign.Snapshot, mask uint8) campaign.Snapshot {
	t.Helper()
	proposal, err := service.campaign.Prepare(t.Context(), snapshot, campaign.Transition{CampaignID: string(testID), Sequence: snapshot.Data(t.Context()).OperationSequence + 1, Checkpoint: snapshot.Data(t.Context()).Anchor, Regrown: &mask})
	if err != nil {
		t.Fatal(err)
	}
	return proposal
}

func TestRegrownSocketsCommitWithLevelExitAndRestore(t *testing.T) {
	for _, test := range []struct {
		name string
		mask simulation.LimbMask
		want [4]bool
	}{
		{name: "left arm", mask: simulation.LeftArm, want: [4]bool{true, false, false, false}},
		{name: "right arm", mask: simulation.RightArm, want: [4]bool{false, true, false, false}},
		{name: "left leg", mask: simulation.LeftLeg, want: [4]bool{false, false, true, false}},
		{name: "right leg", mask: simulation.RightLeg, want: [4]bool{false, false, false, true}},
		{name: "opposite sockets", mask: simulation.LeftArm | simulation.RightLeg, want: [4]bool{true, false, false, true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, store, set := levelSessionFixture(t, compactFreight)
			snapshot := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
			loadFixture(t, service, store, snapshot)
			regenerateSockets(t, service, test.mask)

			choose(t, service, EnterLevelSection, "quay-exit")
			choose(t, service, "scene_advance", "")
			pending := choose(t, service, "scene_advance", "")

			if pending.Player.RegrownLimbs != test.want || service.committed.Data(t.Context()).Regrown != 0 || store.last().Proposal.Data(t.Context()).Regrown != uint8(test.mask) {
				t.Fatal("section travel lost tint or exit published its unsaved mask")
			}

			saved := acknowledgeLevelSave(t, service, store)

			if saved.World.Location != content.LevelBrassStairs || saved.Player.RegrownLimbs != test.want || saved.Player.Limbs != [4]bool{true, true, true, true} {
				t.Fatal("saved destination did not restore the committed socket tint")
			}
			frame(t, service, FrameInput{Edges: []ActionEdge{{Action: settings.Pause, Kind: Released}, {Action: settings.Pause, Kind: Pressed}}})
			choose(t, service, "return_checkpoint", "")
			restored := choose(t, service, "confirm", "")
			if restored.Player.RegrownLimbs != test.want || restored.Player.Limbs != [4]bool{true, true, true, true} || len(restored.Progress.Checkpoints) != 1 || restored.Progress.Credits != 1 {
				t.Fatal("in-session restoration lost tint or duplicated progress")
			}
		})
	}
}

func TestCheckpointTintRequiresExactAcknowledgmentAndSurvivesRetry(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	snapshot, err := service.campaign.Checkpoint(t.Context(), campaign.Snapshot{}, "quay-start")
	if err != nil {
		t.Fatal(err)
	}
	snapshot = committedTint(t, service, snapshot, 1)
	loadFixture(t, service, store, snapshot)
	regenerateSockets(t, service, simulation.RightLeg)
	before := service.committed.Data(t.Context())

	choose(t, service, SaveCheckpoint, "quay-start")
	request := store.last()

	if service.pending == nil || request.Proposal.Data(t.Context()).Regrown != 9 || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("same-anchor save ignored changed tint or published it early")
	}
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	failed := frame(t, service, FrameInput{})
	if failed.State != StateError || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("failed save installed unsaved regeneration")
	}
	interrupted, interruptedStore, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, interrupted, interruptedStore, snapshot)
	if evidenceView(t, interrupted).Player.RegrownLimbs != [4]bool{true, false, false, false} {
		t.Fatal("interruption preserved an unacknowledged mask")
	}
	choose(t, service, "retry_save", "")
	resolution := store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: request.ExpectedRevision + 1, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: snapshot})
	mismatched := frame(t, service, FrameInput{})
	if mismatched.Error != StorageConflict || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("mismatched acknowledgment committed its mask")
	}
	choose(t, service, "retry_save", "")
	saved := acknowledgeLevelSave(t, service, store)
	if saved.Player.RegrownLimbs != [4]bool{true, false, false, true} || service.committed.Data(t.Context()).Regrown != 9 || !reflect.DeepEqual(request.Proposal.Data(t.Context()), service.committed.Data(t.Context())) {
		t.Fatal("exact acknowledgment did not install the immutable retried proposal")
	}
	requests := len(store.requests)
	choose(t, service, SaveCheckpoint, "quay-start")
	if len(store.requests) != requests {
		t.Fatal("identical acknowledged checkpoint wrote again")
	}
	regenerateSockets(t, service, simulation.LeftLeg)
	frame(t, service, FrameInput{Edges: []ActionEdge{{Action: settings.Pause, Kind: Released}, {Action: settings.Pause, Kind: Pressed}}})
	choose(t, service, "return_checkpoint", "")
	restored := choose(t, service, "confirm", "")
	if restored.Player.RegrownLimbs != [4]bool{true, false, false, true} || restored.NoticeKey != NoticeAttemptWorkReset || len(store.requests) != requests {
		t.Fatal("recovery retained unsaved regeneration or failed to publish its semantic notice")
	}
}

func TestCheckpointCannotCrossUnmetSectionLink(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		set.Levels[0].Level.Links[0].Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteReceipt, ID: content.PrerequisiteID(content.TaskFreightQuay)}}
	})
	loadFixture(t, service, store, campaign.Snapshot{})
	requests := len(store.requests)

	err := service.checkpointLevelAnchor(t.Context(), "quay-out")

	if err == nil || service.pending != nil || len(store.requests) != requests || service.committed.Data(t.Context()).Anchor != "" {
		t.Fatal("checkpoint beyond an unmet link was committed")
	}

	err = service.checkpointLevelAnchor(t.Context(), "quay-start")
	if err != nil {
		t.Fatal(err)
	}

	if store.last().Proposal.Data(t.Context()).Anchor != "quay-start" || service.committed.Data(t.Context()).Anchor != "" {
		t.Fatal("physically reached anchor was rejected or published before acknowledgment")
	}
	view := acknowledgeLevelSave(t, service, store)
	if view.Progress.Anchor != "quay-start" || len(view.Progress.Checkpoints) != 0 {
		t.Fatal("reached local anchor did not save without an exit checkpoint")
	}
}

func TestDeathPreparationDiscardsUnsavedRegenerationAndRecovers(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		set.Levels[0].Level.Sections[0].Geometry.Lethal = []content.Rect{{X: 150, Width: 30, Height: 80}}
	})
	snapshot, err := service.campaign.Checkpoint(t.Context(), campaign.Snapshot{}, "quay-start")
	if err != nil {
		t.Fatal(err)
	}
	snapshot = committedTint(t, service, snapshot, 8)
	loadFixture(t, service, store, snapshot)
	regenerateSockets(t, service, simulation.LeftArm)
	before := service.committed.Data(t.Context())

	for ticks := 0; ticks < 100 && service.policy.State() == StateActive; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{Move: 1})
	}

	if service.policy.State() != StateDead || !reflect.DeepEqual(before, service.committed.Data(t.Context())) || len(store.requests) != 1 {
		t.Fatal("gameplay death rejected recovery or published an unsaved campaign outcome")
	}

	if err = service.checkpointLevelAnchor(t.Context(), "quay-start"); err == nil || service.pending != nil {
		t.Fatal("a dead player committed unsaved tint at a checkpoint")
	}

	prepared, err := service.campaign.Prepare(t.Context(), service.committed, campaign.Transition{
		CampaignID: string(testID), Sequence: before.OperationSequence + 1, GameplayDeath: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(before, prepared.Data(t.Context())) || service.pending != nil || len(store.requests) != 1 {
		t.Fatal("death preparation captured unsaved tint or submitted a durable outcome")
	}

	view := choose(t, service, "retry_death", "")

	if view.State != StatePause || view.Player.RegrownLimbs != [4]bool{false, false, false, true} || view.Player.Limbs != [4]bool{true, true, true, true} || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("death recovery lost committed tint or retained unsaved regeneration")
	}
}

func TestFailedServiceRecoveryRetainsCommittedMaskAndRetriesAttempt(t *testing.T) {
	service, store, set := levelSessionFixture(t, nil)
	snapshot := levelProgressBefore(t, service, set, content.LevelBrassStairs)
	active, err := service.campaign.Accept(t.Context(), snapshot, content.TaskDepositStairs)
	if err != nil {
		t.Fatal(err)
	}
	active = committedTint(t, service, active, 2)
	loadFixture(t, service, store, active)
	regenerateSockets(t, service, simulation.LeftLeg)
	before := service.committed.Data(t.Context())
	levelWalk(t, service, 550)

	levelTerminalHold(t, service)

	failed := service.world.ServiceView(t.Context())
	if failed.Status != simulation.ServiceFailed || !reflect.DeepEqual(before, service.committed.Data(t.Context())) || service.pending != nil {
		t.Fatal("premature switch did not remain a transient service failure")
	}

	prepared, err := service.campaign.Prepare(t.Context(), service.committed, campaign.Transition{
		CampaignID: string(testID), Sequence: before.OperationSequence + 1,
		ServiceFailure: &campaign.AttemptFailure{Deed: failed.Deed, Attempt: failed.Attempt},
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(before, prepared.Data(t.Context())) || service.pending != nil || len(store.requests) != 1 {
		t.Fatal("service failure preparation captured physical work or submitted a durable outcome")
	}
	frame(t, service, FrameInput{Edges: []ActionEdge{{Action: settings.Pause, Kind: Released}, {Action: settings.Pause, Kind: Pressed}}})
	choose(t, service, "return_checkpoint", "")
	restored := choose(t, service, "confirm", "")
	if restored.Player.RegrownLimbs != [4]bool{false, true, false, false} || restored.ServiceStatus != string(simulation.ServiceActive) || len(store.requests) != 1 {
		t.Fatal("service-failure recovery kept unsaved work or rejected the valid active attempt")
	}
	choose(t, service, "resume", "")
	levelWalk(t, service, 550)
	levelTerminalHold(t, service)
	if service.world.ServiceView(t.Context()).Status != simulation.ServiceFailed {
		t.Fatal("retry did not exercise a failed physical attempt")
	}
	for range 500 {
		_, state := service.world.Snapshot(t.Context()).Data(t.Context())
		if state.Player.Bounds.X <= 40 {
			break
		}
		levelSessionTick(t, service, simulation.PlayerCommand{Move: -1})
	}
	levelSettle(t, service)

	pending := choose(t, service, RecoveryReset, "stairs-start")

	if pending.Save != SavePending || !reflect.DeepEqual(before, service.committed.Data(t.Context())) || store.last().Proposal.Data(t.Context()).Regrown != 2 {
		t.Fatal("recovered attempt reset escaped prepare/commit/publish")
	}
	acknowledgeLevelSave(t, service, store)
	attempt, ok := service.committed.ActiveAttempt()
	if !ok || attempt.Number != 2 || service.committed.Credits() != active.Credits() || len(service.committed.Data(t.Context()).Checkpoints) != 1 {
		t.Fatal("recovered reset duplicated receipts or checkpoints")
	}
}
