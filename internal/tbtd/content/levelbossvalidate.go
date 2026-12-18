// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"slices"
)

func (validator *levelValidator) boss(boss BossSpec) {
	validator.check(boss.SchemaVersion == LevelSchemaVersion && boss.VictoryKey == boss.ID, "%s: invalid boss schema or victory key", boss.ID)
	validator.check(ValidCampaignID(string(boss.Section)) && ValidCampaignID(string(boss.Anchor)) && ValidCampaignID(string(boss.TargetObject)), "%s: invalid boss binding identity", boss.ID)
	validator.texts(boss.Name)
	for _, registration := range validator.registry.Bosses {
		if registration.ID == boss.ID {
			validator.prerequisites(boss.Prerequisites, registration.Prerequisites)
		}
	}
	validator.check(boss.Health > 0 && boss.Thresholds[0] < boss.Health && boss.Thresholds[0] > boss.Thresholds[1] && boss.Thresholds[1] > 0, "%s: requires two descending health thresholds", boss.ID)
	validator.check(duration(int64(boss.TransitionMS)) && boss.ThresholdPolicy == BossInterruptAttack && boss.TargetLock == BossLockTelegraphEnd && boss.Guard == BossProtected && boss.Victory == BossVictoryExactSave, "%s: invalid encounter policy", boss.ID)
	validator.check((boss.ID == BossRook && boss.Body == BossBodyActor) || (boss.ID == BossInterlock && boss.Body == BossBodyEquipment), "%s: invalid encounter body", boss.ID)

	document, installed := validator.levels[boss.Level]
	var bounds Rect
	objects := make(map[ObjectID]LevelObject)
	if installed {
		validator.check(document.Level.Boss == boss.ID, "%s: owning level does not bind boss", boss.ID)
		sectionFound, anchorFound := false, false
		for _, section := range document.Level.Sections {
			if section.ID == boss.Section {
				bounds, sectionFound = section.Geometry.Bounds, true
				validator.check(len(section.Placements) == 0, "%s: noncombatants must remain outside arena", boss.ID)
			}
		}
		for _, anchor := range document.Level.SafeAnchors {
			if anchor.ID == boss.Anchor && anchor.Encounter == boss.Section {
				anchorFound = true
			}
		}
		validator.missing(sectionFound && anchorFound, string(boss.ID), "arena section/anchor")
		for _, object := range document.Level.Objects {
			if object.Section == boss.Section {
				objects[object.ID] = object
			}
		}
		target, exists := objects[boss.TargetObject]
		validator.missing(exists, "boss target", string(boss.TargetObject))
		validator.check((boss.Body == BossBodyActor && target.Role == RoleActor) || (boss.Body == BossBodyEquipment && physicalTargetRole(target.Role)), "%s: target does not match body", boss.ID)
	} else {
		validator.missing(validator.mode == Incremental, "boss level", string(boss.Level))
	}

	relays := make(map[ObjectID]bool)
	for _, relay := range boss.Relays {
		validator.check(ValidCampaignID(string(relay.Object)) && !relays[relay.Object] && relay.Object != boss.TargetObject, "%s: invalid or duplicate relay", relay.Object)
		relays[relay.Object] = true
		validator.check(relay.Health > 0 && len(relay.Actions) > 0, "%s: relay requires health and physical actions", relay.Object)
		validator.texts(relay.Marker)
		if installed {
			object, exists := objects[relay.Object]
			validator.missing(exists, "arena relay", string(relay.Object))
			validator.check(physicalTargetRole(object.Role), "%s: relay must bind a physical target", relay.Object)
		}
		seen := make(map[RelayAction]bool)
		for _, action := range relay.Actions {
			validator.check(!seen[action] && (action == RelayMelee || action == RelayProjectile || action == RelayThrownLimb), "%s: invalid relay action", relay.Object)
			seen[action] = true
		}
	}
	attacks := make(map[string]BossAttackSpec)
	for _, attack := range boss.Attacks {
		_, duplicate := attacks[attack.ID]
		validator.check(ValidCampaignID(attack.ID) && !duplicate, "%s: invalid or duplicate attack", attack.ID)
		attacks[attack.ID] = attack
		validator.texts(attack.Marker)
		validator.check(validRect(attack.Bounds), "%s: invalid attack bounds", attack.ID)
		if installed {
			validator.rect(attack.Bounds, bounds)
		}
		validator.check(duration(int64(attack.TelegraphMS)) && duration(int64(attack.ActiveMS)) && duration(int64(attack.Recovery.DurationMS)) && attack.Damage > 0, "%s: invalid attack timing or damage", attack.ID)
		validator.check(attack.ReleaseCount > 0 && attack.ReleaseIntervalMS >= 0 && (attack.ReleaseCount == 1 || attack.ReleaseIntervalMS > 0), "%s: invalid release sequence", attack.ID)
		if attack.ReleaseCount > 1 && attack.ReleaseIntervalMS > 0 && attack.ActiveMS > 0 {
			// Division avoids overflowing an authored release-count product.
			validator.check(attack.ReleaseCount-1 <= (attack.ActiveMS-1)/attack.ReleaseIntervalMS, "%s: releases exceed active interval", attack.ID)
		}
		if attack.ReleaseCount > 1 && duration(int64(attack.ReleaseIntervalMS)) && duration(int64(attack.ActiveMS)) {
			activeTicks := (attack.ActiveMS*120 + 999) / 1000
			intervalTicks := (attack.ReleaseIntervalMS*120 + 999) / 1000
			validator.check(attack.ReleaseCount-1 <= (activeTicks-1)/intervalTicks, "%s: releases exceed deterministic active ticks", attack.ID)
		}
		validator.check(attack.ProjectileSpeed >= 0, "%s: invalid projectile speed", attack.ID)
		switch attack.Target {
		case BossTargetArea, BossTargetLane, BossTargetPosition, BossTargetHalf, BossTargetLevel, BossTargetTrajectories:
		default:
			validator.check(false, "%s: invalid attack target", attack.ID)
		}
		switch attack.Behavior {
		case BossHookSweep, BossRestraintBarrier:
			validator.check(boss.ID == BossRook, "%s: invalid actor attack", attack.ID)
		case BossThrownWeight:
			validator.check(boss.ID == BossRook && attack.ProjectileSpeed > 0, "%s: thrown weight requires projectile speed", attack.ID)
		case BossPoweredSweep, BossFloorBarrier, BossZoneAttack:
			validator.check(boss.ID == BossInterlock, "%s: invalid equipment attack", attack.ID)
		case BossRangedAttack:
			validator.check(boss.ID == BossInterlock && attack.ProjectileSpeed > 0, "%s: ranged attack requires projectile speed", attack.ID)
		default:
			validator.check(false, "%s: unknown attack behavior", attack.ID)
		}
		validator.check(attack.Recovery.Exposure == BossExposed || attack.Recovery.Exposure == BossProtected, "%s: unknown recovery exposure", attack.ID)
		validator.relayReferences(attack.Recovery.RequiredRelays, relays)
		if attack.Hazard != nil {
			hazardBounds := bounds
			if !installed {
				// An absent arena has no bounds to compare against; still check
				// the full hazard's shape, separation and timing.
				hazardBounds = enclosingHazard(*attack.Hazard)
			}
			validator.hazard(*attack.Hazard, hazardBounds)
		}
	}
	for index, phase := range boss.Phases {
		validator.check(len(phase.Attacks) > 0 && (phase.Order == BossRepeat || phase.Order == BossAlternate), "%s: empty phase or invalid order", boss.ID)
		if phase.Order == BossAlternate {
			validator.check(len(phase.Attacks) == 2 && phase.Attacks[0] != phase.Attacks[1], "%s: alternation requires two learned attacks", boss.ID)
		}
		exposes := false
		seen := make(map[string]bool)
		for _, id := range phase.Attacks {
			attack, exists := attacks[id]
			validator.missing(exists, "phase attack", id)
			validator.check(!seen[id], "%s: duplicate phase attack", id)
			seen[id] = true
			exposes = exposes || attack.Recovery.Exposure == BossExposed
			if boss.ID == BossRook {
				validator.check((index == 0 && attack.Behavior == BossHookSweep) || (index == 1 && attack.Behavior == BossThrownWeight) || (index == 2 && (attack.Behavior == BossHookSweep || attack.Behavior == BossThrownWeight || attack.Behavior == BossRestraintBarrier)), "%s: invalid Rook phase attack", id)
			} else if index == 0 {
				validator.check(attack.Behavior == BossPoweredSweep || attack.Behavior == BossFloorBarrier, "%s: invalid initial interlock attack", id)
			} else if index == 1 {
				validator.check(attack.Behavior == BossRangedAttack || attack.Behavior == BossZoneAttack, "%s: invalid ranged interlock phase", id)
			} else {
				validator.check(slices.Contains(boss.Phases[0].Attacks, id) || slices.Contains(boss.Phases[1].Attacks, id), "%s: final phase must use learned attacks", id)
			}
		}
		validator.check(exposes, "%s: phase has no exposed recovery", boss.ID)
		validator.relayReferences(phase.RequiredRelays, relays)
		if boss.ID == BossRook && index == 2 {
			learned := slices.ContainsFunc(phase.Attacks, func(id string) bool {
				return attacks[id].Behavior == BossHookSweep || attacks[id].Behavior == BossThrownWeight
			})
			validator.check(learned, "%s: restraint phase requires a learned attack", boss.ID)
			validator.check(phase.Barrier == BossRestraintBarrier && len(phase.RequiredRelays) > 0, "%s: restraint phase requires barrier and relay", boss.ID)
		} else {
			validator.check(phase.Barrier == "", "%s: unexpected phase barrier", boss.ID)
		}
		if boss.ID == BossInterlock && index == 1 {
			validator.check(len(phase.RequiredRelays) > 0, "%s: ranged phase requires relay", boss.ID)
		}
		if boss.ID == BossInterlock && index == 2 {
			validator.check(phase.Order == BossAlternate && len(phase.Attacks) == 2 && slices.Contains(boss.Phases[0].Attacks, phase.Attacks[0]) && slices.Contains(boss.Phases[1].Attacks, phase.Attacks[1]), "%s: final phase must alternate the learned pair", boss.ID)
		}
	}
}

func (validator *levelValidator) relayReferences(ids []ObjectID, relays map[ObjectID]bool) {
	seen := make(map[ObjectID]bool)
	for _, id := range ids {
		validator.missing(relays[id], "required relay", string(id))
		validator.check(!seen[id], "%s: duplicate required relay", id)
		seen[id] = true
	}
}

func physicalTargetRole(role ObjectRole) bool {
	return role == RolePaddle || role == RoleCamera || role == RoleFuse
}

func enclosingHazard(hazard BayHazard) Rect {
	left := min(hazard.Bounds.X, hazard.Waiting.X)
	bottom := min(hazard.Bounds.Y, hazard.Waiting.Y)
	right := max(hazard.Bounds.X+hazard.Bounds.Width, hazard.Waiting.X+hazard.Waiting.Width)
	top := max(hazard.Bounds.Y+hazard.Bounds.Height, hazard.Waiting.Y+hazard.Waiting.Height)
	return Rect{X: left, Y: bottom, Width: right - left, Height: top - bottom}
}
