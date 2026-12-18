// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// completeLatchedDepartures consumes only completed, explicitly bound latch
// holds. The interaction system proves plate weight and latches the gate;
// placement never creates a service attempt or starts following.
func (world *World) completeLatchedDepartures(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world.motion.dead {
		return nil
	}
	for _, placement := range world.level.section.Placements {
		if placement.DepartureLatch == "" || slices.Contains(world.level.departed, placement.Actor) {
			continue
		}
		for _, event := range world.objects.events {
			if event.Kind != "completed" || event.Target != string(placement.DepartureLatch) {
				continue
			}
			if err = world.CompleteDeparture(ctx, placement.Actor); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkDepartures keeps a weighted but unlatched gate from bypassing the
// off-screen placement required before entering its destination section.
func (world *World) checkDepartures(ctx context.Context, destination content.EncounterID) (err error) {
	defer mon.Task()(&ctx)(&err)

	for _, section := range world.level.document.Level.Sections {
		for _, placement := range section.Placements {
			if placement.DepartureLatch == "" || slices.Contains(world.level.departed, placement.Actor) {
				continue
			}
			for _, anchor := range world.level.document.Level.SafeAnchors {
				if anchor.ID == placement.Destination && anchor.Encounter == destination {
					return fmt.Errorf("complete the bound departure before entering its safe pause")
				}
			}
		}
	}
	return nil
}

// restoreDepartures reconstructs destination placements from an acknowledged
// checkpoint in their destination section. It restores no movement or following.
func (level *levelState) restoreDepartures(ctx context.Context, checkpoint content.AnchorID) {
	defer mon.Task()(&ctx)(nil)

	var destination content.EncounterID
	for _, anchor := range level.document.Level.SafeAnchors {
		if anchor.ID == checkpoint {
			destination = anchor.Encounter
			break
		}
	}
	for _, section := range level.document.Level.Sections {
		for _, placement := range section.Placements {
			if placement.DepartureLatch == "" {
				continue
			}
			for _, anchor := range level.document.Level.SafeAnchors {
				if anchor.ID == placement.Destination && anchor.Encounter == destination {
					level.departed = append(level.departed, placement.Actor)
				}
			}
		}
	}
}

// departureLatchOpen also guards the explicit semantic departure action, so a
// caller cannot bypass a bound physical hold through a menu selection.
func (world *World) departureLatchOpen(ctx context.Context, placement content.ActorPlacement) (err error) {
	defer mon.Task()(&ctx)(&err)

	if placement.DepartureLatch == "" {
		return nil
	}
	plate := world.levelLatchPlate(string(placement.DepartureLatch))
	for _, gate := range world.objects.items {
		if gate.Kind == ObjectGate && gate.Plate == string(plate) && gate.Latched && gate.Active {
			return nil
		}
	}
	return fmt.Errorf("departure requires its latched cellar passage")
}
