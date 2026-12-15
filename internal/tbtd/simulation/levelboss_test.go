// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
)

func authoredBossFixture(t *testing.T, id content.EncounterID, customize func(*content.LevelSet)) *World {
	t.Helper()
	location, anchor := content.LevelCountingHouseGate, content.AnchorID("gate-arena-start")
	if id == content.BossInterlock {
		location, anchor = content.LevelClosingSeal, "seal-arena-start"
	}
	world, _ := levelWorldFixture(t, location, false, customize)
	arena, err := buildLevelSection(t.Context(), world.level, anchor)
	if err != nil {
		t.Fatal(err)
	}
	return arena
}

func authoredSpec(set *content.LevelSet, id content.EncounterID) *content.BossSpec {
	for i := range set.Bosses {
		if set.Bosses[i].ID == id {
			return &set.Bosses[i]
		}
	}
	return nil
}

func authoredStage(t *testing.T, world *World, phase, index int, stage BossStage) {
	t.Helper()
	world.boss.phase, world.boss.index = phase, index
	world.boss.health = []int{world.boss.definition.Health, world.boss.definition.Thresholds[0], world.boss.definition.Thresholds[1]}[phase]
	world.boss.stage, world.boss.elapsed = stage, 0
	world.resetBossRelays()
	if stage == BossTelegraph {
		world.boss.markers = world.boss.authoredMarkers(world.state.Player.Bounds)
	}
}

func authoredTicks(t *testing.T, world *World, count int) {
	t.Helper()
	for range count {
		if err := world.StepLevel(t.Context(), levelCommand(PlayerCommand{})); err != nil {
			t.Fatal(err)
		}
	}
}

func authoredStrike(t *testing.T, world *World, x float64) {
	t.Helper()
	levelPosition(t, world, x, 0)
	levelTick(t, world, PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{release(settings.Melee), press(settings.Melee)}})
	authoredTicks(t, world, 14)
}

func TestAuthoredBossAttacksWarnLockAndDamage(t *testing.T) {
	cases := []struct {
		name     string
		id       content.EncounterID
		behavior content.BossAttackBehavior
		phase    int
		index    int
		ranged   bool
	}{
		{name: "hook sweep", id: content.BossRook, behavior: content.BossHookSweep},
		{name: "thrown tally weight", id: content.BossRook, behavior: content.BossThrownWeight, phase: 1, ranged: true},
		{name: "restraint barrier", id: content.BossRook, behavior: content.BossRestraintBarrier, phase: 2, index: 2},
		{name: "powered sweep", id: content.BossInterlock, behavior: content.BossPoweredSweep},
		{name: "floor barrier", id: content.BossInterlock, behavior: content.BossFloorBarrier},
		{name: "ranged restraint", id: content.BossInterlock, behavior: content.BossRangedAttack, phase: 1, ranged: true},
		{name: "zone attack", id: content.BossInterlock, behavior: content.BossZoneAttack, phase: 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			world := authoredBossFixture(t, test.id, func(set *content.LevelSet) {
				spec := authoredSpec(set, test.id)
				if test.behavior == content.BossRestraintBarrier {
					attack := spec.Attacks[0]
					attack.ID, attack.Behavior = "restraint", test.behavior
					spec.Attacks = append(spec.Attacks, attack)
					spec.Phases[2].Attacks = append(spec.Phases[2].Attacks, attack.ID)
				} else {
					attack := &spec.Attacks[test.phase]
					attack.Behavior = test.behavior
				}
			})
			levelPosition(t, world, 380, 0)
			authoredStage(t, world, test.phase, test.index, BossTelegraph)
			// A physical restraint guards the housing, not this marked floor.
			if test.behavior == content.BossRestraintBarrier {
				world.boss.relays[0].Health = 0
			}
			before := world.state.Health
			warning := world.Boss(t.Context())

			authoredTicks(t, world, world.boss.duration()-1)

			if world.state.Health != before || world.boss.stage != BossTelegraph || len(warning.Danger) == 0 || warning.Marker != "TXT-FIXTURE-MARKER" || !warning.Protected || len(world.boss.locked) != 0 {
				t.Fatalf("warning was absent, damaging or unlocked early: %+v", warning)
			}
			levelTick(t, world, PlayerCommand{})
			locked := slices.Clone(world.boss.locked)
			if world.boss.stage != BossActive || len(locked) != 1 {
				t.Fatalf("target not locked at boundary: %+v", world.Boss(t.Context()))
			}
			if test.ranged {
				// Stand on the locked aim point until its swept projectile arrives.
				authoredTicks(t, world, 1)
				if len(world.boss.shots) != 1 {
					t.Fatal("ranged behavior did not release a physical projectile")
				}
			}
			for tick := 0; tick < 300 && world.state.Health == before && world.boss.stage == BossActive; tick++ {
				levelTick(t, world, PlayerCommand{})
			}
			if world.state.Health >= before || !slices.Equal(locked, world.boss.locked) {
				t.Fatalf("active behavior missed or retargeted: %+v health %d", world.Boss(t.Context()), world.state.Health)
			}
			if world.boss.stage == BossActive && !world.Boss(t.Context()).Protected {
				t.Fatal("active boss exposed its target")
			}
		})
	}
}

func TestAuthoredBossTargetLocksAtEndOfTelegraph(t *testing.T) {
	world := authoredBossFixture(t, content.BossInterlock, func(set *content.LevelSet) {
		spec := authoredSpec(set, content.BossInterlock)
		spec.Attacks[1].ReleaseCount, spec.Attacks[1].ReleaseIntervalMS, spec.Attacks[1].ActiveMS = 2, 100, 200
	})
	authoredStage(t, world, 1, 0, BossTelegraph)
	levelPosition(t, world, 200, 0)
	authoredTicks(t, world, world.boss.duration()-1)
	levelPosition(t, world, 350, 0)

	levelTick(t, world, PlayerCommand{Move: 1})

	locked := world.boss.locked[0]
	if locked.X != centerX(world.state.Player.Bounds) || locked.X <= 350+PlayerWidth/2 {
		t.Fatal("lock did not sample final post-movement position")
	}
	levelPosition(t, world, 1000, 0)
	authoredTicks(t, world, 13)
	if len(world.boss.shots) != 2 || world.boss.locked[0] != locked || world.state.Health != 100 {
		t.Fatalf("releases retargeted: %+v", world.Boss(t.Context()))
	}
	for _, shot := range world.boss.shots {
		if shot.projectile.Velocity.X >= 0 {
			t.Fatal("release followed player to the opposite side")
		}
	}
	view := world.Boss(t.Context())
	view.LockedTargets[0].X = 1
	if world.boss.locked[0] != locked {
		t.Fatal("view mutated locked target")
	}
}

func TestAuthoredBossThreePhasesAndAlternation(t *testing.T) {
	for _, id := range []content.EncounterID{content.BossRook, content.BossInterlock} {
		t.Run(string(id), func(t *testing.T) {
			world := authoredBossFixture(t, id, nil)
			levelPosition(t, world, 1050, 0)

			authoredTicks(t, world, 1)

			if world.boss.stage != BossTelegraph || len(world.Boss(t.Context()).Danger) == 0 {
				t.Fatal("first warning not visible on entry")
			}
			world.combat.protection = append(world.combat.protection, Rect{X: 1000, Y: 0, Width: 150, Height: 400})
			for phase := 0; phase < 3; phase++ {
				order := world.boss.definition.Phases[phase].Attacks
				for round := 0; round < 2; round++ {
					for _, expected := range order {
						if world.boss.attack().ID != expected {
							t.Fatalf("phase %d did not repeat/alternate learned attacks", phase+1)
						}
						for tick := 0; tick < 600 && world.boss.stage != BossRecovery; tick++ {
							levelTick(t, world, PlayerCommand{})
						}
						if world.boss.stage != BossRecovery {
							t.Fatal("attack did not reach bounded recovery")
						}
						// No player impact is needed to advance the authored order.
						authoredTicks(t, world, world.boss.duration()-world.boss.elapsed)
					}
				}
				if phase < 2 {
					world.boss.health = world.boss.definition.Thresholds[phase]
					world.boss.stage = BossActive
					world.boss.locked = world.boss.authoredMarkers(world.state.Player.Bounds)
					world.boss.shots = []bossShot{{projectile: ArenaProjectile{ID: "interrupted", Remaining: 200}}}
					levelTick(t, world, PlayerCommand{})
					if world.boss.stage != BossTransition || len(world.boss.shots) != 0 || len(world.boss.locked) != 0 || !world.Boss(t.Context()).Protected {
						t.Fatal("threshold did not interrupt current attack")
					}
					authoredTicks(t, world, 59)
					if world.boss.stage != BossTransition {
						t.Fatal("transition ended early")
					}
					authoredTicks(t, world, 1)
				}
			}
		})
	}
}

func TestAuthoredBossEquipmentAndRecoveryProtection(t *testing.T) {
	for _, role := range []content.ObjectRole{content.RolePaddle, content.RoleCamera, content.RoleFuse} {
		t.Run(string(role), func(t *testing.T) {
			world := authoredBossFixture(t, content.BossInterlock, func(set *content.LevelSet) {
				for i := range set.Levels {
					for j := range set.Levels[i].Level.Objects {
						object := &set.Levels[i].Level.Objects[j]
						if object.ID == "seal-housing" || object.ID == "seal-relay" {
							object.Role = role
						}
					}
				}
			})
			authoredStage(t, world, 0, 0, BossTelegraph)

			authoredStrike(t, world, 730)

			if world.boss.health != 150 || len(world.boss.hits) != 1 || world.boss.hits[0].Result != "protected" {
				t.Fatal("protected equipment accepted melee")
			}
			authoredStage(t, world, 0, 0, BossRecovery)
			authoredStrike(t, world, 730)
			if world.boss.health != 128 || world.Boss(t.Context()).TargetObject != "seal-housing" || world.Boss(t.Context()).Body != content.BossBodyEquipment {
				t.Fatal("exposed equipment did not accept inherited melee")
			}
			world.combat.projectiles = []Projectile{{ID: "housing-weight", Attacker: "player", Attack: "weight", Position: Vector{X: 779, Y: 30}, Velocity: Vector{X: 600}, PlayerOwned: true}}
			levelTick(t, world, PlayerCommand{})
			if world.boss.health != 120 {
				t.Fatal("physical equipment binding intercepted the inherited projectile")
			}
			world.initLimbs()
			world.motion.limbs &^= LeftArm
			world.limbs.objects = []LimbObject{{ID: "housing-arm", Socket: SocketLeftArm, Generation: world.limbs.generation, Position: Vector{X: 779, Y: 30}, Velocity: Vector{X: 650}, Airborne: true, Damaging: true}}
			levelTick(t, world, PlayerCommand{})
			if world.boss.health != 95 || world.boss.stage != BossTransition {
				t.Fatal("thrown limb did not interrupt at the equipment health threshold")
			}
		})
	}
}

func TestAuthoredRelayActionsAndDistraction(t *testing.T) {
	cases := []struct {
		name    string
		actions []content.RelayAction
		melee   bool
		limb    bool
		want    int
	}{
		{name: "melee", actions: []content.RelayAction{content.RelayMelee}, melee: true, want: 0},
		{name: "projectile", actions: []content.RelayAction{content.RelayProjectile}, want: 12},
		{name: "limb", actions: []content.RelayAction{content.RelayThrownLimb}, limb: true, want: 0},
		{name: "projectile cannot distract relay open", actions: []content.RelayAction{content.RelayMelee}, want: 20},
		{name: "undeclared melee", actions: []content.RelayAction{content.RelayProjectile}, melee: true, want: 20},
		{name: "undeclared limb", actions: []content.RelayAction{content.RelayProjectile}, limb: true, want: 20},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			world := authoredBossFixture(t, content.BossRook, func(set *content.LevelSet) {
				authoredSpec(set, content.BossRook).Relays[0].Actions = test.actions
			})
			authoredStage(t, world, 2, 0, BossRecovery)
			world.boss.elapsed = 90
			world.feces.distracted = map[string]distraction{world.boss.relays[0].ID: {Until: world.state.Tick + 10000, ImmuneUntil: world.state.Tick + 20000}}
			levelPosition(t, world, 440, 0)

			if test.melee {
				authoredStrike(t, world, 440)
			} else if test.limb {
				world.initLimbs()
				world.motion.limbs &^= LeftLeg
				world.limbs.objects = []LimbObject{{ID: "relay-leg", Socket: SocketLeftLeg, Generation: world.limbs.generation, Position: Vector{X: 489, Y: 20}, Velocity: Vector{X: 600}, Airborne: true, Damaging: true}}
				levelTick(t, world, PlayerCommand{})
			} else {
				world.combat.projectiles = []Projectile{{ID: "relay-weight", Attacker: "player", Attack: "weight", Position: Vector{X: 489, Y: 20}, Velocity: Vector{X: 600}, PlayerOwned: true}}
				levelTick(t, world, PlayerCommand{})
			}

			if world.boss.relays[0].Health != test.want || world.Boss(t.Context()).Protected != (test.want > 0) {
				t.Fatalf("relay ignored action policy: %+v", world.Boss(t.Context()))
			}
			if test.want == 0 && world.boss.elapsed > 1 {
				t.Fatal("relay consumed the exposed recovery opportunity")
			}
		})
	}
}

func TestAuthoredRestraintIsPhysicalUntilRelayDisabled(t *testing.T) {
	world := authoredBossFixture(t, content.BossRook, nil)
	authoredStage(t, world, 2, 0, BossTelegraph)
	levelPosition(t, world, 740, 0)

	for range 20 {
		levelTick(t, world, PlayerCommand{Move: 1})
	}

	view := world.Boss(t.Context())
	if view.Barrier != content.BossRestraintBarrier || world.state.Player.Bounds.X+PlayerWidth > 780+Tolerance {
		t.Fatal("restraint did not block movement to the target")
	}
	world.boss.relays[0].Health = 0
	levelTick(t, world, PlayerCommand{Move: 1})
	if world.Boss(t.Context()).Barrier != "" || world.state.Player.Bounds.X+PlayerWidth <= 780 {
		t.Fatal("disabled relay did not release the physical restraint")
	}
}

func TestAuthoredBossVictoryExactSaveAndRestore(t *testing.T) {
	for _, id := range []content.EncounterID{content.BossRook, content.BossInterlock} {
		t.Run(string(id), func(t *testing.T) {
			world := authoredBossFixture(t, id, nil)
			checkpoint, err := world.PrepareLevelProgress(t.Context(), campaign.Transition{CampaignID: serviceCampaignID, Sequence: 1, Checkpoint: world.boss.spec.Anchor})
			if err != nil {
				t.Fatal(err)
			}
			checkpointData := checkpoint.Data(t.Context())
			if err = world.AcknowledgeLevelProgress(t.Context(), ServiceAcknowledgment{Succeeded: true, CampaignID: checkpointData.CampaignID, Sequence: checkpointData.OperationSequence, Snapshot: checkpoint}); err != nil {
				t.Fatal(err)
			}
			committed := world.level.committed
			authoredStage(t, world, 2, 0, BossRecovery)
			world.boss.relays[0].Health = 0
			world.boss.health = 22
			world.boss.shots = []bossShot{{projectile: ArenaProjectile{ID: "unfinished", Remaining: 200}}}

			authoredStrike(t, world, 730)

			if world.boss.stage != BossPending || world.boss.pending == nil || world.Boss(t.Context()).Confirmed || len(world.boss.shots) != 0 || len(world.Boss(t.Context()).Danger) != 0 {
				t.Fatal("zero health did not stop combat pending save")
			}
			if err := world.StepBoss(t.Context(), ObjectCommand{}); err == nil {
				t.Fatal("pending boss advanced combat")
			}
			transition := campaign.Transition{CampaignID: serviceCampaignID, Sequence: committed.Data(t.Context()).OperationSequence + 1}
			proposal, err := world.PrepareBoss(t.Context(), world.level.owner, committed, transition)
			if err != nil {
				t.Fatal(err)
			}
			again, err := world.PrepareBoss(t.Context(), world.level.owner, committed, transition)
			if err != nil || !reflect.DeepEqual(again.Data(t.Context()), proposal.Data(t.Context())) {
				t.Fatalf("boss retry changed payload: %v", err)
			}
			data := proposal.Data(t.Context())
			different, err := world.level.owner.Prepare(t.Context(), committed, campaign.Transition{CampaignID: data.CampaignID, Sequence: data.OperationSequence, Checkpoint: world.boss.spec.Anchor})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = world.PrepareLevelProgress(t.Context(), campaign.Transition{CampaignID: data.CampaignID, Sequence: data.OperationSequence, Checkpoint: world.boss.spec.Anchor}); err == nil {
				t.Fatal("pending victory allowed a competing progress proposal")
			}
			for _, ack := range []ServiceAcknowledgment{
				{},
				{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence + 1, Snapshot: proposal},
				{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence, Snapshot: committed},
				{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence, Snapshot: different},
			} {
				if err = world.AcknowledgeBoss(t.Context(), world.level.owner, ack); err == nil || world.Boss(t.Context()).Confirmed || world.boss.stage != BossPending {
					t.Fatal("failed/mismatched save published defeat")
				}
			}
			unfinished, err := buildLevelSection(t.Context(), world.level, world.boss.spec.Anchor)
			if err != nil {
				t.Fatal(err)
			}
			if unfinished.boss.stage != BossDormant || unfinished.boss.health != world.boss.definition.Health {
				t.Fatal("uncommitted victory survived restart")
			}
			err = world.AcknowledgeBoss(t.Context(), world.level.owner, ServiceAcknowledgment{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence, Snapshot: proposal})
			if err != nil {
				t.Fatal(err)
			}
			if !world.Boss(t.Context()).Confirmed || world.state.BossActive || !reflect.DeepEqual(world.level.committed.Data(t.Context()), data) {
				t.Fatal("exact save did not publish defeat to level")
			}
			restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, proposal)
			if err != nil {
				t.Fatal(err)
			}
			if !restored.Boss(t.Context()).Confirmed || restored.boss.health != 0 || restored.state.BossActive {
				t.Fatal("committed victory did not restore defeated")
			}
			authoredTicks(t, restored, 1)
		})
	}
}

func TestAuthoredBossVictorySurvivesSameTickPlayerDeath(t *testing.T) {
	world := authoredBossFixture(t, content.BossRook, nil)
	authoredStage(t, world, 2, 0, BossRecovery)
	world.boss.relays[0].Health, world.boss.health = 0, 22
	levelPosition(t, world, 730, 0)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Melee)}})
	authoredTicks(t, world, 13)
	command := levelCommand(PlayerCommand{})
	command.Objects.Feces.Limb.Combat.Hits = []DamageHit{{Attacker: "arena-hazard", Attack: "contact", Kind: LethalDamage, Amount: 100, Direction: 1}}

	err := world.StepLevel(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}

	if !world.motion.dead || world.boss.stage != BossPending {
		t.Fatal("simultaneous final strike and lethal contact lost victory")
	}
	proposal, err := world.PrepareBoss(t.Context(), world.level.owner, world.level.committed, campaign.Transition{CampaignID: serviceCampaignID, Sequence: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(proposal.Data(t.Context()).Defeated, content.BossRook) || world.Boss(t.Context()).Confirmed {
		t.Fatal("same-tick death published or discarded the unsaved victory")
	}
}

func TestAuthoredBossCrossesBothThresholds(t *testing.T) {
	world := authoredBossFixture(t, content.BossRook, nil)
	authoredStage(t, world, 0, 0, BossRecovery)
	world.initLimbs()
	world.motion.limbs = RightArm
	world.limbs.objects = []LimbObject{
		{ID: "left-leg", Socket: SocketLeftLeg, Generation: world.limbs.generation, Position: Vector{X: 779, Y: 30}, Velocity: Vector{X: 600}, Airborne: true, Damaging: true},
		{ID: "right-leg", Socket: SocketRightLeg, Generation: world.limbs.generation, Position: Vector{X: 779, Y: 30}, Velocity: Vector{X: 600}, Airborne: true, Damaging: true},
		{ID: "left-arm", Socket: SocketLeftArm, Generation: world.limbs.generation, Position: Vector{X: 779, Y: 30}, Velocity: Vector{X: 650}, Airborne: true, Damaging: true},
	}

	levelTick(t, world, PlayerCommand{})

	if world.boss.health != 25 || world.boss.phase != 1 || world.boss.stage != BossTransition {
		t.Fatal("combined physical impacts did not interrupt at first threshold")
	}
	authoredTicks(t, world, 60)
	if world.boss.phase != 2 || world.boss.stage != BossTransition || world.boss.elapsed != 0 {
		t.Fatal("second threshold skipped its transition")
	}
	authoredTicks(t, world, 60)
	if world.boss.stage != BossTelegraph || world.boss.attack().ID != "hook" || !world.boss.relays[0].Required || world.boss.relays[0].Health != 20 {
		t.Fatal("final phase did not restore its required relay and learned attack")
	}
}

func TestAuthoredRecoveryRelayRequirementFollowsAttack(t *testing.T) {
	world := authoredBossFixture(t, content.BossInterlock, nil)
	authoredStage(t, world, 2, 0, BossRecovery)

	initial := world.Boss(t.Context())

	if initial.Protected || world.boss.relays[0].Required {
		t.Fatal("phase without a required relay blocked exposed sweep recovery")
	}
	authoredStage(t, world, 2, 1, BossRecovery)
	world.feces.distracted = map[string]distraction{world.boss.relays[0].ID: {Until: world.state.Tick + 10000, ImmuneUntil: world.state.Tick + 20000}}
	if !world.Boss(t.Context()).Protected || !world.boss.relays[0].Required {
		t.Fatal("attack-specific relay requirement was lost or distracted open")
	}
}

func TestAuthoredProtectedRecoveryNeverAcceptsDamage(t *testing.T) {
	world := authoredBossFixture(t, content.BossInterlock, func(set *content.LevelSet) {
		spec := authoredSpec(set, content.BossInterlock)
		protected := spec.Attacks[0]
		protected.ID, protected.Recovery.Exposure = "shielded-sweep", content.BossProtected
		spec.Attacks = append(spec.Attacks, protected)
		spec.Phases[0].Attacks = append(spec.Phases[0].Attacks, protected.ID)
	})
	authoredStage(t, world, 0, 1, BossRecovery)

	authoredStrike(t, world, 730)

	if world.boss.health != 150 || !world.Boss(t.Context()).Protected || world.Boss(t.Context()).StateKey != content.StateProtected {
		t.Fatal("protected recovery accepted damage")
	}
}

func TestAuthoredBossTimedHazardWindows(t *testing.T) {
	world := authoredBossFixture(t, content.BossInterlock, func(set *content.LevelSet) {
		attack := &authoredSpec(set, content.BossInterlock).Attacks[0]
		attack.Behavior, attack.TelegraphMS, attack.ActiveMS = content.BossFloorBarrier, 100, 300
		attack.Hazard = &content.BayHazard{Bounds: content.Rect{X: 300, Width: 200, Height: 100},
			Waiting: content.Rect{X: 100, Width: 100, Height: 100}, WarningMS: 100, ActiveMS: 100, InactiveMS: 100, OffsetMS: 0}
	})
	levelPosition(t, world, 380, 0)
	authoredStage(t, world, 0, 0, BossTelegraph)

	authoredTicks(t, world, 12)

	view := world.Boss(t.Context())
	if world.state.Health != 100 || view.Hazard == nil || view.Hazard.Phase != HazardActive {
		t.Fatal("hazard warning did not precede active boundary")
	}
	authoredTicks(t, world, 1)
	if world.state.Health != 80 {
		t.Fatal("authored active hazard did not apply attack damage")
	}
	// Set the next deterministic window boundary without changing hazard data.
	world.boss.elapsed = 12
	world.combat.immuneUntil = 0
	world.combat.receivedHits = nil
	levelPosition(t, world, 380, 0)
	authoredTicks(t, world, 1)
	if world.state.Health != 80 || world.Boss(t.Context()).Hazard.Phase != HazardSafe {
		t.Fatal("inactive hazard caused damage")
	}
	world.boss.elapsed = 24
	authoredTicks(t, world, 1)
	if world.state.Health != 80 || world.Boss(t.Context()).Hazard.Phase != HazardWarning {
		t.Fatal("repeated hazard warning caused damage")
	}
}

func TestAuthoredBossTimedHazardDamagesSuccessiveCycles(t *testing.T) {
	world := authoredBossFixture(t, content.BossInterlock, func(set *content.LevelSet) {
		attack := &authoredSpec(set, content.BossInterlock).Attacks[0]
		attack.Behavior, attack.TelegraphMS, attack.ActiveMS = content.BossFloorBarrier, 100, 6000
		attack.Hazard = &content.BayHazard{Bounds: content.Rect{X: 300, Width: 200, Height: 100},
			Waiting: content.Rect{X: 100, Width: 100, Height: 100}, WarningMS: 100, ActiveMS: 1000, InactiveMS: 1000}
	})
	levelPosition(t, world, 380, 0)
	authoredStage(t, world, 0, 0, BossTelegraph)

	authoredTicks(t, world, 12)

	for cycle := 0; cycle < 3; cycle++ {
		for range 120 {
			// Maintain contact through knockback without clearing immunity or
			// hit history, including after immunity expires in this window.
			levelPosition(t, world, 380, 0)
			levelTick(t, world, PlayerCommand{})
		}
		expectedHealth := 100 - 20*(cycle+1)
		if world.state.Health != expectedHealth || world.state.Tick < world.combat.immuneUntil {
			t.Fatalf("cycle %d: health %d, want %d after immunity expires", cycle, world.state.Health, expectedHealth)
		}
		if cycle < 2 {
			authoredTicks(t, world, 132)
			if world.state.Health != expectedHealth || world.Boss(t.Context()).Hazard.Phase != HazardActive {
				t.Fatal("safe and warning windows damaged the player or failed to repeat")
			}
		}
	}
}

func TestAuthoredBossUnavailablePrerequisiteStaysDormant(t *testing.T) {
	world := authoredBossFixture(t, content.BossRook, func(set *content.LevelSet) {
		spec := authoredSpec(set, content.BossRook)
		spec.Prerequisites = append(spec.Prerequisites, content.Prerequisite{Kind: content.PrerequisiteObservation, ID: "o-vault-documents"})
	})

	authoredTicks(t, world, 100)

	if world.boss.stage != BossDormant || len(world.Boss(t.Context()).Danger) != 0 || world.state.Health != 100 {
		t.Fatal("uncommitted prerequisites started combat")
	}
}

func TestAuthoredBossArenaViewAndFailedTickIsolation(t *testing.T) {
	world := authoredBossFixture(t, content.BossInterlock, nil)
	arena, err := NewBossArena(t.Context(), world)
	if err != nil {
		t.Fatal(err)
	}

	err = arena.Step(t.Context(), levelCommand(PlayerCommand{}).Objects)
	if err != nil {
		t.Fatal(err)
	}

	view := arena.View(t.Context())
	if view.Boss.Stage != BossTelegraph || !slices.Equal(view.Danger, world.Boss(t.Context()).Danger) || len(view.Danger) == 0 {
		t.Fatal("arena did not consume the authored executor")
	}
	view.Danger[0].X++
	view.Boss.Relays[0].Health = 0
	if view.Danger[0] == world.Boss(t.Context()).Danger[0] || world.boss.relays[0].Health != 20 {
		t.Fatal("arena view leaked mutable state")
	}
	authoredStage(t, world, 1, 0, BossActive)
	world.boss.locked = []Vector{{X: 400, Y: 30}}
	before := cloneBoss(world.boss)
	tick := world.state.Tick
	bad := levelCommand(PlayerCommand{}).Objects
	bad.Feces.Targets = []FecesTarget{{Collider: Collider{ID: "invalid"}}}
	if err = arena.Step(t.Context(), bad); err == nil {
		t.Fatal("malformed target accepted")
	}
	if !reflect.DeepEqual(before, world.boss) || world.state.Tick != tick {
		t.Fatal("failed prediction mutated the encounter")
	}
}
