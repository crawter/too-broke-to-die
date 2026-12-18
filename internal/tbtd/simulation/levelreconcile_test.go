// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestProtectedLimbLeavesNearbyControlSelectable(t *testing.T) {
	for _, kind := range []ObjectKind{ObjectPlate, ObjectPaddle} {
		t.Run(string(kind), func(t *testing.T) {
			world := evidenceWorld(t, kind)
			heldEvidence(t, world)
			proof := world.LimbView(t.Context()).Objects[0]
			world.state.Player.Bounds.X = proof.Position.X - PlayerWidth/2
			addTarget(t, world, InteractionTarget{ID: "nearby-control", Kind: InteractionService, Bounds: Rect{X: proof.Position.X + PlayerWidth + 20, Width: 4, Height: 32}})
			before := world.LimbView(t.Context())
			holders := world.Objects(t.Context())

			prompt := world.InteractionView(t.Context())
			objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
			for range 35 {
				objectTick(t, world, PlayerCommand{})
			}

			if !prompt.Found || prompt.Target.ID != "nearby-control" || prompt.Target.Reason != "" {
				t.Fatalf("protected proof masked the eligible control: %+v", prompt)
			}
			if !slices.ContainsFunc(world.InteractionView(t.Context()).Events, func(event InteractionEvent) bool {
				return event.Kind == "completed" && event.Target == "nearby-control"
			}) {
				t.Fatal("nearby control could not complete its hold")
			}
			after := world.LimbView(t.Context())
			if after.Invalid != RegenEvidenceUnsaved || !world.limbEvidenceProtected(proof.ID) || !reflect.DeepEqual(before.Objects, after.Objects) || !reflect.DeepEqual(holders, world.Objects(t.Context())) {
				t.Fatalf("control selection released or changed unsaved proof: %+v", after)
			}
		})
	}
}

func TestRestraintWithEnclosedLimbKeepsCollisionAndSafeRetrieval(t *testing.T) {
	world := authoredBossFixture(t, content.BossRook, func(set *content.LevelSet) {
		for i := range set.Levels {
			for j := range set.Levels[i].Level.Sections {
				section := &set.Levels[i].Level.Sections[j]
				if section.ID == "gate-arena" {
					section.Recovery = []content.RecoveryPoint{{Anchor: "gate-arena-start", Bounds: content.Rect{X: 0, Width: 150, Height: 120}, Methods: []content.RecoveryMethod{content.RecoveryRetrieve}}}
				}
			}
		}
	})
	authoredStage(t, world, 2, 0, BossRecovery)
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^LeftLeg); err != nil {
		t.Fatal(err)
	}
	world.initLimbs()
	world.limbs.objects = []LimbObject{{ID: "enclosed-leg", Socket: SocketLeftLeg, Generation: 1, Position: Vector{X: 800, Y: Tolerance}}}
	levelPosition(t, world, 740, 0)

	for range 30 {
		levelTick(t, world, PlayerCommand{Move: 1})
	}

	view := world.Boss(t.Context())
	if view.Barrier != content.BossRestraintBarrier || !view.Protected || view.Relays[0].Health != 20 || world.state.Player.Bounds.X+PlayerWidth > 780+Tolerance {
		t.Fatalf("enclosed limb disabled the live restraint: %+v player %+v", view, world.state.Player)
	}
	if len(world.LimbView(t.Context()).Objects) != 1 {
		t.Fatal("restraint destroyed the recoverable limb")
	}
	levelPosition(t, world, 26, 0)

	err := world.RecoverLooseLimbs(t.Context(), "gate-arena-start")
	if err != nil {
		t.Fatal(err)
	}

	limb := world.LimbView(t.Context()).Objects[0]
	if limb.Position.X != 40 || limb.Airborne || world.Boss(t.Context()).Barrier == "" {
		t.Fatal("safe retrieval bypassed the restraint or failed to retrieve the limb")
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	levelTicks(t, world, 47)
	if world.LimbView(t.Context()).Attached != AllLimbs || world.Boss(t.Context()).Relays[0].Health != 20 {
		t.Fatal("retrieved limb could not be fitted without disabling the relay")
	}
}

func warningContains(areas []Rect, point Vector) bool {
	return slices.ContainsFunc(areas, func(area Rect) bool {
		return point.X >= area.X-Tolerance && point.X <= area.X+area.Width+Tolerance && point.Y >= area.Y-Tolerance && point.Y <= area.Y+area.Height+Tolerance
	})
}

func TestBossWarningCoversPhysicalFlightAndImpact(t *testing.T) {
	for _, test := range []struct {
		name string
		id   content.EncounterID
	}{
		{name: "ballistic weight", id: content.BossRook},
		{name: "ranged restraint", id: content.BossInterlock},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := authoredBossFixture(t, test.id, nil)
			levelPosition(t, world, 380, 0)
			authoredStage(t, world, 1, 0, BossTelegraph)
			warning := world.Boss(t.Context())
			if warning.Stage != BossTelegraph || warning.StateKey != content.StateTelegraph || len(warning.Relays) != 1 || warning.Relays[0].Health != 20 || !warning.Protected {
				t.Fatalf("encounter view omitted telegraph or relay state: %+v", warning)
			}
			target := world.boss.markers[0]
			world.boss.locked, world.boss.stage = []Vector{target}, BossActive
			world.boss.markers = nil
			world.boss.releaseAuthoredShot()
			shot := world.boss.shots[0]
			origin, velocity := shot.projectile.Position, shot.projectile.Velocity
			body := world.state.Player.Bounds
			var impact bool
			maximumY := origin.Y

			for tick := 0; tick < 240 && len(world.boss.shots) != 0; tick++ {
				projectile := world.boss.shots[0].projectile
				seconds := float64(tick) * TickSeconds
				expected := Vector{X: origin.X + velocity.X*seconds, Y: origin.Y + velocity.Y*seconds - shot.gravity*seconds*seconds/2}
				if math.Abs(projectile.Position.X-expected.X) > Tolerance || math.Abs(projectile.Position.Y-expected.Y) > Tolerance {
					t.Fatal("flight changed the inherited ballistic trajectory")
				}
				if !warningContains(warning.Danger, projectile.Position) || !warningContains(world.Boss(t.Context()).Danger, projectile.Position) {
					t.Fatalf("published warning missed physical flight: %+v danger %+v", projectile, warning.Danger)
				}
				maximumY = max(maximumY, projectile.Position.Y)
				hits, err := world.advanceAuthoredShots(t.Context(), body, body)
				if err != nil {
					t.Fatal(err)
				}
				impact = impact || len(hits) != 0
			}

			impactBounds, marked := world.boss.markedBounds()
			if !impact || !marked || !slices.Contains(warning.Danger, impactBounds) {
				t.Fatal("warning or projectile missed the locked impact envelope")
			}
			active := world.Boss(t.Context())
			if active.Stage != BossActive || active.StateKey != content.StateActive || len(active.Markers) != 0 || !slices.Equal(active.LockedTargets, []Vector{target}) {
				t.Fatalf("encounter view omitted locked active state: %+v", active)
			}
			if test.id == content.BossRook && maximumY <= origin.Y+20 {
				t.Fatal("test did not exercise the arc above the origin-to-target rectangle")
			}
			warning.Danger[0].X++
			if reflect.DeepEqual(warning.Danger, world.Boss(t.Context()).Danger) {
				t.Fatal("danger view aliases simulation state")
			}
		})
	}
}

func TestActiveArenaRebindAfterSectionRetreat(t *testing.T) {
	world := authoredBossFixture(t, content.BossRook, func(set *content.LevelSet) {
		for i := range set.Levels {
			level := &set.Levels[i].Level
			if level.ID == content.LevelCountingHouseGate {
				level.Links = append(level.Links,
					content.SectionLink{From: "gate-arena", To: "gate-work", Region: content.Rect{X: 0, Width: 150, Height: 120}, Anchor: "gate-start"},
					content.SectionLink{From: "gate-work", To: "gate-arena", Region: content.Rect{X: 0, Width: 150, Height: 120}, Anchor: "gate-arena-start"},
				)
			}
		}
	})
	authoredStage(t, world, 2, 1, BossActive)
	world.boss.health, world.boss.elapsed, world.boss.relays[0].Health = 31, 7, 12
	world.boss.locked = []Vector{{X: 400, Y: 30}}
	world.boss.releaseAuthoredShot()
	before := world.Boss(t.Context())

	err := world.EnterSection(t.Context(), "gate-work")
	if err != nil {
		t.Fatal(err)
	}
	err = world.EnterSection(t.Context(), "gate-arena")
	if err != nil {
		t.Fatal(err)
	}
	arena, err := NewBossArena(t.Context(), world)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(before, arena.View(t.Context()).Boss) || len(arena.View(t.Context()).Projectiles) != 1 {
		t.Fatal("retreat reset phase, health, relay damage, target lock, projectile or attack time")
	}

	err = arena.Step(t.Context(), levelCommand(PlayerCommand{}).Objects)
	if err != nil {
		t.Fatal(err)
	}

	after := world.Boss(t.Context())
	if after.Stage != BossActive || after.Elapsed != 8 || after.Health != 31 || after.Relays[0].Health != 12 {
		t.Fatalf("rebound arena did not resume its active attack: %+v", after)
	}
}

func TestBossArenaRebindPreservesEveryStage(t *testing.T) {
	for _, stage := range []BossStage{BossDormant, BossTelegraph, BossActive, BossRecovery, BossTransition, BossPending, BossDefeated} {
		t.Run(string(stage), func(t *testing.T) {
			world := authoredBossFixture(t, content.BossRook, nil)
			authoredStage(t, world, 2, 1, stage)
			world.boss.health, world.boss.elapsed, world.boss.relays[0].Health = 31, 7, 12
			world.boss.locked = []Vector{{X: 400, Y: 30}}
			if stage == BossPending || stage == BossDefeated {
				world.boss.health = 0
			}
			if stage == BossPending {
				world.boss.pending = &campaign.EncounterCandidate{Completed: true, Encounter: content.BossRook}
			}
			before := world.Boss(t.Context())

			arena, err := NewBossArena(t.Context(), world)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(before, arena.View(t.Context()).Boss) {
				t.Fatal("rebinding reset encounter progress")
			}
		})
	}
}

func TestRegrownCommittedSocketsRestoreAttached(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, false, nil)
	for _, test := range []struct {
		name string
		mask uint8
		want LimbMask
	}{
		{name: "original brass"},
		{name: "left arm", mask: 1, want: LeftArm},
		{name: "right arm", mask: 2, want: RightArm},
		{name: "left leg", mask: 4, want: LeftLeg},
		{name: "right leg", mask: 8, want: RightLeg},
		{name: "mixed sockets", mask: 9, want: LeftArm | RightLeg},
		{name: "all sockets", mask: 15, want: AllLimbs},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := committed.Data(t.Context())
			data.Regrown = test.mask
			snapshot, err := world.level.owner.Restore(t.Context(), data)
			if err != nil {
				t.Fatal(err)
			}

			restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, snapshot)
			if err != nil {
				t.Fatal(err)
			}

			view := restored.LimbView(t.Context())
			if view.Regrown != test.want || view.Attached != AllLimbs || len(view.Objects) != 0 {
				t.Fatalf("restored socket tint or attachment: %+v", view)
			}
		})
	}
}

func TestRegrownSectionTravelAndUncommittedRestoration(t *testing.T) {
	world, committed := levelWorldFixture(t, content.LevelLanternQuay, false, nil)
	data := committed.Data(t.Context())
	data.Regrown = 5
	snapshot, err := world.level.owner.Restore(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	world, err = NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err = world.SetPlayerLimbs(t.Context(), AllLimbs&^RightArm); err != nil {
		t.Fatal(err)
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
	levelTicks(t, world, 179)
	levelPosition(t, world, 1110, 0)

	err = world.EnterSection(t.Context(), "quay-exit")
	if err != nil {
		t.Fatal(err)
	}

	if view := world.LimbView(t.Context()); view.Regrown != LeftArm|RightArm|LeftLeg || view.Attached != AllLimbs {
		t.Fatalf("section change lost committed or unsaved tint: %+v", view)
	}
	restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if view := restored.LimbView(t.Context()); view.Regrown != LeftArm|LeftLeg || view.Attached != AllLimbs {
		t.Fatalf("restoration retained unsaved regeneration: %+v", view)
	}
	if world.level.committed.Data(t.Context()).Regrown != 5 {
		t.Fatal("section travel implicitly committed regeneration")
	}
}

func TestArenaRebindRejectsMissingBossWorld(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelLanternQuay, false, nil)

	_, err := NewBossArena(t.Context(), world)

	if err == nil {
		t.Fatal("ordinary section was bound as an arena")
	}
}

func TestLatchedDepartureReachesSafePauseWithoutFollowing(t *testing.T) {
	newWorld := func(t *testing.T) (*World, campaign.Snapshot) {
		t.Helper()
		return levelWorldFixture(t, content.LevelTallyLoft, false, func(set *content.LevelSet) {
			for i := range set.Levels {
				level := &set.Levels[i].Level
				if level.ID != content.LevelTallyLoft {
					continue
				}
				level.Sections[0].Placements[0].DepartureLatch = "loft-latch"
				level.Objects = append(level.Objects,
					content.LevelObject{ID: "loft-plate", Section: "loft-work", Role: content.RolePlate, Position: content.GeometryPoint{X: 400}, Bounds: content.Rect{X: 380, Width: 40, Height: 8}, Presentation: "TXT-FIXTURE-OBJECT"},
					content.LevelObject{ID: "loft-grille", Section: "loft-work", Role: content.RoleGate, Position: content.GeometryPoint{X: 500}, Bounds: content.Rect{X: 490, Width: 20, Height: 100}, Presentation: "TXT-FIXTURE-OBJECT"},
					content.LevelObject{ID: "loft-latch", Section: "loft-work", Role: content.RoleLatch, Position: content.GeometryPoint{X: 450}, Bounds: content.Rect{X: 440, Width: 20, Height: 20}, Presentation: "TXT-FIXTURE-OBJECT"},
				)
			}
		})
	}

	t.Run("unlatched departure is refused", func(t *testing.T) {
		world, _ := newWorld(t)

		err := world.CompleteDeparture(t.Context(), "loft-adult")

		if err == nil || len(levelView(t, world).Actors) != 1 {
			t.Fatal("unlatched departure was accepted")
		}
	})
	t.Run("weighted passage still requires a latch hold", func(t *testing.T) {
		world, _ := newWorld(t)
		addObject(t, world, "cellar-block", ObjectCrate, Rect{X: 380, Width: 40, Height: 40})
		levelTick(t, world, PlayerCommand{})
		levelPosition(t, world, 1110, 0)

		err := world.EnterSection(t.Context(), "loft-exit")

		if err == nil {
			t.Fatal("weighted but unlatched departure allowed the destination section")
		}
	})
	t.Run("latch hold departs without following or saving", func(t *testing.T) {
		world, committed := newWorld(t)
		addObject(t, world, "cellar-block", ObjectCrate, Rect{X: 380, Width: 40, Height: 40})
		levelTick(t, world, PlayerCommand{})

		levelHold(t, world, "loft-latch")

		if len(levelView(t, world).Actors) != 0 || world.service.following || world.state.ActiveTicket != "" || !reflect.DeepEqual(committed.Data(t.Context()), world.level.committed.Data(t.Context())) {
			t.Fatal("off-screen departure started following or changed durable progress")
		}
	})
	t.Run("departed actor waits at the safe pause", func(t *testing.T) {
		world, _ := newWorld(t)
		addObject(t, world, "cellar-block", ObjectCrate, Rect{X: 380, Width: 40, Height: 40})
		levelTick(t, world, PlayerCommand{})
		levelHold(t, world, "loft-latch")
		levelPosition(t, world, 1110, 0)

		err := world.EnterSection(t.Context(), "loft-exit")
		if err != nil {
			t.Fatal(err)
		}
		arrival := levelView(t, world)
		levelPosition(t, world, 300, 0)
		levelTicks(t, world, 10)
		waiting := levelView(t, world)

		if len(arrival.Actors) != 1 || arrival.Actors[0].Actor != "loft-adult" || arrival.Actors[0].Position.X != 40 || !arrival.Actors[0].Departed || arrival.Following.Following || arrival.Following.Actor != "" {
			t.Fatalf("departure missed its authored safe pause: %+v", arrival)
		}
		if len(waiting.Actors) != 1 || waiting.Actors[0].Position.X != 40 || waiting.Actors[0].Key != content.StateWaiting {
			t.Fatal("safe-pause actor followed the player")
		}
	})
}
