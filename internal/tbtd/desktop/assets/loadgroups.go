// Copyright (C) 2026 crawter
// All rights reserved.

package assets

import (
	"context"

	"too-broke-to-die/internal/tbtd/content"
)

// LoadShared releases level resources while keeping the shared title inventory.
func (cache *Cache) LoadShared(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	return cache.replaceGroup(ctx, "shared")
}

// LoadLevel replaces the current level group while retaining shared resources.
// The caller supplies a level identity, never a filesystem path or group name.
func (cache *Cache) LoadLevel(ctx context.Context, level content.LocationID) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = cache.check(); err != nil {
		return err
	}
	if !content.ValidCampaignID(string(level)) {
		return content.ErrInvalid.New("%s: invalid level identity", level)
	}
	return cache.replaceGroup(ctx, "level-"+string(level))
}
