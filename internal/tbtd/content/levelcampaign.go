// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
)

// levelCertificationHoldMS retains the 36-tick interaction at 120 Hz.
const levelCertificationHoldMS int64 = 300

// NewLevelCampaign freezes a LevelSet previously checked by Validate with its
// text resolver. It translates service bindings, not geometry or locale text.
// Structural validation is repeated here; locale validation belongs to the
// caller's resolver. Tasks come only from the supplied level documents.
func NewLevelCampaign(ctx context.Context, set *LevelSet) (_ *Campaign, err error) {
	defer mon.Task()(&ctx)(&err)

	if set == nil || set.ContentVersion != ProductContentVersion || len(set.Levels) == 0 {
		return nil, ErrInvalid.New("missing level campaign")
	}
	data, err := json.Marshal(set)
	if err != nil {
		return nil, ErrInvalid.Wrap(err)
	}
	var frozen LevelSet
	if err = json.Unmarshal(data, &frozen); err != nil {
		return nil, Error.Wrap(err)
	}
	if err = validateLevelSet(ctx, &frozen, Incremental, nil); err != nil {
		return nil, err
	}
	sort.Slice(frozen.Levels, func(i, j int) bool { return frozen.Levels[i].Level.Order < frozen.Levels[j].Level.Order })
	campaign := &Campaign{}
	seen := make(map[DeedID]bool)
	for _, document := range frozen.Levels {
		level := document.Level
		owners := make(map[ObjectID]DeedID)
		for _, task := range document.Tasks {
			for _, binding := range task.Bindings {
				if binding.Role != RoleTerminal {
					owners[binding.Object] = task.ID
				}
			}
		}
		for _, object := range level.Objects {
			campaign.objects = append(campaign.objects, Object{ID: object.ID, Encounter: object.Section, Deed: owners[object.ID], Role: object.Role, Presentation: object.Presentation})
		}
		for _, task := range document.Tasks {
			if seen[task.ID] || task.ID == "" || task.ReceiptKey != task.ID {
				return nil, ErrInvalid.New("invalid task identity %s", task.ID)
			}
			seen[task.ID] = true
			requirements := append(append([]Prerequisite(nil), level.Prerequisites...), task.Prerequisites...)
			parts, splitErr := SplitPrerequisites(ctx, requirements)
			if splitErr != nil {
				return nil, splitErr
			}
			deed := Deed{ID: task.ID, Encounter: task.Section, Anchor: task.Anchor, Title: task.Title,
				HoldMilliseconds: levelCertificationHoldMS, Prerequisites: parts.Prerequisites, Defeated: parts.Defeated,
				Observations: parts.Observations, Checkpoints: parts.Checkpoints}
			for _, binding := range task.Bindings {
				deed.Objects = append(deed.Objects, binding.Object)
			}
			campaign.deeds = append(campaign.deeds, CampaignDeed{Deed: deed, Location: level.ID,
				InstitutionName: string(level.Name), Family: string(task.Family),
				Title: string(task.Title), Evidence: string(task.Evidence), Trigger: string(task.ReceiptText),
				Failure: string(StateFailed)})
		}
		for _, section := range level.Sections {
			for _, gate := range section.Gates {
				parts, splitErr := SplitPrerequisites(ctx, gate.Prerequisites)
				if splitErr != nil {
					return nil, splitErr
				}
				campaign.gates = append(campaign.gates, Gate{ID: GateID(gate.Object), Deeds: parts.Prerequisites,
					Defeated: parts.Defeated, Observations: parts.Observations, Checkpoints: parts.Checkpoints})
			}
		}
	}
	campaign.levelData = &frozen
	return campaign, nil
}

// LevelData returns isolated authored level data.
func (campaign *Campaign) LevelData(ctx context.Context) (_ *LevelSet, err error) {
	defer mon.Task()(&ctx)(&err)

	if campaign.levelData == nil {
		return nil, nil
	}
	set := *campaign.levelData
	set.Levels = slices.Clone(set.Levels)
	for i := range set.Levels {
		set.Levels[i] = cloneLevelDocument(set.Levels[i])
	}
	set.Bosses = slices.Clone(set.Bosses)
	for i := range set.Bosses {
		set.Bosses[i] = cloneBossSpec(set.Bosses[i])
	}
	return &set, nil
}

// LevelDocument returns an isolated document without copying unrelated levels.
func (campaign *Campaign) LevelDocument(ctx context.Context, id LocationID) (LevelDocument, bool) {
	defer mon.Task()(&ctx)(nil)

	if campaign.levelData != nil {
		for _, document := range campaign.levelData.Levels {
			if document.Level.ID == id {
				return cloneLevelDocument(document), true
			}
		}
	}
	return LevelDocument{}, false
}

// LevelBoss returns an isolated boss bound to the requested level and section.
// Sections without an encounter do not copy any authored content.
func (campaign *Campaign) LevelBoss(ctx context.Context, level LocationID, section EncounterID) (BossSpec, bool) {
	defer mon.Task()(&ctx)(nil)

	if campaign.levelData != nil {
		for _, boss := range campaign.levelData.Bosses {
			if boss.Level == level && boss.Section == section {
				return cloneBossSpec(boss), true
			}
		}
	}
	return BossSpec{}, false
}
