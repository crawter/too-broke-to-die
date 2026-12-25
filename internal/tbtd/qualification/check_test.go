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
	sourceCalls     = "mod tidy\nlint run ./...\nrun ./cmd/tbtdcontent verify -mode development-proxy\nvet ./...\nbuild ./...\nlist -find ./internal/tbtd/levels\n"
	focusedPackages = "./cmd/tbtdcontent ./internal/tbtd/content ./docs/the-last-receipt ./internal/tbtd/desktop/render ./internal/tbtd/qualification ./internal/tbtd/audiogen"
)

func focusedTests(extra string) string {
	packages := focusedPackages + extra
	return "list " + packages + "\ntest -race -timeout 22m -count=1 " + strings.ReplaceAll(packages, "./", "example.test/")
}

func TestFastCheck(t *testing.T) {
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
			wantCalls: "run ./cmd/tbtdaudio fonts\n" + generateCall + sourceCalls + focusedTests("") + "\nstart\n", wantManifest: "font\n",
		},
		{
			name:      "no marker leaves fonts absent",
			wantCalls: generateCall + sourceCalls + focusedTests("") + "\nstart\n", wantManifest: "proxy\n",
		},
		{
			name: "staged unstaged and untracked Go changes qualify without refetching fonts", marker: true, bundle: true, goChanges: true,
			wantCalls: generateCall + "list -f {{.Dir}} ./...\n" + sourceCalls + focusedTests(" ./reverted ./staged ./unstaged ./untracked") + "\nstart\n", wantManifest: "font\n",
		},
		{
			name: "failed acquisition stops before generation", marker: true, fontExit: 17, wantExit: 17,
			wantCalls: "run ./cmd/tbtdaudio fonts\n",
		},
		{
			name: "focused test failure fails the fast check", raceExit: 29, wantExit: 29,
			wantCalls: generateCall + sourceCalls + focusedTests("") + "\n", wantManifest: "proxy\n",
		},
		{
			name: "smoke failure fails the fast check", smokeExit: 31, wantExit: 31,
			wantCalls: generateCall + sourceCalls + focusedTests("") + "\nstart\n", wantManifest: "proxy\n",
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

func TestFastCheckFontRegenerationEvidence(t *testing.T) {
	for _, test := range []struct {
		name         string
		outcome      string
		want         string
		failed       bool
		wantAllBytes bool
	}{
		{name: "verified bytes", want: "Matches committed bytes: content/fonts/provenance.json"},
		{name: "acquisition failed", outcome: "acquisition", want: "Font acquisition did not complete", failed: true},
		{name: "acquisition omitted a file", outcome: "missing", want: "Missing acquired font artifact: content/fonts/provenance.json", failed: true},
		{name: "later fast failure", outcome: "fast", want: "Fast script failed after creating the font bundle", failed: true, wantAllBytes: true},
		{name: "pin verification failed", outcome: "pins", want: "failed pin verification", failed: true},
		{name: "verified artifact differs", outcome: "bytes", want: "Acquired font bytes differ from HEAD: content/fonts/OFL.txt", failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, tools := checkFixture(t)
			fontDir := filepath.Join(root, "content", "fonts")
			writeReleaseFixture(t, filepath.Join(fontDir, "FETCH"), nil, 0600)
			for _, name := range checkFontFiles() {
				writeReleaseFixture(t, filepath.Join(fontDir, name), []byte(name+"\n"), 0600)
			}
			writeReleaseFixture(t, filepath.Join(root, "scripts", "fast.sh"), []byte(`#!/bin/sh
set -eu
[ "$*" = '--base HEAD' ]
cd content/fonts
[ -f FETCH ] && [ ! -s FETCH ] || exit 97
for file in NotoSans-Regular.ttf NotoSans-Bold.ttf OFL.txt provenance.json; do
    [ ! -e "$file" ] || exit 98
done
printf 'fast observed an empty bundle\n'
[ "$OUTCOME" != acquisition ] || exit 17
for file in NotoSans-Regular.ttf NotoSans-Bold.ttf OFL.txt provenance.json; do
    [ "$OUTCOME:$file" != missing:provenance.json ] || continue
    printf '%s\n' "$file" > "$file"
done
if [ "$OUTCOME" = bytes ]; then printf 'different\n' > OFL.txt; fi
[ "$OUTCOME" != fast ] || exit 23
`), 0700)
			writeReleaseFixture(t, filepath.Join(tools, "go"), []byte(`#!/bin/sh
set -eu
[ "$*" = 'run ./cmd/tbtdaudio verify-fonts' ]
printf 'verifier invoked\n'
[ "$OUTCOME" != pins ]
`), 0700)
			command := regenerationEvidenceCommand(t, root, tools, "fonts", test.outcome)

			output, err := command.CombinedOutput()
			checkRegenerationOutcome(t, output, err, test.want, test.failed)

			if test.wantAllBytes && !strings.Contains(string(output), "Matches committed bytes: content/fonts/provenance.json") {
				t.Errorf("later failure hid successful font verification:\n%s", output)
			}
			if !strings.Contains(string(output), "fast observed an empty bundle") {
				t.Errorf("fast script did not see the prepared bundle:\n%s", output)
			}
			for _, name := range checkFontFiles() {
				if got := string(readReleaseFixture(t, filepath.Join(fontDir, name))); got != name+"\n" {
					t.Errorf("committed %s not restored: %q", name, got)
				}
			}
		})
	}
}

func TestFullCheckSnapshotRegenerationEvidence(t *testing.T) {
	for _, test := range []struct {
		name    string
		mode    string
		outcome string
		want    string
		failed  bool
	}{
		{name: "replacement", mode: "replace-snapshot", want: "replaced snapshot with committed bytes"},
		{name: "no replacement", mode: "replace-snapshot", outcome: "missing", want: "did not replace snapshot", failed: true},
		{name: "wrong replacement", mode: "replace-snapshot", outcome: "bytes", want: "Replacement snapshot differs from HEAD", failed: true},
		{name: "rejected without overwrite", mode: "reject-snapshot", want: "rejected the altered snapshot by comparison"},
		{name: "accepted mismatch", mode: "reject-snapshot", outcome: "accept", want: "accepted the altered snapshot", failed: true},
		{name: "unrelated failure", mode: "reject-snapshot", outcome: "unrelated", want: "other than solely the expected snapshot comparison", failed: true},
		{name: "comparison plus unrelated failure", mode: "reject-snapshot", outcome: "multiple", want: "other than solely the expected snapshot comparison", failed: true},
		{name: "overwritten mismatch", mode: "reject-snapshot", outcome: "overwrite", want: "changed the altered snapshot", failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, tools := checkFixture(t)
			fixtureDir := filepath.Join(root, "internal", "tbtd", "desktop", "render", "testdata", "layout", "levels")
			for _, name := range []string{"brass-stairs.txt", "pier-nine.txt"} {
				writeReleaseFixture(t, filepath.Join(fixtureDir, name), []byte("original layout\n"), 0600)
			}
			writeReleaseFixture(t, filepath.Join(root, "scripts", "full.sh"), []byte(`#!/bin/sh
set -eu
[ "$#" -eq 0 ]
cd internal/tbtd/desktop/render/testdata/layout/levels
if [ "$EVIDENCE_MODE" = replace-snapshot ]; then
    [ ! -e brass-stairs.txt ]
    [ "$(cat pier-nine.txt)" = 'original layout' ]
    printf 'full observed a missing snapshot\n'
    case "$OUTCOME" in
        missing) ;;
        bytes) printf 'different\n' > brass-stairs.txt ;;
        *) printf 'original layout\n' > brass-stairs.txt ;;
    esac
    exit 0
fi
[ "$(cat brass-stairs.txt)" = 'original layout' ]
[ "$(head -n 1 pier-nine.txt)" = 'intentionally outdated layout' ]
printf 'full observed an altered snapshot\n'
case "$OUTCOME" in
    accept) exit 0 ;;
    unrelated) printf 'linter failed\n'; exit 1 ;;
    overwrite) printf 'original layout\n' > pier-nine.txt ;;
    multiple) printf '%s\n' 'FAIL example.test/internal/tbtd/levels' ;;
esac
cat <<'RESULT'
--- FAIL: TestDrawnLayoutSnapshots (0.10s)
    --- FAIL: TestDrawnLayoutSnapshots/levels (0.08s)
        --- FAIL: TestDrawnLayoutSnapshots/levels/pier-nine (0.01s)
            layout_snapshot_test.go:249: layout snapshot changed: levels/pier-nine.txt:1
              want: intentionally outdated layout
               got: resources
FAIL
FAIL example.test/internal/tbtd/desktop/render 0.1s
FAIL
RESULT
exit 1
`), 0700)
			command := regenerationEvidenceCommand(t, root, tools, test.mode, test.outcome)

			output, err := command.CombinedOutput()
			checkRegenerationOutcome(t, output, err, test.want, test.failed)

			if !strings.Contains(string(output), "full observed ") {
				t.Errorf("full script did not see the prepared snapshot:\n%s", output)
			}
			for _, name := range []string{"brass-stairs.txt", "pier-nine.txt"} {
				if got := string(readReleaseFixture(t, filepath.Join(fixtureDir, name))); got != "original layout\n" {
					t.Errorf("committed %s not restored: %q", name, got)
				}
			}
		})
	}
}

func TestFullCheckDirectSnapshotEvidence(t *testing.T) {
	for _, test := range []struct {
		name, outcome, message string
		exit                   int
	}{
		{name: "regenerated", message: "direct renderer observed a missing snapshot"},
		{name: "wrong bytes", outcome: "stale", message: "did not restore committed snapshot bytes", exit: 1},
		{name: "renderer failed", outcome: "failure", message: "direct renderer observed a missing snapshot", exit: 37},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, tools := checkFixture(t)
			const snapshot = "internal/tbtd/desktop/render/testdata/layout/levels/brass-stairs.txt"
			fixture := filepath.Join(root, snapshot)
			writeReleaseFixture(t, fixture, []byte("committed\n"), 0600)
			writeReleaseFixture(t, filepath.Join(tools, "go"), []byte(`#!/bin/sh
set -eu
[ "$*" = 'test -race -count=1 -timeout 22m ./internal/tbtd/desktop/render' ]
snapshot=internal/tbtd/desktop/render/testdata/layout/levels/brass-stairs.txt
[ ! -e "$snapshot" ]
printf 'direct renderer observed a missing snapshot\n'
case "$OUTCOME" in
    stale) printf 'wrong\n' > "$snapshot" ;;
    failure) exit 37 ;;
    *) printf 'committed\n' > "$snapshot" ;;
esac
`), 0700)
			command := regenerationEvidenceCommand(t, root, tools, "direct-snapshot", test.outcome)

			output, err := command.CombinedOutput()
			requireCheckExit(t, output, err, test.exit)

			if !strings.Contains(string(output), test.message) || string(readReleaseFixture(t, fixture)) != "committed\n" {
				t.Errorf("incorrect evidence or failed restoration:\n%s", output)
			}
		})
	}
}

func regenerationEvidenceCommand(t *testing.T, root, tools, mode, outcome string) *exec.Cmd {
	t.Helper()
	const script = "regeneration-evidence.sh"
	path := filepath.Join("scripts", script)
	writeReleaseFixture(t, filepath.Join(root, path), readReleaseFixture(t, filepath.Join("..", "..", "..", path)), 0700)
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "--", "."},
		{"-c", "user.name=Evidence Fixture", "-c", "user.email=fixture@example.test", "commit", "-qm", "Evidence inputs"},
	} {
		git := exec.CommandContext(t.Context(), "git", args...)
		git.Dir, git.Env = root, checkEnvironment()
		if output, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	command := checkCommand(t, root, tools, script, 0, 0)
	command.Args = append(command.Args, mode)
	command.Env = append(command.Env, "EVIDENCE_MODE="+mode, "OUTCOME="+outcome)
	return command
}

func checkRegenerationOutcome(t *testing.T, output []byte, err error, want string, failed bool) {
	t.Helper()
	wantExit := 0
	if failed {
		wantExit = 1
	}
	requireCheckExit(t, output, err, wantExit)
	if !strings.Contains(string(output), want) {
		t.Errorf("missing %q in log:\n%s", want, output)
	}
}

func TestLinuxEvidenceChecksRemainIndependent(t *testing.T) {
	workflow := string(readReleaseFixture(t, filepath.Join("..", "..", "..", ".github", "workflows", "linux-checks.yml")))
	checks := []struct {
		command      string
		prerequisite string
	}{
		{command: `sh scripts/regeneration-evidence.sh fonts "${BASE_SHA:-HEAD}"`, prerequisite: "linter"},
		{command: "sh scripts/regeneration-evidence.sh replace-snapshot", prerequisite: "linter"},
		{command: "sh scripts/regeneration-evidence.sh reject-snapshot", prerequisite: "linter"},
		{command: "sh scripts/regeneration-evidence.sh direct-snapshot", prerequisite: "native"},
		{command: "sh scripts/full.sh", prerequisite: "linter"},
		{command: "sh scripts/start.sh", prerequisite: "native"},
	}

	steps := strings.Split(workflow, "\n      - name:")

	if !strings.Contains(workflow, "\non:\n  pull_request:\n  workflow_dispatch:\n") || !strings.Contains(workflow, "\n  verify:\n") {
		t.Error("verify is not configured for every pull request")
	}
	for _, check := range checks {
		run := "\n        run: sh scripts/candidate-check.sh " + check.command + "\n"
		guard := "\n        if: ${{ !cancelled() && steps." + check.prerequisite + ".outcome == 'success' }}\n"
		count := 0
		for _, step := range steps {
			if strings.Contains(step+"\n", run) {
				count++
				if !strings.Contains(step, guard) || strings.Contains(step, "continue-on-error:") {
					t.Errorf("%s must report failure independently of other evidence", check.command)
				}
			}
		}
		if count != 1 {
			t.Errorf("expected one isolated step for %s, got %d", check.command, count)
		}
	}
}

func TestCandidateCheckHelpHasNoSideEffects(t *testing.T) {
	checkEvidenceHelp(t, "candidate-check.sh", "COMMAND [ARG ...]", "disposable worktree")
}

func TestRegenerationEvidenceHelpHasNoSideEffects(t *testing.T) {
	checkEvidenceHelp(t, "regeneration-evidence.sh", "fonts [BASE]", "replace-snapshot", "reject-snapshot", "direct-snapshot")
}

func checkEvidenceHelp(t *testing.T, script string, details ...string) {
	t.Helper()
	for _, flag := range []string{"--help", "-h"} {
		t.Run(flag, func(t *testing.T) {
			root, tools := checkFixture(t)
			path := filepath.Join("scripts", script)
			writeReleaseFixture(t, filepath.Join(root, path), readReleaseFixture(t, filepath.Join("..", "..", "..", path)), 0700)
			prepareCheckChanges(t, root, false)
			if err := os.Remove(filepath.Join(root, "content", "art", "sprite.png")); err != nil {
				t.Fatal(err)
			}
			scratch := t.TempDir()
			// Detect even a transient attempt to locate the checkout or allocate a worktree.
			for _, name := range []string{"dirname", "git", "mktemp"} {
				writeReleaseFixture(t, filepath.Join(tools, name), []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" >> \"$TMPDIR/unexpected-call\"\nexit 97\n"), 0700)
			}
			command := checkCommand(t, root, tools, script, 0, 0)
			command.Env = append(command.Env, "TMPDIR="+scratch)
			command.Args = append(command.Args, flag)

			output, err := command.Output()
			requireCheckExit(t, output, err, 0)

			for _, want := range append([]string{"Usage: sh scripts/" + script}, details...) {
				if !strings.Contains(string(output), want) {
					t.Errorf("help does not describe %q:\n%s", want, output)
				}
			}
			entries, err := os.ReadDir(scratch)
			if err != nil || len(entries) != 0 {
				t.Errorf("help touched temporary storage or invoked a checkout tool: %v, %v", entries, err)
			}
			git := exec.CommandContext(t.Context(), "git", "status", "--porcelain")
			git.Dir, git.Env = root, checkEnvironment()
			status, statusErr := git.CombinedOutput()
			if statusErr != nil || len(status) != 0 {
				t.Errorf("help changed the fixture checkout: %v\n%s", statusErr, status)
			}
		})
	}
}

func TestCandidateCheckPreservesFailureAndIsolatesTheNextCheck(t *testing.T) {
	root, tools := checkFixture(t)
	const script = "candidate-check.sh"
	path := filepath.Join("scripts", script)
	writeReleaseFixture(t, filepath.Join(root, path), readReleaseFixture(t, filepath.Join("..", "..", "..", path)), 0700)
	prepareCheckChanges(t, root, false)
	scratch := t.TempDir()
	run := func(body string, wantExit int) string {
		t.Helper()
		command := checkCommand(t, root, tools, script, 0, 0)
		command.Env = append(command.Env, "TMPDIR="+scratch)
		command.Args = append(command.Args, "sh", "-eu", "-c", body)
		output, err := command.CombinedOutput()
		requireCheckExit(t, output, err, wantExit)
		return string(output)
	}

	failure := run(`rm unchanged/source.go; printf 'new\n' > leftover; exit 37`, 37)
	dirty := run(`printf 'new\n' > leftover`, 1)
	startup := run(`test -f unchanged/source.go; test ! -e leftover; test ! -e content/art/sprite.png; printf 'clean candidate\n'`, 0)

	if !strings.Contains(failure, "leftover") || !strings.Contains(dirty, "leftover") || !strings.Contains(startup, "clean candidate") {
		t.Errorf("missing independent check diagnostics:\n%s\n%s\n%s", failure, dirty, startup)
	}
	if got := string(readReleaseFixture(t, filepath.Join(root, "unchanged", "source.go"))); got != "package fixture\n" {
		t.Errorf("original checkout changed: %q", got)
	}
	entries, err := os.ReadDir(scratch)
	if err != nil || len(entries) != 0 {
		t.Errorf("check left temporary worktrees: %v, %v", entries, err)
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
	if !strings.HasSuffix(calls, focusedTests(" ./scripts ./unchanged ./unstaged")+"\nstart\n") {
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
	command.Env = append(checkEnvironment(), "CGO_ENABLED=0", "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
		"LEVELS_EXIT="+strconv.Itoa(levelsExit), "RACE_EXIT="+strconv.Itoa(raceExit))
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
    'test -race -timeout 45m -count=1 example.test/cmd/game example.test/internal/tbtd/render')
        read -r ready < test-groups
        [ "$ready" = ready ]
        printf 'race finished\n'
        exit "$RACE_EXIT"
        ;;
esac
printf '%s\n' "$*" >> calls
case "$*" in
    'test -timeout 22m ./internal/tbtd/levels') exit "$LEVELS_EXIT" ;;
    'test -race -timeout 22m -count=1 '*)
        exit "$RACE_EXIT"
        ;;
    'mod tidy'|'vet ./...'|'build ./...') ;;
    'list -find ./internal/tbtd/levels') printf '%s\n' example.test/internal/tbtd/levels ;;
    'list ./...')
        printf '%s\n' example.test/cmd/game example.test/internal/tbtd/levels example.test/internal/tbtd/render
        ;;
    'list -f {{.Dir}} ./...')
        root=$(pwd -P)
        printf '%s\n' "$root/reverted" "$root/scripts" "$root/staged" "$root/unchanged" "$root/unstaged" "$root/untracked"
        ;;
    'list ./missing/internal/tbtd/levels') exit 42 ;;
    'list ./'*)
        shift
        for package do
            printf 'example.test/%s\n' "${package#./}"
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
