// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/qualification"
)

var _ io.Writer = (*failedDiagnostics)(nil)

type failedDiagnostics struct {
	err error
}

func (writer *failedDiagnostics) Write([]byte) (int, error) {
	return 0, writer.err
}

func TestQualificationStopsWhenArtifactAnnouncementFails(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeErr := errors.New("diagnostics unavailable")
	writer := &failedDiagnostics{err: writeErr}

	err := run(t.Context(), []string{"-root", root, "-output", outside}, writer)

	if !errors.Is(err, writeErr) {
		t.Fatalf("diagnostics failure was not preserved: %v", err)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("expected one artifact directory, got %v", entries)
	}
	artifacts, err := os.ReadDir(filepath.Join(outside, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 0 {
		t.Fatal("qualification started recording commands after diagnostics failed")
	}
}

func TestQualificationCLIRejectsInvalidArgumentsBeforeExecution(t *testing.T) {
	for _, args := range [][]string{{"--mode", ""}, {"--mode", "proxy"}, {"--mode"}, {"unexpected"}} {
		var diagnostics bytes.Buffer

		err := run(t.Context(), args, &diagnostics)

		if err == nil || strings.Contains(diagnostics.String(), "Qualification artifacts:") {
			t.Fatalf("invalid arguments started qualification: %q, %v", args, err)
		}
	}
}

func TestQualificationHelpShowsReleaseDefault(t *testing.T) {
	var diagnostics bytes.Buffer

	err := run(t.Context(), []string{"-h"}, &diagnostics)

	if !errors.Is(err, flag.ErrHelp) || !strings.Contains(diagnostics.String(), `(default "release")`) || strings.Contains(diagnostics.String(), "Qualification artifacts:") {
		t.Fatalf("help changed the release default or started commands: %v\n%s", err, diagnostics.String())
	}
}

func TestQualificationArtifactsStayOutsideCheckoutIncludingSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(outside, "checkout-link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{root, link} {
		_, err := artifactDirectory(t.Context(), root, parent)

		if err == nil {
			t.Fatal("artifact directory inside checkout accepted")
		}
	}

	created, err := artifactDirectory(t.Context(), root, outside)
	if err != nil {
		t.Fatal(err)
	}

	if filepath.Dir(created) != outside {
		t.Fatalf("artifact directory escaped selected parent: %s", created)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("qualification left artifacts in maintained checkout")
	}
}

func TestPerformanceRecordingPreservesMeasuredFailure(t *testing.T) {
	for _, test := range []struct {
		name     string
		interval int64
		fps      float64
		status   qualification.Status
		failed   bool
	}{
		{name: "above target", interval: 10_000_000, fps: 100, status: qualification.Pass},
		{name: "below target", interval: 20_000_000, fps: 50, status: qualification.Fail, failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := qualification.GameplayMeasurement{
				Revision: "fixture", ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("b", 64),
				Build: "fixture build", ReferenceMachine: "fixture machine", Hardware: "fixture CPU GPU memory", Software: "fixture OS and driver",
				Display: "1280x720 60Hz vsync off", Input: "keyboard", Settings: "muted with captions", Scenario: "fixture active gameplay", Method: "fixture presented frame intervals", Executor: "test fixture",
				ObservedAt: time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC), FrameNanoseconds: []int64{test.interval, test.interval},
			}
			data, err := json.Marshal(capture)
			if err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(t.TempDir(), "capture.json")
			if err = os.WriteFile(source, data, 0600); err != nil {
				t.Fatal(err)
			}
			artifacts := t.TempDir()

			err = recordPerformance(t.Context(), source, artifacts)

			if (err != nil) != test.failed {
				t.Fatalf("measured failure was hidden or success failed: %v", err)
			}
			data, err = os.ReadFile(filepath.Join(artifacts, "performance.json"))
			if err != nil {
				t.Fatal(err)
			}
			var report qualification.PerformanceReport
			if err = json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if report.Status != test.status || report.FPS != test.fps || report.Observation.ReferenceMachine != "fixture machine" || report.Observation.Display != "1280x720 60Hz vsync off" {
				t.Fatalf("persisted measurement is inaccurate: %s", data)
			}
		})
	}
}

func TestPerformanceRecordingKeepsAbsentAndInvalidRunsUnverified(t *testing.T) {
	for _, test := range []struct {
		name    string
		present bool
		data    string
		failed  bool
	}{
		{name: "no run"},
		{name: "malformed capture", present: true, data: "not JSON", failed: true},
		{name: "null capture", present: true, data: "null", failed: true},
		{name: "incomplete metadata", present: true, data: "{}", failed: true},
		{name: "multiple captures", present: true, data: "{} {}", failed: true},
		{name: "unknown sample unit", present: true, data: `{"frame_seconds":[0.01]}`, failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			artifacts := t.TempDir()
			var source string
			if test.present {
				source = filepath.Join(t.TempDir(), "capture.json")
				if err := os.WriteFile(source, []byte(test.data), 0600); err != nil {
					t.Fatal(err)
				}
			}

			err := recordPerformance(t.Context(), source, artifacts)

			if (err != nil) != test.failed {
				t.Fatalf("unexpected capture result: %v", err)
			}
			data, readErr := os.ReadFile(filepath.Join(artifacts, "performance.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			var report qualification.PerformanceReport
			if err = json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if report.Status != qualification.Unverified || report.Frames != 0 || report.FPS != 0 || report.Reason == "" {
				t.Fatalf("unperformed or invalid run became a pass: %s", data)
			}
		})
	}
}
