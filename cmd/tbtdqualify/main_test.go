// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"too-broke-to-die/internal/tbtd/content"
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

func commandCandidate() qualification.CandidateIdentity {
	return qualification.CandidateIdentity{Revision: "fixture", ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("b", 64)}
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

			err = recordPerformance(t.Context(), source, artifacts, commandCandidate())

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

func TestArchiveCommandRecordsCandidateAndCaptureAttribution(t *testing.T) {
	const (
		executableHash   = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
		staleContentHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	)
	inputs := qualificationContentInputs(t)
	manifest, err := content.GenerateManifest(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	data, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	contentHash := hex.EncodeToString(digest[:])

	for _, test := range []struct {
		name            string
		revision        string
		captureRevision string
		executableHash  string
		contentHash     string
		omitExecutable  bool
		omitContent     bool
		omitManifest    bool
		omitCapture     bool
		status          qualification.Status
		source          qualification.RevisionSource
		reason          string
	}{
		{name: "matching explicit revision", revision: "archive-candidate", captureRevision: "archive-candidate", executableHash: executableHash, contentHash: contentHash, status: qualification.Pass, source: qualification.RevisionExplicit, reason: "identities match"},
		{name: "unavailable revision", captureRevision: "archive-candidate", executableHash: executableHash, contentHash: contentHash, status: qualification.Unverified, source: qualification.RevisionUnavailable, reason: "identity unavailable"},
		{name: "revision mismatch", revision: "archive-candidate", captureRevision: "other", executableHash: executableHash, contentHash: contentHash, status: qualification.Unverified, source: qualification.RevisionExplicit, reason: "revision"},
		{name: "executable mismatch", revision: "archive-candidate", captureRevision: "archive-candidate", executableHash: strings.Repeat("c", 64), contentHash: contentHash, status: qualification.Unverified, source: qualification.RevisionExplicit, reason: "executable SHA-256"},
		{name: "capture matches stale committed inventory", revision: "archive-candidate", captureRevision: "archive-candidate", executableHash: executableHash, contentHash: staleContentHash, status: qualification.Unverified, source: qualification.RevisionExplicit, reason: "content SHA-256"},
		{name: "no committed manifest", revision: "archive-candidate", captureRevision: "archive-candidate", executableHash: executableHash, contentHash: contentHash, omitManifest: true, status: qualification.Pass, source: qualification.RevisionExplicit, reason: "identities match"},
		{name: "executable unavailable", revision: "archive-candidate", captureRevision: "archive-candidate", executableHash: executableHash, contentHash: contentHash, omitExecutable: true, status: qualification.Unverified, source: qualification.RevisionExplicit, reason: "identity unavailable"},
		{name: "runtime unavailable despite matching committed capture", revision: "archive-candidate", captureRevision: "archive-candidate", executableHash: executableHash, contentHash: staleContentHash, omitContent: true, status: qualification.Unverified, source: qualification.RevisionExplicit, reason: "identity unavailable"},
		{name: "no capture", revision: "archive-candidate", omitCapture: true, status: qualification.Unverified, source: qualification.RevisionExplicit, reason: "No representative gameplay capture"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			if !test.omitContent {
				for name, file := range inputs {
					path := filepath.Join(root, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, file.Data, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			manifestPath := filepath.Join(root, "content", "manifest.json")
			if !test.omitManifest {
				if err := os.MkdirAll(filepath.Dir(manifestPath), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(manifestPath, nil, 0400); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"-root", root, "-output", outside}
			if test.revision != "" {
				args = append(args, "-revision", test.revision)
			}
			if !test.omitCapture {
				capture := qualification.GameplayMeasurement{
					Revision: test.captureRevision, ExecutableSHA256: test.executableHash, ContentSHA256: test.contentHash,
					Build: "fixture build", ReferenceMachine: "fixture machine", Hardware: "fixture CPU GPU memory", Software: "fixture OS and driver",
					Display: "1280x720 60Hz vsync off", Input: "keyboard", Settings: "muted with captions", Scenario: "fixture active gameplay", Method: "fixture presented frame intervals", Executor: "test fixture",
					ObservedAt: time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC), FrameNanoseconds: []int64{10_000_000, 10_000_000},
				}
				data, err := json.Marshal(capture)
				if err != nil {
					t.Fatal(err)
				}
				source := filepath.Join(t.TempDir(), "capture.json")
				if err = os.WriteFile(source, data, 0600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "-performance", source)
			}
			procedures := func(_ context.Context, _ content.VerifyMode, artifacts string) ([]qualification.Probe, error) {
				if !test.omitExecutable {
					if err := os.WriteFile(filepath.Join(artifacts, "the-last-receipt"), []byte("abc"), 0600); err != nil {
						return nil, err
					}
				}
				return []qualification.Probe{{Track: qualification.Checks, Command: []string{"sh", "-c", "printf 'archive probe ran'"}}}, nil
			}
			var diagnostics bytes.Buffer

			err := runWithProcedures(t.Context(), args, &diagnostics, procedures)
			if err != nil {
				t.Fatal(err)
			}

			artifacts := strings.TrimSpace(strings.TrimPrefix(diagnostics.String(), "Qualification artifacts:"))
			var recorded struct {
				Scope    string                          `json:"scope"`
				Revision qualification.RevisionMetadata  `json:"revision_metadata"`
				Identity qualification.CandidateIdentity `json:"identity"`
				Detail   string                          `json:"detail"`
			}
			readJSONArtifact(t, filepath.Join(artifacts, "candidate.json"), &recorded)
			var report qualification.PerformanceReport
			readJSONArtifact(t, filepath.Join(artifacts, "performance.json"), &report)
			if recorded.Revision.Revision != test.revision || recorded.Revision.Source != test.source || recorded.Identity.Revision != test.revision || !strings.Contains(recorded.Scope, "not designated G0 base evidence") {
				t.Fatalf("archive or candidate was misidentified: %+v", recorded)
			}
			if !test.omitExecutable && recorded.Identity.ExecutableSHA256 != executableHash {
				t.Fatalf("executable identity came from capture: %+v", recorded)
			}
			if !test.omitContent && recorded.Identity.ContentSHA256 != contentHash {
				t.Fatalf("content identity came from capture: %+v", recorded)
			}
			if (test.omitExecutable && recorded.Identity.ExecutableSHA256 != "") || (test.omitContent && recorded.Identity.ContentSHA256 != "") || ((test.omitExecutable || test.omitContent) && recorded.Detail == "") {
				t.Fatalf("unavailable artifact acquired capture identity: %+v", recorded)
			}
			if report.Candidate != recorded.Identity || report.Status != test.status || !strings.Contains(report.Reason, test.reason) {
				t.Fatalf("recorded performance misattributed: %+v", report)
			}
			if !test.omitCapture && (report.FPS != 100 || report.Frames != 2 || report.MeanMS != 10 || report.P95MS != 10 || report.WorstMS != 10 || report.TargetComparison != qualification.Pass) {
				t.Fatalf("valid observed statistics lost: %+v", report)
			}
			if test.omitManifest {
				if _, err := os.Stat(manifestPath); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("qualification created a committed manifest: %v", err)
				}
			} else {
				committed, err := os.ReadFile(manifestPath)
				if err != nil {
					t.Fatal(err)
				}
				if len(committed) != 0 {
					t.Fatal("qualification repaired the stale committed manifest")
				}
			}
			commands, err := os.ReadFile(filepath.Join(artifacts, "commands.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			decoder := json.NewDecoder(bytes.NewReader(commands))
			var ran bool
			for decoder.More() {
				var record struct {
					Revision string               `json:"revision"`
					Status   qualification.Status `json:"status"`
					Output   string               `json:"output"`
				}
				if err = decoder.Decode(&record); err != nil {
					t.Fatal(err)
				}
				if record.Output == "archive probe ran" {
					ran = record.Status == qualification.Pass && strings.Contains(record.Revision, "not a designated-base checkout")
				}
			}
			if !ran {
				t.Fatal("missing Git metadata blocked the unrelated candidate probe")
			}
		})
	}
}

func qualificationContentInputs(t *testing.T) fstest.MapFS {
	t.Helper()
	root, err := os.OpenRoot("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	names, err := content.EnglishCatalogueFiles(t.Context(), root.FS())
	if err != nil {
		t.Fatal(err)
	}
	art, err := fs.Glob(root.FS(), "content/art/*")
	if err != nil {
		t.Fatal(err)
	}
	names = append(names, art...)
	inputs := make(fstest.MapFS)
	for _, name := range append(names,
		"content/catalogue/visuals.json",
		"content/catalogue/audio.json",
		"content/catalogue/fonts.json",
		"content/catalogue/provenance.json",
		"content/data/audio/bindings.json",
	) {
		data, err := fs.ReadFile(root.FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		inputs[name] = &fstest.MapFile{Data: data, Mode: 0444}
	}
	return inputs
}

func readJSONArtifact(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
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

			err := recordPerformance(t.Context(), source, artifacts, commandCandidate())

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
			if report.Status != qualification.Unverified || report.TargetComparison != qualification.Unverified || report.Frames != 0 || report.FPS != 0 || report.Reason == "" {
				t.Fatalf("unperformed or invalid run became a pass: %s", data)
			}
		})
	}
}
