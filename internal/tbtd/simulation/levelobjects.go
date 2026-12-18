// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

func (world *World) installLevelObjects(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	section := world.level.section
	bounds := rectFromContent(section.Geometry.Bounds)
	for _, recovery := range section.Recovery {
		world.combat.protection = append(world.combat.protection, rectFromContent(recovery.Bounds))
	}
	for _, object := range world.level.document.Level.Objects {
		if object.Section != section.ID || world.levelActorAwaitingArrival(object.ID) {
			continue
		}
		ticket := world.levelObjectTicket(object.ID)
		position := Vector{X: object.Position.X, Y: object.Position.Y}
		entity := Entity{ID: object.ID, Role: object.Role, Position: position, Ticket: ticket,
			Protected: object.Role == content.RoleConsole || object.Role == content.RoleTerminal}
		world.state.Entities = append(world.state.Entities, entity)
		var kind ObjectKind
		switch object.Role {
		case content.RoleCrate:
			kind = ObjectCrate
		case content.RoleTrolley:
			kind = ObjectTrolley
		case content.RolePlate:
			kind = ObjectPlate
		case content.RolePaddle:
			kind = ObjectPaddle
		case content.RoleRefill:
			if err = world.AddRefillStation(ctx, RefillStation{ID: string(object.ID), Position: position}); err != nil {
				return err
			}
		case content.RoleCamera:
			world.feces.targets = append(world.feces.targets, FecesTarget{Collider: Collider{ID: string(object.ID), Kind: ProjectileTarget, Bounds: rectFromContent(object.Bounds)}, Kind: FecesReceptor, Ticket: ticket})
		}
		if kind != "" {
			box := rectFromContent(object.Bounds)
			if err = world.AddPuzzleObject(ctx, PuzzleObject{ID: string(object.ID), Kind: kind, Bounds: box, Origin: box, Reachable: bounds, Required: true, Ticket: ticket}); err != nil {
				return err
			}
		}
	}
	for _, object := range world.level.document.Level.Objects {
		if object.Section != section.ID || object.Role != content.RoleGate || world.isLevelRouteGate(object.ID) {
			continue
		}
		plate := world.levelGatePlate(object.ID)
		if plate == "" {
			// An unbound gate is permanently shut, like a boarded historical gate.
			world.state.Platforms = append(world.state.Platforms, Platform{Collider: Collider{ID: "closed:" + string(object.ID), Kind: Solid, Bounds: rectFromContent(object.Bounds)}})
			continue
		}
		box := rectFromContent(object.Bounds)
		if err = world.AddPuzzleObject(ctx, PuzzleObject{ID: string(object.ID), Kind: ObjectGate, Plate: string(plate), Bounds: box, Origin: box, Reachable: bounds, Ticket: world.levelObjectTicket(object.ID)}); err != nil {
			return err
		}
	}
	if err = world.installAuthoredInteractions(ctx); err != nil {
		return err
	}
	// Authored bounds, rather than template-sized prompt boxes, own targeting.
	for i := range world.objects.interactions {
		for _, object := range world.level.document.Level.Objects {
			if string(object.ID) == world.objects.interactions[i].ID {
				world.objects.interactions[i].Bounds = rectFromContent(object.Bounds)
			}
		}
	}
	for _, placement := range section.Placements {
		if slices.Contains(world.level.departed, placement.Actor) || world.levelActorAwaitingArrival(placement.Actor) {
			continue
		}
		if err = world.placeLevelActor(ctx, placement.Actor, placement.Position); err != nil {
			return err
		}
	}
	if err = world.syncLevelDepartures(ctx); err != nil {
		return err
	}
	for _, enemy := range section.Enemies {
		kind := MeleeEnemy
		if enemy.Kind == content.EnemyRanged {
			kind = RangedEnemy
		}
		if err = world.AddEnemy(ctx, string(enemy.Actor), kind, rectFromContent(enemy.Bounds)); err != nil {
			return err
		}
	}
	for _, pickup := range section.Pickups {
		if err = world.AddMedicalPickup(ctx, MedicalPickup{ID: string(pickup.ID), Bounds: rectFromContent(pickup.Bounds)}); err != nil {
			return err
		}
	}
	slices.SortFunc(world.state.Entities, func(a, b Entity) int { return compareID(string(a.ID), string(b.ID)) })
	world.syncObjectPlatforms()
	return nil
}

func (world *World) placeLevelActor(ctx context.Context, id content.ObjectID, point content.GeometryPoint) (err error) {
	defer mon.Task()(&ctx)(&err)

	var definition content.LevelObject
	for _, object := range world.level.document.Level.Objects {
		if object.ID == id {
			definition = object
			break
		}
	}
	if definition.ID == "" {
		return fmt.Errorf("missing actor %s", id)
	}
	box := rectFromContent(definition.Bounds)
	box.X += point.X - definition.Position.X
	box.Y += point.Y - definition.Position.Y
	if err = world.AddProtectedCivilian(ctx, Civilian{ID: string(id), Bounds: box}); err != nil {
		return err
	}
	found := false
	for i := range world.state.Entities {
		if world.state.Entities[i].ID == id {
			world.state.Entities[i].Position = Vector{X: point.X, Y: point.Y}
			found = true
		}
	}
	if !found {
		world.state.Entities = append(world.state.Entities, Entity{ID: id, Role: content.RoleActor, Position: Vector{X: point.X, Y: point.Y}, Protected: true})
	}
	return nil
}

func (world *World) levelObjectTicket(id content.ObjectID) content.DeedID {
	for _, task := range world.level.document.Tasks {
		for _, binding := range task.Bindings {
			if binding.Object == id && binding.Role != content.RoleTerminal {
				return task.ID
			}
		}
	}
	return ""
}

func (world *World) isLevelRouteGate(id content.ObjectID) bool {
	for _, gate := range world.level.section.Gates {
		if gate.Object == id {
			return true
		}
	}
	return false
}

func (world *World) levelGatePlate(id content.ObjectID) content.ObjectID {
	for _, task := range world.level.document.Tasks {
		if task.Following != nil && task.Following.Gate == id {
			for _, binding := range task.Bindings {
				if binding.Role == content.RolePlate {
					return binding.Object
				}
			}
		}
	}
	// Non-service plate routes have one unambiguous local plate. Multiple
	// candidates need an explicit task binding; they must never be guessed.
	var plate content.ObjectID
	for _, object := range world.level.document.Level.Objects {
		if object.Section == world.state.Encounter && object.Role == content.RolePlate {
			if plate != "" {
				return ""
			}
			plate = object.ID
		}
	}
	return plate
}

func (world *World) syncLevelDepartures(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	for _, section := range world.level.document.Level.Sections {
		for _, placement := range section.Placements {
			if !slices.Contains(world.level.departed, placement.Actor) {
				continue
			}
			var destination content.Anchor
			for _, anchor := range world.level.document.Level.SafeAnchors {
				if anchor.ID == placement.Destination {
					destination = anchor
					break
				}
			}
			if destination.Encounter != world.state.Encounter {
				world.combat.civilians = slices.DeleteFunc(world.combat.civilians, func(civilian Civilian) bool { return civilian.ID == string(placement.Actor) })
				world.state.Entities = slices.DeleteFunc(world.state.Entities, func(entity Entity) bool { return entity.ID == placement.Actor })
				continue
			}
			present := slices.ContainsFunc(world.combat.civilians, func(civilian Civilian) bool { return civilian.ID == string(placement.Actor) })
			if !present {
				if err = world.placeLevelActor(ctx, placement.Actor, content.GeometryPoint{X: destination.X, Y: destination.Y}); err != nil {
					return err
				}
			}
		}
	}
	slices.SortFunc(world.state.Entities, func(a, b Entity) int { return compareID(string(a.ID), string(b.ID)) })
	return nil
}

// CompleteDeparture performs an authored off-screen placement, never following.
// Scene playback calls it when the departure action has been presented.
func (world *World) CompleteDeparture(ctx context.Context, actor content.ObjectID) (err error) {
	defer mon.Task()(&ctx)(&err)

	if world == nil || world.level == nil || world.levelBusy() {
		return fmt.Errorf("departure unavailable")
	}
	for _, placement := range world.level.section.Placements {
		if placement.Actor != actor || placement.State != content.PlacementDeparting {
			continue
		}
		if world.service.following && world.service.roles[content.RoleActor] == actor {
			return fmt.Errorf("passage actor cannot depart")
		}
		if err = world.departureLatchOpen(ctx, placement); err != nil {
			return err
		}
		if !slices.Contains(world.level.departed, actor) {
			world.level.departed = append(slices.Clone(world.level.departed), actor)
		}
		world.combat.civilians = slices.DeleteFunc(world.combat.civilians, func(civilian Civilian) bool { return civilian.ID == string(actor) })
		world.state.Entities = slices.DeleteFunc(world.state.Entities, func(entity Entity) bool { return entity.ID == actor })
		return world.syncLevelDepartures(ctx)
	}
	return fmt.Errorf("actor has no authored departure")
}
