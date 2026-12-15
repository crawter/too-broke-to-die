// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

// ServiceStatus describes transient work, not an acknowledged receipt.
type ServiceStatus string

const (
	// ServiceAvailable has met its prerequisites.
	ServiceAvailable ServiceStatus = "available"
	// ServiceBlocked has missing prerequisites.
	ServiceBlocked ServiceStatus = "blocked"
	// ServiceCertified is represented by an acknowledged receipt.
	ServiceCertified ServiceStatus = "certified"
	// ServiceActive is an accepted unfinished attempt.
	ServiceActive ServiceStatus = "active"
	// ServiceEvidenceReady permits a certification hold.
	ServiceEvidenceReady ServiceStatus = "evidence_ready"
	// ServiceFailed requires a reset before further work.
	ServiceFailed ServiceStatus = "attempt_failed"
	// ServicePending awaits a durable transition.
	ServicePending ServiceStatus = "pending"
)

// ServiceView is a detached description of one attempt, not a receipt.
type ServiceView struct {
	Deed              content.DeedID
	Attempt           uint64
	Family            string
	Title             string
	Status            ServiceStatus
	Objective         string
	Failure           string
	Invalid           string
	RecorderStarted   bool
	CameraInterrupted bool
	CameraFouled      bool
	PaddleLatched     bool
	BypassClosed      bool
	FuseTripped       bool
	SealBroken        bool
	AdultFollowing    bool
	AdultWaiting      bool
	AdultInRefuge     bool
	MeasuredTicks     int
	StampedTicks      int
	ToleranceTicks    int
	Receipt           *campaign.Receipt
}

type serviceState struct {
	deed                             content.CampaignDeed
	attempt                          campaign.Attempt
	roles                            map[content.ObjectRole]content.ObjectID
	ticketObjects                    []content.ObjectID
	hazards                          []content.BayHazard
	status                           ServiceStatus
	invalid                          string
	recorder, camera, paddle, bypass bool
	fouled, fuseTripped, sealBroken  bool
	following, waiting, refuge       bool
	waitIndex                        int
	pending                          *campaign.CertificationCandidate
	prepared                         *campaign.Snapshot
	attemptChange                    *campaign.AttemptChange
	committed                        campaign.Snapshot
	lastReceipt                      *campaign.Receipt
	timed                            *content.TimedTolerance
	clockStart                       uint64
	measured                         int
}

func copyService(state serviceState) serviceState {
	roles := make(map[content.ObjectRole]content.ObjectID, len(state.roles))
	for role, id := range state.roles {
		roles[role] = id
	}
	state.roles = roles
	state.ticketObjects = slices.Clone(state.ticketObjects)
	state.hazards = slices.Clone(state.hazards)
	if state.pending != nil {
		candidate := *state.pending
		candidate.Event.EvidenceObjects = slices.Clone(candidate.Event.EvidenceObjects)
		state.pending = &candidate
	}
	if state.attemptChange != nil {
		change := *state.attemptChange
		state.attemptChange = &change
	}
	if state.lastReceipt != nil {
		receipt := *state.lastReceipt
		receipt.Certification.EvidenceObjects = slices.Clone(receipt.Certification.EvidenceObjects)
		state.lastReceipt = &receipt
	}
	return state
}

// ServiceView reports current evidence and an actionable next objective.
func (world *World) ServiceView(ctx context.Context) ServiceView {
	defer mon.Task()(&ctx)(nil)
	if world == nil || world.service.attempt.Deed == "" {
		return ServiceView{}
	}
	s := copyService(world.service)
	status := s.status
	if status == ServiceActive && world.serviceReady() {
		status = ServiceEvidenceReady
	}
	failure := ""
	if status == ServiceFailed {
		failure = s.deed.Failure
	}
	invalid := s.invalid
	if invalid == "" {
		invalid = world.objects.invalid
	}
	stamped, tolerance := 0, 0
	if s.timed != nil {
		stamped, tolerance = s.timed.StampedTicks, s.timed.ToleranceTicks
	}
	return ServiceView{MeasuredTicks: s.measured, StampedTicks: stamped, ToleranceTicks: tolerance, Deed: s.attempt.Deed, Attempt: s.attempt.Number, Family: s.deed.Family, Title: s.deed.Title, Status: status, Objective: world.serviceObjective(), Failure: failure, Invalid: invalid, RecorderStarted: s.recorder, CameraInterrupted: s.camera, CameraFouled: s.fouled, PaddleLatched: s.paddle, BypassClosed: s.bypass, FuseTripped: s.fuseTripped, SealBroken: s.sealBroken, AdultFollowing: s.following, AdultWaiting: s.waiting, AdultInRefuge: s.refuge, Receipt: s.lastReceipt}
}

// ServiceTicketView combines authored information with committed state.
type ServiceTicketView struct {
	Service ServiceView
	Missing []string
	Receipt *campaign.Receipt
}

// ServiceTicket reports a ticket without accepting it or creating a receipt.
func (world *World) ServiceTicket(ctx context.Context, owner *campaign.Campaign, manifest *content.Campaign, committed campaign.Snapshot, id content.DeedID) (_ ServiceTicketView, err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || owner == nil || manifest == nil {
		return ServiceTicketView{}, fmt.Errorf("missing service catalogue")
	}
	if err = owner.Validate(ctx, committed); err != nil {
		return ServiceTicketView{}, err
	}
	var deed content.CampaignDeed
	for _, item := range manifest.Deeds(ctx) {
		if item.Deed.ID == id && item.Family != "END" {
			deed = item
			break
		}
	}
	if deed.Deed.ID == "" {
		return ServiceTicketView{}, fmt.Errorf("unknown service %s", id)
	}
	result := ServiceTicketView{Service: ServiceView{Deed: id, Family: deed.Family, Title: deed.Title, Objective: deed.Evidence}}
	for _, receipt := range committed.Data(ctx).Receipts {
		if receipt.Certification.Deed == id {
			result.Service.Status = ServiceCertified
			result.Service.Attempt = receipt.Certification.Attempt
			result.Receipt = &receipt
			return result, nil
		}
	}
	attempt, active := committed.ActiveAttempt()
	if active && attempt.Deed == id {
		result.Service.Status, result.Service.Attempt = ServiceActive, attempt.Number
		if world.service.attempt.Deed == id && world.service.attempt.Number == attempt.Number {
			result.Service = world.ServiceView(ctx)
		}
		return result, nil
	}
	result.Missing, err = owner.MissingDeed(ctx, committed, id)
	if err != nil {
		return ServiceTicketView{}, err
	}
	if len(result.Missing) != 0 || active {
		result.Service.Status = ServiceBlocked
		if active {
			result.Missing = append(result.Missing, "active:"+string(attempt.Deed))
		}
	} else {
		result.Service.Status = ServiceAvailable
	}
	return result, nil
}

func (world *World) serviceReady() bool {
	s := &world.service
	if s.status != ServiceActive {
		return false
	}
	switch s.deed.Family {
	case "SUP":
		return world.supplyReady()
	case "RES":
		return s.refuge
	case "UTL":
		return s.paddle && s.bypass
	case "PRV":
		return s.recorder && s.camera
	}
	return false
}

func (world *World) serviceObjective() string {
	s := &world.service
	if s.status == ServiceFailed {
		return "Reset Request: " + s.deed.Failure
	}
	if s.status == ServicePending {
		return "saving certification"
	}
	if s.status == ServiceCertified {
		return "show the committed receipt"
	}
	if world.serviceReady() {
		return "hold certification terminal"
	}
	switch s.deed.Family {
	case "SUP":
		return "push the sealed trolley to the receiving pad"
	case "RES":
		if !world.rescueGateLatched() {
			return "weight the plate and latch the gate"
		}
		if !s.following {
			return "ask the named adult to follow"
		}
		if s.waiting {
			return "clear the hazard and release the waiting adult"
		}
		return "guide the named adult to refuge"
	case "UTL":
		if !s.paddle {
			return "throw a limb into the marked paddle"
		}
		return "close the bypass switch"
	case "PRV":
		if !s.recorder {
			return "start the evidence recorder"
		}
		return "hit the marked camera with a tally weight"
	}
	return ""
}

func (world *World) servicePrompts() {
	s := &world.service
	for i := range world.objects.interactions {
		target := &world.objects.interactions[i]
		if s.deed.Family == "RES" && target.ID == string(s.roles[content.RoleLatch]) {
			target.Reason = ""
			if !world.rescueWeighted() {
				target.Reason = "requires_crate_or_settled_limb"
			}
		}
		if target.ID == string(s.roles[content.RoleTerminal]) {
			// The public terminal offers reset and abandonment as well as proof.
			target.Prerequisite = world.serviceObjective()
			target.Reason = ""
		}
	}
}

// ServiceCommand supplies an ordinary object tick and authored hazard states.
type ServiceCommand struct {
	Objects       ObjectCommand
	CrusherActive bool
	Hazards       []bool
}

// StepServices advances physical work. Pending proposals freeze the attempt.
func (world *World) StepServices(ctx context.Context, command ServiceCommand) (err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.grid == nil {
		return fmt.Errorf("invalid service world")
	}
	if world.service.pending != nil || world.service.attemptChange != nil || world.service.prepared != nil {
		return fmt.Errorf("service transition awaiting commit or restoration")
	}
	if len(command.Hazards) != 0 && len(command.Hazards) != len(world.service.hazards) {
		return fmt.Errorf("invalid hazard state count")
	}
	before := copyService(world.service)
	objects := cloneObjects(world.objects)
	state, previous, motion := cloneState(world.state), cloneState(world.previous), world.motion
	combat, limbs, feces := cloneCombat(world.combat), cloneLimbs(world.limbs), cloneFeces(world.feces)
	defer func() {
		if err != nil {
			world.service, world.objects = before, objects
			world.state, world.previous, world.motion = state, previous, motion
			world.combat, world.limbs, world.feces = combat, limbs, feces
		}
	}()
	world.service.invalid = ""
	world.servicePrompts()
	player := &command.Objects.Feces.Limb.Combat.Player
	catwalkPush := world.trolleyCatwalkPush(player.Move)
	if catwalkPush {
		run, _, _ := legSpeeds(world.motion.limbs)
		if run > 100 {
			player.Move *= 100 / run
		}
		world.state.Player.Velocity.X = math.Max(-100, math.Min(100, world.state.Player.Velocity.X))
	}
	if err = world.StepObjects(ctx, command.Objects); err != nil {
		return err
	}
	if catwalkPush && world.motion.action == FreeAction && world.state.Player.Support == state.Player.Support && world.state.Player.Bounds.Y == state.Player.Bounds.Y {
		if err = world.moveCatwalkTrolley(ctx, world.state.Player.Bounds.X-state.Player.Bounds.X); err != nil {
			return err
		}
	}
	if world.service.attempt.Deed == "" || (world.service.status != ServiceActive && world.service.status != ServiceCertified) {
		return nil
	}
	world.serviceObjects(ctx, command)
	world.servicePrompts()
	return nil
}

func (world *World) serviceObjects(ctx context.Context, command ServiceCommand) {
	defer mon.Task()(&ctx)(nil)
	s := &world.service
	for _, event := range world.objects.events {
		if event.Kind == "completed" {
			world.serviceInteraction(ctx, event.Target, command.Hazards)
		}
		if s.deed.Family == "UTL" && event.Kind == "paddle_latched" && event.Target == string(s.roles[content.RolePaddle]) {
			s.paddle = true
		}
	}
	if s.status == ServiceActive && s.deed.Family == "PRV" {
		world.privacyImpacts()
	}
	if s.status == ServiceActive && s.deed.Family == "SUP" && command.CrusherActive {
		world.levelSupplyHazards(command.Hazards)
	}
	if s.status == ServiceActive && s.deed.Family == "RES" {
		world.advanceRescue(command.Hazards)
	}
}

func (world *World) serviceInteraction(ctx context.Context, target string, hazards []bool) {
	defer mon.Task()(&ctx)(nil)
	s := &world.service
	if s.status == ServiceCertified && target == string(s.roles[content.RoleTerminal]) {
		for _, receipt := range s.committed.Data(ctx).Receipts {
			if receipt.Certification.Deed == s.attempt.Deed {
				s.lastReceipt = &receipt
				return
			}
		}
	}
	if s.status != ServiceActive {
		return
	}
	if target == string(s.roles[content.RoleTerminal]) {
		if !world.serviceReady() {
			s.invalid = "service_evidence_incomplete"
		}
		return
	}
	switch s.deed.Family {
	case "UTL":
		world.utilityInteraction(target)
	case "PRV":
		if target == string(s.roles[content.RoleRecorder]) && !s.recorder {
			s.recorder = true
			s.clockStart = world.state.Tick
		}
	case "RES":
		world.rescueInteraction(target, hazards)
	}
}

func (world *World) proposeServiceCertification(ctx context.Context) {
	defer mon.Task()(&ctx)(nil)
	s := &world.service
	s.pending = &campaign.CertificationCandidate{Completed: true, Event: campaign.Certification{Deed: s.attempt.Deed, Attempt: s.attempt.Number, Evidence: s.deed.Evidence, EvidenceObjects: slices.Clone(s.ticketObjects), Trigger: s.deed.Trigger, Terminal: s.roles[content.RoleTerminal], HoldMilliseconds: s.deed.Deed.HoldMilliseconds, MeasuredTicks: s.measured}}
	s.status = ServicePending
	s.following, s.waiting = false, false
}

func (world *World) failService() {
	world.service.status = ServiceFailed
	world.service.following, world.service.waiting = false, false
}

// PrepareService binds pending proof or an attempt change to an exact proposal.
func (world *World) PrepareService(ctx context.Context, owner *campaign.Campaign, committed campaign.Snapshot, transition campaign.Transition) (_ campaign.Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || owner == nil || (world.service.pending == nil && world.service.attemptChange == nil) || transition.Certification != nil || transition.Attempt != nil {
		return campaign.Snapshot{}, fmt.Errorf("no pending service transition")
	}
	if !reflect.DeepEqual(committed.Data(ctx), world.service.committed.Data(ctx)) && (world.service.prepared == nil || !reflect.DeepEqual(committed.Data(ctx), world.service.prepared.Data(ctx))) {
		return campaign.Snapshot{}, fmt.Errorf("service transition uses a different committed snapshot")
	}
	if world.service.pending != nil {
		copy := copyService(world.service)
		transition.Certification = copy.pending
	} else {
		change := *world.service.attemptChange
		transition.Attempt = &change
	}
	data := committed.Data(ctx)
	if world.service.attemptChange == nil && (data.LatestOperation == nil || transition.Sequence != data.OperationSequence) {
		attempt, active := committed.ActiveAttempt()
		if !active || attempt.Deed != world.service.attempt.Deed || attempt.Number != world.service.attempt.Number {
			return campaign.Snapshot{}, fmt.Errorf("service attempt changed")
		}
	}
	proposed, err := owner.Prepare(ctx, committed, transition)
	if err != nil {
		return campaign.Snapshot{}, err
	}
	if world.service.prepared != nil && !reflect.DeepEqual(world.service.prepared.Data(ctx), proposed.Data(ctx)) {
		return campaign.Snapshot{}, fmt.Errorf("service proposal changed")
	}
	world.service.prepared = &proposed
	return proposed, nil
}

// RequestService selects a ticket after a protected console hold.
// A certified ticket returns its committed receipt without creating an event.
func (world *World) RequestService(ctx context.Context, owner *campaign.Campaign, manifest *content.Campaign, committed campaign.Snapshot, action campaign.AttemptAction, id content.DeedID) (_ *campaign.Receipt, err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.level == nil || owner == nil || manifest == nil || world.service.pending != nil || world.service.attemptChange != nil {
		return nil, fmt.Errorf("service request unavailable")
	}
	if err = owner.Validate(ctx, committed); err != nil {
		return nil, err
	}
	if len(world.limbs.evidence) != 0 && world.service.status == ServiceCertified && action == campaign.AttemptAccept && id != world.service.attempt.Deed {
		return nil, fmt.Errorf("previous proof acknowledgment is unresolved")
	}
	if !reflect.DeepEqual(world.service.committed.Data(ctx), committed.Data(ctx)) {
		return nil, fmt.Errorf("service request uses a different committed snapshot")
	}
	console := false
	for _, event := range world.objects.events {
		if event.Kind != "completed" {
			continue
		}
		for _, entity := range world.state.Entities {
			if string(entity.ID) == event.Target && entity.Protected && (entity.Role == content.RoleConsole || entity.Role == content.RoleTerminal) {
				console = true
			}
		}
	}
	if !console {
		return nil, fmt.Errorf("hold a protected service console")
	}
	var selected content.CampaignDeed
	for _, deed := range manifest.Deeds(ctx) {
		if deed.Deed.ID == id && deed.Family != "END" {
			selected = deed
			break
		}
	}
	if selected.Deed.ID == "" {
		return nil, fmt.Errorf("unknown service ticket %s", id)
	}
	if selected.Deed.Encounter != world.state.Encounter {
		return nil, fmt.Errorf("%w: ticket is not in this section", campaign.ErrBlocked)
	}
	switch action {
	case campaign.AttemptAccept:
		for _, receipt := range committed.Data(ctx).Receipts {
			if receipt.Certification.Deed == id {
				world.service.lastReceipt = &receipt
				result := receipt
				result.Certification.EvidenceObjects = slices.Clone(receipt.Certification.EvidenceObjects)
				return &result, nil
			}
		}
		if active, exists := committed.ActiveAttempt(); exists && active.Deed == id {
			return nil, nil
		}
		_, err = owner.Accept(ctx, committed, id)
	case campaign.AttemptReset, campaign.AttemptAbandon:
		attempt, active := committed.ActiveAttempt()
		if !active || attempt.Deed != id {
			return nil, fmt.Errorf("wrong active request")
		}
		if action == campaign.AttemptReset {
			_, err = owner.Reset(ctx, committed)
		} else {
			_, err = owner.Abandon(ctx, committed)
		}
	default:
		return nil, fmt.Errorf("invalid request action")
	}
	if err != nil {
		return nil, err
	}
	world.service.attemptChange = &campaign.AttemptChange{Action: action, Deed: id}
	return nil, nil
}

// ServiceAcknowledgment is supplied by storage; failed or ambiguous saves
// have Succeeded false and cannot publish a proposal.
type ServiceAcknowledgment struct {
	Succeeded  bool
	CampaignID string
	Sequence   uint64
	Snapshot   campaign.Snapshot
}

// AcknowledgeService publishes only the exact successfully saved proposal.
func (world *World) AcknowledgeService(ctx context.Context, owner *campaign.Campaign, result ServiceAcknowledgment) (err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.level == nil || owner == nil || world.service.prepared == nil || !result.Succeeded {
		return fmt.Errorf("no successfully saved service proposal")
	}
	committed := result.Snapshot
	data := committed.Data(ctx)
	if result.CampaignID == "" || result.CampaignID != data.CampaignID || result.Sequence == 0 || result.Sequence != data.OperationSequence || !reflect.DeepEqual(world.service.prepared.Data(ctx), data) {
		return fmt.Errorf("service acknowledgment differs from proposal")
	}
	if err = owner.Validate(ctx, committed); err != nil {
		return err
	}
	if world.service.attemptChange != nil {
		return world.acknowledgeAttempt(ctx, committed)
	}
	plan, err := owner.RestorePlan(ctx, committed)
	if err != nil {
		return err
	}
	world.state.Anchor = plan.Anchor
	world.state.Routes = slices.Clone(plan.Routes)
	world.state.Defeated = slices.Clone(plan.Defeated)
	world.state.Receipts = nil
	for _, receipt := range plan.Receipts {
		world.state.Receipts = append(world.state.Receipts, receipt.Certification.Deed)
	}
	slices.Sort(world.state.Receipts)
	if world.service.pending != nil {
		id := world.service.attempt.Deed
		world.state.ActiveTicket, world.state.Objective = "", ""
		world.service.status = ServiceCertified
		for _, receipt := range data.Receipts {
			if receipt.Certification.Deed == id {
				world.service.lastReceipt = &receipt
				break
			}
		}
	}
	world.service.pending, world.service.prepared = nil, nil
	world.service.committed = committed
	world.level.events = nil
	before := world.level.committed.Data(ctx)
	for _, receipt := range data.Receipts {
		if !slices.ContainsFunc(before.Receipts, func(existing campaign.Receipt) bool { return existing.Certification.Deed == receipt.Certification.Deed }) {
			world.level.events = append(world.level.events, LevelEvent{Kind: content.TriggerReceiptCommitted, Section: world.state.Encounter, Receipt: receipt.Certification.Deed})
		}
	}
	world.level.committed = committed
	world.level.sealed = data.SealedEnding != ""
	return world.refreshLevelGates(ctx)
}

func (world *World) acknowledgeAttempt(ctx context.Context, committed campaign.Snapshot) (err error) {
	defer mon.Task()(&ctx)(&err)
	level := *world.level
	level.committed = committed
	fresh, err := buildLevelSection(ctx, &level, world.state.Anchor)
	if err != nil {
		return err
	}
	if fresh.state.Encounter != world.state.Encounter {
		return fmt.Errorf("request does not belong to the current section")
	}
	// Retire live attacks but keep spent ammunition and recoverable limbs.
	// A protected limb returns to safety only with its saved attempt change.
	safe := Vector{X: centerX(fresh.state.Player.Bounds), Y: fresh.state.Player.Bounds.Y}
	fresh.state.Player = world.state.Player
	fresh.state.Health, fresh.state.Limbs, fresh.state.Feces = world.state.Health, world.state.Limbs, world.state.Feces
	fresh.state.Tick, fresh.state.Mode = world.state.Tick, world.state.Mode
	fresh.motion = world.motion
	fresh.motion.buffer = ""
	if fresh.motion.action == AttackAction || fresh.motion.action == InteractionAction || fresh.motion.action == RemovalAction {
		fresh.motion.action = FreeAction
		fresh.motion.actionUntil = 0
	}
	fresh.limbs = cloneLimbs(world.limbs)
	fresh.limbs.channel = limbChannel{}
	fresh.limbs.regenDue = false
	fresh.level.events = nil
	fresh.limbs.evidence = nil
	fresh.limbs.proposal = ""
	fresh.limbs.savedAttempt = campaign.Attempt{}
	fresh.limbs.invalid = ""
	fresh.limbs.throw = limbThrow{}
	fresh.limbs.throwPending = ""
	for i := range fresh.limbs.objects {
		limb := &fresh.limbs.objects[i]
		if limb.Carried {
			continue
		}
		retire := limb.Airborne || limb.Damaging || world.limbEvidenceProtected(limb.ID)
		for _, object := range fresh.objects.items {
			if object.Kind == ObjectPlate && limb.Position.X >= object.Bounds.X && limb.Position.X <= object.Bounds.X+object.Bounds.Width && limb.Position.Y >= object.Bounds.Y && limb.Position.Y <= object.Bounds.Y+object.Bounds.Height {
				retire = true
			}
		}
		if retire {
			limb.Position, limb.Velocity = safe, Vector{}
			limb.Airborne, limb.Damaging = false, false
			limb.ignored = ""
		}
	}
	fresh.feces.smears = slices.Clone(world.feces.smears)
	fresh.feces.pickups = slices.Clone(world.feces.pickups)
	// Reset props must not materialize around a player at a public terminal.
	for i := range fresh.objects.items {
		object := &fresh.objects.items[i]
		if objectBlocks(*object) && overlaps(object.Bounds, fresh.state.Player.Bounds) {
			object.Restoring = true
		}
	}
	fresh.syncObjectPlatforms()
	fresh.previous = cloneState(fresh.state)
	*world = *fresh
	return nil
}

// ServiceReceipt reads an existing receipt from validated committed progress.
func (world *World) ServiceReceipt(ctx context.Context, owner *campaign.Campaign, committed campaign.Snapshot, id content.DeedID) (_ *campaign.Receipt, err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || owner == nil {
		return nil, fmt.Errorf("missing campaign")
	}
	if err = owner.Validate(ctx, committed); err != nil {
		return nil, err
	}
	for _, receipt := range committed.Data(ctx).Receipts {
		if receipt.Certification.Deed == id {
			return &receipt, nil
		}
	}
	return nil, nil
}
