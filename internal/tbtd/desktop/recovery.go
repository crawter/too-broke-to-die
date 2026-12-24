// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"errors"
	"slices"

	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/session"
)

// audioOutput is the native audio boundary, including its recoverable device
// lifetime. The program retains ownership even when opening the device fails.
type audioOutput interface {
	LoadGroup(context.Context, string) error
	Update(context.Context, session.FrameView, audio.Frame) error
	Retry(context.Context) error
	ContinueSilent(context.Context) error
	Close(context.Context) error
}

func (program *Program) openAudio(ctx context.Context, open func(context.Context) (audioOutput, error)) (err error) {
	defer mon.Task()(&ctx)(&err)

	program.mixer, err = open(ctx)
	if program.mixer == nil {
		if err != nil {
			return err
		}
		return session.Internal
	}
	return program.audioResult(ctx, err)
}

func (program *Program) audioResult(ctx context.Context, cause error) (err error) {
	defer mon.Task()(&ctx)(&err)

	if errors.Is(cause, session.AudioUnavailable) {
		program.audioFailed = true
		return program.syncRecovery(ctx)
	}
	return cause
}

func (program *Program) updateAudio(ctx context.Context, view session.FrameView, frame audio.Frame) (err error) {
	defer mon.Task()(&ctx)(&err)

	if program.audioFailed || program.mixer == nil {
		return nil
	}
	// A desktop recovery overlay must not leave world audio running behind it.
	frame.Focused = frame.Focused && !program.recovering()
	return program.audioResult(ctx, program.mixer.Update(ctx, view, frame))
}

func (program *Program) recovering() bool {
	return program.audioFailed || (program.settingsWork != nil && !program.savingLiveSettings())
}

func (program *Program) savingLiveSettings() bool {
	return program.settingsLiveSave && !program.settingsRetrying && program.settingsPending != ""
}

func (program *Program) syncRecovery(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if program.ui == nil {
		return nil
	}
	view := render.NativeRecovery{}
	switch {
	case program.settingsWork != nil && !program.savingLiveSettings():
		view.Kind, view.Code = render.RecoverySettings, program.settingsFailure
		view.Pending = program.settingsFailure == ""
		view.SaveFailed = !view.Pending && program.settingsWork.Kind == session.SaveSettings
		view.RetainMenu = program.settingsFromMenu && view.Pending && !program.settingsRetrying
	case program.audioFailed:
		view.Kind, view.Code = render.RecoveryAudio, session.AudioUnavailable
	case program.savingLiveSettings():
		view.Saving = true
	}
	return program.ui.SetNativeRecovery(ctx, view)
}

// handleFrame is shared by native orchestration and display-free tests. Native
// recovery consumes only its own choices; it cannot submit campaign actions.
// The session still polls accepted work, with clocks frozen and focus paused.
func (program *Program) handleFrame(ctx context.Context, command session.FrameCommand) (_ session.FrameView, err error) {
	defer mon.Task()(&ctx)(&err)

	input := command.Data(ctx)
	if len(input.Selections) > 1 {
		return session.FrameView{}, session.InvalidAction
	}
	if input.Focus != session.FocusUnchanged {
		program.recoveryFocus = input.Focus
	}
	if program.recovering() {
		program.restoreFocus = true
		if input.CloseRequested {
			program.desktopExit = true
		}
		for _, selection := range input.Selections {
			switch selection.Action {
			case render.ExitDesktop:
				program.desktopExit = true
			case render.RetrySettings:
				if program.settingsWork != nil && program.settingsFailure != "" {
					// Retry the most recent full snapshot rather than persisting
					// an older edit the player has already superseded.
					if program.settingsDraft != nil {
						program.queueSettings()
					}
					program.settingsRetrying = true
					if err = program.submitSettings(ctx); err != nil {
						return session.FrameView{}, err
					}
				}
			case render.RetryAudio, render.ContinueSilent:
				if (program.settingsWork == nil || program.savingLiveSettings()) && program.audioFailed {
					var audioErr error
					if selection.Action == render.RetryAudio {
						audioErr = program.mixer.Retry(ctx)
					} else {
						audioErr = program.mixer.ContinueSilent(ctx)
					}
					if audioErr == nil {
						program.audioFailed = false
					} else if err = program.audioResult(ctx, audioErr); err != nil {
						return session.FrameView{}, err
					}
				}
			}
		}
		command, err = session.NewFrameCommand(ctx, session.FrameInput{Focus: session.FocusLost, ResumeBlocked: input.ResumeBlocked})
		if err != nil {
			return session.FrameView{}, err
		}
	} else {
		if program.restoreFocus {
			if input.Focus != session.FocusLost && program.recoveryFocus != session.FocusLost {
				input.Focus = session.FocusGained
			}
			program.restoreFocus = false
		}
		// Native menu input can arrive while focus is absent or controls are
		// quarantined. Ignore Resume until the session can safely receive it.
		if program.recoveryFocus == session.FocusLost || input.ResumeBlocked {
			input.Selections = slices.DeleteFunc(input.Selections, func(selection session.MenuSelection) bool {
				return selection.Action == "resume"
			})
		}
		command, err = session.NewFrameCommand(ctx, input)
		if err != nil {
			return session.FrameView{}, err
		}
	}
	view, err := program.session.HandleFrame(ctx, command)
	if err != nil {
		return view, err
	}
	if err = program.updateSettings(ctx, view.Data(ctx)); err != nil {
		return view, err
	}
	return view, program.syncRecovery(ctx)
}
