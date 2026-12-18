// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func newProbeCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	defer mon.Task()(&ctx)(nil)

	process := exec.CommandContext(ctx, name, args...)
	process.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	process.Cancel = func() error {
		// Kill the owned process group, including shell/test descendants, so a
		// timed-out qualification cannot leave the game or another check alive.
		killErr := syscall.Kill(-process.Process.Pid, syscall.SIGKILL)
		if errors.Is(killErr, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return killErr
	}

	return process
}
