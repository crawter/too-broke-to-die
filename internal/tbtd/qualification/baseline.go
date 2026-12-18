// Copyright (C) 2026 crawter
// All rights reserved.

// Package qualification records probe outcomes without promoting missing evidence.
package qualification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"
)

const commandPipeBudget = 5 * time.Second

var mon = monkit.Package()

// Track separates source evidence from manual and production qualification.
type Track string

const (
	// Build identifies compiler and linker evidence.
	Build Track = "build"
	// Startup identifies native construction and first-frame evidence.
	Startup Track = "startup"
	// Mechanics identifies deterministic simulation regression evidence.
	Mechanics Track = "mechanics"
	// Checks identifies the explicitly named source checks only.
	Checks Track = "checks"
)

// Status is the outcome of one specific procedure, not a campaign acceptance.
type Status string

const (
	// Pass means the named procedure completed successfully.
	Pass Status = "pass"
	// Fail means the procedure ran and failed.
	Fail Status = "fail"
	// Unexecuted means the procedure did not start or a prerequisite was absent.
	Unexecuted Status = "unexecuted"
)

// RevisionSource identifies how revision metadata was obtained.
type RevisionSource string

const (
	// RevisionExplicit is a caller-supplied identity, not verified Git provenance.
	RevisionExplicit RevisionSource = "explicit"
	// RevisionGit identifies the checkout HEAD, not its uncommitted changes.
	RevisionGit RevisionSource = "git"
	// RevisionUnavailable means no revision identity could be obtained.
	RevisionUnavailable RevisionSource = "unavailable"
)

// RevisionMetadata keeps unavailable revision information separate from results.
type RevisionMetadata struct {
	Revision string         `json:"revision"`
	Source   RevisionSource `json:"source"`
	Detail   string         `json:"detail"`
}

// CandidateLabel labels working-tree evidence, never designated-base evidence.
func (metadata RevisionMetadata) CandidateLabel() string {
	revision := metadata.Revision
	if revision == "" {
		revision = "revision unavailable"
	}
	return revision + " (working tree under test; not a designated-base checkout)"
}

// ResolveRevision accepts archive metadata explicitly or probes Git. An absent
// Git executable or checkout is recorded without preventing unrelated probes.
// The returned result preserves the identity probe's actual outcome.
func ResolveRevision(ctx context.Context, directory, explicit string) (_ RevisionMetadata, _ Result) {
	defer mon.Task()(&ctx)(nil)

	if revision := strings.TrimSpace(explicit); revision != "" {
		metadata := RevisionMetadata{Revision: revision, Source: RevisionExplicit, Detail: "Caller supplied; source provenance is not independently verified."}
		return metadata, NotRun(metadata.CandidateLabel(), Build, []string{"git", "rev-parse", "HEAD"}, "Explicit revision supplied; Git lookup not required.")
	}

	const revisionBudget = time.Minute
	bounded, cancel := context.WithTimeout(ctx, revisionBudget)
	defer cancel()
	result, probeErr := Run(bounded, "working-tree candidate revision probe", Build, directory, []string{"git", "rev-parse", "HEAD"})
	if probeErr != nil || strings.TrimSpace(result.Output()) == "" {
		detail := "Git revision metadata unavailable."
		if probeErr != nil {
			detail += " " + probeErr.Error()
		}
		return RevisionMetadata{Source: RevisionUnavailable, Detail: detail}, result
	}
	return RevisionMetadata{Revision: strings.TrimSpace(result.Output()), Source: RevisionGit, Detail: "HEAD only; see working-tree status and diff."}, result
}

// Result owns one observed command outcome. A zero result has no execution evidence.
type Result struct {
	revision string
	track    Track
	command  []string
	status   Status
	output   string
	detail   string
	at       time.Time
	started  time.Time
	elapsed  time.Duration
	exitCode *int
}

// NotRun records a missing prerequisite without recording a successful execution.
func NotRun(revision string, track Track, command []string, reason string) Result {
	return Result{revision: revision, track: track, command: slices.Clone(command), status: Unexecuted, detail: reason, at: time.Now().UTC()}
}

// Completed records an already executed in-process probe, including its cleanup.
func Completed(revision string, track Track, command []string, cause error) Result {
	result := Result{revision: revision, track: track, command: slices.Clone(command), status: Pass, at: time.Now().UTC()}
	if cause != nil {
		result.status, result.detail = Fail, cause.Error()
	}
	return result
}

// Run executes exactly the named command. Start failures remain unexecuted;
// nonzero exits, cancellation and deadlines after starting are failures.
func Run(ctx context.Context, revision string, track Track, directory string, command []string) (_ Result, err error) {
	defer mon.Task()(&ctx)(&err)

	result := NotRun(revision, track, command, "command did not start")
	if len(command) == 0 || revision == "" {
		return result, fmt.Errorf("missing command or revision")
	}
	process := newProbeCommand(ctx, command[0], command[1:]...)
	process.Dir = directory
	process.WaitDelay = commandPipeBudget
	var output bytes.Buffer
	process.Stdout, process.Stderr = &output, &output
	started := time.Now()
	if err = process.Start(); err != nil {
		result.detail = err.Error()
		return result, err
	}
	err = errors.Join(process.Wait(), ctx.Err())
	result = Completed(revision, track, command, err)
	code := process.ProcessState.ExitCode()
	result.started, result.elapsed, result.exitCode = started.UTC(), time.Since(started), &code
	result.output = output.String()
	return result, err
}

// Output returns the captured combined process output, without interpreting it.
func (result Result) Output() string { return result.output }

// Status returns unexecuted for a zero result.
func (result Result) Status() Status {
	if result.status == "" {
		return Unexecuted
	}
	return result.status
}

// Write emits evidence to a caller-owned artifact or test log, never the checkout.
// It records only its own track; it asserts nothing about human or visual approval.
func (result Result) Write(ctx context.Context, output io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return err
	}
	if output == nil || result.revision == "" || len(result.command) == 0 {
		return fmt.Errorf("incomplete qualification evidence")
	}
	record := struct {
		Revision string        `json:"revision"`
		Track    Track         `json:"track"`
		Command  []string      `json:"command"`
		Status   Status        `json:"status"`
		Output   string        `json:"output"`
		Detail   string        `json:"detail"`
		At       time.Time     `json:"at"`
		Started  time.Time     `json:"started_at,omitzero"`
		Elapsed  time.Duration `json:"elapsed_nanoseconds"`
		ExitCode *int          `json:"exit_code"`
	}{Revision: result.revision, Track: result.track, Command: result.command, Status: result.Status(), Output: result.output, Detail: result.detail, At: result.at, Started: result.started, Elapsed: result.elapsed, ExitCode: result.exitCode}

	return json.NewEncoder(output).Encode(record)
}
