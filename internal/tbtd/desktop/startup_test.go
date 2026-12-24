// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/qualification"
)

// init is the owned probe subprocess's process boundary. Native construction
// must run on its initial OS thread, not on a testing goroutine.
func init() {
	if os.Getenv("TBTD_NATIVE_STARTUP_PROBE") != "1" {
		return
	}
	runtime.LockOSThread()
	err := probeNativeStartup(context.Background(), os.Getenv("TBTD_NATIVE_PROFILE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := fmt.Fprintln(os.Stdout, "native construction and cleanup completed"); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestNativeStartup(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	metadata, identity := qualification.ResolveRevision(ctx, ".", os.Getenv("TBTD_QUALIFICATION_REVISION"))
	t.Logf("revision metadata: %+v; Git probe: %s", metadata, identity.Status())
	revision := metadata.CandidateLabel()
	command := []string{"desktop.New", "Program.Close"}
	if os.Getenv("DISPLAY") == "" {
		result := qualification.NotRun(revision, qualification.Startup, command, "DISPLAY absent; native startup unexecuted")
		var data bytes.Buffer
		if err := result.Write(t.Context(), &data); err != nil {
			t.Fatal(err)
		}
		t.Log(data.String())
		t.Skip("DISPLAY absent; native startup is unexecuted, not passed")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TBTD_NATIVE_STARTUP_PROBE", "1")
	t.Setenv("TBTD_NATIVE_PROFILE", t.TempDir())

	command = []string{executable, "-test.run=^$"}
	result, runErr := qualification.Run(ctx, revision, qualification.Startup, ".", command)
	var data bytes.Buffer
	if err := result.Write(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	if runErr == nil && !strings.Contains(data.String(), "native construction and cleanup completed") {
		runErr = errors.New("subprocess did not confirm the native probe executed")
		result = qualification.Completed(revision, qualification.Startup, command, runErr)
		data.Reset()
		if err := result.Write(t.Context(), &data); err != nil {
			t.Fatal(err)
		}
	}

	t.Log(data.String())
	if runErr != nil {
		t.Fatalf("native startup %s: %v", result.Status(), runErr)
	}
}

func TestNativeStartupArchiveWithoutGit(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("DISPLAY", "")
	t.Setenv("TBTD_NATIVE_STARTUP_PROBE", "")
	for _, test := range []struct {
		name     string
		revision string
		label    string
	}{
		{name: "unavailable revision", label: "revision unavailable"},
		{name: "explicit revision", revision: "archive-candidate", label: "archive-candidate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TBTD_QUALIFICATION_REVISION", test.revision)
			archive := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()

			result, err := qualification.Run(ctx, "archive startup regression", qualification.Checks, archive, []string{executable, "-test.run=^TestNativeStartup$", "-test.v"})
			if err != nil {
				t.Fatal(err)
			}

			output := result.Output()
			if !strings.Contains(output, "--- SKIP: TestNativeStartup") || !strings.Contains(output, `"status":"unexecuted"`) || !strings.Contains(output, test.label+" (working tree under test; not a designated-base checkout)") {
				t.Fatalf("archive startup failed before recording the display skip: %s", output)
			}
		})
	}
}

func probeNativeStartup(ctx context.Context, profile string) error {
	directory, err := filepath.Abs("../../..")
	if err != nil {
		return err
	}
	config := Config{ContentDir: directory, DataDir: profile, ProductVersion: "baseline-probe", Sensitive: []string{"qualification"}, Windowed: true, AssetMode: content.VerifyRelease, DrainBudget: 5 * time.Second}

	program, err := New(ctx, config, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		return err
	}
	return program.Close()
}
