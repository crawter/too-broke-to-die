// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

func worldRect(rect simulation.Rect) WorldRect {
	return WorldRect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}
}

// enemyWarning publishes the simulation's telegraph or exact strike boundary.
// The presentation key, never its displayed wording, determines the marker.
func enemyWarning(enemy simulation.Enemy, tick uint64) (WorldMarker, bool) {
	striking := enemy.AttackID != 0 && enemy.StrikeTick == tick
	if enemy.Health <= 0 || (enemy.Phase != simulation.EnemyTelegraph && !striking) {
		return WorldMarker{}, false
	}
	key := content.StateTelegraph
	if striking {
		key = content.StateActive
	}
	box := enemy.Body.Bounds
	if enemy.Kind == simulation.RangedEnemy {
		return WorldMarker{ID: enemy.ID + ":attack", Kind: "danger", Key: key, Bounds: worldRect(box)}, true
	}
	area := simulation.Rect{X: box.X + box.Width, Y: box.Y + (box.Height-36)/2, Width: 48, Height: 36}
	if enemy.Facing < 0 {
		area.X = box.X - 48
	}
	return WorldMarker{ID: enemy.ID + ":attack", Kind: "danger", Key: key, Bounds: worldRect(area)}, true
}
