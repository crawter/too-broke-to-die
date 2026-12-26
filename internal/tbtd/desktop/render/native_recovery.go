// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

// RecoveryKind identifies a native operation, never a campaign transition.
type RecoveryKind string

const (
	// RecoveryNone leaves session presentation in control.
	RecoveryNone RecoveryKind = ""
	// RecoverySettings suspends play while preferences are loaded or saved.
	RecoverySettings RecoveryKind = "settings"
	// RecoveryAudio requires an explicit device retry or silent continuation.
	RecoveryAudio RecoveryKind = "audio"
)

const (
	// RetrySettings resubmits the retained preferences operation.
	RetrySettings session.MenuAction = "desktop_retry_settings"
	// RetryAudio reopens the retained mixer's device.
	RetryAudio session.MenuAction = "desktop_retry_audio"
	// ContinueSilent explicitly accepts play without an audio device.
	ContinueSilent session.MenuAction = "desktop_continue_silent"
	// ExitDesktop ends the native loop and drains accepted work.
	ExitDesktop session.MenuAction = "desktop_exit"
)

// NativeRecovery is an adapter-owned overlay. It makes no save acknowledgment
// and never replaces the session's own progress-error state underneath it.
type NativeRecovery struct {
	Kind       RecoveryKind
	Code       session.ErrorCode
	Pending    bool
	SaveFailed bool
	RetainMenu bool // The operation was started from the settings menu.
	Saving     bool // Live settings are being saved while the menu remains interactive.
}

// SetNativeRecovery changes only presentation and disarms stale confirmations.
func (ui *Interface) SetNativeRecovery(ctx context.Context, view NativeRecovery) (err error) {
	defer mon.Task()(&ctx)(&err)

	if ui == nil || (view.Kind != RecoveryNone && view.Kind != RecoverySettings && view.Kind != RecoveryAudio) {
		return content.ErrInvalid.New("invalid native recovery")
	}
	if ui.nativeRecovery != view {
		keepFocus := view.RetainMenu || (ui.nativeRecovery.RetainMenu && view.Kind == RecoveryNone)
		overlayChanged := ui.nativeRecovery.Kind != view.Kind || ui.nativeRecovery.Pending != view.Pending
		ui.nativeRecovery = view
		if overlayChanged {
			ui.armedKey = ""
		}
		if overlayChanged && !keepFocus {
			ui.key = ""
			ui.focus, ui.detailPage, ui.menuStart = 0, 0, 0
		}
	}
	return nil
}

func (ui *Interface) nativeRecoveryScreen(ctx context.Context) (_ Screen, err error) {
	defer mon.Task()(&ctx)(&err)

	view := ui.nativeRecovery
	var screen Screen
	if view.Pending {
		text, textErr := ui.text(ctx, "TXT-SAVE-PENDING", nil)
		if textErr != nil {
			return Screen{}, textErr
		}
		screen.Lines = append(screen.Lines, text)
	} else {
		screen.recoveryMark = true
		screen.Lines = append(screen.Lines, PresentError(view.Code).Message)
		if view.Kind == RecoverySettings {
			id := "TXT-MENU-SETTINGS"
			if view.SaveFailed {
				id = "TXT-SET-SAVE-FAIL"
			}
			text, textErr := ui.text(ctx, id, nil)
			if textErr != nil {
				return Screen{}, textErr
			}
			screen.Lines = append(screen.Lines, text)
		}
		action := RetrySettings
		if view.Kind == RecoveryAudio {
			action = RetryAudio
		}
		retry, itemErr := ui.item(ctx, "TXT-MENU-RETRY", action, "")
		if itemErr != nil {
			return Screen{}, itemErr
		}
		screen.Items = append(screen.Items, retry)
		if view.Kind == RecoveryAudio {
			item, itemErr := ui.item(ctx, "TXT-MENU-CONTINUE", ContinueSilent, "")
			if itemErr != nil {
				return Screen{}, itemErr
			}
			screen.Items = append(screen.Items, item)
		}
	}
	quit, err := ui.item(ctx, "TXT-MENU-EXIT", ExitDesktop, "")
	if err != nil {
		return Screen{}, err
	}
	screen.Items = append(screen.Items, quit)
	ui.key = "native/" + string(view.Kind)
	screen.Focus = min(ui.focus, len(screen.Items)-1)
	return screen, nil
}
