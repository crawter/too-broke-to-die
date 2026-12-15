// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBaselineCandidateProbes(t *testing.T) {
	for _, test := range []struct {
		name    string
		track   Track
		command []string
	}{
		{name: "build", track: Build, command: []string{"go", "build", "./..."}},
		{name: "mechanics", track: Mechanics, command: []string{"go", "test", "./internal/tbtd/simulation", "-run", "^TestRetained", "-count=1"}},
		{name: "vet", track: Checks, command: []string{"go", "vet", "./cmd/tbtdcontent", "./internal/tbtd/content", "./internal/tbtd/simulation", "./internal/tbtd/qualification", "./internal/tbtd/desktop", "./internal/tbtd/desktop/assets", "./internal/tbtd/desktop/audio"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			metadata, identity := ResolveRevision(ctx, "../../..", os.Getenv("TBTD_QUALIFICATION_REVISION"))
			t.Logf("revision metadata: %+v; Git probe: %s", metadata, identity.Status())
			revision := metadata.CandidateLabel()

			result, runErr := Run(ctx, revision, test.track, "../../..", test.command)
			var evidence bytes.Buffer
			if err := result.Write(t.Context(), &evidence); err != nil {
				t.Fatal(err)
			}

			t.Log(evidence.String())
			if runErr != nil {
				t.Fatalf("candidate probe %s: %v", result.Status(), runErr)
			}
			if result.Status() != Pass {
				t.Fatalf("successful probe recorded as %s", result.Status())
			}
		})
	}
}

func TestBaselineFormatting(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	metadata, identity := ResolveRevision(ctx, "../../..", os.Getenv("TBTD_QUALIFICATION_REVISION"))
	t.Logf("revision metadata: %+v; Git probe: %s", metadata, identity.Status())
	revision := metadata.CandidateLabel()
	command := []string{
		"gofmt", "-l",
		"cmd/tbtdcontent/main.go",
		"cmd/tbtdcontent/main_test.go",
		"internal/tbtd/content/manifest.go",
		"internal/tbtd/content/manifest_test.go",
		"internal/tbtd/content/manifest_verify_test.go",
		"internal/tbtd/simulation/mechanics_constants_test.go",
		"internal/tbtd/desktop/startup_test.go",
		"internal/tbtd/desktop/assets/assets.go",
		"internal/tbtd/desktop/audio/audio.go",
		"internal/tbtd/qualification/baseline.go",
		"internal/tbtd/qualification/baseline_test.go",
	}

	result, runErr := Run(ctx, revision, Checks, "../../..", command)
	if runErr == nil && strings.TrimSpace(result.output) != "" {
		runErr = errors.New("gofmt reported unformatted source")
		result.status, result.detail = Fail, runErr.Error()
	}
	var evidence bytes.Buffer
	if err := result.Write(t.Context(), &evidence); err != nil {
		t.Fatal(err)
	}

	t.Log(evidence.String())
	if runErr != nil {
		t.Fatal(runErr)
	}
}

func TestArchiveRevisionDoesNotBlockCandidateProbes(t *testing.T) {
	for _, test := range []struct {
		name     string
		explicit string
		revision string
		source   RevisionSource
	}{
		{name: "explicit revision", explicit: " archive-candidate ", revision: "archive-candidate", source: RevisionExplicit},
		{name: "unavailable metadata", source: RevisionUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			archive := t.TempDir()
			metadata, _ := ResolveRevision(t.Context(), archive, test.explicit)
			var output bytes.Buffer

			result, err := Run(t.Context(), metadata.CandidateLabel(), Checks, archive, []string{"go", "version"})
			if err != nil {
				t.Fatal(err)
			}
			if err = result.Write(t.Context(), &output); err != nil {
				t.Fatal(err)
			}

			if metadata.Revision != test.revision || metadata.Source != test.source || metadata.Detail == "" || result.Status() != Pass {
				t.Fatalf("archive metadata blocked or misidentified evidence: %+v; %s", metadata, output.String())
			}
			var record struct {
				Revision string `json:"revision"`
				Status   Status `json:"status"`
			}
			if err = json.Unmarshal(output.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record.Status != Pass || !strings.Contains(record.Revision, "working tree under test; not a designated-base checkout") {
				t.Fatalf("archive evidence was attributed to the designated base: %s", output.String())
			}
		})
	}
}

func TestRevisionWithoutGitExecutable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	archive := t.TempDir()

	metadata, result := ResolveRevision(t.Context(), archive, "")

	if metadata.Source != RevisionUnavailable || metadata.Revision != "" || metadata.Detail == "" || result.Status() != Unexecuted {
		t.Fatalf("missing Git executable became candidate identity: %+v, %+v", metadata, result)
	}
}

func TestRecorderPreservesObservedOutcomes(t *testing.T) {
	for _, test := range []struct {
		name    string
		command []string
		status  Status
	}{
		{name: "successful process", command: []string{"go", "version"}, status: Pass},
		{name: "failed process", command: []string{"go", "unknown-qualification-command"}, status: Fail},
		{name: "unavailable executable", command: []string{"./missing-qualification-executable"}, status: Unexecuted},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			result, runErr := Run(ctx, "isolated recorder test", Checks, t.TempDir(), test.command)
			var data bytes.Buffer
			if err := result.Write(t.Context(), &data); err != nil {
				t.Fatal(err)
			}

			if (runErr == nil) != (test.status == Pass) || result.Status() != test.status {
				t.Fatalf("observed status %s, error %v; want %s", result.Status(), runErr, test.status)
			}
			var record struct {
				Revision string    `json:"revision"`
				Status   Status    `json:"status"`
				Track    Track     `json:"track"`
				Command  []string  `json:"command"`
				Output   string    `json:"output"`
				Detail   string    `json:"detail"`
				At       time.Time `json:"at"`
			}
			if err := json.Unmarshal(data.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record.Status != test.status || record.Track != Checks || record.Revision != "isolated recorder test" || !slices.Equal(record.Command, test.command) || record.At.IsZero() || (test.status != Pass && record.Detail == "") || (test.status != Unexecuted && record.Output == "") {
				t.Fatalf("inaccurate persisted outcome: %s", data.String())
			}
		})
	}
}

func TestRecorderUnavailableAndCleanupFailure(t *testing.T) {
	for _, test := range []struct {
		name   string
		result Result
		status Status
	}{
		{name: "display missing", result: NotRun("candidate", Startup, []string{"native startup"}, "DISPLAY absent"), status: Unexecuted},
		{name: "cleanup failed", result: Completed("candidate", Startup, []string{"native startup and close"}, errors.New("close failed")), status: Fail},
	} {
		t.Run(test.name, func(t *testing.T) {
			var data bytes.Buffer

			err := test.result.Write(t.Context(), &data)
			if err != nil {
				t.Fatal(err)
			}

			var record struct {
				Status Status `json:"status"`
			}
			if err := json.Unmarshal(data.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record.Status != test.status {
				t.Fatalf("recorded %s, want %s", record.Status, test.status)
			}
		})
	}
}
