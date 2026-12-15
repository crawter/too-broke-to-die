// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRecorderCancellationAfterStartPreservesCause(t *testing.T) {
	directory := t.TempDir()
	readyPath, blockedPath := filepath.Join(directory, "ready"), filepath.Join(directory, "blocked")
	for _, name := range []string{readyPath, blockedPath} {
		if err := syscall.Mkfifo(name, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ready, err := os.OpenFile(readyPath, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	readDone := make(chan error, 1)
	go func() {
		var marker [1]byte
		_, readErr := ready.Read(marker[:])
		readDone <- readErr
	}()
	type outcome struct {
		result Result
		err    error
	}
	runDone := make(chan outcome, 1)
	go func() {
		result, runErr := Run(ctx, "candidate", Startup, directory, []string{"sh", "-c", "printf x > \"$1\"; cat \"$2\"", "qualification", readyPath, blockedPath})
		runDone <- outcome{result: result, err: runErr}
	}()

	var got outcome
	select {
	case err = <-readDone:
		cancel()
		got = <-runDone
	case got = <-runDone:
		closeErr := ready.Close()
		err = errors.Join(closeErr, <-readDone, errors.New("process exited before readiness"))
		ready = nil
	}
	if ready != nil {
		err = errors.Join(err, ready.Close())
	}

	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(got.err, context.Canceled) || got.result.Status() != Fail || got.result.exitCode == nil || got.result.elapsed <= 0 {
		t.Fatalf("started cancellation lost its cause or execution evidence: %+v, %v", got.result, got.err)
	}
}
