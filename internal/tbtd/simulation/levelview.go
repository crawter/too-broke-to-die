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

// RouteGateView describes a gate opened by acknowledged prerequisites only.
type RouteGateView struct {
	Object content.ObjectID
	Bounds Rect
	Open   bool
	Key    content.StateKey
}

// LevelExitView describes the physical exit, not completed scene inspections.
// Ready permits the session to propose its inspected observations atomically
// with the checkpoint. Pending is not an acknowledged exit.
type LevelExitView struct {
	Checkpoint  content.CheckpointID
	NextLevel   content.LocationID
	NextAnchor  content.AnchorID
	Bounds      Rect
	Interaction content.ObjectID
	Reached     bool
	Ready       bool
	Pending     bool
	Exited      bool
}

// RecoveryView advertises authored recovery methods without bypassing RF-12.
type RecoveryView struct {
	Anchor    content.AnchorID
	Bounds    Rect
	Methods   []content.RecoveryMethod
	Available bool
	Protected bool
}

// PlacementView distinguishes authored placements from active Passage following.
type PlacementView struct {
	Actor         content.ObjectID
	Position      Vector
	State         content.PlacementState
	Destination   content.AnchorID
	Departed      bool
	Incapacitated bool
	Key           content.StateKey
}

// FollowingView binds following to its active attempt, actor and latched gate.
type FollowingView struct {
	Attempt   campaign.Attempt
	Actor     content.ObjectID
	Gate      content.ObjectID
	Latched   bool
	Following bool
	Waiting   bool
	InRefuge  bool
}

// EvidenceView is transient RF-12 protection; it is never persisted.
type EvidenceView struct {
	Attempt campaign.Attempt
	Limb    string
	Holder  content.ObjectID
	Key     content.StateKey
}

// BossRoomView is the data binding consumed by the encounter executor.
type BossRoomView struct {
	ID        content.EncounterID
	Target    content.ObjectID
	Bounds    Rect
	Ready     bool
	Committed bool
}

// LevelView is detached semantic state for a level-bound session.
type LevelView struct {
	Level        content.LocationID
	Section      content.EncounterID
	ObjectiveKey content.ObjectiveKey
	StateKey     content.StateKey
	Features     []content.BayFeature
	Events       []LevelEvent
	Gates        []RouteGateView
	Exit         LevelExitView
	Recovery     []RecoveryView
	Actors       []PlacementView
	Following    FollowingView
	Evidence     []EvidenceView
	BossRoom     BossRoomView
}

// LevelView publishes physical and committed state, never proposed receipts.
func (world *World) LevelView(ctx context.Context) (_ LevelView, err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil {
		return LevelView{}, fmt.Errorf("not a level world")
	}
	view := LevelView{Level: world.state.Location, Section: world.state.Encounter,
		ObjectiveKey: world.level.document.Level.Goal, StateKey: content.StateActive,
		Features: slices.Clone(world.level.section.Geometry.Features), Events: slices.Clone(world.level.events)}
	for _, task := range world.level.document.Tasks {
		if task.ID == world.state.ActiveTicket {
			view.ObjectiveKey = task.Objective
		}
	}
	if world.levelBusy() {
		view.StateKey = content.StatePending
	}
	if world.level.exited {
		view.StateKey = content.StateSaved
	}
	if world.level.sealed {
		view.StateKey = content.StateSealed
	}
	for _, gate := range world.level.section.Gates {
		open := slices.Contains(world.state.Routes, content.GateID(gate.Object))
		key := content.StateWaiting
		if open {
			key = content.StateSaved
		}
		view.Gates = append(view.Gates, RouteGateView{Object: gate.Object, Bounds: rectFromContent(gate.Bounds), Open: open, Key: key})
	}
	view.Exit, err = world.levelExitView(ctx)
	if err != nil {
		return LevelView{}, err
	}
	for _, recovery := range world.level.section.Recovery {
		view.Recovery = append(view.Recovery, RecoveryView{Anchor: recovery.Anchor, Bounds: rectFromContent(recovery.Bounds),
			Methods: slices.Clone(recovery.Methods), Protected: len(world.limbs.evidence) != 0,
			Available: !world.levelBusy() && !world.motion.dead && world.atLevelAnchor(recovery.Anchor) && overlaps(world.state.Player.Bounds, rectFromContent(recovery.Bounds))})
	}
	for _, source := range world.level.document.Level.Sections {
		for _, placement := range source.Placements {
			if world.levelActorAwaitingArrival(placement.Actor) && !slices.Contains(world.level.departed, placement.Actor) {
				continue
			}
			departed := slices.Contains(world.level.departed, placement.Actor)
			actor := PlacementView{Actor: placement.Actor, Position: Vector{X: placement.Position.X, Y: placement.Position.Y},
				State: placement.State, Destination: placement.Destination, Departed: departed, Key: content.StateWaiting}
			if placement.State == content.PlacementDeparting {
				actor.Key = content.StateDeparting
			}
			present := source.ID == world.state.Encounter && !departed
			if departed {
				for _, anchor := range world.level.document.Level.SafeAnchors {
					if anchor.ID == placement.Destination && anchor.Encounter == world.state.Encounter {
						present = true
						actor.Position, actor.Key = Vector{X: anchor.X, Y: anchor.Y}, content.StateWaiting
					}
				}
			}
			if !present {
				continue
			}
			for _, entity := range world.state.Entities {
				if entity.ID == placement.Actor {
					actor.Position = entity.Position
				}
			}
			for _, civilian := range world.combat.civilians {
				if civilian.ID == string(placement.Actor) {
					actor.Position = Vector{X: centerX(civilian.Bounds), Y: civilian.Bounds.Y}
					actor.Incapacitated = civilian.Incapacitated
				}
			}
			if world.service.roles[content.RoleActor] == placement.Actor {
				if world.service.following {
					actor.Key = content.StateFollowing
				}
				if world.service.waiting {
					actor.Key = content.StateWaiting
				}
				if world.service.refuge {
					actor.Key = content.StateRefuge
				}
			}
			view.Actors = append(view.Actors, actor)
		}
	}
	if world.service.deed.Family == string(content.FamilyPassage) {
		view.Following = FollowingView{Attempt: evidenceAttempt(world.service.attempt), Actor: world.service.roles[content.RoleActor], Gate: world.service.roles[content.RoleGate],
			Latched: world.rescueGateLatched(), Following: world.service.following, Waiting: world.service.waiting, InRefuge: world.service.refuge}
	}
	for _, evidence := range world.limbs.evidence {
		view.Evidence = append(view.Evidence, EvidenceView{Attempt: evidence.attempt, Limb: evidence.limb, Holder: evidence.holder, Key: content.StateProtected})
	}
	boss, exists, err := world.LevelBoss(ctx)
	if err != nil {
		return LevelView{}, err
	}
	if exists {
		ready, checkErr := world.level.owner.RequirementsMet(ctx, world.level.committed, boss.Prerequisites)
		if checkErr != nil {
			return LevelView{}, checkErr
		}
		view.BossRoom = BossRoomView{ID: boss.ID, Target: boss.TargetObject, Ready: ready, Committed: slices.Contains(world.state.Defeated, boss.ID)}
		for _, object := range world.level.document.Level.Objects {
			if object.ID == boss.TargetObject {
				view.BossRoom.Bounds = rectFromContent(object.Bounds)
			}
		}
	}
	return view, nil
}

func (world *World) levelExitView(ctx context.Context) (_ LevelExitView, err error) {
	defer mon.Task()(&ctx)(&err)

	exit := world.level.document.Level.Exit
	view := LevelExitView{Checkpoint: exit.Checkpoint, NextLevel: exit.NextLevel, NextAnchor: exit.NextAnchor, Bounds: rectFromContent(exit.Region),
		Interaction: exit.Interaction, Pending: world.level.prepared != nil && world.level.exitPending, Exited: world.level.exited}
	view.Reached = exit.Section == world.state.Encounter && overlaps(world.state.Player.Bounds, view.Bounds)
	met, err := world.level.owner.RequirementsMet(ctx, world.level.committed, exit.Prerequisites)
	if err != nil {
		return LevelExitView{}, err
	}
	held := exit.Interaction == ""
	for _, event := range world.objects.events {
		held = held || (event.Kind == "completed" && event.Target == string(exit.Interaction))
	}
	view.Ready = view.Reached && held && met && world.state.ActiveTicket == "" && len(world.limbs.evidence) == 0 && !world.level.exited && !world.level.sealed && !world.motion.dead
	return view, nil
}
