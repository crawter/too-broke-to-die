// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"strconv"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

const (
	bossBarSegments = 20
	healthSegments  = 10
	tallyPips       = 5
	hudTop          = 24
	hudLeft         = 28
	hudPictureBand  = 76
	hudRigInset     = 4
	hudTallyOffset  = 56
)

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
	if err = add(&left, "TXT-HUD-FECES", map[string]string{"count": strconv.Itoa(data.Player.Feces)}); err != nil {
		return nil, nil, err
	}
	if data.Player.SelectedPayload != "feces" {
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

func (renderer *Renderer) drawHUDPictures(ctx context.Context, view input.Viewport, player session.PlayerView, barY, size float32) (_ rl.Rectangle, err error) {
	defer mon.Task()(&ctx)(&err)

	graphics := renderer.graphics
	scale := float32(view.Width / LogicalWidth)
	step := size * 1.25
	panel := interfaceRect(view, rl.Rectangle{X: hudLeft - 4, Y: barY, Width: 278, Height: step + hudPictureBand})
	graphics.rectangle(panel, ink)
	for i := range healthSegments {
		segment := interfaceRect(view, rl.Rectangle{X: hudLeft + float32(i)*23, Y: barY + 8, Width: 20, Height: 12})
		if player.Health > i*10 {
			color := lamp
			if player.Health < 25 {
				color = danger
			}
			graphics.rectangle(segment, color)
		} else {
			graphics.outline(segment, scale, brass)
		}
	}

	bodyY := barY + step + 6
	if err = renderer.drawInterfaceSol(ctx, view, hudLeft+hudRigInset, bodyY, 1, player, true); err != nil {
		return rl.Rectangle{}, err
	}
	var tally rl.Texture2D
	if player.Feces > 0 {
		tally, err = renderer.interfacePicture(ctx, uiTallyPip)
		if err != nil {
			return rl.Rectangle{}, err
		}
	}
	for i := range tallyPips {
		pip := interfaceRect(view, rl.Rectangle{X: hudLeft + hudTallyOffset + float32(i)*26, Y: bodyY + 24, Width: 18, Height: 18})
		if i < player.Feces && tally.ID != 0 {
			drawPicture(graphics, view, tally, pip, pictureCentered, false, 0, rl.White)
		} else if i < player.Feces {
			graphics.circle(rl.Vector2{X: pip.X + pip.Width/2, Y: pip.Y + pip.Height/2}, pip.Width/3, lamp)
		} else {
			graphics.outline(pip, scale, brass)
		}
	}
	if player.SelectedPayload == "feces" {
		graphics.rectangle(interfaceRect(view, rl.Rectangle{X: hudLeft + hudTallyOffset, Y: bodyY + 47, Width: 122, Height: 2}), lamp)
	}
	return panel, nil
}

// drawInterfaceSol uses the same cut-outs and anatomical mask as the world.
// The small rig has a 36×64 envelope; title and HUD differ only by placement,
// scale and whether they expose interactive socket states.
func (renderer *Renderer) drawInterfaceSol(ctx context.Context, view input.Viewport, x, y, factor float32, player session.PlayerView, sockets bool) (err error) {
	defer mon.Task()(&ctx)(&err)

	core, err := renderer.interfacePicture(ctx, uiSolCore)
	if err != nil {
		return err
	}
	var arm, leg rl.Texture2D
	if player.Limbs[0] || player.Limbs[1] {
		arm, err = renderer.interfacePicture(ctx, uiSolArm)
		if err != nil {
			return err
		}
	}
	if player.Limbs[2] || player.Limbs[3] {
		leg, err = renderer.interfacePicture(ctx, uiSolLeg)
		if err != nil {
			return err
		}
	}

	const bodyWidth = 36
	rig := actorPictureRig(actorSol)
	textures := map[string]rl.Texture2D{string(uiSolCore): core, string(uiSolArm): arm, string(uiSolLeg): leg}
	actor := directedItem{actor: actorSol, facing: player.Facing, mask: player.Limbs, bounds: session.WorldRect{Width: bodyWidth}}
	parts, _ := rig.appendBody(nil, actor, rigPose{}, resolvedArt{id: string(uiSolCore)}, func(i int, _ rigPicture) (resolvedArt, rl.Color) {
		key := uiSolArm
		if i >= 2 {
			key = uiSolLeg
		}
		color := brass
		if textures[string(key)].ID != 0 {
			color = solLimbTint(false)
		}
		if player.RegrownLimbs[i] {
			color = solLimbTint(true)
		}
		return resolvedArt{id: string(key)}, color
	})
	fitPictureRigs(ctx, parts, textures)

	graphics := renderer.graphics
	place := func(rect rl.Rectangle) rl.Rectangle {
		return interfaceRect(view, rl.Rectangle{X: x + rect.X*factor, Y: y + rect.Y*factor, Width: rect.Width * factor, Height: rect.Height * factor})
	}
	const center = bodyWidth / 2
	rigScale := 1.0
	if sockets {
		// Fit the assembled silhouette, not individual cut-outs, so wider
		// exports cannot spill past the HUD margin or into tally pips.
		const leftRoom = center + hudRigInset
		const rightRoom = hudTallyOffset - hudRigInset - center
		overflow := 1.0
		for _, part := range parts {
			bounds := part.bounds
			overflow = max(overflow, (center-bounds.X)/leftRoom, (bounds.X+bounds.Width-center)/rightRoom)
		}
		rigScale = 1 / overflow
	}
	for _, part := range parts {
		bounds := part.bounds
		dest := place(rl.Rectangle{
			X:      float32(center + (bounds.X-center)*rigScale),
			Y:      playerHeight - float32((bounds.Y+bounds.Height)*rigScale),
			Width:  float32(bounds.Width * rigScale),
			Height: float32(bounds.Height * rigScale),
		})
		texture := textures[part.art.id]
		if texture.ID == 0 {
			graphics.rectangle(dest, part.tint)
			continue
		}
		drawPlacedPicture(graphics, view, texture, dest, part)
	}
	if sockets {
		// Spread the schematic marks so neighbours stay legible even when
		// the painted sockets overlap in depth.
		for i, id := range [...]string{"LIM-LA", "LIM-RA", "LIM-LL", "LIM-RL"} {
			point := place(rl.Rectangle{X: float32(8 + 20*(i%2)), Y: float32(18 + 23*(i/2))})
			renderer.drawHUDSocket(view, rl.Vector2{X: point.X, Y: point.Y}, player.Limbs[i], player.RegrownLimbs[i], player.SelectedSocket == id)
		}
	}
	return nil
}

// Socket marks are hot-loop primitives measured by drawInterfaceSol.
func (renderer *Renderer) drawHUDSocket(view input.Viewport, center rl.Vector2, fitted, regrown, selected bool) {
	graphics := renderer.graphics
	scale := float32(view.Width / LogicalWidth)
	stroke := scale
	if renderer.interfaceUI.values.Accessibility.HighContrast {
		stroke = 2 * scale
	}
	line := func(x1, y1, x2, y2 float32, color rl.Color) {
		graphics.line(rl.Vector2{X: center.X + x1*scale, Y: center.Y + y1*scale}, rl.Vector2{X: center.X + x2*scale, Y: center.Y + y2*scale}, stroke, color)
	}
	if !fitted {
		line(-4, -5, 4, -5, paper)
		line(-4, 5, 4, 5, paper)
		line(-3, -3, 3, 3, paper)
		line(-3, 3, 3, -3, paper)
	} else if regrown {
		line(-2, -5, 2, -5, paper)
	}
	if selected {
		graphics.ring(center, 7*scale, lamp)
		line(-13, -2, -10, 0, lamp)
		line(-10, 0, -13, 2, lamp)
	}
}

// drawBossMeter draws the bar in the slot reserved by the active HUD layout
// and returns its occupied area.
func drawBossMeter(ctx context.Context, graphics graphicsAPI, view input.Viewport, boss session.BossView, y float32) rl.Rectangle {
	defer mon.Task()(&ctx)(nil)

	if boss.MaximumHealth <= 0 {
		return rl.Rectangle{}
	}
	const x, width, segmentHeight = 360, 560, 12
	const step = width / bossBarSegments
	scale := float32(view.Width / LogicalWidth)
	panel := interfaceRect(view, rl.Rectangle{X: x - 4, Y: y, Width: width + 8, Height: 24})
	graphics.rectangle(panel, ink)
	for i := range bossBarSegments {
		segment := interfaceRect(view, rl.Rectangle{X: x + float32(i*step), Y: y + 6, Width: step - 2, Height: segmentHeight})
		if float64(boss.Health)/float64(boss.MaximumHealth) > float64(i)/bossBarSegments {
			graphics.rectangle(segment, lamp)
		} else {
			graphics.outline(segment, scale, brass)
		}
	}
	for _, threshold := range boss.Thresholds {
		offset := width * float32(threshold) / float32(boss.MaximumHealth)
		graphics.rectangle(interfaceRect(view, rl.Rectangle{X: x + offset - 1, Y: y + 3, Width: 2, Height: 18}), paper)
	}
	return panel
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
		boss = append(boss, name+" — "+phase+" — "+status, strconv.Itoa(data.Boss.Health)+" / "+strconv.Itoa(data.Boss.MaximumHealth))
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
