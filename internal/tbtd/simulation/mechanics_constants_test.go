// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"math"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestRetainedFixedIntegration(t *testing.T) {
	first := combatWorld(t)
	second := combatWorld(t)
	first.state.Player.Velocity.X = 320
	second.state.Player.Velocity.X = 320

	for tick := 0; tick < 120; tick++ {
		movementStep(t, first, PlayerCommand{Move: 1})
		movementStep(t, second, PlayerCommand{Move: 1})
	}

	if first.state.Tick != 120 || first.state.Player != second.state.Player || first.state.Tick != second.state.Tick {
		t.Fatal("fixed integration is not deterministic")
	}
	if math.Abs(first.state.Player.Bounds.X-320) > 1e-9 || TickSeconds != 1.0/120 {
		t.Fatalf("one second at 320 units/s: %+v", first.state.Player)
	}
}

func TestRetainedLegCapabilities(t *testing.T) {
	for _, test := range []struct {
		name  string
		limbs LimbMask
		run   float64
		jump  float64
		evade float64
	}{
		{name: "two legs", limbs: AllLimbs, run: 320, jump: 760, evade: 650},
		{name: "left leg", limbs: LeftArm | RightArm | LeftLeg, run: 230, jump: 620, evade: 440},
		{name: "right leg", limbs: LeftArm | RightArm | RightLeg, run: 230, jump: 620, evade: 440},
		{name: "no legs", limbs: LeftArm | RightArm, run: 120},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			if err := world.SetPlayerLimbs(t.Context(), test.limbs); err != nil {
				t.Fatal(err)
			}

			for tick := 0; tick < 30; tick++ {
				movementStep(t, world, PlayerCommand{Move: 1})
			}

			if world.state.Player.Velocity.X != test.run {
				t.Fatalf("run velocity %v, want %v", world.state.Player.Velocity.X, test.run)
			}
			movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})
			if test.jump == 0 {
				if world.state.Player.Velocity.Y != 0 {
					t.Fatal("jump available without legs")
				}
			} else if math.Abs(world.state.Player.Velocity.Y-(test.jump-2200.0/120)) > 1e-9 {
				t.Fatalf("jump launch: %v", world.state.Player.Velocity.Y)
			}
			movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})
			if (world.motion.action == EvadeAction) != (test.evade != 0) || (test.evade != 0 && world.state.Player.Velocity.X != test.evade) {
				t.Fatalf("evade availability/speed: %+v", world.PlayerStatus())
			}
		})
	}
}

func TestRetainedGravityAndRelease(t *testing.T) {
	world := movementWorld(t)
	world.state.Player.Bounds.Y = 5000

	movementStep(t, world, PlayerCommand{})

	if math.Abs(world.state.Player.Velocity.Y+2200.0/120) > 1e-9 {
		t.Fatal("gravity must be 2200")
	}
	for tick := 1; tick < 120; tick++ {
		movementStep(t, world, PlayerCommand{})
	}
	if world.state.Player.Velocity.Y != -1000 {
		t.Fatal("fall cap must be 1000")
	}
	jump := combatWorld(t)
	movementStep(t, jump, PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}})
	movementStep(t, jump, PlayerCommand{Edges: []PlayerEdge{release(settings.Jump)}})
	if math.Abs(jump.state.Player.Velocity.Y-(280-2200.0/120)) > 1e-9 {
		t.Fatal("early release must cap at 280 before gravity")
	}
}

func TestRetainedJumpWindows(t *testing.T) {
	for _, test := range []struct {
		name     string
		buffered bool
		age      uint64
		launch   bool
	}{
		{name: "buffer last tick", buffered: true, age: 14, launch: true},
		{name: "buffer expired", buffered: true, age: 15},
		{name: "coyote last tick", age: 12, launch: true},
		{name: "coyote expired", age: 13},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			command := PlayerCommand{Edges: []PlayerEdge{press(settings.Jump)}}
			if test.buffered {
				world.state.Player.Support = ""
				world.state.Player.Bounds.Y = 1000
				movementStep(t, world, command)
				world.motion.hasGround = true
				world.motion.lastGround = test.age
				command = PlayerCommand{}
			} else {
				movementStep(t, world, PlayerCommand{})
			}
			world.state.Player.Support = ""
			world.state.Player.Bounds.Y = 1000
			world.state.Tick = test.age

			movementStep(t, world, command)

			if (world.state.Player.Velocity.Y > 0) != test.launch {
				t.Fatalf("jump at age %d: %v", test.age, world.state.Player.Velocity.Y)
			}
		})
	}
}

func TestRetainedDropAndEvadeWindows(t *testing.T) {
	world := movementWorld(t, Collider{ID: "ledge", Kind: OneWay, Bounds: Rect{X: -50, Y: 96, Width: 100, Height: 4}})
	world.state.Player.Bounds.Y = 100
	world.state.Player.Support = "ledge"

	movementStep(t, world, PlayerCommand{Down: true, Edges: []PlayerEdge{press(settings.Jump)}})

	for tick := 1; tick <= 22; tick++ {
		if world.state.Player.DropThrough != "ledge" {
			t.Fatalf("drop expired on tick %d", tick)
		}
		movementStep(t, world, PlayerCommand{})
	}
	if world.state.Player.DropThrough != "" {
		t.Fatal("drop did not expire after 22 ticks")
	}
	world = combatWorld(t)
	movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Evade)}})
	for tick := 0; tick < 22; tick++ {
		if world.motion.action != EvadeAction || world.PlayerStatus().OrdinaryImmune != (tick < 15) {
			t.Fatalf("evade/immunity at offset %d", tick)
		}
		movementStep(t, world, PlayerCommand{})
	}
	if world.motion.action == EvadeAction {
		t.Fatal("evade lasted more than 22 ticks")
	}
	for world.state.Tick < 77 {
		movementStep(t, world, PlayerCommand{})
	}
	movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Evade), press(settings.Evade)}})
	if world.motion.action == EvadeAction {
		t.Fatal("evade cooldown ended before 78 ticks")
	}
	movementStep(t, world, PlayerCommand{Edges: []PlayerEdge{release(settings.Evade), press(settings.Evade)}})
	if world.motion.action != EvadeAction {
		t.Fatal("evade unavailable at 78 ticks")
	}
}

func TestRetainedLimbChannelBoundaries(t *testing.T) {
	for _, test := range []struct {
		name     string
		health   int
		grounded bool
		removed  bool
	}{
		{name: "grounded", health: 100, grounded: true, removed: true},
		{name: "minimum health", health: 9, grounded: true, removed: true},
		{name: "eight health", health: 8, grounded: true},
		{name: "airborne", health: 100},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			world.state.Health = test.health
			if !test.grounded {
				world.state.Player.Support = ""
				world.state.Player.Bounds.Y = 500
			}

			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(settings.RemoveLimb)}}}})
			limbTicks(t, world, 40)

			if world.motion.limbs != AllLimbs || world.state.Health != test.health {
				t.Fatal("removal before 350 ms (42 ticks)")
			}
			limbTicks(t, world, 1)
			if (world.motion.limbs&LeftArm == 0) != test.removed {
				t.Fatal("removal boundary/eligibility")
			}
			cost := 0
			if test.removed {
				cost = 8
			}
			if world.state.Health != test.health-cost {
				t.Fatal("removal health cost")
			}
		})
	}
	for _, test := range []struct {
		name   string
		action settings.Action
		ticks  int
	}{
		{name: "replacement", action: settings.Interact, ticks: 48},
		{name: "regeneration", action: settings.Regenerate, ticks: 180},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			removeSocket(t, world, settings.SelectLeftArm)

			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(test.action)}}}})
			limbTicks(t, world, test.ticks-2)

			if world.motion.limbs == AllLimbs {
				t.Fatal("channel completed early")
			}
			limbTicks(t, world, 1)
			if world.motion.limbs != AllLimbs || len(world.limbs.objects) != 0 || world.state.Health != 92 {
				t.Fatal("channel did not complete at its boundary")
			}
		})
	}
}

func TestRetainedHealthAndMedicalPickup(t *testing.T) {
	owner, manifest, bays := campaignFixture(t)

	world, err := NewWorld(t.Context(), owner, manifest, campaign.Snapshot{}, bays, nil)
	if err != nil {
		t.Fatal(err)
	}

	if world.state.Health != 100 || world.state.Feces != 5 {
		t.Fatal("initial health/resource capacity must be 100/5")
	}
	for _, test := range []struct {
		health int
		want   int
	}{
		{health: 50, want: 75},
		{health: 90, want: 100},
	} {
		world := combatWorld(t)
		world.state.Health = test.health
		if err := world.AddMedicalPickup(t.Context(), MedicalPickup{ID: "medical", Bounds: world.state.Player.Bounds}); err != nil {
			t.Fatal(err)
		}

		combatStep(t, world, CombatCommand{})

		if world.state.Health != test.want || !world.combat.pickups[0].Collected {
			t.Fatal("medical pickup must heal 25, capped at 100")
		}
	}
}

func TestRetainedAttackIntervals(t *testing.T) {
	for _, test := range []struct {
		name     string
		limbs    LimbMask
		action   settings.Action
		damage   int
		reach    float64
		windup   int
		active   int
		recovery int
	}{
		{name: "two arms", limbs: AllLimbs, action: settings.Melee, damage: 22, reach: 48, windup: 15, active: 10, recovery: 30},
		{name: "left arm", limbs: LeftArm | LeftLeg | RightLeg, action: settings.Melee, damage: 16, reach: 48, windup: 15, active: 10, recovery: 30},
		{name: "right arm", limbs: RightArm | LeftLeg | RightLeg, action: settings.Melee, damage: 16, reach: 48, windup: 15, active: 10, recovery: 30},
		{name: "no arms", limbs: LeftLeg | RightLeg, action: settings.Melee, damage: 10, reach: 32, windup: 15, active: 10, recovery: 36},
		{name: "throw", limbs: AllLimbs, action: settings.Throw, windup: 12, active: 6, recovery: 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			if err := world.SetPlayerLimbs(t.Context(), test.limbs); err != nil {
				t.Fatal(err)
			}

			combatStep(t, world, CombatCommand{Player: PlayerCommand{Edges: []PlayerEdge{press(test.action)}}})

			if world.combat.attack.Damage != test.damage || world.combat.attack.Reach != test.reach {
				t.Fatal("arm-dependent melee damage/reach")
			}
			for elapsed := 1; elapsed <= test.windup+test.active+test.recovery; elapsed++ {
				attack := world.combat.attack
				switch {
				case elapsed < test.windup:
					if attack.Phase != PhaseWindup {
						t.Fatalf("windup ended at %d", elapsed)
					}
				case elapsed < test.windup+test.active:
					if attack.Phase != PhaseActive {
						t.Fatalf("active interval at %d", elapsed)
					}
				case elapsed < test.windup+test.active+test.recovery:
					if attack.Phase != PhaseRecovery {
						t.Fatalf("recovery interval at %d", elapsed)
					}
				default:
					if attack.ID != 0 {
						t.Fatal("attack outlasted recovery")
					}
				}
				if elapsed < test.windup+test.active+test.recovery {
					combatStep(t, world, CombatCommand{})
				}
			}
		})
	}
}

func TestRetainedProjectileFlightAndAvailability(t *testing.T) {
	for _, test := range []struct {
		name    string
		limbs   LimbMask
		allowed bool
	}{
		{name: "two arms", limbs: AllLimbs, allowed: true},
		{name: "one arm", limbs: LeftArm | LeftLeg | RightLeg, allowed: true},
		{name: "no arms", limbs: LeftLeg | RightLeg},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			if err := world.SetPlayerLimbs(t.Context(), test.limbs); err != nil {
				t.Fatal(err)
			}

			fecesTick(t, world, FecesCommand{Limb: LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}}}}})
			fecesTicks(t, world, 11)

			if !test.allowed {
				if world.state.Feces != 5 || len(world.combat.projectiles) != 0 {
					t.Fatal("throw without arms")
				}
				return
			}
			if world.state.Feces != 4 || len(world.combat.projectiles) != 1 {
				t.Fatal("throw must consume one of five portions")
			}
			shot := world.combat.projectiles[0]
			if shot.Velocity.X != 600 || math.Abs(shot.Velocity.Y+1400.0/120) > 1e-9 || math.Abs(shot.Position.X-19) > 1e-9 {
				t.Fatalf("projectile integration: %+v", shot)
			}
		})
	}
}

func TestRetainedRefillAndInteraction(t *testing.T) {
	world := combatWorld(t)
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
		t.Fatal("refill capacity/timing")
	}
	for _, test := range []struct {
		name  string
		x     float64
		found bool
	}{
		{name: "at range", x: 76, found: true},
		{name: "outside range", x: 76.01},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			addTarget(t, world, InteractionTarget{ID: "terminal", Kind: InteractionService, Bounds: Rect{X: test.x, Width: 4, Height: 4}})

			objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})

			if world.InteractionView(t.Context()).Found != test.found {
				t.Fatal("interaction range must be 48")
			}
			for tick := 1; tick < 35; tick++ {
				objectTick(t, world, PlayerCommand{})
			}
			if len(world.objects.events) != 0 {
				t.Fatal("interaction completed before 36 ticks")
			}
			objectTick(t, world, PlayerCommand{})
			completed := false
			for _, event := range world.objects.events {
				completed = completed || event.Kind == "completed"
			}
			if completed != test.found {
				t.Fatal("interaction completion at 36 ticks")
			}
		})
	}
}

func TestRetainedProjectileImpacts(t *testing.T) {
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

			if impact.Kind != test.want || impact.Damage != test.damage {
				t.Fatalf("impact: %+v", impact)
			}
		})
	}
	world := combatWorld(t)
	world.combat.projectiles = []Projectile{{ID: "shot", PlayerOwned: true, Position: Vector{X: 100, Y: 1}, Velocity: Vector{Y: -600}}}

	fecesTick(t, world, FecesCommand{})

	if len(world.feces.impacts) != 1 || world.feces.impacts[0].Kind != "floor" {
		t.Fatal("floor impact not classified")
	}
}

func TestRetainedDistraction(t *testing.T) {
	world := combatWorld(t)
	addCombatEnemy(t, world, "guard", MeleeEnemy, 50)
	world.combat.projectiles = []Projectile{{ID: "shot", PlayerOwned: true, Position: Vector{X: 49, Y: 29}, Velocity: Vector{X: 600}}}

	fecesTick(t, world, FecesCommand{})

	if world.combat.enemies[0].Health != 52 {
		t.Fatal("projectile damage must be eight")
	}
	hit := world.state.Tick
	for _, test := range []struct {
		offset     uint64
		distracted bool
		immune     bool
	}{
		{offset: 143, distracted: true},
		{offset: 144, immune: true},
		{offset: 383, immune: true},
		{offset: 384},
	} {
		world.state.Tick = hit + test.offset

		distracted, immune := world.Distraction("guard")

		if distracted != test.distracted || immune != test.immune {
			t.Fatalf("distraction at %d: %v/%v", test.offset, distracted, immune)
		}
	}
}

func TestRetainedThrownLimbs(t *testing.T) {
	for _, test := range []struct {
		name   string
		socket SocketID
		speed  float64
		damage int
	}{
		{name: "arm", socket: SocketLeftArm, speed: 650, damage: 25},
		{name: "leg", socket: SocketLeftLeg, speed: 600, damage: 35},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := combatWorld(t)
			if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^socketMask(test.socket)); err != nil {
				t.Fatal(err)
			}
			world.initLimbs()
			world.limbs.objects = []LimbObject{{ID: "limb", Socket: test.socket, Generation: 1, Carried: true}}
			world.limbs.carried, world.limbs.payload = "limb", true

			limbStep(t, world, LimbCommand{Combat: CombatCommand{Player: PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}}}})
			limbTicks(t, world, 11)

			if !world.limbs.objects[0].Airborne || world.limbs.objects[0].Velocity.X != test.speed {
				t.Fatal("thrown limb speed/release")
			}
			addCombatEnemy(t, world, "guard", MeleeEnemy, world.limbs.objects[0].Position.X+1)
			limbTicks(t, world, 1)
			if world.combat.enemies[0].Health != 60-test.damage {
				t.Fatalf("thrown limb damage: %d", world.combat.enemies[0].Health)
			}
			flight := movementWorld(t)
			flight.initLimbs()
			flight.limbs.objects = []LimbObject{{ID: "limb", Socket: test.socket, Generation: 1, Airborne: true, Damaging: true, Position: Vector{Y: 10000}, Velocity: Vector{X: test.speed}}}
			flight.state.Tick = 239
			if err := flight.advanceLimbProjectiles(t.Context()); err != nil {
				t.Fatal(err)
			}
			if !flight.limbs.objects[0].Airborne {
				t.Fatal("flight ended before 240 ticks")
			}
			flight.state.Tick = 240
			if err := flight.advanceLimbProjectiles(t.Context()); err != nil {
				t.Fatal(err)
			}
			if object := flight.limbs.objects[0]; object.Airborne || object.Damaging || object.Velocity != (Vector{}) {
				t.Fatal("flight outlasted 240 ticks")
			}
		})
	}
}
