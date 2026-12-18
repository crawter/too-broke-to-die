// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestProjectileContactSurvivesLaterTicksInOneFrame(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, service, store, campaign.Snapshot{})
	levelWalk(t, service, 160)
	levelSettle(t, service)
	service.events = nil
	levelSessionTick(t, service, simulation.PlayerCommand{Aim: simulation.Vector{X: 1, Y: 0.5}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
	var impact simulation.FecesImpact
	for range 180 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
		impacts := service.world.FecesView(t.Context()).Impacts
		if len(impacts) > 0 {
			impact = impacts[0]
			break
		}
	}
	if impact.Projectile == "" {
		t.Fatal("fixture did not reach an actual projectile contact")
	}
	for range 2 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}

	view, err := service.levelFrameView(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(service.world.FecesView(t.Context()).Impacts) != 0 {
		t.Fatal("fixture did not advance beyond tick-local contact data")
	}
	data := view.Data(t.Context())
	if !slices.ContainsFunc(data.Events, func(event SemanticEvent) bool {
		return event.Kind == "impact" && !event.Durable && event.Entity == impact.Projectile && event.Tick == impact.Tick
	}) {
		t.Fatalf("contact vanished between simulation and presentation: %v", data.Events)
	}
	if data.World.Tick <= impact.Tick || data.Progress.Credits != 0 {
		t.Fatal("transient contact changed durable progress or lost tick identity")
	}
}
