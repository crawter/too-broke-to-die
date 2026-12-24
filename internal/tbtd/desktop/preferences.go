// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// beginSettings submits startup preferences without blocking the native loop.
func (program *Program) beginSettings(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	program.values = settings.Defaults(ctx)
	program.savedDisplay = program.values.Display
	// Until preferences are acknowledged, recovery stays in the known-safe
	// startup window. This display is never submitted as a settings default.
	program.values.Display = settings.Display{Mode: settings.Windowed, Width: 1280, Height: 720, VSync: program.values.Display.VSync}
	program.settingsWork = &session.SettingsInput{Kind: session.LoadSettings}
	if program.reset {
		program.settingsWork.Kind = session.SaveSettings
		program.settingsWork.Values = settings.Defaults(ctx)
	}
	return program.submitSettings(ctx)
}

// updateSettings publishes preferences only after acknowledgment. The exact
// failed load or save stays owned here until an explicit retry or shutdown.
func (program *Program) updateSettings(ctx context.Context, view session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	if program.settingsWork == nil {
		if draft, ok := program.ui.TakeSettingsDraft(ctx); ok {
			if program.windowed {
				draft.Display = program.savedDisplay
			}
			program.settingsDraft = &draft
			program.settingsFromMenu = true
		}
	}
	if program.settingsPending != "" {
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
		if data.ID != program.settingsPending {
			program.settingsPending = ""
			program.settingsFailure = session.StorageConflict
			return nil
		}
		if data.Status == session.StoragePending {
			return nil
		}
		program.settingsPending = ""
		if data.Status != session.StorageSucceeded {
			program.settingsFailure = data.Code
			if program.settingsFailure == "" {
				program.settingsFailure = session.Internal
			}
			return nil
		}
		if err = program.applySettings(ctx, result); err != nil {
			return err
		}
		program.settingsWork, program.settingsFailure = nil, ""
		program.settingsFromMenu = false
	}
	// A title lookup reads the active profile but does not mutate campaign
	// progress. It must not block a settings save on the serialized writer.
	campaignPending := view.Save == session.SavePending && view.State != session.StateTitle
	if program.settingsWork != nil || program.settingsDraft == nil || campaignPending {
		return nil
	}
	program.settingsWork = &session.SettingsInput{Kind: session.SaveSettings, Values: program.settingsDraft.Clone(ctx)}
	program.settingsDraft = nil
	return program.submitSettings(ctx)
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

func (program *Program) applySettings(ctx context.Context, result session.SettingsResult) (err error) {
	defer mon.Task()(&ctx)(&err)

	data := result.Data(ctx)
	if err = data.Values.Validate(ctx); err != nil {
		return err
	}
	values := data.Values.Clone(ctx)
	program.savedDisplay = values.Display
	if program.windowed {
		values.Display = settings.Display{Mode: settings.Windowed, Width: 1280, Height: 720, VSync: values.Display.VSync}
	}
	if values.Display != program.values.Display {
		if err = program.window.Apply(ctx, values.Display); err != nil {
			return err
		}
	}
	if err = program.sampler.SetBindings(ctx, values); err != nil {
		return err
	}
	if err = program.ui.SetSettings(ctx, values); err != nil {
		return err
	}
	if err = program.ui.NotifySettingsResult(ctx, result); err != nil {
		return err
	}
	program.values = values
	return nil
}
