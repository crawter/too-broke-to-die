// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"slices"
)

const (
	levelColliderSolid            = "solid"
	levelColliderOneWay           = "one_way"
	levelColliderPlayerOnly       = "player_only"
	levelColliderProjectileTarget = "projectile_target"
	levelColliderPlayerPlatform   = "player_platform"
	levelColliderGate             = "gate"
	levelColliderCrusher          = "crusher"
)

func (local *levelScope) geometry() {
	validator := local.validator
	level := local.document.Level
	for _, object := range level.Objects {
		section := local.section(object.Section)
		validator.check(validRole(object.Role) && object.State != StateFollowing, "%s: unknown role or authored following state", object.ID)
		validator.check(validRect(object.Bounds) && inside(object.Bounds, section.Geometry.Bounds) && pointInside(object.Position, section.Geometry.Bounds), "%s: invalid object geometry", object.ID)
		validator.texts(object.Presentation)
		if object.State != "" {
			validator.texts(PresentationID(object.State))
		}
	}
	for _, anchor := range level.SafeAnchors {
		section := local.section(anchor.Encounter)
		validator.check(pointInside(GeometryPoint{X: anchor.X, Y: anchor.Y}, section.Geometry.Bounds), "%s: invalid anchor position", anchor.ID)
	}
	actors := make(map[ObjectID]bool)
	for _, section := range level.Sections {
		geometry := section.Geometry
		validator.texts(section.Name, section.Risk)
		validator.check(validRect(geometry.Bounds), "%s: invalid section bounds", section.ID)
		validator.rect(geometry.Floor, geometry.Bounds)
		for _, rectangles := range [][]Rect{geometry.Solids, geometry.OneWay, geometry.Lethal} {
			for _, rectangle := range rectangles {
				validator.rect(rectangle, geometry.Bounds)
			}
		}
		for _, hazard := range geometry.Hazards {
			validator.hazard(hazard, geometry.Bounds)
		}
		features := make(map[string]bool)
		for _, feature := range geometry.Features {
			validator.check(ValidCampaignID(feature.ID) && !features[feature.ID], "%s: invalid or duplicate feature", feature.ID)
			features[feature.ID] = true
			validator.rect(Rect{X: feature.X, Y: feature.Y, Width: feature.Width, Height: feature.Height}, geometry.Bounds)
		}
		colliders := make(map[string]bool)
		for _, collider := range geometry.Colliders {
			validator.check(ValidCampaignID(collider.ID) && !colliders[collider.ID], "%s: invalid or duplicate collider", collider.ID)
			colliders[collider.ID] = true
			validator.rect(collider.Bounds, geometry.Bounds)
			switch collider.Kind {
			case levelColliderSolid, levelColliderOneWay, levelColliderPlayerOnly, levelColliderProjectileTarget, levelColliderPlayerPlatform, levelColliderGate, levelColliderCrusher:
			default:
				validator.check(false, "%s: unknown collider kind", collider.ID)
			}
		}
		recoveries := make(map[AnchorID]bool)
		for _, recovery := range section.Recovery {
			local.anchor(recovery.Anchor, section.ID)
			validator.check(!recoveries[recovery.Anchor] && len(recovery.Methods) > 0, "%s: duplicate or empty recovery point", recovery.Anchor)
			recoveries[recovery.Anchor] = true
			validator.rect(recovery.Bounds, geometry.Bounds)
			anchor := local.anchors[recovery.Anchor]
			validator.check(pointInside(GeometryPoint{X: anchor.X, Y: anchor.Y}, recovery.Bounds), "%s: recovery does not contain its anchor", recovery.Anchor)
			methods := make(map[RecoveryMethod]bool)
			for _, method := range recovery.Methods {
				validator.check(!methods[method], "%s: duplicate recovery method", recovery.Anchor)
				methods[method] = true
				switch method {
				case RecoveryRetrieve, RecoveryRegenerate, RecoveryReset:
				default:
					validator.check(false, "%s: unknown recovery method", recovery.Anchor)
				}
			}
			for _, lethal := range geometry.Lethal {
				validator.check(!overlaps(recovery.Bounds, lethal), "%s: lethal recovery point", recovery.Anchor)
			}
			for _, hazard := range geometry.Hazards {
				validator.check(!overlaps(recovery.Bounds, hazard.Bounds), "%s: timed hazard covers recovery point", recovery.Anchor)
			}
		}
		routes := make(map[string]bool)
		for _, route := range geometry.Routes {
			validator.missing(features[route.Feature], "route", route.Feature)
			validator.check(!routes[route.Feature] && (route.Action == RouteGap || route.Action == RouteThrow), "%s: invalid or duplicate required route", route.Feature)
			routes[route.Feature] = true
			validator.missing(recoveries[route.Recovery], "required route recovery", string(route.Recovery))
		}
		for _, placement := range section.Placements {
			local.object(placement.Actor, section.ID, RoleActor)
			validator.check(!actors[placement.Actor] && pointInside(placement.Position, geometry.Bounds), "%s: duplicate actor or invalid position", placement.Actor)
			actors[placement.Actor] = true
			if placement.DepartureLatch != "" {
				validator.check(placement.State == PlacementDeparting, "%s: latch requires departure", placement.Actor)
				local.object(placement.DepartureLatch, section.ID, RoleLatch)
			}
			switch placement.State {
			case PlacementPlaced, PlacementWaiting:
				validator.check(placement.Destination == "", "%s: destination requires departure", placement.Actor)
			case PlacementDeparting:
				anchor, exists := local.anchors[placement.Destination]
				validator.missing(exists, "departure", string(placement.Destination))
				local.section(anchor.Encounter)
			default:
				validator.check(false, "%s: authored placement cannot follow", placement.Actor)
			}
		}
		for _, enemy := range section.Enemies {
			local.object(enemy.Actor, section.ID, RoleActor)
			validator.check(!actors[enemy.Actor] && (enemy.Kind == EnemyMelee || enemy.Kind == EnemyRanged), "%s: duplicate actor or invalid enemy kind", enemy.Actor)
			actors[enemy.Actor] = true
			validator.rect(enemy.Bounds, geometry.Bounds)
		}
		for _, pickup := range section.Pickups {
			validator.unique("object", string(pickup.ID))
			validator.check(pickup.Kind == PickupMedical, "%s: invalid pickup kind", pickup.ID)
			validator.rect(pickup.Bounds, geometry.Bounds)
		}
		gates := make(map[ObjectID]bool)
		for _, gate := range section.Gates {
			local.object(gate.Object, section.ID, RoleGate)
			validator.check(!gates[gate.Object], "%s: duplicate route gate", gate.Object)
			gates[gate.Object] = true
			validator.rect(gate.Bounds, geometry.Bounds)
			validator.prerequisites(gate.Prerequisites, nil)
		}
	}
	for _, link := range level.Links {
		from := local.section(link.From)
		local.section(link.To)
		validator.check(link.From != link.To, "section link must change sections")
		validator.rect(link.Region, from.Geometry.Bounds)
		local.anchor(link.Anchor, link.To)
		validator.prerequisites(link.Prerequisites, nil)
	}
}

func (validator *levelValidator) rect(rectangle, bounds Rect) {
	validator.check(validRect(rectangle) && inside(rectangle, bounds), "invalid or out-of-bounds rectangle")
}

func pointInside(point GeometryPoint, bounds Rect) bool {
	return finite(point.X) && finite(point.Y) && point.X >= bounds.X && point.Y >= bounds.Y && point.X <= bounds.X+bounds.Width && point.Y <= bounds.Y+bounds.Height
}

func (validator *levelValidator) hazard(hazard BayHazard, bounds Rect) {
	validator.rect(hazard.Bounds, bounds)
	validator.rect(hazard.Waiting, bounds)
	validator.check(!overlaps(hazard.Bounds, hazard.Waiting), "hazard waiting region is unsafe")
	validator.check(duration(int64(hazard.WarningMS)) && duration(int64(hazard.ActiveMS)) && duration(int64(hazard.InactiveMS)) && hazard.OffsetMS >= 0 && (hazard.OffsetMS == 0 || duration(int64(hazard.OffsetMS))), "invalid hazard timing")
}

func (local *levelScope) exits(registration LevelRegistration) {
	validator := local.validator
	level := local.document.Level
	exit := level.Exit
	section := local.section(exit.Section)
	validator.rect(exit.Region, section.Geometry.Bounds)
	validator.prerequisites(exit.Prerequisites, nil)
	if exit.Interaction != "" {
		local.object(exit.Interaction, exit.Section, "")
	}
	validator.check(exit.Checkpoint == registration.Checkpoint, "%s: incorrect exit checkpoint", level.ID)
	seen := make(map[ObservationID]bool)
	for _, id := range exit.Observations {
		validator.reference(Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(id)})
		owner := validator.owners[Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(id)}]
		validator.check(owner == level.ID && !seen[id], "%s: duplicate or nonlocal exit observation", id)
		seen[id] = true
	}
	for _, observation := range local.document.Observations {
		validator.check(seen[observation.ID], "%s: observation missing from exit snapshot", observation.ID)
	}
	if level.ID == LevelClosingSeal {
		validator.check(exit.NextLevel == "" && exit.NextAnchor == "", "final exit cannot lead to another level")
	} else {
		var next LocationID
		for _, candidate := range validator.registry.Levels {
			if candidate.Order == registration.Order+1 {
				next = candidate.ID
			}
		}
		validator.check(exit.NextLevel == next && ValidCampaignID(string(exit.NextAnchor)), "%s: invalid exit destination", level.ID)
		if target, installed := validator.levels[exit.NextLevel]; installed {
			found := false
			for _, anchor := range target.Level.SafeAnchors {
				if anchor.ID == exit.NextAnchor {
					found = true
				}
			}
			validator.missing(found, "exit anchor", string(exit.NextAnchor))
		} else {
			validator.missing(validator.mode == Incremental, "exit level", string(exit.NextLevel))
		}
	}
	if level.Boss != "" {
		key := Prerequisite{Kind: PrerequisiteBoss, ID: PrerequisiteID(level.Boss)}
		validator.reference(key)
		validator.check(validator.owners[key] == level.ID, "%s: boss belongs to another level", level.ID)
	}
	for _, registered := range validator.registry.Bosses {
		if registered.Level == level.ID {
			validator.check(level.Boss == registered.ID, "%s: missing registered boss binding", level.ID)
		}
	}
	if ending := level.Ending; ending != nil {
		validator.check(level.ID == LevelClosingSeal && ending.ID == validator.registry.Ending && ending.Closing == TaskClosingSeal, "invalid ending binding")
		validator.reference(Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(ending.Closing)})
		validator.texts(ending.Text)
		scene, exists := local.scenes[ending.Scene]
		validator.missing(exists, "ending scene", ending.Scene)
		validator.check(scene.Trigger.Kind == TriggerReceiptCommitted && scene.Trigger.Receipt == ending.Closing && scene.Observation == "", "ending scene must follow the committed closing receipt")
	}
	// A listed task must resolve locally even when the owning level is present
	// in an otherwise incremental installation.
	for _, id := range level.TaskIDs {
		validator.reference(Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(id)})
	}
	validator.check(len(level.Sections) > 0 && slices.ContainsFunc(level.SafeAnchors, func(anchor Anchor) bool { return anchor.Encounter == level.Sections[0].ID }), "%s: missing entry anchor", level.ID)
}
