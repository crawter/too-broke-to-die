// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/settings"
)

func levelWorldFixture(t *testing.T, id content.LocationID, active bool, customize func(*content.LevelSet)) (*World, campaign.Snapshot) {
	t.Helper()
	ctx := t.Context()
	set, err := contenttest.Complete(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if customize != nil {
		customize(set)
	}
	text, err := contenttest.Texts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Complete, text); err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(ctx, set)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}
	var committed campaign.Snapshot
	for _, document := range set.Levels {
		if document.Level.ID == id {
			if active {
				if len(document.Tasks) == 0 {
					t.Fatal("fixture has no service")
				}
				committed, err = owner.Accept(ctx, committed, document.Tasks[0].ID)
				if err != nil {
					t.Fatal(err)
				}
			}
			world, buildErr := NewLevelWorld(ctx, owner, manifest, committed)
			if buildErr != nil {
				t.Fatal(buildErr)
			}
			return world, committed
		}
		if document.Level.Boss != "" {
			committed, err = owner.DefeatBoss(ctx, committed, document.Level.Boss)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, task := range document.Tasks {
			committed, err = owner.Accept(ctx, committed, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, _ := committed.ActiveAttempt()
			event := campaign.Certification{Deed: task.ID, Attempt: attempt.Number, Evidence: string(task.Evidence), Trigger: string(task.ReceiptText), HoldMilliseconds: 300}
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
			committed, _, err = owner.Apply(ctx, committed, event)
			if err != nil {
				t.Fatal(err)
			}
		}
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Evidence: observation.Evidence, Scenes: observation.Scenes})
		}
		committed, err = owner.ExitLevel(ctx, committed, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("missing level %s", id)
	return nil, campaign.Snapshot{}
}

func levelCommand(player PlayerCommand) ServiceCommand {
	return ServiceCommand{Objects: ObjectCommand{Feces: FecesCommand{Limb: LimbCommand{Combat: CombatCommand{Player: player, Visible: Rect{X: 0, Y: -20, Width: 1200, Height: 520}}}}}}
}

func levelTick(t *testing.T, world *World, player PlayerCommand) {
	t.Helper()
	if err := world.StepLevel(t.Context(), levelCommand(player)); err != nil {
		t.Fatal(err)
	}
}

func levelTicks(t *testing.T, world *World, ticks int) {
	t.Helper()
	for range ticks {
		levelTick(t, world, PlayerCommand{})
	}
}

func levelPosition(t *testing.T, world *World, x, y float64) {
	t.Helper()
	world.state.Player.Bounds = Rect{X: x, Y: y, Width: PlayerWidth, Height: PlayerHeight}
	world.state.Player.Velocity = Vector{}
	world.motion.action, world.motion.actionUntil = FreeAction, 0
	support, err := world.grid.Support(t.Context(), world.state.Player.Bounds, platformColliders(world.state.Platforms), "")
	if err != nil {
		t.Fatal(err)
	}
	world.state.Player.Support = support
}

func levelHold(t *testing.T, world *World, id content.ObjectID) {
	t.Helper()
	var box Rect
	for _, entity := range world.state.Entities {
		if entity.ID == id {
			box = Rect{X: entity.Position.X - PlayerWidth/2, Y: entity.Position.Y}
		}
	}
	for _, adult := range world.combat.civilians {
		if adult.ID == string(id) {
			box = Rect{X: adult.Bounds.X - PlayerWidth, Y: adult.Bounds.Y}
		}
	}
	levelPosition(t, world, box.X, box.Y)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Interact), press(settings.Interact)}})
	levelTicks(t, world, 35)
	if !slices.ContainsFunc(world.InteractionView(t.Context()).Events, func(event InteractionEvent) bool { return event.Kind == "completed" && event.Target == string(id) }) {
		t.Fatalf("hold did not complete for %s: %+v", id, world.InteractionView(t.Context()))
	}
}

func levelTransition(t *testing.T, world *World) campaign.Transition {
	t.Helper()
	return campaign.Transition{CampaignID: serviceCampaignID, Sequence: world.level.committed.Data(t.Context()).OperationSequence + 1}
}

func levelAttempt(t *testing.T, world *World, action campaign.AttemptAction) campaign.Snapshot {
	t.Helper()
	id := world.service.attempt.Deed
	if id == "" {
		id = world.level.document.Tasks[0].ID
	}
	var terminal content.ObjectID
	for _, binding := range world.level.document.Tasks[0].Bindings {
		if binding.Role == content.RoleTerminal {
			terminal = binding.Object
		}
	}
	levelHold(t, world, terminal)
	if _, err := world.RequestLevelService(t.Context(), action, id); err != nil {
		t.Fatal(err)
	}
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}
	if err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	return proposal
}

func levelView(t *testing.T, world *World) LevelView {
	t.Helper()
	view, err := world.LevelView(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestLevelWorldConstructionAndIsolation(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		geometry := &set.Levels[0].Level.Sections[0].Geometry
		geometry.Solids = append(geometry.Solids, content.Rect{X: 400, Width: 20, Height: 100})
		geometry.OneWay = append(geometry.OneWay, content.Rect{X: 80, Y: 100, Width: 100, Height: 10})
		geometry.Lethal = append(geometry.Lethal, content.Rect{X: 1000, Width: 40, Height: 40})
		geometry.Colliders = append(geometry.Colliders, content.BayCollider{ID: "marked-solid", Kind: "solid", Bounds: content.Rect{X: 500, Width: 20, Height: 100}})
	})

	colliders, err := world.Query(t.Context(), Rect{X: 0, Y: -20, Width: 1200, Height: 520})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(colliders, func(collider Collider) bool { return collider.ID == "one-way-000" && collider.Kind == OneWay }) || !slices.ContainsFunc(colliders, func(collider Collider) bool { return collider.ID == "solid-000" && collider.Kind == Solid }) || !slices.ContainsFunc(colliders, func(collider Collider) bool { return collider.ID == "terrain-marked-solid" }) {
		t.Fatalf("section terrain missing: %+v", colliders)
	}
	if len(world.state.Emergencies) != 0 || len(world.lethal) != 1 || world.state.Anchor != "quay-start" || len(world.Objects(t.Context())) != 1 {
		t.Fatal("template-free construction did not use authored data")
	}
	document, err := world.LevelContent(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	document.Level.Sections[0].Geometry.Features[0].X = 999
	view := levelView(t, world)
	view.Features[0].X = 888
	view.Events[0].Section = "changed"
	if levelView(t, world).Features[0].X != 300 || levelView(t, world).Events[0].Section != "quay-work" || committed.Credits() != 0 {
		t.Fatal("content or presentation alias escaped")
	}
	levelPosition(t, world, 1002, 0)

	levelTick(t, world, PlayerCommand{})

	if !world.PlayerStatus().Dead {
		t.Fatal("authored lethal region did not execute")
	}
}

func TestLevelTutorialUsesRetainedChannelsAndMovement(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		set.Levels[0].Level.Sections[0].Geometry.OneWay = []content.Rect{{X: 0, Y: 100, Width: 170, Height: 8}}
	})

	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.RemoveLimb)}})
	levelTicks(t, world, 41)

	if world.motion.limbs != AllLimbs&^LeftArm || world.state.Health != 92 || !slices.ContainsFunc(levelView(t, world).Events, func(event LevelEvent) bool {
		return event.Kind == content.TriggerLimbRemoved && event.Socket == SocketLeftArm
	}) {
		t.Fatal("safe removal did not publish its socket event")
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	levelTicks(t, world, 47)
	if world.motion.limbs != AllLimbs || !slices.ContainsFunc(levelView(t, world).Events, func(event LevelEvent) bool {
		return event.Kind == content.TriggerLimbReplaced && event.Socket == SocketLeftArm
	}) {
		t.Fatal("replacement did not publish its socket event")
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Interact), press(settings.Jump)}})
	if world.state.Player.Velocity.Y <= 0 {
		t.Fatal("safe jump unavailable")
	}
	levelPosition(t, world, 40, 108)
	levelTick(t, world, PlayerCommand{Down: true, Edges: []PlayerEdge{release(settings.Jump), press(settings.Jump)}})
	if world.motion.drop != "one-way-000" || world.state.Player.Velocity.Y >= 0 {
		t.Fatal("drop-through unavailable")
	}
	levelPosition(t, world, 40, 0)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})
	if world.PlayerStatus().Action != EvadeAction || !world.PlayerStatus().OrdinaryImmune {
		t.Fatal("retained evade unavailable")
	}
}

func TestLevelFreightPublicationTravelAndExit(t *testing.T) {
	ctx := t.Context()
	world, original := levelWorldFixture(t, content.LevelLanternQuay, false, nil)
	levelAttempt(t, world, campaign.AttemptAccept)
	levelPosition(t, world, 152, 0)

	for ticks := 0; ticks < 700 && !world.supplyReady(); ticks++ {
		levelTick(t, world, PlayerCommand{Move: 1})
	}

	if world.ServiceView(ctx).Status != ServiceEvidenceReady || original.Credits() != 0 {
		t.Fatal("Freight did not reach its marked zone")
	}
	levelHold(t, world, "quay-terminal")
	proposal, err := world.PrepareLevelService(ctx, levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}
	if world.ServiceView(ctx).Status != ServicePending || len(world.state.Receipts) != 0 || proposal.Credits() != 1 {
		t.Fatal("proposed Freight published before storage")
	}
	failed := serviceAck(proposal)
	failed.Succeeded = false
	if err = world.AcknowledgeLevelService(ctx, failed); err == nil {
		t.Fatal("failed save published")
	}
	wrong := serviceAck(proposal)
	wrong.Sequence++
	if err = world.AcknowledgeLevelService(ctx, wrong); err == nil {
		t.Fatal("mismatched save published")
	}
	if err = world.AcknowledgeLevelService(ctx, serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if world.ServiceView(ctx).Status != ServiceCertified || len(world.state.Receipts) != 1 || !slices.ContainsFunc(levelView(t, world).Events, func(event LevelEvent) bool {
		return event.Kind == content.TriggerReceiptCommitted && event.Receipt == "t-freight-quay"
	}) {
		t.Fatal("exact acknowledgment did not publish receipt")
	}
	restored, err := NewLevelWorld(ctx, world.level.owner, world.level.manifest, proposal)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.state.Receipts) != 1 || restored.ServiceView(ctx).Status != "" {
		t.Fatal("restart duplicated receipt or restored partial work")
	}
	levelPosition(t, world, 1110, 0)
	if err = world.EnterSection(ctx, "quay-exit"); err != nil {
		t.Fatal(err)
	}
	view := levelView(t, world)
	if len(view.Gates) != 1 || !view.Gates[0].Open || view.Exit.Ready {
		t.Fatal("committed route gate or exit position")
	}
	levelPosition(t, world, 1110, 0)
	exit := campaign.LevelExitCandidate{Level: "lantern-quay", Observations: []campaign.ObservationCandidate{{ID: "o-lantern-quay-evidence", Evidence: []content.EvidenceID{"k01", "k02"}, Scenes: []string{"quay-proof"}}}}
	transition := levelTransition(t, world)
	transition.LevelExit = &exit
	exitProposal, err := world.PrepareLevelProgress(ctx, transition)
	if err != nil {
		t.Fatal(err)
	}
	if levelView(t, world).Exit.Exited || len(world.level.committed.Data(ctx).Checkpoints) != 0 {
		t.Fatal("exit was published while pending")
	}
	failed = serviceAck(exitProposal)
	failed.Succeeded = false
	if err = world.AcknowledgeLevelProgress(ctx, failed); err == nil {
		t.Fatal("failed exit published")
	}
	wrong = serviceAck(proposal)
	if err = world.AcknowledgeLevelProgress(ctx, wrong); err == nil {
		t.Fatal("mismatched exit published")
	}
	if err = world.AcknowledgeLevelProgress(ctx, serviceAck(exitProposal)); err != nil {
		t.Fatal(err)
	}
	if !levelView(t, world).Exit.Exited || levelView(t, world).StateKey != content.StateSaved || levelView(t, world).Exit.Pending || len(exitProposal.Data(ctx).Checkpoints) != 1 || len(exitProposal.Data(ctx).Observations) != 1 {
		t.Fatal("exit did not save evidence and checkpoint together")
	}
	if err = world.StepLevel(ctx, levelCommand(PlayerCommand{})); err == nil {
		t.Fatal("exited world kept running")
	}
	next, err := NewLevelWorld(ctx, world.level.owner, world.level.manifest, exitProposal)
	if err != nil {
		t.Fatal(err)
	}
	if next.state.Location != "brass-stairs" || next.state.Anchor != "stairs-start" || len(next.state.Receipts) != 1 || len(next.level.committed.Data(ctx).Checkpoints) != 1 || len(next.level.committed.Data(ctx).Observations) != 1 {
		t.Fatal("checkpoint destination was not restored without duplicating evidence")
	}
}

func TestLevelFamiliesResetAndAbandon(t *testing.T) {
	for _, test := range []struct {
		name  string
		level content.LocationID
		task  content.DeedID
	}{
		{name: "Freight", level: content.LevelLanternQuay, task: content.TaskFreightQuay},
		{name: "Deposit", level: content.LevelBrassStairs, task: content.TaskDepositStairs},
		{name: "Passage", level: content.LevelPierNine, task: content.TaskPassagePier},
		{name: "Witnessed Act", level: content.LevelTallyLoft, task: content.TaskWitnessLoft},
	} {
		t.Run(test.name, func(t *testing.T) {
			world, original := levelWorldFixture(t, test.level, true, nil)
			before := original.Credits()

			reset := levelAttempt(t, world, campaign.AttemptReset)
			abandoned := levelAttempt(t, world, campaign.AttemptAbandon)
			levelAttempt(t, world, campaign.AttemptAccept)

			attempt, ok := reset.ActiveAttempt()
			if !ok || attempt.Number != 2 || world.service.attempt.Deed != test.task || world.service.attempt.Number != 3 || abandoned.Data(t.Context()).Active != "" || world.level.committed.Credits() != before || world.service.following || world.serviceReady() {
				t.Fatal("family lifecycle did not use the retained attempt transitions")
			}
		})
	}
}

func TestLevelHazardsAndRollback(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		set.Levels[0].Level.Sections[0].Geometry.Hazards = []content.BayHazard{{Bounds: content.Rect{X: 600, Width: 100, Height: 120}, Waiting: content.Rect{X: 400, Width: 100, Height: 120}, WarningMS: 10, ActiveMS: 10, InactiveMS: 10, OffsetMS: 10, Lethal: true}}
		set.Levels[0].Level.Sections[0].Geometry.Colliders = []content.BayCollider{{ID: "quay-crusher", Kind: "crusher", Bounds: content.Rect{X: 600, Width: 100, Height: 120}}}
	})
	for _, test := range []struct {
		ticks int
		phase HazardPhase
	}{
		{ticks: 0, phase: HazardSafe},
		{ticks: 2, phase: HazardWarning},
		{ticks: 2, phase: HazardActive},
		{ticks: 2, phase: HazardSafe},
		{ticks: 2, phase: HazardWarning},
	} {
		levelTicks(t, world, test.ticks)
		if got := world.Hazards(t.Context()); len(got) != 1 || got[0].Phase != test.phase || !got[0].Lethal {
			t.Fatalf("hazard phase: %+v, want %s", got, test.phase)
		}
	}
	before, view := cloneState(world.state), levelView(t, world)

	err := world.StepLevel(t.Context(), levelCommand(PlayerCommand{Move: 2}))

	if err == nil || !reflect.DeepEqual(before, world.state) || !reflect.DeepEqual(view, levelView(t, world)) {
		t.Fatal("invalid tick changed level state")
	}
	levelTicks(t, world, 2)
	levelPosition(t, world, 610, 0)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})
	if !world.motion.dead || world.state.Health != 0 {
		t.Fatal("active lethal hazard did not bypass evade")
	}
}

func TestLevelClockEvidenceToleranceAndRetry(t *testing.T) {
	for _, test := range []struct {
		name     string
		interval int
		pass     bool
	}{
		{name: "too early", interval: 107},
		{name: "lower boundary", interval: 108, pass: true},
		{name: "stamped interval", interval: 120, pass: true},
		{name: "upper boundary", interval: 132, pass: true},
		{name: "expired", interval: 133},
	} {
		t.Run(test.name, func(t *testing.T) {
			world, committed := levelWorldFixture(t, content.LevelTallyLoft, true, nil)
			levelHold(t, world, "loft-recorder")
			levelTicks(t, world, test.interval-1)
			world.combat.projectiles = append(world.combat.projectiles, Projectile{ID: "measured-shot", Attacker: "player", Attack: "clock-impact", Position: Vector{X: 588, Y: 20}, Velocity: Vector{X: 600}, PlayerOwned: true})

			levelTick(t, world, PlayerCommand{})

			view := world.ServiceView(t.Context())
			if test.pass {
				if view.Status != ServiceEvidenceReady || view.MeasuredTicks != test.interval || view.StampedTicks != 120 || view.ToleranceTicks != 12 {
					t.Fatalf("equipment measurement: %+v", view)
				}
				levelHold(t, world, "loft-terminal")
				proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
				if err != nil {
					t.Fatal(err)
				}
				if world.level.committed.Credits() != committed.Credits() {
					t.Fatal("equipment receipt published early")
				}
				if err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal)); err != nil {
					t.Fatal(err)
				}
				receipt := world.ServiceView(t.Context()).Receipt
				if receipt == nil || receipt.Certification.Evidence != "timed-act" || receipt.Certification.MeasuredTicks != test.interval || len(receipt.Certification.EvidenceObjects) != 2 || receipt.Certification.EvidenceObjects[0] != "loft-recorder" || receipt.Certification.EvidenceObjects[1] != "loft-target" {
					t.Fatal("clock did not certify only bound equipment and measured timing")
				}
			} else {
				if view.Status != ServiceFailed || world.service.pending != nil {
					t.Fatalf("invalid trial became certifiable: %+v", view)
				}
				levelAttempt(t, world, campaign.AttemptReset)
				if world.ServiceView(t.Context()).Status != ServiceActive || world.service.recorder || world.service.camera || world.service.measured != 0 || world.service.attempt.Number != 2 {
					t.Fatal("failed trial was not retryable")
				}
				levelHold(t, world, "loft-recorder")
				levelTicks(t, world, 119)
				world.combat.projectiles = append(world.combat.projectiles, Projectile{ID: "retry-shot", Attacker: "player", Attack: "retry", Position: Vector{X: 588, Y: 20}, Velocity: Vector{X: 600}, PlayerOwned: true})
				levelTick(t, world, PlayerCommand{})
				if world.ServiceView(t.Context()).Status != ServiceEvidenceReady || world.service.measured != 120 {
					t.Fatal("reset clock trial could not produce valid equipment proof")
				}
			}
		})
	}
}

func TestLevelClockRequiresRecorderAndRealTarget(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelTallyLoft, true, nil)
	world.combat.projectiles = []Projectile{{ID: "unrecorded-shot", Attacker: "player", Attack: "unrecorded", Position: Vector{X: 588, Y: 20}, Velocity: Vector{X: 600}, PlayerOwned: true}}

	levelTick(t, world, PlayerCommand{})

	if world.ServiceView(t.Context()).Status != ServiceFailed || !world.service.fouled || world.service.pending != nil {
		t.Fatal("unrecorded impact produced clock proof")
	}
}

func levelHolder(t *testing.T, world *World, role content.ObjectRole) PuzzleObject {
	t.Helper()
	for _, object := range world.objects.items {
		if object.ID == string(world.service.roles[role]) {
			return object
		}
	}
	t.Fatalf("missing holder %s", role)
	return PuzzleObject{}
}

func levelProof(t *testing.T, world *World, role content.ObjectRole, airborne bool) {
	t.Helper()
	holder := levelHolder(t, world, role)
	world.initLimbs()
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^LeftArm); err != nil {
		t.Fatal(err)
	}
	limb := LimbObject{ID: "bound-proof", Socket: SocketLeftArm, Generation: world.limbs.generation, Position: Vector{X: centerX(holder.Bounds), Y: holder.Bounds.Y + Tolerance}}
	if airborne {
		limb.Airborne, limb.Bounced = true, true
		limb.Velocity.Y = -10
		limb.FlightTick = world.state.Tick
		if role == content.RolePaddle {
			limb.Position = Vector{X: holder.Bounds.X - 2, Y: centerY(holder.Bounds)}
			limb.Velocity = Vector{X: 600}
			limb.Damaging = true
		}
	}
	world.limbs.objects = []LimbObject{limb}
}

func TestLevelEvidencePreservesBothHoldersAtBothBoundaries(t *testing.T) {
	for _, test := range []struct {
		name  string
		level content.LocationID
		role  content.ObjectRole
	}{
		{name: "receiver", level: content.LevelBrassStairs, role: content.RolePaddle},
		{name: "plate", level: content.LevelPierNine, role: content.RolePlate},
	} {
		for _, timing := range []struct {
			name    string
			late    bool
			elapsed int
		}{
			{name: "channel start"},
			{name: "mid channel", late: true, elapsed: 88},
			{name: "completion tick", late: true, elapsed: 178},
		} {
			t.Run(test.name+"/"+timing.name, func(t *testing.T) {
				world, committed := levelWorldFixture(t, test.level, true, nil)
				world.initLimbs()
				if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^LeftArm); err != nil {
					t.Fatal(err)
				}
				if timing.late {
					levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
					levelTicks(t, world, timing.elapsed)
				}
				levelProof(t, world, test.role, timing.late)
				levelTick(t, world, PlayerCommand{})
				if !timing.late {
					levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
				}
				if test.role == content.RolePlate {
					if err := world.LatchPlate(t.Context(), string(world.service.roles[content.RolePlate])); err != nil {
						t.Fatal(err)
					}
				}
				before, holder := world.LimbView(t.Context()), levelHolder(t, world, test.role)
				holders := world.Objects(t.Context())

				levelTicks(t, world, 180)

				after := world.LimbView(t.Context())
				if after.Invalid != RegenEvidenceUnsaved || after.Generation != before.Generation || after.Attached != before.Attached || !reflect.DeepEqual(after.Objects, before.Objects) || holder != levelHolder(t, world, test.role) || !reflect.DeepEqual(holders, world.Objects(t.Context())) || len(levelView(t, world).Evidence) != 1 {
					t.Fatalf("new world path destroyed bound proof: %+v", after)
				}
				binding := levelView(t, world).Evidence[0]
				if binding.Attempt != evidenceAttempt(world.service.attempt) || binding.Limb != "bound-proof" || binding.Holder != content.ObjectID(holder.ID) {
					t.Fatal("proof identity is incomplete")
				}
				restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, committed)
				if err != nil {
					t.Fatal(err)
				}
				if len(restored.limbs.evidence) != 0 || len(restored.LimbView(t.Context()).Objects) != 0 || restored.LimbView(t.Context()).Attached != AllLimbs {
					t.Fatal("transient proof or partial limbs were persisted")
				}
			})
		}
	}
}

func TestLevelDepositGraftOnlyAndExactProofAcknowledgment(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	world.combat.projectiles = []Projectile{{ID: "ordinary-weight", Attacker: "player", Attack: "not-a-graft", Position: Vector{X: 388, Y: 20}, Velocity: Vector{X: 600}, PlayerOwned: true}}
	levelTick(t, world, PlayerCommand{})
	if levelHolder(t, world, content.RolePaddle).Latched || world.service.paddle {
		t.Fatal("ordinary tally weight closed the graft-only contact")
	}
	levelPosition(t, world, 310, 0)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.RemoveLimb)}})
	levelTicks(t, world, 41)
	levelTick(t, world, PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}})
	for ticks := 0; ticks < 80 && !world.service.paddle; ticks++ {
		levelTick(t, world, PlayerCommand{})
	}

	if !world.service.paddle || !levelHolder(t, world, content.RolePaddle).Latched || world.LimbView(t.Context()).Objects[0].Airborne {
		t.Fatal("graft did not seat and close the contact")
	}
	levelHold(t, world, "stairs-switch")
	if world.ServiceView(t.Context()).Status != ServiceEvidenceReady || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
		t.Fatal("ready evidence released protection")
	}
	before, holder := world.LimbView(t.Context()), levelHolder(t, world, content.RolePaddle)
	levelHold(t, world, "stairs-terminal")
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}
	attempt := world.service.attempt
	if err = world.MarkEvidenceProposed(t.Context(), attempt, "continuity-proof"); err != nil {
		t.Fatal(err)
	}
	if err = world.AckEvidenceSaved(t.Context(), attempt, "continuity-proof"); err == nil {
		t.Fatal("pending proof was released")
	}
	for _, acknowledgment := range []ServiceAcknowledgment{
		{Succeeded: false, Snapshot: proposal},
		serviceAck(committed),
	} {
		if err = world.AcknowledgeLevelService(t.Context(), acknowledgment); err == nil {
			t.Fatal("failed or mismatched save published")
		}
		if after := world.LimbView(t.Context()); after.Invalid != RegenEvidenceUnsaved || !reflect.DeepEqual(before.Objects, after.Objects) || after.Generation != before.Generation || holder != levelHolder(t, world, content.RolePaddle) {
			t.Fatal("unacknowledged save lost holder state")
		}
	}
	if err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if err = world.AckEvidenceSaved(t.Context(), attempt, "wrong-proof"); err == nil || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
		t.Fatal("wrong proof identity released evidence")
	}
	levelPosition(t, world, 1110, 0)
	if err = world.EnterSection(t.Context(), "stairs-exit"); err == nil {
		t.Fatal("section travel discarded proof before its exact acknowledgment")
	}
	if err = world.AckEvidenceSaved(t.Context(), attempt, "continuity-proof"); err != nil {
		t.Fatal(err)
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
	levelTicks(t, world, 179)
	if after := world.LimbView(t.Context()); after.Invalid != "" || after.Attached != AllLimbs || after.Generation != before.Generation+1 || len(after.Objects) != 0 {
		t.Fatalf("saved proof blocked ordinary regrowth: %+v", after)
	}
	levelHold(t, world, "stairs-terminal")
	receipt, err := world.RequestLevelService(t.Context(), campaign.AttemptAccept, content.TaskDepositStairs)
	if err != nil {
		t.Fatal(err)
	}
	if receipt == nil || !reflect.DeepEqual(receipt, world.ServiceView(t.Context()).Receipt) || proposal.Credits() != committed.Credits()+1 {
		t.Fatal("identical receipt lookup duplicated or changed the receipt")
	}
}

func TestLevelResetAndAbandonDiscardProtectedBindingOnlyAfterSave(t *testing.T) {
	for _, test := range []struct {
		name  string
		level content.LocationID
		role  content.ObjectRole
	}{
		{name: "receiver", level: content.LevelBrassStairs, role: content.RolePaddle},
		{name: "plate", level: content.LevelPierNine, role: content.RolePlate},
	} {
		for _, action := range []campaign.AttemptAction{campaign.AttemptReset, campaign.AttemptAbandon} {
			t.Run(test.name+"/"+string(action), func(t *testing.T) {
				world, committed := levelWorldFixture(t, test.level, true, nil)
				levelProof(t, world, test.role, true)
				levelTick(t, world, PlayerCommand{})
				if test.role == content.RolePlate {
					if err := world.LatchPlate(t.Context(), string(world.service.roles[content.RolePlate])); err != nil {
						t.Fatal(err)
					}
				}
				levelHold(t, world, world.service.roles[content.RoleTerminal])
				before := world.LimbView(t.Context())
				if _, err := world.RequestLevelService(t.Context(), action, world.service.attempt.Deed); err != nil {
					t.Fatal(err)
				}
				proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
				if err != nil {
					t.Fatal(err)
				}
				if world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved || !reflect.DeepEqual(before.Objects, world.LimbView(t.Context()).Objects) {
					t.Fatal("proposal discarded protected proof")
				}
				failed := serviceAck(proposal)
				failed.Succeeded = false
				if err = world.AcknowledgeLevelService(t.Context(), failed); err == nil {
					t.Fatal("failed reset acknowledged")
				}

				err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal))
				if err != nil {
					t.Fatal(err)
				}

				after := world.LimbView(t.Context())
				if len(world.limbs.evidence) != 0 || after.Invalid != "" || len(after.Objects) != 1 || after.Generation != before.Generation || after.Objects[0].Position == before.Objects[0].Position || world.level.committed.Credits() != committed.Credits() || world.service.following {
					t.Fatal("attempt transition lost a limb or retained discarded evidence")
				}
			})
		}
	}
}

func TestLevelPassageBindsActorLatchAndSafeWindow(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelPierNine, true, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID == content.LevelPierNine {
				set.Levels[i].Level.Sections[0].Geometry.Hazards = []content.BayHazard{{Bounds: content.Rect{X: 600, Width: 100, Height: 120}, Waiting: content.Rect{X: 520, Width: 60, Height: 120}, WarningMS: 1000, ActiveMS: 1000, InactiveMS: 5000}}
			}
		}
	})
	levelHold(t, world, "pier-adult")
	if world.service.following || world.service.invalid != "latch_gate_before_following" {
		t.Fatal("Passage started without its latched gate")
	}
	levelProof(t, world, content.RolePlate, true)
	levelTick(t, world, PlayerCommand{})
	levelHold(t, world, "pier-latch")
	if !world.rescueGateLatched() {
		t.Fatal("bound plate and latch did not open the Passage gate")
	}

	world.rescueInteraction("not-the-bound-adult", nil)
	if world.service.following {
		t.Fatal("unbound actor started following")
	}
	levelHold(t, world, "pier-adult")

	following := levelView(t, world).Following
	if !following.Following || !following.Latched || following.Actor != "pier-adult" || following.Gate != "pier-gate" || following.Attempt.Deed != "t-passage-pier" || following.Attempt.Number != 1 {
		t.Fatalf("following has no complete attempt binding: %+v", following)
	}
	world.rescueInteraction("not-the-bound-adult", nil)
	levelPosition(t, world, 1000, 0)
	for ticks := 0; ticks < 500 && !world.service.waiting; ticks++ {
		levelTick(t, world, PlayerCommand{})
	}
	if !world.service.waiting || world.service.refuge {
		t.Fatal("actor did not wait before the marked hazard")
	}
	world.encounter.elapsed = 0
	levelHold(t, world, "pier-adult")
	if !world.service.waiting || world.service.invalid != "wait_for_hazard" {
		t.Fatal("actor left waiting point during the warning")
	}
	world.encounter.elapsed = 130
	levelHold(t, world, "pier-adult")
	if !world.service.waiting || world.service.invalid != "wait_for_hazard" {
		t.Fatal("actor left waiting point during active hazard")
	}
	world.encounter.elapsed = 250
	levelHold(t, world, "pier-adult")
	levelPosition(t, world, 1000, 0)
	for ticks := 0; ticks < 500 && !world.service.refuge; ticks++ {
		levelTick(t, world, PlayerCommand{})
	}
	if !world.service.refuge || world.service.following || world.ServiceView(t.Context()).Status != ServiceEvidenceReady {
		t.Fatal("safe-window Passage did not end following at refuge")
	}
	levelHold(t, world, "pier-terminal")
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}
	attempt := world.service.attempt
	if err = world.MarkEvidenceProposed(t.Context(), attempt, "passage-proof"); err != nil {
		t.Fatal(err)
	}
	if world.service.following || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
		t.Fatal("completion restarted following or released unsaved plate proof")
	}
	proof, holders := world.LimbView(t.Context()), world.Objects(t.Context())
	failed := serviceAck(proposal)
	failed.Succeeded = false
	wrong := serviceAck(proposal)
	wrong.Sequence++
	for _, acknowledgment := range []ServiceAcknowledgment{failed, wrong} {
		if err = world.AcknowledgeLevelService(t.Context(), acknowledgment); err == nil {
			t.Fatal("unacknowledged Passage proof published")
		}
		if !reflect.DeepEqual(proof.Objects, world.LimbView(t.Context()).Objects) || !reflect.DeepEqual(holders, world.Objects(t.Context())) || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
			t.Fatal("failed or mismatched save changed the weighted, latched Passage")
		}
	}
	if err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if err = world.AckEvidenceSaved(t.Context(), attempt, "passage-proof"); err != nil {
		t.Fatal(err)
	}
	if world.ServiceView(t.Context()).Status != ServiceCertified || world.service.following || world.LimbView(t.Context()).Invalid != "" {
		t.Fatal("Passage certification did not end its bound lifecycle")
	}
}

func TestLevelPassageStopsOnFailureResetAbandonAndDeath(t *testing.T) {
	for _, test := range []struct {
		name   string
		action campaign.AttemptAction
		hit    bool
		death  bool
	}{
		{name: "reset", action: campaign.AttemptReset},
		{name: "abandon", action: campaign.AttemptAbandon},
		{name: "adult incapacitated", hit: true},
		{name: "player death", death: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			world, _ := levelWorldFixture(t, content.LevelPierNine, true, nil)
			levelProof(t, world, content.RolePlate, true)
			levelTick(t, world, PlayerCommand{})
			levelHold(t, world, "pier-latch")
			levelHold(t, world, "pier-adult")
			if !world.service.following {
				t.Fatal("fixture did not start following")
			}

			switch {
			case test.hit:
				adult := world.combat.civilians[0]
				world.combat.projectiles = []Projectile{{ID: "adult-contact", Attacker: "player", Attack: "contact", PlayerOwned: true, Position: Vector{X: adult.Bounds.X - 2, Y: adult.Bounds.Y + 20}, Velocity: Vector{X: 600}}}
				levelTick(t, world, PlayerCommand{})
			case test.death:
				command := levelCommand(PlayerCommand{})
				command.Objects.Feces.Limb.Combat.Hits = []DamageHit{{Attacker: "lethal", Attack: "death", Kind: LethalDamage, Amount: 100, Direction: 1}}
				if err := world.StepLevel(t.Context(), command); err != nil {
					t.Fatal(err)
				}
			default:
				levelAttempt(t, world, test.action)
			}

			if levelView(t, world).Following.Following || world.service.following || world.service.waiting {
				t.Fatal("following outlived its attempt lifecycle")
			}
			if (test.hit || test.death) && world.ServiceView(t.Context()).Status != ServiceFailed {
				t.Fatal("failed escort retained an active service")
			}
		})
	}
}

func TestLevelPlacementsDepartWithoutFollowing(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelTallyLoft, false, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID == content.LevelTallyLoft {
				set.Levels[i].Level.Links = append(set.Levels[i].Level.Links, content.SectionLink{From: "loft-exit", To: "loft-work", Region: content.Rect{X: 0, Width: 100, Height: 120}, Anchor: "loft-start"})
			}
		}
	})
	levelHold(t, world, "loft-adult")
	if world.service.following || levelView(t, world).Following.Actor != "" {
		t.Fatal("placement interaction started following outside Passage")
	}
	levelTick(t, world, PlayerCommand{})
	levelPosition(t, world, 1110, 0)
	if err := world.EnterSection(t.Context(), "loft-exit"); err != nil {
		t.Fatal(err)
	}
	if err := world.EnterSection(t.Context(), "loft-work"); err != nil {
		t.Fatal(err)
	}

	err := world.CompleteDeparture(t.Context(), "loft-adult")
	if err != nil {
		t.Fatal(err)
	}

	if len(world.CombatView(t.Context()).Civilians) != 0 || world.service.following {
		t.Fatal("departure became an escort")
	}
	levelPosition(t, world, 1110, 0)
	if err = world.EnterSection(t.Context(), "loft-exit"); err != nil {
		t.Fatal(err)
	}
	actors := levelView(t, world).Actors
	if len(actors) != 1 || actors[0].Actor != "loft-adult" || actors[0].Position.X != 40 || actors[0].Key != content.StateWaiting || world.service.following {
		t.Fatalf("off-screen departure did not place actor at safe pause: %+v", actors)
	}
}

func TestLevelReducedLimbRecoveryAndRoomRetention(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		set.Levels[0].Level.Links = append(set.Levels[0].Level.Links, content.SectionLink{From: "quay-exit", To: "quay-work", Region: content.Rect{X: 0, Width: 100, Height: 120}, Anchor: "quay-start"})
	})
	world.initLimbs()
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^(LeftLeg|RightLeg)); err != nil {
		t.Fatal(err)
	}
	world.limbs.objects = []LimbObject{{ID: "left-leg", Socket: SocketLeftLeg, Generation: 1, Position: Vector{X: 900, Y: Tolerance}}, {ID: "right-leg", Socket: SocketRightLeg, Generation: 1, Position: Vector{X: 950, Y: Tolerance}}}
	levelPosition(t, world, 1110, 0)
	if err := world.EnterSection(t.Context(), "quay-exit"); err != nil {
		t.Fatal(err)
	}
	if len(world.LimbView(t.Context()).Objects) != 0 {
		t.Fatal("loose limbs traveled to another room")
	}
	if err := world.EnterSection(t.Context(), "quay-work"); err != nil {
		t.Fatal(err)
	}
	if len(world.LimbView(t.Context()).Objects) != 2 || world.PlayerStatus().RunSpeed != 120 {
		t.Fatal("room travel lost reduced-limb retrieval state")
	}

	err := world.RecoverLooseLimbs(t.Context(), "quay-start")
	if err != nil {
		t.Fatal(err)
	}

	if world.LimbView(t.Context()).Objects[0].Position.X != 40 || world.level.committed.Credits() != committed.Credits() {
		t.Fatal("recovery lost limbs or committed receipts")
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	levelTicks(t, world, 47)
	if world.PlayerStatus().RunSpeed != 230 {
		t.Fatal("retrieved leg could not be replaced")
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
	levelTicks(t, world, 179)
	if world.PlayerStatus().RunSpeed != 320 || len(world.LimbView(t.Context()).Objects) != 0 {
		t.Fatal("ordinary reduced-limb regeneration failed")
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Regenerate), press(settings.Regenerate)}})
	if world.LimbView(t.Context()).Invalid != "no_missing_limbs" {
		t.Fatal("complete-body refusal was lost")
	}
}

func TestLevelRecoveryCannotSilentlyRemoveProtectedProof(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelPierNine, true, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID == content.LevelPierNine {
				set.Levels[i].Level.Sections[0].Recovery = []content.RecoveryPoint{{Anchor: "pier-start", Bounds: content.Rect{X: 0, Width: 150, Height: 120}, Methods: []content.RecoveryMethod{content.RecoveryRetrieve, content.RecoveryRegenerate, content.RecoveryReset}}}
			}
		}
	})
	levelProof(t, world, content.RolePlate, true)
	levelTick(t, world, PlayerCommand{})
	before := world.LimbView(t.Context())

	err := world.RecoverLooseLimbs(t.Context(), "pier-start")

	if err == nil || !reflect.DeepEqual(before.Objects, world.LimbView(t.Context()).Objects) || !levelView(t, world).Recovery[0].Protected {
		t.Fatal("safe recovery bypassed RF-12")
	}
	if err = world.RequestRecoveryReset(t.Context(), "pier-start"); err != nil {
		t.Fatal(err)
	}
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}
	if world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
		t.Fatal("proposed recovery reset released proof")
	}
	if err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if err = world.RecoverLooseLimbs(t.Context(), "pier-start"); err != nil {
		t.Fatal(err)
	}
	if len(world.limbs.evidence) != 0 || len(world.LimbView(t.Context()).Objects) != 1 || world.level.committed.Credits() != committed.Credits() {
		t.Fatal("recovery reset lost committed evidence or loose limb")
	}
}

func TestLevelRegionAndCheckpointHooks(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		set.Levels[0].Scenes = append(set.Levels[0].Scenes, content.LevelScene{ID: "quay-safe-region", Trigger: content.SceneTrigger{Kind: content.TriggerRegionEntered, Section: "quay-work", Region: &content.Rect{X: 500, Width: 100, Height: 120}}, Units: []content.LevelSceneUnit{{ID: "quay-region-card", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}}})
	})
	levelPosition(t, world, 510, 0)

	levelTick(t, world, PlayerCommand{})

	if !slices.ContainsFunc(levelView(t, world).Events, func(event LevelEvent) bool {
		return event.Kind == content.TriggerRegionEntered && event.Region == "quay-safe-region"
	}) {
		t.Fatal("entered region hook missing")
	}
	levelTick(t, world, PlayerCommand{})
	if len(levelView(t, world).Events) != 0 {
		t.Fatal("remaining in a region repeated its entry")
	}
	transition := levelTransition(t, world)
	transition.Checkpoint = "quay-start"
	if _, err := world.PrepareLevelProgress(t.Context(), transition); err == nil {
		t.Fatal("remote checkpoint accepted")
	}
	levelPosition(t, world, 40, 0)
	proposal, err := world.PrepareLevelProgress(t.Context(), transition)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Data(t.Context()).Anchor != "" || world.level.committed.Data(t.Context()).Anchor != "" {
		t.Fatal("checkpoint proposal changed committed anchor")
	}
	if err = world.AcknowledgeLevelProgress(t.Context(), serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, proposal)
	if err != nil {
		t.Fatal(err)
	}
	if restored.state.Anchor != "quay-start" || len(restored.level.committed.Data(t.Context()).Checkpoints) != 0 || restored.level.committed.Credits() != 0 {
		t.Fatal("local checkpoint restored as a receipt or exit")
	}
}

func TestLevelBossRoomPathAndCommittedDefeat(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelCountingHouseGate, false, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID == content.LevelCountingHouseGate {
				set.Levels[i].Level.Links = append(set.Levels[i].Level.Links, content.SectionLink{From: "gate-work", To: "gate-arena", Region: content.Rect{X: 1100, Width: 100, Height: 120}, Anchor: "gate-arena-start"})
			}
		}
	})
	if err := world.EnterSection(t.Context(), "gate-arena"); err == nil {
		t.Fatal("unreached section link accepted")
	}
	levelPosition(t, world, 1110, 0)

	err := world.EnterSection(t.Context(), "gate-arena")
	if err != nil {
		t.Fatal(err)
	}

	view := levelView(t, world)
	if view.BossRoom.ID != "b-rook" || view.BossRoom.Target != "gate-boss" || !view.BossRoom.Ready || view.BossRoom.Committed || !world.state.BossActive || len(world.state.Emergencies) != 0 {
		t.Fatalf("boss room binding: %+v", view.BossRoom)
	}
	spec, found, err := world.LevelBoss(t.Context())
	if err != nil || !found {
		t.Fatalf("boss spec: %v", err)
	}
	spec.Phases[0].Attacks[0] = "changed"
	unchanged, _, err := world.LevelBoss(t.Context())
	if err != nil || unchanged.Phases[0].Attacks[0] != "hook" {
		t.Fatal("boss content leaked mutable storage")
	}
	defeated, err := world.level.owner.DefeatBoss(t.Context(), committed, content.BossRook)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, defeated)
	if err != nil {
		t.Fatal(err)
	}
	if !levelView(t, restored).BossRoom.Committed || restored.state.BossActive || restored.state.Anchor != "gate-arena-start" {
		t.Fatal("committed boss victory not available to the encounter executor")
	}
}

func TestLevelProtectedLimbDoesNotMaskAdjacentSwitch(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelBrassStairs, true, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID != content.LevelBrassStairs {
				continue
			}
			for j := range set.Levels[i].Level.Objects {
				object := &set.Levels[i].Level.Objects[j]
				if object.ID == "stairs-switch" {
					object.Position.X, object.Bounds.X = 430, 420
				}
			}
		}
	})
	levelProof(t, world, content.RolePaddle, true)
	levelTick(t, world, PlayerCommand{})
	levelPosition(t, world, 405, 0)

	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	levelTicks(t, world, 35)

	if !world.service.bypass || world.LimbView(t.Context()).Carried != "" || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
		t.Fatal("protected loose limb masked the adjacent switch or lost its proof")
	}
}

func TestLevelPassageLatchDoesNotUseAnUnrelatedPlate(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelPierNine, true, func(set *content.LevelSet) {
		for i := range set.Levels {
			if set.Levels[i].Level.ID == content.LevelPierNine {
				set.Levels[i].Level.Objects = append(set.Levels[i].Level.Objects, content.LevelObject{ID: "pier-other-plate", Section: "pier-work", Role: content.RolePlate, Position: content.GeometryPoint{X: 700}, Bounds: content.Rect{X: 690, Width: 40, Height: 8}, Presentation: "TXT-FIXTURE-OBJECT"})
			}
		}
	})
	world.initLimbs()
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^LeftArm); err != nil {
		t.Fatal(err)
	}
	world.limbs.objects = []LimbObject{{ID: "unrelated-weight", Socket: SocketLeftArm, Generation: 1, Position: Vector{X: 700, Y: Tolerance}}}
	levelTick(t, world, PlayerCommand{})
	levelPosition(t, world, 436, 0)

	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	levelTicks(t, world, 35)

	if world.rescueGateLatched() || world.service.following {
		t.Fatal("unrelated weighted plate opened the bound Passage gate")
	}
}

func TestLevelFreightChecksEveryActiveLethalWindow(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, true, func(set *content.LevelSet) {
		set.Levels[0].Level.Sections[0].Geometry.Hazards = []content.BayHazard{
			{Bounds: content.Rect{X: 900, Width: 100, Height: 120}, Waiting: content.Rect{X: 750, Width: 100, Height: 120}, WarningMS: 10, ActiveMS: 1000, InactiveMS: 1000},
			{Bounds: content.Rect{X: 180, Width: 100, Height: 120}, Waiting: content.Rect{X: 300, Width: 100, Height: 120}, WarningMS: 10, ActiveMS: 1000, InactiveMS: 1000, Lethal: true},
		}
	})

	levelTicks(t, world, 3)

	if world.ServiceView(t.Context()).Status != ServiceFailed || !world.service.sealBroken || world.motion.dead || world.service.pending != nil {
		t.Fatal("a later active lethal window failed to break the sealed load")
	}
	levelAttempt(t, world, campaign.AttemptReset)
	if world.ServiceView(t.Context()).Status != ServiceActive || world.service.sealBroken {
		t.Fatal("Freight hazard failure could not reset")
	}
}

func TestLevelOrdinaryStrikeTelegraphAndEvade(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		level := &set.Levels[0].Level
		level.Objects = append(level.Objects, content.LevelObject{ID: "quay-guard", Section: "quay-work", Role: content.RoleActor, Position: content.GeometryPoint{X: 574}, Bounds: content.Rect{X: 560, Width: 28, Height: 58}, Presentation: "TXT-FIXTURE-OBJECT"})
		level.Sections[0].Enemies = []content.EnemyPlacement{{Actor: "quay-guard", Kind: content.EnemyMelee, Bounds: content.Rect{X: 560, Width: 28, Height: 58}}}
	})
	levelPosition(t, world, 500, 0)

	levelTick(t, world, PlayerCommand{})

	if len(world.CombatView(t.Context()).Enemies) != 1 || world.CombatView(t.Context()).Enemies[0].Phase != EnemyTelegraph {
		t.Fatal("authored ordinary strike did not telegraph")
	}
	levelTicks(t, world, 55)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})
	levelTicks(t, world, 10)
	if world.state.Health != 100 || world.CombatView(t.Context()).Enemies[0].Phase != EnemyRecovery {
		t.Fatal("retained evade did not avoid the ordinary strike")
	}
}

func TestLevelFailedDepositKeepsProofUntilReset(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	levelProof(t, world, content.RolePaddle, false)
	levelTick(t, world, PlayerCommand{})
	before := world.LimbView(t.Context())

	levelHold(t, world, "stairs-switch")

	if world.ServiceView(t.Context()).Status != ServiceFailed || !world.service.fuseTripped || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved || !reflect.DeepEqual(before.Objects, world.LimbView(t.Context()).Objects) {
		t.Fatal("premature switch certified or discarded unsaved receiver proof")
	}
	if err := world.MarkEvidenceProposed(t.Context(), world.service.attempt, "failed-trial"); err == nil {
		t.Fatal("failed trial could acknowledge evidence")
	}
	levelAttempt(t, world, campaign.AttemptReset)
	if len(world.limbs.evidence) != 0 || world.service.fuseTripped || world.ServiceView(t.Context()).Status != ServiceActive {
		t.Fatal("failed Deposit did not retry through reset")
	}
}

func TestLevelActiveTicketRestartsInItsLaterSection(t *testing.T) {
	for _, test := range []struct {
		checkpoint content.AnchorID
		anchor     content.AnchorID
	}{
		{checkpoint: "", anchor: "quay-start"},
		{checkpoint: "quay-out", anchor: "quay-out"},
	} {
		t.Run("checkpoint="+string(test.checkpoint), func(t *testing.T) {
			world, _ := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
				level := &set.Levels[0].Level
				level.Sections[0], level.Sections[1] = level.Sections[1], level.Sections[0]
				level.Links = append(level.Links, content.SectionLink{From: "quay-exit", To: "quay-work", Region: content.Rect{X: 0, Width: 100, Height: 120}, Anchor: "quay-start"})
			})
			if world.state.Encounter != "quay-exit" {
				t.Fatal("fixture did not enter before the service section")
			}
			if test.checkpoint != "" {
				transition := levelTransition(t, world)
				transition.Checkpoint = test.checkpoint
				proposal, err := world.PrepareLevelProgress(t.Context(), transition)
				if err != nil {
					t.Fatal(err)
				}
				if err = world.AcknowledgeLevelProgress(t.Context(), serviceAck(proposal)); err != nil {
					t.Fatal(err)
				}
			}
			if err := world.EnterSection(t.Context(), "quay-work"); err != nil {
				t.Fatal(err)
			}
			committed := levelAttempt(t, world, campaign.AttemptAccept)
			before := committed.Data(t.Context())
			levelPosition(t, world, 152, 0)
			levelTick(t, world, PlayerCommand{Move: 1})

			restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, committed)
			if err != nil {
				t.Fatal(err)
			}

			if restored.state.Encounter != "quay-work" || restored.state.Anchor != "quay-start" || restored.ServiceView(t.Context()).Status != ServiceActive || restored.service.attempt.Number != 1 {
				t.Fatal("accepted later-section ticket could not resume at its task anchor")
			}
			if !reflect.DeepEqual(before, restored.level.committed.Data(t.Context())) || before.Anchor != test.anchor || len(restored.state.Receipts) != 0 {
				t.Fatal("restart changed committed checkpoints or duplicated receipts")
			}
			levelPosition(t, restored, 152, 0)
			for ticks := 0; ticks < 700 && !restored.supplyReady(); ticks++ {
				levelTick(t, restored, PlayerCommand{Move: 1})
			}
			if restored.ServiceView(t.Context()).Status != ServiceEvidenceReady {
				t.Fatal("restored ticket work was not retryable")
			}
			levelAttempt(t, restored, campaign.AttemptReset)
			if restored.state.Encounter != "quay-work" || restored.service.attempt.Number != 2 || restored.ServiceView(t.Context()).Status != ServiceActive {
				t.Fatal("restored later-section ticket could not reset locally")
			}
		})
	}
}

func TestLevelReadyTerminalOffersResetAndAbandon(t *testing.T) {
	for _, test := range []struct {
		name  string
		level content.LocationID
		role  content.ObjectRole
		ready func(*testing.T, *World)
	}{
		{name: "freight", level: content.LevelLanternQuay, ready: func(t *testing.T, world *World) {
			t.Helper()
			levelPosition(t, world, 152, 0)
			for ticks := 0; ticks < 700 && !world.supplyReady(); ticks++ {
				levelTick(t, world, PlayerCommand{Move: 1})
			}
		}},
		{name: "deposit", level: content.LevelBrassStairs, role: content.RolePaddle, ready: func(t *testing.T, world *World) {
			t.Helper()
			levelProof(t, world, content.RolePaddle, true)
			levelTick(t, world, PlayerCommand{})
			levelHold(t, world, "stairs-switch")
		}},
		{name: "passage", level: content.LevelPierNine, role: content.RolePlate, ready: func(t *testing.T, world *World) {
			t.Helper()
			levelProof(t, world, content.RolePlate, true)
			levelTick(t, world, PlayerCommand{})
			levelHold(t, world, "pier-latch")
			levelHold(t, world, "pier-adult")
			for ticks := 0; ticks < 1000 && !world.service.refuge; ticks++ {
				levelTick(t, world, PlayerCommand{})
			}
		}},
		{name: "witnessed act", level: content.LevelTallyLoft, ready: func(t *testing.T, world *World) {
			t.Helper()
			levelHold(t, world, "loft-recorder")
			levelTicks(t, world, 119)
			world.combat.projectiles = append(world.combat.projectiles, Projectile{ID: "measured-shot", Attacker: "player", Attack: "clock-impact", Position: Vector{X: 588, Y: 20}, Velocity: Vector{X: 600}, PlayerOwned: true})
			levelTick(t, world, PlayerCommand{})
		}},
	} {
		for _, selection := range []struct {
			action campaign.AttemptAction
			active bool
		}{
			{action: campaign.AttemptReset, active: true},
			{action: campaign.AttemptAbandon, active: false},
		} {
			t.Run(test.name+"/"+string(selection.action), func(t *testing.T) {
				world, committed := levelWorldFixture(t, test.level, true, nil)
				test.ready(t, world)
				if world.ServiceView(t.Context()).Status != ServiceEvidenceReady {
					t.Fatal("fixture did not complete its evidence")
				}
				levelHold(t, world, world.service.roles[content.RoleTerminal])
				if world.service.pending != nil || world.ServiceView(t.Context()).Status != ServiceEvidenceReady {
					t.Fatal("terminal hold selected certification before the player's choice")
				}
				before, holders := world.LimbView(t.Context()), world.Objects(t.Context())
				if test.role != "" && (before.Invalid != RegenEvidenceUnsaved || len(world.limbs.evidence) != 1) {
					t.Fatal("ready holder proof was not protected")
				}

				_, err := world.RequestLevelService(t.Context(), selection.action, world.service.attempt.Deed)
				if err != nil {
					t.Fatal(err)
				}

				proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
				if err != nil {
					t.Fatal(err)
				}
				failed := serviceAck(proposal)
				failed.Succeeded = false
				wrong := serviceAck(proposal)
				wrong.Sequence++
				for _, result := range []ServiceAcknowledgment{failed, wrong} {
					if err = world.AcknowledgeLevelService(t.Context(), result); err == nil {
						t.Fatal("unacknowledged attempt choice published")
					}
					if !reflect.DeepEqual(before, world.LimbView(t.Context())) || !reflect.DeepEqual(holders, world.Objects(t.Context())) || !reflect.DeepEqual(committed.Data(t.Context()), world.level.committed.Data(t.Context())) {
						t.Fatal("unsaved attempt choice changed proof, holder or committed facts")
					}
				}
				if err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal)); err != nil {
					t.Fatal(err)
				}
				attempt, active := world.level.committed.ActiveAttempt()
				if active != selection.active || (active && attempt.Number != 2) || world.level.committed.Credits() != committed.Credits() || len(world.limbs.evidence) != 0 || world.service.following {
					t.Fatal("saved choice certified discarded evidence or retained the discarded attempt")
				}
				if after := world.LimbView(t.Context()); after.Generation != before.Generation || len(after.Objects) != len(before.Objects) || after.Attached != before.Attached {
					t.Fatal("saved choice destroyed a detached limb or regenerated the body")
				}
			})
		}
	}
}

func TestLevelTerminalCertificationChoiceRequiresHoldAndFreezesProposal(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	levelProof(t, world, content.RolePaddle, true)
	levelTick(t, world, PlayerCommand{})
	levelHold(t, world, "stairs-switch")
	if _, err := world.PrepareLevelService(t.Context(), levelTransition(t, world)); err == nil {
		t.Fatal("certification selected without a terminal hold")
	}
	levelHold(t, world, "stairs-terminal")
	invalid := levelTransition(t, world)
	invalid.Failure = true
	if _, err := world.PrepareLevelService(t.Context(), invalid); err == nil {
		t.Fatal("invalid certification selection prepared")
	}
	if world.service.pending != nil || world.ServiceView(t.Context()).Status != ServiceEvidenceReady {
		t.Fatal("invalid selection froze terminal choices")
	}
	levelTick(t, world, PlayerCommand{})
	if _, err := world.PrepareLevelService(t.Context(), levelTransition(t, world)); err == nil {
		t.Fatal("stale terminal hold selected certification")
	}
	levelHold(t, world, "stairs-terminal")

	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}

	failed := serviceAck(proposal)
	failed.Succeeded = false
	if err = world.AcknowledgeLevelService(t.Context(), failed); err == nil {
		t.Fatal("failed certification save published")
	}
	for _, action := range []campaign.AttemptAction{campaign.AttemptReset, campaign.AttemptAbandon} {
		if _, err = world.RequestLevelService(t.Context(), action, content.TaskDepositStairs); err == nil {
			t.Fatal("prepared certification could be replaced by an attempt choice")
		}
	}
	retry, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(proposal.Data(t.Context()), retry.Data(t.Context())) || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved {
		t.Fatal("certification retry changed the proposal or released protected proof")
	}
}

func TestLevelConstructionRejectsUnsupportedAnchor(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, false, nil)
	set, err := world.level.manifest.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	set.Levels[0].Level.SafeAnchors[0].Y = 20
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}

	_, err = NewLevelWorld(t.Context(), owner, manifest, campaign.Snapshot{})

	if err == nil {
		t.Fatal("unsupported anchor accepted as a safe spawn")
	}
}

func TestLevelGateIgnoresPendingObservations(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, false, func(set *content.LevelSet) {
		level := &set.Levels[0].Level
		level.Objects = append(level.Objects, content.LevelObject{ID: "quay-proof-gate", Section: "quay-work", Role: content.RoleGate, Position: content.GeometryPoint{X: 1000}, Bounds: content.Rect{X: 1000, Width: 20, Height: 100}, Presentation: "TXT-FIXTURE-OBJECT"})
		level.Sections[0].Gates = []content.RouteGate{{Object: "quay-proof-gate", Bounds: content.Rect{X: 1000, Width: 20, Height: 100}, Prerequisites: []content.Prerequisite{{Kind: content.PrerequisiteObservation, ID: "o-lantern-quay-evidence"}}}}
		level.Sections[0].Geometry.Colliders = []content.BayCollider{{ID: "proof-gate-volume", Kind: "gate", Bounds: content.Rect{X: 1000, Width: 20, Height: 100}}}
	})
	transition := levelTransition(t, world)
	transition.Observation = &campaign.ObservationCandidate{ID: "o-lantern-quay-evidence", Evidence: []content.EvidenceID{"k01", "k02"}, Scenes: []string{"quay-proof"}}

	proposal, err := world.PrepareLevelProgress(t.Context(), transition)
	if err != nil {
		t.Fatal(err)
	}

	if levelView(t, world).Gates[0].Open || len(committed.Data(t.Context()).Observations) != 0 {
		t.Fatal("proposal opened route gate")
	}
	box, delta := Rect{X: 950, Y: 10, Width: 28, Height: 30}, Vector{X: 100}
	if _, blocked, sweepErr := world.Sweep(t.Context(), box, delta, SweepOptions{}); sweepErr != nil || !blocked {
		t.Fatalf("pending gate lost collision: %v", sweepErr)
	}
	retry, err := world.PrepareLevelProgress(t.Context(), transition)
	if err != nil || !reflect.DeepEqual(proposal.Data(t.Context()), retry.Data(t.Context())) {
		t.Fatalf("proposal retry changed: %v", err)
	}
	wrong := serviceAck(proposal)
	wrong.Sequence++
	if err = world.AcknowledgeLevelProgress(t.Context(), wrong); err == nil || levelView(t, world).Gates[0].Open {
		t.Fatal("mismatched observation opened gate")
	}
	if err = world.AcknowledgeLevelProgress(t.Context(), serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if !levelView(t, world).Gates[0].Open || !slices.ContainsFunc(levelView(t, world).Events, func(event LevelEvent) bool { return event.Kind == content.TriggerObservationRecorded }) {
		t.Fatal("exact observation acknowledgment did not open gate")
	}
	if _, blocked, sweepErr := world.Sweep(t.Context(), box, delta, SweepOptions{}); sweepErr != nil || blocked {
		t.Fatalf("saved gate left a blocking authored collider: %v", sweepErr)
	}
}
