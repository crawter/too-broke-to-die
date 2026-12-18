// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestEnemyWarningFollowsAuthoritativePhase(t *testing.T) {
	enemy := simulation.Enemy{ID: "guard", Health: 100, Phase: simulation.EnemyTelegraph, Body: simulation.Body{Bounds: simulation.Rect{X: 80, Width: 32, Height: 58}}, Facing: 1}

	warning, visible := enemyWarning(enemy, 10)

	if !visible || warning.Key != content.StateTelegraph || warning.Bounds.X != 112 {
		t.Fatalf("telegraph: %+v", warning)
	}
	enemy.Phase, enemy.AttackID, enemy.StrikeTick = simulation.EnemyRecovery, 1, 11
	strike, visible := enemyWarning(enemy, 11)
	if !visible || strike.Key != content.StateActive {
		t.Fatal("strike boundary lost")
	}
	if _, visible = enemyWarning(enemy, 12); visible {
		t.Fatal("recovery published a fictitious strike")
	}
}

func TestWorldViewPublishesPreviewAndClearsLooseLimbsOnRecovery(t *testing.T) {
	service, store := sessionFixture(t)
	loadFixture(t, service, store, campaign.Snapshot{})
	levelSettle(t, service)
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}})
	for range 41 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}

	view := evidenceView(t, service)

	if view.Player.Limbs[0] || len(service.world.LimbView(t.Context()).Objects) != 1 || !view.Aim.Visible || len(view.Aim.Trajectory) == 0 {
		t.Fatal("detached limb or authoritative preview missing")
	}
	view.Aim.Trajectory[0].X = -999
	if evidenceView(t, service).Aim.Trajectory[0].X == -999 {
		t.Fatal("preview aliases session state")
	}
	generation := view.World.Generation
	if err := service.policy.Transition(t.Context(), OpenPause, ""); err != nil {
		t.Fatal(err)
	}
	choose(t, service, "return_checkpoint", "")
	view = choose(t, service, "confirm", "")
	if view.World.Generation == generation || len(service.world.LimbView(t.Context()).Objects) != 0 || !view.Player.Limbs[0] || len(store.requests) != 1 {
		t.Fatal("checkpoint return retained excursion limbs or created a write")
	}
}
