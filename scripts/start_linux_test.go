// Copyright (C) 2026 crawter
// All rights reserved.

package scripts

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStartupSmokeCleansUpUnresponsiveDisplay(t *testing.T) {
	for _, test := range []struct {
		name        string
		ready       string
		probeStatus string
		exit        int
		message     string
	}{
		{name: "display never announces readiness", ready: "no", probeStatus: "0", exit: 1, message: "no virtual display"},
		{name: "campaign probe fails", ready: "yes", probeStatus: "7", exit: 7, message: "campaign probe failed"},
		{name: "checks finish successfully", ready: "yes", probeStatus: "0", exit: 0, message: "Startup checks and cleanup completed."},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			scratch := filepath.Join(root, "tmp")
			for _, dir := range []string{"content", "scripts", "bin", "tmp"} {
				if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			script, err := os.ReadFile("start.sh")
			if err != nil {
				t.Fatal(err)
			}
			start := filepath.Join(root, "scripts", "start.sh")
			writeSmokeFixture(t, start, string(script))
			writeSmokeFixture(t, filepath.Join(root, "bin", "Xvfb"), `#!/bin/sh
trap '' TERM
if [ "$RECEIPT_TEST_READY" = yes ]; then
	printf '23\n' >&3
fi
exec sleep 120
`)
			writeSmokeFixture(t, filepath.Join(root, "bin", "go"), `#!/bin/sh
case "$1" in
	build) cp ./bin/game "$3" && chmod +x "$3" ;;
	test)
		for arg
		do
			if [ "$arg" = './internal/tbtd/levels' ]; then
				if [ "$RECEIPT_TEST_PROBE_STATUS" != 0 ]; then
					echo 'campaign probe failed' >&2
				fi
				exit "$RECEIPT_TEST_PROBE_STATUS"
			fi
		done ;;
	*) exit 2 ;;
esac
`)
			writeSmokeFixture(t, filepath.Join(root, "bin", "game"), `#!/bin/sh
trap 'exit 0' TERM
profile=$XDG_DATA_HOME/hexforge/the-last-receipt
mkdir -p "$profile/campaigns/fixture" "$profile/logs"
printf '"quay-start"\n' > "$profile/campaigns/fixture/progress.fixture.json"
printf '"name":"frame_duration"\n' > "$profile/logs/current.jsonl"
printf 'event=desktop_first_frame\n'
while :; do sleep 1; done
`)
			const regressionDeadline = 30 * time.Second
			ctx, cancel := context.WithTimeout(t.Context(), regressionDeadline)
			defer cancel()
			command := exec.CommandContext(ctx, "sh", start)
			command.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"), "CC=true", "TMPDIR="+scratch, "RECEIPT_TEST_READY="+test.ready, "RECEIPT_TEST_PROBE_STATUS="+test.probeStatus)
			command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			command.Cancel = func() error {
				err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
				if errors.Is(err, syscall.ESRCH) {
					return os.ErrProcessDone
				}
				return err
			}

			output, runErr := command.CombinedOutput()
			if ctx.Err() != nil || command.ProcessState == nil || command.ProcessState.ExitCode() != test.exit {
				t.Fatalf("startup script did not return status %d before its deadline: %v\n%s", test.exit, runErr, output)
			}

			if log := string(output); !strings.Contains(log, test.message) || !strings.Contains(log, "forced the private display to stop") {
				t.Fatalf("missing failure or display escalation: %s", log)
			}
			entries, err := os.ReadDir(scratch)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("startup script left temporary files: %v", entries)
			}
		})
	}
}

func writeSmokeFixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
}
