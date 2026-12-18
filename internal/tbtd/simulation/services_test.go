// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
)

const serviceCampaignID = "00000000-0000-4000-8000-000000000001"

func serviceAck(snapshot campaign.Snapshot) ServiceAcknowledgment {
	data := snapshot.Data(context.Background())
	return ServiceAcknowledgment{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence, Snapshot: snapshot}
}

func TestServiceTicketViewsUseCommittedProgress(t *testing.T) {
	world := readyDeposit(t)
	owner, manifest, committed := world.level.owner, world.level.manifest, world.level.committed
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}

	active, err := world.ServiceTicket(t.Context(), owner, manifest, committed, content.TaskDepositStairs)
	if err != nil {
		t.Fatal(err)
	}

	if active.Receipt != nil || active.Service.Status != ServicePending || committed.Credits()+1 != proposal.Credits() {
		t.Fatal("pending proposal published a receipt")
	}
	blocked, err := world.ServiceTicket(t.Context(), owner, manifest, committed, content.TaskPassageGate)
	if err != nil || blocked.Service.Status != ServiceBlocked || len(blocked.Missing) == 0 {
		t.Fatalf("blocked: %+v %v", blocked, err)
	}
	if _, err = world.ServiceTicket(t.Context(), owner, manifest, committed, content.TaskClosingSeal); err == nil {
		t.Fatal("closing treated as an ordinary service family")
	}
	view, err := world.ServiceTicket(t.Context(), owner, manifest, proposal, content.TaskDepositStairs)
	if err != nil || view.Receipt == nil || view.Service.Status != ServiceCertified {
		t.Fatalf("receipt query: %+v %v", view, err)
	}
	view.Receipt.Certification.EvidenceObjects[0] = "changed"
	again, err := world.ServiceTicket(t.Context(), owner, manifest, proposal, content.TaskDepositStairs)
	if err != nil || again.Receipt.Certification.EvidenceObjects[0] == "changed" {
		t.Fatal("receipt view aliases committed campaign")
	}
}

func TestServiceAcknowledgmentPreservesLivingState(t *testing.T) {
	world := readyDeposit(t)
	world.state.Health, world.state.Feces = 37, 1
	position := world.state.Player
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}

	err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal))
	if err != nil {
		t.Fatal(err)
	}

	if world.state.Player != position || world.state.Health != 37 || world.state.Feces != 1 || world.ServiceView(t.Context()).Status != ServiceCertified {
		t.Fatal("acknowledgment restored or consumed living resources")
	}
	view := world.ServiceView(t.Context())
	view.Receipt.Certification.EvidenceObjects[0] = "changed"
	if world.ServiceView(t.Context()).Receipt.Certification.EvidenceObjects[0] == "changed" {
		t.Fatal("receipt interaction exposed mutable world state")
	}
}

func TestServiceReceiptDoesNotPublishPendingProof(t *testing.T) {
	world := readyDeposit(t)
	committed := world.level.committed
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}

	receipt, err := world.ServiceReceipt(t.Context(), world.level.owner, committed, content.TaskDepositStairs)
	if err != nil {
		t.Fatal(err)
	}

	if receipt != nil {
		t.Fatal("pending completion published as receipt")
	}
	receipt, err = world.ServiceReceipt(t.Context(), world.level.owner, proposal, content.TaskDepositStairs)
	if err != nil || receipt == nil || receipt.Certification.Deed != content.TaskDepositStairs {
		t.Fatalf("saved receipt unavailable: %+v %v", receipt, err)
	}
}

func TestServiceFailureAndRestartRestoreAttemptNotPhysicalWork(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	levelHold(t, world, "stairs-switch")
	if world.ServiceView(t.Context()).Status != ServiceFailed || !world.ServiceView(t.Context()).FuseTripped {
		t.Fatal("early bypass did not fail the trial")
	}

	restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, committed)
	if err != nil {
		t.Fatal(err)
	}

	view := restored.ServiceView(t.Context())
	if view.Status != ServiceActive || view.Attempt != 1 || view.FuseTripped || view.PaddleLatched || restored.level.committed.Credits() != committed.Credits() {
		t.Fatalf("restart retained uncommitted failure or lost receipts: %+v", view)
	}
}

func TestRescueSweepStopsAtSolidObject(t *testing.T) {
	world := combatWorld(t)
	addObject(t, world, "wall", ObjectBreakable, Rect{X: 40, Width: 10, Height: 58})

	got := world.rescueStep(Rect{X: 0, Width: 28, Height: 58}, 30)

	if got != 12 {
		t.Fatalf("rescue crossed a solid object: %v", got)
	}
}

func TestServiceLethalInterruptionBeforeHold(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, true, nil)
	for i := range world.objects.items {
		if world.objects.items[i].Kind == ObjectTrolley {
			world.objects.items[i].Bounds.X = 680
		}
	}
	world.syncObjectPlatforms()
	levelPosition(t, world, 790, 0)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	levelTicks(t, world, 33)
	command := levelCommand(PlayerCommand{})
	command.Objects.Feces.Limb.Combat.Hits = []DamageHit{{Attacker: "hazard", Attack: "one", Kind: LethalDamage, Amount: 100, Direction: 1}}

	err := world.StepLevel(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}

	if !world.motion.dead || world.service.pending != nil || committed.Credits() != 0 {
		t.Fatal("unfinished hold granted evidence")
	}
	if _, err = world.PrepareLevelService(t.Context(), levelTransition(t, world)); err == nil {
		t.Fatal("unfinished hold prepared a certification")
	}
}

func TestRefillRemainsTransientDuringActiveTicket(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, true, nil)
	position := Vector{X: centerX(world.state.Player.Bounds), Y: world.state.Player.Bounds.Y}
	if err := world.AddRefillStation(t.Context(), RefillStation{ID: "supply", Position: position}); err != nil {
		t.Fatal(err)
	}
	world.state.Feces = 0
	before := committed.Data(t.Context())
	command := FecesCommand{Station: "supply", Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}}}}}

	fecesTick(t, world, command)
	fecesTicks(t, world, 179)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Interact)}})

	if world.state.Feces != 5 || !reflect.DeepEqual(before, world.level.committed.Data(t.Context())) || world.levelBusy() {
		t.Fatal("refill created campaign work or blocked the active ticket")
	}
}
