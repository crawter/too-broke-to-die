// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"strconv"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

const bossBarSegments = 20

// hudText contains only live combat values and acknowledged progression.
func (ui *Interface) hudText(ctx context.Context, data session.FrameViewData) (left, right []string, err error) {
	defer mon.Task()(&ctx)(&err)
	add := func(target *[]string, id string, values map[string]string) error {
		text, textErr := ui.text(ctx, id, values)
		if textErr == nil {
			*target = append(*target, text)
		}
		return textErr
	}
	if err = add(&left, "TXT-HUD-HEALTH", map[string]string{"count": strconv.Itoa(data.Player.Health)}); err != nil {
		return nil, nil, err
	}
	bar := "["
	for i := 0; i < 10; i++ {
		if data.Player.Health > i*10 {
			bar += "#"
		} else {
			bar += "-"
		}
	}
	left = append(left, bar+"]")
	for i, id := range []string{"TXT-CTRL-LARM", "TXT-CTRL-RARM", "TXT-CTRL-LLEG", "TXT-CTRL-RLEG"} {
		name, nameErr := ui.text(ctx, id, nil)
		if nameErr != nil {
			return nil, nil, nameErr
		}
		marker := "[+] "
		if !data.Player.Limbs[i] {
			marker = "[X] "
		}
		left = append(left, marker+name)
	}
	if !data.Player.Limbs[2] && !data.Player.Limbs[3] {
		if err = add(&left, "TXT-HUD-NO-LEGS", nil); err != nil {
			return nil, nil, err
		}
	}
	if !data.Player.Limbs[0] && !data.Player.Limbs[1] {
		if err = add(&left, "TXT-HUD-NO-ARMS", nil); err != nil {
			return nil, nil, err
		}
	}
	if data.Player.Health < 25 {
		if err = add(&left, "TXT-HUD-LOW", nil); err != nil {
			return nil, nil, err
		}
	}
	if data.Player.SelectedPayload == "feces" {
		if err = add(&left, "TXT-HUD-FECES", map[string]string{"count": strconv.Itoa(data.Player.Feces)}); err != nil {
			return nil, nil, err
		}
	} else {
		id := map[string]string{"LIM-LA": "TXT-CTRL-LARM", "LIM-RA": "TXT-CTRL-RARM", "LIM-LL": "TXT-CTRL-LLEG", "LIM-RL": "TXT-CTRL-RLEG"}[data.Player.SelectedPayload]
		if id != "" {
			if err = add(&left, id, nil); err != nil {
				return nil, nil, err
			}
		}
	}
	if data.Player.Channel != "" {
		if data.Player.Channel == "remove" {
			if err = add(&left, "TXT-HUD-CHANNEL-COST", nil); err != nil {
				return nil, nil, err
			}
		}
		labels := map[string]string{"remove": "TXT-CTRL-REMOVE", "replace": "TXT-CTRL-INTERACT", "regenerate": "TXT-CTRL-REGEN", "interact": "TXT-CTRL-INTERACT", "refill": "TXT-REASON-REFILL"}
		if id := labels[data.Player.Channel]; id != "" {
			if err = add(&left, id, nil); err != nil {
				return nil, nil, err
			}
		}
		left = append(left, strconv.Itoa(int(data.Player.ChannelProgress*100))+"%")
	}
	pips := ""
	for i := 0; i < 5; i++ {
		if i < data.Player.Feces {
			pips += "[o]"
		} else {
			pips += "[ ]"
		}
	}
	left = append(left, pips)
	if id := map[string]string{"LIM-LA": "TXT-CTRL-LARM", "LIM-RA": "TXT-CTRL-RARM", "LIM-LL": "TXT-CTRL-LLEG", "LIM-RL": "TXT-CTRL-RLEG"}[data.Player.SelectedSocket]; id != "" {
		selected, textErr := ui.text(ctx, id, nil)
		if textErr != nil {
			return nil, nil, textErr
		}
		left = append(left, "> "+selected)
	}
	if id := map[string]string{"remove": "TXT-CTRL-REMOVE", "interact": "TXT-CTRL-INTERACT", "melee": "TXT-CTRL-MELEE", "throw": "TXT-CTRL-THROW"}[data.Player.Action]; id != "" {
		if err = add(&left, id, nil); err != nil {
			return nil, nil, err
		}
	}
	refusal, err := ui.refusal(ctx, data.Player)
	if err != nil {
		return nil, nil, err
	}
	if refusal != "" {
		left = append(left, refusal)
	}
	if err = add(&right, "TXT-HUD-CREDIT", map[string]string{"count": strconv.Itoa(data.Progress.Credits)}); err != nil {
		return nil, nil, err
	}
	saveID := map[session.SaveIndicator]string{session.SavePending: "TXT-SAVE-PENDING", session.SaveConfirmed: "TXT-SAVE-OK", session.SaveError: "TXT-SAVE-ERROR"}[data.Save]
	if saveID != "" {
		text, textErr := ui.text(ctx, saveID, nil)
		if textErr != nil {
			return nil, nil, textErr
		}
		icon := map[session.SaveIndicator]string{session.SavePending: "[||] ", session.SaveConfirmed: "[v] ", session.SaveError: "[X] "}[data.Save]
		right = append(right, icon+text)
	}
	title, objective, err := ui.trackedObjective(ctx, data)
	if err != nil {
		return nil, nil, err
	}
	if title != "" {
		if err = add(&right, "TXT-HUD-OBJECTIVE", map[string]string{"service": title, "action": objective}); err != nil {
			return nil, nil, err
		}
	}
	if title == "" && data.ObjectiveKey != "" {
		objectiveText, textErr := ui.text(ctx, string(data.ObjectiveKey), nil)
		if textErr != nil {
			return nil, nil, textErr
		}
		right = append(right, objectiveText)
	}
	if ui.levels != nil {
		hint, hintErr := ui.levelActionHint(ctx, data)
		if hintErr != nil {
			return nil, nil, hintErr
		}
		if hint != "" {
			right = append(right, hint)
		}
	}
	return left, right, nil
}

// hudExtras resolves boss and sound-caption identities without relying on color.
func (ui *Interface) hudExtras(ctx context.Context, data session.FrameViewData) (boss, captions []string, err error) {
	defer mon.Task()(&ctx)(&err)
	if data.Boss.ID != "" {
		var id string
		for _, spec := range ui.levels.Bosses {
			if spec.ID == data.Boss.ID {
				id = string(spec.Name)
			}
		}
		if id == "" || data.Boss.MaximumHealth <= 0 || data.Boss.Health < 0 || data.Boss.Health > data.Boss.MaximumHealth {
			return nil, nil, content.ErrInvalid.New("invalid boss status")
		}
		name, textErr := ui.text(ctx, id, nil)
		if textErr != nil {
			return nil, nil, textErr
		}
		phase, textErr := ui.text(ctx, "TXT-HUD-PHASE", map[string]string{"count": strconv.Itoa(data.Boss.Phase)})
		if textErr != nil {
			return nil, nil, textErr
		}
		statusID := "TXT-BOSS-EXPOSED"
		if data.Boss.Protected {
			statusID = "TXT-BOSS-PROTECTION"
		}
		status, textErr := ui.text(ctx, statusID, nil)
		if textErr != nil {
			return nil, nil, textErr
		}
		thresholds := make([]string, 0, len(data.Boss.Thresholds))
		previous := data.Boss.MaximumHealth
		for _, threshold := range data.Boss.Thresholds {
			if threshold <= 0 || threshold >= previous {
				return nil, nil, content.ErrInvalid.New("invalid boss threshold")
			}
			thresholds = append(thresholds, strconv.Itoa(threshold))
			previous = threshold
		}
		bar := "["
		for i := 0; i < bossBarSegments; i++ {
			mark := "-"
			if float64(data.Boss.Health)/float64(data.Boss.MaximumHealth) > float64(i)/bossBarSegments {
				mark = "#"
			}
			for _, threshold := range data.Boss.Thresholds {
				position := float64(threshold) / float64(data.Boss.MaximumHealth) * bossBarSegments
				if position >= float64(i) && position < float64(i+1) {
					mark = "|"
				}
			}
			bar += mark
		}
		boss = append(boss, name+" — "+phase+" — "+status, bar+"] "+strconv.Itoa(data.Boss.Health)+" / "+strconv.Itoa(data.Boss.MaximumHealth))
		if len(thresholds) > 0 {
			text, textErr := ui.text(ctx, "TXT-HUD-BOSS-THRESHOLDS", map[string]string{"values": strings.Join(thresholds, ", "), "maximum": strconv.Itoa(data.Boss.MaximumHealth)})
			if textErr != nil {
				return nil, nil, textErr
			}
			boss = append(boss, text)
		}
	}
	if !ui.values.Interface.SoundCaptions {
		return boss, nil, nil
	}
	for _, item := range data.Texts {
		if item.Kind != content.UnitCaption && !strings.HasPrefix(string(item.ID), "CAP-") {
			continue
		}
		text, textErr := ui.text(ctx, string(item.ID), nil)
		if textErr != nil {
			return nil, nil, textErr
		}
		if item.Perceiver != "" {
			text = characterName(item.Perceiver) + " perceives: " + text
		} else if item.Speaker != "" {
			text = characterName(item.Speaker) + ": " + text
		}
		if item.Direction != "" {
			directionID := map[string]string{"left": "CAP-LEFT", "right": "CAP-RIGHT", "above": "CAP-ABOVE", "near": "CAP-NEAR"}[item.Direction]
			if directionID == "" {
				return nil, nil, content.ErrInvalid.New("invalid caption direction")
			}
			direction, directionErr := ui.text(ctx, directionID, nil)
			if directionErr != nil {
				return nil, nil, directionErr
			}
			text, textErr = ui.text(ctx, "CAP-DIRECTION", map[string]string{"direction": direction, "sound": text})
			if textErr != nil {
				return nil, nil, textErr
			}
		}
		captions = append(captions, text)
	}
	return boss, captions, nil
}
