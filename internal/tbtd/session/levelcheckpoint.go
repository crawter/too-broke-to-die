// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/content"
)

// checkpointLevelAnchor uses the same reached-anchor proposal for a contextual
// action or a completed safe interaction. Repeated requests do not write again.
func (service *Service) checkpointLevelAnchor(ctx context.Context, anchor content.AnchorID) (err error) {
	defer mon.Task()(&ctx)(&err)

	committed := service.committed.Data(ctx)
	if committed.Anchor == anchor && committed.Regrown == uint8(service.world.LimbView(ctx).Regrown) {
		return nil
	}
	if service.world.PlayerStatus().Dead {
		return fmt.Errorf("%w: checkpoint unavailable", InvalidAction)
	}
	transition, err := service.levelTransition(ctx)
	if err != nil {
		return err
	}
	transition.Checkpoint = anchor
	proposal, err := service.world.PrepareLevelProgress(ctx, transition)
	if err != nil {
		return err
	}
	destination := service.policy.State()
	if destination == StateScene {
		destination = StateActive
	}
	return service.beginCommit(ctx, proposal, OperationID{Event: fmt.Sprintf("%s/%d/%s", service.id, transition.Sequence, anchor), Sequence: transition.Sequence}, ownerLevelProgress, string(anchor), destination)
}
