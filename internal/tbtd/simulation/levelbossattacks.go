// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"math"

	"too-broke-to-die/internal/tbtd/content"
)

const (
	bossShotLifetimeTicks = 240
	bossSweepThickness    = 16.0
	bossTrajectoryWidth   = 8.0
)

type bossShot struct {
	projectile ArenaProjectile
	damage     int
	gravity    float64
}

// step is the fixed-tick trajectory used by both warning geometry and flight.
func (shot *bossShot) step() Vector {
	delta := Vector{X: shot.projectile.Velocity.X * TickSeconds, Y: shot.projectile.Velocity.Y*TickSeconds - shot.gravity*TickSeconds*TickSeconds/2}
	shot.projectile.Velocity.Y -= shot.gravity * TickSeconds
	return delta
}

// authoredMarkers samples one target for the entire release sequence. These
// small geometry helpers are measured by the enclosing boss tick and view.
func (boss *bossState) authoredMarkers(player Rect) []Vector {
	attack := boss.authoredAttack()
	bounds := rectFromContent(attack.Bounds)
	marker := Vector{X: centerX(bounds), Y: centerY(bounds)}
	switch attack.Target {
	case content.BossTargetPosition, content.BossTargetTrajectories:
		marker = Vector{X: centerX(player), Y: centerY(player)}
	case content.BossTargetLane:
		marker.X = centerX(player)
	case content.BossTargetHalf:
		if centerX(player) < centerX(bounds) {
			marker.X = bounds.X + bounds.Width/4
		} else {
			marker.X = bounds.X + bounds.Width*3/4
		}
	case content.BossTargetLevel:
		marker.Y = centerY(player)
	}
	return []Vector{marker}
}

func (boss *bossState) markedBounds() (Rect, bool) {
	markers := boss.locked
	if boss.stage == BossTelegraph {
		markers = boss.markers
	}
	if len(markers) != 1 {
		return Rect{}, false
	}
	attack := boss.authoredAttack()
	bounds := rectFromContent(attack.Bounds)
	marker := markers[0]
	switch attack.Target {
	case content.BossTargetPosition, content.BossTargetTrajectories:
		bounds.X, bounds.Y = marker.X-bounds.Width/2, marker.Y-bounds.Height/2
	case content.BossTargetLane:
		bounds.X = marker.X - bounds.Width/2
	case content.BossTargetHalf:
		bounds.Width /= 2
		bounds.X = marker.X - bounds.Width/2
	case content.BossTargetLevel:
		bounds.Y = marker.Y - bounds.Height/2
	}
	return bounds, true
}

// authoredDanger is per-tick geometry measured by the enclosing boss tick/view.
func (boss *bossState) authoredDanger() []Rect {
	if boss.stage != BossTelegraph && boss.stage != BossActive {
		return nil
	}
	bounds, ok := boss.markedBounds()
	if !ok {
		return nil
	}
	attack := boss.authoredAttack()
	if attack.Behavior == content.BossThrownWeight || attack.Behavior == content.BossRangedAttack {
		markers := boss.locked
		if boss.stage == BossTelegraph {
			markers = boss.markers
		}
		shot := boss.authoredShot(markers[0])
		position := shot.projectile.Position
		left, right, bottom, top := position.X, position.X, position.Y, position.Y
		// Bound the entire possible flight, including overshoot. Terrain and
		// player impacts can shorten it, never extend it beyond this envelope.
		// The shared step also bounds each swept segment between samples.
		for range shot.projectile.Remaining {
			delta := shot.step()
			position.X += delta.X
			position.Y += delta.Y
			left, right = min(left, position.X), max(right, position.X)
			bottom, top = min(bottom, position.Y), max(top, position.Y)
		}
		return []Rect{bounds, {X: left - bossTrajectoryWidth/2, Y: bottom - bossTrajectoryWidth/2,
			Width: right - left + bossTrajectoryWidth, Height: top - bottom + bossTrajectoryWidth}}
	}
	if boss.stage == BossActive {
		switch attack.Behavior {
		case content.BossHookSweep, content.BossPoweredSweep:
			width := min(bossSweepThickness, bounds.Width)
			progress := min(1, float64(boss.elapsed)/float64(max(1, msTicks(attack.ActiveMS)-1)))
			bounds.X += (bounds.Width - width) * progress
			bounds.Width = width
		}
	}
	return []Rect{bounds}
}

func (boss *bossState) authoredHazard() *HazardView {
	attack := boss.authoredAttack()
	if attack.Hazard == nil || (boss.stage != BossTelegraph && boss.stage != BossActive) {
		return nil
	}
	hazard := attack.Hazard
	view := &HazardView{ID: attack.ID, Kind: string(attack.Behavior), Bounds: rectFromContent(hazard.Bounds),
		Waiting: rectFromContent(hazard.Waiting), Lethal: hazard.Lethal, Phase: HazardWarning}
	if boss.stage == BossTelegraph {
		return view
	}
	view.Phase = HazardSafe
	elapsed := msTicks(attack.TelegraphMS) + boss.elapsed - msTicks(hazard.OffsetMS)
	if elapsed >= 0 {
		warning, active := msTicks(hazard.WarningMS), msTicks(hazard.ActiveMS)
		phase := elapsed % (warning + active + msTicks(hazard.InactiveMS))
		switch {
		case phase < warning:
			view.Phase = HazardWarning
		case phase < warning+active:
			view.Phase = HazardActive
		}
	}
	return view
}

func (world *World) authoredBossHits(ctx context.Context, from, to Rect) (_ []DamageHit, err error) {
	defer mon.Task()(&ctx)(&err)

	boss := &world.boss
	attack := boss.authoredAttack()
	if len(boss.locked) != 1 {
		return nil, fmt.Errorf("missing authored boss target")
	}
	switch attack.Behavior {
	case content.BossThrownWeight, content.BossRangedAttack:
		interval := max(1, msTicks(attack.ReleaseIntervalMS))
		if boss.elapsed%interval == 0 && boss.elapsed/interval < attack.ReleaseCount {
			boss.releaseAuthoredShot()
		}
		return world.advanceAuthoredShots(ctx, from, to)
	case content.BossHookSweep, content.BossPoweredSweep, content.BossRestraintBarrier, content.BossFloorBarrier, content.BossZoneAttack:
	default:
		return nil, fmt.Errorf("unsupported boss behavior %s", attack.Behavior)
	}
	if world.protected(from) || world.protected(to) {
		return nil, nil
	}
	areas := boss.authoredDanger()
	kind, damage := OrdinaryDamage, attack.Damage
	attackID := fmt.Sprintf("%s-%d", attack.ID, boss.recovery)
	if hazard := boss.authoredHazard(); hazard != nil {
		if hazard.Phase != HazardActive {
			return nil, nil
		}
		timing := attack.Hazard
		elapsed := msTicks(attack.TelegraphMS) + boss.elapsed - msTicks(timing.OffsetMS)
		cycleTicks := msTicks(timing.WarningMS) + msTicks(timing.ActiveMS) + msTicks(timing.InactiveMS)
		attackID = fmt.Sprintf("%s-cycle-%d", attackID, elapsed/cycleTicks)
		areas = []Rect{hazard.Bounds}
		if hazard.Lethal {
			kind = LethalDamage
		}
	}
	var hits []DamageHit
	for index, area := range areas {
		// Sweeps move continuously across their marked envelope, including the
		// distance between adjacent deterministic ticks.
		relativeTo := to
		if (attack.Behavior == content.BossHookSweep || attack.Behavior == content.BossPoweredSweep) && boss.elapsed < msTicks(attack.ActiveMS)-1 {
			bounds, _ := boss.markedBounds()
			step := (bounds.Width - min(bossSweepThickness, bounds.Width)) / float64(max(1, msTicks(attack.ActiveMS)-1))
			relativeTo.X -= step
		}
		if sweptOverlap(from, relativeTo, area) {
			hits = append(hits, DamageHit{Attacker: string(boss.spec.ID),
				Attack: fmt.Sprintf("%s-%d", attackID, index), Kind: kind, Amount: damage, Direction: 1})
		}
	}
	return hits, nil
}

// authoredShot is measured by the enclosing boss tick/view and supplies the
// same initial trajectory to the warning and the physical projectile.
func (boss *bossState) authoredShot(target Vector) bossShot {
	attack := boss.authoredAttack()
	origin := Vector{X: centerX(boss.bounds), Y: centerY(boss.bounds)}
	dx, dy := target.X-origin.X, target.Y-origin.Y
	length := math.Hypot(dx, dy)
	if length < 1 {
		dx, dy, length = -1, 0, 1
	}
	velocity := Vector{X: float64(attack.ProjectileSpeed) * dx / length, Y: float64(attack.ProjectileSpeed) * dy / length}
	gravity := 0.0
	if attack.Behavior == content.BossThrownWeight {
		gravity = fecesGravity
		velocity.Y += gravity * length / float64(attack.ProjectileSpeed) / 2
	}
	return bossShot{projectile: ArenaProjectile{
		ID: fmt.Sprintf("%s-%d-%d", attack.ID, boss.recovery, boss.elapsed), Attack: attack.ID,
		Position: origin, Velocity: velocity, Remaining: bossShotLifetimeTicks}, damage: attack.Damage, gravity: gravity}
}

func (boss *bossState) releaseAuthoredShot() {
	boss.shots = append(boss.shots, boss.authoredShot(boss.locked[0]))
}

func (world *World) advanceAuthoredShots(ctx context.Context, from, to Rect) (_ []DamageHit, err error) {
	defer mon.Task()(&ctx)(&err)

	var hits []DamageHit
	remaining := make([]bossShot, 0, len(world.boss.shots))
	for _, shot := range world.boss.shots {
		projectile := &shot.projectile
		delta := shot.step()
		dynamic := platformColliders(world.state.Platforms)
		for index, area := range world.combat.protection {
			dynamic = append(dynamic, Collider{ID: fmt.Sprintf("boss-protection-%d", index), Kind: ProjectileTarget, Bounds: area})
		}
		terrain, blocked, sweepErr := world.grid.Sweep(ctx, Rect{X: projectile.Position.X, Y: projectile.Position.Y}, delta, dynamic, SweepOptions{Projectile: true, Ignore: bossBarrierColliderID})
		if sweepErr != nil {
			return nil, sweepErr
		}
		relative := Vector{X: delta.X - (to.X - from.X), Y: delta.Y - (to.Y - from.Y)}
		contact, hit := impactTime(Rect{X: projectile.Position.X, Y: projectile.Position.Y}, relative, Collider{ID: "player", Kind: ProjectileTarget, Bounds: from})
		if hit && !world.protected(from) && !world.protected(to) && (!blocked || contact.Time < terrain.Time) {
			direction := 1
			if projectile.Velocity.X < 0 {
				direction = -1
			}
			hits = append(hits, DamageHit{Attacker: string(world.boss.spec.ID), Attack: projectile.ID, Kind: OrdinaryDamage, Amount: shot.damage, Direction: direction})
			continue
		}
		projectile.Remaining--
		if !blocked && projectile.Remaining > 0 {
			projectile.Position.X += delta.X
			projectile.Position.Y += delta.Y
			remaining = append(remaining, shot)
		}
	}
	world.boss.shots = remaining
	return hits, nil
}
