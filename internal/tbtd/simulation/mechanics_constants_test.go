// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestMechanicsDeterministicFixedTick(t *testing.T) {
	first, second := movementWorld(t), movementWorld(t)
	input := TickInput{Velocity: Vector{X: 120, Y: 60}}

	for i := 0; i < 120; i++ {
		if err := first.Step(t.Context(), input); err != nil {
			t.Fatal(err)
		}
		if err := second.Step(t.Context(), input); err != nil {
			t.Fatal(err)
		}
	}

	if first.state.Tick != 120 || math.Abs(first.state.Player.Bounds.X-120) > 1e-9 || math.Abs(first.state.Player.Bounds.Y-60) > 1e-9 {
		t.Fatalf("one second of integration: %+v", first.state)
	}
	if !reflect.DeepEqual(first.state, second.state) {
		t.Fatal("identical tick inputs diverged")
	}
}

func TestMechanicsLegCapabilities(t *testing.T) {
	for _, test := range []struct {
		name             string
		mask             LimbMask
		run, jump, evade float64
	}{
		{name: "two", mask: AllLimbs, run: 320, jump: 760, evade: 650},
		{name: "left", mask: AllLimbs &^ RightLeg, run: 230, jump: 620, evade: 440},
		{name: "right", mask: AllLimbs &^ LeftLeg, run: 230, jump: 620, evade: 440},
		{name: "none", mask: LeftArm | RightArm, run: 120},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			if err := world.SetPlayerLimbs(t.Context(), test.mask); err != nil {
				t.Fatal(err)
			}

			for i := 0; i < 30; i++ {
				movementStep(t, world, PlayerCommand{Move: 1})
			}
			movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})

			if math.Abs(world.previous.Player.Velocity.X-test.run) > 1e-9 {
				t.Fatalf("run speed: %v", world.previous.Player.Velocity.X)
			}
			if test.jump == 0 {
				if world.state.Player.Velocity.Y > 0 {
					t.Fatal("configuration jumped without legs")
				}
			} else if math.Abs(world.state.Player.Velocity.Y-(test.jump-2200.0/120)) > 1e-9 {
				t.Fatalf("jump velocity: %v", world.state.Player.Velocity.Y)
			}
			other := combatWorld(t)
			if err := other.SetPlayerLimbs(t.Context(), test.mask); err != nil {
				t.Fatal(err)
			}

			movementStep(t, other, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})

			if other.state.Player.Velocity.X != test.evade || (other.motion.action == EvadeAction) != (test.evade > 0) {
				t.Fatalf("evade: %+v", other.PlayerStatus())
			}
		})
	}
}

func TestMechanicsGravityAndJumpRelease(t *testing.T) {
	world := movementWorld(t)
	world.state.Player.Bounds.Y = 10000

	movementStep(t, world, PlayerCommand{})

	if math.Abs(world.state.Player.Velocity.Y+2200.0/120) > 1e-9 {
		t.Fatalf("gravity: %v", world.state.Player.Velocity.Y)
	}
	for i := 0; i < 120; i++ {
		movementStep(t, world, PlayerCommand{})
	}
	if world.state.Player.Velocity.Y != -1000 {
		t.Fatalf("fall cap: %v", world.state.Player.Velocity.Y)
	}
	world.state.Player.Velocity.Y = 760
	world.motion.jumpActive = true

	movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Jump)}})

	if math.Abs(world.state.Player.Velocity.Y-(280-2200.0/120)) > 1e-9 {
		t.Fatalf("early release: %v", world.state.Player.Velocity.Y)
	}
}

func TestMechanicsJumpWindows(t *testing.T) {
	for _, test := range []struct {
		name       string
		age        uint64
		lastGround uint64
		want       bool
	}{
		{name: "buffer final tick", age: 14, lastGround: 114, want: true},
		{name: "buffer expired", age: 15, lastGround: 115},
		{name: "coyote final tick", age: 0, lastGround: 88, want: true},
		{name: "coyote expired", age: 0, lastGround: 87},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := movementWorld(t)
			world.motion.hasGround = true
			world.motion.lastGround = test.lastGround
			world.motion.collectEdges([]PlayerEdge{press(settings.Jump)}, 100)

			got := world.startJump(100+test.age, 760)

			if got != test.want {
				t.Fatalf("jump allowed %v, want %v", got, test.want)
			}
		})
	}
}

func TestMechanicsDropDuration(t *testing.T) {
	world := movementWorld(t, Collider{ID: "platform", Kind: OneWay, Bounds: Rect{X: -50, Y: 96, Width: 100, Height: 4}})
	world.state.Player.Bounds.Y = 100
	world.state.Player.Support = "platform"

	movementStep(t, world, PlayerCommand{Down: true, Edges: []PlayerEdge{press(settings.Jump)}})
	for i := 1; i < 22; i++ {
		movementStep(t, world, PlayerCommand{})
	}

	if world.state.Player.DropThrough != "platform" {
		t.Fatal("drop exclusion ended before 22 ticks")
	}
	movementStep(t, world, PlayerCommand{})
	if world.state.Player.DropThrough != "" {
		t.Fatal("drop exclusion exceeded 22 ticks")
	}
}

func TestMechanicsEvadeIntervals(t *testing.T) {
	world := combatWorld(t)

	for i := 0; i <= 22; i++ {
		command := PlayerCommand{}
		if i == 0 {
			command.Edges = []PlayerEdge{press(settings.Evade)}
		}
		movementStep(t, world, command)
		if (world.motion.action == EvadeAction) != (i < 22) || world.motion.immune != (i < 15) {
			t.Fatalf("evade boundary %d: %+v", i, world.PlayerStatus())
		}
	}

	if world.motion.cooldownUntil != 78 {
		t.Fatalf("evade cooldown: %d", world.motion.cooldownUntil)
	}
	world.state.Tick = 77
	movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Evade), press(settings.Evade)}})
	if world.motion.action == EvadeAction {
		t.Fatal("cooldown ended before tick 78")
	}
	movementStep(t, world, PlayerCommand{})
	if world.motion.action != EvadeAction {
		t.Fatal("buffered evade unavailable at tick 78")
	}
}

func TestMechanicsLimbChannelBoundaries(t *testing.T) {
	world := combatWorld(t)

	limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.RemoveLimb)}}}})
	limbTicks(t, world, 40)

	if world.state.Health != 100 || world.motion.limbs != AllLimbs {
		t.Fatal("removal completed before 350 ms")
	}
	limbTicks(t, world, 1)
	if world.state.Health != 92 || world.motion.limbs != AllLimbs&^LeftArm {
		t.Fatal("350 ms removal did not cost eight health")
	}
	limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}}}})
	limbTicks(t, world, 46)
	if world.motion.limbs == AllLimbs {
		t.Fatal("replacement completed before 400 ms")
	}
	limbTicks(t, world, 1)
	if world.motion.limbs != AllLimbs {
		t.Fatal("replacement did not complete at 400 ms")
	}
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^RightArm); err != nil {
		t.Fatal(err)
	}
	limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{release(settings.Interact), press(settings.Regenerate)}}}})
	limbTicks(t, world, 178)
	if world.motion.limbs == AllLimbs {
		t.Fatal("regeneration completed before 1500 ms")
	}
	limbTicks(t, world, 1)
	if world.motion.limbs != AllLimbs {
		t.Fatal("regeneration did not complete at 1500 ms")
	}
}

func TestMechanicsRegenerationRequiresMissingLimbAndHold(t *testing.T) {
	world := combatWorld(t)

	limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}}}})

	if world.limbs.invalid != "no_missing_limbs" || world.limbs.channel.kind != "" {
		t.Fatal("regeneration started with all limbs attached")
	}
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^RightLeg); err != nil {
		t.Fatal(err)
	}

	limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{release(settings.Regenerate), press(settings.Regenerate)}}}})
	limbTicks(t, world, 178)
	limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{release(settings.Regenerate)}}}})

	if world.motion.limbs != AllLimbs&^RightLeg || world.limbs.channel.kind != "" {
		t.Fatal("regeneration completed without holding to the 1500 ms boundary")
	}
}

func TestMechanicsRemovalPreconditions(t *testing.T) {
	for _, test := range []struct {
		name     string
		health   int
		grounded bool
		want     int
	}{
		{name: "eight health", health: 8, grounded: true, want: 8},
		{name: "nine health", health: 9, grounded: true, want: 1},
		{name: "airborne", health: 100, want: 100},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			world.state.Health = test.health
			if !test.grounded {
				world.state.Player.Support = ""
				world.state.Player.Bounds.Y = 10000
			}

			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.RemoveLimb)}}}})
			limbTicks(t, world, 41)

			if world.state.Health != test.want || (world.motion.limbs != AllLimbs) != (test.want < test.health) {
				t.Fatalf("removal: health %d, limbs %d", world.state.Health, world.motion.limbs)
			}
		})
	}
}

func TestMechanicsAttackIntervalsAndArms(t *testing.T) {
	for _, test := range []struct {
		name     string
		limbs    LimbMask
		action   settings.Action
		damage   int
		reach    float64
		windup   uint64
		active   uint64
		recovery uint64
	}{
		{name: "two arms melee", limbs: AllLimbs, action: settings.Melee, damage: 22, reach: 48, windup: 15, active: 10, recovery: 30},
		{name: "left arm melee", limbs: AllLimbs &^ RightArm, action: settings.Melee, damage: 16, reach: 48, windup: 15, active: 10, recovery: 30},
		{name: "right arm melee", limbs: AllLimbs &^ LeftArm, action: settings.Melee, damage: 16, reach: 48, windup: 15, active: 10, recovery: 30},
		{name: "no arms melee", limbs: LeftLeg | RightLeg, action: settings.Melee, damage: 10, reach: 32, windup: 15, active: 10, recovery: 36},
		{name: "two arms throw", limbs: AllLimbs, action: settings.Throw, windup: 12, active: 6, recovery: 30},
		{name: "left arm throw", limbs: AllLimbs &^ RightArm, action: settings.Throw, windup: 12, active: 6, recovery: 30},
		{name: "right arm throw", limbs: AllLimbs &^ LeftArm, action: settings.Throw, windup: 12, active: 6, recovery: 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			world.motion.limbs = test.limbs

			world.beginCombat(test.action, 100)

			if world.combat.attack.Damage != test.damage || world.combat.attack.Reach != test.reach || world.motion.actionUntil != 100+test.windup+test.active+test.recovery {
				t.Fatalf("attack commitment: %+v", world.combat.attack)
			}
			for elapsed := uint64(0); elapsed <= test.windup+test.active+test.recovery; elapsed++ {
				world.state.Tick = 100 + elapsed
				if err := world.advancePlayerAttack(t.Context()); err != nil {
					t.Fatal(err)
				}
				want := PhaseWindup
				switch {
				case elapsed >= test.windup+test.active+test.recovery:
					want = ""
				case elapsed >= test.windup+test.active:
					want = PhaseRecovery
				case elapsed >= test.windup:
					want = PhaseActive
				}
				if world.combat.attack.Phase != want {
					t.Fatalf("elapsed %d: phase %s, want %s", elapsed, world.combat.attack.Phase, want)
				}
				portions := 5
				if test.action == settings.Throw && elapsed >= test.windup {
					portions = 4
				}
				if world.state.Feces != portions {
					t.Fatalf("elapsed %d: portions %d, want %d", elapsed, world.state.Feces, portions)
				}
			}
		})
	}
	world := combatWorld(t)
	world.motion.limbs = LeftLeg | RightLeg

	world.beginCombat(settings.Throw, 0)

	if world.combat.attack.ID != 0 || world.state.Feces != 5 || world.combat.invalid != "throw_requires_arm" {
		t.Fatal("no-arm throw consumed ammunition or started an attack")
	}
}

func TestMechanicsInitialResources(t *testing.T) {
	owner, manifest, bays := campaignFixture(t)

	world, err := NewWorld(t.Context(), owner, manifest, campaign.Snapshot{}, bays, nil)
	if err != nil {
		t.Fatal(err)
	}

	if world.state.Health != 100 || world.state.Feces != 5 || world.PlayerStatus().Limbs != AllLimbs {
		t.Fatalf("initial resources: %+v", world.state)
	}
}

func TestMechanicsMedicalPickup(t *testing.T) {
	for _, test := range []struct{ health, want int }{{50, 75}, {90, 100}, {100, 100}} {
		t.Run(fmt.Sprint(test.health), func(t *testing.T) {
			world := combatWorld(t)
			world.state.Health = test.health
			if err := world.AddMedicalPickup(t.Context(), MedicalPickup{ID: "medical", Bounds: world.state.Player.Bounds}); err != nil {
				t.Fatal(err)
			}

			combatStep(t, world, CombatCommand{})

			if world.state.Health != test.want || world.combat.pickups[0].Collected != (test.health < 100) {
				t.Fatalf("medical pickup: health %d, collected %v", world.state.Health, world.combat.pickups[0].Collected)
			}
		})
	}
}

func TestMechanicsProjectileBallisticsAndRefill(t *testing.T) {
	world := combatWorld(t)
	world.combat.aim = Vector{X: 1}

	world.launchPlayerProjectile(t.Context(), PlayerAttack{ID: 1, Facing: 1})
	delta := fecesStep(&world.combat.projectiles[0].Velocity)

	if world.state.Feces != 5 || world.combat.projectiles[0].Velocity.X != 600 || math.Abs(delta.X-5) > 1e-9 || math.Abs(world.combat.projectiles[0].Velocity.Y+1400.0/120) > 1e-9 {
		t.Fatalf("projectile capacity or ballistics: %+v", world.combat.projectiles)
	}
	world.combat.projectiles = nil
	world.state.Feces = 0
	if err := world.AddRefillStation(t.Context(), RefillStation{ID: "refill", Position: Vector{X: 28}}); err != nil {
		t.Fatal(err)
	}

	fecesTick(t, world, FecesCommand{Station: "refill", Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}}}}})
	fecesTicks(t, world, 178)

	if world.state.Feces != 0 {
		t.Fatal("refill completed before 180 ticks")
	}
	fecesTicks(t, world, 1)
	if world.state.Feces != 5 {
		t.Fatal("refill did not restore five portions")
	}
}

func TestMechanicsProjectileDistraction(t *testing.T) {
	world := combatWorld(t)
	addCombatEnemy(t, world, "guard", MeleeEnemy, 50)
	target := targetFixture(FecesMachinery)
	target.Collider.Bounds.X = 500

	impact := fecesShot(t, world, target)

	if impact.Kind != "enemy" || impact.Damage != 8 || world.combat.enemies[0].Health != 52 {
		t.Fatalf("enemy projectile hit: %+v", impact)
	}
	timer := world.feces.distracted["guard"]
	for _, test := range []struct {
		elapsed    uint64
		distracted bool
		immune     bool
	}{
		{elapsed: 143, distracted: true},
		{elapsed: 144, immune: true},
		{elapsed: 383, immune: true},
		{elapsed: 384},
	} {
		world.state.Tick = impact.Tick + test.elapsed

		distracted, immune := world.Distraction("guard")

		if distracted != test.distracted || immune != test.immune {
			t.Fatalf("elapsed %d: distracted %v immune %v", test.elapsed, distracted, immune)
		}
		if test.immune {
			world.fecesImpact(Projectile{ID: "repeat"}, Impact{Collider: Collider{ID: "combat-enemy:guard", Kind: ProjectileTarget}}, Vector{})
			if world.feces.distracted["guard"] != timer {
				t.Fatal("immune hit renewed distraction")
			}
		}
	}

	world.fecesImpact(Projectile{ID: "after-immunity"}, Impact{Collider: Collider{ID: "combat-enemy:guard", Kind: ProjectileTarget}}, Vector{})

	if world.feces.distracted["guard"].Until != impact.Tick+384+144 {
		t.Fatal("distraction remained immune after its 240-tick interval")
	}
}

func TestMechanicsProjectileImpactKinds(t *testing.T) {
	for _, test := range []struct {
		name    string
		kind    FecesTargetKind
		exposed bool
		want    string
		damage  int
	}{
		{name: "receiver", kind: FecesReceptor, want: "receptor"},
		{name: "machinery", kind: FecesMachinery, want: "blocked"},
		{name: "source", kind: FecesSource, want: "source"},
		{name: "protected boss", kind: FecesBoss, want: "boss_protected"},
		{name: "exposed boss", kind: FecesBoss, exposed: true, want: "boss_exposed", damage: 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			target := targetFixture(test.kind)
			target.Exposed, target.Recovery = test.exposed, "recovery"

			impact := fecesShot(t, world, target)

			if impact.Kind != test.want || impact.Damage != test.damage || world.state.Feces != 4 {
				t.Fatalf("impact %+v; portions %d", impact, world.state.Feces)
			}
		})
	}
	world := combatWorld(t)

	world.fecesImpact(Projectile{ID: "floor-shot"}, Impact{Collider: floorCollider(), Normal: Vector{Y: 1}}, Vector{})

	if world.feces.impacts[0].Kind != "floor" || len(world.feces.smears) != 1 {
		t.Fatal("floor impact did not produce a non-damaging smear")
	}
}

func TestMechanicsThrownLimbSpeedDamageAndLifetime(t *testing.T) {
	for _, test := range []struct {
		socket SocketID
		speed  float64
		damage int
	}{
		{socket: SocketLeftArm, speed: 650, damage: 25},
		{socket: SocketRightArm, speed: 650, damage: 25},
		{socket: SocketLeftLeg, speed: 600, damage: 35},
		{socket: SocketRightLeg, speed: 600, damage: 35},
	} {
		t.Run(string(test.socket), func(t *testing.T) {
			world := combatWorld(t)
			world.initLimbs()
			world.motion.limbs &^= socketMask(test.socket)
			world.limbs.objects = []LimbObject{{ID: "thrown", Socket: test.socket, Generation: 1, Carried: true}}
			world.limbs.carried, world.limbs.payload, world.limbs.inTick = "thrown", true, true
			world.limbs.throw = limbThrow{object: "thrown", attack: 1}
			world.combat.releases = []AttackRelease{{AttackID: 1}}

			released := world.releaseLimbProjectile(t.Context(), PlayerAttack{ID: 1, Facing: 1})

			if !released || world.limbs.objects[0].Velocity.X != test.speed {
				t.Fatalf("limb launch: %+v", world.limbs.objects)
			}
			addCombatEnemy(t, world, "guard", MeleeEnemy, 16)

			if err := world.advanceLimbProjectiles(t.Context()); err != nil {
				t.Fatal(err)
			}
			world.resolveEnemyHits(t.Context())

			if world.combat.enemies[0].Health != 60-test.damage {
				t.Fatalf("limb damage: %d", world.combat.enemies[0].Health)
			}
			world.combat.enemies = nil
			world.limbs.objects[0].Position = Vector{Y: 10000}
			world.limbs.objects[0].Velocity = Vector{X: test.speed}
			world.state.Tick = 239

			if err := world.advanceLimbProjectiles(t.Context()); err != nil {
				t.Fatal(err)
			}

			if !world.limbs.objects[0].Airborne {
				t.Fatal("limb settled before its flight limit")
			}
			world.state.Tick = 240
			if err := world.advanceLimbProjectiles(t.Context()); err != nil {
				t.Fatal(err)
			}
			if world.limbs.objects[0].Airborne || world.limbs.objects[0].Damaging || world.limbs.objects[0].Velocity != (Vector{}) {
				t.Fatal("limb exceeded 240 flight ticks")
			}
		})
	}
}

func TestMechanicsLimbThrowRequiresArm(t *testing.T) {
	world := combatWorld(t)
	world.initLimbs()
	world.motion.limbs = LeftLeg | RightLeg
	world.limbs.objects = []LimbObject{{ID: "carried", Socket: SocketLeftArm, Generation: 1, Carried: true}}
	world.limbs.carried = "carried"

	world.startLimbThrow(t.Context(), PlayerCommand{})

	if world.limbs.invalid != "cannot_throw_limb" || world.combat.attack.ID != 0 || world.limbs.carried != "carried" || world.state.Feces != 5 {
		t.Fatal("no-arm limb throw started or consumed its payload")
	}
}

func TestMechanicsInteractionRangeAndHold(t *testing.T) {
	world := combatWorld(t)
	target := InteractionTarget{ID: "terminal", Kind: InteractionService, Bounds: Rect{X: 76, Width: 8, Height: 32}}
	if err := world.AddInteractionTarget(t.Context(), target); err != nil {
		t.Fatal(err)
	}

	selected, found := world.selectedInteraction(1)

	if !found || selected.HoldTicks != 36 {
		t.Fatalf("interaction at 48 units: %+v, found %v", selected, found)
	}
	world.objects.interactions[0].Bounds.X += 0.001
	if _, found = world.selectedInteraction(1); found {
		t.Fatal("interaction beyond 48 units available")
	}
	world.objects.interactions[0].Bounds.X = 76
	for tick := 1; tick <= 36; tick++ {
		command := ObjectCommand{Feces: FecesCommand{Limb: LimbCommand{Combat: CombatCommand{Visible: Rect{X: -500, Y: -20, Width: 100, Height: 100}}}}}
		if tick == 1 {
			command.Feces.Limb.Combat.Player.Edges = []PlayerEdge{press(settings.Interact)}
		}

		if err := world.StepObjects(t.Context(), command); err != nil {
			t.Fatal(err)
		}

		if tick < 36 && len(world.objects.events) != 0 {
			t.Fatal("interaction completed before 36 ticks")
		}
	}
	if len(world.objects.events) != 1 || world.objects.events[0].Kind != "completed" {
		t.Fatal("interaction did not complete at 36 ticks")
	}
	for _, test := range []struct {
		duration time.Duration
		want     int64
	}{
		{duration: 350 * time.Millisecond, want: 42},
		{duration: 400 * time.Millisecond, want: 48},
		{duration: 1500 * time.Millisecond, want: 180},
	} {
		got, err := DurationTicks(test.duration)
		if err != nil {
			t.Fatal(err)
		}
		if got != test.want {
			t.Fatalf("duration %v: %d ticks", test.duration, got)
		}
	}
}
