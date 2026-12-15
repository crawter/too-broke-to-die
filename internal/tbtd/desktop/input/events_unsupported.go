// Copyright (C) 2026 crawter
// All rights reserved.

//go:build !linux || !cgo || nocgo || rgfw || drm || sdl || sdl3 || android || memory

package input

import (
	"context"
)

func attachNativeEvents(ctx context.Context, _ *eventQueue) (_ func(), err error) {
	defer mon.Task()(&ctx)(&err)

	return nil, errNativeEvents
}
