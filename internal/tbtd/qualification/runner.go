// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"too-broke-to-die/internal/tbtd/content"
)

const (
	// Routes identifies scripted sessions, not execution of the desktop game.
	Routes Track = "scripted-routes"
	// Recovery identifies durable save and interruption regressions.
	Recovery Track = "recovery"
	// Accessibility identifies automated text, layout and marker checks only.
	Accessibility Track = "accessibility"
	// Assets identifies media validation, not artistic approval.
	Assets Track = "assets"
	// Release identifies fail-closed release verification and packaging.
	Release Track = "release"
	// Human identifies procedures requiring an independent person.
	Human Track = "human"
)

const probeBudget = 10 * time.Minute

const (
	testPassed  testAction = "pass"
	testFailed  testAction = "fail"
	testSkipped testAction = "skip"
)

type testAction string

// Probe names one bounded command or an explicitly unavailable procedure.
// TestJSON requires actual passing test events and preserves skips as unexecuted.
type Probe struct {
	Track    Track
	Command  []string
	Reason   string
	TestJSON bool
}

// Procedures returns the qualification commands. Release checks always run even
// when development-proxy is explicitly selected; their failures are never hidden.
// The full check is invoked only here, never from a test of this runner.
func Procedures(ctx context.Context, mode content.VerifyMode, artifacts string) (_ []Probe, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = mode.Validate(); err != nil {
		return nil, err
	}
	probes := []Probe{
		{Track: Build, Command: []string{"go", "version"}},
		{Track: Build, Command: []string{"go", "env", "GOOS", "GOARCH", "CGO_ENABLED", "GOVERSION"}},
		{Track: Build, Command: []string{"uname", "-a"}},
		{Track: Build, Command: []string{"go", "build", "-mod=readonly", "./..."}},
		{Track: Build, Command: []string{"go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", filepath.Join(artifacts, "the-last-receipt"), "./cmd/tbtd"}},
		{Track: Build, Command: []string{"sha256sum", filepath.Join(artifacts, "the-last-receipt"), "content/manifest.json"}},
		{Track: Startup, Command: []string{"go", "test", "-json", "./packaging", "-run", "^TestExtractedEntryOfflineAndProfileIsolation$", "-count=1"}, TestJSON: true},
		{Track: Startup, Command: []string{"go", "test", "-json", "./internal/tbtd/desktop", "-run", "^TestNativeStartup$", "-count=1"}, TestJSON: true},
		{Track: Routes, Command: []string{"go", "test", "-json", "./internal/tbtd/levels", "-run", "^TestPackagedCampaignQualification$", "-count=1"}, TestJSON: true},
		{Track: Mechanics, Command: []string{"go", "test", "-json", "./internal/tbtd/simulation", "-count=1"}, TestJSON: true},
		{Track: Recovery, Command: []string{"go", "test", "-race", "-json", "./internal/tbtd/session", "./internal/tbtd/persistence", "-count=1"}, TestJSON: true},
		{Track: Accessibility, Command: []string{"go", "test", "-json", "./internal/tbtd/desktop/render", "./internal/tbtd/settings", "-count=1"}, TestJSON: true},
		{Track: Accessibility, Command: []string{"go", "test", "-json", "./internal/tbtd/qualification", "-run", "^TestMinimumMutedWindowContract$", "-count=1"}, TestJSON: true},
		{Track: Assets, Command: []string{"go", "test", "-json", "./internal/tbtd/content", "./internal/tbtd/desktop/assets", "./internal/tbtd/desktop/audio", "./internal/tbtd/audiogen", "./cmd/tbtdcontent", "./packaging", "-count=1"}, TestJSON: true},
		{Track: Release, Command: []string{"go", "run", "./cmd/tbtdcontent", "verify"}},
		{Track: Release, Command: []string{"sh", "scripts/package.sh", "--mode", "release", "--output", filepath.Join(artifacts, "release-package")}},
		{Track: Checks, Command: []string{"sh", "scripts/check.sh"}},
	}
	if mode == content.VerifyDevelopmentProxy {
		probes = append(probes,
			Probe{Track: Assets, Command: []string{"go", "run", "./cmd/tbtdcontent", "verify", "-mode", "development-proxy"}},
			Probe{Track: Assets, Command: []string{"sh", "scripts/package.sh", "--mode", "development-proxy", "--output", filepath.Join(artifacts, "development-package")}},
		)
	}
	for _, procedure := range []string{
		"independent literary review", "independent directorial review",
		"independent full offline human playthrough", "human first-clear duration including reading and retries",
		"human body rig, scale, interface and first gameplay screen approval",
		"muted-audio readability and visual approval at the minimum 1280x720 window",
		"accepted final image and audio listening approval", "Astra comparison against an identifiable build",
	} {
		probes = append(probes, Probe{Track: Human, Command: []string{procedure}, Reason: "No corresponding independent execution evidence supplied; automated checks cannot approve this procedure."})
	}
	return probes, nil
}

// Execute records every procedure, including failures, and continues after a
// failure. Each JSON line includes exact arguments, exit status and elapsed wall
// time. Command time is never gameplay FPS or human first-clear duration.
func Execute(ctx context.Context, revision, directory string, probes []Probe, output io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if revision == "" || output == nil {
		return errors.New("revision and evidence writer are required")
	}
	var failures []error
	for _, probe := range probes {
		result := NotRun(revision, probe.Track, probe.Command, probe.Reason)
		if probe.Reason == "" {
			bounded, cancel := context.WithTimeout(ctx, probeBudget)
			var runErr error
			result, runErr = Run(bounded, revision, probe.Track, directory, probe.Command)
			cancel()
			if runErr != nil {
				failures = append(failures, fmt.Errorf("%s %q: %w", probe.Track, probe.Command, runErr))
			} else if probe.TestJSON {
				classifyTests(ctx, &result)
				if result.Status() == Fail {
					failures = append(failures, errors.New(result.detail))
				}
			}
		}
		// Preserve evidence even after the run context is canceled. Writing to a
		// caller-owned local artifact is synchronous and bounded by its lifetime.
		if err = result.Write(context.WithoutCancel(ctx), output); err != nil {
			return errors.Join(errors.Join(failures...), err)
		}
	}
	return errors.Join(failures...)
}

// IdentifyCandidate fingerprints the built executable and runtime inventory
// independently of a supplied capture. The inventory is generated in memory from
// current inputs, as at desktop startup; content/manifest.json is not consulted
// or rewritten. Unreadable or invalid inputs leave content identity unavailable.
func IdentifyCandidate(ctx context.Context, revision, executable, contentDirectory string) (_ CandidateIdentity, err error) {
	defer mon.Task()(&ctx)(&err)

	candidate := CandidateIdentity{Revision: revision}
	var executableErr, contentErr error
	candidate.ExecutableSHA256, executableErr = fileSHA256(ctx, executable)
	if executableErr != nil {
		candidate.ExecutableSHA256 = ""
	}
	candidate.ContentSHA256, contentErr = runtimeContentSHA256(ctx, contentDirectory)
	if contentErr != nil {
		candidate.ContentSHA256 = ""
	}
	return candidate, errors.Join(executableErr, contentErr)
}

func runtimeContentSHA256(ctx context.Context, directory string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	manifest, err := content.GenerateManifest(ctx, root.FS())
	if err != nil {
		return "", err
	}
	data, err := content.ManifestBytes(ctx, manifest)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

func fileSHA256(ctx context.Context, path string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return "", err
	}
	input, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, input.Close()) }()
	hash := sha256.New()
	if _, err = io.Copy(hash, input); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func classifyTests(ctx context.Context, result *Result) {
	defer mon.Task()(&ctx)(nil)

	var passed int
	var skipped []string
	scanner := bufio.NewScanner(strings.NewReader(result.output))
	const maxTestEventBytes = 4 << 20
	scanner.Buffer(make([]byte, 4096), maxTestEventBytes)
	for scanner.Scan() {
		var event struct {
			Action  testAction
			Package string
			Test    string
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue // Compiler diagnostics are also preserved verbatim in output.
		}
		switch event.Action {
		case testPassed:
			if event.Test != "" {
				passed++
			}
		case testFailed:
			result.status, result.detail = Fail, "test stream reports a failure"
		case testSkipped:
			skipped = append(skipped, event.Package+"/"+event.Test)
		}
	}
	if err := scanner.Err(); err != nil {
		result.status, result.detail = Fail, err.Error()
	}
	if result.Status() == Fail {
		return
	}
	if passed == 0 || len(skipped) > 0 {
		result.status = Unexecuted
		result.detail = fmt.Sprintf("%d passing test events; skipped procedures remain unexecuted: %s", passed, strings.Join(skipped, ", "))
	}
}
