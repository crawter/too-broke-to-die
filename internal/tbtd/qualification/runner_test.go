// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/content"
)

func TestRunnerRecordsActualExitsAndContinues(t *testing.T) {
	probes := []Probe{
		{Track: Release, Command: []string{"sh", "-c", "printf 'release rejected'; exit 7"}},
		{Track: Build, Command: []string{"sh", "-c", "printf 'built'"}},
		{Track: Startup, Command: []string{"./absent-native-executable"}},
		{Track: Human, Command: []string{"independent offline playthrough"}, Reason: "No independent executor"},
	}
	var output bytes.Buffer

	err := Execute(t.Context(), "candidate with source overlay", t.TempDir(), probes, &output)

	if err == nil {
		t.Fatal("failed release command disappeared from aggregate result")
	}
	decoder := json.NewDecoder(&output)
	for i, want := range []struct {
		status Status
		code   *int
		output string
	}{
		{status: Fail, code: exitPointer(7), output: "release rejected"},
		{status: Pass, code: exitPointer(0), output: "built"},
		{status: Unexecuted},
		{status: Unexecuted},
	} {
		var record struct {
			Revision string    `json:"revision"`
			Track    Track     `json:"track"`
			Command  []string  `json:"command"`
			Status   Status    `json:"status"`
			Output   string    `json:"output"`
			ExitCode *int      `json:"exit_code"`
			Started  time.Time `json:"started_at"`
			Elapsed  int64     `json:"elapsed_nanoseconds"`
		}
		if decodeErr := decoder.Decode(&record); decodeErr != nil {
			t.Fatal(decodeErr)
		}
		if record.Revision != "candidate with source overlay" || record.Track != probes[i].Track || !slices.Equal(record.Command, probes[i].Command) || record.Status != want.status || record.Output != want.output {
			t.Fatalf("inaccurate command evidence: %+v", record)
		}
		if want.code == nil {
			if record.ExitCode != nil || !record.Started.IsZero() || record.Elapsed != 0 {
				t.Fatalf("unexecuted procedure acquired invented measurements: %+v", record)
			}
		} else if record.ExitCode == nil || *record.ExitCode != *want.code || record.Started.IsZero() || record.Elapsed <= 0 {
			t.Fatalf("actual process exit/timing lost: %+v", record)
		}
	}
	if _, decodeErr := decoder.Token(); decodeErr != io.EOF {
		t.Fatalf("unexpected trailing evidence: %v", decodeErr)
	}
}

func TestRunnerPreservesSkippedAndMissingTestExecutions(t *testing.T) {
	for _, test := range []struct {
		name   string
		stream string
		status Status
		failed bool
	}{
		{name: "passing", stream: `{"Action":"pass","Test":"TestRoute"}`, status: Pass},
		{name: "display skipped", stream: "{\"Action\":\"pass\",\"Test\":\"TestLayout\"}\n{\"Action\":\"skip\",\"Test\":\"TestNative\"}", status: Unexecuted},
		{name: "no matched tests", stream: `{"Action":"pass","Package":"fixture"}`, status: Unexecuted},
		{name: "failure event", stream: `{"Action":"fail","Test":"TestRoute"}`, status: Fail, failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			command := []string{"sh", "-c", "printf '%s\\n' \"$1\"", "qualification", test.stream}

			err := Execute(t.Context(), "candidate", t.TempDir(), []Probe{{Track: Routes, Command: command, TestJSON: true}}, &output)

			if (err != nil) != test.failed {
				t.Fatalf("aggregate error: %v", err)
			}
			var record struct {
				Status   Status `json:"status"`
				ExitCode *int   `json:"exit_code"`
			}
			if err = json.Unmarshal(output.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record.Status != test.status || record.ExitCode == nil || *record.ExitCode != 0 {
				t.Fatalf("test outcomes replaced the actual exit or hid a skip: %s", output.String())
			}
		})
	}
}

func TestRecorderCancellationBeforeStartHasNoExit(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	result, err := Run(ctx, "candidate", Startup, t.TempDir(), []string{"sh", "-c", "exit 0"})

	if err == nil || result.Status() != Unexecuted || result.exitCode != nil || result.elapsed != 0 {
		t.Fatalf("canceled command invented an execution: %+v, %v", result, err)
	}
}

func TestRecorderSignalIsFailureNotUnavailable(t *testing.T) {
	command := []string{"sh", "-c", "kill -TERM $$"}

	result, err := Run(t.Context(), "candidate", Startup, t.TempDir(), command)

	if err == nil || result.Status() != Fail || result.exitCode == nil || *result.exitCode != -1 || result.started.IsZero() {
		t.Fatalf("started interrupted process was not recorded as a failure: %+v, %v", result, err)
	}
}

func TestQualificationPoliciesRemainExplicitAndReadOnly(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		probes, err := Procedures(t.Context(), mode, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}

		var releaseVerify, releasePackage, development, fullCheck bool
		for _, probe := range probes {
			joined := strings.Join(probe.Command, " ")
			if strings.Contains(joined, "generate") {
				t.Fatal("qualification must never repair a manifest or produce media")
			}
			releaseVerify = releaseVerify || joined == "go run ./cmd/tbtdcontent verify"
			releasePackage = releasePackage || strings.Contains(joined, "scripts/package.sh --mode release")
			development = development || strings.Contains(joined, "development-proxy")
			fullCheck = fullCheck || joined == "sh scripts/check.sh"
		}

		if !releaseVerify || !releasePackage || !fullCheck || development != (mode == content.VerifyDevelopmentProxy) {
			t.Fatalf("qualification silently changed its asset policy: %+v", probes)
		}
	}
	if _, err := Procedures(t.Context(), content.VerifyMode(""), t.TempDir()); err == nil {
		t.Fatal("empty policy became implicit proxy permission")
	}
}

func TestCanceledCandidateFingerprintCannotEstablishIdentity(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	path := filepath.Join(t.TempDir(), "artifact")
	if err := os.WriteFile(path, []byte("candidate artifact"), 0600); err != nil {
		t.Fatal(err)
	}
	cancel()

	candidate, err := IdentifyCandidate(ctx, "candidate", path, path)

	if !errors.Is(err, context.Canceled) || candidate.Revision != "candidate" || candidate.ExecutableSHA256 != "" || candidate.ContentSHA256 != "" {
		t.Fatalf("canceled fingerprint established candidate identity: %+v, %v", candidate, err)
	}
}

func exitPointer(value int) *int { return &value }
