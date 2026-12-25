// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"
	"slices"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

const (
	levelRemoveChannelTicks = 42

	levelReplaceChannelTicks = 48

	levelRegenerateChannelTicks = 180

	rejectionPrerequisiteUncommitted simulation.LimbRejectionCode = "prerequisite_uncommitted"
)

func (service *Service) levelFrameView(ctx context.Context) (_ FrameView, err error) {
	defer mon.Task()(&ctx)(&err)

	data := FrameViewData{State: service.policy.State(), Save: service.save, Error: service.failure, Candidates: slices.Clone(service.candidates), BothRevisionsInvalid: service.bothRevisionsInvalid, RestorationReady: service.restorationReady, Confirmation: service.confirmation, Notice: service.notice, NoticeKey: service.noticeKey, NoticeKind: service.noticeKind, NoticeEvent: service.noticeEvent, ExitRequested: service.exit, Events: service.events}
	switch service.confirmation {
	case "return_checkpoint", "reset_request", "abandon_request":
		data.Warning = "Uncertified attempt work will reset. Saved receipts and checkpoints remain."
	case "quit_to_title":
		data.Warning = "Live position and uncertified work will reset. Saved receipts and checkpoints remain."
	case "new_game":
		data.Warning = fmt.Sprintf("Start a separate campaign? Saved receipts: %d.", service.committed.Credits())
		if service.confirmationTarget == "unknown_campaign" {
			data.Warning = "Start a separate campaign? Existing saved progress is unknown."
		}
	}
	if data.State == StateTitle {
		data.TitleLoading = !service.titleInspected || (service.pending != nil && service.pending.label == string(InspectActive))
		data.TitleUnavailable = service.titleUnavailable
		data.TitleEmpty = !data.TitleLoading && !data.TitleUnavailable && service.id == ""
	}
	if service.pending != nil {
		data.Pending = PendingEvent{Operation: service.pending.request.Data().Operation, Label: service.pending.label}
		data.Slow = service.pending.inFlight && service.pending.elapsed >= 5*time.Second
	} else if service.blocked != "" {
		data.Pending.Label = service.blocked
	}
	if data.State == StateError {
		if service.blocked != "" {
			data.Choices = []RecoveryChoice{ReloadSaved, ExitUnsaved}
		} else if service.pending != nil && service.pending.request.Data().Kind == CommitProgress {
			data.Choices = []RecoveryChoice{RetrySave, ReloadSaved, ExitUnsaved}
		} else if service.recoveryLoadFailed() {
			if len(service.candidates) > 0 {
				data.Choices = append(data.Choices, ChooseOlder)
			}
			data.Choices = append(data.Choices, NewCampaign, ExitGame)
		} else {
			data.Choices = []RecoveryChoice{ExitGame}
		}
	}
	if service.world != nil {
		if err = service.levelWorldView(ctx, &data); err != nil {
			return FrameView{}, err
		}
	}
	switch service.save {
	case SavePending:
		data.StateKeys = append(data.StateKeys, content.StatePending)
	case SaveError:
		data.StateKeys = append(data.StateKeys, content.StateFailed)
	case SaveConfirmed:
		data.StateKeys = append(data.StateKeys, content.StateSaved)
	case SaveNone:
	}
	if service.levels.current != nil {
		scene := service.levels.current
		unit := scene.Units[service.levels.unit]
		data.Scene = SceneView{ID: scene.ID, Unit: unit.ID, Observation: scene.Observation, Kind: unit.Kind, Evidence: unit.Evidence, Perceiver: unit.Perceiver, Paused: true, CanSkip: scene.Observation == "" || service.observationRecorded(ctx, scene.Observation), Replay: service.levels.rereading}
		data.ObjectiveKey = content.ObjectiveInspect
		data.Texts = append(data.Texts, TextView{ID: unit.Text, Kind: unit.Kind, Speaker: unit.Speaker, Perceiver: unit.Perceiver, Evidence: unit.Evidence})
	}
	data.ObjectiveID, data.Player.ObjectiveKey = content.PresentationID(data.ObjectiveKey), data.ObjectiveKey
	data.StateKeys = uniqueStateKeys(data.StateKeys)
	data.Player.StateKeys = slices.Clone(data.StateKeys)
	if err = service.resolveLevelText(ctx, &data); err != nil {
		return FrameView{}, err
	}
	view, err := NewFrameView(ctx, data, service.committed, service.id, service.revision)
	if err != nil {
		return FrameView{}, err
	}
	for i, receipt := range service.committed.Data(ctx).Receipts {
		row := &view.data.Progress.Receipts[i]
		row.TextID = content.PresentationID(receipt.Certification.Trigger)
		for _, target := range []struct {
			id content.PresentationID

			value *string
		}{
			{id: receipt.TitleID, value: &row.Title},
			{id: content.PresentationID(receipt.InstitutionName), value: &row.InstitutionName},
			{id: row.TextID, value: &row.Text},
		} {
			entry, exists := service.levels.text.Entry(string(target.id))
			if !exists {
				return FrameView{}, fmt.Errorf("%w: receipt text %s", content.ErrMissingReference, target.id)
			}
			*target.value, err = service.timedReceiptText(ctx, target.id, entry.Text)
			if err != nil {
				return FrameView{}, err
			}
		}
	}
	// The first level may be implicit even when a ticket has saved an anchor.
	if service.id != "" && (view.data.Progress.Anchor == "" || view.data.Progress.Level == "") {
		plan, planErr := service.campaign.RestorePlan(ctx, service.committed)
		if planErr != nil {
			return FrameView{}, planErr
		}
		view.data.Progress.Anchor, view.data.Progress.Level = plan.Anchor, plan.Location
	}
	return view, nil
}

func (service *Service) levelWorldView(ctx context.Context, data *FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = service.bindBossArena(ctx); err != nil {
		return err
	}
	view, err := service.world.LevelView(ctx)
	if err != nil {
		return err
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return err
	}
	previous, state := service.world.Snapshot(ctx).Data(ctx)
	status, limbs := service.world.PlayerStatus(), service.world.LimbView(ctx)
	combat := service.world.CombatView(ctx)
	data.ObjectiveKey = view.ObjectiveKey
	key := view.StateKey
	if service.committed.Data(ctx).SealedEnding != "" {
		key = content.StateSealed
	}
	data.StateKeys = append(data.StateKeys, key)
	data.World = WorldView{Location: view.Level, Encounter: view.Section, Generation: service.worldGeneration, Tick: state.Tick, Fraction: service.policy.game.Fraction(), TutorialStrapReleased: service.levels.tutorialStrapReleased}
	data.Player = PlayerView{Health: state.Health, Feces: state.Feces, Immune: status.OrdinaryImmune, Facing: status.Facing, Grounded: state.Player.Support != "", Velocity: Point{X: state.Player.Velocity.X, Y: state.Player.Velocity.Y}, Limbs: [4]bool{status.Limbs&simulation.LeftArm != 0, status.Limbs&simulation.RightArm != 0, status.Limbs&simulation.LeftLeg != 0, status.Limbs&simulation.RightLeg != 0}, SelectedSocket: string(limbs.Selected), Channel: limbs.Channel, AttackPhase: string(combat.Attack.Phase), AttackStart: combat.Attack.Start, AttackReleased: combat.Attack.Released, SelectedPayload: "feces"}
	data.Player.LimbGeneration = limbs.Generation
	data.Player.RegrownLimbs = [4]bool{limbs.Regrown&simulation.LeftArm != 0, limbs.Regrown&simulation.RightArm != 0, limbs.Regrown&simulation.LeftLeg != 0, limbs.Regrown&simulation.RightLeg != 0}
	switch status.Action {
	case simulation.HurtAction:
		data.Player.Action = "hurt"
	case simulation.DeathAction:
		data.Player.Action = "dead"
	case simulation.EvadeAction:
		data.Player.Action = "evade"
	case simulation.RemovalAction:
		data.Player.Action = "remove"
	case simulation.InteractionAction:
		data.Player.Action = "interact"
	case simulation.AttackAction:
		data.Player.Action = "melee"
		if combat.Attack.Throw {
			data.Player.Action = "throw"
		}
	}
	if limbs.LimbPayload {
		for _, limb := range limbs.Objects {
			if limb.ID == limbs.Carried {
				data.Player.SelectedPayload = string(limb.Socket)
			}
		}
	}
	if duration := map[string]float64{"remove": levelRemoveChannelTicks, "replace": levelReplaceChannelTicks, "regenerate": levelRegenerateChannelTicks}[limbs.Channel]; duration > 0 {
		data.Player.ChannelProgress = max(0, min(1, 1-float64(limbs.Remaining)/duration))
	}
	interaction := service.world.InteractionView(ctx)
	if data.Player.Channel == "" && interaction.Progress > 0 && interaction.Duration > 0 {
		data.Player.Channel, data.Player.ChannelProgress = "interact", min(1, float64(interaction.Progress)/float64(interaction.Duration))
	}
	for _, task := range document.Tasks {
		if task.Kind != content.TaskClosing || task.Section != view.Section {
			continue
		}
		data.ObjectiveKey = task.Objective
		met, checkErr := service.campaign.RequirementsMet(ctx, service.committed, task.Prerequisites)
		if checkErr != nil {
			return checkErr
		}
		if !met && interaction.Found {
			data.Player.RejectionCode = rejectionPrerequisiteUncommitted
			data.Player.RejectionKey = content.RejectionPrerequisite
			data.Player.RejectionID = content.PresentationID(content.RejectionPrerequisite)
		}
	}
	serviceView := service.world.ServiceView(ctx)
	data.Tracked, data.ServiceStatus = serviceView.Deed, string(serviceView.Status)
	switch serviceView.Status {
	case simulation.ServiceEvidenceReady:
		data.StateKeys = append(data.StateKeys, content.StateEvidenceReady)
	case simulation.ServiceFailed:
		data.StateKeys = append(data.StateKeys, content.StateFailed)
	case simulation.ServiceCertified:
		data.StateKeys = append(data.StateKeys, content.StateSaved)
	}
	if len(view.Evidence) > 0 {
		data.StateKeys = append(data.StateKeys, content.StateProtected)
	}
	reasons := []string{string(limbs.Invalid), combat.InvalidAction, interaction.Invalid, serviceView.Invalid, service.world.FecesView(ctx).Invalid}
	if limbs.Invalid == simulation.RegenEvidenceUnsaved {
		reasons = []string{string(limbs.Invalid)}
	}
	for _, reason := range reasons {
		if reason == "" {
			continue
		}
		data.Player.RejectionCode = simulation.LimbRejectionCode(reason)
		data.Player.RejectionKey = levelRejectionKey(reason)
		data.Player.RejectionID = content.PresentationID(data.Player.RejectionKey)
		break
	}
	body, old := state.Player.Bounds, previous.Player.Bounds
	data.Entities = append(data.Entities, EntityView{ID: "player", Kind: "player", X: body.X + body.Width/2, Y: body.Y, PreviousX: old.X + old.Width/2, PreviousY: old.Y, Width: body.Width, Height: body.Height, Facing: status.Facing})
	for _, entity := range state.Entities {
		if slices.ContainsFunc(combat.Enemies, func(enemy simulation.Enemy) bool { return enemy.ID == string(entity.ID) }) {
			continue
		}
		for _, actor := range view.Actors {
			if actor.Actor == entity.ID {
				entity.Position = actor.Position
			}
		}
		data.Entities = append(data.Entities, EntityView{ID: string(entity.ID), Kind: string(entity.Role), X: entity.Position.X, Y: entity.Position.Y, PreviousX: entity.Position.X, PreviousY: entity.Position.Y})
	}
	objects := service.world.Objects(ctx)
	for _, limb := range limbs.Objects {
		state := LimbResting
		if limb.Carried {
			state = LimbCarried
		} else if limb.Airborne {
			state = LimbInFlight
		} else if slices.ContainsFunc(objects, limb.SeatedOn) {
			state = LimbSeated
		}
		data.Entities = append(data.Entities, EntityView{ID: limb.ID, Kind: "limb", Variant: string(limb.Socket), State: string(state), X: limb.Position.X, Y: limb.Position.Y, PreviousX: limb.Position.X, PreviousY: limb.Position.Y})
	}
	for _, pickup := range combat.Pickups {
		if !pickup.Collected {
			data.World.Markers = append(data.World.Markers, WorldMarker{ID: pickup.ID, Kind: "pickup", Key: content.StateActive, Bounds: worldRect(pickup.Bounds)})
		}
	}
	projectiles := make([]EntityView, 0, len(combat.Projectiles))
	for _, projectile := range combat.Projectiles {
		variant := "enemy:ranged"
		if projectile.PlayerOwned {
			variant = "player:feces"
		}
		projectiles = append(projectiles, EntityView{ID: projectile.ID, Kind: "projectile", Variant: variant, X: projectile.Position.X, Y: projectile.Position.Y, PreviousX: projectile.Position.X, PreviousY: projectile.Position.Y})
	}
	if service.bossArena != nil {
		for _, projectile := range service.bossArena.View(ctx).Projectiles {
			projectiles = append(projectiles, EntityView{ID: projectile.ID, Kind: "projectile", Variant: "arena:" + projectile.Attack, X: projectile.Position.X, Y: projectile.Position.Y, PreviousX: projectile.Position.X, PreviousY: projectile.Position.Y})
		}
	}
	for _, projectile := range projectiles {
		data.Entities = append(data.Entities, projectile)
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: projectile.ID, Kind: "projectile", Key: content.StateActive, Bounds: WorldRect{X: projectile.X, Y: projectile.Y}})
	}
	for _, section := range document.Level.Sections {
		if section.ID != view.Section {
			continue
		}
		data.World.Terrain = append(data.World.Terrain, contentWorldRect(section.Geometry.Floor))
		for _, rect := range append(section.Geometry.Solids, section.Geometry.OneWay...) {
			data.World.Terrain = append(data.World.Terrain, contentWorldRect(rect))
		}
	}
	for _, object := range document.Level.Objects {
		if object.Section != view.Section {
			continue
		}
		if object.Role == content.RoleActor && !slices.ContainsFunc(state.Entities, func(entity simulation.Entity) bool { return entity.ID == object.ID }) {
			continue
		}
		key := object.State
		if key == "" {
			key = content.StateWaiting
		}
		bounds := contentWorldRect(object.Bounds)
		for _, live := range objects {
			if live.ID == string(object.ID) {
				bounds = worldRect(live.Bounds)
				if live.Active || live.Latched {
					key = content.StateActive
					if object.Role == content.RoleGate {
						key = content.StateExposed
					}
				}
				break
			}
		}
		if interaction.Found && interaction.Target.ID == string(object.ID) && interaction.Progress > 0 {
			switch object.Role {
			case content.RoleTerminal, content.RoleRefill, content.RoleSwitch, content.RoleLatch:
				key = content.StateActive
			}
		}
		for _, task := range document.Tasks {
			if task.ID != serviceView.Deed || task.Section != view.Section {
				continue
			}
			switch object.Role {
			case content.RoleCamera:
				if serviceView.CameraInterrupted {
					key = content.StateActive
				}
			case content.RoleRecorder:
				if serviceView.RecorderStarted {
					key = content.StateActive
				}
			case content.RolePaddle:
				if serviceView.PaddleLatched {
					key = content.StateActive
				}
			case content.RoleCrate, content.RoleTrolley, content.RolePad:
				if serviceView.Status == simulation.ServiceEvidenceReady || serviceView.Status == simulation.ServiceCertified {
					key = content.StateActive
				}
			}
		}
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: string(object.ID) + ":object", Kind: "object", Key: key, TextID: object.Presentation, Bounds: bounds})
	}
	if interaction.Found {
		key := content.StateActive
		if interaction.Invalid != "" {
			key = content.StateProtected
		}
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: interaction.Target.ID + ":interact", Kind: "interact", Key: key, Bounds: worldRect(interaction.Target.Bounds)})
	}
	for _, gate := range view.Gates {
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: string(gate.Object), Kind: "gate", Key: gate.Key, Bounds: worldRect(gate.Bounds)})
	}
	for _, recovery := range view.Recovery {
		key := content.StateRefuge
		if recovery.Protected {
			key = content.StateProtected
		}
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: string(recovery.Anchor), Kind: "recovery", Key: key, Bounds: worldRect(recovery.Bounds)})
	}
	for _, evidence := range view.Evidence {
		marker := WorldMarker{ID: evidence.Limb, Kind: "evidence", Key: evidence.Key}
		for _, holder := range objects {
			if holder.ID == string(evidence.Holder) {
				marker.Bounds = worldRect(holder.Bounds)
			}
		}
		data.World.Markers = append(data.World.Markers, marker)
	}
	for _, actor := range view.Actors {
		var presentation content.PresentationID
		for _, object := range document.Level.Objects {
			if object.ID == actor.Actor {
				presentation = object.Presentation
				break
			}
		}
		key := actor.Key
		if actor.Incapacitated {
			key = content.StateFailed
		}
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: string(actor.Actor), Kind: "actor", Key: key, TextID: presentation, Bounds: WorldRect{X: actor.Position.X, Y: actor.Position.Y}})
	}
	for _, hazard := range service.world.Hazards(ctx) {
		key := content.StateWaiting
		switch hazard.Phase {
		case simulation.HazardWarning:
			key = content.StateTelegraph
		case simulation.HazardActive:
			key = content.StateActive
		}
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: hazard.ID, Kind: "hazard", Key: key, Bounds: worldRect(hazard.Bounds)})
	}
	for _, enemy := range combat.Enemies {
		box := enemy.Body.Bounds
		data.Entities = append(data.Entities, EntityView{ID: enemy.ID, Kind: "enemy", X: box.X + box.Width/2, Y: box.Y, PreviousX: box.X + box.Width/2, PreviousY: box.Y, Width: box.Width, Height: box.Height, Facing: enemy.Facing})
		if marker, visible := enemyWarning(enemy, state.Tick); visible {
			data.World.Markers = append(data.World.Markers, marker)
		}
		distracted, immune := service.world.Distraction(enemy.ID)
		if distracted || immune {
			kind, key := "actor", content.StateRecovery
			if immune {
				kind, key = "immune", content.StateProtected
			}
			data.World.Markers = append(data.World.Markers, WorldMarker{ID: enemy.ID + ":distraction", Kind: kind, Key: key, Bounds: worldRect(box)})
		}
	}
	if data.State == StatePause || data.State == StateLedger {
		if err = service.levelTickets(ctx, data); err != nil {
			return err
		}
	}
	if err = service.levelControls(ctx, data, document, view); err != nil {
		return err
	}
	if boss := service.world.Boss(ctx); boss.Encounter != "" {
		key := content.StateProtected
		if !boss.Protected && boss.Stage == simulation.BossRecovery {
			key = content.StateExposed
		}
		if boss.Pending != nil {
			key = content.StatePending
		}
		if boss.Confirmed {
			key = content.StateDefeated
		}
		data.Boss = BossView{ID: boss.Encounter, Health: boss.Health, MaximumHealth: boss.MaximumHealth, Phase: boss.Phase, Protected: key == content.StateProtected, Telegraph: boss.Stage == simulation.BossTelegraph}
		for i, danger := range boss.Danger {
			if boss.Stage != simulation.BossTelegraph && boss.Stage != simulation.BossActive {
				break
			}
			dangerKey := content.StateTelegraph
			if boss.Stage == simulation.BossActive {
				dangerKey = content.StateActive
			}
			data.World.Markers = append(data.World.Markers, WorldMarker{ID: fmt.Sprintf("%s:danger:%d", boss.Encounter, i), Kind: "danger", Key: dangerKey, Bounds: worldRect(danger)})
		}
		for _, relay := range boss.Relays {
			relayKey := content.StateDefeated
			if relay.Required && relay.Health > 0 {
				relayKey = content.StateProtected
			}
			bounds := worldRect(relay.Bounds)
			data.Boss.Relays = append(data.Boss.Relays, BossRelayView{ID: relay.ID, Bounds: bounds, Health: relay.Health, Required: relay.Required})
			data.World.Markers = append(data.World.Markers, WorldMarker{ID: relay.ID, Kind: "relay", Key: relayKey, Bounds: bounds})
		}
		spec, exists, specErr := service.world.LevelBoss(ctx)
		if specErr != nil {
			return specErr
		}
		if exists {
			data.Boss.Thresholds = slices.Clone(spec.Thresholds[:])
		}
		if boss.Barrier == content.BossRestraintBarrier {
			data.World.Markers = append(data.World.Markers, WorldMarker{ID: string(boss.Encounter) + ":restraint", Kind: "restraint", Key: content.StateProtected, Bounds: worldRect(boss.BarrierBounds)})
		}
		data.World.Markers = append(data.World.Markers, WorldMarker{ID: string(boss.Encounter), Kind: "boss", Key: key, State: string(boss.StateKey), TextID: boss.Marker, Bounds: worldRect(boss.Bounds)})
	}
	return service.levelAim(ctx, data)
}

func (service *Service) levelTickets(ctx context.Context, data *FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	for _, deed := range service.manifest.Deeds(ctx) {
		row := TicketView{Deed: deed.Deed.ID, StateKey: content.StateWaiting, Status: string(simulation.ServiceAvailable)}
		if deed.Family == string(content.FamilyClosing) {
			row.Missing, err = service.campaign.MissingDeed(ctx, service.committed, deed.Deed.ID)
			if err != nil {
				return err
			}
			if len(row.Missing) > 0 {
				row.Status, row.StateKey = string(simulation.ServiceBlocked), content.StateProtected
			}
			if service.committed.Data(ctx).Active == deed.Deed.ID {
				row.Status, row.StateKey = string(simulation.ServiceActive), content.StateActive
			}
			if service.committed.Data(ctx).SealedEnding != "" {
				row.Status, row.StateKey = string(simulation.ServiceCertified), content.StateSaved
			}
		} else {
			ticket, ticketErr := service.world.ServiceTicket(ctx, service.campaign, service.manifest, service.committed, deed.Deed.ID)
			if ticketErr != nil {
				return ticketErr
			}
			row.Status, row.Missing = string(ticket.Service.Status), ticket.Missing
			switch ticket.Service.Status {
			case simulation.ServiceBlocked:
				row.StateKey = content.StateProtected
			case simulation.ServiceActive:
				row.StateKey = content.StateActive
			case simulation.ServiceEvidenceReady:
				row.StateKey = content.StateEvidenceReady
			case simulation.ServicePending:
				row.StateKey = content.StatePending
			case simulation.ServiceFailed:
				row.StateKey = content.StateFailed
			case simulation.ServiceCertified:
				row.StateKey = content.StateSaved
			}
		}
		data.Tickets = append(data.Tickets, row)
	}
	return nil
}

// uniqueStateKeys is measured by the frame publication boundary.
func uniqueStateKeys(keys []content.StateKey) []content.StateKey {
	result := make([]content.StateKey, 0, len(keys))
	for _, key := range keys {
		if !slices.Contains(result, key) {
			result = append(result, key)
		}
	}
	return result
}

func contentWorldRect(rect content.Rect) WorldRect {
	return WorldRect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}
}

func levelRejectionKey(reason string) content.RejectionKey {
	switch reason {
	case string(simulation.RegenEvidenceUnsaved):
		return content.RejectionRegenEvidence
	case "no_missing_limbs":
		return "TXT-REASON-REGEN"
	case "requires_stationary_ground", "requires_grounded":
		return "TXT-REASON-GROUNDED"
	case "cannot_remove":
		return "TXT-REASON-REMOVE"
	case "cannot_replace":
		return "TXT-REASON-REPLACE"
	case "throw_requires_arm", "reattach_or_regenerate_arm":
		return "TXT-REASON-ARM"
	case "cannot_throw_limb":
		return "TXT-REASON-THROW-LIMB"
	case "throw_empty":
		return "TXT-HUD-EMPTY"
	case "refill_at_marked_station", "cannot_refill":
		return "TXT-REASON-REFILL"
	case "requires_weighted_plate", "requires_crate_or_settled_limb":
		return "TXT-REASON-PLATE"
	case "area_threatened":
		return "TXT-REASON-THREAT"
	case "push_with_movement":
		return "TXT-REASON-PUSH"
	case "latch_gate_before_following":
		return "TXT-REASON-RES-LATCH"
	case "wait_for_hazard":
		return "TXT-REASON-RES-WAIT"
	case "reset_failed_request":
		return "TXT-REASON-RESET"
	case "invalid_camera_target":
		return "TXT-FAIL-TARGET"
	case "service_evidence_incomplete":
		return "TXT-REASON-EVIDENCE"
	case string(rejectionPrerequisiteUncommitted):
		return content.RejectionPrerequisite
	default:
		return "TXT-REASON-BUSY"
	}
}

func (service *Service) resolveLevelText(ctx context.Context, data *FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	objectives, rejections := []content.ObjectiveKey{}, []content.RejectionKey{}
	if data.ObjectiveKey != "" {
		objectives = append(objectives, data.ObjectiveKey)
	}
	if data.Player.RejectionKey != "" {
		rejections = append(rejections, data.Player.RejectionKey)
	}
	if err = service.levels.text.ValidateKeys(ctx, objectives, rejections, data.StateKeys); err != nil {
		return err
	}
	for _, ticket := range data.Tickets {
		if err = service.levels.text.ValidateKeys(ctx, nil, nil, []content.StateKey{ticket.StateKey}); err != nil {
			return err
		}
	}
	for i := range data.World.Markers {
		marker := &data.World.Markers[i]
		if err = service.levels.text.ValidateKeys(ctx, nil, nil, []content.StateKey{marker.Key}); err != nil {
			return err
		}
		if marker.TextID == "" {
			marker.TextID = content.PresentationID(marker.Key)
		}
		entry, exists := service.levels.text.Entry(string(marker.TextID))
		if !exists {
			return fmt.Errorf("%w: marker text %s", content.ErrMissingReference, marker.TextID)
		}
		marker.Label = entry.Text
	}
	for i := range data.Texts {
		text := &data.Texts[i]
		entry, exists := service.levels.text.Entry(string(text.ID))
		if !exists {
			return fmt.Errorf("%w: text %s", content.ErrMissingReference, text.ID)
		}
		text.Text, err = service.timedReceiptText(ctx, text.ID, entry.Text)
		if err != nil {
			return err
		}
	}
	return nil
}
