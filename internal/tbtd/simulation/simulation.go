// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
)

var mon = monkit.Package()

// World is the sole owner of its transient state. It is not concurrent-safe.
type World struct {
	grid      *Grid
	state     State
	previous  State
	motion    playerMotion
	limbs     limbState
	lethal    []Rect
	combat    combatState
	feces     fecesState
	objects   objectState
	service   serviceState
	encounter encounterState
	boss      bossState
	level     *levelState
}

// TickInput supplies velocity and the one-way platform excluded by a drop.
// Session controls whether a tick is allowed to run.
type TickInput struct {
	Velocity    Vector
	DropThrough string
}

func (world *World) validateSpawn(ctx context.Context, lethal []content.Rect, platforms []Platform) (err error) {
	defer mon.Task()(&ctx)(&err)
	body := world.state.Player.Bounds
	candidates, err := world.grid.Query(ctx, body)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, collider := range world.grid.colliders {
		seen[collider.ID] = true
	}
	for _, collider := range candidates {
		if (collider.Kind == Solid || collider.Kind == PlayerOnly) && overlaps(body, collider.Bounds) {
			return fmt.Errorf("spawn overlaps %s", collider.ID)
		}
	}
	for _, volume := range lethal {
		if !validRect(rectFromContent(volume), false) || overlaps(body, rectFromContent(volume)) {
			return fmt.Errorf("invalid or lethal spawn")
		}
	}
	for _, platform := range platforms {
		collider := platform.Collider
		if collider.ID == "" || seen[collider.ID] || !validRect(collider.Bounds, false) || !validVector(platform.Velocity) || (collider.Kind != Solid && collider.Kind != OneWay) || overlaps(body, collider.Bounds) {
			return fmt.Errorf("invalid platform or overlapping spawn %s", collider.ID)
		}
		seen[collider.ID] = true
		candidates, err = world.grid.Query(ctx, collider.Bounds)
		if err != nil {
			return err
		}
		for _, other := range candidates {
			if (other.Kind == Solid || other.Kind == PlayerOnly) && overlaps(collider.Bounds, other.Bounds) {
				return fmt.Errorf("platform %s overlaps %s", collider.ID, other.ID)
			}
		}
	}
	for i := range platforms {
		for j := 0; j < i; j++ {
			if overlaps(platforms[i].Collider.Bounds, platforms[j].Collider.Bounds) {
				return fmt.Errorf("overlapping platforms")
			}
		}
	}
	return nil
}
