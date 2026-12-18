// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"slices"
)

// Copy helpers are measured by the enclosing content queries. They copy nested
// mutable storage without serializing the campaign on each tick.
func cloneLevelDocument(document LevelDocument) LevelDocument {
	level := &document.Level
	level.Prerequisites = slices.Clone(level.Prerequisites)
	level.Objects = slices.Clone(level.Objects)
	level.SafeAnchors = slices.Clone(level.SafeAnchors)
	level.TaskIDs = slices.Clone(level.TaskIDs)
	level.Links = slices.Clone(level.Links)
	for i := range level.Links {
		level.Links[i].Prerequisites = slices.Clone(level.Links[i].Prerequisites)
	}
	level.Exit.Prerequisites = slices.Clone(level.Exit.Prerequisites)
	level.Exit.Observations = slices.Clone(level.Exit.Observations)
	if level.Ending != nil {
		ending := *level.Ending
		level.Ending = &ending
	}
	level.Sections = slices.Clone(level.Sections)
	for i := range level.Sections {
		level.Sections[i] = cloneLevelSection(level.Sections[i])
	}
	document.Tasks = slices.Clone(document.Tasks)
	for i := range document.Tasks {
		task := &document.Tasks[i]
		task.Bindings = slices.Clone(task.Bindings)
		task.Prerequisites = slices.Clone(task.Prerequisites)
		if task.Timed != nil {
			timed := *task.Timed
			task.Timed = &timed
		}
		if task.Following != nil {
			following := *task.Following
			task.Following = &following
		}
	}
	document.Observations = slices.Clone(document.Observations)
	for i := range document.Observations {
		observation := &document.Observations[i]
		observation.Evidence = slices.Clone(observation.Evidence)
		observation.Scenes = slices.Clone(observation.Scenes)
		observation.Prerequisites = slices.Clone(observation.Prerequisites)
	}
	document.Scenes = slices.Clone(document.Scenes)
	for i := range document.Scenes {
		scene := &document.Scenes[i]
		if scene.Trigger.Region != nil {
			region := *scene.Trigger.Region
			scene.Trigger.Region = &region
		}
		scene.Departures = slices.Clone(scene.Departures)
		scene.Units = slices.Clone(scene.Units)
		for j := range scene.Units {
			scene.Units[j].Arrivals = slices.Clone(scene.Units[j].Arrivals)
		}
	}
	return document
}

func cloneLevelSection(section LevelSection) LevelSection {
	geometry := &section.Geometry
	geometry.Solids = slices.Clone(geometry.Solids)
	geometry.OneWay = slices.Clone(geometry.OneWay)
	geometry.Lethal = slices.Clone(geometry.Lethal)
	geometry.Hazards = slices.Clone(geometry.Hazards)
	geometry.Features = slices.Clone(geometry.Features)
	geometry.Colliders = slices.Clone(geometry.Colliders)
	geometry.Routes = slices.Clone(geometry.Routes)
	section.Placements = slices.Clone(section.Placements)
	section.Enemies = slices.Clone(section.Enemies)
	section.Pickups = slices.Clone(section.Pickups)
	section.Gates = slices.Clone(section.Gates)
	for i := range section.Gates {
		section.Gates[i].Prerequisites = slices.Clone(section.Gates[i].Prerequisites)
	}
	section.Recovery = slices.Clone(section.Recovery)
	for i := range section.Recovery {
		section.Recovery[i].Methods = slices.Clone(section.Recovery[i].Methods)
	}
	return section
}

func cloneBossSpec(boss BossSpec) BossSpec {
	boss.Prerequisites = slices.Clone(boss.Prerequisites)
	boss.Attacks = slices.Clone(boss.Attacks)
	for i := range boss.Attacks {
		attack := &boss.Attacks[i]
		attack.Recovery.RequiredRelays = slices.Clone(attack.Recovery.RequiredRelays)
		if attack.Hazard != nil {
			hazard := *attack.Hazard
			attack.Hazard = &hazard
		}
	}
	boss.Relays = slices.Clone(boss.Relays)
	for i := range boss.Relays {
		boss.Relays[i].Actions = slices.Clone(boss.Relays[i].Actions)
	}
	for i := range boss.Phases {
		boss.Phases[i].Attacks = slices.Clone(boss.Phases[i].Attacks)
		boss.Phases[i].RequiredRelays = slices.Clone(boss.Phases[i].RequiredRelays)
	}
	return boss
}
