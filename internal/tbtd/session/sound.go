// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

// collectSoundEvents retains tick-local contacts until the next immutable frame.
// Several simulation ticks may run between presentations; a later tick must not
// erase a projectile impact or an accepted strike before presentation sees it.
func (service *Service) collectSoundEvents(ctx context.Context) {
	defer mon.Task()(&ctx)(nil)

	_, state := service.world.Snapshot(ctx).Data(ctx)
	var ordinal uint32
	for _, impact := range service.world.FecesView(ctx).Impacts {
		service.events = append(service.events, SemanticEvent{Kind: string(content.SoundImpact), Tick: impact.Tick, Entity: impact.Projectile, Ordinal: ordinal})
		ordinal++
	}
	for _, outcome := range service.world.CombatView(ctx).Outcomes {
		if outcome.Target == "player" || outcome.Result != simulation.HitAccepted {
			continue
		}
		service.events = append(service.events, SemanticEvent{Kind: string(content.SoundHitBody), Tick: state.Tick, Entity: outcome.Target, Ordinal: ordinal})
		ordinal++
	}
}
