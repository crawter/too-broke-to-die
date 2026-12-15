// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// clearBossProjectiles removes this encounter's attacks, not player throws.
func (world *World) clearBossProjectiles() {
	world.boss.shots = nil
	id := string(world.boss.definition.Encounter)
	world.combat.projectiles = slices.DeleteFunc(world.combat.projectiles, func(projectile Projectile) bool { return !projectile.PlayerOwned && projectile.Attacker == id })
}

func (world *World) beginBossTransition() {
	world.clearBossProjectiles()
	world.boss.phase++
	world.boss.index = 0
	world.boss.stage = BossTransition
	world.boss.elapsed = 0
	world.boss.locked = nil
	world.boss.markers = nil
	world.boss.staggerUntil = 0
	world.boss.staggered = false
	world.boss.recoveryMin = 0
	world.resetBossRelays()
}

// advanceBoss is measured by StepBoss. Crossing both health thresholds still
// gives each transition its full protection interval.
func (world *World) advanceBoss() {
	boss := &world.boss
	boss.elapsed++
	if boss.elapsed < boss.duration() || (boss.stage == BossActive && len(boss.shots) != 0) {
		return
	}
	boss.elapsed = 0
	switch boss.stage {
	case BossTelegraph:
		if len(boss.markers) > 0 {
			boss.locked = slices.Clone(boss.markers)
		} else {
			body := world.state.Player.Bounds
			boss.locked = []Vector{{X: centerX(body), Y: centerY(body)}}
		}
		boss.markers = nil
		boss.stage = BossActive
	case BossActive:
		boss.stage = BossRecovery
		boss.recovery++
		boss.staggered = false
		boss.staggerUntil = 0
		boss.recoveryMin = 0
	case BossRecovery:
		boss.index = (boss.index + 1) % len(boss.definition.Phases[boss.phase].Attacks)
		boss.stage = BossTelegraph
		boss.locked = nil
		boss.staggerUntil = 0
		world.requireAuthoredRelays()
	case BossTransition:
		if boss.phase < 2 && boss.health <= boss.definition.Thresholds[boss.phase] {
			world.beginBossTransition()
			return
		}
		boss.stage = BossTelegraph
	}
}

func (world *World) bossImpact(source string, damage int, stagger bool) {
	boss := &world.boss
	if boss.health <= 0 {
		return
	}
	if !boss.exposed() {
		boss.hits = append(boss.hits, BossHit{Source: source, Result: "protected"})
		return
	}
	boss.health = max(0, boss.health-damage)
	boss.hits = append(boss.hits, BossHit{Source: source, Result: "exposed", Damage: damage})
	if stagger && !boss.staggered {
		boss.staggered = true
		// One stagger can extend recovery to show its full 250 milliseconds.
		boss.recoveryMin = max(boss.recoveryMin, boss.elapsed+30)
		boss.staggerUntil = world.state.Tick + 30
	}
}

// resolveBossImpacts uses actual swept throws and melee shapes. The previous
// attack preserves an active strike when same-tick player damage clears it.
func (world *World) resolveBossImpacts(ctx context.Context, previous PlayerAttack, previousAction ActionKind) (err error) {
	defer mon.Task()(&ctx)(&err)
	boss := &world.boss
	attack := world.combat.attack
	if attack.ID == 0 && previousAction == AttackAction && previous.ID != 0 && !previous.Throw && world.state.Tick >= previous.Start+15 && world.state.Tick < previous.Start+25 {
		attack = previous
		attack.Phase = PhaseActive
	}
	if attack.ID != 0 && !attack.Throw && attack.Phase == PhaseActive && boss.meleeHit != attack.ID {
		body := world.state.Player.Bounds
		area := Rect{X: body.X + body.Width, Y: body.Y + (body.Height-36)/2, Width: attack.Reach, Height: 36}
		if attack.Facing < 0 {
			area.X = body.X - attack.Reach
		}
		if !world.protected(body) && !world.protected(area) && overlaps(area, boss.bounds) {
			clear, clearErr := world.strikeClear(ctx, body, area, boss.bounds, attack.Facing)
			if clearErr != nil {
				return clearErr
			}
			if clear {
				boss.meleeHit = attack.ID
				world.bossImpact("melee", attack.Damage, false)
			}
		}
	}
	id := boss.targetID()
	for _, event := range world.limbs.events {
		if event.Kind != "impact" || event.Target != id {
			continue
		}
		damage := 35
		if socketMask(event.Socket)&(LeftArm|RightArm) != 0 {
			damage = 25
		}
		world.bossImpact("limb", damage, false)
	}
	for _, impact := range world.feces.impacts {
		if impact.Target != id || (impact.Kind != "boss_exposed" && impact.Kind != "boss_protected") {
			continue
		}
		world.bossImpact("feces", 8, true)
	}
	return nil
}

// prepareBossMarkers samples the final telegraph positions before target lock.
func (world *World) prepareBossMarkers(ctx context.Context, markers []Vector) (err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.boss.stage != BossTelegraph || len(markers) != world.boss.attack().TargetCount {
		return fmt.Errorf("invalid boss target markers")
	}
	for _, marker := range markers {
		if !validVector(marker) {
			return fmt.Errorf("invalid boss target position")
		}
	}
	world.boss.markers = slices.Clone(markers)
	return nil
}

func (boss *bossState) exposed() bool {
	if boss.stage != BossRecovery || boss.spec == nil || boss.authoredAttack().Recovery.Exposure != content.BossExposed {
		return false
	}
	for _, relay := range boss.relays {
		if relay.Required && relay.Health > 0 {
			return false
		}
	}
	return true
}

func (world *World) resetBossRelays() {
	boss := &world.boss
	for i, spec := range boss.spec.Relays {
		boss.relays[i].Health = spec.Health
		boss.relays[i].meleeHit = 0
	}
	world.requireAuthoredRelays()
}

func (world *World) resolveBossRelays(ctx context.Context, previous PlayerAttack, previousAction ActionKind) (err error) {
	defer mon.Task()(&ctx)(&err)
	attack := world.combat.attack
	if attack.ID == 0 && previousAction == AttackAction && previous.ID != 0 && !previous.Throw && world.state.Tick >= previous.Start+15 && world.state.Tick < previous.Start+25 {
		attack = previous
		attack.Phase = PhaseActive
	}
	for i := range world.boss.relays {
		relay := &world.boss.relays[i]
		if !relay.Required || relay.Health <= 0 {
			continue
		}
		id := world.boss.relayTargetID(relay.ID)
		if world.boss.relayAllows(relay.ID, content.RelayMelee) && attack.ID != 0 && !attack.Throw && attack.Phase == PhaseActive && relay.meleeHit != attack.ID {
			body := world.state.Player.Bounds
			area := Rect{X: body.X + body.Width, Y: body.Y + (body.Height-36)/2, Width: attack.Reach, Height: 36}
			if attack.Facing < 0 {
				area.X = body.X - attack.Reach
			}
			if !world.protected(body) && !world.protected(area) && overlaps(area, relay.Bounds) {
				clear, clearErr := world.strikeClear(ctx, body, area, relay.Bounds, attack.Facing)
				if clearErr != nil {
					return clearErr
				}
				if clear {
					relay.Health = max(0, relay.Health-attack.Damage)
					relay.meleeHit = attack.ID
				}
			}
		}
		for _, event := range world.limbs.events {
			if world.boss.relayAllows(relay.ID, content.RelayThrownLimb) && event.Kind == "impact" && event.Target == id {
				damage := 35
				if socketMask(event.Socket)&(LeftArm|RightArm) != 0 {
					damage = 25
				}
				relay.Health = max(0, relay.Health-damage)
			}
		}
		for _, impact := range world.feces.impacts {
			if impact.Kind == "source" && impact.Target == id && world.boss.relayAllows(relay.ID, content.RelayProjectile) {
				relay.Health = max(0, relay.Health-8)
			}
		}
	}
	return nil
}

// BossRecoveryID identifies one exposed recovery interval.
func (world *World) BossRecoveryID(ctx context.Context) string {
	defer mon.Task()(&ctx)(nil)
	if world == nil || world.boss.stage != BossRecovery {
		return ""
	}
	return fmt.Sprintf("%s-%d", world.boss.definition.Encounter, world.boss.recovery)
}

// ArenaProjectile is a committed physical projectile with a bounded lifetime.
type ArenaProjectile struct {
	ID        string
	Attack    string
	Position  Vector
	Velocity  Vector
	Remaining int
}

// BossArenaView exposes detached warnings and projectiles for presentation.
type BossArenaView struct {
	Boss        BossView
	Danger      []Rect
	Projectiles []ArenaProjectile
}

// BossArena delegates authored encounters to their level-world executor.
type BossArena struct {
	world *World
}

// NewBossArena binds an arena to a restored authored boss world.
func NewBossArena(ctx context.Context, world *World) (_ *BossArena, err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.grid == nil || world.boss.spec == nil {
		return nil, fmt.Errorf("boss world required")
	}
	if world.boss.stage != BossDormant && world.boss.stage != BossDefeated {
		return nil, fmt.Errorf("boss arena must be bound at restoration")
	}
	return &BossArena{world: world}, nil
}

// View returns independent snapshots of warning shapes and projectiles.
func (arena *BossArena) View(ctx context.Context) BossArenaView {
	defer mon.Task()(&ctx)(nil)
	if arena == nil || arena.world == nil {
		return BossArenaView{}
	}
	view := BossArenaView{Boss: arena.world.Boss(ctx)}
	for _, shot := range arena.world.boss.shots {
		view.Projectiles = append(view.Projectiles, shot.projectile)
	}
	view.Danger = slices.Clone(view.Boss.Danger)
	return view
}

// Step runs one transactional level tick, including the authored encounter.
func (arena *BossArena) Step(ctx context.Context, command ObjectCommand) (err error) {
	defer mon.Task()(&ctx)(&err)
	if arena == nil || arena.world == nil {
		return fmt.Errorf("missing boss arena")
	}
	return arena.world.StepLevel(ctx, ServiceCommand{Objects: command})
}
