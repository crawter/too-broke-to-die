// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

// levelAim uses the same transient targets as combat. Previewing never changes
// the trajectory, impact or selected payload in the simulation.
func (service *Service) levelAim(ctx context.Context, data *FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)
	status := service.world.PlayerStatus()
	if !status.CanCarry {
		return nil
	}
	data.Aim.Reticle = service.policy.input.reticle
	aim := service.policy.input.values[settings.Aim]
	data.Aim.Direction = Point{X: aim.X, Y: aim.Y}
	if aim.X == 0 && aim.Y == 0 {
		data.Aim.Direction.X = float64(status.Facing)
	}
	boss := service.world.Boss(ctx)
	var limbTargets []simulation.Collider
	var projectileTargets []simulation.FecesTarget
	if boss.Encounter != "" && boss.Stage != simulation.BossDormant && boss.Stage != simulation.BossPending && boss.Stage != simulation.BossDefeated {
		collider := simulation.Collider{ID: string(boss.Encounter), Kind: simulation.ProjectileTarget, Bounds: boss.Bounds}
		limbTargets = append(limbTargets, collider)
		projectileTargets = append(projectileTargets, simulation.FecesTarget{Collider: collider, Kind: simulation.FecesBoss, Exposed: !boss.Protected})
		for _, relay := range boss.Relays {
			if relay.Required && relay.Health > 0 {
				collider := simulation.Collider{ID: "boss-relay-" + relay.ID, Kind: simulation.ProjectileTarget, Bounds: relay.Bounds}
				limbTargets = append(limbTargets, collider)
				projectileTargets = append(projectileTargets, simulation.FecesTarget{Collider: collider, Kind: simulation.FecesSource})
			}
		}
	}
	limbs := service.world.LimbView(ctx)
	var points []simulation.Vector
	var impact *simulation.Impact
	kind := "terrain"
	if limbs.LimbPayload {
		preview, previewErr := service.world.PreviewLimbThrow(ctx, simulation.Vector{}, limbTargets)
		if previewErr != nil {
			return fmt.Errorf("limb preview: %w", previewErr)
		}
		points, impact = preview.Points, preview.Impact
		if impact != nil && impact.Collider.Kind == simulation.ProjectileTarget {
			kind = "invalid"
			for _, object := range service.world.Objects(ctx) {
				if object.Kind == simulation.ObjectPaddle && "object:"+object.ID == impact.Collider.ID && !object.Latched {
					kind = "receptor"
				}
			}
		}
	} else if data.Player.Feces > 0 {
		preview, previewErr := service.world.PreviewThrow(ctx, simulation.Vector{}, projectileTargets)
		if previewErr != nil {
			return fmt.Errorf("projectile preview: %w", previewErr)
		}
		points, impact = preview.Points, preview.Impact
		if impact != nil && impact.Collider.Kind == simulation.ProjectileTarget {
			kind = "invalid"
			if preview.Kind == string(simulation.FecesReceptor) {
				kind = "receptor"
			}
		}
	}
	for _, point := range points {
		data.Aim.Trajectory = append(data.Aim.Trajectory, Point{X: point.X, Y: point.Y})
	}
	data.Aim.Visible = len(points) != 0
	if impact != nil && len(points) > 0 {
		last := points[len(points)-1]
		data.Aim.HasImpact, data.Aim.Impact, data.Aim.ImpactKind = true, Point{X: last.X, Y: last.Y}, kind
	}
	return nil
}
