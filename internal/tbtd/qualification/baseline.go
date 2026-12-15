// Copyright (C) 2026 crawter
// All rights reserved.

// Package qualification records probe outcomes without promoting missing evidence.
package qualification

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"
)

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

// Result owns one observed command outcome. A zero result has no execution evidence.
type Result struct {
	revision string
	track    Track
	command  []string
	status   Status
	output   string
	detail   string
	at       time.Time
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
	process := exec.CommandContext(ctx, command[0], command[1:]...)
	process.Dir = directory
	var output bytes.Buffer
	process.Stdout, process.Stderr = &output, &output
	if err = process.Start(); err != nil {
		result.detail = err.Error()
		return result, err
	}
	err = process.Wait()
	result = Completed(revision, track, command, err)
	result.output = output.String()
	return result, err
}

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
		Revision string    `json:"revision"`
		Track    Track     `json:"track"`
		Command  []string  `json:"command"`
		Status   Status    `json:"status"`
		Output   string    `json:"output"`
		Detail   string    `json:"detail"`
		At       time.Time `json:"at"`
	}{Revision: result.revision, Track: result.track, Command: result.command, Status: result.Status(), Output: result.output, Detail: result.detail, At: result.at}

	return json.NewEncoder(output).Encode(record)
}
