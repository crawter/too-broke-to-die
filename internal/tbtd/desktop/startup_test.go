// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/qualification"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// Keep the probe on the initial OS thread through TestMain.
func init() {
	if os.Getenv("TBTD_NATIVE_STARTUP_PROBE") == "1" {
		runtime.LockOSThread()
	}
}

func TestMain(tests *testing.M) {
	if os.Getenv("TBTD_NATIVE_STARTUP_PROBE") != "1" {
		tests.Run()
		return
	}
	// The native audio callback can enter Go only after package initialization.
	err := probeNativeStartup(context.Background(), os.Getenv("TBTD_NATIVE_CONTENT"), os.Getenv("TBTD_NATIVE_PROFILE"))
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
	revisionCtx, cancelRevision := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancelRevision()
	metadata, identity := qualification.ResolveRevision(revisionCtx, ".", os.Getenv("TBTD_QUALIFICATION_REVISION"))
	t.Logf("revision metadata: %+v; Git probe: %s", metadata, identity.Status())
	revision := metadata.CandidateLabel()
	if os.Getenv("DISPLAY") == "" {
		command := []string{"desktop.New", "Program.Close"}
		result := qualification.NotRun(revision, qualification.Startup, command, "DISPLAY absent; native startup unexecuted")
		var data bytes.Buffer
		if err := result.Write(t.Context(), &data); err != nil {
			t.Fatal(err)
		}
		t.Log(data.String())
		t.Skip("DISPLAY absent; checkout native startup is unexecuted, not passed")
	}
	t.Setenv("TBTD_NATIVE_CONTENT", "")
	t.Setenv("TBTD_NATIVE_MIXED_CUES", "")

	runNativeStartupProbe(t, revision, nil)
}

func TestNativeStartupWithFixtureContent(t *testing.T) {
	var displayRunner []string
	if os.Getenv("DISPLAY") == "" {
		xvfb, err := exec.LookPath("xvfb-run")
		if err != nil {
			t.Skip("DISPLAY and xvfb-run absent; fixture native startup unexecuted")
		}
		displayRunner = []string{xvfb, "-a"}
		t.Setenv("LIBGL_ALWAYS_SOFTWARE", "1")
	}
	for _, test := range []struct {
		name      string
		installed bool
		mixed     bool
	}{
		{name: "generated"},
		{name: "installed", installed: true},
		{name: "installed mixed cues", installed: true, mixed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := releaseCanvasContent(t)
			t.Setenv("TBTD_NATIVE_MIXED_CUES", "")
			if test.mixed {
				addStartupCue(t, files)
				t.Setenv("TBTD_NATIVE_MIXED_CUES", "1")
				if runtime.GOOS == "linux" {
					// Use the native mixer without requiring physical audio hardware.
					alsa := filepath.Join(t.TempDir(), "alsa.conf")
					if err := os.WriteFile(alsa, []byte("pcm.!default { type null }\n"), 0600); err != nil {
						t.Fatal(err)
					}
					t.Setenv("ALSA_CONFIG_PATH", alsa)
					t.Setenv("PULSE_SERVER", "unix:"+filepath.Join(t.TempDir(), "pulse"))
				}
			}
			if test.installed {
				commitInstalledFixture(t, files)
			}
			t.Setenv("TBTD_NATIVE_CONTENT", contentDirectory(t, files))

			runNativeStartupProbe(t, "synthetic fixture content", displayRunner)
		})
	}
}

func runNativeStartupProbe(t *testing.T, revision string, displayRunner []string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TBTD_NATIVE_STARTUP_PROBE", "1")
	t.Setenv("TBTD_NATIVE_PROFILE", t.TempDir())
	command := append(append([]string(nil), displayRunner...), executable, "-test.run=^$")
	// The race-enabled source probe validates the generated manifest
	// at both native loaders while other packages run concurrently.
	const probeTimeout = 2 * time.Minute
	ctx, cancel := context.WithTimeout(t.Context(), probeTimeout)
	defer cancel()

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

func probeNativeStartup(ctx context.Context, directory, profile string) (err error) {
	fixture := directory != ""
	if !fixture {
		directory, err = filepath.Abs("../../..")
		if err != nil {
			return err
		}
	}
	config := Config{ContentDir: directory, DataDir: profile, ProductVersion: "baseline-probe", Sensitive: []string{"qualification"}, Windowed: true, AssetMode: content.VerifyRelease, DrainBudget: 5 * time.Second}

	program, err := New(ctx, config, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, program.Close()) }()
	if !fixture {
		return nil
	}
	if program.cache == nil || program.mixer == nil || program.audioFailed {
		return errors.New("fixture startup did not initialize graphics and audio without recovery")
	}
	if os.Getenv("TBTD_NATIVE_MIXED_CUES") == "1" {
		return probeMixedCuePlayback(ctx, program)
	}
	return nil
}

func probeMixedCuePlayback(ctx context.Context, program *Program) error {
	if !rl.IsAudioDeviceReady() {
		return errors.New("the delivered cue did not open the native audio device")
	}
	view, err := session.NewFrameView(ctx, session.FrameViewData{State: session.StateActive}, campaign.Snapshot{}, "", 0)
	if err != nil {
		return err
	}
	levels := settings.Defaults(ctx).Audio
	for i, cue := range []string{"sfx-throw-impact", "sfx-service-accept"} {
		frame := audio.Frame{Focused: true, Settings: levels, Cues: []session.SemanticEvent{{
			Kind: "effect", Entity: "player", Tick: uint64(i + 1), Parameters: []session.EventParameter{{Name: "asset", Value: cue}},
		}}}
		if err = program.mixer.Update(ctx, view, frame); err != nil {
			return fmt.Errorf("startup mixer could not process cue %s: %w", cue, err)
		}
	}
	return nil
}

func TestDefaultStartupRejectsInvalidDelivery(t *testing.T) {
	for _, test := range []struct {
		name        string
		change      func(*testing.T, fstest.MapFS)
		corrupt     bool
		wantMissing bool
	}{
		{name: "proxy picture", wantMissing: true, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			const path = "content/catalogue/visuals.json"
			var register struct {
				SchemaVersion int                    `json:"schema_version"`
				Records       []content.VisualRecord `json:"records"`
			}
			if err := json.Unmarshal(files[path].Data, &register); err != nil {
				t.Fatal(err)
			}
			register.Records = append(register.Records, content.VisualRecord{
				ID: "ART-UNDELIVERED", Kind: "prop", Direction: "Undelivered fixture prop.",
				Bindings: []string{}, Technical: content.VisualTechnical{ExportFormat: "RGBA PNG"},
			})
			putInstalledJSON(t, files, path, register)
		}},
		{name: "proxy font", wantMissing: true, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			for _, name := range []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "OFL.txt", "provenance.json"} {
				delete(files, "content/fonts/"+name)
			}
		}},
		{name: "invalid present audio", corrupt: true},
	} {
		for _, installed := range []bool{false, true} {
			name := test.name + "/generated"
			if installed {
				name = test.name + "/installed"
			}
			t.Run(name, func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				files := releaseCanvasContent(t)
				if test.change != nil {
					test.change(t, files)
				}
				if test.corrupt {
					addStartupCue(t, files)
				}
				if installed {
					commitInstalledFixture(t, files)
				}
				if test.corrupt {
					files[startupCuePath] = &fstest.MapFile{Data: []byte("invalid WAV")}
				}
				config := testConfig(t)
				config.ContentDir = contentDirectory(t, files)
				window := &recordingWindow{}
				boundary := filesystemBoundary{open: os.OpenRoot, create: platform.CreateRoot, close: func(root *os.Root) error { return root.Close() }}

				program, err := newWithNative(t.Context(), config, boundary, window)
				if program != nil {
					if closeErr := program.Close(); closeErr != nil {
						t.Error(closeErr)
					}
				}

				if program != nil || err == nil || (test.wantMissing && !errors.Is(err, content.ErrFinalMediaMissing)) || (test.corrupt && !content.ErrInvalid.Has(err)) {
					t.Fatalf("invalid default startup delivery not refused: %v", err)
				}
			})
		}
	}
}
