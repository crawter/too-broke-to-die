// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// beginSettings submits startup preferences without blocking the native loop.
func (program *Program) beginSettings(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	program.values = settings.Defaults(ctx)
	program.preferredDisplay = program.values.Display
	// Until preferences are acknowledged, use the safe startup window.
	program.values.Display = recoveryDisplay(program.values.Display.VSync)
	program.settingsWork = &session.SettingsInput{Kind: session.LoadSettings}
	if program.reset {
		program.settingsWork.Kind = session.SaveSettings
		program.settingsWork.Values = settings.Defaults(ctx)
	}
	return program.submitSettings(ctx)
}

// updateSettings applies live edits first, then serializes full settings saves.
// The queued snapshot coalesces edits made while a write is in flight.
func (program *Program) updateSettings(ctx context.Context, view session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	if draft, ok := program.ui.TakeLiveSettings(ctx); ok {
		values := program.values
		switch {
		case program.settingsDraft != nil:
			values = *program.settingsDraft
		case program.settingsFromMenu && program.settingsWork != nil:
			values = program.settingsWork.Values
		}
		values.Display, values.Bindings = draft.Display, draft.Bindings
		live := program.values
		live.Display, live.Bindings = draft.Display, draft.Bindings
		if err = program.applyLiveSettings(ctx, live); err != nil {
			return err
		}
		if program.settingsDraft == nil {
			program.draftLive = true
		}
		program.settingsDraft = &values
	}
	if draft, ok := program.ui.TakeSettingsDraft(ctx); ok {
		draft.Display, draft.Bindings = program.preferredDisplay, program.values.Bindings
		program.settingsDraft, program.draftLive = &draft, false
	}
	if program.settingsPending != "" {
		if err = program.pollSettings(ctx); err != nil {
			return err
		}
	}
	// Title lookup does not mutate campaign progress and need not delay a save.
	campaignPending := view.Save == session.SavePending && view.State != session.StateTitle
	if program.settingsWork != nil || program.settingsDraft == nil || campaignPending {
		return nil
	}
	program.queueSettings()
	return program.submitSettings(ctx)
}

func (program *Program) queueSettings() {
	program.settingsWork = &session.SettingsInput{Kind: session.SaveSettings, Values: *program.settingsDraft}
	program.settingsFromMenu, program.settingsLiveSave = true, program.draftLive
	program.settingsDraft, program.draftLive = nil, false
}

func (program *Program) pollSettings(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	result, pollErr := program.preferences.Poll(ctx, program.settingsPending)
	if pollErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		program.settingsPending = ""
		program.settingsFailure = PresentError(pollErr).Code
		return nil
	}
	data := result.Data(ctx)
	if data.ID == program.settingsPending && data.Status == session.StoragePending {
		return nil
	}
	id := program.settingsPending
	program.settingsPending = ""
	switch {
	case data.ID != id:
		program.settingsFailure = session.StorageConflict
	case data.Status != session.StorageSucceeded:
		program.settingsFailure = data.Code
		if program.settingsFailure == "" {
			program.settingsFailure = session.Internal
		}
	case data.Values.Validate(ctx) != nil:
		program.settingsFailure = session.StorageConflict
	default:
		if err = program.acknowledgeSettings(ctx, result); err != nil {
			return err
		}
		program.settingsWork, program.settingsFailure = nil, ""
		program.settingsFromMenu, program.settingsLiveSave, program.settingsRetrying = false, false, false
	}
	return nil
}

func (program *Program) submitSettings(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if program.settingsWork == nil || program.preferences == nil || program.settingsSequence == ^uint64(0) {
		return session.Internal
	}
	program.settingsSequence++
	input := *program.settingsWork
	input.ID = session.RequestID(fmt.Sprintf("desktop-settings-%d", program.settingsSequence))
	request, err := session.NewSettingsRequest(ctx, input)
	if err != nil {
		return err
	}
	if err = program.preferences.Submit(ctx, request); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		program.settingsFailure = PresentError(err).Code
		return nil
	}
	program.settingsFailure = ""
	program.settingsPending = input.ID
	return nil
}

func (program *Program) acknowledgeSettings(ctx context.Context, result session.SettingsResult) (err error) {
	defer mon.Task()(&ctx)(&err)

	values := result.Data(ctx).Values
	if program.settingsFromMenu {
		// Only startup may install display and bindings from storage. A save
		// acknowledgment can be older than the current window and sampler.
		program.values.Audio, program.values.Interface, program.values.Accessibility = values.Audio, values.Interface, values.Accessibility
		program.ui.ConfirmSettings(program.values)
	} else {
		if err = program.applyLiveSettings(ctx, values); err != nil {
			return err
		}
		if err = program.ui.SetSettings(ctx, values); err != nil {
			return err
		}
	}
	return program.ui.NotifySettingsResult(ctx, result)
}

func (program *Program) applyLiveSettings(ctx context.Context, values settings.Values) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = values.Validate(ctx); err != nil {
		return err
	}
	requested := values.Display
	if program.windowed {
		values.Display = recoveryDisplay(values.Display.VSync)
	}
	if values.Display != program.values.Display {
		if err = program.window.Apply(ctx, values.Display); err != nil {
			return err
		}
	}
	if !slices.Equal(values.Bindings, program.values.Bindings) {
		if err = program.sampler.SetBindings(ctx, values); err != nil {
			return err
		}
	}
	program.preferredDisplay = requested
	program.values = values.Clone(ctx)
	return nil
}

func recoveryDisplay(vsync bool) settings.Display {
	const width, height = 1280, 720
	return settings.Display{Mode: settings.Windowed, Width: width, Height: height, VSync: vsync}
}
