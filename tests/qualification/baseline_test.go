// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/content"
)

const (
	baselineRevision = "bd6125fd2ea541479ab70f9a277b5b853a00969f"
	probeBudget      = 2 * time.Minute
)

type probeStatus string

const (
	probePassed     probeStatus = "pass"
	probeFailed     probeStatus = "fail"
	probeSkipped    probeStatus = "skipped"
	probeUnexecuted probeStatus = "unexecuted"
)

type probeResult struct {
	Revision string      `json:"revision"`
	Track    string      `json:"track"`
	Command  []string    `json:"command"`
	Status   probeStatus `json:"status"`
	Output   string      `json:"output"`
}

// TestDesignatedBase logs actual outcomes; a passing recorder test means its
// record is valid, not that every probed gate passed. The JSON is also written
// only to a test-owned directory, never to maintained qualification documents.
func TestDesignatedBase(t *testing.T) {
	base := extractBaseline(t)
	for _, name := range []string{
		"internal/tbtd/simulation/mechanics_constants_test.go",
		"internal/tbtd/desktop/startup_test.go",
	} {
		data, err := os.ReadFile(filepath.Join("../..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(base, filepath.FromSlash(name)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var results []probeResult
	for _, probe := range []struct {
		track string
		args  []string
	}{
		{track: "build", args: []string{"go", "build", "./..."}},
		{track: "mechanics", args: []string{"go", "test", "-json", "-count=1", "./internal/tbtd/simulation"}},
		{track: "source vet", args: []string{"go", "vet", "./cmd/tbtdcontent", "./internal/tbtd/content", "./internal/tbtd/simulation"}},
		{track: "native construction and close", args: []string{"go", "test", "-json", "-count=1", "./internal/tbtd/desktop", "-run", "^TestNativeStartup$"}},
	} {
		result := runProbe(t.Context(), base, probe.track, probe.args)
		results = append(results, result)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	committed, readErr := root.ReadFile("content/manifest.json")
	for _, mode := range []content.VerifyMode{content.VerifyDevelopmentProxy, content.VerifyRelease} {
		result := probeResult{Revision: baselineRevision, Track: "committed manifest", Command: []string{"VerifyManifest", string(mode)}, Status: probePassed}
		err := readErr
		if err == nil {
			err = content.VerifyManifest(t.Context(), root.FS(), committed, mode)
		}
		if err != nil {
			result.Status, result.Output = probeFailed, err.Error()
		}
		results = append(results, result)
	}
	for _, track := range []string{"full check script", "human playthrough", "recovery qualification", "final assets and visual acceptance", "performance", "Astra comparison"} {
		results = append(results, probeResult{Revision: baselineRevision, Track: track, Status: probeUnexecuted, Output: "not exercised by this source probe"})
	}

	record := struct {
		RecordedAt time.Time     `json:"recorded_at"`
		OS         string        `json:"os"`
		Arch       string        `json:"arch"`
		GoVersion  string        `json:"go_version"`
		Results    []probeResult `json:"results"`
	}{RecordedAt: time.Now().UTC(), OS: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version(), Results: results}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(t.TempDir(), "baseline.json"), data, 0600); err != nil {
		t.Fatal(err)
	}

	t.Logf("designated base with regression/startup test overlays only; not the implementation candidate:\n%s", data)
}

func extractBaseline(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), probeBudget)
	defer cancel()
	command := exec.CommandContext(ctx, "git", "archive", "--format=tar", baselineRevision)
	command.Dir = "../.."
	var stderr bytes.Buffer
	command.Stderr = &stderr
	data, err := command.Output()
	if err != nil {
		t.Skipf("baseline probes unexecuted: designated Git object unavailable: %v: %s", err, stderr.String())
	}
	directory := t.TempDir()
	reader := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		// Git archives carry revision metadata in a global PAX header,
		// which is not a filesystem entry to extract.
		if header.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := strings.TrimSuffix(header.Name, "/")
		if !fs.ValidPath(name) {
			t.Fatalf("unsafe archive path %q", name)
		}
		path := filepath.Join(directory, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(path, 0700); err != nil {
				t.Fatal(err)
			}
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, copyErr := io.Copy(file, reader)
			if err = errors.Join(copyErr, file.Close()); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("unsupported archive entry %q", name)
		}
	}
	return directory
}

func runProbe(ctx context.Context, directory, track string, args []string) probeResult {
	ctx, cancel := context.WithTimeout(ctx, probeBudget)
	defer cancel()
	result := probeResult{Revision: baselineRevision, Track: track, Command: args, Status: probePassed}
	command := exec.CommandContext(ctx, args[0], args[1:]...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	result.Output = string(output)
	if err != nil {
		result.Status = probeFailed
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			result.Status = probeUnexecuted
		}
		result.Output += fmt.Sprintf("\ncommand error: %v", err)
		return result
	}
	// Package-level success is insufficient when tests skipped or none ran.
	var sawTest bool
	for _, line := range bytes.Split(output, []byte{'\n'}) {
		var event struct{ Action, Test string }
		if json.Unmarshal(line, &event) != nil {
			continue
		}
		if event.Test != "" && (event.Action == "pass" || event.Action == "skip") {
			sawTest = true
		}
		if event.Action == "skip" {
			result.Status = probeSkipped
		}
	}
	if slices.Contains(args, "-json") && !sawTest && result.Status == probePassed {
		result.Status = probeUnexecuted
		result.Output += "\nno completed test cases were observed"
	}
	return result
}

func TestProbeRecordsRealOutcomes(t *testing.T) {
	if os.Getenv("QUALIFICATION_PROBE_HELPER") == "1" {
		for i, arg := range os.Args {
			if arg != "--" || i+1 >= len(os.Args) {
				continue
			}
			switch os.Args[i+1] {
			case "fail":
				os.Exit(23)
			case "skip":
				if _, err := fmt.Fprintln(os.Stdout, `{"Action":"skip","Test":"display"}`); err != nil {
					t.Fatal(err)
				}
			case "pass":
				if _, err := fmt.Fprintln(os.Stdout, `{"Action":"pass","Test":"mechanics"}`); err != nil {
					t.Fatal(err)
				}
			case "no-tests":
				if _, err := fmt.Fprintln(os.Stdout, `{"Action":"pass","Package":"fixture"}`); err != nil {
					t.Fatal(err)
				}
			}
			return
		}
		t.Fatal("helper mode missing")
	}
	t.Setenv("QUALIFICATION_PROBE_HELPER", "1")
	for _, test := range []struct {
		mode string
		want probeStatus
	}{
		{mode: "pass", want: probePassed},
		{mode: "fail", want: probeFailed},
		{mode: "skip", want: probeSkipped},
		{mode: "no-tests", want: probeUnexecuted},
	} {
		t.Run(test.mode, func(t *testing.T) {
			args := []string{os.Args[0], "-test.run=^TestProbeRecordsRealOutcomes$", "--", test.mode, "-json"}

			result := runProbe(t.Context(), ".", "fixture process", args)

			if result.Status != test.want {
				t.Fatalf("recorded %s, want %s: %s", result.Status, test.want, result.Output)
			}
			if test.mode == "fail" && !strings.Contains(result.Output, "exit status 23") {
				t.Fatal("failed process exit evidence was lost")
			}
		})
	}
	missing := filepath.Join(t.TempDir(), "unavailable-executable")

	result := runProbe(t.Context(), ".", "unavailable tool", []string{missing})

	if result.Status != probeUnexecuted {
		t.Fatalf("unavailable tool recorded as %s", result.Status)
	}
}
