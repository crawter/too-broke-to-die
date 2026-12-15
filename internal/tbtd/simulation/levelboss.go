// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

const bossBarrierColliderID = "boss-restraint-barrier"

// installAuthoredBoss consumes the isolated spec from the validated campaign.
// Physical boss targets have one owner, not a second service-receptor collider.
func (world *World) installAuthoredBoss(ctx context.Context, spec content.BossSpec) (err error) {
	defer mon.Task()(&ctx)(&err)

	boss := bossState{spec: &spec, definition: spec.Definition(ctx), health: spec.Health,
		stage: BossDormant, committed: world.level.committed}
	targets := []content.ObjectID{spec.TargetObject}
	for _, relay := range spec.Relays {
		targets = append(targets, relay.Object)
	}
	for _, object := range world.level.document.Level.Objects {
		if object.Section != spec.Section {
			continue
		}
		if object.ID == spec.TargetObject {
			boss.bounds = rectFromContent(object.Bounds)
		}
	}
	if !validRect(boss.bounds, false) {
		return fmt.Errorf("missing boss target %s", spec.TargetObject)
	}
	for _, relay := range spec.Relays {
		var bounds Rect
		for _, object := range world.level.document.Level.Objects {
			if object.ID == relay.Object && object.Section == spec.Section {
				bounds = rectFromContent(object.Bounds)
			}
		}
		if !validRect(bounds, false) {
			return fmt.Errorf("missing boss relay %s", relay.Object)
		}
		boss.relays = append(boss.relays, BossRelay{ID: string(relay.Object), Bounds: bounds, Marker: relay.Marker})
	}
	world.boss = boss
	world.resetBossRelays()
	world.objects.items = slices.DeleteFunc(world.objects.items, func(object PuzzleObject) bool {
		return slices.Contains(targets, content.ObjectID(object.ID))
	})
	world.feces.targets = slices.DeleteFunc(world.feces.targets, func(target FecesTarget) bool {
		return slices.Contains(targets, content.ObjectID(target.Collider.ID))
	})
	// Boss-owned targets must not also intercept flight as service paddles.
	world.state.Platforms = slices.DeleteFunc(world.state.Platforms, func(platform Platform) bool {
		for _, id := range targets {
			if platform.Collider.ID == objectColliderID(string(id)) {
				return true
			}
		}
		return false
	})
	if slices.Contains(world.state.Defeated, spec.ID) {
		world.boss.health, world.boss.stage = 0, BossDefeated
	}
	return nil
}

// authoredAttack is a per-tick lookup measured by the enclosing boss tick/view.
func (boss *bossState) authoredAttack() content.BossAttackSpec {
	if boss.spec == nil {
		return content.BossAttackSpec{}
	}
	id := boss.attack().ID
	for _, attack := range boss.spec.Attacks {
		if attack.ID == id {
			return attack
		}
	}
	return content.BossAttackSpec{}
}

func (boss *bossState) targetID() string {
	if boss.spec != nil {
		return string(boss.spec.TargetObject)
	}
	return string(boss.definition.Encounter)
}

func (boss *bossState) relayTargetID(id string) string {
	if boss.spec != nil {
		return id
	}
	return "boss-relay-" + id
}

// relayAllows checks physical impact policy, never a distraction timer.
func (boss *bossState) relayAllows(id string, action content.RelayAction) bool {
	if boss.spec == nil {
		return true
	}
	for _, relay := range boss.spec.Relays {
		if string(relay.Object) == id {
			return slices.Contains(relay.Actions, action)
		}
	}
	return false
}

// requireAuthoredRelays is measured by the stage transition. Damage persists
// between attacks, but the next health phase resets its physical relay targets.
func (world *World) requireAuthoredRelays() {
	boss := &world.boss
	phase := boss.spec.Phases[boss.phase]
	recovery := boss.authoredAttack().Recovery
	for i := range boss.relays {
		id := content.ObjectID(boss.relays[i].ID)
		boss.relays[i].Required = slices.Contains(phase.RequiredRelays, id) || slices.Contains(recovery.RequiredRelays, id)
	}
}

func (world *World) stepAuthoredBoss(ctx context.Context, command ObjectCommand) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world.level == nil || world.levelBusy() || world.motion.dead {
		return fmt.Errorf("boss tick unavailable")
	}
	before := world.copyEncounterWorld(ctx)
	defer func() {
		if err != nil {
			*world = *before
		}
	}()
	if world.boss.stage == BossDormant {
		ready, checkErr := world.level.owner.RequirementsMet(ctx, world.level.committed, world.boss.spec.Prerequisites)
		if checkErr != nil {
			return checkErr
		}
		if !ready {
			return world.StepObjects(ctx, command)
		}
	}
	world.syncAuthoredBarrier()
	// The shared tick on an isolated trial determines threshold interruptions
	// and samples the post-movement target without publishing damage or events.
	trial := world.copyEncounterWorld(ctx)
	if err = trial.stepBoss(ctx, command); err != nil {
		return err
	}
	if world.boss.stage == BossTelegraph {
		if err = world.prepareBossMarkers(ctx, world.boss.authoredMarkers(trial.state.Player.Bounds)); err != nil {
			return err
		}
	}
	if world.boss.stage == BossActive && trial.boss.stage != BossTransition && trial.boss.stage != BossPending {
		hits, hitErr := world.authoredBossHits(ctx, before.state.Player.Bounds, trial.state.Player.Bounds)
		if hitErr != nil {
			return hitErr
		}
		command.Feces.Limb.Combat.Hits = append(slices.Clone(command.Feces.Limb.Combat.Hits), hits...)
	}
	if err = world.stepBoss(ctx, command); err != nil {
		return err
	}
	if world.boss.stage == BossTelegraph && world.boss.elapsed == 0 {
		if err = world.prepareBossMarkers(ctx, world.boss.authoredMarkers(world.state.Player.Bounds)); err != nil {
			return err
		}
	}
	world.syncAuthoredBarrier()
	return nil
}

// barrierBounds is measured by the enclosing tick/view. A phase restraint
// guards the target's physical volume; an optional restraint attack can author
// a wider enclosure independently of the repeated sweep/throw sequence.
func (boss *bossState) barrierBounds() (Rect, bool) {
	if boss.spec == nil || boss.spec.Phases[boss.phase].Barrier != content.BossRestraintBarrier ||
		(boss.stage != BossTelegraph && boss.stage != BossActive && boss.stage != BossRecovery) {
		return Rect{}, false
	}
	live := false
	for _, relay := range boss.relays {
		live = live || (relay.Required && relay.Health > 0)
	}
	if !live {
		return Rect{}, false
	}
	for _, attack := range boss.spec.Attacks {
		if attack.Behavior == content.BossRestraintBarrier {
			return rectFromContent(attack.Bounds), true
		}
	}
	return boss.bounds, true
}

// syncAuthoredBarrier is measured by the enclosing boss tick.
func (world *World) syncAuthoredBarrier() {
	world.state.Platforms = slices.DeleteFunc(world.state.Platforms, func(platform Platform) bool {
		return platform.Collider.ID == bossBarrierColliderID
	})
	bounds, active := world.boss.barrierBounds()
	// Never materialize a solid around a body or a recoverable loose limb.
	if !active || overlaps(bounds, world.state.Player.Bounds) {
		return
	}
	for _, limb := range world.limbs.objects {
		if limb.Position.X >= bounds.X && limb.Position.X <= bounds.X+bounds.Width && limb.Position.Y >= bounds.Y && limb.Position.Y <= bounds.Y+bounds.Height {
			return
		}
	}
	world.state.Platforms = append(world.state.Platforms, Platform{Collider: Collider{ID: bossBarrierColliderID, Kind: Solid, Bounds: bounds}})
}

// authoredView is measured by Boss. All slices returned here are fresh storage.
func (boss *bossState) authoredView(view *BossView) {
	view.Body, view.TargetObject = boss.spec.Body, boss.spec.TargetObject
	view.Marker = boss.authoredAttack().Marker
	view.StateKey = content.StateProtected
	switch boss.stage {
	case BossTelegraph:
		view.StateKey = content.StateTelegraph
	case BossActive:
		view.StateKey = content.StateActive
	case BossRecovery:
		view.StateKey = content.StateProtected
		if boss.exposed() {
			view.StateKey = content.StateExposed
		}
	case BossPending:
		view.StateKey = content.StatePending
	case BossDefeated:
		view.StateKey = content.StateDefeated
	}
	view.Danger = boss.authoredDanger()
	if bounds, active := boss.barrierBounds(); active {
		view.Barrier, view.BarrierBounds = content.BossRestraintBarrier, bounds
	}
	view.Hazard = boss.authoredHazard()
}
