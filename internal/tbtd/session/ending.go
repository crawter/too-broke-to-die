// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/content"
)

// ReplayLevelEnding opens the authored final receipt without a campaign write.
const ReplayLevelEnding MenuAction = "replay_ending"

func (service *Service) replayLevelEnding(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.policy.State() != StateEnd || service.pending != nil || service.world == nil || service.levels.current != nil || len(service.levels.queue) != 0 {
		return fmt.Errorf("%w: ending replay unavailable", InvalidAction)
	}
	replay, err := service.campaign.ReplayEnding(ctx, service.committed)
	if err != nil {
		return err
	}
	document, err := service.world.LevelContent(ctx)
	if err != nil {
		return err
	}
	ending := document.Level.Ending
	if ending == nil || ending.ID != replay.CampaignEnding {
		return fmt.Errorf("%w: sealed ending unavailable", ContentInvalid)
	}
	for _, scene := range document.Scenes {
		if scene.ID != ending.Scene {
			continue
		}
		if scene.Trigger.Kind != content.TriggerReceiptCommitted || scene.Trigger.Receipt != ending.Closing {
			return fmt.Errorf("%w: ending receipt scene binding", ContentInvalid)
		}
		service.levels.queue = append(service.levels.queue, scene)
		service.levels.rereading = true
		return service.openNextLevelScene(ctx)
	}
	return fmt.Errorf("%w: ending scene unavailable", ContentInvalid)
}
