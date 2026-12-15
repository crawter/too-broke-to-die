// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"io/fs"

	"too-broke-to-die/internal/tbtd/content"
)

// loadLevelContent validates the installed subset and every required English key
// before profile acquisition. Registered later destinations may be absent.
func loadLevelContent(ctx context.Context, filesystem fs.FS) (_ *content.Campaign, _ *content.Text, err error) {
	defer mon.Task()(&ctx)(&err)

	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		return nil, nil, err
	}
	text, err := content.LoadEnglish(ctx, filesystem)
	if err != nil {
		return nil, nil, err
	}
	if err = set.Validate(content.Incremental, text); err != nil {
		return nil, nil, err
	}
	if err = text.ValidateSharedKeys(ctx); err != nil {
		return nil, nil, err
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		return nil, nil, err
	}
	definitions, err := content.NewLevelCampaign(ctx, set)
	if err != nil {
		return nil, nil, err
	}
	return definitions, text, nil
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
