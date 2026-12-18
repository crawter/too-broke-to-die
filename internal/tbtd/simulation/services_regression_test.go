// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestAttemptTransitionsRetireOldFlights(t *testing.T) {
	for _, id := range []content.LocationID{content.LevelBrassStairs, content.LevelTallyLoft} {
		for _, action := range []campaign.AttemptAction{campaign.AttemptReset, campaign.AttemptAbandon} {
			t.Run(string(id)+"/"+string(action), func(t *testing.T) {
				world, _ := levelWorldFixture(t, id, true, nil)
				levelHold(t, world, world.service.roles[content.RoleTerminal])
				world.initLimbs()
				if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^LeftLeg); err != nil {
					t.Fatal(err)
				}
				world.state.Health, world.state.Feces = 41, 2
				world.limbs.objects = []LimbObject{{ID: "retired-flight", Socket: SocketLeftLeg, Generation: world.limbs.generation, Airborne: true, Damaging: true, Position: Vector{X: 500, Y: 120}, Velocity: Vector{X: 600}, FlightTick: world.state.Tick}}
				world.combat.projectiles = []Projectile{{ID: "spent", Attacker: "player", Attack: "flight", Position: Vector{X: 500, Y: 120}, Velocity: Vector{X: 600}, PlayerOwned: true}}
				if _, err := world.RequestLevelService(t.Context(), action, world.service.attempt.Deed); err != nil {
					t.Fatal(err)
				}
				proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
				if err != nil {
					t.Fatal(err)
				}
				before := world.LimbView(t.Context())
				failed := serviceAck(proposal)
				failed.Succeeded = false
				if err = world.AcknowledgeLevelService(t.Context(), failed); err == nil || !reflect.DeepEqual(before, world.LimbView(t.Context())) || len(world.combat.projectiles) != 1 {
					t.Fatal("unsuccessful save retired live flights")
				}
				player := world.state.Player

				err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal))
				if err != nil {
					t.Fatal(err)
				}

				view := world.LimbView(t.Context())
				if world.state.Player != player || world.state.Health != 41 || world.state.Feces != 2 || len(world.combat.projectiles) != 0 || view.Attached&LeftLeg != 0 || len(view.Objects) != 1 || view.Objects[0].ID != "retired-flight" || view.Objects[0].Airborne || view.Objects[0].Damaging {
					t.Fatal("saved transition lost a resource or retained a live attack")
				}
				if action == campaign.AttemptAbandon {
					levelAttempt(t, world, campaign.AttemptAccept)
				}
				levelTick(t, world, PlayerCommand{})
				service := world.ServiceView(t.Context())
				if service.Status != ServiceActive || service.PaddleLatched || service.CameraInterrupted || service.CameraFouled || service.FuseTripped {
					t.Fatalf("flight supplied proof to another attempt: %+v", service)
				}
			})
		}
	}
}

func TestResetPreservesCarriedLimbAndSpentAmmunition(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	levelHold(t, world, "stairs-terminal")
	world.initLimbs()
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^(LeftArm|LeftLeg)); err != nil {
		t.Fatal(err)
	}
	world.state.Health, world.state.Feces = 47, 1
	world.limbs.objects = []LimbObject{
		{ID: "retired-flight", Socket: SocketLeftLeg, Generation: world.limbs.generation, Position: Vector{X: 500, Y: 120}, Airborne: true, Damaging: true},
		{ID: "carried", Socket: SocketLeftArm, Generation: world.limbs.generation, Carried: true},
	}
	world.limbs.carried, world.limbs.payload = "carried", true
	if _, err := world.RequestLevelService(t.Context(), campaign.AttemptReset, world.service.attempt.Deed); err != nil {
		t.Fatal(err)
	}
	proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
	if err != nil {
		t.Fatal(err)
	}

	err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal))
	if err != nil {
		t.Fatal(err)
	}

	view := world.LimbView(t.Context())
	if view.Carried != "carried" || !view.LimbPayload || len(view.Objects) != 2 || !view.Objects[1].Carried || view.Objects[0].Airborne || world.state.Feces != 1 || world.state.Health != 47 {
		t.Fatalf("reset lost a carried resource or refunded ammunition: %+v", view)
	}
}

func catwalkWorld(t *testing.T, colliders []content.BayCollider) *World {
	t.Helper()
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, true, func(set *content.LevelSet) {
		level := &set.Levels[0].Level
		level.Sections[0].Geometry.OneWay = []content.Rect{{X: 0, Y: 76, Width: 900, Height: 4}}
		level.Sections[0].Geometry.Colliders = colliders
		for i := range level.Objects {
			if level.Objects[i].Role == content.RoleTrolley {
				level.Objects[i].Position = content.GeometryPoint{X: 132}
				level.Objects[i].Bounds = content.Rect{X: 100, Width: 64, Height: 40}
			}
		}
	})
	levelPosition(t, world, 72, 80)
	return world
}

func TestCatwalkTrolleyRoutingUsesServiceBoundary(t *testing.T) {
	for _, test := range []struct {
		name   string
		player PlayerCommand
		hits   []DamageHit
	}{
		{name: "jump", player: PlayerCommand{Move: 1, Edges: []PlayerEdge{press(settings.Jump)}}},
		{name: "damage", player: PlayerCommand{Move: 1}, hits: []DamageHit{{Attacker: "hazard", Attack: "one", Kind: OrdinaryDamage, Amount: 15, Direction: 1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := catwalkWorld(t, nil)
			command := levelCommand(test.player)
			command.Objects.Feces.Limb.Combat.Hits = test.hits

			err := world.StepLevel(t.Context(), command)
			if err != nil {
				t.Fatal(err)
			}

			if world.Objects(t.Context())[0].Bounds.X != 100 {
				t.Fatal("interrupted catwalk push moved the load")
			}
		})
	}
	for _, test := range []struct {
		name      string
		colliders []content.BayCollider
		minimumX  float64
		maximumX  float64
	}{
		{name: "open-route", minimumX: 180, maximumX: 200 + Tolerance},
		{name: "solid-wall", colliders: []content.BayCollider{{ID: "quay-load-barrier", Kind: "solid", Bounds: content.Rect{X: 200, Width: 20, Height: 64}}}, minimumX: 136 - Tolerance, maximumX: 136 + Tolerance},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := catwalkWorld(t, test.colliders)

			for range 120 {
				before := world.Objects(t.Context())[0].Bounds.X
				levelTick(t, world, PlayerCommand{Move: 1})
				if world.Objects(t.Context())[0].Bounds.X-before > 100*TickSeconds+Tolerance {
					t.Fatal("load exceeded the push-speed limit")
				}
			}

			if x := world.Objects(t.Context())[0].Bounds.X; x < test.minimumX || x > test.maximumX {
				t.Fatalf("load stopped at %v, want [%v, %v]", x, test.minimumX, test.maximumX)
			}
		})
	}
}

func TestPassageFollowingRespectsLevelSolids(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelPierNine, true, func(set *content.LevelSet) {
		set.Levels[3].Level.Sections[0].Geometry.Solids = []content.Rect{{X: 300, Width: 20, Height: 100}}
	})
	levelProof(t, world, content.RolePlate, true)
	levelTick(t, world, PlayerCommand{})
	levelHold(t, world, "pier-latch")
	levelHold(t, world, "pier-adult")
	if !world.service.following || !world.rescueGateLatched() || len(world.combat.civilians) != 1 {
		t.Fatal("Passage did not start following through its latched gate")
	}
	levelPosition(t, world, 1000, 0)

	levelTicks(t, world, 240)

	adult := world.combat.civilians[0]
	if adult.ID != "pier-adult" || adult.Bounds.X < 280-Tolerance || adult.Bounds.X > 280+Tolerance {
		t.Fatalf("Passage actor did not stop at solid terrain: %+v", adult)
	}
	if !world.service.following || world.service.refuge || world.ServiceView(t.Context()).Status != ServiceActive {
		t.Fatal("blocked Passage completed or ended its attempt")
	}
}
