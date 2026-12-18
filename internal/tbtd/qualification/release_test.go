// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

type releaseFixture struct {
	root   string
	parent string
	tools  string
	calls  string
}

func newReleaseFixture(t *testing.T) releaseFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the release maintenance script targets Linux")
	}
	fixture := releaseFixture{
		root:   filepath.Join(t.TempDir(), "candidate with spaces"),
		parent: filepath.Join(t.TempDir(), "evidence with spaces"),
		tools:  filepath.Join(t.TempDir(), "tools with spaces"),
	}
	for _, directory := range []string{fixture.root, fixture.parent, fixture.tools} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	fixture.calls = filepath.Join(fixture.root, "calls")
	for _, tool := range []string{"sh", "dirname", "mktemp", "date", "cp", "cmp", "sha256sum", "find", "gofmt"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Symlink(path, filepath.Join(fixture.tools, tool)); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "release-verify.sh"))
	if err != nil {
		t.Fatal(err)
	}
	writeReleaseFixture(t, filepath.Join(fixture.root, "scripts", "release-verify.sh"), data, 0700)
	writeReleaseFixture(t, filepath.Join(fixture.root, "content", "manifest.json"), []byte("inherited stale fixture\n"), 0600)
	// No actual check script, qualification runner, packaging or Go compiler is
	// executed by these orchestration tests. Those boundaries have their own tests.
	for name, script := range map[string]string{
		"check.sh":   "#!/bin/sh\nprintf 'synthetic aggregate check\\n'\nexit \"$RELEASE_AGGREGATE_EXIT\"\n",
		"qualify.sh": "#!/bin/sh\nprintf 'synthetic qualification boundary, not qualification evidence\\n'\n",
		"package.sh": "#!/bin/sh\nprintf 'synthetic package boundary, not an archive\\n'\n",
	} {
		writeReleaseFixture(t, filepath.Join(fixture.root, "scripts", name), []byte(script), 0700)
	}
	writeReleaseFixture(t, filepath.Join(fixture.tools, "git"), []byte("#!/bin/sh\nprintf 'synthetic source identity\\n'\n"), 0700)
	writeReleaseFixture(t, filepath.Join(fixture.tools, "golangci-lint"), []byte("#!/bin/sh\nexit 0\n"), 0700)
	writeReleaseFixture(t, filepath.Join(fixture.tools, "go"), []byte(`#!/bin/sh
printf '%s\n' "$*" >> "$RELEASE_CALLS"
if [ "$1" = test ]; then
    printf '%s' "${RELEASE_TEST_EVENTS:-}"
    if [ "$2" = -race ]; then exit "${RELEASE_RACE_EXIT:-0}"; fi
    exit "${RELEASE_TEST_EXIT:-0}"
fi
if [ "$1" = run ] && [ "$2" = ./cmd/tbtdcontent ]; then
    case "$3" in
        generate)
            if [ "$RELEASE_GENERATE_EXIT" -ne 0 ]; then exit "$RELEASE_GENERATE_EXIT"; fi
            printf 'generated synthetic inventory\n' > content/manifest.json
            ;;
        verify)
            mode=release
            if [ "$#" -eq 5 ]; then mode=$5; fi
            if [ "$mode" = "$RELEASE_MUTATE" ]; then
                printf 'illicit verification mutation\n' > content/manifest.json
            fi
            if [ "$mode" = release ]; then exit "$RELEASE_RELEASE_EXIT"; fi
            ;;
        *) exit 99 ;;
    esac
fi
`), 0700)
	return fixture
}

func (fixture releaseFixture) run(t *testing.T, arguments, environment []string) ([]byte, error) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "sh", append([]string{filepath.Join(fixture.root, "scripts", "release-verify.sh")}, arguments...)...)
	command.Dir = fixture.root
	command.Env = append(os.Environ(), "PATH="+fixture.tools, "RELEASE_CALLS="+fixture.calls,
		"RELEASE_TEST_EVENTS=", "RELEASE_TEST_EXIT=0", "RELEASE_RACE_EXIT=0")
	command.Env = append(command.Env, environment...)
	return command.CombinedOutput()
}

func TestReleaseMaintenanceFreezesGeneratedBytesAndRecordsFailures(t *testing.T) {
	for _, test := range []struct {
		name          string
		generateExit  string
		releaseExit   string
		aggregateExit string
		mutate        content.VerifyMode
		omitLint      bool
		wantFailure   bool
		wantStatuses  map[string]string
		wantManifest  string
	}{
		{
			name: "release rejection retains snapshot and independent checks", generateExit: "0", releaseExit: "19", aggregateExit: "23", wantFailure: true,
			wantStatuses: map[string]string{"generate": "PASS", "snapshot": "PASS", "release-verify": "FAIL", "release-read-only": "PASS", "source-check": "FAIL", "vet": "PASS", "tests": "PASS", "race": "PASS", "qualification": "PASS", "package": "PASS", "final-read-only": "PASS"},
			wantManifest: "generated synthetic inventory\n",
		},
		{
			name: "verification cannot repair or mutate inventory", generateExit: "0", releaseExit: "0", aggregateExit: "0", mutate: content.VerifyDevelopmentProxy, wantFailure: true,
			wantStatuses: map[string]string{"proxy-verify": "PASS", "proxy-read-only": "FAIL", "release-read-only": "FAIL", "final-read-only": "FAIL", "package": "PASS"},
			wantManifest: "illicit verification mutation\n",
		},
		{
			name: "failed generation cannot qualify inherited bytes", generateExit: "17", releaseExit: "19", aggregateExit: "23", wantFailure: true,
			wantStatuses: map[string]string{"generate": "FAIL", "snapshot": "UNEXECUTED", "inventory": "UNEXECUTED", "proxy-read-only": "UNEXECUTED", "release-read-only": "UNEXECUTED", "final-read-only": "UNEXECUTED", "tests": "PASS", "race": "PASS"},
			wantManifest: "inherited stale fixture\n",
		},
		{
			name: "unavailable linter does not invent an execution", generateExit: "0", releaseExit: "0", aggregateExit: "0", omitLint: true, wantFailure: true,
			wantStatuses: map[string]string{"lint": "UNEXECUTED", "vet": "PASS", "tests": "PASS", "package": "PASS"},
			wantManifest: "generated synthetic inventory\n",
		},
		{
			name: "successful maintenance keeps generated inventory", generateExit: "0", releaseExit: "0", aggregateExit: "0",
			wantStatuses: map[string]string{"generate": "PASS", "snapshot": "PASS", "proxy-read-only": "PASS", "release-read-only": "PASS", "final-read-only": "PASS", "package": "PASS"},
			wantManifest: "generated synthetic inventory\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newReleaseFixture(t)
			if test.omitLint {
				if err := os.Remove(filepath.Join(fixture.tools, "golangci-lint")); err != nil {
					t.Fatal(err)
				}
			}
			environment := []string{"RELEASE_GENERATE_EXIT=" + test.generateExit, "RELEASE_RELEASE_EXIT=" + test.releaseExit, "RELEASE_AGGREGATE_EXIT=" + test.aggregateExit, "RELEASE_MUTATE=" + string(test.mutate)}

			output, err := fixture.run(t, []string{"--output", fixture.parent}, environment)
			if test.wantFailure {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Fatalf("maintenance did not retain failures: %v\n%s", err, output)
				}
			} else if err != nil {
				t.Fatalf("maintenance: %v\n%s", err, output)
			}

			entries, err := os.ReadDir(fixture.parent)
			if err != nil || len(entries) != 1 {
				t.Fatalf("missing isolated evidence directory: %v, %v", entries, err)
			}
			artifacts := filepath.Join(fixture.parent, entries[0].Name())
			for label, want := range test.wantStatuses {
				if got := string(readReleaseFixture(t, filepath.Join(artifacts, label+".status"))); got != want+"\n" {
					t.Errorf("%s = %q; want %s", label, got, want)
				}
			}
			for label, want := range map[string]string{"generate": test.generateExit, "release-verify": test.releaseExit, "source-check": test.aggregateExit} {
				if got := string(readReleaseFixture(t, filepath.Join(artifacts, label+".exit"))); got != want+"\n" {
					t.Errorf("%s lost actual exit %s: %q", label, want, got)
				}
			}
			if got := string(readReleaseFixture(t, filepath.Join(artifacts, "source-check.log"))); got != "synthetic aggregate check\n" {
				t.Errorf("lost aggregate command output: %q", got)
			}
			if got := string(readReleaseFixture(t, filepath.Join(fixture.root, "content", "manifest.json"))); got != test.wantManifest {
				t.Errorf("maintenance concealed inventory changes: %q", got)
			}
			calls := string(readReleaseFixture(t, fixture.calls))
			if strings.Count(calls, "run ./cmd/tbtdcontent generate\n") != 1 || strings.Contains(calls, "tbtdaudio") {
				t.Errorf("maintenance regenerated after verification or produced media: %s", calls)
			}
			if got := readReleaseFixture(t, filepath.Join(artifacts, "release-verify.argv")); !bytes.Equal(got, []byte("go\x00run\x00./cmd/tbtdcontent\x00verify\x00")) {
				t.Errorf("lost exact default-release argv: %q", got)
			}
			if test.omitLint {
				for _, suffix := range []string{".started", ".exit"} {
					if _, err = os.Stat(filepath.Join(artifacts, "lint"+suffix)); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("unavailable linter invented execution metadata: %v", err)
					}
				}
			}
			if test.generateExit == "0" {
				if got := string(readReleaseFixture(t, filepath.Join(artifacts, "manifest.generated.json"))); got != "generated synthetic inventory\n" {
					t.Errorf("verification changed the frozen snapshot: %q", got)
				}
			} else if _, err = os.Stat(filepath.Join(artifacts, "manifest.generated.json")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("failed generation left an apparent snapshot: %v", err)
			}
		})
	}
}

func TestReleaseMaintenanceRetainsUncachedTestEvents(t *testing.T) {
	const events = `{"Action":"pass","Package":"fixture","Test":"TestReadOnly"}
{"Action":"skip","Package":"fixture","Test":"TestDisplay"}
`
	for _, test := range []struct {
		name        string
		testExit    string
		raceExit    string
		wantTests   string
		wantRace    string
		wantFailure bool
	}{
		{name: "successful commands retain skipped procedures", testExit: "0", raceExit: "0", wantTests: "PASS", wantRace: "PASS"},
		{name: "test failure does not omit race evidence", testExit: "31", raceExit: "0", wantTests: "FAIL", wantRace: "PASS", wantFailure: true},
		{name: "race failure retains its own exit", testExit: "0", raceExit: "32", wantTests: "PASS", wantRace: "FAIL", wantFailure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newReleaseFixture(t)
			environment := []string{
				"RELEASE_GENERATE_EXIT=0", "RELEASE_RELEASE_EXIT=0", "RELEASE_AGGREGATE_EXIT=0", "RELEASE_MUTATE=",
				"RELEASE_TEST_EVENTS=" + events, "RELEASE_TEST_EXIT=" + test.testExit, "RELEASE_RACE_EXIT=" + test.raceExit,
			}

			output, err := fixture.run(t, []string{"--output", fixture.parent}, environment)
			if test.wantFailure {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Fatalf("maintenance lost test failure: %v\n%s", err, output)
				}
			} else if err != nil {
				t.Fatalf("maintenance: %v\n%s", err, output)
			}

			entries, err := os.ReadDir(fixture.parent)
			if err != nil || len(entries) != 1 {
				t.Fatalf("missing isolated evidence directory: %v, %v", entries, err)
			}
			artifacts := filepath.Join(fixture.parent, entries[0].Name())
			for _, command := range []struct {
				label  string
				argv   string
				exit   string
				status string
			}{
				{label: "tests", argv: "go\x00test\x00-json\x00-count=1\x00./...\x00", exit: test.testExit, status: test.wantTests},
				{label: "race", argv: "go\x00test\x00-race\x00-json\x00-count=1\x00./...\x00", exit: test.raceExit, status: test.wantRace},
			} {
				for suffix, want := range map[string]string{".argv": command.argv, ".log": events, ".exit": command.exit + "\n", ".status": command.status + "\n"} {
					if got := string(readReleaseFixture(t, filepath.Join(artifacts, command.label+suffix))); got != want {
						t.Errorf("%s%s = %q; want %q", command.label, suffix, got, want)
					}
				}
			}
		})
	}
}

func TestReleaseMaintenanceRejectsCheckoutEvidencePaths(t *testing.T) {
	fixture := newReleaseFixture(t)
	link := filepath.Join(fixture.parent, "checkout")
	if err := os.Symlink(fixture.root, link); err != nil {
		t.Fatal(err)
	}

	output, err := fixture.run(t, []string{"--output", link}, nil)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Fatalf("checkout output accepted: %v\n%s", err, output)
	}

	if _, err = os.Stat(fixture.calls); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("rejected path still ran generation or checks: %v", err)
	}
	if got := string(readReleaseFixture(t, filepath.Join(fixture.root, "content", "manifest.json"))); got != "inherited stale fixture\n" {
		t.Errorf("rejected path changed the inventory: %q", got)
	}
}

func writeReleaseFixture(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

func readReleaseFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
