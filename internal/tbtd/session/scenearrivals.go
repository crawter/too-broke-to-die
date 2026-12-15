// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"

	"too-broke-to-die/internal/tbtd/content"
)

func (service *Service) arriveLevelSceneUnit(ctx context.Context, unit content.LevelSceneUnit) (err error) {
	defer mon.Task()(&ctx)(&err)

	for _, actor := range unit.Arrivals {
		if err = service.world.CompleteArrival(ctx, actor); err != nil {
			return err
		}
	}
	return nil
}
