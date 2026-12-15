// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"slices"
)

// levelDurableMet is a per-gate helper measured by its public query.
func levelDurableMet(observations []ObservationID, checkpoints []CheckpointID, progress CampaignProgress) bool {
	for _, id := range observations {
		if !slices.Contains(progress.Observations, id) {
			return false
		}
	}
	for _, id := range checkpoints {
		if !slices.Contains(progress.Checkpoints, id) {
			return false
		}
	}
	return true
}

func validateLevelProgress(ctx context.Context, progress CampaignProgress) (err error) {
	defer mon.Task()(&ctx)(&err)

	registry := CanonicalRegistry(ctx)
	if len(progress.Narratives) != 0 || progress.Permit || progress.Consent || (progress.SealedEnding != "" && progress.SealedEnding != registry.Ending) {
		return ErrInvalid.New("incompatible level progress")
	}
	if progress.Level != "" && !slices.ContainsFunc(registry.Levels, func(level LevelRegistration) bool { return level.ID == progress.Level }) {
		return ErrInvalid.New("unknown progress level %s", progress.Level)
	}
	known := make(map[Prerequisite]bool)
	for _, task := range registry.Tasks {
		known[Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(task.ID)}] = true
	}
	for _, boss := range registry.Bosses {
		known[Prerequisite{Kind: PrerequisiteBoss, ID: PrerequisiteID(boss.ID)}] = true
	}
	for _, observation := range registry.Observations {
		known[Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(observation.ID)}] = true
	}
	for _, level := range registry.Levels {
		if level.Checkpoint != "" {
			known[Prerequisite{Kind: PrerequisiteCheckpoint, ID: PrerequisiteID(level.Checkpoint)}] = true
		}
	}
	var keys []Prerequisite
	for _, id := range progress.Certified {
		keys = append(keys, Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(id)})
	}
	for _, id := range progress.Defeated {
		keys = append(keys, Prerequisite{Kind: PrerequisiteBoss, ID: PrerequisiteID(id)})
	}
	for _, id := range progress.Observations {
		keys = append(keys, Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(id)})
	}
	for _, id := range progress.Checkpoints {
		keys = append(keys, Prerequisite{Kind: PrerequisiteCheckpoint, ID: PrerequisiteID(id)})
	}
	for _, key := range keys {
		if !known[key] {
			return ErrInvalid.New("unknown or duplicate progress %s", key.ID)
		}
		delete(known, key)
	}
	return nil
}
