// Copyright (C) 2026 crawter
// All rights reserved.

package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPlayBuildsBesideContentAndForwardsArguments(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the desktop launcher targets Linux")
	}
	root := filepath.Join(t.TempDir(), "game with spaces")
	for _, dir := range []string{"scripts", "content", "bin"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile("play.sh")
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(root, "scripts", "play.sh")
	if err = os.WriteFile(launcher, data, 0600); err != nil {
		t.Fatal(err)
	}
	// A stale executable must not run when the new build fails.
	fakeGo := `#!/bin/sh
set -eu
[ "$CGO_ENABLED" = 1 ]
[ "$*" = "build -mod=readonly -o ./the-last-receipt ./cmd/tbtd" ]
[ -d content ]
[ "$COMPILE" = yes ] || exit 17
cat > ./the-last-receipt <<'GAME'
#!/bin/sh
[ "$#" = 2 ] && [ "$1" = -windowed ] && [ "$2" = -diagnostics ] || exit 3
printf 'played'
GAME
chmod +x ./the-last-receipt
`
	if err = os.WriteFile(filepath.Join(root, "bin", "go"), []byte(fakeGo), 0700); err != nil {
		t.Fatal(err)
	}
	for _, compile := range []string{"yes", "no"} {
		command := exec.CommandContext(t.Context(), "sh", launcher, "-windowed", "-diagnostics")
		command.Dir = t.TempDir()
		command.Env = append(os.Environ(), "CGO_ENABLED=0", "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"), "COMPILE="+compile)
		output, playErr := command.CombinedOutput()
		if compile == "yes" {
			if playErr != nil || string(output) != "played" {
				t.Fatalf("play: %v %q", playErr, output)
			}
		} else if command.ProcessState == nil || command.ProcessState.ExitCode() != 17 || len(output) != 0 {
			t.Fatalf("failed build: %v %q", playErr, output)
		}
	}
}
