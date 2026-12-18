// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

// BossStage is the authoritative protection and attack interval.
type BossStage string

const (
	// BossDormant protects the target before combat starts.
	BossDormant BossStage = "dormant"
	// BossTelegraph protects the target while an attack is warned and aimed.
	BossTelegraph BossStage = "telegraph"
	// BossActive protects the target during the committed attack.
	BossActive BossStage = "active"
	// BossRecovery follows the exposure policy and required relay guard.
	BossRecovery BossStage = "recovery"
	// BossTransition interrupts attacks between health phases.
	BossTransition BossStage = "transition"
	// BossPending stops combat until durable victory is acknowledged.
	BossPending BossStage = "pending"
	// BossDefeated is a durably acknowledged inactive encounter.
	BossDefeated BossStage = "defeated"
)

// BossHit reports presentation feedback, not a campaign event.
type BossHit struct {
	Source string
	Result string
	Damage int
}

// BossRelay exposes a marked physical relay's current-attempt state.
type BossRelay struct {
	ID       string
	Bounds   Rect
	Health   int
	Required bool
	meleeHit uint64
	Marker   content.PresentationID
}

// BossView describes attack geometry and pending or durable victory status.
// Targets lock exactly once at the end of the telegraph.
type BossView struct {
	Encounter     content.EncounterID
	Health        int
	Phase         int
	PhaseData     content.BossPhase
	AttackIndex   int
	Attack        content.BossAttack
	Stage         BossStage
	Elapsed       int
	Remaining     int
	Protected     bool
	LockedTargets []Vector
	Markers       []Vector
	Bounds        Rect
	Relays        []BossRelay
	StaggerTicks  int
	Hits          []BossHit
	Pending       *campaign.EncounterCandidate
	Confirmed     bool
	Danger        []Rect
	MaximumHealth int
	Body          content.BossBodyKind
	TargetObject  content.ObjectID
	Marker        content.PresentationID
	Barrier       content.BossAttackBehavior
	BarrierBounds Rect
	StateKey      content.StateKey
	Hazard        *HazardView
}

type bossState struct {
	spec         *content.BossSpec
	shots        []bossShot
	definition   content.BossDefinition
	bounds       Rect
	stage        BossStage
	health       int
	phase        int
	index        int
	elapsed      int
	locked       []Vector
	markers      []Vector
	relays       []BossRelay
	staggerUntil uint64
	staggered    bool
	recoveryMin  int
	recovery     uint64
	meleeHit     uint64
	hits         []BossHit
	pending      *campaign.EncounterCandidate
	prepared     *campaign.Snapshot
}

func cloneBoss(boss bossState) bossState {
	boss.shots = slices.Clone(boss.shots)
	boss.locked = slices.Clone(boss.locked)
	boss.markers = slices.Clone(boss.markers)
	boss.relays = slices.Clone(boss.relays)
	boss.hits = slices.Clone(boss.hits)
	if boss.pending != nil {
		candidate := *boss.pending
		boss.pending = &candidate
	}
	return boss
}

func (boss *bossState) attack() content.BossAttack {
	if boss.definition.Encounter == "" || boss.phase < 0 || boss.phase >= len(boss.definition.Phases) {
		return content.BossAttack{}
	}
	order := boss.definition.Phases[boss.phase].Attacks
	if boss.index < 0 || boss.index >= len(order) {
		return content.BossAttack{}
	}
	for _, attack := range boss.definition.Attacks {
		if attack.ID == order[boss.index] {
			attack.ProjectileHeights = slices.Clone(attack.ProjectileHeights)
			attack.TargetLevels = slices.Clone(attack.TargetLevels)
			return attack
		}
	}
	return content.BossAttack{}
}

func (boss *bossState) duration() int {
	attack := boss.attack()
	switch boss.stage {
	case BossTelegraph:
		return msTicks(attack.TelegraphMS)
	case BossActive:
		return msTicks(attack.ActiveMS)
	case BossRecovery:
		return max(msTicks(attack.RecoveryMS), boss.recoveryMin)
	case BossTransition:
		return msTicks(boss.definition.TransitionMS)
	}
	return 0
}

// Boss returns detached state; pending is not a confirmed victory.
func (world *World) Boss(ctx context.Context) BossView {
	defer mon.Task()(&ctx)(nil)
	if world == nil {
		return BossView{}
	}
	boss := cloneBoss(world.boss)
	stagger := 0
	if boss.staggerUntil > world.state.Tick {
		stagger = int(boss.staggerUntil - world.state.Tick)
	}
	var phase content.BossPhase
	if boss.phase >= 0 && boss.phase < len(boss.definition.Phases) {
		phase = boss.definition.Phases[boss.phase]
		phase.Attacks = slices.Clone(phase.Attacks)
		phase.Relays = slices.Clone(phase.Relays)
	}
	view := BossView{Encounter: boss.definition.Encounter, Health: boss.health, Phase: boss.phase + 1, PhaseData: phase, AttackIndex: boss.index, Attack: boss.attack(), Stage: boss.stage, Elapsed: boss.elapsed, Remaining: max(0, boss.duration()-boss.elapsed), Protected: !boss.exposed(), LockedTargets: boss.locked, Markers: boss.markers, Bounds: boss.bounds, Relays: boss.relays, StaggerTicks: stagger, Hits: boss.hits, Pending: boss.pending, Confirmed: boss.stage == BossDefeated, MaximumHealth: boss.definition.Health}
	if boss.spec != nil {
		boss.authoredView(&view)
	}
	return view
}

// StepBoss executes an authored encounter with ordinary combat and objects.
func (world *World) StepBoss(ctx context.Context, command ObjectCommand) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.boss.spec == nil {
		return fmt.Errorf("boss tick unavailable")
	}
	return world.stepAuthoredBoss(ctx, command)
}

func (world *World) stepBoss(ctx context.Context, command ObjectCommand) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.grid == nil || world.boss.spec == nil || world.boss.stage == BossPending {
		return fmt.Errorf("boss tick unavailable")
	}
	if world.boss.stage == BossDefeated {
		return world.StepObjects(ctx, command)
	}
	before, previous, motion, grid := cloneState(world.state), cloneState(world.previous), world.motion, world.grid
	combat, limbs, feces, objects, boss := cloneCombat(world.combat), cloneLimbs(world.limbs), cloneFeces(world.feces), cloneObjects(world.objects), cloneBoss(world.boss)
	defer func() {
		if err != nil {
			world.state, world.previous, world.motion, world.grid = before, previous, motion, grid
			world.combat, world.limbs, world.feces, world.objects, world.boss = combat, limbs, feces, objects, boss
		}
	}()
	world.boss.hits = nil
	priorAttack, priorAction := world.combat.attack, world.motion.action
	if world.boss.stage != BossDormant {
		collider := Collider{ID: world.boss.targetID(), Kind: ProjectileTarget, Bounds: world.boss.bounds}
		command.Feces.Limb.Targets = append(slices.Clone(command.Feces.Limb.Targets), collider)
		command.Feces.Targets = append(slices.Clone(command.Feces.Targets), FecesTarget{Collider: collider, Kind: FecesBoss, Exposed: world.boss.exposed(), Recovery: fmt.Sprint(world.boss.recovery)})
		for _, relay := range world.boss.relays {
			if !relay.Required || relay.Health <= 0 {
				continue
			}
			collider := Collider{ID: world.boss.relayTargetID(relay.ID), Kind: ProjectileTarget, Bounds: relay.Bounds}
			command.Feces.Limb.Targets = append(command.Feces.Limb.Targets, collider)
			command.Feces.Targets = append(command.Feces.Targets, FecesTarget{Collider: collider, Kind: FecesSource})
		}
	}
	if err = world.StepObjects(ctx, command); err != nil {
		return err
	}
	if world.boss.stage == BossDormant {
		if !world.protected(world.state.Player.Bounds) {
			world.boss.stage, world.boss.elapsed = BossTelegraph, 0
		}
		return nil
	}
	if err = world.resolveBossImpacts(ctx, priorAttack, priorAction); err != nil {
		return err
	}
	wasExposed := world.boss.exposed()
	if err = world.resolveBossRelays(ctx, priorAttack, priorAction); err != nil {
		return err
	}
	openedRecovery := !wasExposed && world.boss.exposed()
	if openedRecovery {
		world.boss.elapsed = 0
	}
	if world.boss.health == 0 {
		world.boss.stage = BossPending
		world.boss.pending = &campaign.EncounterCandidate{Completed: true, Encounter: world.boss.definition.Encounter}
		world.clearBossProjectiles()
		return nil
	}
	if world.boss.phase < 2 && world.boss.health <= world.boss.definition.Thresholds[world.boss.phase] && world.boss.stage != BossTransition {
		world.beginBossTransition()
		return nil
	}
	if !openedRecovery {
		world.advanceBoss()
	}
	return nil
}

// PrepareBoss binds the pending victory to one retry-safe proposal.
func (world *World) PrepareBoss(ctx context.Context, owner *campaign.Campaign, committed campaign.Snapshot, transition campaign.Transition) (_ campaign.Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.level == nil || owner == nil || world.boss.pending == nil || transition.Encounter != nil {
		return campaign.Snapshot{}, fmt.Errorf("no pending boss victory")
	}
	if !reflect.DeepEqual(committed.Data(ctx), world.level.committed.Data(ctx)) && (world.boss.prepared == nil || !reflect.DeepEqual(committed.Data(ctx), world.boss.prepared.Data(ctx))) {
		return campaign.Snapshot{}, fmt.Errorf("boss campaign revision mismatch")
	}
	candidate := *world.boss.pending
	transition.Encounter = &candidate
	proposal, err := owner.Prepare(ctx, committed, transition)
	if err != nil {
		return campaign.Snapshot{}, err
	}
	if world.boss.prepared != nil && !reflect.DeepEqual(world.boss.prepared.Data(ctx), proposal.Data(ctx)) {
		return campaign.Snapshot{}, fmt.Errorf("boss proposal differs from pending save")
	}
	world.boss.prepared = &proposal
	return proposal, nil
}

// AcknowledgeBoss publishes only the exact successfully saved proposal.
func (world *World) AcknowledgeBoss(ctx context.Context, owner *campaign.Campaign, result ServiceAcknowledgment) (err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.level == nil || owner == nil || world.boss.prepared == nil || world.boss.pending == nil || !result.Succeeded {
		return fmt.Errorf("boss save not acknowledged")
	}
	data := result.Snapshot.Data(ctx)
	if result.CampaignID == "" || result.CampaignID != data.CampaignID || result.Sequence == 0 || result.Sequence != data.OperationSequence || !reflect.DeepEqual(data, world.boss.prepared.Data(ctx)) {
		return fmt.Errorf("boss acknowledgment mismatch")
	}
	plan, err := owner.RestorePlan(ctx, result.Snapshot)
	if err != nil {
		return err
	}
	if !slices.Contains(plan.Defeated, world.boss.definition.Encounter) {
		return fmt.Errorf("boss absent from restoration plan")
	}
	before := world.copyEncounterWorld(ctx)
	local := *world.level
	before.level = &local
	defer func() {
		if err != nil {
			*world = *before
		}
	}()
	world.state.Defeated = slices.Clone(plan.Defeated)
	world.state.Anchor = plan.Anchor
	world.state.Routes = slices.Clone(plan.Routes)
	world.state.Receipts = nil
	for _, receipt := range plan.Receipts {
		world.state.Receipts = append(world.state.Receipts, receipt.Certification.Deed)
	}
	slices.Sort(world.state.Receipts)
	world.state.BossActive = false
	world.boss.stage, world.boss.pending, world.boss.prepared = BossDefeated, nil, nil
	world.level.committed = result.Snapshot
	world.service.committed = result.Snapshot
	return world.refreshLevelGates(ctx)
}
