// Copyright (C) 2026 crawter
// All rights reserved.

package assets

import (
	"context"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
)

// LoadLocation replaces the current location while retaining the shared set.
// Transit stops are authored as part of their corresponding location group.
// Use "ending" for the authored ending group and "shared" for the title.
func (cache *Cache) LoadLocation(ctx context.Context, location string) (err error) {
	defer mon.Task()(&ctx)(&err)
	var group string
	switch location {
	case "LOC-HOS":
		group = "location-hos"
	case "LOC-CHU":
		group = "location-chu"
	case "LOC-MIN":
		group = "location-min"
	case "LOC-INS":
		group = "location-ins"
	case "ending", "shared":
		group = location
	default:
		return content.ErrInvalid.New("%s: unknown presentation load group", location)
	}
	return cache.replaceGroup(ctx, group, false)
}

// LoadLevel replaces the current level group while retaining shared resources.
// The caller supplies the validated level ID, not a path or group name.
func (cache *Cache) LoadLevel(ctx context.Context, level content.LocationID) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = cache.check(); err != nil {
		return err
	}
	id := string(level)
	if id == "" || id[0] < 'a' || id[0] > 'z' || strings.HasSuffix(id, "-") || strings.Contains(id, "--") {
		return content.ErrInvalid.New("%s: invalid level identity", id)
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return content.ErrInvalid.New("%s: invalid level identity", id)
		}
	}

	return cache.replaceGroup(ctx, "level-"+id, false)
}

// LoadTransit retains the shared set and only the authored transit exports of
// the named institution; the previous working location is retired on success.
func (cache *Cache) LoadTransit(ctx context.Context, location string) (err error) {
	defer mon.Task()(&ctx)(&err)
	var group string
	switch location {
	case "LOC-HOS":
		group = "location-hos"
	case "LOC-CHU":
		group = "location-chu"
	case "LOC-MIN":
		group = "location-min"
	case "LOC-INS":
		group = "location-ins"
	default:
		return content.ErrInvalid.New("%s: unknown transit load group", location)
	}
	return cache.replaceGroup(ctx, group, true)
}
