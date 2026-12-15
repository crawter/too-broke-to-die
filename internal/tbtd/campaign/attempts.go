// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/content"
)

// ClearWork prepares rollback of physical work while retaining attempt numbers
// and committed receipts, observations and checkpoints.
func (campaign *Campaign) ClearWork(ctx context.Context, snapshot Snapshot) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)
	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	if snapshot.data.SealedEnding != "" {
		return Snapshot{}, fmt.Errorf("%w: campaign sealed", ErrBlocked)
	}
	return campaign.clearWork(ctx, snapshot), nil
}

func (campaign *Campaign) clearWork(ctx context.Context, snapshot Snapshot) Snapshot {
	defer mon.Task()(&ctx)(nil)
	data := snapshot.data
	data.Attempts = append([]Attempt(nil), data.Attempts...)
	for i := range data.Attempts {
		data.Attempts[i].Failed = ""
	}
	return Snapshot{data: data}
}

// ActiveAttempt returns a copy of the current attempt, if one is active.
func (snapshot Snapshot) ActiveAttempt() (Attempt, bool) {
	return snapshot.activeAttempt(context.Background())
}

func (snapshot Snapshot) activeAttempt(ctx context.Context) (Attempt, bool) {
	defer mon.Task()(&ctx)(nil)
	for _, attempt := range snapshot.data.Attempts {
		if attempt.Deed == snapshot.data.Active && attempt.Deed != content.DeedID("") {
			return attempt, true
		}
	}
	return Attempt{}, false
}
