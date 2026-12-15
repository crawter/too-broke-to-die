// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

// LevelEvent is a transient scene trigger from one completed tick or publication.
// Region names the scene whose authored region was entered. Socket preserves
// left/right identity; neither a dialogue unit nor an event is persisted here.
type LevelEvent struct {
	Kind        content.SceneTriggerKind
	Section     content.EncounterID
	Region      string
	Object      content.ObjectID
	Socket      SocketID
	Receipt     content.DeedID
	Observation content.ObservationID
}

func (world *World) levelHazards() []HazardView {
	views := make([]HazardView, 0, len(world.encounter.hazards))
	for i, hazard := range world.encounter.hazards {
		view := HazardView{ID: fmt.Sprintf("hazard-%s-%02d", world.state.Encounter, i), Kind: "timed",
			Bounds: rectFromContent(hazard.Bounds), Waiting: rectFromContent(hazard.Waiting), Lethal: hazard.Lethal, Phase: HazardSafe}
		elapsed := world.encounter.elapsed - msTicks(hazard.OffsetMS)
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
		views = append(views, view)
	}
	return views
}

// StepLevel executes one deterministic section tick through the retained
// service, object, projectile, limb, combat and movement systems. Hazards are
// authoritative authored windows, never caller-supplied flags. It does not
// insert emergencies, auto-save, change sections or acknowledge proposals.
func (world *World) StepLevel(ctx context.Context, command ServiceCommand) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() || world.motion.dead {
		return fmt.Errorf("level tick unavailable")
	}
	if len(command.Hazards) != 0 || command.CrusherActive {
		return fmt.Errorf("level hazards are authoritative")
	}
	before := world.copyEncounterWorld(ctx)
	level := *world.level
	defer func() {
		if err != nil {
			*world = *before
			world.level = &level
		}
	}()
	world.level.events = nil
	stations := world.levelHazards()
	if world.service.attempt.Deed != "" {
		command.Hazards = make([]bool, len(stations))
		for i, station := range stations {
			command.Hazards[i] = station.Phase == HazardActive
			command.CrusherActive = command.CrusherActive || (station.Lethal && station.Phase == HazardActive)
		}
	}
	hits, err := world.predictHazardHits(ctx, command, stations)
	if err != nil {
		return err
	}
	command.Objects.Feces.Limb.Combat.Hits = append(slices.Clone(command.Objects.Feces.Limb.Combat.Hits), hits...)
	if world.boss.spec != nil && world.boss.stage != BossDefeated {
		err = world.StepBoss(ctx, command.Objects)
	} else {
		err = world.StepServices(ctx, command)
	}
	if err != nil {
		return err
	}
	world.encounter.elapsed++
	if world.motion.dead {
		world.service.following, world.service.waiting = false, false
		// A same-tick death cannot leave a certification candidate to publish.
		world.service.pending = nil
		if world.service.attempt.Deed != "" {
			world.failService()
		}
	}
	service := &world.service
	if service.status == ServiceActive && service.timed != nil && service.recorder && !service.camera && world.state.Tick-service.clockStart > uint64(service.timed.StampedTicks)+uint64(service.timed.ToleranceTicks) {
		world.failService()
	}
	if err = world.completeLatchedDepartures(ctx); err != nil {
		return err
	}
	world.collectLevelEvents(before.motion.limbs)
	return nil
}

// collectLevelEvents is measured by the enclosing level tick.
func (world *World) collectLevelEvents(attached LimbMask) {
	section := world.state.Encounter
	for _, event := range world.objects.events {
		if event.Kind == "completed" {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerInteractionCompleted, Section: section, Object: content.ObjectID(event.Target)})
		}
	}
	for _, socket := range []SocketID{SocketLeftArm, SocketRightArm, SocketLeftLeg, SocketRightLeg} {
		mask := socketMask(socket)
		if attached&mask != 0 && world.motion.limbs&mask == 0 {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerLimbRemoved, Section: section, Socket: socket})
		}
		if attached&mask == 0 && world.motion.limbs&mask != 0 {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerLimbReplaced, Section: section, Socket: socket})
		}
	}
	for _, event := range world.limbs.events {
		if event.Kind != "regenerated" {
			continue
		}
		for _, receipt := range world.state.Receipts {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerReceiptRegenerated, Section: section, Receipt: receipt})
		}
	}
	var regions []string
	for _, scene := range world.level.document.Scenes {
		trigger := scene.Trigger
		if trigger.Kind != content.TriggerRegionEntered || trigger.Section != section || trigger.Region == nil || !overlaps(world.state.Player.Bounds, rectFromContent(*trigger.Region)) {
			continue
		}
		regions = append(regions, scene.ID)
		if !slices.Contains(world.level.regions, scene.ID) {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerRegionEntered, Section: section, Region: scene.ID})
		}
	}
	world.level.regions = regions
}

// EnterSection follows an authored link only while its source region is reached
// and its prerequisites are committed. Unfinished local tickets stay in their
// section; loose limbs and physical room state remain available on returning.
func (world *World) EnterSection(ctx context.Context, destination content.EncounterID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() || world.motion.dead || world.state.ActiveTicket != "" || len(world.limbs.evidence) != 0 || world.motion.action != FreeAction {
		return fmt.Errorf("section link unavailable")
	}
	for _, link := range world.level.document.Level.Links {
		if link.From != world.state.Encounter || link.To != destination || !overlaps(world.state.Player.Bounds, rectFromContent(link.Region)) {
			continue
		}
		met, checkErr := world.level.owner.RequirementsMet(ctx, world.level.committed, link.Prerequisites)
		if checkErr != nil {
			return checkErr
		}
		if !met {
			return fmt.Errorf("section link prerequisites are not committed")
		}
		if err = world.checkDepartures(ctx, link.To); err != nil {
			return err
		}
		return world.enterLevelSection(ctx, link.Anchor)
	}
	return fmt.Errorf("section link is not reached")
}

func (world *World) enterLevelSection(ctx context.Context, anchor content.AnchorID) (err error) {
	defer mon.Task()(&ctx)(&err)

	fresh, err := buildLevelSection(ctx, world.level, anchor)
	if err != nil {
		return err
	}
	if cached := world.level.rooms[fresh.state.Encounter]; cached != nil {
		spawn := fresh.state.Player
		local := fresh.level
		fresh = cached.copyEncounterWorld(ctx)
		fresh.level, fresh.state.Player = local, spawn
		if err = fresh.refreshLevelGates(ctx); err != nil {
			return err
		}
		if err = fresh.syncLevelDepartures(ctx); err != nil {
			return err
		}
	}
	room := world.copyEncounterWorld(ctx)
	room.level = nil
	room.limbs.objects = slices.DeleteFunc(room.limbs.objects, func(limb LimbObject) bool { return limb.Carried })
	world.level.rooms[world.state.Encounter] = room
	localLimbs := slices.Clone(fresh.limbs.objects)
	fresh.limbs = cloneLimbs(world.limbs)
	fresh.limbs.objects = localLimbs
	for _, limb := range world.limbs.objects {
		if limb.Carried {
			limb.Position = Vector{X: centerX(fresh.state.Player.Bounds), Y: fresh.state.Player.Bounds.Y}
			fresh.limbs.objects = append(fresh.limbs.objects, limb)
		}
	}
	fresh.limbs.objects = slices.DeleteFunc(fresh.limbs.objects, func(limb LimbObject) bool {
		return limb.Generation != fresh.limbs.generation || socketMask(limb.Socket)&world.motion.limbs != 0
	})
	fresh.motion = world.motion
	fresh.motion.drop, fresh.motion.buffer = "", ""
	fresh.motion.lastGround, fresh.motion.hasGround = world.state.Tick, true
	fresh.state.Health, fresh.state.Limbs, fresh.state.Feces = world.state.Health, world.state.Limbs, world.state.Feces
	fresh.state.Tick = world.state.Tick
	fresh.state.Anchor = anchor
	fresh.state.Receipts = slices.Clone(world.state.Receipts)
	fresh.state.Defeated = slices.Clone(world.state.Defeated)
	fresh.service.committed = world.level.committed
	fresh.level.events = []LevelEvent{{Kind: content.TriggerSectionEntered, Section: fresh.state.Encounter}}
	fresh.previous = cloneState(fresh.state)
	*world = *fresh
	return nil
}

// RecoverLooseLimbs retrieves stranded loose objects to a declared safe anchor.
// It does not attach or regenerate limbs. Protected evidence refuses the whole
// operation; reset must instead go through its acknowledged attempt transition.
func (world *World) RecoverLooseLimbs(ctx context.Context, anchor content.AnchorID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() || world.motion.dead || !world.atLevelAnchor(anchor) {
		return fmt.Errorf("recovery point is not available")
	}
	allowed := false
	for _, recovery := range world.level.section.Recovery {
		allowed = allowed || (recovery.Anchor == anchor && overlaps(world.state.Player.Bounds, rectFromContent(recovery.Bounds)) && slices.Contains(recovery.Methods, content.RecoveryRetrieve))
	}
	if !allowed {
		return fmt.Errorf("safe retrieval is not declared")
	}
	world.captureLimbEvidence(ctx)
	if len(world.limbs.evidence) != 0 {
		world.limbs.invalid = RegenEvidenceUnsaved
		return fmt.Errorf("protected evidence requires an acknowledged attempt reset")
	}
	world.initLimbs()
	for i := range world.limbs.objects {
		limb := &world.limbs.objects[i]
		if limb.Carried || limb.Generation != world.limbs.generation {
			continue
		}
		limb.Position = Vector{X: centerX(world.state.Player.Bounds), Y: world.state.Player.Bounds.Y + Tolerance}
		limb.Airborne, limb.Damaging, limb.Bounced = false, false, false
		limb.Velocity, limb.ignored = Vector{}, ""
	}
	return nil
}

// RequestLevelService uses the world's frozen content and last acknowledged
// snapshot, so callers need neither template bays nor a second content binding.
func (world *World) RequestLevelService(ctx context.Context, action campaign.AttemptAction, id content.DeedID) (_ *campaign.Receipt, err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() {
		return nil, fmt.Errorf("level request unavailable")
	}
	return world.RequestService(ctx, world.level.owner, world.level.manifest, world.level.committed, action, id)
}
