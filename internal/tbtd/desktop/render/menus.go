// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// ErrScreenLayout marks a presentation failure that can be retried next frame.
var ErrScreenLayout = errors.New("screen layout failed")

// Interface holds presentation-only navigation. It never mutates the campaign
// or chooses a storage outcome. The owner supplies validated content and the
// same input sampler used for frame commands.
type Interface struct {
	navigation        menuNavigation
	nativeRecovery    NativeRecovery
	texts             *content.Text
	levels            *content.LevelSet
	campaign          *content.Campaign
	sampler           *input.Sampler
	values            settings.Values
	draft             settings.Values
	settingsDirty     bool
	settingsPending   bool
	liveSettingsDirty bool
	windowedRecovery  bool
	focus             int
	menuStart         int
	lastScreen        Screen
	detailPage        int
	readingCard       int
	activePage        int
	activeElapsed     time.Duration
	key               string
	tracked           content.DeedID
	section           string
	returnSection     string
	settingsTab       int
	adultSeen         bool
	armedKey          string
	armedIndex        int
	armedAction       settings.Action
	previous          session.ProgressView
	initialized       bool
	lastNotice        string
	settingsNoticeID  session.RequestID
	notices           []notice
	captions          []queuedCaption
	pendingCaptions   []session.TextView
	captionSource     map[session.TextView]bool
	captionGeneration uint64
	captionState      session.AppState
}

func newInterface(ctx context.Context, texts *content.Text, campaign *content.Campaign, sampler *input.Sampler, values settings.Values) (_ *Interface, err error) {
	defer mon.Task()(&ctx)(&err)

	if texts == nil || campaign == nil || sampler == nil {
		return nil, content.ErrInvalid.New("missing interface dependencies")
	}
	if err = values.Validate(ctx); err != nil {
		return nil, err
	}
	levels, err := campaign.LevelData(ctx)
	if err != nil {
		return nil, err
	}
	if levels == nil {
		return nil, content.ErrInvalid.New("missing level campaign")
	}
	return &Interface{texts: texts, levels: levels, campaign: campaign, sampler: sampler, values: values.Clone(ctx), draft: values.Clone(ctx)}, nil
}

// SetSettings updates presentation preferences after the settings owner has
// validated them. Input bindings continue to come from the sampler itself.
func (ui *Interface) SetSettings(ctx context.Context, values settings.Values) (err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil {
		return content.ErrInvalid.New("missing interface")
	}
	if err = values.Validate(ctx); err != nil {
		return err
	}
	ui.values = values.Clone(ctx)
	ui.draft = values.Clone(ctx)
	ui.settingsDirty, ui.settingsPending, ui.liveSettingsDirty = false, false, false
	return nil
}

// ConfirmSettings updates the acknowledged apply-only settings without
// discarding unrelated edits still in the menu draft.
func (ui *Interface) ConfirmSettings(values settings.Values) {
	ui.values.Audio, ui.values.Interface, ui.values.Accessibility = values.Audio, values.Interface, values.Accessibility
	ui.settingsDirty = ui.draft.Audio != values.Audio || ui.draft.Interface != values.Interface || ui.draft.Accessibility != values.Accessibility
}

// SetWindowedRecovery marks a session that forces a safe window size and mode.
func (ui *Interface) SetWindowedRecovery(enabled bool) {
	ui.windowedRecovery = enabled
}

// Item is one visible focusable action. Disabled items remain navigable and
// expose a reason, but Activate cannot emit their action.
type Item struct {
	Label          string
	Action         session.MenuAction
	Target         string
	DisabledReason string
}

// Screen is an immutable presentation plan derived from a frame's committed
// view. Focus indexes Items and always starts on Cancel for confirmations.
type Screen struct {
	pauseRight   bool
	categories   bool
	panel        panelKind
	identity     string
	state        session.AppState
	section      string
	confirmation bool
	contentOnly  bool
	recoveryMark bool
	tickets      []ledgerEntry
	bossStatus   session.BossView
	Lines        []string
	Items        []Item
	Focus        int
	Warning      string
	Notice       string
	Saving       string
	Boss         []string
	Captions     []string
	// CaptionPriority is the number of leading live warning captions.
	CaptionPriority int
	captionKeys     []session.TextView

	interactiveSave bool
}

func (screen Screen) blocksInput() bool {
	return screen.Saving != "" && !screen.interactiveSave
}

func (ui *Interface) item(ctx context.Context, id string, action session.MenuAction, target string) (Item, error) {
	label, err := ui.text(ctx, id, nil)
	return Item{Label: label, Action: action, Target: target}, err
}

// Plan builds menu and recovery content without opening a native device.
func (ui *Interface) Plan(ctx context.Context, view session.FrameView) (_ Screen, err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil {
		return Screen{}, content.ErrInvalid.New("missing interface")
	}
	data := view.Data(ctx)
	if (ui.nativeRecovery.Pending && ui.nativeRecovery.RetainMenu) || (ui.nativeRecovery.Kind == RecoveryNone && data.State == session.StateSaving) {
		// Use the committed presentation, not the pending proposal.
		screen := ui.lastScreen
		screen.Saving, err = ui.text(ctx, "TXT-SAVE-PENDING", nil)
		return screen, err
	}
	if ui.nativeRecovery.Kind != RecoveryNone {
		return ui.nativeRecoveryScreen(ctx)
	}
	if data.State != session.StateTitle && data.State != session.StatePause && data.State != session.StateEnd {
		if data.State != session.StateLedger || ui.section != "journal" {
			ui.section, ui.returnSection = "", ""
		}
		if data.State != session.StateLedger {
			ui.navigation = menuNavigation{}
		}
	}
	screen := Screen{
		pauseRight:   ui.navigation.pauseRight,
		identity:     data.Scene.ID + "/" + data.Scene.Unit,
		state:        data.State,
		section:      ui.section,
		confirmation: data.Confirmation != "",
		contentOnly:  ui.section == "content" || (data.State == session.StateTitle && !ui.adultSeen && ui.section == "" && data.Confirmation == ""),
	}
	if data.Player.RejectionKey != "" || data.Player.RejectionID != "" {
		screen.Warning, err = ui.refusal(ctx, data.Player)
		if err != nil {
			return Screen{}, err
		}
	}
	if data.State == session.StateActive || data.State == session.StatePause || data.State == session.StateLedger {
		screen.Boss, _, err = ui.hudExtras(ctx, data)
		if err != nil {
			return Screen{}, err
		}
		screen.bossStatus = data.Boss
	}
	if ui.values.Interface.SoundCaptions {
		// Live warnings precede feedback; expired, undisplayed warnings are
		// explicitly historical rather than announcing a fictitious attack.
		for priority := 0; priority < 3; priority++ {
			for _, caption := range ui.captions {
				live := caption.warning && ui.captionSource[caption.key]
				if (priority == 0 && !live) || (priority == 1 && (!caption.warning || live)) || (priority == 2 && caption.warning) {
					continue
				}
				text := caption.text
				if caption.warning && !live {
					text = "Earlier: " + text
				}
				screen.Captions = append(screen.Captions, text)
				screen.captionKeys = append(screen.captionKeys, caption.key)
				if caption.warning {
					screen.CaptionPriority++
				}
			}
		}
	}
	if len(ui.notices) > 0 {
		screen.Notice = ui.notices[0].text
	}
	add := func(id string, action session.MenuAction, target string) error {
		item, itemErr := ui.item(ctx, id, action, target)
		if itemErr == nil {
			screen.Items = append(screen.Items, item)
		}
		return itemErr
	}
	line := func(id string) error {
		text, textErr := ui.text(ctx, id, nil)
		if textErr == nil {
			screen.Lines = append(screen.Lines, text)
		}
		return textErr
	}
	if data.Confirmation != "" {
		warning := data.Warning
		if data.Confirmation == "reload_saved" || data.Confirmation == "exit_unsaved" {
			warning, err = ui.text(ctx, "TXT-SAVE-DISCARD", map[string]string{"event": ui.pendingEventName(ctx, data.Pending)})
			if err != nil {
				return Screen{}, err
			}
		}
		screen.Lines = append(screen.Lines, warning)
		if data.Confirmation == "return_checkpoint" {
			if err = line("TXT-RETURN-NOFEE"); err != nil {
				return Screen{}, err
			}
		}
		if err = add("TXT-MENU-CANCEL", "cancel", ""); err != nil {
			return Screen{}, err
		}
		if err = add("TXT-MENU-CONFIRM", "confirm", ""); err != nil {
			return Screen{}, err
		}
		switch data.Confirmation {
		case "new_game":
			screen.Items[1].Label = "Start New Game"
		case "return_checkpoint":
			screen.Items[1].Label = "Restart Checkpoint"
		case "quit_to_title":
			screen.Items[1].Label = "Main Menu"
		case "reload_saved":
			screen.Items[1].Label = "Load Last Save"
		case "exit_unsaved":
			screen.Items[1].Label = "Quit Without Saving"
		}
	} else if (data.State == session.StateTitle && !ui.adultSeen && ui.section == "") || ui.section == "content" {
		if err = line("TXT-NOTICE-ADULT"); err != nil {
			return Screen{}, err
		}
		if ui.section == "content" {
			screen.Items = append(screen.Items, backItem())
		} else {
			for _, entry := range []struct {
				id, action, target string
			}{{"TXT-MENU-CONTINUE", "ui_adult_continue", ""}, {"TXT-SET-AUDIO", "ui_settings", "1"}, {"TXT-SET-ACCESS", "ui_settings", "3"}, {"TXT-MENU-EXIT", "exit_game", ""}} {
				if err = add(entry.id, session.MenuAction(entry.action), entry.target); err != nil {
					return Screen{}, err
				}
			}
		}
		if ui.section == "" {
			screen.Items[0].Label = "Acknowledge"
		}
	} else if ui.section == "journal" && data.State == session.StatePause {
		if err = ui.journal(ctx, &screen, data); err != nil {
			return Screen{}, err
		}
	} else if ui.section == "reset" {
		screen.Lines = []string{"Restore default controls?"}
		screen.Items = []Item{{Label: "Cancel", Action: "ui_back"}, {Label: "Restore", Action: "ui_reset"}}
	} else if ui.section == "changes" {
		screen.Lines = []string{"Apply changes?"}
		screen.Items = []Item{{Label: "Stay", Action: "ui_back"}, {Label: "Apply", Action: "ui_apply_leave"}, {Label: "Discard", Action: "ui_discard"}}
	} else if ui.section == "evidence" {
		if err = ui.evidenceScreen(ctx, &screen, data); err != nil {
			return Screen{}, err
		}
	} else if ui.section == "settings" {
		if err = ui.settingsScreen(ctx, &screen); err != nil {
			return Screen{}, err
		}
	} else {
		switch data.State {
		case session.StateTitle:
			if err = ui.titleChoices(ctx, &screen, data); err != nil {
				return Screen{}, err
			}
		case session.StatePause:
			screen.Lines = append(screen.Lines, "Paused")
			if data.RestorationReady {
				if err = line("TXT-REC-READY"); err != nil {
					return Screen{}, err
				}
			}
			if err = ui.savedSummary(ctx, &screen, data.Progress); err != nil {
				return Screen{}, err
			}
			screen.Items = []Item{
				{Label: "Resume", Action: "resume"},
				{Label: "Journal", Action: "ui_journal"},
				{Label: "Settings", Action: "ui_settings", Target: "0"},
				{Label: "Restart Checkpoint", Action: "return_checkpoint"},
				{Label: "Main Menu", Action: "quit_to_title"},
			}
		case session.StateRestoring:
			if err = ui.savedSummary(ctx, &screen, data.Progress); err != nil {
				return Screen{}, err
			}
			if err = line("TXT-REC-RESET"); err != nil {
				return Screen{}, err
			}
		case session.StateDead, session.StateError:
			if err = ui.recovery(ctx, &screen, data); err != nil {
				return Screen{}, err
			}
		case session.StateLedger:
			if err = ui.ledger(ctx, &screen, data); err != nil {
				return Screen{}, err
			}
		case session.StateEnd:
			if err = line("TXT-MENU-END"); err != nil {
				return Screen{}, err
			}
			if err = add("TXT-MENU-REPLAY", session.ReplayLevelEnding, ""); err != nil {
				return Screen{}, err
			}
			if err = add("TXT-MENU-EVIDENCE", "ui_evidence", ""); err != nil {
				return Screen{}, err
			}
			if err = add("TXT-MENU-NEW", "new_game", ""); err != nil {
				return Screen{}, err
			}
			if err = add("TXT-MENU-TITLE", "quit_to_title", ""); err != nil {
				return Screen{}, err
			}
		case session.StateScene:
			if err = ui.sceneScreen(ctx, &screen, data); err != nil {
				return Screen{}, err
			}
		}
	}
	// Timed gameplay notices wait for play to resume. Never splice them
	// into a line of dialogue, an unrelated choice or a document.
	if screen.Notice != "" && (data.State == session.StateError || data.State == session.StateRestoring) && !screen.confirmation {
		screen.Lines = append(screen.Lines, screen.Notice)
	}
	if data.State != session.StateActive && ui.values.Interface.SoundCaptions {
		for _, item := range data.Texts {
			if item.ID == "CAP-UI-PENDING" || item.ID == "CAP-UI-ERROR" || item.ID == "CAP-UI-SAVED" {
				caption, captionErr := ui.text(ctx, string(item.ID), nil)
				if captionErr != nil {
					return Screen{}, captionErr
				}
				screen.Lines = append(screen.Lines, caption)
			}
		}
	}
	key := fmt.Sprintf("%s/%s/%s/%d/%t/%s", data.State, data.Confirmation, ui.section, ui.settingsTab, ui.adultSeen, screen.identity)
	for _, action := range data.Menu {
		key += fmt.Sprintf("/%s/%s", action.Action, action.Target)
	}
	if key != ui.key {
		if ui.lastScreen.identity == "checking" && screen.titleMenu() && ui.focus > 0 && ui.focus < len(ui.lastScreen.Items) {
			ui.remember(ui.lastScreen)
		}
		ui.key, ui.focus, ui.detailPage, ui.menuStart = key, 0, 0, 0
		ui.readingCard = 0
		ui.restoreChoice(screen)
	}
	if ui.focus >= len(screen.Items) {
		ui.focus = max(0, len(screen.Items)-1)
	}
	screen.Focus = ui.focus
	ui.lastScreen = screen
	if ui.nativeRecovery.Saving {
		screen.Saving, err = ui.text(ctx, "TXT-SAVE-PENDING", nil)
		screen.interactiveSave = true
	}
	return screen, err
}

func (ui *Interface) settingsScreen(ctx context.Context, screen *Screen) (err error) {
	defer mon.Task()(&ctx)(&err)
	tabs := []string{"TXT-SET-DISPLAY", "TXT-SET-AUDIO", "TXT-SET-INTERFACE", "TXT-SET-ACCESS", "TXT-SET-CONTROLS"}
	if ui.settingsTab < -1 || ui.settingsTab >= len(tabs) {
		return content.ErrInvalid.New("invalid settings tab")
	}
	if ui.settingsTab == -1 {
		screen.categories = true
		screen.Lines = []string{"Settings"}
		for index, id := range tabs {
			item, itemErr := ui.item(ctx, id, "ui_settings_tab", strconv.Itoa(index))
			if itemErr != nil {
				return itemErr
			}
			screen.Items = append(screen.Items, item)
		}
		screen.Items = append(screen.Items, Item{Label: "Content Notice", Action: "ui_content"}, backItem())
		return nil
	}
	title, err := ui.text(ctx, tabs[ui.settingsTab], nil)
	if err != nil {
		return err
	}
	screen.Lines = append(screen.Lines, title)
	addValue := func(id, value string) error {
		label, textErr := ui.text(ctx, id, nil)
		if textErr != nil {
			return textErr
		}
		screen.Items = append(screen.Items, Item{Label: label + ": " + value, Action: "ui_setting", Target: id})
		return nil
	}
	on, err := ui.text(ctx, "TXT-SET-ON", nil)
	if err != nil {
		return err
	}
	off, err := ui.text(ctx, "TXT-SET-OFF", nil)
	if err != nil {
		return err
	}
	onOff := func(value bool) string {
		if value {
			return on
		}
		return off
	}
	switch ui.settingsTab {
	case 0:
		modeID := map[settings.DisplayMode]string{settings.Windowed: "TXT-SET-WINDOWED", settings.Borderless: "TXT-SET-BORDERLESS", settings.Fullscreen: "TXT-SET-FULLSCREEN"}[ui.draft.Display.Mode]
		mode, modeErr := ui.text(ctx, modeID, nil)
		if modeErr != nil {
			return modeErr
		}
		if ui.windowedRecovery {
			text, textErr := ui.text(ctx, "TXT-SET-WINDOWED-RECOVERY", nil)
			if textErr != nil {
				return textErr
			}
			screen.Lines = append(screen.Lines, text)
		}
		for _, entry := range []struct {
			id, value string
		}{{"TXT-SET-MODE", mode}, {"TXT-SET-RESOLUTION", fmt.Sprintf("%d x %d", ui.draft.Display.Width, ui.draft.Display.Height)}, {"TXT-SET-VSYNC", onOff(ui.draft.Display.VSync)}} {
			if err = addValue(entry.id, entry.value); err != nil {
				return err
			}
		}
	case 1:
		for _, entry := range []struct {
			id    string
			value int
		}{{"TXT-SET-MASTER", ui.draft.Audio.Master}, {"TXT-SET-MUSIC", ui.draft.Audio.Music}, {"TXT-SET-EFFECTS", ui.draft.Audio.Effects}, {"TXT-SET-AMBIENCE", ui.draft.Audio.Ambience}, {"TXT-SET-VOICE", ui.draft.Audio.Vocal}} {
			// Voice controls exist only in catalogues that ship voiceover.
			if entry.id == "TXT-SET-VOICE" {
				if _, exists := ui.texts.Entry(entry.id); !exists {
					continue
				}
			}
			if err = addValue(entry.id, fmt.Sprintf("%d%%", entry.value)); err != nil {
				return err
			}
		}
	case 2:
		for _, entry := range []struct {
			id, value string
		}{{"TXT-SET-TEXT-SIZE", fmt.Sprintf("%d%%", ui.draft.Interface.TextSize)}, {"TXT-SET-DIALOGUE-CAPTIONS", onOff(ui.draft.Interface.DialogueCaptions)}, {"TXT-SET-SOUND-CAPTIONS", onOff(ui.draft.Interface.SoundCaptions)}, {"TXT-SET-CAPTION-BACK", fmt.Sprintf("%d%%", ui.draft.Interface.CaptionOpacity)}} {
			if err = addValue(entry.id, entry.value); err != nil {
				return err
			}
		}
	case 3:
		shakeID := map[settings.Shake]string{settings.ShakeOff: "TXT-SET-OFF", settings.ShakeLow: "TXT-SET-LOW", settings.ShakeFull: "TXT-SET-FULL"}[ui.draft.Accessibility.Shake]
		shake, shakeErr := ui.text(ctx, shakeID, nil)
		if shakeErr != nil {
			return shakeErr
		}
		bloodID := map[settings.Particles]string{settings.ParticlesFull: "TXT-SET-FULL", settings.ParticlesReduced: "TXT-SET-REDUCED"}[ui.draft.Accessibility.Blood]
		blood, bloodErr := ui.text(ctx, bloodID, nil)
		if bloodErr != nil {
			return bloodErr
		}
		for _, entry := range []struct {
			id, value string
		}{{"TXT-SET-SHAKE", shake}, {"TXT-SET-BLOOD", blood}, {"TXT-SET-MOTION", onOff(ui.draft.Accessibility.ReducedMotion)}, {"TXT-SET-CONTRAST", onOff(ui.draft.Accessibility.HighContrast)}, {"TXT-SET-HOLD", onOff(ui.draft.Accessibility.HoldAssist)}, {"TXT-SET-RANGE", onOff(ui.draft.Audio.ReducedDynamicRange)}, {"TXT-SET-MONO", onOff(ui.draft.Audio.Mono)}} {
			if err = addValue(entry.id, entry.value); err != nil {
				return err
			}
		}
	case 4:
		screen.Lines = append(screen.Lines, "Select a control, then press its replacement.")
		screen.Items = append(screen.Items, Item{Label: "Restore Default Controls", Action: "ui_defaults"})
		for _, binding := range []struct {
			id     string
			action settings.Action
		}{{"TXT-CTRL-LEFT", settings.MoveLeft}, {"TXT-CTRL-RIGHT", settings.MoveRight}, {"TXT-CTRL-DOWN", settings.Down}, {"TXT-CTRL-JUMP", settings.Jump}, {"TXT-CTRL-AIM", settings.Aim}, {"TXT-CTRL-MELEE", settings.Melee}, {"TXT-CTRL-THROW", settings.Throw}, {"TXT-CTRL-EVADE", settings.Evade}, {"TXT-CTRL-INTERACT", settings.Interact}, {"TXT-CTRL-PAYLOAD", settings.SelectPayload}, {"TXT-CTRL-LARM", settings.SelectLeftArm}, {"TXT-CTRL-RARM", settings.SelectRightArm}, {"TXT-CTRL-LLEG", settings.SelectLeftLeg}, {"TXT-CTRL-RLEG", settings.SelectRightLeg}, {"TXT-CTRL-REMOVE", settings.RemoveLimb}, {"TXT-CTRL-REGEN", settings.Regenerate}, {"TXT-CTRL-LEDGER", settings.Ledger}, {"TXT-CTRL-PAUSE", settings.Pause}} {
			label, textErr := ui.text(ctx, binding.id, nil)
			if textErr != nil {
				return textErr
			}
			for index, slot := range ui.draft.Bindings {
				if slot.Context != settings.Gameplay || slot.Action != binding.action {
					continue
				}
				device := map[settings.Device]string{settings.Keyboard: "Keyboard", settings.Mouse: "Mouse", settings.Controller: "Controller"}[slot.Device]
				item := Item{Label: fmt.Sprintf("%s (%s): %s", label, device, slot.Control), Action: "ui_binding", Target: strconv.Itoa(index)}
				if _, available := ui.draft.NextGameplayBinding(ctx, index); !available {
					item.DisabledReason, err = ui.text(ctx, "TXT-SET-UNAVAILABLE", nil)
					if err != nil {
						return err
					}
				}
				screen.Items = append(screen.Items, item)
			}
		}
	}
	if ui.settingsDirty {
		screen.Items = append(screen.Items, Item{Label: "Apply", Action: "ui_settings_apply"})
	}
	screen.Items = append(screen.Items, backItem())
	if ui.navigation.binding != 0 {
		screen.Lines = []string{ui.navigation.prompt}
		screen.Items = []Item{{Label: "Cancel", Action: "ui_cancel_binding"}}
		screen.identity = "binding"
	}
	return nil
}

// TakeSettingsDraft hands an explicit apply request to the settings owner.
// It does not change the live sampler or claim that settings were saved.
func (ui *Interface) TakeSettingsDraft(ctx context.Context) (_ settings.Values, ok bool) {
	defer mon.Task()(&ctx)(nil)
	if ui == nil || !ui.settingsPending {
		return settings.Values{}, false
	}
	ui.settingsPending = false
	return ui.draft.Clone(ctx), true
}

// TakeLiveSettings hands display and binding edits to the desktop owner.
// Other fields remain in the explicit-apply draft.
func (ui *Interface) TakeLiveSettings(ctx context.Context) (_ settings.Values, ok bool) {
	defer mon.Task()(&ctx)(nil)

	if ui == nil || !ui.liveSettingsDirty {
		return settings.Values{}, false
	}
	ui.liveSettingsDirty = false
	return ui.draft.Clone(ctx), true
}

func (ui *Interface) changeSetting(id string) {
	next := func(value int) int {
		if value > 90 {
			return 0
		}
		return value + 10
	}
	switch id {
	case "TXT-SET-MODE":
		switch ui.draft.Display.Mode {
		case settings.Windowed:
			ui.draft.Display.Mode = settings.Borderless
		case settings.Borderless:
			ui.draft.Display.Mode = settings.Fullscreen
		case settings.Fullscreen:
			ui.draft.Display.Mode = settings.Windowed
		}
		ui.liveSettingsDirty = true
		return
	case "TXT-SET-RESOLUTION":
		type resolution struct{ width, height int }
		presets := [...]resolution{{width: 1280, height: 720}, {width: 1600, height: 900}, {width: 1920, height: 1080}}
		display := &ui.draft.Display
		choice := presets[0]
		for _, preset := range presets {
			if preset.width > display.Width || (preset.width == display.Width && preset.height > display.Height) {
				choice = preset
				break
			}
		}
		display.Width, display.Height = choice.width, choice.height
		ui.liveSettingsDirty = true
		return
	case "TXT-SET-VSYNC":
		ui.draft.Display.VSync = !ui.draft.Display.VSync
		ui.liveSettingsDirty = true
		return
	case "TXT-SET-MASTER":
		ui.draft.Audio.Master = next(ui.draft.Audio.Master)
	case "TXT-SET-MUSIC":
		ui.draft.Audio.Music = next(ui.draft.Audio.Music)
	case "TXT-SET-EFFECTS":
		ui.draft.Audio.Effects = next(ui.draft.Audio.Effects)
	case "TXT-SET-AMBIENCE":
		ui.draft.Audio.Ambience = next(ui.draft.Audio.Ambience)
	case "TXT-SET-VOICE":
		ui.draft.Audio.Vocal = next(ui.draft.Audio.Vocal)
	case "TXT-SET-TEXT-SIZE":
		switch ui.draft.Interface.TextSize {
		case 100:
			ui.draft.Interface.TextSize = 125
		case 125:
			ui.draft.Interface.TextSize = 150
		default:
			ui.draft.Interface.TextSize = 100
		}
	case "TXT-SET-DIALOGUE-CAPTIONS":
		ui.draft.Interface.DialogueCaptions = !ui.draft.Interface.DialogueCaptions
	case "TXT-SET-SOUND-CAPTIONS":
		ui.draft.Interface.SoundCaptions = !ui.draft.Interface.SoundCaptions
	case "TXT-SET-CAPTION-BACK":
		if ui.draft.Interface.CaptionOpacity == 90 {
			ui.draft.Interface.CaptionOpacity = 100
		} else {
			ui.draft.Interface.CaptionOpacity = 90
		}
	case "TXT-SET-SHAKE":
		switch ui.draft.Accessibility.Shake {
		case settings.ShakeOff:
			ui.draft.Accessibility.Shake = settings.ShakeLow
		case settings.ShakeLow:
			ui.draft.Accessibility.Shake = settings.ShakeFull
		default:
			ui.draft.Accessibility.Shake = settings.ShakeOff
		}
	case "TXT-SET-BLOOD":
		if ui.draft.Accessibility.Blood == settings.ParticlesFull {
			ui.draft.Accessibility.Blood = settings.ParticlesReduced
		} else {
			ui.draft.Accessibility.Blood = settings.ParticlesFull
		}
	case "TXT-SET-MOTION":
		ui.draft.Accessibility.ReducedMotion = !ui.draft.Accessibility.ReducedMotion
	case "TXT-SET-CONTRAST":
		ui.draft.Accessibility.HighContrast = !ui.draft.Accessibility.HighContrast
	case "TXT-SET-HOLD":
		ui.draft.Accessibility.HoldAssist = !ui.draft.Accessibility.HoldAssist
	case "TXT-SET-RANGE":
		ui.draft.Audio.ReducedDynamicRange = !ui.draft.Audio.ReducedDynamicRange
	case "TXT-SET-MONO":
		ui.draft.Audio.Mono = !ui.draft.Audio.Mono
	default:
		return
	}
	ui.settingsDirty = ui.draft.Audio != ui.values.Audio || ui.draft.Interface != ui.values.Interface || ui.draft.Accessibility != ui.values.Accessibility
}

// MoveFocus moves through the complete list, including disabled rows.
func (ui *Interface) MoveFocus(screen Screen, delta int) {
	if ui == nil || screen.blocksInput() || len(screen.Items) == 0 {
		return
	}
	ui.focus = ((ui.focus+delta)%len(screen.Items) + len(screen.Items)) % len(screen.Items)
	ui.detailPage = 0
}

// Activate returns at most one semantic action for the session. UI-local
// filtering and tracking are handled without inventing a campaign transition.
func (ui *Interface) Activate(screen Screen) (session.MenuSelection, bool) {
	return ui.activate(context.Background(), screen)
}

func (ui *Interface) activate(ctx context.Context, screen Screen) (session.MenuSelection, bool) {
	defer mon.Task()(&ctx)(nil)

	if ui == nil || screen.blocksInput() || ui.focus < 0 || ui.focus >= len(screen.Items) {
		return session.MenuSelection{}, false
	}
	if ui.nativeRecovery.Kind == RecoveryNone {
		ui.lastScreen.Focus = ui.focus
	}
	item := screen.Items[ui.focus]
	if item.DisabledReason != "" {
		return session.MenuSelection{}, false
	}
	switch item.Action {
	case "ui_setting":
		ui.changeSetting(item.Target)
		return session.MenuSelection{}, false
	case "ui_defaults":
		ui.remember(screen)
		ui.section = "reset"
		return session.MenuSelection{}, false
	case "ui_reset":
		ui.draft.Bindings = settings.Defaults(ctx).Bindings
		ui.liveSettingsDirty = true
		ui.section = "settings"
		return session.MenuSelection{}, false
	case "ui_binding":
		index, err := strconv.Atoi(item.Target)
		if err == nil && index >= 0 && index < len(ui.draft.Bindings) {
			ui.remember(screen)
			ui.navigation.binding = index + 1
			ui.navigation.prompt = "Press a new control. Escape cancels."
		}
		return session.MenuSelection{}, false
	case "ui_settings_apply":
		ui.settingsPending = ui.settingsDirty
		return session.MenuSelection{}, false
	case "ui_adult_continue":
		ui.adultSeen = true
		return session.MenuSelection{}, false
	case "ui_settings":
		ui.remember(screen)
		ui.section, ui.settingsTab = "settings", -1
		if screen.contentOnly {
			ui.settingsTab, _ = strconv.Atoi(item.Target)
			ui.navigation.shortcut = true
		}
		return session.MenuSelection{}, false
	case "ui_settings_tab":
		ui.remember(screen)
		ui.settingsTab, _ = strconv.Atoi(item.Target)
		return session.MenuSelection{}, false
	case "ui_journal", "ui_evidence", "ui_content":
		ui.remember(screen)
		ui.returnSection, ui.section = ui.section, strings.TrimPrefix(string(item.Action), "ui_")
		return session.MenuSelection{}, false
	case "ui_apply_leave", "ui_discard":
		if item.Action == "ui_apply_leave" {
			ui.settingsPending = true
		} else {
			ui.draft.Audio, ui.draft.Interface, ui.draft.Accessibility = ui.values.Audio, ui.values.Interface, ui.values.Accessibility
			ui.settingsDirty = false
		}
		ui.section = "settings"
		ui.leaveSettings()
		return session.MenuSelection{}, false
	case "ui_back":
		ui.back(screen)
		return session.MenuSelection{}, false
	case "ui_track":
		ui.tracked = content.DeedID(item.Target)
		return session.MenuSelection{}, false
	default:
		if screen.titleMenu() || screen.state == session.StatePause && !screen.confirmation {
			ui.remember(screen)
		}
		if ui.section == "journal" && screen.state == session.StatePause && item.Action != "open_ledger" {
			ui.section = ""
		}
		return session.MenuSelection{Action: item.Action, Target: item.Target}, true
	}
}

type notice struct {
	text      string
	remaining time.Duration
	page      int
	pages     int
	size      int
}

type queuedCaption struct {
	key       session.TextView
	text      string
	warning   bool
	remaining time.Duration
	page      int
	pages     int
	size      int
	visible   bool
	delivered bool
}

func warningCaption(id string) bool {
	return strings.HasPrefix(id, "CAP-WARN-") || strings.HasPrefix(id, "CAP-BOSS-") || id == "CAP-RELAY-PROTECT"
}

// advanceCaptions copies cues out of the session's short-lived view. Timers
// start only after a complete page was laid out; pause and ledger freeze expiry.
func (ui *Interface) advanceCaptions(ctx context.Context, data session.FrameViewData, elapsed time.Duration) (err error) {
	defer mon.Task()(&ctx)(&err)
	if !ui.values.Interface.SoundCaptions {
		ui.captions, ui.captionSource = nil, nil
		ui.captionState = data.State
		return nil
	}
	if data.World.Generation != 0 && ui.captionGeneration != data.World.Generation {
		// A reconstructed world ends live warnings but must not discard an
		// undisplayed cue from the interrupted world.
		ui.captionSource = nil
		ui.captionGeneration = data.World.Generation
	}
	current := make(map[session.TextView]bool)
	for _, item := range data.Texts {
		id := string(item.ID)
		if item.Kind != content.UnitCaption && !strings.HasPrefix(id, "CAP-") {
			continue
		}
		current[item] = true
		if ui.captionSource[item] {
			continue
		}
		found := false
		for _, caption := range ui.captions {
			if caption.key == item {
				found = true
				break
			}
		}
		if found {
			continue
		}
		_, texts, textErr := ui.hudExtras(ctx, session.FrameViewData{Texts: []session.TextView{item}})
		if textErr != nil {
			return textErr
		}
		if len(texts) == 1 {
			ui.captions = append(ui.captions, queuedCaption{key: item, text: texts[0], warning: warningCaption(id), remaining: 6 * time.Second})
		}
	}
	ui.captionSource = current
	var waiting, rotated []queuedCaption
	clockRuns := data.State == session.StateActive || data.State == session.StateScene || data.State == session.StateError
	for _, caption := range ui.captions {
		if caption.visible && clockRuns && ui.captionState == data.State {
			caption.remaining -= min(elapsed, caption.remaining)
		}
		caption.visible = false
		if caption.warning && caption.delivered && !current[caption.key] {
			continue
		}
		if caption.remaining > 0 {
			waiting = append(waiting, caption)
			continue
		}
		if caption.page+1 < caption.pages {
			caption.page++
			caption.remaining = 6 * time.Second
			waiting = append(waiting, caption)
		} else if caption.warning && current[caption.key] {
			// A persistent warning yields to other warnings after a readable
			// interval, then is shown again while its source remains live.
			caption.page = 0
			caption.remaining = 6 * time.Second
			caption.delivered = true
			rotated = append(rotated, caption)
		}
	}
	ui.captions = append(waiting, rotated...)
	ui.captionState = data.State
	return nil
}

// Advance admits notices only for newly acknowledged revisions. Restoration
// establishes a baseline without replaying rewards; overlays freeze expiry.
func (ui *Interface) Advance(ctx context.Context, view session.FrameView, elapsed time.Duration) (err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil || elapsed < 0 {
		return content.ErrInvalid.New("invalid notice timing")
	}
	data := view.Data(ctx)
	if ui.initialized && ui.previous.Campaign != data.Progress.Campaign {
		ui.captions, ui.captionSource = nil, nil
	}
	captionData := data
	switch data.State {
	case session.StateActive:
	case session.StatePause, session.StateLedger:
		// A paused scene still publishes its current line. Only gameplay
		// alerts belong in the queue while the scene is suspended.
		captionData.Texts = slices.DeleteFunc(slices.Clone(data.Texts), func(cue session.TextView) bool {
			return cue.Kind == content.UnitCaption && !warningCaption(string(cue.ID))
		})
	default:
		// Scene prose has its own panel; only external sound cues enter the
		// timed queue while that panel or a recovery screen is open.
		captionData.Texts = nil
	}
	captionData.Texts = append(slices.Clone(captionData.Texts), ui.pendingCaptions...)
	ui.pendingCaptions = nil
	if err = ui.advanceCaptions(ctx, captionData, elapsed); err != nil {
		return err
	}
	if data.State == session.StateActive {
		// Overflowing HUD panels cycle without changing gameplay or text size.
		ui.activeElapsed += elapsed % (6 * time.Second)
		ui.activePage = (ui.activePage + int((elapsed/(6*time.Second))%1024)) % 1024
		if ui.activeElapsed >= 6*time.Second {
			ui.activeElapsed -= 6 * time.Second
			ui.activePage = (ui.activePage + 1) % 1024
		}
	}
	if data.State == session.StateActive && len(ui.notices) > 0 {
		ui.notices[0].remaining -= elapsed
		if ui.notices[0].remaining <= 0 {
			if ui.notices[0].page+1 < ui.notices[0].pages {
				ui.notices[0].page++
				ui.notices[0].remaining = 6 * time.Second
			} else {
				ui.notices = ui.notices[1:]
			}
		}
	}
	acknowledged := false
	for _, event := range data.Events {
		if event.Durable && event.Kind == "saved" && event.Revision == data.Progress.Revision {
			acknowledged = true
		}
	}
	if ui.initialized && ui.previous.Campaign != "" && ui.previous.Campaign == data.Progress.Campaign && data.Progress.Revision > ui.previous.Revision && acknowledged {
		if err = ui.enqueueProgress(ctx, ui.previous, data.Progress); err != nil {
			return err
		}
	}
	if ui.initialized && ui.previous.Campaign != data.Progress.Campaign {
		ui.notices = nil
	}
	ui.initialized = true
	ui.previous = data.Progress
	text, err := ui.recoveryNotice(ctx, data)
	if err != nil {
		return err
	}
	if text != "" && text != ui.lastNotice {
		ui.notices = append(ui.notices, notice{text: text, remaining: 6 * time.Second})
	}
	ui.lastNotice = text
	return nil
}

func (ui *Interface) enqueueProgress(ctx context.Context, before, after session.ProgressView) (err error) {
	defer mon.Task()(&ctx)(&err)
	known := make(map[content.DeedID]bool, len(before.Receipts))
	for _, receipt := range before.Receipts {
		known[receipt.Deed] = true
	}
	for _, receipt := range after.Receipts {
		if known[receipt.Deed] {
			continue
		}
		heading, err := ui.text(ctx, "TXT-RECEIPT-HEADING", nil)
		if err != nil {
			return err
		}
		detail, err := ui.text(ctx, "TXT-RECEIPT-DETAIL", map[string]string{"service": receipt.Title, "count": fmt.Sprint(after.Credits)})
		if err != nil {
			return err
		}
		ui.notices = append(ui.notices, notice{text: heading + "\n" + detail, remaining: 6 * time.Second})
	}
	return nil
}

// SetFocus selects a row after the desktop's pointer hit test.
func (ui *Interface) SetFocus(screen Screen, index int) bool {
	if ui == nil || screen.blocksInput() || index < 0 || index >= len(screen.Items) {
		return false
	}
	ui.focus, ui.detailPage = index, 0
	return true
}

func (ui *Interface) hit(row LayoutRow, pointer input.Point) bool {
	height := 30 * float64(ui.values.Interface.TextSize) / 100
	return pointer.X >= row.X && pointer.X < row.X+row.Width && pointer.Y >= row.Y && pointer.Y < row.Y+height
}

// Navigate translates sampled keyboard, controller and pointer edges into at
// most one selection. Confirmation is emitted on release so Resume observes
// the session's release-before-resume safety rule.
func (ui *Interface) Navigate(ctx context.Context, view session.FrameView, command session.FrameCommand, pointer input.Point, measure func(string, float64) float64) (_ session.FrameCommand, err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil {
		return session.FrameCommand{}, content.ErrInvalid.New("missing interface")
	}
	frame := command.Data(ctx)
	screen, err := ui.Plan(ctx, view)
	if err != nil {
		return session.FrameCommand{}, err
	}
	if screen.blocksInput() {
		ui.armedKey = ""
		frame.Selections = nil
		return session.NewFrameCommand(ctx, frame)
	}
	modal := ui.nativeRecovery.Kind != RecoveryNone || (ui.section != "" && screen.state != session.StateLedger) || view.Data(ctx).Confirmation != "" || (view.Data(ctx).State == session.StateTitle && !ui.adultSeen)
	if frame.Focus == session.FocusLost {
		ui.armedKey = ""
		ui.navigation.binding = 0
		return command, nil
	}
	for _, device := range frame.Devices {
		if device.Device == settings.Controller && device.Active && !device.Connected {
			ui.armedKey = ""
			ui.navigation.binding = 0
			return command, nil
		}
	}
	if ui.armedKey != "" && ui.armedKey != ui.key {
		ui.armedKey = ""
	}
	moved := ui.navigation.pointer != pointer && ui.navigation.pointerKey == ui.key
	ui.navigation.pointer, ui.navigation.pointerKey = pointer, ui.key
	if ui.navigation.binding != 0 && ui.nativeRecovery.Kind == RecoveryNone && !screen.confirmation {
		cancel := false
		if slices.Contains(frame.Edges, session.ActionEdge{Action: settings.MenuSelect, Kind: session.Pressed}) {
			rows, layoutErr := ui.MenuLayout(ctx, screen, measure)
			if layoutErr != nil {
				return session.FrameCommand{}, layoutErr
			}
			for _, row := range rows {
				if row.ItemIndex == 0 && ui.hit(row, pointer) {
					cancel = true
				}
			}
		}
		if cancel {
			ui.navigation.binding = 0
		} else {
			ui.captureBinding(ctx, frame)
		}
		frame.Edges = withoutShortcuts(frame.Edges)
		frame.Selections = nil
		return session.NewFrameCommand(ctx, frame)
	}
	var pointerRows []LayoutRow
	click := slices.Contains(frame.Edges, session.ActionEdge{Action: settings.MenuSelect, Kind: session.Pressed})
	release := ui.armedAction == settings.MenuSelect && ui.armedKey != "" && slices.Contains(frame.Edges, session.ActionEdge{Action: settings.MenuSelect, Kind: session.Released})
	if pointer.X >= 0 && pointer.Y >= 0 && len(screen.Items) > 0 && (click || release || (moved && ui.armedKey == "" && ui.sampler.MenuWheel() == 0)) {
		pointerRows, err = ui.MenuLayout(ctx, screen, measure)
		if err != nil {
			ui.armedKey = ""
			return command, err
		}
		if moved && !click && !release {
			for _, row := range pointerRows {
				if row.ItemIndex >= 0 && row.ItemIndex != ui.focus && ui.hit(row, pointer) {
					ui.SetFocus(screen, row.ItemIndex)
					break
				}
			}
		}
	} else if screen.panel == "" && len(screen.Items) > 1 && ui.armedKey == "" {
		if delta := ui.sampler.MenuWheel(); delta != 0 {
			ui.MoveFocus(screen, delta)
		}
	}
	for _, edge := range frame.Edges {
		if edge.Kind == session.Pressed {
			switch edge.Action {
			case settings.MenuUp:
				ui.MoveFocus(screen, -1)
			case settings.MenuDown:
				ui.MoveFocus(screen, 1)
			case settings.MenuLeft, settings.MenuRight:
				delta := 1
				if edge.Action == settings.MenuLeft {
					delta = -1
				}
				if screen.panel == panelComparison {
					rows, layoutErr := ui.MenuLayout(ctx, screen, measure)
					if layoutErr != nil {
						return command, layoutErr
					}
					if ui.moveReadingCard(rows, delta) {
						continue
					}
				}
				ui.ScrollDetails(delta)
			case settings.MenuBack:
				ui.armedKey = ""
				if ui.nativeRecovery.Kind != RecoveryNone {
					continue
				}
				switch {
				case screen.confirmation:
					frame.Selections = []session.MenuSelection{{Action: "cancel"}}
				case screen.state == session.StateLedger:
					frame.Selections = []session.MenuSelection{{Action: "close_ledger"}}
				case ui.section != "":
					ui.back(screen)
				case screen.state == session.StatePause:
					if ui.sampler.CanResume() && !frame.ResumeBlocked {
						frame.Selections = []session.MenuSelection{{Action: "resume"}}
					}
				}
				if modal || screen.state == session.StateLedger || screen.state == session.StatePause {
					frame.Edges = withoutShortcuts(frame.Edges)
					return session.NewFrameCommand(ctx, frame)
				}
			case settings.MenuSelect:
				for _, row := range pointerRows {
					if !ui.hit(row, pointer) {
						continue
					}
					if screen.panel == panelComparison && row.paperCard != 0 {
						ui.readingCard = row.paperCard
						break
					}
					if row.ItemIndex == -2 {
						if row.LastPage {
							ui.detailPage = 0
						} else {
							ui.ScrollDetails(1)
						}
						break
					}
					if row.ItemIndex == -3 || row.ItemIndex == -4 {
						delta := -1
						if row.ItemIndex == -4 {
							delta = 1
						}
						ui.MoveFocus(screen, delta)
						break
					}
					if row.ItemIndex >= 0 {
						ui.SetFocus(screen, row.ItemIndex)
						ui.armedKey, ui.armedIndex, ui.armedAction = ui.key, row.ItemIndex, edge.Action
						break
					}
				}
			case settings.MenuConfirm:
				if len(screen.Items) > 0 {
					ui.armedKey, ui.armedIndex, ui.armedAction = ui.key, ui.focus, edge.Action
				}
			}
		} else if edge.Kind == session.Released && ui.armedKey == ui.key && ui.armedAction == edge.Action {
			ui.armedKey = ""
			if edge.Action == settings.MenuSelect && !slices.ContainsFunc(pointerRows, func(row LayoutRow) bool {
				return row.ItemIndex == ui.armedIndex && ui.hit(row, pointer)
			}) {
				continue
			}
			ui.focus = ui.armedIndex
			selection, ok := ui.activate(ctx, screen)
			if ok {
				frame.Selections = append(frame.Selections, selection)
			}
			break
		}
	}
	if modal {
		frame.Edges = withoutShortcuts(frame.Edges)
	}
	if len(frame.Selections) > 1 {
		return session.FrameCommand{}, session.InvalidAction
	}
	return session.NewFrameCommand(ctx, frame)
}

// moveReadingCard moves within the visible page; at its edges the caller pages.
func (ui *Interface) moveReadingCard(rows []LayoutRow, delta int) bool {
	var previous, current int
	for _, row := range rows {
		if row.paperCard == 0 {
			continue
		}
		if row.Focused {
			current = row.paperCard
			if delta < 0 && previous != 0 {
				ui.readingCard = previous
				return true
			}
		}
		if delta > 0 && current != 0 && row.paperCard != current {
			ui.readingCard = row.paperCard
			return true
		}
		previous = row.paperCard
	}
	ui.readingCard = 0
	return false
}

// LayoutRow is one logical-pixel text row. ItemIndex is -1 for information,
// -2 for details paging, -3/-4 for previous/next choice, or a menu index.
type LayoutRow struct {
	Text        string
	X, Y, Width float64
	ItemIndex   int
	Focused     bool
	LastPage    bool
	TextSize    float64 // Logical pixels; zero uses the player's menu text size.
	style       rowStyle
	paperCard   int // Groups the visible lines of each paper card.
}

// ScrollDetails changes the page of long information or the focused item.
func (ui *Interface) ScrollDetails(delta int) {
	if ui != nil {
		ui.detailPage = max(0, ui.detailPage+delta)
	}
}

// MenuLayout returns the visible rows and hit targets for a menu. The
// callback measures at the given logical text size.
func (ui *Interface) MenuLayout(ctx context.Context, screen Screen, measure func(string, float64) float64) (_ []LayoutRow, err error) {
	defer mon.Task()(&ctx)(&err)
	rows, err := ui.menuRows(ctx, screen, measure)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrScreenLayout, err)
	}
	if screen.panel == "" && len(screen.tickets) == 0 && !screen.rootMenu() && !screen.recoveryMark && screen.Warning == "" && len(screen.Captions) == 0 {
		// Move the hit targets with the text, including pointer navigation.
		column := screen.menuColumn()
		bottom := float64(column.Y)
		for _, row := range rows {
			bottom = max(bottom, row.Y+max(row.TextSize, 24*float64(ui.values.Interface.TextSize)/100)*1.25)
		}
		offset := max(0, (float64(column.Y+column.Height)-bottom)/2)
		for i := range rows {
			rows[i].Y += offset
		}
	}
	if screen.Saving != "" {
		const noticeSize, noticeWidth = 16, 166
		if measure(screen.Saving, noticeSize) > noticeWidth {
			return nil, fmt.Errorf("%w: save notice exceeds corner width", ErrScreenLayout)
		}
		rows = append(rows, LayoutRow{Text: screen.Saving, X: 1090, Y: 696, Width: noticeWidth, ItemIndex: -1, TextSize: noticeSize, style: rowSaving})
	}
	return rows, nil
}

func (ui *Interface) menuRows(ctx context.Context, screen Screen, measure func(string, float64) float64) (_ []LayoutRow, err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil || measure == nil {
		return nil, content.ErrInvalid.New("missing layout input")
	}
	if screen.panel != "" {
		return ui.panelLayout(ctx, screen, measure)
	}
	size := 24 * float64(ui.values.Interface.TextSize) / 100
	step := size * 1.25
	wrap := func(text string, width float64) ([]string, error) {
		return wrapText(text, width, func(value string) float64 { return measure(value, size) })
	}
	rows, y, err := ui.menuCaptionRows(ctx, screen, measure)
	if err != nil {
		return nil, err
	}
	if screen.Warning != "" {
		lines, wrapErr := wrap(screen.Warning, 560)
		if wrapErr != nil {
			return nil, wrapErr
		}
		for _, line := range lines {
			rows = append(rows, LayoutRow{Text: line, X: 360, Y: y, Width: 560, ItemIndex: -1, style: rowWarning})
			y += step
		}
	}
	column := screen.menuColumn()
	y = max(float64(column.Y)+16, y+16)
	x, width := float64(column.X)+24, float64(column.Width)-48
	lines := screen.Lines
	if screen.titleMenu() && len(lines) > 0 {
		y = max(y, 324)
		lines = lines[1:]
	} else if len(lines) > 0 && (screen.pauseMenu() || screen.section == "settings" || screen.section == "journal" || screen.section == "evidence" || screen.state == session.StateLedger || screen.state == session.StateEnd) && !screen.confirmation {
		headingSize := size * 1.25
		heading, wrapErr := wrapText(lines[0], width, func(text string) float64 { return measure(text, headingSize) })
		if wrapErr != nil {
			return nil, wrapErr
		}
		for _, text := range heading {
			rows = append(rows, LayoutRow{Text: text, X: x, Y: y, Width: width, ItemIndex: -1, TextSize: headingSize, style: rowHeading})
			y += headingSize * 1.25
		}
		y += 12
		lines = lines[1:]
	}
	budget := int((float64(column.Y+column.Height) - 8 - y) / step)
	if budget < 2 {
		return nil, content.ErrInvalid.New("warning leaves no room for menu")
	}
	var details []LayoutRow
	if len(screen.tickets) > 0 {
		return ui.ledgerRows(screen, rows, y, step, wrap)
	}
	for _, text := range lines {
		wrapped, wrapErr := wrap(text, width)
		if wrapErr != nil {
			return nil, wrapErr
		}
		for _, line := range wrapped {
			detail := LayoutRow{Text: line, ItemIndex: -1}
			details = append(details, detail)
		}
	}
	items := make([][]string, len(screen.Items))
	if len(items) > 0 && (screen.Focus < 0 || screen.Focus >= len(items)) {
		return nil, content.ErrInvalid.New("invalid menu focus")
	}
	itemRows := 0
	for i, item := range screen.Items {
		label := item.Label
		if item.DisabledReason != "" {
			label += " — " + item.DisabledReason
		}
		items[i], err = wrap(label, width)
		if err != nil {
			return nil, err
		}
		itemRows += len(items[i])
	}

	// Leave room for paging and for pointer navigation independently of
	// the number of choices that can fit in the viewport.
	if itemRows+len(details) <= budget {
		for _, row := range details {
			row.X, row.Y, row.Width = x, y, width
			rows = append(rows, row)
			y += step
		}
		gap := min(20.0, (float64(column.Y+column.Height)-8-y-float64(itemRows)*step)/float64(len(items)+1))
		y += gap
		for i, item := range items {
			for _, text := range item {
				rows = append(rows, LayoutRow{Text: text, X: x, Y: y, Width: width, ItemIndex: i, Focused: i == screen.Focus, style: rowChoice})
				y += step
			}
			y += gap
		}
		return rows, nil
	}
	budget--
	arrows := len(items) > 1 && itemRows+len(details) > budget
	if arrows {
		budget--
	}
	if budget < 1 || (budget < 2 && len(details) > 0 && len(items) > 0) {
		return nil, content.ErrInvalid.New("warning leaves no room for menu navigation")
	}
	detailCap := min(len(details), budget)
	if len(items) > 0 && itemRows+detailCap > budget {
		detailCap = min(detailCap, budget/2)
	}
	itemCap := budget - detailCap
	pagesFor := func(lines, capacity int) int {
		if lines == 0 {
			return 1
		}
		return (lines-1)/capacity + 1
	}
	detailPages, itemPages := pagesFor(len(details), detailCap), 1
	if len(items) > 0 {
		itemPages = pagesFor(len(items[screen.Focus]), itemCap)
	}
	pages := max(detailPages, itemPages)
	page := min(ui.detailPage, pages-1)
	add := func(row LayoutRow) {
		row.X, row.Y, row.Width = x, y, width
		rows = append(rows, row)
		y += step
	}
	start := min(page, detailPages-1) * detailCap
	for _, line := range details[start:min(len(details), start+detailCap)] {
		add(line)
	}
	if len(items) > 0 {
		// Move the window only as far as necessary to fit the focused item.
		// A choice taller than the window uses the same paging as the prose.
		first := min(ui.menuStart, screen.Focus)
		if itemRows <= itemCap {
			first = 0
		}
		needed := min(len(items[screen.Focus]), itemCap)
		for i := first; i < screen.Focus; i++ {
			needed += len(items[i])
		}
		for needed > itemCap && first < screen.Focus {
			needed -= len(items[first])
			first++
		}
		ui.menuStart = first
		remaining := itemCap
		for i := first; i < len(items); i++ {
			lines := items[i]
			if i == screen.Focus && itemPages > 1 {
				start := min(page, itemPages-1) * itemCap
				lines = lines[start:min(len(lines), start+itemCap)]
			}
			if len(lines) > remaining {
				break
			}
			for _, line := range lines {
				add(LayoutRow{Text: line, ItemIndex: i, Focused: i == screen.Focus})
			}
			remaining -= len(lines)
		}
	}
	if arrows {
		const gutter = 20
		half := (width - gutter) / 2
		rows = append(rows,
			LayoutRow{Text: "Previous", X: x, Y: y, Width: half, ItemIndex: -3},
			LayoutRow{Text: "Next", X: x + half + gutter, Y: y, Width: half, ItemIndex: -4},
		)
		y += step
	}
	if pages > 1 {
		add(LayoutRow{Text: fmt.Sprintf("Page %d/%d — next", page+1, pages), ItemIndex: -2})
		rows[len(rows)-1].LastPage = page == pages-1
	}
	return rows, nil
}

// ActiveLayout plans all live panels in logical pixels before native drawing.
// Long panels cycle through pages on the active presentation clock; warning
// text is never displaced by a caption or a notice.
func (ui *Interface) ActiveLayout(ctx context.Context, screen Screen, left, right []string, measure func(string, float64) float64) (_ []LayoutRow, err error) {
	defer mon.Task()(&ctx)(&err)

	return ui.activeLayout(ctx, screen, "", left, right, measure)
}

func (ui *Interface) activeLayout(ctx context.Context, screen Screen, health string, left, right []string, measure func(string, float64) float64) (_ []LayoutRow, err error) {
	defer mon.Task()(&ctx)(&err)
	if ui == nil || measure == nil {
		return nil, content.ErrInvalid.New("missing active layout input")
	}
	size := 24 * float64(ui.values.Interface.TextSize) / 100
	step := size * 1.25
	wrap := func(texts []string, width float64) ([]string, error) {
		var result []string
		for _, text := range texts {
			lines, wrapErr := wrapText(text, width, func(value string) float64 { return measure(value, size) })
			if wrapErr != nil {
				return nil, wrapErr
			}
			result = append(result, lines...)
		}
		return result, nil
	}
	var rows []LayoutRow
	addPage := func(lines []string, x, y, width float64, capacity int) {
		if capacity <= 0 || len(lines) == 0 {
			return
		}
		pages := (len(lines) + capacity - 1) / capacity
		start := (ui.activePage % pages) * capacity
		for _, line := range lines[start:min(len(lines), start+capacity)] {
			rows = append(rows, LayoutRow{Text: line, X: x, Y: y, Width: width, ItemIndex: -1})
			y += step
		}
	}
	captionCap := min(6, int(216/step))
	captionLines, err := ui.captionLines(ctx, screen, 560, captionCap, measure)
	if err != nil {
		return nil, err
	}
	captionCount := len(captionLines)
	captionY := 696 - float64(captionCount)*step
	for i, line := range captionLines {
		rows = append(rows, LayoutRow{Text: line, X: 360, Y: captionY + float64(i)*step, Width: 560, ItemIndex: -1, style: rowCaption})
	}
	warning, err := wrap([]string{screen.Warning}, 560)
	if err != nil {
		return nil, err
	}
	if screen.Warning == "" {
		warning = nil
	}
	centerEnd := 696.0
	if captionCount > 0 {
		centerEnd = captionY - 8
	}
	if 24+float64(len(warning))*step > centerEnd {
		return nil, content.ErrInvalid.New("hazard warning exceeds active panel")
	}
	for i, line := range warning {
		rows = append(rows, LayoutRow{Text: line, X: 360, Y: 24 + float64(i)*step, Width: 560, ItemIndex: -1})
	}
	boss, err := wrap(screen.Boss, 560)
	if err != nil {
		return nil, err
	}
	bossY := 24 + float64(len(warning))*step
	if screen.bossStatus.MaximumHealth > 0 && bossY+2*step <= centerEnd {
		rows = append(rows, LayoutRow{X: 360, Y: bossY, Width: 560, ItemIndex: -1, style: rowBossBar})
		bossY += step
	}
	addPage(boss, 360, bossY, 560, int((centerEnd-bossY)/step))
	leftLines, err := wrap(left, 270)
	if err != nil {
		return nil, err
	}
	rightLines, err := wrap(right, 300)
	if err != nil {
		return nil, err
	}
	capacity := int((696 - 24) / step)
	var noticeLines []string
	if screen.Notice != "" {
		noticeLines, err = wrap([]string{screen.Notice}, 300)
		if err != nil {
			return nil, err
		}
		// Reserve the lower right panel for the notice independently of the
		// objective's global page. Long notices have their own six-second pages.
		noticeCap := capacity - min(2, len(rightLines))
		if noticeCap <= 0 {
			return nil, content.ErrInvalid.New("notice leaves no room in active panel")
		}
		pages := max(1, (len(noticeLines)+noticeCap-1)/noticeCap)
		page := 0
		if len(ui.notices) > 0 && ui.notices[0].text == screen.Notice {
			notice := &ui.notices[0]
			if notice.size != ui.values.Interface.TextSize || notice.pages != pages {
				notice.page, notice.remaining = 0, 6*time.Second
				notice.size, notice.pages = ui.values.Interface.TextSize, pages
			}
			page = notice.page
		}
		start := page * noticeCap
		noticeLines = noticeLines[start:min(len(noticeLines), start+noticeCap)]
	}
	addSide := func(lines []string, x, width float64, available int) {
		// Health and credit/debt remain visible even when supporting details
		// need several pages at the largest text size.
		pinned := min(2, len(lines), available)
		for i, line := range lines[:pinned] {
			rows = append(rows, LayoutRow{Text: line, X: x, Y: 24 + float64(i)*step, Width: width, ItemIndex: -1})
		}
		addPage(lines[pinned:], x, hudTop+float64(pinned)*step, width, available-pinned)
	}
	if health == "" {
		addSide(leftLines, hudLeft, 270, capacity)
	} else {
		healthLines, wrapErr := wrap([]string{health}, 270)
		if wrapErr != nil {
			return nil, wrapErr
		}
		barY := hudTop + float64(len(healthLines))*step
		start := barY + step + hudPictureBand
		if start > 696 {
			return nil, content.ErrInvalid.New("health group exceeds active panel")
		}
		addPage(healthLines, hudLeft, hudTop, 270, len(healthLines))
		rows = append(rows, LayoutRow{X: hudLeft, Y: barY, Width: 270, ItemIndex: -1, style: rowHUD})
		addPage(leftLines, hudLeft, start, 270, int((696-start)/step))
	}
	addSide(rightLines, 948, 300, capacity-len(noticeLines))
	for i, line := range noticeLines {
		rows = append(rows, LayoutRow{Text: line, X: 948, Y: 24 + float64(capacity-len(noticeLines)+i)*step, Width: 300, ItemIndex: -1})
	}
	return rows, nil
}

// drawInterface uses the cache-owned face at the final viewport resolution.
// Proxy fonts use equivalent punctuation; accepted fonts retain Unicode glyphs.
func (renderer *Renderer) drawInterface(ctx context.Context, view session.FrameView, viewport input.Viewport) (err error) {
	defer mon.Task()(&ctx)(&err)
	screen, err := renderer.interfaceUI.Plan(ctx, view)
	if err != nil {
		return err
	}
	return renderer.drawScreen(ctx, viewport, screen, view.Data(ctx))
}

func (renderer *Renderer) drawScreen(ctx context.Context, viewport input.Viewport, screen Screen, data session.FrameViewData) error {
	return renderer.drawScreenWithLabels(ctx, viewport, screen, data, nil)
}

func (renderer *Renderer) drawScreenWithLabels(ctx context.Context, viewport input.Viewport, screen Screen, data session.FrameViewData, labels []markerLabel) (err error) {
	defer mon.Task()(&ctx)(&err)

	ui := renderer.interfaceUI
	graphics := renderer.graphics
	font, err := renderer.cache.Font(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		return err
	}
	fontStatus, err := renderer.cache.Status(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		return err
	}
	if font.Texture.ID == 0 || font.CharsCount <= 0 {
		return content.ErrInvalid.New("FONT-NOTO-REGULAR: invalid font")
	}
	active := screen.state == session.StateActive && ui.nativeRecovery.Kind == RecoveryNone
	scale := float32(viewport.Width / LogicalWidth)
	size := float32(24) * float32(ui.values.Interface.TextSize) / 100 * scale
	spacing := scale
	measure := func(text string, logicalSize float64) float64 {
		return float64(graphics.measure(font, proxyFontText(text, fontStatus == content.AssetProxy), float32(logicalSize)*scale, spacing).X / scale)
	}
	var rows []interfaceRow
	add := func(line LayoutRow, x, y float32) error {
		text := line.Text
		if !active && line.style == rowPlain {
			line.style = rowBody
			if line.ItemIndex != -1 {
				line.style = rowChoice
			}
		}
		width := float32(line.Width) * scale
		textSize := size
		if line.TextSize > 0 {
			textSize = float32(line.TextSize) * scale
		}
		text = proxyFontText(text, fontStatus == content.AssetProxy)
		for _, r := range text {
			if r != '?' && r != '\n' && graphics.glyph(font, r) == graphics.glyph(font, '?') {
				return content.ErrInvalid.New("FONT-NOTO-REGULAR: missing glyph U+%04X", r)
			}
		}
		measure := func(s string) float64 { return float64(graphics.measure(font, s, textSize, spacing).X) }
		lines, wrapErr := wrapText(text, float64(width), measure)
		if wrapErr != nil {
			return fmt.Errorf("%w: %w", ErrScreenLayout, wrapErr)
		}
		disabled := line.ItemIndex >= 0 && line.ItemIndex < len(screen.Items) && screen.Items[line.ItemIndex].DisabledReason != ""
		for _, textLine := range lines {
			rows = append(rows, interfaceRow{
				text: textLine, x: x, y: y, width: width, size: textSize, style: line.style, paperCard: line.paperCard,
				focused: line.Focused, inactive: disabled || (screen.blocksInput() && line.ItemIndex != -1),
			})
			y += textSize * 1.25
		}
		return nil
	}
	x := float32(viewport.X)
	y := float32(viewport.Y)
	var healthBarY, bossBarY float32
	if active {
		left, right, hudErr := ui.hudText(ctx, data)
		if hudErr != nil {
			return hudErr
		}
		if len(left) == 0 {
			return content.ErrInvalid.New("missing health readout")
		}
		layout, layoutErr := ui.activeLayout(ctx, screen, left[0], left[1:], right, measure)
		if layoutErr != nil {
			return fmt.Errorf("%w: %w", ErrScreenLayout, layoutErr)
		}
		for _, line := range layout {
			if line.style == rowHUD {
				healthBarY = float32(line.Y)
				continue
			}
			if line.style == rowBossBar {
				bossBarY = float32(line.Y)
				continue
			}
			if err = add(line, x+float32(line.X)*scale, y+float32(line.Y)*scale); err != nil {
				return err
			}
		}
		if screen.Saving != "" {
			saving, layoutErr := ui.MenuLayout(ctx, Screen{Saving: screen.Saving}, measure)
			if layoutErr != nil {
				return layoutErr
			}
			for _, line := range saving {
				if err = add(line, x+float32(line.X)*scale, y+float32(line.Y)*scale); err != nil {
					return err
				}
			}
		}
	} else {
		layout, layoutErr := ui.MenuLayout(ctx, screen, measure)
		if layoutErr != nil {
			return layoutErr
		}
		for _, line := range layout {
			if err = add(line, x+float32(line.X)*scale, y+float32(line.Y)*scale); err != nil {
				return err
			}
		}
	}
	if active {
		var panels [2]rl.Rectangle
		if bossBarY > 0 {
			panels[1] = drawBossMeter(ctx, graphics, viewport, screen.bossStatus, bossBarY)
		}
		panels[0], err = renderer.drawHUDPictures(ctx, viewport, data.Player, healthBarY, size/scale)
		if err != nil {
			return err
		}
		if len(labels) > 0 {
			drawWorldMarkerLabels(ctx, graphics, viewport, font, panels[:], rows, labels, scale)
		}
	} else if err = renderer.drawMenuSurfaces(ctx, viewport, screen, rows, data.World.Tick); err != nil {
		return err
	}
	drawInterfaceRows(ctx, graphics, rows, font, scale, ui.values.Interface.CaptionOpacity, ui.values.Accessibility.HighContrast)
	return nil
}
