// Copyright (C) 2026 crawter
// All rights reserved.

//go:build !campaign_replay

package desktop

import (
	"context"

	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/session"
)

type campaignReplay struct{}

func (*campaignReplay) active() bool { return false }

func (*campaignReplay) progressStore(store *persistence.Store) session.ProgressStore {
	return store
}

func (*campaignReplay) run(ctx context.Context, native *raylibFrames) (err error) {
	defer mon.Task()(&ctx)(&err)

	return native.program.runFramesWith(ctx, native)
}

func (*campaignReplay) command(_ context.Context, _ *Program, _ session.FrameView, input session.FrameCommand) (session.FrameCommand, error) {
	return input, nil
}
