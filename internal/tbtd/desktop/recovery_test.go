// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var (
	_ audioOutput           = (*recoverableAudio)(nil)
	_ session.SettingsStore = (*recoverableSettings)(nil)
	_ session.ProgressStore = (*faultedProgress)(nil)
)

type recoverableAudio struct {
	failure error
	retry   error
	retries int
	silent  bool
	closed  int
	onClose func(context.Context) error
}

func (device *recoverableAudio) LoadGroup(context.Context, string) error {
	if device.silent {
		return nil
	}
	return device.failure
}

func (device *recoverableAudio) Update(context.Context, session.FrameView, audio.Frame) error {
	if device.silent {
		return nil
	}
	return device.failure
}

func (device *recoverableAudio) Retry(context.Context) error {
	device.retries++
	if device.retry == nil {
		device.failure = nil
	}
	return device.retry
}

func (device *recoverableAudio) ContinueSilent(context.Context) error {
	device.silent = true
	return nil
}

func (device *recoverableAudio) Close(ctx context.Context) error {
	device.closed++
	if device.onClose != nil {
		return device.onClose(ctx)
	}
	return nil
}

type recoverableSettings struct {
	requests []session.SettingsInput
	submit   error
	poll     error
	status   session.StorageStatus
	code     session.ErrorCode
	values   settings.Values
	resultID session.RequestID
}

func (store *recoverableSettings) Submit(ctx context.Context, request session.SettingsRequest) error {
	store.requests = append(store.requests, request.Data(ctx))
	return store.submit
}

func (store *recoverableSettings) Poll(ctx context.Context, id session.RequestID) (session.SettingsResult, error) {
	if store.resultID != "" {
		id = store.resultID
	}
	return session.NewSettingsResult(ctx, session.SettingsResultData{ID: id, Status: store.status, Code: store.code, Values: store.values}), store.poll
}

func recoveryProgram(t *testing.T) *Program {
	t.Helper()
	config := testConfig(t)
	first := composedProgram(t, config)
	drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})
	program := composedProgram(t, config)
	program.values = settings.Defaults(t.Context())
	program.preferredDisplay = program.values.Display
	var err error
	program.sampler, err = input.New(t.Context(), program.values, func() uint64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	program.ui, err = render.NewLevelInterface(t.Context(), program.texts, program.definitions, program.sampler, program.values)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func nativeCommand(t *testing.T, program *Program, frame session.FrameInput) session.FrameView {
	t.Helper()
	command, err := session.NewFrameCommand(t.Context(), frame)
	if err != nil {
		t.Fatal(err)
	}
	view, err := program.handleFrame(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func recoveryScreen(t *testing.T, program *Program, view session.FrameView) render.Screen {
	t.Helper()
	screen, err := program.ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	return screen
}

func TestAudioFailureRetainsMixerAndOffersBothChoices(t *testing.T) {
	for _, test := range []struct {
		name    string
		startup error
		choice  session.MenuAction
		silent  bool
		retries int
	}{
		{name: "startup retry", startup: session.AudioUnavailable, choice: render.RetryAudio, retries: 1},
		{name: "startup silent", startup: session.AudioUnavailable, choice: render.ContinueSilent, silent: true},
		{name: "device loss retry", choice: render.RetryAudio, retries: 1},
		{name: "device loss silent", choice: render.ContinueSilent, silent: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := recoveryProgram(t)
			device := &recoverableAudio{failure: session.AudioUnavailable}

			err := program.openAudio(t.Context(), func(context.Context) (audioOutput, error) { return device, test.startup })
			if err != nil {
				t.Fatal(err)
			}
			if test.startup == nil {
				if err = program.updateAudio(t.Context(), session.FrameView{}, audio.Frame{}); err != nil {
					t.Fatal(err)
				}
			}

			view := nativeCommand(t, program, session.FrameInput{})
			screen := recoveryScreen(t, program, view)
			if program.mixer != device || !program.audioFailed || device.closed != 0 || !strings.Contains(strings.Join(screen.Lines, " "), "Audio is unavailable") {
				t.Fatalf("device failure was not retained and presented: %+v", screen)
			}
			for _, choice := range []session.MenuAction{render.RetryAudio, render.ContinueSilent} {
				if !slices.ContainsFunc(screen.Items, func(item render.Item) bool { return item.Action == choice }) {
					t.Fatalf("missing explicit recovery choice: %s", choice)
				}
			}
			nativeCommand(t, program, session.FrameInput{Selections: []session.MenuSelection{{Action: test.choice}}})
			if err = program.updateAudio(t.Context(), view, audio.Frame{}); err != nil {
				t.Fatal(err)
			}
			if program.audioFailed || device.silent != test.silent || device.retries != test.retries {
				t.Fatalf("choice was not applied: %+v", device)
			}
			if err = program.Close(); err != nil {
				t.Fatal(err)
			}
			if err = program.Close(); err != nil || device.closed != 1 {
				t.Fatalf("retained mixer cleanup: %v, closes %d", err, device.closed)
			}
		})
	}
}

func TestAudioRetryFailureRemainsRecoverable(t *testing.T) {
	program := recoveryProgram(t)
	device := &recoverableAudio{failure: session.AudioUnavailable, retry: session.AudioUnavailable}
	if err := program.openAudio(t.Context(), func(context.Context) (audioOutput, error) { return device, session.AudioUnavailable }); err != nil {
		t.Fatal(err)
	}

	view := nativeCommand(t, program, session.FrameInput{Selections: []session.MenuSelection{{Action: render.RetryAudio}}})

	if !program.audioFailed || device.closed != 0 || len(recoveryScreen(t, program, view).Items) != 3 {
		t.Fatal("failed retry destroyed the recovery path")
	}
	nativeCommand(t, program, session.FrameInput{Selections: []session.MenuSelection{{Action: render.ContinueSilent}}})
	if program.audioFailed || !device.silent {
		t.Fatal("silent continuation unavailable after failed retry")
	}
}

func TestAudioContentFailureDoesNotPermitSilentFallback(t *testing.T) {
	program := recoveryProgram(t)
	failure := session.ContentInvalid

	err := program.openAudio(t.Context(), func(context.Context) (audioOutput, error) { return nil, failure })

	if !errors.Is(err, failure) || program.recovering() {
		t.Fatalf("content failure became device recovery: %v", err)
	}
}

func TestAudioAcquisitionFailurePreservesOwnedCleanup(t *testing.T) {
	program := recoveryProgram(t)
	device := &recoverableAudio{}

	err := program.openAudio(t.Context(), func(context.Context) (audioOutput, error) { return device, session.ContentInvalid })

	if !errors.Is(err, session.ContentInvalid) || program.audioFailed || program.mixer != device {
		t.Fatalf("partial audio acquisition lost its owner or became silent recovery: %v", err)
	}
	if err = program.Close(); err != nil {
		t.Fatal(err)
	}
	if device.closed != 1 {
		t.Fatal("partially acquired audio output was not closed")
	}
}

func TestSettingsFailureRetainsOperationUntilExplicitRetry(t *testing.T) {
	for _, test := range []struct {
		name   string
		submit error
		poll   error
		status session.StorageStatus
	}{
		{name: "submission failure", submit: session.StorageDenied, status: session.StoragePending},
		{name: "poll failure", poll: session.StorageDenied, status: session.StoragePending},
		{name: "failed acknowledgment", status: session.StorageFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := recoveryProgram(t)
			draft := program.values.Clone(t.Context())
			draft.Audio.Master = 30
			store := &recoverableSettings{submit: test.submit, poll: test.poll, status: test.status, code: session.StorageFull, values: draft}
			program.preferences, program.settingsDraft = store, &draft

			nativeCommand(t, program, session.FrameInput{})
			view := nativeCommand(t, program, session.FrameInput{Elapsed: time.Second})

			screen := recoveryScreen(t, program, view)
			if program.settingsWork == nil || program.settingsWork.Values.Audio.Master != 30 || program.values.Audio.Master != 80 || program.settingsFailure == "" || len(store.requests) != 1 {
				t.Fatal("failed preference operation was lost, applied, or automatically retried")
			}
			if !slices.ContainsFunc(screen.Items, func(item render.Item) bool { return item.Action == render.RetrySettings }) || !strings.Contains(strings.Join(screen.Lines, " "), "save") {
				t.Fatalf("settings storage error lacks recovery: %+v", screen)
			}
			store.submit, store.poll, store.status = nil, nil, session.StoragePending
			view = nativeCommand(t, program, session.FrameInput{Selections: []session.MenuSelection{{Action: render.RetrySettings}}})
			if len(store.requests) != 2 || store.requests[0].ID == store.requests[1].ID || store.requests[1].Values.Audio.Master != 30 || !program.recovering() {
				t.Fatal("retry did not retain the exact settings payload with a fresh request identity")
			}
			if len(recoveryScreen(t, program, view).Items) != 1 {
				t.Fatal("pending retry can be submitted twice")
			}
			store.status = session.StorageSucceeded
			nativeCommand(t, program, session.FrameInput{})
			if program.recovering() || program.values.Audio.Master != 30 || program.settingsPending != "" {
				t.Fatal("acknowledged preferences were not published")
			}
		})
	}
}

func TestLiveSettingsSaveFailureAndOlderAcknowledgment(t *testing.T) {
	for _, test := range []struct {
		name   string
		submit error
		ack    session.StorageStatus
		newer  bool
	}{
		{name: "submission failure", submit: session.StorageDenied},
		{name: "failed acknowledgment with newer edit", ack: session.StorageFailed, newer: true},
		{name: "successful older acknowledgment", ack: session.StorageSucceeded, newer: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := recoveryProgram(t)
			window := &recordingWindow{}
			store := &recoverableSettings{submit: test.submit, status: session.StoragePending}
			program.window, program.preferences = window, store
			view := nativeCommand(t, program, session.FrameInput{})
			activateSettingsRow(t, program, view, "ui_adult_continue", "")
			activateSettingsRow(t, program, view, "ui_settings", "0")
			activateSettingsRow(t, program, view, "ui_settings_tab", "0")
			activateSettingsRow(t, program, view, "ui_setting", "TXT-SET-VSYNC")

			view = nativeCommand(t, program, session.FrameInput{})

			want := settings.Display{Mode: settings.Borderless, Width: 1920, Height: 1080, VSync: false}
			if len(store.requests) != 1 || !slices.Equal(window.applied, []settings.Display{want}) || store.requests[0].Values.Display != want {
				t.Fatal("submission waited to update the window or saved the wrong values")
			}
			if test.newer {
				if screen := recoveryScreen(t, program, view); screen.Saving != "Saving…" {
					t.Fatalf("missing pending notice: %+v", screen)
				}
				activateSettingsRow(t, program, view, "ui_back", "")
				activateSettingsRow(t, program, view, "ui_settings_tab", "4")
				activateSettingsRow(t, program, view, "ui_binding", "Interact / retrieve / replace (Keyboard): E")
				captureSettingsKey(t, program, view, "G")
				nativeCommand(t, program, session.FrameInput{})
				if !sampleInteract(t, program.sampler, "G") || len(store.requests) != 1 {
					t.Fatal("newer binding did not take effect while the earlier save was pending")
				}
				store.status, store.code, store.values = test.ack, session.StorageFull, store.requests[0].Values
				view = nativeCommand(t, program, session.FrameInput{})
			}
			if test.submit != nil || test.ack == session.StorageFailed {
				screen := recoveryScreen(t, program, view)
				if len(store.requests) != 1 || screen.Saving != "" || !slices.ContainsFunc(screen.Items, func(item render.Item) bool { return item.Action == render.RetrySettings }) || !strings.Contains(strings.Join(screen.Lines, " "), "Settings could not be saved") {
					t.Fatalf("failure was not reported as retryable: %+v", screen)
				}
				store.submit, store.status = nil, session.StoragePending
				view = nativeCommand(t, program, session.FrameInput{Selections: []session.MenuSelection{{Action: render.RetrySettings}}})
				if !program.recovering() || len(recoveryScreen(t, program, view).Items) != 1 {
					t.Fatal("retry was presented as durable before acknowledgment")
				}
			}
			if len(store.requests) != 2 || store.requests[1].ID == store.requests[0].ID || store.requests[1].Values.Display != want || len(window.applied) != 1 {
				t.Fatal("retry or older acknowledgment regressed the live display or lost the queued save")
			}
			if test.newer {
				binding := settings.Binding{Context: settings.Gameplay, Action: settings.Interact, Device: settings.Keyboard, Control: "G"}
				if !slices.Contains(store.requests[1].Values.Bindings, binding) || !sampleInteract(t, program.sampler, "G") {
					t.Fatal("retry or older acknowledgment lost the latest binding")
				}
			}
			store.status, store.code, store.values = session.StorageSucceeded, "", store.requests[1].Values
			view = nativeCommand(t, program, session.FrameInput{})
			if program.recovering() || program.settingsPending != "" || recoveryScreen(t, program, view).Saving != "" || program.values.Display != want {
				t.Fatal("latest preferences were not acknowledged without altering the live display")
			}
		})
	}
}

func TestSettingsAcknowledgmentMustBeValidAndMatchPendingRequest(t *testing.T) {
	for _, test := range []struct {
		name     string
		resultID session.RequestID
		master   int
	}{
		{name: "mismatched request", resultID: "another-request", master: 30},
		{name: "invalid values", master: -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := recoveryProgram(t)
			draft := program.values.Clone(t.Context())
			draft.Audio.Master = 30
			acknowledged := draft.Clone(t.Context())
			acknowledged.Audio.Master = test.master
			program.settingsDraft = &draft
			program.preferences = &recoverableSettings{status: session.StorageSucceeded, values: acknowledged, resultID: test.resultID}
			nativeCommand(t, program, session.FrameInput{})

			view := nativeCommand(t, program, session.FrameInput{})

			if program.values.Audio.Master != 80 || program.settingsWork == nil || program.settingsFailure != session.StorageConflict || len(recoveryScreen(t, program, view).Items) != 2 {
				t.Fatal("invalid acknowledgment applied preferences or destroyed retry")
			}
		})
	}
}

func TestAudioRecoveryRespectsNativeFocusAndRequiresResume(t *testing.T) {
	for _, test := range []struct {
		name    string
		focus   session.FocusChange
		blocked bool
		state   session.AppState
	}{
		{name: "focused", focus: session.FocusUnchanged, state: session.StateActive},
		{name: "unfocused", focus: session.FocusLost, state: session.StatePause},
		{name: "held control", focus: session.FocusUnchanged, blocked: true, state: session.StatePause},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := testConfig(t)
			first := composedProgram(t, config)
			drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})

			synctest.Test(t, func(t *testing.T) {
				route := newDesktopRoute(t, config)
				route.start()
				route.choose("resume", "")
				route.readScenes()
				before := route.data().World.Tick
				device := &recoverableAudio{failure: session.AudioUnavailable}
				if err := route.program.openAudio(t.Context(), func(context.Context) (audioOutput, error) { return device, session.AudioUnavailable }); err != nil {
					t.Fatal(err)
				}

				paused := route.frame(session.FrameInput{Focus: test.focus, Elapsed: time.Second})

				if paused.State != session.StatePause || paused.World.Tick != before {
					t.Fatal("native recovery allowed gameplay to advance")
				}
				continued := route.frame(session.FrameInput{Selections: []session.MenuSelection{{Action: render.ContinueSilent}}})
				if continued.State != session.StatePause || continued.World.Tick != before {
					t.Fatal("recovery choice auto-resumed gameplay")
				}
				resumed := route.frame(session.FrameInput{ResumeBlocked: test.blocked, Selections: []session.MenuSelection{{Action: "resume"}}})
				if resumed.State != test.state {
					t.Fatalf("native focus was not respected: %s", resumed.State)
				}
				if test.focus == session.FocusLost {
					route.frame(session.FrameInput{Focus: session.FocusGained})
					route.choose("resume", "")
				}
				if test.blocked {
					route.frame(session.FrameInput{})
					route.choose("resume", "")
				}
				route.step(0)
				if route.data().World.Tick <= before {
					t.Fatal("recovered focus left the simulation permanently frozen")
				}
			})
		})
	}
}

func TestStartupSettingsFailureKeepsFramesAndCloseResponsive(t *testing.T) {
	program := recoveryProgram(t)
	store := &recoverableSettings{submit: session.StorageDenied}
	program.preferences = store

	err := program.beginSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	view := nativeCommand(t, program, session.FrameInput{})

	if program.settingsWork == nil || program.settingsWork.Kind != session.LoadSettings || len(recoveryScreen(t, program, view).Items) != 2 {
		t.Fatal("startup load was not preserved for recovery")
	}
	nativeCommand(t, program, session.FrameInput{CloseRequested: true})
	if !program.desktopExit {
		t.Fatal("window close was swallowed by settings recovery")
	}
}

func TestNativeCleanupKeepsProfileLockedAndDrainsBeforeClosingDevices(t *testing.T) {
	config := testConfig(t)
	window := &recordingWindow{}
	program, err := testNew(t.Context(), config, window)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := program.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	root, err := platform.OpenRoot(t.Context(), config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	request, err := session.NewSettingsRequest(t.Context(), session.SettingsInput{ID: "accepted-settings", Kind: session.SaveSettings, Values: settings.Defaults(t.Context())})
	if err != nil {
		t.Fatal(err)
	}
	if err = program.store.Settings().Submit(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	checkLocked := func(ctx context.Context) error {
		lock, lockErr := root.LockProfile(ctx)
		if lockErr == nil {
			return errors.Join(errors.New("profile unlocked before native cleanup"), lock.Close())
		}
		if !errors.Is(lockErr, platform.ErrProfileInUse) {
			return lockErr
		}
		return nil
	}
	device := &recoverableAudio{onClose: func(ctx context.Context) error {
		result, pollErr := program.store.Settings().Poll(ctx, "accepted-settings")
		if pollErr != nil || result.Data(ctx).Status != session.StorageSucceeded {
			return errors.Join(errors.New("accepted settings not drained before audio close"), pollErr)
		}
		return checkLocked(ctx)
	}}
	program.mixer = device
	window.onClose = checkLocked

	err = program.Close()
	if err != nil {
		t.Fatal(err)
	}

	if device.closed != 1 || window.closed != 1 {
		t.Fatal("native resources were not closed exactly once")
	}
	lock, err := root.LockProfile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(config.DataDir, "settings.json")); err != nil {
		t.Fatal(err)
	}
}

type saveFault string

const (
	faultBeforeSave saveFault = "before-save"
	faultLostAck    saveFault = "lost-acknowledgment"
)

// faultedProgress changes only the external storage boundary. Installed bytes
// and resolution still use the real profile writer and its exact-save protocol.
type faultedProgress struct {
	store   *persistence.Store
	fault   saveFault
	failed  bool
	request session.RequestID
}

func (store *faultedProgress) Submit(ctx context.Context, request session.ProgressRequest) error {
	if request.Data().Kind == session.CommitProgress && !store.failed {
		if store.fault == faultBeforeSave {
			store.failed = true
			return session.StorageFull
		}
		store.request = request.Data().ID
	}
	return store.store.Submit(ctx, request)
}

func (store *faultedProgress) Poll(ctx context.Context, id session.RequestID) (session.ProgressResult, error) {
	result, err := store.store.Poll(ctx, id)
	if err != nil {
		return result, err
	}
	data := result.Data(ctx)
	if store.fault == faultLostAck && !store.failed && id == store.request && data.Status == session.StorageSucceeded {
		store.failed = true
		data.Status, data.Code, data.Snapshot = session.StorageFailed, session.StorageFull, campaign.Snapshot{}
		return session.NewProgressResult(ctx, data), nil
	}
	return result, nil
}

func seedFreight(t *testing.T, config Config) {
	t.Helper()
	first := composedProgram(t, config)
	created := drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})
	owner, err := campaign.New(t.Context(), first.definitions)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := owner.Prepare(t.Context(), created.Snapshot, campaign.Transition{CampaignID: string(created.Campaign), Sequence: 1, Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: content.TaskFreightQuay}})
	if err != nil {
		t.Fatal(err)
	}
	second := composedProgram(t, config)
	ack := drainProgress(t, second, session.ProgressInput{ID: "accept", Kind: session.CommitProgress, Campaign: created.Campaign, ExpectedRevision: created.Revision, ExpectedDigest: created.PayloadDigest, Operation: session.OperationID{Event: "freight-accept", Sequence: 1}, Proposal: accepted})
	set, err := first.definitions.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	task := set.Levels[0].Tasks[0]
	attempt, ok := accepted.ActiveAttempt()
	if !ok {
		t.Fatal("Freight attempt not accepted")
	}
	event := campaign.Certification{Deed: task.ID, Attempt: attempt.Number, Evidence: string(task.Evidence), Trigger: string(task.ReceiptText), HoldMilliseconds: 300}
	for _, binding := range task.Bindings {
		if binding.Role == content.RoleTerminal {
			event.Terminal = binding.Object
		} else {
			event.EvidenceObjects = append(event.EvidenceObjects, binding.Object)
		}
	}
	proposal, err := owner.Prepare(t.Context(), accepted, campaign.Transition{CampaignID: string(created.Campaign), Sequence: 2, Certification: &campaign.CertificationCandidate{Completed: true, Event: event}})
	if err != nil {
		t.Fatal(err)
	}
	third := composedProgram(t, config)
	drainProgress(t, third, session.ProgressInput{ID: "certify", Kind: session.CommitProgress, Campaign: created.Campaign, ExpectedRevision: ack.Revision, ExpectedDigest: ack.PayloadDigest, Operation: session.OperationID{Event: "freight-certify", Sequence: 2}, Proposal: proposal})
}

func reachedQuayCheckpoint(t *testing.T, route *desktopRoute) {
	t.Helper()
	route.start()
	route.choose("resume", "")
	route.readScenes()
	route.step(0)
	route.readScenes()
	route.walk(690)
	route.step(1, session.ActionEdge{Action: settings.Jump, Kind: session.Pressed})
	route.until(1, func(session.FrameViewData) bool { return route.playerX() >= 830 })
	route.until(0, func(view session.FrameViewData) bool {
		return view.Player.Grounded && view.Player.Velocity == (session.Point{})
	})
	route.walk(1180)
	route.enter("quay-exit")
	route.readScenes()
	route.tap(settings.Pause)
}

func TestNativeRecoveryRestartsWithoutDuplicatingCommittedProgress(t *testing.T) {
	for _, test := range []struct {
		name    string
		fault   saveFault
		restart bool
	}{
		{name: "rejected save retry", fault: faultBeforeSave},
		{name: "lost acknowledgment retry", fault: faultLostAck},
		{name: "rejected save restart", fault: faultBeforeSave, restart: true},
		{name: "lost acknowledgment restart", fault: faultLostAck, restart: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := testConfig(t)
			seedFreight(t, config)

			synctest.Test(t, func(t *testing.T) {
				route := newDesktopRoute(t, config)
				owner, err := campaign.New(t.Context(), route.program.definitions)
				if err != nil {
					t.Fatal(err)
				}
				store := &faultedProgress{store: route.program.store, fault: test.fault}
				route.program.session, err = session.NewWithLevels(t.Context(), owner, route.program.definitions, store, route.program.texts)
				if err != nil {
					t.Fatal(err)
				}
				reachedQuayCheckpoint(t, route)

				route.frame(session.FrameInput{Selections: []session.MenuSelection{{Action: session.SaveCheckpoint, Target: "quay-out"}}})
				failed := route.acknowledged()

				if failed.State != session.StateError || failed.Progress.Anchor != "quay-work" || len(failed.Progress.Receipts) != 1 {
					t.Fatalf("failed save published a proposal or lost committed Freight: %+v", failed)
				}
				screen := recoveryScreen(t, route.program, route.view)
				if !slices.ContainsFunc(screen.Items, func(item render.Item) bool { return item.Action == "retry_save" }) || !strings.Contains(strings.Join(screen.Lines, " "), "save") {
					t.Fatalf("native storage-error recovery unavailable: %+v", screen)
				}
				if test.restart {
					if err = route.program.Close(); err != nil {
						t.Fatal(err)
					}
					route = newDesktopRoute(t, config)
					if test.fault == faultBeforeSave {
						reachedQuayCheckpoint(t, route)
						route.frame(session.FrameInput{Selections: []session.MenuSelection{{Action: session.SaveCheckpoint, Target: "quay-out"}}})
					} else {
						route.start()
					}
				} else {
					route.choose("retry_save", "")
				}
				for range 8 {
					if route.data().Save == session.SaveConfirmed && route.data().Progress.Anchor == "quay-out" {
						break
					}
					route.acknowledged()
				}
				if route.data().Progress.Anchor != "quay-out" || len(route.data().Progress.Receipts) != 1 || route.data().Save != session.SaveConfirmed {
					t.Fatalf("uncommitted action not retryable or durable progress duplicated: %+v", route.data())
				}
				if err = route.program.Close(); err != nil {
					t.Fatal(err)
				}
				restored := newDesktopRoute(t, config)
				restored.start()
				before := restored.data().Progress
				restored.frame(session.FrameInput{Selections: []session.MenuSelection{{Action: session.SaveCheckpoint, Target: "quay-out"}}})
				if restored.data().Progress.Revision != before.Revision || restored.data().Progress.Anchor != "quay-out" || len(restored.data().Progress.Receipts) != 1 {
					t.Fatal("restored checkpoint or repeated request duplicated saved progress")
				}
			})
		})
	}
}
