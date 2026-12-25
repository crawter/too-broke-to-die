// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const (
	generateCall    = "run ./cmd/tbtdcontent generate\n"
	sourceCalls     = "mod tidy\nlint run ./...\nrun ./cmd/tbtdcontent verify -mode development-proxy\nvet ./...\nbuild ./...\n"
	focusedPackages = "./cmd/tbtdcontent ./internal/tbtd/content ./docs/the-last-receipt ./internal/tbtd/desktop/render ./internal/tbtd/qualification"
)

func focusedTests(module, extra string) string {
	packages := focusedPackages + extra
	return "list " + packages + "\ntest -race -timeout 22m -count=1 " + strings.ReplaceAll(packages, "./", module+"/")
}

func checkoutModule(t *testing.T) string {
	t.Helper()
	manifest := readReleaseFixture(t, filepath.Join("..", "..", "..", "go.mod"))
	for _, line := range strings.Split(string(manifest), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "module" {
			return fields[1]
		}
	}
	t.Fatal("go.mod is missing its module directive")
	return ""
}

func TestFastCheck(t *testing.T) {
	module := checkoutModule(t)
	for _, test := range []struct {
		name         string
		marker       bool
		bundle       bool
		goChanges    bool
		fontExit     int
		raceExit     int
		smokeExit    int
		wantExit     int
		wantCalls    string
		wantManifest string
	}{
		{
			name: "art-only change keeps picture checks and fetches fonts before generation", marker: true,
			wantCalls: "run ./cmd/tbtdaudio fonts\n" + generateCall + sourceCalls + focusedTests(module, "") + "\nstart\n", wantManifest: "font\n",
		},
		{
			name:      "no marker leaves fonts absent",
			wantCalls: generateCall + sourceCalls + focusedTests(module, "") + "\nstart\n", wantManifest: "proxy\n",
		},
		{
			name: "staged unstaged and untracked Go changes qualify without refetching fonts", marker: true, bundle: true, goChanges: true,
			wantCalls: generateCall + "list -f {{.Dir}} ./...\n" + sourceCalls + focusedTests(module, " ./reverted ./staged ./unstaged ./untracked") + "\nstart\n", wantManifest: "font\n",
		},
		{
			name: "failed acquisition stops before generation", marker: true, fontExit: 17, wantExit: 17,
			wantCalls: "run ./cmd/tbtdaudio fonts\n",
		},
		{
			name: "focused test failure fails the fast check", raceExit: 29, wantExit: 29,
			wantCalls: generateCall + sourceCalls + focusedTests(module, "") + "\n", wantManifest: "proxy\n",
		},
		{
			name: "smoke failure fails the fast check", smokeExit: 31, wantExit: 31,
			wantCalls: generateCall + sourceCalls + focusedTests(module, "") + "\nstart\n", wantManifest: "proxy\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, tools := checkFixture(t)
			prepareCheckChanges(t, root, test.goChanges)
			fontDir := filepath.Join(root, "content", "fonts")
			if test.marker {
				marker := readReleaseFixture(t, filepath.Join("..", "..", "..", "content", "fonts", "FETCH"))
				if len(marker) != 0 {
					t.Fatal("the committed font fetch marker must be empty")
				}
				writeReleaseFixture(t, filepath.Join(fontDir, "FETCH"), marker, 0600)
			}
			if test.bundle {
				for _, name := range checkFontFiles() {
					writeReleaseFixture(t, filepath.Join(fontDir, name), []byte("installed\n"), 0600)
				}
			}
			command := checkCommand(t, root, tools, "fast.sh", 0, test.raceExit)
			command.Env = append(command.Env, "FONT_EXIT="+strconv.Itoa(test.fontExit), "SMOKE_EXIT="+strconv.Itoa(test.smokeExit))

			output, err := command.CombinedOutput()
			requireCheckExit(t, output, err, test.wantExit)

			if got := string(readReleaseFixture(t, filepath.Join(root, "calls"))); got != "mod tidy\nformat -l -w .\n"+test.wantCalls {
				t.Errorf("unexpected fast check commands:\n%s", got)
			}
			manifest := filepath.Join(root, "content", "manifest.json")
			if test.wantManifest == "" {
				if _, err = os.Stat(manifest); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("unexpected manifest after acquisition failure: %v", err)
				}
			} else if got := string(readReleaseFixture(t, manifest)); got != test.wantManifest {
				t.Errorf("retained manifest = %q; want %q", got, test.wantManifest)
			}
			for _, name := range checkFontFiles() {
				path := filepath.Join(fontDir, name)
				switch {
				case test.bundle:
					if got := string(readReleaseFixture(t, path)); got != "installed\n" {
						t.Errorf("installed %s changed: %q", name, got)
					}
				case test.marker && test.fontExit == 0:
					if got := string(readReleaseFixture(t, path)); got != "downloaded\n" {
						t.Errorf("downloaded %s was not retained: %q", name, got)
					}
				default:
					if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("unexpected font file %s: %v", name, err)
					}
				}
			}
		})
	}
}

func TestFullCheckRunsAndWaitsForBothTestGroups(t *testing.T) {
	for _, test := range []struct {
		name       string
		levelsExit int
		raceExit   int
		wantExit   int
	}{
		{name: "successful groups"},
		{name: "levels failure is propagated", levelsExit: 23, wantExit: 23},
		{name: "race failure is propagated", raceExit: 29, wantExit: 29},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, tools := checkFixture(t)
			// Neither test group can finish until both have started.
			fifo := exec.CommandContext(t.Context(), "mkfifo", filepath.Join(root, "test-groups"))
			if output, err := fifo.CombinedOutput(); err != nil {
				t.Fatalf("mkfifo: %v\n%s", err, output)
			}
			command := checkCommand(t, root, tools, "full.sh", test.levelsExit, test.raceExit)

			output, err := command.CombinedOutput()
			requireCheckExit(t, output, err, test.wantExit)

			if got := string(readReleaseFixture(t, filepath.Join(root, "calls"))); got != generateCall+sourceCalls+"list ./...\n" {
				t.Errorf("unexpected full check commands:\n%s", got)
			}
			if !strings.Contains(string(output), "levels finished") || !strings.Contains(string(output), "race finished") {
				t.Errorf("source check did not wait for both test groups:\n%s", output)
			}
		})
	}
}

// Do not inherit a calling hook's worktree, object store or staging index.
func checkEnvironment() []string {
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GIT_") {
			env = append(env, entry)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
}

func prepareCheckChanges(t *testing.T, root string, goChanges bool) {
	t.Helper()
	git := func(args ...string) {
		t.Helper()
		command := exec.CommandContext(t.Context(), "git", args...)
		command.Dir = root
		command.Env = checkEnvironment()
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	git("init", "-q")
	for _, dir := range []string{"reverted", "staged", "unstaged", "unchanged"} {
		writeReleaseFixture(t, filepath.Join(root, dir, "source.go"), []byte("package fixture\n"), 0600)
	}
	git("add", "--", "scripts", "reverted", "staged", "unstaged", "unchanged")
	git("-c", "user.name=Check Fixture", "-c", "user.email=fixture@example.test", "commit", "-qm", "Initial packages")
	writeReleaseFixture(t, filepath.Join(root, "content", "art", "sprite.png"), []byte("art fixture\n"), 0600)
	if goChanges {
		for _, dir := range []string{"reverted", "staged", "unstaged", "untracked"} {
			writeReleaseFixture(t, filepath.Join(root, dir, "source.go"), []byte("package fixture\n\nconst Changed = true\n"), 0600)
		}
		git("add", "--", "staged", "reverted")
		// This package has no net change against HEAD, but its index and worktree differ.
		writeReleaseFixture(t, filepath.Join(root, "reverted", "source.go"), []byte("package fixture\n"), 0600)
	}
}

func TestFastCheckIncludesCommittedAndLocalChanges(t *testing.T) {
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "parent-index"))
	root, tools := checkFixture(t)
	prepareCheckChanges(t, root, false)
	writeReleaseFixture(t, filepath.Join(root, "unchanged", "source.go"), []byte("package fixture\nconst Previous = 1\n"), 0600)
	commit := exec.CommandContext(t.Context(), "git", "-c", "user.name=Check Fixture", "-c", "user.email=fixture@example.test",
		"commit", "-qm", "Previous attempt", "--", "unchanged/source.go")
	commit.Dir = root
	commit.Env = checkEnvironment()
	if output, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("commit: %v\n%s", err, output)
	}
	writeReleaseFixture(t, filepath.Join(root, "unstaged", "source.go"), []byte("package fixture\nconst Next = 2\n"), 0600)
	command := checkCommand(t, root, tools, "fast.sh", 0, 0)
	writeReleaseFixture(t, filepath.Join(root, "scripts", "play.sh"), []byte("#!/bin/sh\n"), 0700)
	command.Args = append(command.Args, "--base", "HEAD^")
	command.Env = append(command.Env, "SMOKE_EXIT=0")
	output, err := command.CombinedOutput()
	requireCheckExit(t, output, err, 0)
	if _, err := os.Stat(os.Getenv("GIT_INDEX_FILE")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture touched the parent Git index: %v", err)
	}
	calls := string(readReleaseFixture(t, filepath.Join(root, "calls")))
	if !strings.HasSuffix(calls, focusedTests(checkoutModule(t), " ./scripts ./unchanged ./unstaged")+"\nstart\n") {
		t.Errorf("missing committed or local package, or wrong order:\n%s", calls)
	}
}

func TestFastCheckRejectsUnknownBaseBeforeWriting(t *testing.T) {
	root, tools := checkFixture(t)
	prepareCheckChanges(t, root, false)
	command := checkCommand(t, root, tools, "fast.sh", 0, 0)
	command.Args = append(command.Args, "--base", "missing-revision")
	if output, err := command.CombinedOutput(); err == nil {
		t.Fatalf("unknown revision accepted: %s", output)
	}
	if _, err := os.Stat(filepath.Join(root, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tools ran before checking the revision: %v", err)
	}
}

func TestFocusedLevelsOnly(t *testing.T) {
	for _, status := range []int{0, 23} {
		root, tools := checkFixture(t)
		writeReleaseFixture(t, filepath.Join(root, "content", "manifest.json"), []byte("existing\n"), 0600)
		command := checkCommand(t, root, tools, "check.sh", status, 0)
		command.Args = append(command.Args, "./internal/tbtd/levels")
		output, err := command.CombinedOutput()
		requireCheckExit(t, output, err, status)
		if got := string(readReleaseFixture(t, filepath.Join(root, "calls"))); got != sourceCalls+"list ./internal/tbtd/levels\ntest -timeout 22m ./internal/tbtd/levels\n" {
			t.Errorf("unexpected levels-only commands:\n%s", got)
		}
	}
}

func TestCheckRejectsUnknownLevelsPath(t *testing.T) {
	root, tools := checkFixture(t)
	writeReleaseFixture(t, filepath.Join(root, "content", "manifest.json"), []byte("existing\n"), 0600)
	command := checkCommand(t, root, tools, "check.sh", 0, 0)
	command.Args = append(command.Args, "./missing/internal/tbtd/levels")
	output, err := command.CombinedOutput()
	requireCheckExit(t, output, err, 42)
}

func checkCommand(t *testing.T, root, tools, script string, levelsExit, raceExit int) *exec.Cmd {
	t.Helper()
	command := exec.CommandContext(t.Context(), "timeout", "10", "sh", filepath.Join("scripts", script))
	command.Dir = root
	// The scripts must enable snapshot writes themselves, even when the parent check enables them.
	command.Env = append(checkEnvironment(), "CGO_ENABLED=0", "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CHECK_MODULE="+checkoutModule(t), "RECEIPT_WRITE_LAYOUT_SNAPSHOTS=", "LEVELS_EXIT="+strconv.Itoa(levelsExit), "RACE_EXIT="+strconv.Itoa(raceExit))
	return command
}

func requireCheckExit(t *testing.T, output []byte, err error, wantExit int) {
	t.Helper()
	if wantExit != 0 {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != wantExit {
			t.Fatalf("check exit = %v; want %d\n%s", err, wantExit, output)
		}
	} else if err != nil {
		t.Fatalf("check: %v\n%s", err, output)
	}
}

func checkFontFiles() []string {
	return []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "OFL.txt", "provenance.json"}
}

func checkFixture(t *testing.T) (root, tools string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the source and startup checks target Linux")
	}
	root, tools = t.TempDir(), t.TempDir()
	for _, name := range []string{"fast.sh", "full.sh", "check.sh", "check-changes.sh"} {
		path := filepath.Join("scripts", name)
		data := readReleaseFixture(t, filepath.Join("..", "..", "..", path))
		writeReleaseFixture(t, filepath.Join(root, path), data, 0700)
	}
	if err := os.MkdirAll(filepath.Join(root, "content", "fonts"), 0700); err != nil {
		t.Fatal(err)
	}
	writeReleaseFixture(t, filepath.Join(root, "scripts", "start.sh"), []byte(`#!/bin/sh
set -eu
[ "$CGO_ENABLED" = 1 ]
[ -s content/manifest.json ]
printf 'start\n' >> calls
exit "$SMOKE_EXIT"
`), 0700)
	writeReleaseFixture(t, filepath.Join(tools, "gofmt"), []byte(`#!/bin/sh
if [ "$*" = '-l -w .' ]; then printf 'format %s\n' "$*" >> calls; fi
`), 0700)
	writeReleaseFixture(t, filepath.Join(tools, "golangci-lint"), []byte(`#!/bin/sh
printf 'lint %s\n' "$*" >> calls
`), 0700)
	writeReleaseFixture(t, filepath.Join(tools, "go"), []byte(`#!/bin/sh
set -eu
[ "$CGO_ENABLED" = 1 ]
case "$*" in
    'test -timeout 45m ./internal/tbtd/levels')
        printf 'ready\n' > test-groups
        printf 'levels finished\n'
        exit "$LEVELS_EXIT"
        ;;
    "test -race -timeout 45m -count=1 $CHECK_MODULE/cmd/game $CHECK_MODULE/internal/tbtd/render")
        read -r ready < test-groups
        [ "$ready" = ready ]
        [ "$RECEIPT_WRITE_LAYOUT_SNAPSHOTS" = 1 ]
        printf 'race finished\n'
        exit "$RACE_EXIT"
        ;;
esac
printf '%s\n' "$*" >> calls
case "$*" in
    'test -timeout 22m ./internal/tbtd/levels') exit "$LEVELS_EXIT" ;;
    'test -race -timeout 22m -count=1 '*)
        [ "$RECEIPT_WRITE_LAYOUT_SNAPSHOTS" = 1 ]
        exit "$RACE_EXIT"
        ;;
    'mod tidy'|'vet ./...'|'build ./...') ;;
    'list ./...')
        printf '%s\n' "$CHECK_MODULE/cmd/game" "$CHECK_MODULE/internal/tbtd/levels" "$CHECK_MODULE/internal/tbtd/render"
        ;;
    'list -f {{.Dir}} ./...')
        root=$(pwd -P)
        printf '%s\n' "$root/reverted" "$root/scripts" "$root/staged" "$root/unchanged" "$root/unstaged" "$root/untracked"
        ;;
    'list ./missing/internal/tbtd/levels') exit 42 ;;
    'list ./'*)
        shift
        for package do
            printf '%s/%s\n' "$CHECK_MODULE" "${package#./}"
        done
        ;;
    'run ./cmd/tbtdaudio fonts')
        [ "$FONT_EXIT" -eq 0 ] || exit "$FONT_EXIT"
        for name in NotoSans-Regular.ttf NotoSans-Bold.ttf OFL.txt provenance.json; do
            printf 'downloaded\n' > "content/fonts/$name"
        done
        ;;
    'run ./cmd/tbtdcontent generate')
        kind=proxy
        if [ -f content/fonts/provenance.json ]; then
            for name in NotoSans-Regular.ttf NotoSans-Bold.ttf OFL.txt; do
                [ -s "content/fonts/$name" ]
            done
            kind=font
        fi
        printf '%s\n' "$kind" > content/manifest.json
        ;;
    'run ./cmd/tbtdcontent verify -mode development-proxy') [ -s content/manifest.json ] ;;
    *) exit 99 ;;
esac
`), 0700)
	return root, tools
}
