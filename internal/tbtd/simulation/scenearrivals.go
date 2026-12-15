// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// levelActorAwaitingArrival is measured by object installation and publication.
// A unit-bound placement is absent until its arrival is actually presented.
func (world *World) levelActorAwaitingArrival(actor content.ObjectID) bool {
	if slices.Contains(world.level.arrived, actor) {
		return false
	}
	for _, scene := range world.level.document.Scenes {
		for _, unit := range scene.Units {
			if slices.Contains(unit.Arrivals, actor) {
				return true
			}
		}
	}
	return false
}

// CompleteArrival places a noncombatant at its authored position without
// following. Scene playback calls it as the arrival unit opens for inspection.
func (world *World) CompleteArrival(ctx context.Context, actor content.ObjectID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() {
		return fmt.Errorf("arrival unavailable")
	}
	if slices.Contains(world.level.departed, actor) || slices.Contains(world.level.arrived, actor) {
		return nil
	}
	if !world.levelActorAwaitingArrival(actor) {
		return fmt.Errorf("actor has no authored arrival")
	}
	for _, placement := range world.level.section.Placements {
		if placement.Actor != actor {
			continue
		}
		if err = world.placeLevelActor(ctx, actor, placement.Position); err != nil {
			return err
		}
		world.level.arrived = append(slices.Clone(world.level.arrived), actor)
		slices.SortFunc(world.state.Entities, func(a, b Entity) int { return compareID(string(a.ID), string(b.ID)) })
		return nil
	}
	return fmt.Errorf("arrival is outside the current section")
}
