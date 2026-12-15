// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/content"
)

// EndingReplay describes read-only playback of the sealed campaign ending.
type EndingReplay struct {
	CampaignEnding content.EndingID
	ReadOnly       bool
}

// ReplayEnding permits playback without another campaign transition.
func (campaign *Campaign) ReplayEnding(ctx context.Context, snapshot Snapshot) (_ EndingReplay, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return EndingReplay{}, err
	}
	if !snapshot.data.Completed {
		return EndingReplay{}, fmt.Errorf("%w: ending not complete", ErrBlocked)
	}
	return EndingReplay{CampaignEnding: snapshot.data.SealedEnding, ReadOnly: true}, nil
}
