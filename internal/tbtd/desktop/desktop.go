// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
	monkit "github.com/spacemonkeygo/monkit/v3"
	"github.com/zeebo/errs"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/diagnostics"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var (
	_ windowBoundary       = raylibWindow{}
	_ audioOutput          = (*audio.Mixer)(nil)
	_ render.AssetResolver = (*content.AssetBindings)(nil)
)

// WindowTitle is the product identity used by the native window.
const WindowTitle = "The Last Receipt"

// ErrRuntimeUnavailable means the program has no initialized native renderer.
var ErrRuntimeUnavailable = errors.New("native desktop runtime not yet wired")

// ErrWorkerExited marks a persistence worker that stopped before shutdown.
var ErrWorkerExited = errors.New("persistence worker exited unexpectedly")

// Program owns the window, profile writer, local recorder, and filesystem roots.
// The caller must keep the initial OS thread locked through Run and Close.
type Program struct {
	log              *slog.Logger
	window           windowBoundary
	ownerThread      uint64
	manifest         *content.Manifest
	definitions      *content.Campaign
	texts            *content.Text
	cache            *assets.Cache
	sampler          *input.Sampler
	ui               *render.Interface
	renderer         *render.Renderer
	mixer            audioOutput
	sound            *audio.Director
	audioFailed      bool
	preferences      session.SettingsStore
	settingsWork     *session.SettingsInput
	settingsFailure  session.ErrorCode
	settingsFromMenu bool
	settingsLiveSave bool
	settingsRetrying bool
	draftLive        bool
	desktopExit      bool
	restoreFocus     bool
	recoveryFocus    session.FocusChange
	contentRoot      *os.Root
	profileRoot      *os.Root
	profileLock      *platform.ProfileLock
	store            *persistence.Store
	recorder         *diagnostics.Recorder
	session          *session.Service
	replay           campaignReplay
	windowed         bool
	reset            bool
	values           settings.Values
	preferredDisplay settings.Display
	settingsDraft    *settings.Values
	settingsPending  session.RequestID
	settingsSequence uint64
	mu               sync.Mutex
	writerDone       chan struct{}
	writerStop       context.CancelFunc
	writerErr        error
	runCancel        context.CancelFunc
	runDone          chan struct{}
	runStarted       bool
	closing          bool
	closed           bool
	shutdown         chan struct{}
	shutdownOnce     sync.Once
	closeOnce        sync.Once
	closeErr         error
	closeRoot        func(*os.Root) error
}

// New validates authored definitions and acquires the exclusive profile writer.
// It starts no application worker. Any partial acquisition is rolled back.
func New(ctx context.Context, config Config, log *slog.Logger) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)
	if log == nil {
		return nil, errors.New("missing desktop logger")
	}
	program, err := newWithNative(ctx, config, filesystemBoundary{
		open:   os.OpenRoot,
		create: platform.CreateRoot,
		close:  func(root *os.Root) error { return root.Close() },
	}, raylibWindow{})
	if err != nil {
		return nil, err
	}
	program.log = log
	return program, nil
}

// newWithNative keeps all native acquisition on the caller's locked thread.
// The cache and mixer own their handles; the renderer only borrows the cache.
func newWithNative(ctx context.Context, config Config, files filesystemBoundary, window windowBoundary) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)
	return newWithAssetLoader(ctx, config, files, window, assets.NewWithMode)
}

// assetLoader is an external native-resource factory at the composition root.
type assetLoader func(context.Context, fs.FS, *content.Manifest, assets.ThreadID, []string, content.VerifyMode) (*assets.Cache, error)

func newWithAssetLoader(ctx context.Context, config Config, files filesystemBoundary, window windowBoundary, load assetLoader) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)

	if load == nil {
		return nil, errors.New("missing asset loader")
	}
	program, err := newWithWindow(ctx, config, files, window)
	if err != nil {
		return nil, err
	}
	program.ownerThread = nativeThreadID()
	defer func() {
		if err != nil {
			err = errs.Combine(err, program.Close())
		}
	}()
	filesystem := program.contentRoot.FS()
	program.cache, err = load(ctx, filesystem, program.manifest, nativeThreadID, nil, config.AssetMode)
	if err != nil {
		return nil, err
	}
	values := settings.Defaults(ctx)
	program.sampler, err = input.NewNative(ctx, values, nativeThreadID)
	if err != nil {
		return nil, err
	}
	program.ui, err = render.NewLevelInterface(ctx, program.texts, program.definitions, program.sampler, values)
	if err != nil {
		return nil, err
	}
	bindings, err := content.NewAssetBindings(ctx, program.manifest)
	if err != nil {
		return nil, err
	}
	program.sound, err = audio.NewDirector(ctx, filesystem, program.definitions)
	if err != nil {
		return nil, err
	}
	program.renderer, err = render.New(ctx, program.cache, nativeThreadID, program.ui, render.WithAssetResolver(bindings))
	if err != nil {
		return nil, err
	}
	if err = program.openAudio(ctx, func(ctx context.Context) (audioOutput, error) {
		mixer, openErr := audio.NewWithMode(ctx, filesystem, program.manifest, nativeThreadID, "shared", config.AssetMode)
		if mixer == nil {
			return nil, openErr
		}
		return mixer, openErr
	}); err != nil {
		return nil, err
	}
	return program, nil
}

// windowBoundary is the operating-system window boundary. Its owner calls all
// methods on the locked initial thread. Open must clean up on failure.
type windowBoundary interface {
	Open(context.Context, string) error
	Apply(context.Context, settings.Display) error
	Close(context.Context) error
}

type raylibWindow struct{}

func (raylibWindow) Open(ctx context.Context, title string) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = ctx.Err(); err != nil {
		return err
	}
	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagWindowHighdpi | rl.FlagVsyncHint | rl.FlagWindowAlwaysRun)
	rl.InitWindow(1280, 720, title)
	if !rl.IsWindowReady() {
		return session.GraphicsUnavailable
	}
	rl.SetExitKey(rl.KeyNull)
	rl.SetTargetFPS(60)
	return nil
}

func (raylibWindow) Apply(ctx context.Context, display settings.Display) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = ctx.Err(); err != nil {
		return err
	}
	if !rl.IsWindowReady() {
		return session.GraphicsUnavailable
	}
	if display.Width < 1280 || display.Height < 720 || display.Width > 16384 || display.Height > 16384 {
		return settings.ErrInvalid
	}
	if display.Mode != settings.Windowed && display.Mode != settings.Borderless && display.Mode != settings.Fullscreen {
		return settings.ErrInvalid
	}
	if display.Mode != settings.Fullscreen && rl.IsWindowState(rl.FlagFullscreenMode) {
		rl.ToggleFullscreen()
	}
	if display.Mode != settings.Borderless && rl.IsWindowState(rl.FlagBorderlessWindowedMode) {
		rl.ToggleBorderlessWindowed()
	}
	switch display.Mode {
	case settings.Borderless:
		if !rl.IsWindowState(rl.FlagBorderlessWindowedMode) {
			rl.ToggleBorderlessWindowed()
		}
	case settings.Fullscreen:
		if !rl.IsWindowState(rl.FlagFullscreenMode) {
			rl.ToggleFullscreen()
		}
	}
	// Mode transitions may select the current monitor size; request the
	// player's resolution after switching modes.
	if rl.GetScreenWidth() != display.Width || rl.GetScreenHeight() != display.Height {
		rl.SetWindowSize(display.Width, display.Height)
	}
	if display.VSync {
		rl.SetWindowState(rl.FlagVsyncHint)
	} else {
		rl.ClearWindowState(rl.FlagVsyncHint)
	}
	return nil
}

func (raylibWindow) Close(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	rl.CloseWindow()
	return nil
}

func newWithWindow(ctx context.Context, config Config, files filesystemBoundary, window windowBoundary) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)
	return newWithWindowContent(ctx, config, files, window, loadStartupContent)
}

func newWithWindowContent(ctx context.Context, config Config, files filesystemBoundary, window windowBoundary, load startupContentLoader) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)

	if window == nil {
		return nil, errors.New("missing window boundary")
	}
	program, err := newWithFilesystemContent(ctx, config, files, load)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errs.Combine(err, program.Close())
		}
	}()
	if err = window.Open(ctx, WindowTitle); err != nil {
		return nil, fmt.Errorf("open window: %w", err)
	}
	program.window = window
	return program, nil
}

// filesystemBoundary isolates the owned directory operations from the native
// filesystem. It does not substitute campaign, session, or persistence logic.
type filesystemBoundary struct {
	open   func(string) (*os.Root, error)
	create func(context.Context, string) (*platform.Root, error)
	close  func(*os.Root) error
}

func newWithFilesystem(ctx context.Context, config Config, files filesystemBoundary) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)
	return newWithFilesystemContent(ctx, config, files, loadStartupContent)
}

func newWithFilesystemContent(ctx context.Context, config Config, files filesystemBoundary, load startupContentLoader) (_ *Program, err error) {
	defer mon.Task()(&ctx)(&err)

	if files.open == nil || files.create == nil || files.close == nil || load == nil {
		return nil, errors.New("missing filesystem boundary")
	}
	if err = config.Validate(ctx); err != nil {
		return nil, err
	}
	program := &Program{windowed: config.Windowed, reset: config.ResetSettings, closeRoot: files.close}
	defer func() {
		if err != nil {
			err = errs.Combine(err, program.Close())
		}
	}()
	program.contentRoot, err = files.open(config.ContentDir)
	if err != nil {
		return nil, fmt.Errorf("open content root: %w", errors.Join(session.ContentInvalid, err))
	}
	if program.contentRoot == nil {
		return nil, errors.New("filesystem returned a nil content root")
	}
	startup, err := load(ctx, program.contentRoot.FS(), config.AssetMode)
	if err != nil {
		return nil, err
	}
	program.manifest, program.definitions, program.texts = startup.manifest, startup.definitions, startup.texts
	definitions, texts, manifestDigest := startup.definitions, startup.texts, startup.manifestDigest
	owner, err := campaign.New(ctx, definitions)
	if err != nil {
		return nil, err
	}
	codec, err := persistence.NewLevelCodec(ctx, owner, definitions, persistence.Compatibility{
		ProductVersion: config.ProductVersion,
		ContentVersion: content.ProductContentVersion,
		ManifestDigest: manifestDigest,
	}, nil)
	if err != nil {
		return nil, err
	}
	root, err := files.create(ctx, config.DataDir)
	if err != nil {
		return nil, fmt.Errorf("create profile root: %w", errors.Join(session.StorageDenied, err))
	}
	if root == nil {
		return nil, errors.New("filesystem returned a nil profile root")
	}
	if err = root.Close(); err != nil {
		return nil, fmt.Errorf("close profile creation root: %w", err)
	}
	program.store, err = persistence.Open(ctx, config.DataDir, codec, 8, config.DrainBudget)
	if err != nil {
		return nil, fmt.Errorf("open profile: %w", errors.Join(session.StorageDenied, err))
	}
	// The program owns exclusivity beyond the worker's drain, through native
	// cleanup. A stopped store must not allow a second desktop to take over.
	program.profileLock, err = program.store.TakeProfileLock(ctx)
	if err != nil {
		return nil, err
	}
	program.preferences = program.store.Settings()
	program.profileRoot, err = files.open(config.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open diagnostics root: %w", err)
	}
	if program.profileRoot == nil {
		return nil, errors.New("filesystem returned a nil diagnostics root")
	}
	program.recorder, err = diagnostics.New(ctx, diagnostics.Config{
		ProductVersion: config.ProductVersion,
		ContentDigest:  manifestDigest,
		Diagnostic:     config.Diagnostics,
		Sensitive:      config.Sensitive,
	}, monkit.Default, program.profileRoot)
	if err != nil {
		return nil, fmt.Errorf("open diagnostics: %w", err)
	}
	program.session, err = session.NewWithLevels(ctx, owner, definitions, program.replay.progressStore(program.store), texts)
	if err != nil {
		return nil, err
	}
	return program, nil
}

// Run supervises the persistence worker while frames run on the owning thread.
// Requested cancellation is a clean shutdown unless other failures occur.
func (program *Program) Run(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = ctx.Err(); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	if program.ownerThread != 0 && nativeThreadID() != program.ownerThread {
		return assets.ErrThread
	}
	program.mu.Lock()
	if program.runStarted || program.closing || program.store == nil {
		program.mu.Unlock()
		return session.ErrStoreClosed
	}
	program.runStarted = true
	loopCtx, cancelLoop := context.WithCancel(ctx)
	program.runCancel = cancelLoop
	program.runDone = make(chan struct{})
	runDone := program.runDone
	program.startWriter(ctx)
	stop, done := program.writerStop, program.writerDone
	program.mu.Unlock()
	defer close(runDone)
	defer cancelLoop()

	var loopErr error
	if program.renderer == nil {
		loopErr = program.loadSettings(loopCtx, done)
	} else {
		loopErr = program.beginSettings(loopCtx)
	}
	if loopErr == nil && program.window != nil {
		loopErr = program.window.Apply(loopCtx, program.values.Display)
	}
	if loopErr == nil && program.renderer != nil {
		loopErr = program.sampler.SetBindings(loopCtx, program.values)
		if loopErr == nil {
			values := program.values
			values.Display = program.preferredDisplay
			program.ui.SetWindowedRecovery(program.windowed)
			loopErr = program.ui.SetSettings(loopCtx, values)
		}
		if loopErr == nil {
			loopErr = program.runFrames(loopCtx)
		}
	} else if loopErr == nil {
		loopErr = ErrRuntimeUnavailable
	}
	return program.finishRun(ctx, loopErr, stop, done)
}

// runFrames stays on the thread that constructed the native resources. The
// session owns pause, saving and close confirmation; no proposed progress is
// published by this adapter.
func (program *Program) runFrames(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	font, err := program.cache.Font(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		return err
	}
	status, err := program.cache.Status(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		return err
	}
	return program.replay.run(ctx, &raylibFrames{program: program, font: font, fontStatus: status})
}

func (program *Program) runFramesWith(ctx context.Context, native frameDevice) (err error) {
	defer mon.Task()(&ctx)(&err)

	var view session.FrameView
	var haveView, drewFrame bool
	var viewport input.Viewport
	group, audioGroup := "shared", "shared"
	last := time.Now()
	targetFPS := int32(60)
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		started := time.Now()
		elapsed := started.Sub(last)
		last = started
		screen, screenErr := native.Screen(ctx)
		if screenErr != nil {
			return screenErr
		}
		closeRequest := screen.close
		width, height := screen.width, screen.height
		if width <= 0 || height <= 0 {
			return session.GraphicsUnavailable
		}
		// Rebuild the letterbox for the current window, but aim through the
		// last painted world, including its logical shake displacement.
		geometry := (render.Camera{}).Viewport(width, height)
		geometry.Target = viewport.Target
		if viewport.Zoom > 0 {
			geometry.Offset, geometry.Zoom, geometry.Rotation = viewport.Offset, viewport.Zoom, viewport.Rotation
		}
		var origin input.Point
		facing := 1
		if haveView {
			for _, entity := range view.Data(ctx).Entities {
				if entity.ID == "player" {
					origin, facing = input.Point{X: entity.X, Y: entity.Y + entity.Height/2}, entity.Facing
					break
				}
			}
		}
		command, sampleErr := native.Sample(ctx, input.Frame{Elapsed: elapsed, View: geometry, ThrowOrigin: origin, Facing: facing, CloseRequested: closeRequest})
		if sampleErr != nil {
			return sampleErr
		}
		if haveView {
			pointer, valid := program.sampler.Pointer()
			if !valid {
				pointer = input.Point{X: -1, Y: -1}
			}
			navigated, navErr := program.ui.Navigate(ctx, view, command, pointer, native.Measure)
			if navErr == nil {
				command = navigated
			} else if !program.reportLayoutError(ctx, view.Data(ctx).State, "navigation", navErr) {
				return navErr
			}
		}
		if closeRequest && !program.recovering() && (!haveView || view.Data(ctx).State == session.StateTitle) {
			frame := command.Data(ctx)
			frame.Selections = []session.MenuSelection{{Action: "exit_game"}}
			command, err = session.NewFrameCommand(ctx, frame)
			if err != nil {
				return err
			}
		}
		command, err = program.replay.command(ctx, program, view, command)
		if err != nil {
			return err
		}
		view, err = program.handleFrame(ctx, command)
		if err != nil {
			return err
		}
		haveView = true
		data := view.Data(ctx)
		if program.desktopExit || (data.ExitRequested && !program.settingsFromMenu && program.settingsDraft == nil) {
			return nil
		}
		nextGroup, groupErr := program.levelLoadGroup(ctx, data.World.Location)
		if groupErr != nil {
			return groupErr
		}
		if nextGroup != group {
			if err = native.LoadLevel(ctx, data.World.Location); err != nil {
				return err
			}
			group = nextGroup
		}
		if nextGroup != audioGroup && program.mixer != nil && !program.audioFailed {
			if err = program.audioResult(ctx, program.mixer.LoadGroup(ctx, nextGroup)); err != nil {
				return err
			}
			if !program.audioFailed {
				audioGroup = nextGroup
			}
		}
		focused := screen.focused && !screen.hidden
		var cues []session.SemanticEvent
		if program.sound != nil {
			var captions []session.TextView
			cues, captions, err = program.sound.Advance(ctx, view, elapsed, focused && !program.recovering())
			if err != nil {
				return err
			}
			if err = program.ui.SetSoundCaptions(ctx, captions); err != nil {
				return err
			}
		}
		if err = program.updateAudio(ctx, view, audio.Frame{Elapsed: elapsed, Focused: focused, Dialogue: data.State == session.StateScene, Settings: program.values.Audio, Cues: cues}); err != nil {
			return err
		}
		fps := int32(60)
		if screen.hidden {
			fps = 15
		}
		if fps != targetFPS {
			native.SetFPS(fps)
			targetFPS = fps
		}
		viewport, err = native.Draw(ctx, view, width, height, elapsed, program.values.Accessibility)
		if err != nil {
			if program.replay.active() || !program.reportLayoutError(ctx, data.State, "drawing", err) {
				return err
			}
		} else if !drewFrame {
			drewFrame = true
			if program.log != nil {
				program.log.InfoContext(ctx, "first frame presented", "event", "desktop_first_frame")
			}
		}
		if program.recorder != nil {
			if err = program.recorder.Observe(ctx, diagnostics.FrameDuration, diagnostics.Dimensions{State: string(data.State)}, time.Since(started)); err != nil {
				return err
			}
		}
	}
}

func (program *Program) reportLayoutError(ctx context.Context, state session.AppState, phase string, cause error) bool {
	defer mon.Task()(&ctx)(nil)
	if !errors.Is(cause, render.ErrScreenLayout) {
		return false
	}
	if program.log != nil {
		program.log.ErrorContext(ctx, "screen layout failed", "state", state, "phase", phase, "error", cause)
	}
	return true
}

// ShutdownStarted is closed before the program waits for owned work to drain.
// The process owner uses it to start its independent total shutdown budget.
func (program *Program) ShutdownStarted() <-chan struct{} {
	program.mu.Lock()
	defer program.mu.Unlock()
	if program.shutdown == nil {
		program.shutdown = make(chan struct{})
	}
	return program.shutdown
}

func (program *Program) beginShutdown(ctx context.Context) {
	defer mon.Task()(&ctx)(nil)
	program.mu.Lock()
	if program.shutdown == nil {
		program.shutdown = make(chan struct{})
	}
	started := program.shutdown
	program.mu.Unlock()
	program.shutdownOnce.Do(func() { close(started) })
}

func (program *Program) finishRun(ctx context.Context, loopErr error, stop context.CancelFunc, done <-chan struct{}) (err error) {
	defer mon.Task()(&ctx)(&err)

	// Check before notifying the watchdog: it also cancels the run context
	// when the loop fails on its own. Writer failures are handled separately.
	if errors.Is(ctx.Err(), context.Canceled) && cancellationOnly(ctx, loopErr) {
		loopErr = nil
	}
	program.beginShutdown(ctx)
	stop()
	<-done
	program.mu.Lock()
	writerErr := program.writerErr
	program.mu.Unlock()
	return errs.Combine(loopErr, writerErr)
}

// loadSettings uses the same serialized worker as campaign writes. A recovery
// window override is session-only and is never written into player settings.
func (program *Program) loadSettings(ctx context.Context, done <-chan struct{}) (err error) {
	defer mon.Task()(&ctx)(&err)
	input := session.SettingsInput{ID: "startup-settings", Kind: session.LoadSettings}
	if program.reset {
		input.Kind = session.SaveSettings
		input.Values = settings.Defaults(ctx)
	}
	request, err := session.NewSettingsRequest(ctx, input)
	if err != nil {
		return err
	}
	store := program.store.Settings()
	if err = store.Submit(ctx, request); err != nil {
		return err
	}
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	for {
		result, pollErr := store.Poll(ctx, input.ID)
		if pollErr != nil {
			return pollErr
		}
		data := result.Data(ctx)
		if data.Status != session.StoragePending {
			if data.Status != session.StorageSucceeded {
				if data.Code == "" {
					return session.Internal
				}
				return data.Code
			}
			program.values = data.Values
			program.preferredDisplay = data.Values.Display
			if program.windowed {
				program.values.Display = recoveryDisplay(program.values.Display.VSync)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			program.mu.Lock()
			writerErr := program.writerErr
			program.mu.Unlock()
			if writerErr == nil {
				return ErrWorkerExited
			}
			return writerErr
		case <-ticker.C:
		}
	}
}

// startWriter requires mu. The owned context retains tracing values while
// ordinary cancellation is handled by the lifecycle owner after gameplay stops.
func (program *Program) startWriter(ctx context.Context) {
	defer mon.Task()(&ctx)(nil)
	writerCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	program.writerStop = stop
	program.writerDone = make(chan struct{})
	go program.runWriter(writerCtx, program.writerDone)
}

func (program *Program) runWriter(ctx context.Context, done chan struct{}) {
	err := program.store.Run(ctx)
	if ctx.Err() == nil {
		err = fmt.Errorf("persistence worker: %w", errors.Join(ErrWorkerExited, err))
	}
	program.mu.Lock()
	program.writerErr = err
	cancelLoop := program.runCancel
	program.mu.Unlock()
	if errors.Is(err, ErrWorkerExited) {
		program.beginShutdown(ctx)
		if cancelLoop != nil {
			cancelLoop()
		}
	}
	close(done)
}

// Close drains any accepted store work before closing the remaining resources.
// It returns the same result on repeated calls and is safe before Run.
func (program *Program) Close() error {
	return program.close(context.Background())
}

func (program *Program) close(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	program.mu.Lock()
	closed, closeErr := program.closed, program.closeErr
	program.mu.Unlock()
	if closed {
		return closeErr
	}
	if program.ownerThread != 0 && nativeThreadID() != program.ownerThread {
		program.beginShutdown(ctx)
		program.mu.Lock()
		cancel := program.runCancel
		program.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		return assets.ErrThread
	}
	program.beginShutdown(ctx)
	program.closeOnce.Do(func() {
		var failures []error
		program.mu.Lock()
		program.closing = true
		if program.store != nil && program.writerDone == nil {
			program.startWriter(ctx)
		}
		stop, done := program.writerStop, program.writerDone
		cancelLoop, runDone := program.runCancel, program.runDone
		program.mu.Unlock()
		if cancelLoop != nil {
			cancelLoop()
		}
		// Run owns the session and stops the writer after its last frame.
		// Waiting for it first prevents a concurrent Close from stopping the
		// queue while that frame is still submitting accepted work.
		if runDone != nil {
			<-runDone
		}
		if done != nil {
			stop()
			// Store.Close alone may return at its drain deadline while the
			// worker still holds dependencies. Join before releasing them;
			// the process watchdog bounds a non-cooperative worker.
			<-done
			program.mu.Lock()
			failures = append(failures, program.writerErr)
			program.mu.Unlock()
		}
		if program.mixer != nil {
			failures = append(failures, program.mixer.Close(ctx))
		}
		if program.renderer != nil {
			failures = append(failures, program.renderer.Close(ctx))
		}
		if program.cache != nil {
			failures = append(failures, program.cache.Close(ctx))
		}
		if program.sampler != nil {
			failures = append(failures, program.sampler.Close(ctx))
		}
		if program.window != nil {
			failures = append(failures, program.window.Close(ctx))
		}
		// The joined writer has drained, but the exclusive profile remains
		// owned until every native handle has been released.
		if program.store != nil {
			failures = append(failures, program.store.Close())
		}
		if program.recorder != nil {
			failures = append(failures, program.recorder.Close())
		}
		if program.profileLock != nil {
			failures = append(failures, program.profileLock.Close())
		}
		closeRoot := program.closeRoot
		if closeRoot == nil {
			closeRoot = func(root *os.Root) error { return root.Close() }
		}
		if program.profileRoot != nil {
			failures = append(failures, closeRoot(program.profileRoot))
		}
		if program.contentRoot != nil {
			failures = append(failures, closeRoot(program.contentRoot))
		}
		program.mu.Lock()
		program.closeErr = errs.Combine(failures...)
		program.closed = true
		program.mu.Unlock()
	})
	program.mu.Lock()
	defer program.mu.Unlock()
	return program.closeErr
}

// cancellationOnly must not classify a joined cancellation and operational
// failure as a clean shutdown just because errors.Is can find cancellation.
func cancellationOnly(ctx context.Context, cause error) bool {
	defer mon.Task()(&ctx)(nil)

	for cause != nil {
		if group, ok := cause.(interface{ Unwrap() []error }); ok {
			children := group.Unwrap()
			for _, child := range children {
				if !cancellationOnly(ctx, child) {
					return false
				}
			}
			return len(children) > 0
		}
		child := errors.Unwrap(cause)
		if child == nil {
			return errors.Is(cause, context.Canceled)
		}
		cause = child
	}
	return false
}
