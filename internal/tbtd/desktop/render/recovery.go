// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

// ErrorPresentation contains only safe player-facing information.
type ErrorPresentation struct {
	Code    session.ErrorCode
	Message string
	Choices []string
}

// PresentError classifies failures by identity without exposing causes or paths.
// It is also used before a catalogue can be loaded during startup recovery.
func PresentError(err error) ErrorPresentation {
	if err == nil {
		return ErrorPresentation{}
	}
	code := session.Internal
	for _, candidate := range []session.ErrorCode{session.InvalidAction, session.ContentInvalid, session.StorageDenied, session.StorageFull, session.StorageConflict, session.SaveCorrupt, session.SaveTooNew, session.ContentIncompatible, session.GraphicsUnavailable, session.AudioUnavailable, session.Internal} {
		if errors.Is(err, candidate) {
			code = candidate
			break
		}
	}
	if code == session.Internal && (content.ErrInvalid.Has(err) || errors.Is(err, content.ErrMissingReference) || content.Error.Has(err)) {
		code = session.ContentInvalid
	}
	result := ErrorPresentation{Code: code}
	switch code {
	case session.InvalidAction:
		result.Message = "That action is unavailable."
	case session.ContentInvalid:
		result.Message, result.Choices = "Could not load required game content. Check the game files.", []string{"retry", "exit"}
	case session.StorageDenied:
		result.Message, result.Choices = "Cannot access saves, or the profile is in use.", []string{"retry_save", "reload_saved", "exit_unsaved"}
	case session.StorageFull:
		result.Message, result.Choices = "Not enough space to save.", []string{"retry_save", "reload_saved", "exit_unsaved"}
	case session.StorageConflict:
		result.Message, result.Choices = "The save changed. Reload saved progress.", []string{"reload_saved", "exit_unsaved"}
	case session.SaveCorrupt:
		result.Message, result.Choices = "Could not read the save. Damaged files have been preserved.", []string{"choose_older", "new_game", "exit"}
	case session.SaveTooNew, session.ContentIncompatible:
		result.Message, result.Choices = "This save is incompatible with this game version. Files have been preserved.", []string{"new_game", "exit"}
	case session.GraphicsUnavailable:
		result.Message, result.Choices = "Graphics are unavailable. Progress remains at the last acknowledged save.", []string{"exit"}
	case session.AudioUnavailable:
		result.Message, result.Choices = "Audio is unavailable. Retry or continue silently.", []string{"continue_silent", "retry_audio"}
	default:
		result.Message, result.Choices = "An internal error occurred. Reload saved progress or quit.", []string{"reload_saved", "exit_unsaved"}
	}
	return result
}

func (ui *Interface) anchor(ctx context.Context, id content.AnchorID) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)
	if id == "" {
		return "", content.ErrInvalid.New("missing saved anchor")
	}
	for _, document := range ui.levels.Levels {
		for _, anchor := range document.Level.SafeAnchors {
			if anchor.ID != id {
				continue
			}
			for _, section := range document.Level.Sections {
				if section.ID == anchor.Encounter {
					return ui.text(ctx, string(section.Name), nil)
				}
			}
		}
	}
	// Incremental installs may retain a registered, not-yet-installed destination.
	return ui.text(ctx, "TXT-CHECKPOINT", map[string]string{"anchor": string(id)})
}

func (ui *Interface) savedSummary(ctx context.Context, screen *Screen, progress session.ProgressView) (err error) {
	defer mon.Task()(&ctx)(&err)
	if progress.Campaign == "" {
		return nil
	}
	anchor, err := ui.anchor(ctx, progress.Anchor)
	if err != nil {
		return err
	}
	credit, err := ui.text(ctx, "TXT-HUD-CREDIT", map[string]string{"count": strconv.Itoa(progress.Credits)})
	if err != nil {
		return err
	}
	for _, document := range ui.levels.Levels {
		if document.Level.ID == progress.Level {
			name, nameErr := ui.text(ctx, string(document.Level.Name), nil)
			if nameErr != nil {
				return nameErr
			}
			screen.Lines = append(screen.Lines, name)
		}
	}
	screen.Lines = append(screen.Lines, anchor, credit)
	return nil
}

// eventName never exposes arbitrary operation descriptions or technical causes.
func (ui *Interface) eventName(ctx context.Context, label string) string {
	defer mon.Task()(&ctx)(nil)
	for _, document := range ui.levels.Levels {
		for _, task := range document.Tasks {
			if label == string(task.ID) {
				entry, exists := ui.texts.Entry(string(task.Title))
				if exists {
					return entry.Text
				}
			}
		}
		for _, observation := range document.Observations {
			if label == string(observation.ID) {
				entry, exists := ui.texts.Entry(string(observation.Title))
				if exists {
					return entry.Text
				}
			}
		}
		if label == string(document.Level.Exit.Checkpoint) {
			return "Level checkpoint"
		}
	}
	for _, boss := range ui.levels.Bosses {
		if label == string(boss.ID) {
			if entry, exists := ui.texts.Entry(string(boss.Name)); exists {
				return entry.Text
			}
		}
	}
	return "Progress event"
}

// recoveryNotice selects outcomes by kind and resolves registered event labels.
func (ui *Interface) recoveryNotice(ctx context.Context, data session.FrameViewData) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	switch data.NoticeKind {
	case session.NoticeNone:
		if data.Notice == "" {
			return "", nil
		}
		// Plain notices retain their wording; registered technical labels are
		// replaced without interpreting the message as a recovery outcome.
		var replacements []string
		for _, document := range ui.levels.Levels {
			for _, task := range document.Tasks {
				label := string(task.ID)
				replacements = append(replacements, label, ui.eventName(ctx, label))
			}
			for _, observation := range document.Observations {
				label := string(observation.ID)
				replacements = append(replacements, label, ui.eventName(ctx, label))
			}
			if document.Level.Exit.Checkpoint != "" {
				label := string(document.Level.Exit.Checkpoint)
				replacements = append(replacements, label, ui.eventName(ctx, label))
			}
		}
		for _, boss := range ui.levels.Bosses {
			label := string(boss.ID)
			replacements = append(replacements, label, ui.eventName(ctx, label))
		}
		return strings.NewReplacer(replacements...).Replace(data.Notice), nil
	case session.NoticeDiscarded:
		return "Discarded: " + ui.eventName(ctx, data.NoticeEvent), nil
	case session.NoticeAlreadySaved:
		return "Already saved: " + ui.eventName(ctx, data.NoticeEvent), nil
	default:
		return "", content.ErrInvalid.New("unknown recovery notice kind")
	}
}

// NotifySettingsResult presents a settings reset without changing the campaign.
func (ui *Interface) NotifySettingsResult(ctx context.Context, result session.SettingsResult) (err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil {
		return content.ErrInvalid.New("missing interface")
	}
	data := result.Data(ctx)
	if data.ID == "" || data.Status != session.StorageSucceeded {
		return content.ErrInvalid.New("invalid settings result")
	}
	if data.DefaultsRestored && data.ID != ui.settingsNoticeID {
		text, textErr := ui.text(ctx, "TXT-REC-SETTINGS", nil)
		if textErr != nil {
			return textErr
		}
		ui.notices = append(ui.notices, notice{text: text, remaining: 6 * time.Second})
		ui.settingsNoticeID = data.ID
	}
	return nil
}

func (ui *Interface) pendingEventName(ctx context.Context, pending session.PendingEvent) string {
	defer mon.Task()(&ctx)(nil)
	return ui.eventName(ctx, pending.Label)
}

func (ui *Interface) recovery(ctx context.Context, screen *Screen, data session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)
	if data.State == session.StateDead {
		for _, id := range []string{"TXT-DEATH-HEADING", "TXT-DEATH-PRESERVED"} {
			text, textErr := ui.text(ctx, id, nil)
			if textErr != nil {
				return textErr
			}
			screen.Lines = append(screen.Lines, text)
		}
		anchor, anchorErr := ui.anchor(ctx, data.Progress.Anchor)
		if anchorErr != nil {
			return anchorErr
		}
		text, textErr := ui.text(ctx, "TXT-DEATH-DESTINATION", map[string]string{"anchor": anchor, "count": strconv.Itoa(data.Progress.Credits)})
		if textErr != nil {
			return textErr
		}
		screen.Lines = append(screen.Lines, text)
		for _, item := range []struct {
			id     string
			action session.MenuAction
		}{{"TXT-MENU-RETRY", "retry_death"}, {"TXT-MENU-TITLE", "quit_to_title"}} {
			value, itemErr := ui.item(ctx, item.id, item.action, "")
			if itemErr != nil {
				return itemErr
			}
			screen.Items = append(screen.Items, value)
		}
		return nil
	}
	screen.Lines = append(screen.Lines, PresentError(data.Error).Message)
	if err = ui.savedSummary(ctx, screen, data.Progress); err != nil {
		return err
	}
	if data.Pending.Label != "" {
		text, textErr := ui.text(ctx, "TXT-SAVE-DISCARD", map[string]string{"event": ui.pendingEventName(ctx, data.Pending)})
		if textErr != nil {
			return textErr
		}
		screen.Lines = append(screen.Lines, text)
	}
	for _, choice := range data.Choices {
		if choice == session.ChooseOlder {
			for _, candidate := range data.Candidates {
				anchor, anchorErr := ui.anchor(ctx, candidate.Anchor)
				if anchorErr != nil {
					return anchorErr
				}
				difference := ""
				if !candidate.UnknownDifference && strings.HasPrefix(candidate.KnownDifference, "TXT-") {
					if entry, ok := ui.texts.Entry(candidate.KnownDifference); ok && !strings.ContainsAny(entry.Text, "{}") {
						difference = entry.Text
					}
				}
				if difference == "" {
					difference, err = ui.text(ctx, "TXT-REC-UNKNOWN", nil)
					if err != nil {
						return err
					}
				}
				label, textErr := ui.text(ctx, "TXT-REC-OLDER", map[string]string{"anchor": anchor, "count": strconv.Itoa(candidate.Credits), "difference": difference})
				if textErr != nil {
					return textErr
				}
				screen.Items = append(screen.Items, Item{Label: label, Action: "choose_older", Target: fmt.Sprintf("%s:%d", candidate.Campaign, candidate.Revision)})
			}
			continue
		}
		entry, ok := map[session.RecoveryChoice]struct {
			id     string
			action session.MenuAction
		}{
			session.RetrySave:   {"TXT-SAVE-RETRY", "retry_save"},
			session.ReloadSaved: {"TXT-SAVE-RELOAD", "reload_saved"},
			session.ExitUnsaved: {"TXT-SAVE-EXIT", "exit_unsaved"},
			session.NewCampaign: {"TXT-MENU-NEW", "new_game"},
			session.ExitGame:    {"TXT-MENU-EXIT", "exit"},
		}[choice]
		if !ok {
			return content.ErrInvalid.New("unknown recovery choice")
		}
		item, itemErr := ui.item(ctx, entry.id, entry.action, "")
		if itemErr != nil {
			return itemErr
		}
		screen.Items = append(screen.Items, item)
	}
	if data.BothRevisionsInvalid {
		text, textErr := ui.text(ctx, "TXT-REC-BROKEN", nil)
		if textErr != nil {
			return textErr
		}
		screen.Lines = append(screen.Lines, text)
	}
	return nil
}
