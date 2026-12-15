//go:build !linux

// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"context"
	"os/exec"
)

// Non-Linux probes use Go's direct-child cancellation. Process-group cleanup
// evidence applies only to the Linux qualification runner.
func newProbeCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}
