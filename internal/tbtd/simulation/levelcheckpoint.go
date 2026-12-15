// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// reachedLevelCheckpoint accepts a completed desk hold across its full
// interaction volume, not only the radius around the restoration point.
func (world *World) reachedLevelCheckpoint(ctx context.Context, anchor content.AnchorID) bool {
	defer mon.Task()(&ctx)(nil)

	if world.atLevelAnchor(anchor) {
		return true
	}
	for _, scene := range world.level.document.Scenes {
		if scene.Checkpoint != anchor || scene.Trigger.Section != world.state.Encounter || scene.Trigger.Kind != content.TriggerInteractionCompleted {
			continue
		}
		completed := slices.ContainsFunc(world.objects.events, func(event InteractionEvent) bool {
			return event.Kind == "completed" && event.Target == string(scene.Trigger.Object)
		})
		if !completed {
			continue
		}
		for _, target := range world.objects.interactions {
			if target.ID == string(scene.Trigger.Object) && targetDistance(world.state.Player.Bounds, target.Bounds) <= levelInteractionRange {
				return true
			}
		}
	}
	return false
}
