// Copyright (C) 2026 crawter
// All rights reserved.

package content

const (
	BossHookSweep        BossAttackBehavior = "hook-sweep"
	BossThrownWeight     BossAttackBehavior = "thrown-weight"
	BossRestraintBarrier BossAttackBehavior = "restraint-barrier"
	BossPoweredSweep     BossAttackBehavior = "powered-sweep"
	BossFloorBarrier     BossAttackBehavior = "floor-barrier"
	BossRangedAttack     BossAttackBehavior = "ranged"
	BossZoneAttack       BossAttackBehavior = "zone"
)

// BossBodyKind distinguishes a person from powered equipment without binding art.
type BossBodyKind string

const (
	BossBodyActor     BossBodyKind = "actor"
	BossBodyEquipment BossBodyKind = "equipment"
)

// BossTargetLock specifies when an attack stops tracking its target.
type BossTargetLock string

const (
	BossLockTelegraphEnd BossTargetLock = "telegraph-end"
)

// BossExposure specifies whether recovery permits damage to the boss target.
type BossExposure string

const (
	BossProtected BossExposure = "protected"
	BossExposed   BossExposure = "exposed"
)

// BossAttackOrder selects ordered repetition or alternation of learned attacks.
type BossAttackOrder string

const (
	BossRepeat    BossAttackOrder = "repeat"
	BossAlternate BossAttackOrder = "alternate"
)

// RelayAction selects a retained physical target action; distraction is not one.
type RelayAction string

const (
	RelayMelee      RelayAction = "melee"
	RelayProjectile RelayAction = "projectile"
	RelayThrownLimb RelayAction = "thrown-limb"
)

// BossThresholdPolicy ends an attack immediately when a health threshold is crossed.
type BossThresholdPolicy string

const (
	BossInterruptAttack BossThresholdPolicy = "interrupt-attack"
)

// BossVictoryPolicy stops combat at zero health, publishes only an exact saved
// victory, and restores that committed identity as defeated.
type BossVictoryPolicy string

const (
	BossVictoryExactSave BossVictoryPolicy = "exact-save"
)

// BossSpec is content/data/bosses/<boss-id>.json, not an executable stage machine.
// The two descending health thresholds separate exactly three phases.
// VictoryKey equals ID. Outside exposed recovery the target is protected.
type BossSpec struct {
	SchemaVersion   int                 `json:"schema_version"`
	ID              EncounterID         `json:"id"`
	Level           LocationID          `json:"level"`
	Section         EncounterID         `json:"section"`
	Anchor          AnchorID            `json:"anchor"`
	Name            PresentationID      `json:"name"`
	Body            BossBodyKind        `json:"body"`
	TargetObject    ObjectID            `json:"target_object"`
	VictoryKey      EncounterID         `json:"victory_key"`
	Victory         BossVictoryPolicy   `json:"victory"`
	Prerequisites   []Prerequisite      `json:"prerequisites"`
	Health          int                 `json:"health"`
	Thresholds      [2]int              `json:"thresholds"`
	ThresholdPolicy BossThresholdPolicy `json:"threshold_policy"`
	TransitionMS    int                 `json:"transition_ms"`
	TargetLock      BossTargetLock      `json:"target_lock"`
	Guard           BossExposure        `json:"guard"`
	Attacks         []BossAttackSpec    `json:"attacks"`
	Relays          []BossRelaySpec     `json:"relays"`
	Phases          [3]BossPhaseSpec    `json:"phases"`
}

// BossAttackSpec selects a retained attack primitive and its marked envelope.
// Target is sampled once at TargetLock, before any release. Repeated releases
// share that target. Hazard supplies optional marked floor/zone timing.
type BossAttackSpec struct {
	ID                string             `json:"id"`
	Behavior          BossAttackBehavior `json:"behavior"`
	Target            BossTargetKind     `json:"target"`
	Marker            PresentationID     `json:"marker"`
	Bounds            Rect               `json:"bounds"`
	TelegraphMS       int                `json:"telegraph_ms"`
	ActiveMS          int                `json:"active_ms"`
	Damage            int                `json:"damage"`
	ProjectileSpeed   int                `json:"projectile_speed,omitempty"`
	ReleaseCount      int                `json:"release_count"`
	ReleaseIntervalMS int                `json:"release_interval_ms,omitempty"`
	Hazard            *BayHazard         `json:"hazard,omitempty"`
	Recovery          BossRecoverySpec   `json:"recovery"`
}

// BossRecoverySpec exposes the target only after all required relays are disabled.
// DurationMS is the exposed opportunity, not permission to bypass a live relay.
type BossRecoverySpec struct {
	DurationMS     int          `json:"duration_ms"`
	Exposure       BossExposure `json:"exposure"`
	RequiredRelays []ObjectID   `json:"required_relays"`
}

// BossRelaySpec binds a marked physical target. Only Actions damage it;
// distraction alone can never disable a relay or expose the boss.
type BossRelaySpec struct {
	Object  ObjectID       `json:"object"`
	Health  int            `json:"health"`
	Marker  PresentationID `json:"marker"`
	Actions []RelayAction  `json:"actions"`
}

// BossPhaseSpec repeats its attack sequence; alternate cycles the learned pair.
// Barrier selects a restraint primitive, never an additional boss or minigame.
// RequiredRelays gates every exposed recovery during this phase.
type BossPhaseSpec struct {
	Attacks        []string           `json:"attacks"`
	Order          BossAttackOrder    `json:"order"`
	Barrier        BossAttackBehavior `json:"barrier,omitempty"`
	RequiredRelays []ObjectID         `json:"required_relays"`
}
