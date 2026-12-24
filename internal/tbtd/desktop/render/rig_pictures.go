// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

const windedRook content.PresentationID = "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"

type rigPicture struct {
	key           content.PresentationID
	width, height float64
}

type pictureRig struct {
	core, arm, leftLeg, rightLeg        rigPicture
	hip, shoulder, legSpread, armSpread float64
}

// Joint positions use the same bottom-centre pivot for both facings. The
// silhouette turns, but the pale leg and regrown sockets stay on their sides.
func actorPictureRig(actor actorKind) pictureRig {
	switch actor {
	case actorSol:
		return pictureRig{core: rigPicture{content.AssetSolCore, 68, 92}, arm: rigPicture{"ART-OBJECT-SOL-ARM", 24, 54}, leftLeg: rigPicture{"ART-OBJECT-SOL-LEG", 25, 58}, rightLeg: rigPicture{"ART-OBJECT-SOL-LEG", 25, 58}, hip: 23, shoulder: 48, legSpread: 7, armSpread: 12}
	case actorRook:
		return pictureRig{core: rigPicture{"ART-OBJECT-ROOK-CORE", 78, 99}, arm: rigPicture{"ART-OBJECT-ROOK-ARM", 28, 61}, leftLeg: rigPicture{"ART-OBJECT-ROOK-LEG-LEFT", 28, 65}, rightLeg: rigPicture{"ART-OBJECT-ROOK-LEG-RIGHT", 28, 65}, hip: 26, shoulder: 53, legSpread: 7, armSpread: 15}
	case actorGuard:
		return pictureRig{core: rigPicture{"ART-OBJECT-BAILIFF-CORE", 67, 96}, arm: rigPicture{"ART-OBJECT-BAILIFF-ARM", 25, 55}, leftLeg: rigPicture{"ART-OBJECT-BAILIFF-LEG", 27, 58}, rightLeg: rigPicture{"ART-OBJECT-BAILIFF-LEG", 27, 58}, hip: 24, shoulder: 49, legSpread: 7, armSpread: 12}
	case actorAnsel:
		return pictureRig{core: rigPicture{"ART-OBJECT-ANSEL-CORE", 61, 80}, leftLeg: rigPicture{"ART-OBJECT-ANSEL-LEG", 24, 52}, rightLeg: rigPicture{"ART-OBJECT-ANSEL-LEG", 24, 52}, hip: 20, legSpread: 6}
	default:
		return pictureRig{}
	}
}

func appendRigPictures(items []directedItem, resolver AssetResolver, group string, actor directedItem, tick uint64, still bool) []directedItem {
	x := actor.bounds.X + actor.bounds.Width/2
	y := actor.bounds.Y
	rig := actorPictureRig(actor.actor)
	if rig.core.key == "" || (actor.actor == actorAnsel && actor.state == content.StateFailed) {
		picture := fixedActorPicture(actor)
		if picture.key != "" {
			base := actor.art
			if actor.actor == actorAnsel {
				base = resolvedArt{proxy: true} // An upright core cannot substitute for the down pose.
			}
			actor.art = pictureArt(resolver, group, base, picture.key)
			if !actor.art.proxy {
				actor.bounds = pictureEnvelope(x, y, picture.width, picture.height)
				actor.mirror = actor.actor != actorWren && actor.facing > 0
			}
		}
		return append(items, actor)
	}

	seated := actor.actor == actorRook && (actor.key == windedRook || actor.state == content.StateDefeated)
	coreKey := rig.core.key
	if seated {
		coreKey = "ART-OBJECT-ROOK-WINDED"
	}
	core := pictureArt(resolver, group, actor.art, coreKey, rig.core.key)
	pose := poseFor(actor, tick, still)
	start := len(items)
	anyArt := false
	add := func(picture rigPicture, art resolvedArt, center, top float64, fit pictureFit, angle float32, tint rl.Color) {
		bounds := pictureEnvelope(x+center, y+top-picture.height/pictureScheduleScale, picture.width, picture.height)
		anyArt = anyArt || !art.proxy
		items = append(items, directedItem{layer: actor.layer, key: picture.key, art: art, bounds: bounds, mirror: actor.facing < 0, angle: angle, fit: fit, piece: true, tint: tint})
	}
	facing := float32(1)
	if actor.facing < 0 {
		facing = -1
	}
	if seated {
		pose.lower, pose.legs = 21, [2]float32{72 * facing, 82 * facing}
	}
	for i, picture := range [2]rigPicture{rig.leftLeg, rig.rightLeg} {
		if actor.actor != actorAnsel && !actor.mask[i+2] {
			continue
		}
		art, tint := limbPictureArt(resolver, group, picture, actor.actor == actorSol && actor.bright[i+2])
		spread := float64(2*i-1) * rig.legSpread
		add(picture, art, spread+pose.lean, picture.height/pictureScheduleScale-pose.lower, pictureSocket, pose.legs[i], tint)
	}
	coreIndex := len(items)
	add(rig.core, core, pose.lean, rig.hip+rig.core.height/pictureScheduleScale-pose.lower, pictureContain, 0, rl.White)
	joints := &pictureJoints{firstLeg: start, armEnd: coreIndex + 1, hook: -1, weight: -1, floor: y, rig: rig, pose: pose, actor: actor.actor}
	items[coreIndex].joints = joints
	for i := range 2 {
		if rig.arm.key == "" || !actor.mask[i] {
			continue
		}
		art, tint := limbPictureArt(resolver, group, rig.arm, actor.actor == actorSol && actor.bright[i])
		add(rig.arm, art, float64(2*i-1)*rig.armSpread+pose.lean, rig.shoulder-pose.lower, pictureSocket, pose.arms[i], tint)
	}
	joints.armEnd = len(items)
	if actor.actor == actorRook && actor.mask[1] && !seated {
		hook := rigPicture{"ART-OBJECT-ROOK-HOOK", 29, 66}
		angle := float32(0)
		if actor.attackKey == "TXT-COUNTING-HOUSE-GATE-HOOK-WARNING" {
			switch actor.attackPose {
			case content.StateTelegraph:
				angle = 34 * facing
			case content.StateActive:
				angle = -60 * facing
			}
		}
		joints.hook = len(items)
		add(hook, resolveArt(resolver, group, hook.key), rig.armSpread+6+pose.lean, 31, pictureSocket, angle, rl.White)
	}
	if actor.actor == actorRook && actor.mask[0] && actor.attackPose == content.StateTelegraph && actor.attackKey == "TXT-COUNTING-HOUSE-GATE-WEIGHT-WARNING" {
		weight := rigPicture{"ART-OBJECT-TALLY-PROJECTILE", 18, 18}
		joints.weight = len(items)
		add(weight, resolveArt(resolver, group, weight.key), -rig.armSpread+pose.lean, rig.shoulder-pose.lower, pictureCentered, 0, rl.White)
	}
	if actor.actor == actorRook && actor.state == content.StateDefeated && actor.key != windedRook {
		hook := rigPicture{"ART-OBJECT-ROOK-HOOK-RESTING", 29, 66}
		add(hook, pictureArt(resolver, group, resolvedArt{proxy: true}, hook.key, "ART-OBJECT-ROOK-HOOK"), -66, (hook.width+hook.height)/(2*pictureScheduleScale), pictureContain, -90, rl.White)
	}
	if !anyArt {
		return append(items[:start], actor)
	}
	if seated {
		writX := x - 6
		switch {
		case actor.mask[0]:
			writX -= rig.armSpread
		case actor.mask[1]:
			writX += rig.armSpread
		}
		items = append(items, directedItem{layer: actor.layer, writ: true, bounds: session.WorldRect{X: writX, Y: y + 6, Width: 12, Height: 8}})
	}
	return items
}

// pictureJoints links contiguous pieces after their textures have been loaded.
// Socket offsets are relative to the fitted torso, not its outer envelope.
type pictureJoints struct {
	firstLeg, armEnd, hook, weight int
	floor                          float64
	rig                            pictureRig
	pose                           rigPose
	actor                          actorKind
}

func fitPictureRigs(ctx context.Context, items []directedItem, textures map[string]rl.Texture2D) {
	defer mon.Task()(&ctx)(nil)

	var grip session.Point
	var hasGrip bool
	for i := range items {
		item := &items[i]
		if item.joints != nil {
			hand, ok := item.joints.fit(items, i, textures)
			if item.joints.actor == actorSol {
				grip, hasGrip = hand, ok
			}
		} else if item.actor == actorSol {
			for _, part := range directedRigParts(*item) {
				if part.slot == slotLA || part.slot == slotRA {
					grip = session.Point{X: item.bounds.X + item.bounds.Width/2 + part.bounds.X + part.bounds.Width/2, Y: item.bounds.Y + part.bounds.Y}
					hasGrip = true
				}
			}
		}
		switch item.looseState {
		case session.LimbCarried:
			if hasGrip {
				item.bounds.X = grip.X - item.bounds.Width/2
				item.bounds.Y = grip.Y - item.bounds.Height/2
			}
		case session.LimbResting:
			width, _ := fittedPartSize(*item, textures[item.art.id])
			item.bounds.Y += (width - item.bounds.Width) / 2
		}
	}
}

func (joints *pictureJoints) fit(parts []directedItem, coreIndex int, textures map[string]rl.Texture2D) (session.Point, bool) {
	core := &parts[coreIndex]
	rig := joints.rig
	center := core.bounds.X + core.bounds.Width/2
	width, height := fittedPartSize(*core, textures[core.art.id])
	legs := parts[joints.firstLeg:coreIndex]
	fullLeg := max(rig.leftLeg.height, rig.rightLeg.height) / pictureScheduleScale
	legHeight := fullLeg
	for _, leg := range legs {
		_, fitted := fittedPartSize(leg, textures[leg.art.id])
		legHeight = min(legHeight, fitted)
	}
	// Scale the overlap and crouch by the fitted leg length. Both legs use
	// the same length so even differently cropped boots meet the floor.
	hip := joints.floor
	if len(legs) != 0 {
		hip += max(0, rig.hip-joints.pose.lower) * legHeight / fullLeg
	}
	core.bounds = session.WorldRect{X: center - width/2, Y: hip, Width: width, Height: height}
	spread := width / (rig.core.width / pictureScheduleScale)
	for i := range legs {
		leg := &legs[i]
		w, h := fittedPartSize(*leg, textures[leg.art.id])
		x := center + (leg.bounds.X+leg.bounds.Width/2-center)*spread
		w *= legHeight / h
		y := joints.floor
		if leg.angle != 0 {
			// A posed leg turns around the hip instead of sliding its socket.
			y = hip + (fullLeg-rig.hip)*legHeight/fullLeg - legHeight
		}
		leg.bounds = session.WorldRect{X: x - w/2, Y: y, Width: w, Height: legHeight}
	}

	shoulder := hip + height*(rig.shoulder-rig.hip)/(rig.core.height/pictureScheduleScale)
	var hand session.Point
	arms := parts[coreIndex+1 : joints.armEnd]
	for i := range arms {
		arm := &arms[i]
		w, h := fittedPartSize(*arm, textures[arm.art.id])
		x := center + (arm.bounds.X+arm.bounds.Width/2-center)*spread
		arm.bounds = session.WorldRect{X: x - w/2, Y: shoulder - h, Width: w, Height: h}
		const gripFraction = 0.85
		radians := float64(arm.angle) * math.Pi / 180
		hand = session.Point{X: x - math.Sin(radians)*h*gripFraction, Y: shoulder - math.Cos(radians)*h*gripFraction}
		// The held weight exists only when the left arm is present, so that
		// arm is first even if the right arm and hook are also present.
		if i == 0 && joints.weight >= 0 {
			weight := &parts[joints.weight]
			weight.bounds.X = hand.X - weight.bounds.Width/2
			weight.bounds.Y = hand.Y - weight.bounds.Height/2
		}
	}
	if joints.hook >= 0 && len(arms) != 0 {
		hook := &parts[joints.hook]
		hook.bounds.X = hand.X - hook.bounds.Width/2
		hook.bounds.Y = hand.Y - hook.bounds.Height
	}
	return hand, len(arms) != 0
}

func fittedPartSize(item directedItem, texture rl.Texture2D) (float64, float64) {
	if texture.Width <= 0 || texture.Height <= 0 || item.art.proxy {
		return item.bounds.Width, item.bounds.Height
	}
	width, height := float64(texture.Width), float64(texture.Height)
	factor := min(item.bounds.Width/width, item.bounds.Height/height)
	return width * factor, height * factor
}

func limbPictureArt(resolver AssetResolver, group string, picture rigPicture, bright bool) (resolvedArt, rl.Color) {
	base := resolveArt(resolver, group, picture.key)
	if !bright {
		if picture.key == "ART-OBJECT-SOL-ARM" || picture.key == "ART-OBJECT-SOL-LEG" {
			return base, rl.Color{R: 216, G: 211, B: 200, A: 255}
		}
		return base, rl.White
	}
	var key content.PresentationID = "ART-OBJECT-SOL-LEG-REGROWN"
	if picture.key == "ART-OBJECT-SOL-ARM" {
		key = "ART-OBJECT-SOL-ARM-REGROWN"
	}
	return pictureArt(resolver, group, base, key), rl.Color{R: 255, G: 243, B: 198, A: 255}
}

func fixedActorPicture(item directedItem) rigPicture {
	switch item.actor {
	case actorAnsel:
		return rigPicture{"ART-OBJECT-ANSEL-DOWN", 126, 40}
	case actorWren:
		return rigPicture{"ART-OBJECT-WREN", 76, 140}
	case actorHale:
		return rigPicture{"ART-OBJECT-HALE", 65, 149}
	case actorThessaly:
		return rigPicture{"ART-OBJECT-THESSALY", 74, 144}
	}
	switch item.key {
	case "TXT-LANTERN-QUAY-WORKER", "TXT-DROWNED-PUMPS-OPERATOR", "TXT-HALL-CUSTOMER":
		return rigPicture{"ART-OBJECT-WORKER", 80, 149}
	case "TXT-LANTERN-QUAY-CLERK", "TXT-COUNTING-HOUSE-GATE-CLERK", "TXT-HALL-CLERK", "TXT-VAULT-CLERK", "TXT-CLOSING-SEAL-CLERK":
		return rigPicture{"ART-OBJECT-CLERK", 71, 140}
	case "TXT-SUTURE-ANNEX-NURSE":
		return rigPicture{"ART-OBJECT-NURSE", 78, 99}
	default:
		return rigPicture{}
	}
}

func placedFacing(key content.PresentationID) int {
	switch key {
	case "TXT-HALL-CUSTOMER", "TXT-DROWNED-PUMPS-OPERATOR", "TXT-HALL-ROOK", "TXT-CLOSING-SEAL-ROOK":
		return 1
	default:
		return -1
	}
}
