// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"slices"
	"strings"
)

// CampaignDeed binds one task to its retained service evidence contract.
type CampaignDeed struct {
	Deed            Deed
	Location        LocationID
	InstitutionName string
	Family          string
	Title           string
	Evidence        string
	Trigger         string
	Failure         string
}

// Campaign owns an immutable level campaign and its service bindings.
type Campaign struct {
	levelData *LevelSet
	deeds     []CampaignDeed
	objects   []Object
	gates     []Gate
}

// Deeds returns independent copies in authored route order.
func (campaign *Campaign) Deeds(ctx context.Context) []CampaignDeed {
	defer mon.Task()(&ctx)(nil)

	result := slices.Clone(campaign.deeds)
	for i := range result {
		deed := &result[i].Deed
		deed.Prerequisites = slices.Clone(deed.Prerequisites)
		deed.Objects = slices.Clone(deed.Objects)
		deed.Defeated = slices.Clone(deed.Defeated)
		deed.Observations = slices.Clone(deed.Observations)
		deed.Checkpoints = slices.Clone(deed.Checkpoints)
	}
	return result
}

// Objects returns independent symbolic object bindings.
func (campaign *Campaign) Objects(ctx context.Context) []Object {
	defer mon.Task()(&ctx)(nil)

	return slices.Clone(campaign.objects)
}

// Gates returns independent copies of authored route requirements.
func (campaign *Campaign) Gates(ctx context.Context) []Gate {
	defer mon.Task()(&ctx)(nil)

	result := slices.Clone(campaign.gates)
	for i := range result {
		result[i].Deeds = slices.Clone(result[i].Deeds)
		result[i].Defeated = slices.Clone(result[i].Defeated)
		result[i].Observations = slices.Clone(result[i].Observations)
		result[i].Checkpoints = slices.Clone(result[i].Checkpoints)
	}
	return result
}

// CampaignProgress supplies committed identities to prerequisite queries.
type CampaignProgress struct {
	Certified    []DeedID
	Defeated     []EncounterID
	Observations []ObservationID
	Checkpoints  []CheckpointID
	Level        LocationID
	SealedEnding EndingID
}

// CanCertify checks prerequisites and location; evidence and saving are separate.
func (campaign *Campaign) CanCertify(ctx context.Context, id DeedID, progress CampaignProgress) (_ bool, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = validateLevelProgress(ctx, progress); err != nil {
		return false, err
	}
	for _, entry := range campaign.deeds {
		if entry.Deed.ID != id {
			continue
		}
		location := progress.Level
		if location == "" {
			levels, dataErr := campaign.LevelData(ctx)
			if dataErr != nil {
				return false, dataErr
			}
			if levels == nil || len(levels.Levels) == 0 {
				return false, ErrInvalid.New("missing level campaign")
			}
			location = levels.Levels[0].Level.ID
		}
		deed := entry.Deed
		return !slices.Contains(progress.Certified, id) && progress.SealedEnding == "" &&
			prerequisitesMet(deed.Prerequisites, deed.Defeated, progress) &&
			levelDurableMet(deed.Observations, deed.Checkpoints, progress) && location == entry.Location, nil
	}
	return false, ErrInvalid.New("unknown task %s", id)
}

// GateOpen checks a route gate against committed proof.
func (campaign *Campaign) GateOpen(ctx context.Context, id GateID, progress CampaignProgress) (_ bool, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = validateLevelProgress(ctx, progress); err != nil {
		return false, err
	}
	for _, gate := range campaign.gates {
		if gate.ID == id {
			return prerequisitesMet(gate.Deeds, gate.Defeated, progress) && levelDurableMet(gate.Observations, gate.Checkpoints, progress), nil
		}
	}
	return false, ErrInvalid.New("unknown gate %s", id)
}

// prerequisitesMet is measured by the enclosing campaign query.
func prerequisitesMet(deeds []DeedID, defeated []EncounterID, progress CampaignProgress) bool {
	for _, id := range deeds {
		if !slices.Contains(progress.Certified, id) {
			return false
		}
	}
	for _, id := range defeated {
		if !slices.Contains(progress.Defeated, id) {
			return false
		}
	}
	return true
}

func allText(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}
