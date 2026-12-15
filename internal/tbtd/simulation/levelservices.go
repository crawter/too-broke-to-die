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

// PrepareLevelService prepares the selected attempt action, or selects
// certification after a completed terminal hold with ready physical proof.
// Until this call succeeds, the same hold permits reset or abandonment instead.
// The caller retries the same transition identity until storage resolves it.
func (world *World) PrepareLevelService(ctx context.Context, transition campaign.Transition) (_ campaign.Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.level.prepared != nil {
		return campaign.Snapshot{}, fmt.Errorf("not an available level service")
	}
	before := copyService(world.service)
	defer func() {
		if err != nil {
			world.service = before
		}
	}()
	if world.service.attemptChange == nil && world.service.pending == nil {
		completed := slices.ContainsFunc(world.objects.events, func(event InteractionEvent) bool {
			return event.Kind == "completed" && event.Target == string(world.service.roles[content.RoleTerminal])
		})
		if !completed || !world.serviceReady() {
			return campaign.Snapshot{}, fmt.Errorf("hold the terminal with completed service evidence")
		}
		world.proposeServiceCertification(ctx)
	}
	return world.PrepareService(ctx, world.level.owner, world.level.committed, transition)
}

// AcknowledgeLevelService publishes an exact service save using the level's
// retained campaign binding. RF-12 proof still needs AckEvidenceSaved after
// this succeeds, with the identity recorded through MarkEvidenceProposed.
func (world *World) AcknowledgeLevelService(ctx context.Context, result ServiceAcknowledgment) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil {
		return fmt.Errorf("not a level service")
	}
	return world.AcknowledgeService(ctx, world.level.owner, world.level.manifest, nil, result)
}

// RequestRecoveryReset proposes an attempt reset at an authored safe point.
// Evidence and its binding remain untouched until exact acknowledgment.
func (world *World) RequestRecoveryReset(ctx context.Context, anchor content.AnchorID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() || world.motion.dead || !world.atLevelAnchor(anchor) {
		return fmt.Errorf("recovery reset unavailable")
	}
	allowed := false
	for _, recovery := range world.level.section.Recovery {
		allowed = allowed || (recovery.Anchor == anchor && overlaps(world.state.Player.Bounds, rectFromContent(recovery.Bounds)) && slices.Contains(recovery.Methods, content.RecoveryReset))
	}
	if !allowed || world.service.attempt.Deed == "" {
		return fmt.Errorf("no active attempt or declared reset")
	}
	if _, err = world.level.owner.Reset(ctx, world.level.committed); err != nil {
		return err
	}
	world.service.attemptChange = &campaign.AttemptChange{Action: campaign.AttemptReset, Deed: world.service.attempt.Deed}
	return nil
}

func (world *World) installLevelService(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	committed := world.level.committed
	world.service.committed = committed
	attempt, active := committed.ActiveAttempt()
	if !active {
		return nil
	}
	for _, task := range world.level.document.Tasks {
		if task.ID != attempt.Deed || task.Section != world.state.Encounter || task.Kind == content.TaskClosing {
			continue
		}
		var deed content.CampaignDeed
		for _, candidate := range world.level.manifest.Deeds(ctx) {
			if candidate.Deed.ID == task.ID {
				deed = candidate
				break
			}
		}
		if deed.Deed.ID == "" {
			return fmt.Errorf("missing level service %s", task.ID)
		}
		service := serviceState{deed: deed, attempt: attempt, status: ServiceActive, committed: committed,
			roles: make(map[content.ObjectRole]content.ObjectID), hazards: slices.Clone(world.level.section.Geometry.Hazards)}
		for _, binding := range task.Bindings {
			service.roles[binding.Role] = binding.Object
			if binding.Role != content.RoleTerminal {
				service.ticketObjects = append(service.ticketObjects, binding.Object)
			}
		}
		if task.Timed != nil {
			timed := *task.Timed
			service.timed = &timed
		}
		world.service = service
		world.feces.attempt = attempt
		return nil
	}
	return nil
}

func (world *World) levelLatchPlate(latch string) content.ObjectID {
	for _, task := range world.level.document.Tasks {
		if task.Section != world.state.Encounter || task.Following == nil || string(task.Following.Latch) != latch {
			continue
		}
		if task.ID != world.service.attempt.Deed || world.service.status != ServiceActive {
			return ""
		}
		return world.service.roles[content.RolePlate]
	}
	// An auxiliary plate route is not an escort and cannot start following.
	return world.levelGatePlate("")
}

func (world *World) levelLatchReady(latch string) bool {
	plateID := world.levelLatchPlate(latch)
	for _, object := range world.objects.items {
		if object.Kind == ObjectPlate && object.ID == string(plateID) && object.Active {
			if world.service.deed.Family == string(content.FamilyPassage) && world.service.roles[content.RolePlate] == plateID {
				return world.rescueWeighted()
			}
			return true
		}
	}
	return false
}

func (world *World) levelBusy() bool {
	return world.level.prepared != nil || world.level.exited || world.level.sealed ||
		world.service.pending != nil || world.service.prepared != nil || world.service.attemptChange != nil || world.boss.stage == BossPending
}

// PrepareLevelProgress binds observations, checkpoints or a level exit to one
// exact proposal. Scene inspection belongs to the caller; this method checks
// the physical exit/checkpoint boundary and the campaign checks its payload.
func (world *World) PrepareLevelProgress(ctx context.Context, transition campaign.Transition) (_ campaign.Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.service.pending != nil || world.service.prepared != nil || world.service.attemptChange != nil || world.level.exited || world.boss.stage == BossPending {
		return campaign.Snapshot{}, fmt.Errorf("level progress unavailable")
	}
	if transition.Attempt != nil || transition.Certification != nil || transition.Encounter != nil || (transition.Observation == nil && transition.LevelExit == nil && transition.Checkpoint == "") {
		return campaign.Snapshot{}, fmt.Errorf("not an inspection, checkpoint or exit")
	}
	if transition.LevelExit != nil {
		exit, exitErr := world.levelExitView(ctx)
		if exitErr != nil {
			return campaign.Snapshot{}, exitErr
		}
		if !exit.Ready || transition.LevelExit.Level != world.state.Location {
			return campaign.Snapshot{}, fmt.Errorf("level exit is not ready")
		}
	}
	if transition.Checkpoint != "" && !world.atLevelAnchor(transition.Checkpoint) {
		return campaign.Snapshot{}, fmt.Errorf("checkpoint is not reached")
	}
	proposal, err := world.level.owner.Prepare(ctx, world.level.committed, transition)
	if err != nil {
		return campaign.Snapshot{}, err
	}
	if world.level.prepared != nil && !reflect.DeepEqual(proposal.Data(ctx), world.level.prepared.Data(ctx)) {
		return campaign.Snapshot{}, fmt.Errorf("level proposal changed")
	}
	world.level.prepared = &proposal
	world.level.exitPending = transition.LevelExit != nil
	return proposal, nil
}

// AcknowledgeLevelProgress publishes only the exact successfully saved proposal.
// An exit leaves this world stopped; the caller constructs the saved destination.
func (world *World) AcknowledgeLevelProgress(ctx context.Context, result ServiceAcknowledgment) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.level.prepared == nil || !result.Succeeded {
		return fmt.Errorf("no successfully saved level proposal")
	}
	data := result.Snapshot.Data(ctx)
	if result.CampaignID == "" || result.CampaignID != data.CampaignID || result.Sequence == 0 || result.Sequence != data.OperationSequence || !reflect.DeepEqual(data, world.level.prepared.Data(ctx)) {
		return fmt.Errorf("level acknowledgment differs from proposal")
	}
	if err = world.level.owner.Validate(ctx, result.Snapshot); err != nil {
		return err
	}
	before := world.level.committed.Data(ctx)
	world.level.committed, world.service.committed = result.Snapshot, result.Snapshot
	world.level.prepared = nil
	world.level.exitPending = false
	world.level.sealed = data.SealedEnding != ""
	world.level.exited = data.Level != "" && data.Level != world.state.Location
	if !world.level.exited {
		if err = world.refreshLevelGates(ctx); err != nil {
			return err
		}
	}
	world.level.events = nil
	for _, observation := range data.Observations {
		found := slices.ContainsFunc(before.Observations, func(record campaign.ObservationRecord) bool { return record.ID == observation.ID })
		if !found {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerObservationRecorded, Section: world.state.Encounter, Observation: observation.ID})
		}
	}
	return nil
}

// levelSupplyHazards is measured by the enclosing service tick. Each marked
// lethal window can break the bound load's seal, independently of array order.
func (world *World) levelSupplyHazards(active []bool) {
	for i, hazard := range world.service.hazards {
		if !hazard.Lethal || i >= len(active) || !active[i] {
			continue
		}
		for _, object := range world.objects.items {
			if object.ID == string(world.service.roles[content.RoleTrolley]) && object.Ticket == world.service.attempt.Deed && overlaps(object.Bounds, rectFromContent(hazard.Bounds)) {
				world.service.sealBroken = true
				world.failService()
				return
			}
		}
	}
}

func (world *World) atLevelAnchor(id content.AnchorID) bool {
	for _, anchor := range world.level.document.Level.SafeAnchors {
		if anchor.ID == id && anchor.Encounter == world.state.Encounter {
			return targetDistance(world.state.Player.Bounds, Rect{X: anchor.X, Y: anchor.Y}) <= levelInteractionRange
		}
	}
	return false
}
