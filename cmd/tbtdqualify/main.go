// Copyright (C) 2026 crawter
// All rights reserved.

// Command tbtdqualify records qualification evidence without approving milestones.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/qualification"
)

var mon = monkit.Package()

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func run(ctx context.Context, args []string, diagnostics io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	parser := flag.NewFlagSet("qualify", flag.ContinueOnError)
	parser.SetOutput(diagnostics)
	rootPath := parser.String("root", ".", "candidate checkout")
	outputPath := parser.String("output", os.TempDir(), "existing artifact parent outside the checkout")
	mode := parser.String("mode", string(content.VerifyRelease), "release or explicit development-proxy")
	performancePath := parser.String("performance", "", "optional representative presented-frame capture JSON")
	if err = parser.Parse(args); err != nil {
		return err
	}
	if parser.NArg() != 0 {
		return errors.New("unexpected qualification arguments")
	}
	policy := content.VerifyMode(*mode)
	if err = policy.Validate(); err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(*rootPath)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	artifacts, err := artifactDirectory(ctx, root, *outputPath)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(diagnostics, "Qualification artifacts:", artifacts); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(artifacts, "commands.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, log.Sync(), log.Close()) }()
	const identityBudget = time.Minute
	identityCtx, cancelIdentity := context.WithTimeout(ctx, identityBudget)
	defer cancelIdentity()
	identity, identityErr := qualification.Run(identityCtx, "candidate identity probe", qualification.Build, root, []string{"git", "rev-parse", "HEAD"})
	if err = identity.Write(context.WithoutCancel(ctx), log); err != nil {
		return errors.Join(identityErr, err)
	}
	if identityErr != nil {
		return identityErr
	}
	revision := strings.TrimSpace(identity.Output()) + " (working tree under test; see source status and diff)"
	probes, err := qualification.Procedures(ctx, policy, artifacts)
	if err != nil {
		return err
	}
	identityProbes := []qualification.Probe{
		{Track: qualification.Build, Command: []string{"git", "status", "--porcelain=v1"}},
		{Track: qualification.Build, Command: []string{"git", "diff", "--binary", "HEAD"}},
	}
	probes = append(identityProbes, probes...)
	runErr := qualification.Execute(ctx, revision, root, probes, log)
	performanceErr := recordPerformance(context.WithoutCancel(ctx), *performancePath, artifacts)
	return errors.Join(runErr, performanceErr)
}

func artifactDirectory(ctx context.Context, root, parent string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	parent, err = filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, parent)
	if err != nil {
		return "", err
	}
	if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("qualification artifacts must be outside the maintained checkout")
	}
	return os.MkdirTemp(parent, "receipt-qualification-")
}

func recordPerformance(ctx context.Context, source, artifacts string) (err error) {
	defer mon.Task()(&ctx)(&err)

	measurement, loadErr := readMeasurement(ctx, source)
	report, measureErr := qualification.MeasureGameplay(ctx, measurement)
	measureErr = errors.Join(loadErr, measureErr)
	if measureErr != nil {
		report.Status, report.Reason = qualification.Unverified, measureErr.Error()
	}
	output, err := os.OpenFile(filepath.Join(artifacts, "performance.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.Join(measureErr, err)
	}
	defer func() { err = errors.Join(err, output.Sync(), output.Close()) }()
	if err = json.NewEncoder(output).Encode(report); err != nil {
		return errors.Join(measureErr, err)
	}
	if report.Status == qualification.Fail {
		measureErr = errors.Join(measureErr, errors.New("representative gameplay mean FPS is below the provisional target"))
	}
	return measureErr
}

func readMeasurement(ctx context.Context, source string) (_ *qualification.GameplayMeasurement, err error) {
	defer mon.Task()(&ctx)(&err)

	if source == "" {
		return nil, nil
	}
	input, err := os.Open(source)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, input.Close()) }()
	const captureLimit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(input, captureLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > captureLimit {
		return nil, errors.New("representative capture exceeds the input limit")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var measurement *qualification.GameplayMeasurement
	if err = decoder.Decode(&measurement); err != nil {
		return nil, err
	}
	if measurement == nil {
		return nil, errors.New("representative capture must not be null")
	}
	var trailing json.RawMessage
	if err = decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected trailing representative capture data")
	}
	return measurement, nil
}
