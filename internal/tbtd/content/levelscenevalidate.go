// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"slices"
)

func (local *levelScope) validateScenes() {
	validator := local.validator
	units := make(map[string]bool)
	arrivals := make(map[ObjectID]bool)
	for _, scene := range local.document.Scenes {
		local.trigger(scene.Trigger)
		validator.check(len(scene.Units) > 0, "%s: empty scene", scene.ID)
		if scene.Checkpoint != "" {
			local.anchor(scene.Checkpoint, scene.Trigger.Section)
			validator.check(scene.Trigger.Kind == TriggerInteractionCompleted && scene.Observation == "", "%s: checkpoint requires a separate safe interaction", scene.ID)
		}
		departures := make(map[ObjectID]bool)
		for _, actor := range scene.Departures {
			local.object(actor, scene.Trigger.Section, RoleActor)
			section := local.section(scene.Trigger.Section)
			departing := slices.ContainsFunc(section.Placements, func(placement ActorPlacement) bool {
				return placement.Actor == actor && placement.State == PlacementDeparting
			})
			validator.check(departing && !departures[actor], "%s: invalid or duplicate scene departure %s", scene.ID, actor)
			departures[actor] = true
		}
		if scene.Observation != "" {
			validator.check(scene.Trigger.Kind != TriggerObservationRecorded || scene.Trigger.Observation != scene.Observation, "%s: inspection requires its own recorded observation", scene.ID)
			key := Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(scene.Observation)}

			validator.reference(key)
			validator.check(validator.owners[key] == local.document.Level.ID, "%s: scene observation is not local", scene.ID)
		}
		for _, unit := range scene.Units {
			for _, actor := range unit.Arrivals {
				local.object(actor, scene.Trigger.Section, RoleActor)
				section := local.section(scene.Trigger.Section)
				placed := slices.ContainsFunc(section.Placements, func(placement ActorPlacement) bool {
					return placement.Actor == actor
				})
				validator.check(placed && !arrivals[actor], "%s: invalid or duplicate scene arrival %s", unit.ID, actor)
				arrivals[actor] = true
			}
			validator.check(ValidCampaignID(unit.ID) && !units[unit.ID], "%s: invalid or duplicate scene unit", unit.ID)
			units[unit.ID] = true
			validator.texts(unit.Text)
			switch unit.Kind {
			case UnitDialogue:
				validator.check(validID(unit.Speaker, "CHR") && unit.Perceiver == "" && unit.Evidence == "", "%s: invalid dialogue fields", unit.ID)
			case UnitDocument:
				validator.check(unit.Speaker == "" && unit.Perceiver == "" && unit.Evidence == "", "%s: invalid document fields", unit.ID)
			case UnitCaption:
				validator.check(validID(unit.Perceiver, "CHR") && unit.Speaker == "" && unit.Evidence == "", "%s: caption requires a perceiver", unit.ID)
			case UnitEvidence:
				validator.check(unit.Speaker == "" && unit.Perceiver == "" && scene.Observation != "", "%s: evidence requires an observation owner", unit.ID)
				found := false
				for _, observation := range validator.registry.Observations {
					if observation.ID == scene.Observation && slices.Contains(observation.Evidence, unit.Evidence) {
						found = true
					}
				}
				validator.missing(found, "evidence", string(unit.Evidence))
			default:
				validator.check(false, "%s: unknown scene unit kind", unit.ID)
			}
		}
	}
}

func (local *levelScope) trigger(trigger SceneTrigger) {
	validator := local.validator
	section := local.section(trigger.Section)
	validator.check((trigger.Region != nil) == (trigger.Kind == TriggerRegionEntered), "irrelevant or missing scene region")
	validator.check((trigger.Object != "") == (trigger.Kind == TriggerInteractionCompleted), "irrelevant or missing scene object")
	receiptTrigger := trigger.Kind == TriggerReceiptCommitted || trigger.Kind == TriggerReceiptRegenerated
	validator.check((trigger.Receipt != "") == receiptTrigger, "irrelevant or missing scene receipt")
	validator.check((trigger.Observation != "") == (trigger.Kind == TriggerObservationRecorded), "irrelevant or missing scene observation")
	switch trigger.Kind {
	case TriggerSectionEntered, TriggerLimbRemoved, TriggerLimbReplaced:
	case TriggerRegionEntered:
		if trigger.Region != nil {
			validator.rect(*trigger.Region, section.Geometry.Bounds)
		}
	case TriggerInteractionCompleted:
		local.object(trigger.Object, trigger.Section, "")
	case TriggerReceiptCommitted, TriggerReceiptRegenerated:
		validator.reference(Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(trigger.Receipt)})
	case TriggerObservationRecorded:
		validator.reference(Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(trigger.Observation)})
	default:
		validator.check(false, "unknown scene trigger %q", trigger.Kind)
	}
}

func (local *levelScope) observations() {
	validator := local.validator
	for _, observation := range local.document.Observations {
		local.section(observation.Section)
		validator.check(observation.Key == observation.ID && len(observation.Scenes) > 0, "%s: invalid observation key or empty inspection", observation.ID)
		validator.texts(observation.Title)
		validator.prerequisites(observation.Prerequisites, nil)
		for _, prerequisite := range observation.Prerequisites {
			validator.check(prerequisite.Kind != PrerequisiteObservation || prerequisite.ID != PrerequisiteID(observation.ID), "%s: inspection requires its own recorded observation", observation.ID)
		}
		validator.check(observation.Recording == ObservationRecordExplicit || observation.Recording == ObservationRecordAfterInspection, "%s: invalid observation recording policy", observation.ID)
		if observation.Recording == ObservationRecordAfterInspection && len(observation.Scenes) > 0 {
			last := local.scenes[observation.Scenes[len(observation.Scenes)-1]]
			validator.check(last.Trigger.Kind == TriggerInteractionCompleted, "%s: automatic recording requires a completed safe interaction", observation.ID)
		}
		for _, registered := range validator.registry.Observations {
			if registered.ID == observation.ID {
				validator.check(slices.Equal(observation.Evidence, registered.Evidence), "%s: evidence differs from canonical order", observation.ID)
			}
		}
		var inspected []EvidenceID
		seen := make(map[string]bool)
		for _, id := range observation.Scenes {
			scene, exists := local.scenes[id]
			validator.missing(exists, string(observation.ID), id)
			validator.check(!seen[id] && scene.Observation == observation.ID, "%s: duplicate or wrongly owned observation scene", id)
			seen[id] = true
			for _, unit := range scene.Units {
				if unit.Kind == UnitEvidence {
					inspected = append(inspected, unit.Evidence)
				}
			}
		}
		validator.check(slices.Equal(inspected, observation.Evidence), "%s: inspection does not present its ordered evidence", observation.ID)
		for _, scene := range local.document.Scenes {
			if scene.Observation == observation.ID {
				validator.check(seen[scene.ID], "%s: scene omitted from inspection", scene.ID)
			}
		}
	}
}
