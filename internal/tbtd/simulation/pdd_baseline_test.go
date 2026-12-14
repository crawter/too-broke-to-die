// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/settings"
)

// These expectations are independently transcribed from the mechanics contract.
// Tick boundaries use completed ticks; movement samples input before integration.
func TestBodyCapabilityBaseline(t *testing.T) {
	for _, test := range []struct {
		name             string
		limbs            LimbMask
		run, jump, evade float64
		attackRun        float64
		damage           int
		reach            float64
		recovery         int
	}{
		{name: "intact", limbs: AllLimbs, run: 320, jump: 760, evade: 650, attackRun: 256, damage: 22, reach: 48, recovery: 30},
		{name: "both arms and left leg", limbs: LeftArm | RightArm | LeftLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 22, reach: 48, recovery: 30},
		{name: "both arms and right leg", limbs: LeftArm | RightArm | RightLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 22, reach: 48, recovery: 30},
		{name: "both arms without legs", limbs: LeftArm | RightArm, run: 120, attackRun: 96, damage: 22, reach: 48, recovery: 30},
		{name: "left arm and both legs", limbs: LeftArm | LeftLeg | RightLeg, run: 320, jump: 760, evade: 650, attackRun: 256, damage: 16, reach: 48, recovery: 30},
		{name: "left limbs", limbs: LeftArm | LeftLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 16, reach: 48, recovery: 30},
		{name: "left arm and right leg", limbs: LeftArm | RightLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 16, reach: 48, recovery: 30},
		{name: "left arm without legs", limbs: LeftArm, run: 120, attackRun: 96, damage: 16, reach: 48, recovery: 30},
		{name: "right arm and both legs", limbs: RightArm | LeftLeg | RightLeg, run: 320, jump: 760, evade: 650, attackRun: 256, damage: 16, reach: 48, recovery: 30},
		{name: "right arm and left leg", limbs: RightArm | LeftLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 16, reach: 48, recovery: 30},
		{name: "right limbs", limbs: RightArm | RightLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 16, reach: 48, recovery: 30},
		{name: "right arm without legs", limbs: RightArm, run: 120, attackRun: 96, damage: 16, reach: 48, recovery: 30},
		{name: "both legs without arms", limbs: LeftLeg | RightLeg, run: 320, jump: 760, evade: 650, attackRun: 256, damage: 10, reach: 32, recovery: 36},
		{name: "left leg without arms", limbs: LeftLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 10, reach: 32, recovery: 36},
		{name: "right leg without arms", limbs: RightLeg, run: 230, jump: 620, evade: 440, attackRun: 184, damage: 10, reach: 32, recovery: 36},
		{name: "no limbs", run: 120, attackRun: 96, damage: 10, reach: 32, recovery: 36},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			runner, jumper, evader, fighter := combatWorld(t), combatWorld(t), combatWorld(t), combatWorld(t)
			attacker := combatWorld(t)
			for _, world := range []*World{runner, jumper, evader, fighter, attacker} {
				if err := world.SetPlayerLimbs(ctx, test.limbs); err != nil {
					t.Fatal(err)
				}
			}
			addCombatEnemy(t, fighter, "target", MeleeEnemy, 50)

			for tick := 0; tick < 40; tick++ {
				movementStep(t, runner, PlayerCommand{Move: 1})
				movementStep(t, attacker, PlayerCommand{Move: 1})
			}
			combatStep(t, attacker, CombatCommand{Player: PlayerCommand{Move: 1, Edges: []PlayerEdge{press(settings.Melee)}}})
			movementStep(t, jumper, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})
			movementStep(t, evader, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})
			combatStep(t, fighter, CombatCommand{Visible: Rect{X: -500, Width: 100, Height: 100}, Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Melee)}}})
			for tick := 1; tick < 15; tick++ {
				combatStep(t, fighter, CombatCommand{Visible: Rect{X: -500, Width: 100, Height: 100}})
			}

			if runner.state.Player.Velocity.X != test.run {
				t.Fatalf("run: %v", runner.state.Player.Velocity)
			}
			if attacker.state.Player.Velocity.X != test.attackRun || attacker.CombatView(ctx).Attack.Phase != PhaseWindup {
				t.Fatalf("running attack: velocity %v, attack %+v", attacker.state.Player.Velocity, attacker.CombatView(ctx).Attack)
			}
			wantJump := 0.0
			if test.jump > 0 {
				wantJump = test.jump - 2200.0/120
			}
			if math.Abs(jumper.state.Player.Velocity.Y-wantJump) > 1e-8 {
				t.Fatalf("jump: %v", jumper.state.Player.Velocity)
			}
			if evader.state.Player.Velocity.X != test.evade || (evader.PlayerStatus().Action == EvadeAction) != (test.evade > 0) {
				t.Fatalf("evade: %+v", evader.PlayerStatus())
			}
			attack := fighter.CombatView(ctx).Attack
			if attack.Damage != test.damage || attack.Reach != test.reach || attack.Phase != PhaseActive || fighter.combat.enemies[0].Health != 60-test.damage {
				t.Fatalf("melee: %+v", fighter.CombatView(ctx))
			}
			for completed := 16; completed < 25+test.recovery; completed++ {
				combatStep(t, fighter, CombatCommand{Visible: Rect{X: -500, Width: 100, Height: 100}})
				if completed == 24 && fighter.CombatView(ctx).Attack.Phase != PhaseActive {
					t.Fatal("melee active interval ended before ten ticks")
				}
				if completed == 25 && fighter.CombatView(ctx).Attack.Phase != PhaseRecovery {
					t.Fatal("melee active interval outlasted ten ticks")
				}
			}
			if fighter.CombatView(ctx).Attack.Phase != PhaseRecovery || fighter.combat.enemies[0].Health != 60-test.damage {
				t.Fatal("recovery duration or once-per-target rule changed")
			}
			combatStep(t, fighter, CombatCommand{})
			if fighter.CombatView(ctx).Attack.ID != 0 {
				t.Fatal("attack outlasted its recovery")
			}
		})
	}
}

func TestMovementTimingBaseline(t *testing.T) {
	t.Run("evade and cooldown", func(t *testing.T) {
		world := combatWorld(t, Collider{ID: "wall", Kind: Solid, Bounds: Rect{X: 40, Width: 2, Height: 100}})

		for tick := 0; tick < 79; tick++ {
			command := PlayerCommand{}
			if tick == 0 || tick == 30 || tick == 78 {
				command.Edges = []PlayerEdge{release(settings.Evade), press(settings.Evade)}
			}
			movementStep(t, world, command)

			wantEvade := tick < 22 || tick == 78
			wantImmune := tick < 15 || tick == 78
			if (world.PlayerStatus().Action == EvadeAction) != wantEvade || world.PlayerStatus().OrdinaryImmune != wantImmune {
				t.Fatalf("tick %d: %+v", tick, world.PlayerStatus())
			}
			if world.state.Player.Bounds.X+28 > 40 {
				t.Fatal("evade passed solid cover")
			}
		}
	})
	t.Run("drop exclusion", func(t *testing.T) {
		world := movementWorld(t, Collider{ID: "ledge", Kind: OneWay, Bounds: Rect{X: -50, Y: 96, Width: 100, Height: 4}})
		world.state.Player.Bounds.Y, world.state.Player.Support = 100, "ledge"

		for tick := 0; tick < 23; tick++ {
			command := PlayerCommand{Down: true}
			if tick == 0 {
				command.Edges = []PlayerEdge{press(settings.Jump)}
			}
			movementStep(t, world, command)

			if (world.state.Player.DropThrough == "ledge") != (tick < 22) {
				t.Fatalf("drop exclusion tick %d", tick)
			}
		}
	})
	t.Run("release cut and terminal fall", func(t *testing.T) {
		world := combatWorld(t)
		movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})

		movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Jump)}})

		if math.Abs(world.state.Player.Velocity.Y-(280-2200.0/120)) > 1e-8 {
			t.Fatalf("release cap: %v", world.state.Player.Velocity)
		}
		falling := movementWorld(t)
		falling.state.Player.Bounds.Y = 5000
		for tick := 0; tick < 120; tick++ {
			movementStep(t, falling, PlayerCommand{})
		}
		if falling.state.Player.Velocity.Y != -1000 {
			t.Fatal("terminal fall changed")
		}
	})
	for _, test := range []struct {
		name     string
		age      int
		wantJump bool
	}{
		{name: "buffer before expiry", age: 14, wantJump: true},
		{name: "buffer expires", age: 15},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := movementWorld(t, floorCollider())
			world.state.Player.Bounds.Y = 500
			movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})
			for tick := 1; tick < test.age; tick++ {
				movementStep(t, world, PlayerCommand{})
			}
			world.state.Player.Bounds.Y, world.state.Player.Velocity.Y = 2, -400

			movementStep(t, world, PlayerCommand{})

			if (world.state.Player.Velocity.Y > 0) != test.wantJump {
				t.Fatalf("buffer age %d: %v", test.age, world.state.Player.Velocity)
			}
		})
	}
	for _, test := range []struct {
		name     string
		elapsed  int
		wantJump bool
	}{
		{name: "forgiveness at boundary", elapsed: 12, wantJump: true},
		{name: "forgiveness expires", elapsed: 13},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := movementWorld(t)
			world.state.Tick, world.motion.hasGround, world.motion.lastGround = uint64(test.elapsed), true, 0
			world.state.Player.Bounds.Y = 100

			movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})

			if (world.state.Player.Velocity.Y > 0) != test.wantJump {
				t.Fatalf("forgiveness %d: %v", test.elapsed, world.state.Player.Velocity)
			}
		})
	}
}

func TestLimbChannelsBaseline(t *testing.T) {
	for _, test := range []struct {
		name      string
		selection settings.Action
		socket    SocketID
		mask      LimbMask
	}{
		{name: "left arm", selection: settings.SelectLeftArm, socket: SocketLeftArm, mask: LeftArm},
		{name: "right arm", selection: settings.SelectRightArm, socket: SocketRightArm, mask: RightArm},
		{name: "left leg", selection: settings.SelectLeftLeg, socket: SocketLeftLeg, mask: LeftLeg},
		{name: "right leg", selection: settings.SelectRightLeg, socket: SocketRightLeg, mask: RightLeg},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			ctx := t.Context()

			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(test.selection), press(settings.RemoveLimb)}}}})
			limbTicks(t, world, 40)

			if world.state.Health != 100 || world.LimbView(ctx).Attached != AllLimbs {
				t.Fatal("removal completed before 350 ms")
			}
			limbStep(t, world, LimbCommand{})
			view := world.LimbView(ctx)
			if world.state.Health != 92 || view.Attached != AllLimbs&^test.mask || len(view.Objects) != 1 || view.Objects[0].Socket != test.socket || view.Carried != view.Objects[0].ID || len(view.Events) != 3 {
				t.Fatalf("removal: %+v", view)
			}
			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}}}})
			limbTicks(t, world, 46)
			if world.LimbView(ctx).Attached == AllLimbs {
				t.Fatal("replacement completed before 400 ms")
			}
			limbStep(t, world, LimbCommand{})
			if world.LimbView(ctx).Attached != AllLimbs || len(world.LimbView(ctx).Objects) != 0 || world.state.Health != 92 {
				t.Fatal("replacement changed health or retained object")
			}
			removeSocket(t, world, test.selection)
			generation := world.LimbView(ctx).Generation
			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}}}})
			limbTicks(t, world, 178)
			if world.LimbView(ctx).Attached == AllLimbs {
				t.Fatal("regeneration completed before 1500 ms")
			}
			limbStep(t, world, LimbCommand{})
			view = world.LimbView(ctx)
			if view.Attached != AllLimbs || len(view.Objects) != 0 || view.Carried != "" || view.Generation != generation+1 || world.state.Health != 84 {
				t.Fatalf("regeneration heals or retains loose state: %+v", view)
			}
		})
	}
	for _, health := range []int{8, 9} {
		t.Run(fmt.Sprintf("health-%d", health), func(t *testing.T) {
			world := combatWorld(t)
			world.state.Health = health

			removeSocket(t, world, settings.SelectLeftArm)

			wantHealth, wantLimbs := 8, AllLimbs
			if health == 9 {
				wantHealth, wantLimbs = 1, AllLimbs&^LeftArm
			}
			if world.state.Health != wantHealth || world.LimbView(t.Context()).Attached != wantLimbs {
				t.Fatal("removal health boundary changed")
			}
		})
	}
}

func TestHealthAndThrowRefusalsBaseline(t *testing.T) {
	t.Run("medical pickup", func(t *testing.T) {
		world := combatWorld(t)
		world.state.Health = 50
		if err := world.AddMedicalPickup(t.Context(), MedicalPickup{ID: "medicine", Bounds: world.state.Player.Bounds}); err != nil {
			t.Fatal(err)
		}

		combatStep(t, world, CombatCommand{})

		if world.state.Health != 75 || !world.CombatView(t.Context()).Pickups[0].Collected {
			t.Fatal("medical pickup did not restore 25 health")
		}
	})
	for _, test := range []struct {
		name     string
		limbs    LimbMask
		portions int
		reason   string
	}{
		{name: "no resource", limbs: AllLimbs, reason: "refill_at_marked_station"},
		{name: "no arm", limbs: LeftLeg | RightLeg, portions: 5, reason: "reattach_or_regenerate_arm"},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			world.state.Feces = test.portions
			if err := world.SetPlayerLimbs(t.Context(), test.limbs); err != nil {
				t.Fatal(err)
			}

			fecesTick(t, world, FecesCommand{Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Throw)}}}}})

			if world.FecesView(t.Context()).Invalid != test.reason || world.state.Feces != test.portions || world.CombatView(t.Context()).Attack.ID != 0 {
				t.Fatal("throw refusal consumed inventory or lost its reason")
			}
		})
	}
}

func TestResourceFlightBaseline(t *testing.T) {
	ctx := t.Context()
	world := combatWorld(t)
	preview, err := world.PreviewThrow(ctx, Vector{X: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}

	fecesTick(t, world, FecesCommand{Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}}}}})
	fecesTicks(t, world, 10)

	if world.FecesView(ctx).Portions != 5 || len(world.CombatView(ctx).Projectiles) != 0 {
		t.Fatal("throw released before 12 ticks")
	}
	fecesTicks(t, world, 1)
	projectiles := world.CombatView(ctx).Projectiles
	if world.FecesView(ctx).Portions != 4 || len(projectiles) != 1 || projectiles[0].Velocity.X != 600 || math.Abs(projectiles[0].Velocity.Y+1400.0/120) > 1e-8 {
		t.Fatalf("throw release: %+v", projectiles)
	}
	if math.Abs(projectiles[0].Position.X-preview.Points[1].X) > 1e-8 || math.Abs(projectiles[0].Position.Y-preview.Points[1].Y) > 1e-8 {
		t.Fatal("preview differs from flight")
	}
	var impactTick uint64
	for completed := 13; completed <= 48; completed++ {
		fecesTicks(t, world, 1)
		for _, impact := range world.FecesView(ctx).Impacts {
			if impact.Kind == "floor" {
				impactTick = world.state.Tick
			}
		}
		if completed == 17 && world.CombatView(ctx).Attack.Phase != PhaseActive {
			t.Fatal("throw active interval ended early")
		}
		if completed == 18 && world.CombatView(ctx).Attack.Phase != PhaseRecovery {
			t.Fatal("throw active interval outlasted six ticks")
		}
	}
	if world.CombatView(ctx).Attack.ID != 0 {
		t.Fatal("throw recovery outlasted 30 ticks")
	}
	view := world.FecesView(ctx)
	if len(view.Smears) != 1 {
		t.Fatal("floor impact did not leave a mark")
	}
	if impactTick == 0 || view.Smears[0].Expires != impactTick+480 {
		t.Fatal("mark lifetime differs from 480 ticks after impact")
	}
	fecesTicks(t, world, int(view.Smears[0].Expires-world.state.Tick)-1)
	if len(world.FecesView(ctx).Smears) != 1 {
		t.Fatal("mark expired before 480 ticks")
	}
	fecesTicks(t, world, 1)
	if len(world.FecesView(ctx).Smears) != 0 {
		t.Fatal("mark outlasted 480 ticks")
	}
}

func TestRefillBaseline(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		t.Run(fmt.Sprintf("interrupted-%v", interrupted), func(t *testing.T) {
			world := combatWorld(t)
			world.state.Feces = 0
			if err := world.AddRefillStation(t.Context(), RefillStation{ID: "station", Position: Vector{X: 28}}); err != nil {
				t.Fatal(err)
			}

			fecesTick(t, world, FecesCommand{Station: "station", Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}}}}})
			fecesTicks(t, world, 178)

			if world.FecesView(t.Context()).Portions != 0 {
				t.Fatal("refill completed before 180 ticks")
			}
			command := FecesCommand{}
			if interrupted {
				command.Limb.Combat.Player.Edges = []PlayerEdge{release(settings.Interact)}
			}
			fecesTick(t, world, command)
			want := 5
			if interrupted {
				want = 0
			}
			if world.FecesView(t.Context()).Portions != want {
				t.Fatal("refill completion/cancellation changed")
			}
		})
	}
}

func TestProjectileTargetsBaseline(t *testing.T) {
	for _, test := range []struct {
		name                            string
		target                          FecesTarget
		kind                            string
		damage, stagger, stop, cooldown int
	}{
		{name: "receiver", target: targetFixture(FecesReceptor), kind: "receptor"},
		{name: "machinery", target: targetFixture(FecesMachinery), kind: "blocked"},
		{name: "source", target: targetFixture(FecesSource), kind: "source", stop: 240, cooldown: 480},
		{name: "protected boss", target: targetFixture(FecesBoss), kind: "boss_protected"},
		{name: "exposed boss", target: FecesTarget{Collider: targetFixture(FecesBoss).Collider, Kind: FecesBoss, Exposed: true, Recovery: "exposed"}, kind: "boss_exposed", damage: 8, stagger: 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)

			impact := fecesShot(t, world, test.target)

			if impact.Kind != test.kind || impact.Damage != test.damage || impact.StaggerTicks != test.stagger || impact.StopTicks != test.stop || impact.CooldownTicks != test.cooldown {
				t.Fatalf("impact: %+v", impact)
			}
		})
	}
	t.Run("enemy distraction and immunity", func(t *testing.T) {
		world := combatWorld(t)
		addCombatEnemy(t, world, "target", MeleeEnemy, 50)
		fecesTick(t, world, FecesCommand{Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}}}}})
		for tick := 0; tick < 40 && len(world.FecesView(t.Context()).Impacts) == 0; tick++ {
			fecesTicks(t, world, 1)
		}
		impactTick := world.state.Tick

		active, immune := world.Distraction("target")

		if world.CombatView(t.Context()).Enemies[0].Health != 52 || !active || immune {
			t.Fatal("enemy hit did not damage and distract")
		}
		fecesTicks(t, world, 143)
		if active, _ := world.Distraction("target"); !active {
			t.Fatal("distraction ended before 144 ticks")
		}
		fecesTicks(t, world, 1)
		if active, immune := world.Distraction("target"); active || !immune {
			t.Fatal("distraction boundary changed")
		}
		fecesTicks(t, world, 239)
		if _, immune := world.Distraction("target"); !immune {
			t.Fatal("immunity ended before 240 ticks")
		}
		fecesTicks(t, world, 1)
		if active, immune := world.Distraction("target"); active || immune || world.state.Tick != impactTick+384 {
			t.Fatal("distraction immunity outlasted its interval")
		}
	})
}

func TestLimbProjectileBaseline(t *testing.T) {
	for _, test := range []struct {
		name      string
		selection settings.Action
		speed     float64
		health    int
	}{
		{name: "arm", selection: settings.SelectLeftArm, speed: 650, health: 35},
		{name: "leg", selection: settings.SelectLeftLeg, speed: 600, health: 25},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			removeSocket(t, world, test.selection)
			addCombatEnemy(t, world, "target", MeleeEnemy, 80)
			preview, err := world.PreviewLimbThrow(t.Context(), Vector{X: 1}, nil)
			if err != nil {
				t.Fatal(err)
			}

			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}}}})
			limbTicks(t, world, 11)

			object := world.LimbView(t.Context()).Objects[0]
			if object.Velocity.X != test.speed || math.Abs(object.Velocity.Y+1600.0/120) > 1e-8 || math.Abs(object.Position.X-preview.Points[1].X) > 1e-8 {
				t.Fatalf("limb flight: %+v", object)
			}
			limbTicks(t, world, 30)
			if world.CombatView(t.Context()).Enemies[0].Health != test.health || world.state.Feces != 5 {
				t.Fatal("limb damage or inventory isolation changed")
			}
		})
	}
	t.Run("preview arc length", func(t *testing.T) {
		world := combatWorld(t)
		removeSocket(t, world, settings.SelectLeftLeg)
		world.state.Player.Bounds.Y = 2000

		preview, err := world.PreviewLimbThrow(t.Context(), Vector{X: 1}, nil)
		if err != nil {
			t.Fatal(err)
		}

		distance := 0.0
		for i := 1; i < len(preview.Points); i++ {
			distance += math.Hypot(preview.Points[i].X-preview.Points[i-1].X, preview.Points[i].Y-preview.Points[i-1].Y)
		}
		if preview.Impact != nil || math.Abs(distance-600) > 1e-7 {
			t.Fatalf("unobstructed preview range: %v", distance)
		}
	})
	t.Run("one bounce and settled weight", func(t *testing.T) {
		world := combatWorld(t, Collider{ID: "wall", Kind: Solid, Bounds: Rect{X: 35, Width: 1, Height: 100}})
		removeSocket(t, world, settings.SelectLeftArm)

		limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}}}})
		limbTicks(t, world, 16)

		object := world.LimbView(t.Context()).Objects[0]
		if !object.Bounced || object.Damaging || math.Abs(object.Velocity.X+650*0.35) > 1e-8 {
			t.Fatalf("bounce: %+v", object)
		}
		limbTicks(t, world, 240)
		object = world.LimbView(t.Context()).Objects[0]
		plate := Rect{X: object.Position.X - 1, Y: object.Position.Y - 1, Width: 2, Height: 2}
		weights, err := world.LimbWeights(t.Context(), plate)
		if err != nil {
			t.Fatal(err)
		}
		if object.Airborne || len(weights) != 1 {
			t.Fatal("settled limb does not weigh on plate")
		}
	})
}

func TestInteractionHoldBaseline(t *testing.T) {
	for _, test := range []struct {
		name            string
		x               float64
		moveAt          int
		found, complete bool
	}{
		{name: "edge of range", x: 76, found: true, complete: true},
		{name: "outside range", x: 76.01},
		{name: "movement cancels", x: 30, moveAt: 35, found: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			addTarget(t, world, InteractionTarget{ID: "terminal", Kind: InteractionService, Bounds: Rect{X: test.x, Width: 4, Height: 4}})
			if world.InteractionView(t.Context()).Found != test.found {
				t.Fatal("interaction range changed")
			}

			for tick := 1; tick <= 36; tick++ {
				player := PlayerCommand{}
				if tick == 1 {
					player.Edges = []PlayerEdge{press(settings.Interact)}
				}
				if tick == test.moveAt {
					player.Move = 1
				}
				objectTick(t, world, player)
				if tick == 35 && test.complete && world.InteractionView(t.Context()).Progress != 35 {
					t.Fatal("hold progress changed")
				}
			}

			completed := false
			for _, event := range world.InteractionView(t.Context()).Events {
				completed = completed || event.Kind == "completed"
			}
			if completed != test.complete || world.state.Health != 100 || world.state.Feces != 5 {
				t.Fatal("hold completion consumed resources or ignored cancellation")
			}
		})
	}
}

func TestServiceEvidenceCommitBaseline(t *testing.T) {
	for _, test := range []struct {
		name   string
		family int
	}{
		{name: "freight", family: 0}, {name: "passage", family: 1}, {name: "deposit", family: 2}, {name: "witnessed act", family: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			owner, manifest, bays, committed, world := activeService(t, test.family)
			completeServiceActions(t, world)
			before := cloneState(world.state)
			transition := campaign.Transition{CampaignID: serviceCampaignID, Sequence: committed.Data(ctx).OperationSequence + 1}

			proposal, err := world.PrepareService(ctx, owner, committed, transition)
			if err != nil {
				t.Fatal(err)
			}

			if proposal.Credits() != committed.Credits()+1 || world.ServiceView(ctx).Status != ServicePending {
				t.Fatal("proposal published before save")
			}
			if err := world.StepServices(ctx, ServiceCommand{}); err == nil || !reflect.DeepEqual(before, world.state) {
				t.Fatal("pending service did not freeze the complete world")
			}
			if err := world.AcknowledgeService(ctx, owner, manifest, bays, serviceAck(committed)); err == nil {
				t.Fatal("nonexact snapshot acknowledged")
			}
			if world.ServiceView(ctx).Status != ServicePending {
				t.Fatal("failed acknowledgment published receipt")
			}
			if err := world.AcknowledgeService(ctx, owner, manifest, bays, serviceAck(proposal)); err != nil {
				t.Fatal(err)
			}
			if world.ServiceView(ctx).Status != ServiceCertified || len(world.state.Receipts) != proposal.Credits() {
				t.Fatal("saved receipt not published")
			}
			restored, err := NewWorld(ctx, owner, manifest, proposal, bays, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(restored.state.Receipts) != proposal.Credits() {
				t.Fatal("saved receipt lost on restore")
			}
		})
	}
}

func TestBossProtectionBaseline(t *testing.T) {
	for _, test := range []struct {
		name       string
		stage      BossStage
		wantHealth int
	}{
		{name: "telegraph", stage: BossTelegraph, wantHealth: 420},
		{name: "active", stage: BossActive, wantHealth: 420},
		{name: "transition", stage: BossTransition, wantHealth: 420},
		{name: "recovery", stage: BossRecovery, wantHealth: 412},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, _, world := bossFixture(t)
			world.boss.stage, world.boss.recovery = test.stage, 1
			world.combat.projectiles = []Projectile{{ID: "shot", Attacker: "player", Attack: "shot", Position: Vector{X: 599, Y: 30}, Velocity: Vector{X: 600}, PlayerOwned: true}}

			bossTick(t, world, PlayerCommand{})

			if world.Boss(t.Context()).Health != test.wantHealth {
				t.Fatalf("boss protection: %+v", world.Boss(t.Context()))
			}
		})
	}
	t.Run("phase threshold interrupts attack", func(t *testing.T) {
		_, _, _, _, world := bossFixture(t)
		world.boss.stage, world.boss.recovery, world.boss.health = BossRecovery, 1, world.boss.definition.Thresholds[0]+1
		world.combat.projectiles = []Projectile{{ID: "old-attack", Attacker: "ENC-HOS-05", Attack: "old", Position: Vector{X: 900, Y: 100}}}

		bossTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Melee)}})
		for tick := 1; tick < 15; tick++ {
			bossTick(t, world, PlayerCommand{})
		}

		if world.Boss(t.Context()).Stage != BossTransition || world.Boss(t.Context()).Phase != 2 || len(world.CombatView(t.Context()).Projectiles) != 0 {
			t.Fatal("threshold did not interrupt and advance phase")
		}
	})
}

func TestBossSaveBoundaryBaseline(t *testing.T) {
	ctx := context.Background()
	owner, manifest, bays, committed, world := bossFixture(t)
	world.boss.stage, world.boss.phase, world.boss.recovery, world.boss.health = BossRecovery, 2, 1, 22

	bossTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Melee)}})
	for tick := 1; tick < 15; tick++ {
		bossTick(t, world, PlayerCommand{})
	}

	if world.Boss(ctx).Stage != BossPending || world.Boss(ctx).Confirmed {
		t.Fatal("zero health published victory before save")
	}
	before := cloneState(world.state)
	if err := world.StepBoss(ctx, ObjectCommand{}); err == nil || !reflect.DeepEqual(before, world.state) {
		t.Fatal("pending boss advanced")
	}
	proposal, err := world.PrepareBoss(ctx, owner, committed, campaign.Transition{CampaignID: serviceCampaignID, Sequence: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := world.AcknowledgeBoss(ctx, owner, serviceAck(committed)); err == nil {
		t.Fatal("nonexact victory snapshot accepted")
	}
	if err := world.AcknowledgeBoss(ctx, owner, serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if world.Boss(ctx).Stage != BossDefeated || !world.Boss(ctx).Confirmed {
		t.Fatal("saved victory not published")
	}
	restored, err := NewWorld(ctx, owner, manifest, proposal, bays, nil)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Boss(ctx).Stage != BossDefeated {
		t.Fatal("saved victory not restored")
	}
}
