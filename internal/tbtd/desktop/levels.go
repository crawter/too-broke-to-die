// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"io/fs"

	"too-broke-to-die/internal/tbtd/content"
)

// loadLevelContent requires the complete campaign and every English key before
// profile acquisition, independently of whether proxy assets are permitted.
func loadLevelContent(ctx context.Context, filesystem fs.FS) (_ *content.Campaign, _ *content.Text, err error) {
	defer mon.Task()(&ctx)(&err)

	return content.LoadCompleteCampaign(ctx, filesystem)
}

func (program *Program) levelLoadGroup(ctx context.Context, id content.LocationID) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	if id == "" {
		return "shared", nil
	}
	set, err := program.definitions.LevelData(ctx)
	if err != nil {
		return "", err
	}
	if set != nil {
		for _, document := range set.Levels {
			if document.Level.ID == id && document.Level.LoadGroup == content.LoadGroupID("level-"+string(id)) {
				return string(document.Level.LoadGroup), nil
			}
		}
	}
	return "", content.ErrInvalid.New("%s: level load group unavailable", id)
}
