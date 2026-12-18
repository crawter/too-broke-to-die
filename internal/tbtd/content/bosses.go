// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"slices"
)

// BossAttackBehavior selects an implemented encounter attack hook.
type BossAttackBehavior string

// BossTargetKind describes the marker locked at the end of a telegraph.
type BossTargetKind string

const (
	BossTargetArea         BossTargetKind = "area"
	BossTargetLane         BossTargetKind = "lane"
	BossTargetPosition     BossTargetKind = "position"
	BossTargetHalf         BossTargetKind = "half"
	BossTargetLevel        BossTargetKind = "level"
	BossTargetTrajectories BossTargetKind = "trajectories"
)

// BossAttack describes a committed attack in the shared stage machine.
// Times are authored in milliseconds; targets lock before active releases.
type BossAttack struct {
	ID                string
	Behavior          BossAttackBehavior
	Target            BossTargetKind
	TelegraphMS       int
	ActiveMS          int
	RecoveryMS        int
	Damage            int
	TargetCount       int
	ReleaseCount      int
	ReleaseIntervalMS int
	ProjectileSpeed   int
	ProjectileHeights []int
	TargetLevels      []int
}

// BossPhase gives the repeating attack order and required relays.
type BossPhase struct {
	Attacks []string
	Relays  []string
}

// BossDefinition adapts authored policy to the shared encounter stage machine.
type BossDefinition struct {
	Encounter    EncounterID
	Anchor       AnchorID
	Health       int
	Thresholds   [2]int
	TransitionMS int
	Attacks      []BossAttack
	Phases       []BossPhase
}

// Definition adapts a validated BossSpec to the shared encounter stage machine.
// Geometry, relay actions and recovery policies remain in the spec.
func (spec BossSpec) Definition(ctx context.Context) BossDefinition {
	defer mon.Task()(&ctx)(nil)

	definition := BossDefinition{Encounter: spec.ID, Anchor: spec.Anchor, Health: spec.Health,
		Thresholds: spec.Thresholds, TransitionMS: spec.TransitionMS}
	for _, attack := range spec.Attacks {
		definition.Attacks = append(definition.Attacks, BossAttack{ID: attack.ID, Behavior: attack.Behavior,
			Target: attack.Target, TelegraphMS: attack.TelegraphMS, ActiveMS: attack.ActiveMS,
			RecoveryMS: attack.Recovery.DurationMS, Damage: attack.Damage, TargetCount: 1,
			ReleaseCount: attack.ReleaseCount, ReleaseIntervalMS: attack.ReleaseIntervalMS,
			ProjectileSpeed: attack.ProjectileSpeed})
	}
	for _, phase := range spec.Phases {
		adapted := BossPhase{Attacks: slices.Clone(phase.Attacks)}
		for _, id := range phase.RequiredRelays {
			adapted.Relays = append(adapted.Relays, string(id))
		}
		definition.Phases = append(definition.Phases, adapted)
	}
	return definition
}
