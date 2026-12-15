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

const (
	levelStartingHealth    = 100
	levelBoundaryThickness = 8.0
	levelInteractionRange  = 48.0
)

type levelState struct {
	owner       *campaign.Campaign
	manifest    *content.Campaign
	document    content.LevelDocument
	section     content.LevelSection
	committed   campaign.Snapshot
	prepared    *campaign.Snapshot
	exitPending bool
	events      []LevelEvent
	regions     []string
	rooms       map[content.EncounterID]*World
	departed    []content.ObjectID
	arrived     []content.ObjectID
	exited      bool
	sealed      bool
}

// NewLevelWorld restores a section from the frozen, validated level campaign.
// It needs no template bays. The supplied snapshot must be the storage owner's
// committed snapshot, not a proposal. An active ticket restarts at its authored
// task anchor so its unfinished work remains retryable. Transient work and
// following are not restored.
func NewLevelWorld(ctx context.Context, owner *campaign.Campaign, manifest *content.Campaign, committed campaign.Snapshot) (_ *World, err error) {
	defer mon.Task()(&ctx)(&err)

	if owner == nil || manifest == nil {
		return nil, fmt.Errorf("missing level campaign")
	}
	set, err := manifest.LevelData(ctx)
	if err != nil {
		return nil, err
	}
	if set == nil {
		return nil, fmt.Errorf("not a level campaign")
	}
	plan, err := owner.RestorePlan(ctx, committed)
	if err != nil {
		return nil, err
	}
	for _, document := range set.Levels {
		if document.Level.ID != plan.Location {
			continue
		}
		anchor := plan.Anchor
		if attempt, active := committed.ActiveAttempt(); active {
			for _, task := range document.Tasks {
				if task.ID == attempt.Deed {
					anchor = task.Anchor
					break
				}
			}
		}
		level := &levelState{owner: owner, manifest: manifest, document: document, committed: committed, rooms: make(map[content.EncounterID]*World), departed: recordedSceneDepartures(ctx, document, committed)}
		level.restoreDepartures(ctx, anchor)
		return buildLevelSection(ctx, level, anchor)
	}
	return nil, fmt.Errorf("level %s is not installed", plan.Location)
}

func buildLevelSection(ctx context.Context, level *levelState, anchorID content.AnchorID) (_ *World, err error) {
	defer mon.Task()(&ctx)(&err)

	var anchor content.Anchor
	for _, candidate := range level.document.Level.SafeAnchors {
		if candidate.ID == anchorID {
			anchor = candidate
			break
		}
	}
	if anchor.ID == "" {
		return nil, fmt.Errorf("unknown level anchor %s", anchorID)
	}
	local := *level
	local.prepared, local.events, local.regions = nil, nil, nil
	local.exitPending = false
	for _, section := range level.document.Level.Sections {
		if section.ID == anchor.Encounter {
			local.section = section
			break
		}
	}
	if local.section.ID != anchor.Encounter {
		return nil, fmt.Errorf("unknown level section %s", anchor.Encounter)
	}
	data := level.committed.Data(ctx)
	local.sealed = data.SealedEnding != ""
	world := &World{level: &local, motion: newPlayerMotion(), state: State{
		Location: level.document.Level.ID, Encounter: anchor.Encounter, Anchor: anchor.ID,
		ActiveTicket: data.Active, Health: levelStartingHealth, Limbs: 4, Feces: fecesCapacity,
		Defeated: slices.Clone(data.Defeated), HasPlayer: true,
		Player: Body{ID: "player", Bounds: Rect{X: anchor.X - PlayerWidth/2, Y: anchor.Y, Width: PlayerWidth, Height: PlayerHeight}},
	}}
	for _, receipt := range data.Receipts {
		world.state.Receipts = append(world.state.Receipts, receipt.Certification.Deed)
	}
	slices.Sort(world.state.Receipts)
	world.encounter.hazards = slices.Clone(local.section.Geometry.Hazards)
	for _, volume := range local.section.Geometry.Lethal {
		world.lethal = append(world.lethal, rectFromContent(volume))
	}
	if err = world.refreshLevelGates(ctx); err != nil {
		return nil, err
	}
	if err = world.installLevelObjects(ctx); err != nil {
		return nil, err
	}
	if err = world.installLevelService(ctx); err != nil {
		return nil, err
	}
	boss, hasBoss, err := world.LevelBoss(ctx)
	if err != nil {
		return nil, err
	}
	world.state.BossActive = hasBoss && !slices.Contains(data.Defeated, boss.ID)
	if hasBoss {
		if err = world.installAuthoredBoss(ctx, boss); err != nil {
			return nil, err
		}
	}
	if err = world.validateSpawn(ctx, local.section.Geometry.Lethal, nil); err != nil {
		return nil, err
	}
	if !inside(rectFromContent(local.section.Geometry.Bounds), world.state.Player.Bounds) {
		return nil, fmt.Errorf("level anchor is outside section")
	}
	world.state.Player.Support, err = world.grid.Support(ctx, world.state.Player.Bounds, platformColliders(world.state.Platforms), "")
	if err != nil {
		return nil, err
	}
	if world.state.Player.Support == "" {
		return nil, fmt.Errorf("level anchor %s has no support", anchor.ID)
	}
	world.level.events = []LevelEvent{{Kind: content.TriggerSectionEntered, Section: anchor.Encounter}}
	world.previous = cloneState(world.state)
	return world, nil
}

func (world *World) refreshLevelGates(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	geometry := world.level.section.Geometry
	bounds := geometry.Bounds
	colliders := []Collider{
		{ID: "boundary-floor", Kind: Solid, Bounds: rectFromContent(geometry.Floor)},
		{ID: "boundary-left", Kind: Solid, Bounds: Rect{X: bounds.X - levelBoundaryThickness, Y: bounds.Y, Width: levelBoundaryThickness, Height: bounds.Height}},
		{ID: "boundary-right", Kind: Solid, Bounds: Rect{X: bounds.X + bounds.Width, Y: bounds.Y, Width: levelBoundaryThickness, Height: bounds.Height}},
		{ID: "boundary-ceiling", Kind: Solid, Bounds: Rect{X: bounds.X, Y: bounds.Y + bounds.Height, Width: bounds.Width, Height: levelBoundaryThickness}},
	}
	for i, box := range geometry.Solids {
		colliders = append(colliders, Collider{ID: fmt.Sprintf("solid-%03d", i), Kind: Solid, Bounds: rectFromContent(box)})
	}
	for i, box := range geometry.OneWay {
		colliders = append(colliders, Collider{ID: fmt.Sprintf("one-way-%03d", i), Kind: OneWay, Bounds: rectFromContent(box)})
	}
	for _, collider := range geometry.Colliders {
		kind := ColliderKind(collider.Kind)
		switch collider.Kind {
		case "player_platform":
			kind = OneWay
		case "gate":
			// A role-bound service gate or prerequisite gate owns this volume.
			if world.levelGateCollider(collider) {
				continue
			}
			kind = Solid
		case "crusher":
			// A controlled collider cannot silently lose its timing definition.
			if !slices.ContainsFunc(geometry.Hazards, func(hazard content.BayHazard) bool {
				return overlaps(rectFromContent(collider.Bounds), rectFromContent(hazard.Bounds))
			}) {
				return fmt.Errorf("crusher %s has no timed hazard", collider.ID)
			}
			continue
		}
		colliders = append(colliders, Collider{ID: "terrain-" + collider.ID, Kind: kind, Bounds: rectFromContent(collider.Bounds)})
	}
	var routes []content.GateID
	for _, section := range world.level.document.Level.Sections {
		for _, gate := range section.Gates {
			open, gateErr := world.level.owner.RequirementsMet(ctx, world.level.committed, gate.Prerequisites)
			if gateErr != nil {
				return gateErr
			}
			if open {
				routes = append(routes, content.GateID(gate.Object))
			} else if section.ID == world.state.Encounter {
				colliders = append(colliders, Collider{ID: "route:" + string(gate.Object), Kind: Solid, Bounds: rectFromContent(gate.Bounds)})
			}
		}
	}
	grid, err := NewGrid(ctx, colliders)
	if err != nil {
		return err
	}
	world.grid, world.state.Routes = grid, routes
	return nil
}

// levelGateCollider is a per-collider binding lookup measured by construction
// and gate refresh. A role or route owns a gate's collision volume.
func (world *World) levelGateCollider(collider content.BayCollider) bool {
	for _, object := range world.level.document.Level.Objects {
		if object.Section == world.state.Encounter && object.Role == content.RoleGate && (string(object.ID) == collider.ID || object.Bounds == collider.Bounds) {
			return true
		}
	}
	for _, gate := range world.level.section.Gates {
		if gate.Bounds == collider.Bounds {
			return true
		}
	}
	return false
}

// LevelContent returns isolated authored data for scene and presentation callers.
func (world *World) LevelContent(ctx context.Context) (_ content.LevelDocument, err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil {
		return content.LevelDocument{}, fmt.Errorf("not a level world")
	}
	set, err := world.level.manifest.LevelData(ctx)
	if err != nil {
		return content.LevelDocument{}, err
	}
	for _, document := range set.Levels {
		if document.Level.ID == world.state.Location {
			return document, nil
		}
	}
	return content.LevelDocument{}, fmt.Errorf("missing level content")
}

// LevelBoss returns an isolated authored encounter for the boss executor. A
// section ID is not a boss ID; callers must bind the returned TargetObject.
func (world *World) LevelBoss(ctx context.Context) (_ content.BossSpec, _ bool, err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil {
		return content.BossSpec{}, false, fmt.Errorf("not a level world")
	}
	set, err := world.level.manifest.LevelData(ctx)
	if err != nil {
		return content.BossSpec{}, false, err
	}
	for _, boss := range set.Bosses {
		if boss.Level == world.state.Location && boss.Section == world.state.Encounter {
			return boss, true, nil
		}
	}
	return content.BossSpec{}, false, nil
}
