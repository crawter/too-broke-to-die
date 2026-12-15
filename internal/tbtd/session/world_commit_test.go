// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestServiceAcceptanceCommitsCurrentSocketMask(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, service, store, campaign.Snapshot{})
	regenerateSockets(t, service, simulation.RightArm|simulation.LeftLeg)
	levelTerminalHold(t, service)
	before := service.committed.Data(t.Context())

	view := choose(t, service, "accept_request", string(content.TaskFreightQuay))

	if view.Save != SavePending || store.last().Proposal.Data(t.Context()).Regrown != 6 || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("service proposal failed to capture current sockets privately")
	}
	acknowledgeLevelSave(t, service, store)
	if service.committed.Data(t.Context()).Regrown != 6 || evidenceView(t, service).Player.RegrownLimbs != [4]bool{false, true, true, false} {
		t.Fatal("service acknowledgment lost socket tint")
	}
	choose(t, service, "resume", "")
	regenerateSockets(t, service, simulation.RightLeg)
	levelTerminalHold(t, service)

	pending := choose(t, service, CertifyRequest, string(content.TaskFreightQuay))

	if pending.Save != SavePending || store.last().Proposal.Data(t.Context()).Regrown != 14 || service.committed.Data(t.Context()).Regrown != 6 || pending.Progress.Credits != 0 {
		t.Fatal("certification published its mask or receipt before the save")
	}
	saved := acknowledgeLevelSave(t, service, store)
	if service.committed.Data(t.Context()).Regrown != 14 || saved.Progress.Credits != 1 {
		t.Fatal("service certification lost current tint or its saved receipt")
	}
}

func TestClosingCommitsSocketMaskAtBothSaveBoundaries(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID != content.LevelClosingSeal {
				continue
			}
			for j := range set.Levels[i].Level.Objects {
				object := &set.Levels[i].Level.Objects[j]
				if object.Role == content.RoleTerminal {
					object.Position.X, object.Bounds.X = 80, 70
				}
			}
		}
	})
	snapshot := levelProgressBefore(t, service, set, content.LevelClosingSeal)
	snapshot, err := service.campaign.DefeatBoss(t.Context(), snapshot, content.BossInterlock)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.campaign.Checkpoint(t.Context(), snapshot, "seal-out")
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, snapshot)
	regenerateSockets(t, service, simulation.RightArm|simulation.RightLeg)

	levelTerminalHold(t, service)

	if service.pending == nil || service.pending.owner != ownerClosing || store.last().Proposal.Data(t.Context()).Regrown != 10 || service.committed.Data(t.Context()).Regrown != 0 {
		t.Fatal("closing acceptance did not capture the private world mask")
	}
	acknowledgeLevelSave(t, service, store)
	if service.pending == nil || store.last().Proposal.Data(t.Context()).Regrown != 10 || service.committed.Data(t.Context()).SealedEnding != "" {
		t.Fatal("closing certification did not retain the mask behind its own save boundary")
	}
	saved := acknowledgeLevelSave(t, service, store)

	if saved.Progress.SealedEnding != content.EndingDisputeRegistered || service.committed.Data(t.Context()).Regrown != 10 || saved.Player.RegrownLimbs != [4]bool{false, true, false, true} {
		t.Fatal("saved closing lost anatomical tint or its ending")
	}
}

func TestBossVictoryCommitsTintOnlyAfterExactSave(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID != content.LevelCountingHouseGate {
				continue
			}
			for j := range set.Levels[i].Level.Objects {
				object := &set.Levels[i].Level.Objects[j]
				switch object.ID {
				case "gate-boss":
					object.Position.X, object.Bounds.X = 110, 90
				case "gate-relay":
					object.Position.X, object.Bounds.X = 70, 60
				}
			}
		}
		for i := range set.Bosses {
			if set.Bosses[i].ID == content.BossRook {
				for j := range set.Bosses[i].Attacks {
					// Aim into the empty lane so knockback cannot move the
					// player out of range during this save-boundary route.
					set.Bosses[i].Attacks[j].Target = content.BossTargetArea
					set.Bosses[i].Attacks[j].Damage = 1
				}
			}
		}
	})
	snapshot := levelProgressBefore(t, service, set, content.LevelCountingHouseGate)
	snapshot, err := service.campaign.Checkpoint(t.Context(), snapshot, "gate-arena-start")
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, snapshot)
	inactive := evidenceView(t, service)
	if len(inactive.Boss.Relays) != 1 || inactive.Boss.Relays[0].Required || !slices.ContainsFunc(inactive.World.Markers, func(marker WorldMarker) bool { return marker.Kind == "relay" && marker.Key == content.StateDefeated }) {
		t.Fatal("non-required live relay did not publish its inactive marker")
	}
	regenerateSockets(t, service, simulation.LeftLeg)
	before := service.committed.Data(t.Context())

	for ticks := 0; ticks < 4000 && service.policy.State() == StateActive; ticks++ {
		command := simulation.PlayerCommand{}
		if ticks%55 == 0 {
			command.Edges = []simulation.PlayerEdge{{Action: settings.Melee}, {Action: settings.Melee, Pressed: true}}
		}
		levelSessionTick(t, service, command)
	}

	pending := evidenceView(t, service)
	if pending.Save != SavePending || store.last().Proposal.Data(t.Context()).Regrown != 4 || !reflect.DeepEqual(before, service.committed.Data(t.Context())) || !slices.ContainsFunc(pending.World.Markers, func(marker WorldMarker) bool { return marker.Kind == "boss" && marker.Key == content.StatePending }) {
		t.Fatalf("boss victory did not remain pending with its private socket mask: save=%s boss=%+v player=%+v", pending.Save, service.world.Boss(t.Context()), pending.Player)
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	failed := frame(t, service, FrameInput{})
	if failed.Save != SaveError || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("failed victory installed its boss fact or regrown mask")
	}
	choose(t, service, "retry_save", "")
	saved := acknowledgeLevelSave(t, service, store)

	if service.committed.Data(t.Context()).Regrown != 4 || !slices.Contains(service.committed.Data(t.Context()).Defeated, content.BossRook) || !slices.ContainsFunc(saved.World.Markers, func(marker WorldMarker) bool { return marker.Kind == "boss" && marker.Key == content.StateDefeated }) || saved.Boss.Telegraph {
		t.Fatal("exact victory acknowledgment lost tint or failed to publish defeat")
	}
}
