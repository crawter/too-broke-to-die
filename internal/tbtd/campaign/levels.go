// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// ObservationCandidate describes a completed safe inspection. The consumer
// establishes that every listed scene was read before proposing this payload.
type ObservationCandidate struct {
	ID       content.ObservationID `json:"id"`
	Evidence []content.EvidenceID  `json:"evidence"`
	Scenes   []string              `json:"scenes"`
}

// ObservationRecord preserves the inspection payload under its canonical key.
type ObservationRecord = ObservationCandidate

// LevelExitCandidate supplies all required inspections in one exit transaction.
// Destination and checkpoint identities are derived only from authored data.
type LevelExitCandidate struct {
	Level        content.LocationID     `json:"level"`
	Observations []ObservationCandidate `json:"observations"`
}

// CheckpointRecord is the immutable result of exiting one level.
type CheckpointRecord struct {
	ID        content.CheckpointID `json:"id"`
	Level     content.LocationID   `json:"level"`
	NextLevel content.LocationID   `json:"next_level"`
	Anchor    content.AnchorID     `json:"anchor"`
}

// ProgressRecord orders durable facts so restoration can verify prerequisites
// against the preceding facts, not against future receipts or victories.
type ProgressRecord struct {
	Kind content.PrerequisiteKind `json:"kind"`
	ID   content.PrerequisiteID   `json:"id"`
}

type levelCampaign struct {
	set          *content.LevelSet
	levels       map[content.LocationID]content.LevelDocument
	tasks        map[content.DeedID]content.TaskSpec
	bosses       map[content.EncounterID]content.BossSpec
	observations map[content.ObservationID]content.ObservationSpec
	owners       map[content.ObservationID]content.LocationID
}

func newLevelCampaign(ctx context.Context, set *content.LevelSet) *levelCampaign {
	defer mon.Task()(&ctx)(nil)

	levels := &levelCampaign{set: set, levels: make(map[content.LocationID]content.LevelDocument),
		tasks: make(map[content.DeedID]content.TaskSpec), bosses: make(map[content.EncounterID]content.BossSpec),
		observations: make(map[content.ObservationID]content.ObservationSpec), owners: make(map[content.ObservationID]content.LocationID)}
	for _, document := range set.Levels {
		levels.levels[document.Level.ID] = document
		for _, task := range document.Tasks {
			levels.tasks[task.ID] = task
		}
		for _, observation := range document.Observations {
			levels.observations[observation.ID] = observation
			levels.owners[observation.ID] = document.Level.ID
		}
	}
	for _, boss := range set.Bosses {
		levels.bosses[boss.ID] = boss
	}
	return levels
}

func (levels *levelCampaign) current(data State) content.LocationID {
	if data.Level != "" {
		return data.Level
	}
	return levels.set.Levels[0].Level.ID
}

// missingDurable is measured by the enclosing prerequisite query.
func missingDurable(observations []content.ObservationID, checkpoints []content.CheckpointID, data State) []string {
	var missing []string
	for _, id := range observations {
		if !slices.ContainsFunc(data.Observations, func(record ObservationRecord) bool { return record.ID == id }) {
			missing = append(missing, string(id))
		}
	}
	for _, id := range checkpoints {
		if !slices.ContainsFunc(data.Checkpoints, func(record CheckpointRecord) bool { return record.ID == id }) {
			missing = append(missing, string(id))
		}
	}
	return missing
}

// requirementsMet is a per-record helper measured by transitions and validation.
func requirementsMet(requirements []content.Prerequisite, data State) bool {
	for _, requirement := range requirements {
		switch requirement.Kind {
		case content.PrerequisiteReceipt:
			if receiptIndex(data.Receipts, content.DeedID(requirement.ID)) < 0 {
				return false
			}
		case content.PrerequisiteBoss:
			if !has(data.Defeated, content.EncounterID(requirement.ID)) {
				return false
			}
		case content.PrerequisiteObservation:
			if len(missingDurable([]content.ObservationID{content.ObservationID(requirement.ID)}, nil, data)) != 0 {
				return false
			}
		case content.PrerequisiteCheckpoint:
			if len(missingDurable(nil, []content.CheckpointID{content.CheckpointID(requirement.ID)}, data)) != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// RequirementsMet checks typed gates against the supplied committed snapshot.
// A proposal is not a storage acknowledgment; the caller owns that distinction.
func (campaign *Campaign) RequirementsMet(ctx context.Context, snapshot Snapshot, requirements []content.Prerequisite) (_ bool, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return false, err
	}
	for _, requirement := range requirements {
		if err = requirement.Validate(); err != nil {
			return false, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	}
	return requirementsMet(requirements, snapshot.data), nil
}

func cloneObservations(source []ObservationRecord) []ObservationRecord {
	result := slices.Clone(source)
	for i := range result {
		result[i].Evidence = slices.Clone(result[i].Evidence)
		result[i].Scenes = slices.Clone(result[i].Scenes)
	}
	return result
}

func appendProgress(data *State, kind content.PrerequisiteKind, id content.PrerequisiteID) {
	data.Progress = append(data.Progress, ProgressRecord{Kind: kind, ID: id})
}
