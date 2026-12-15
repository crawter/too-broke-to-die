// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"slices"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

// recordedSceneDepartures restores only placements whose owning inspection was
// acknowledged. An interrupted inspection leaves its departure retryable.
func recordedSceneDepartures(ctx context.Context, document content.LevelDocument, committed campaign.Snapshot) []content.ObjectID {
	defer mon.Task()(&ctx)(nil)

	observations := committed.Data(ctx).Observations
	var departed []content.ObjectID
	for _, scene := range document.Scenes {
		if scene.Observation == "" || !slices.ContainsFunc(observations, func(record campaign.ObservationRecord) bool { return record.ID == scene.Observation }) {
			continue
		}
		for _, actor := range scene.Departures {
			if !slices.Contains(departed, actor) {
				departed = append(departed, actor)
			}
		}
	}
	return departed
}
