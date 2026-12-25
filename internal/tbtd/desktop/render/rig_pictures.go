// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

const windedRook content.PresentationID = "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"

type rigPicture struct {
	key           content.PresentationID
	width, height float64
}

type paintedLimb struct {
	picture          rigPicture
	collar, pin, tip picturePoint
}

type pictureRig struct {
	core   rigPicture
	limbs  [4]paintedLimb // logical left arm, right arm, left leg, right leg
	facing int            // native facing of the cut-outs
	near   int            // logical side of the full collars in the painting
	height float64        // standing height in logical pixels
}

// Collar and pin coordinates are measured on the cropped exports. The far
// joints sit on the rear collar slivers (under the coat for Ansel).
func actorPictureRig(actor actorKind) pictureRig {
	switch actor {
	case actorSol:
		arm := rigPicture{"ART-OBJECT-SOL-ARM", 24, 54}
		leg := rigPicture{"ART-OBJECT-SOL-LEG", 25, 58}
		const corePixelsWide = 541
		return pictureRig{core: rigPicture{content.AssetSolCore, 68, 92}, facing: 1, near: 1, height: playerHeight * worldZoom,
			limbs: [4]paintedLimb{
				{picture: arm, collar: picturePoint{66.0 / corePixelsWide, .40}, pin: picturePoint{.45, .11}, tip: picturePoint{.67, .85}},
				{picture: arm, collar: picturePoint{190.0 / corePixelsWide, .45}, pin: picturePoint{.45, .11}, tip: picturePoint{.67, .85}},
				{picture: leg, collar: picturePoint{492.0 / corePixelsWide, .88}, pin: picturePoint{.40, .12}, tip: picturePoint{.50, 1}},
				{picture: leg, collar: picturePoint{174.0 / corePixelsWide, .915}, pin: picturePoint{.40, .12}, tip: picturePoint{.50, 1}},
			}}
	case actorRook:
		arm := rigPicture{"ART-OBJECT-ROOK-ARM", 28, 66}
		return pictureRig{core: rigPicture{"ART-OBJECT-ROOK-CORE", 78, 99}, facing: -1, height: 70 * worldZoom,
			limbs: [4]paintedLimb{
				{picture: arm, collar: picturePoint{.71, .38}, pin: picturePoint{.51, .13}, tip: picturePoint{.31, .89}},
				{picture: arm, collar: picturePoint{.82, .32}, pin: picturePoint{.51, .13}, tip: picturePoint{.31, .89}},
				{picture: rigPicture{"ART-OBJECT-ROOK-LEG-LEFT", 28, 65}, collar: picturePoint{.60, .93}, pin: picturePoint{.52, .09}, tip: picturePoint{.50, 1}},
				{picture: rigPicture{"ART-OBJECT-ROOK-LEG-RIGHT", 28, 65}, collar: picturePoint{.82, .89}, pin: picturePoint{.62, .10}, tip: picturePoint{.45, 1}},
			}}
	case actorGuard:
		arm := rigPicture{"ART-OBJECT-BAILIFF-ARM", 25, 58}
		leg := rigPicture{"ART-OBJECT-BAILIFF-LEG", 27, 58}
		return pictureRig{core: rigPicture{"ART-OBJECT-BAILIFF-CORE", 67, 96}, facing: -1, height: 66 * worldZoom,
			limbs: [4]paintedLimb{
				{picture: arm, collar: picturePoint{.64, .40}, pin: picturePoint{.64, .14}, tip: picturePoint{.25, .87}},
				{picture: arm, collar: picturePoint{.92, .39}, pin: picturePoint{.64, .14}, tip: picturePoint{.25, .87}},
				{picture: leg, collar: picturePoint{.55, .91}, pin: picturePoint{.58, .12}, tip: picturePoint{.45, 1}},
				{picture: leg, collar: picturePoint{.81, .88}, pin: picturePoint{.58, .12}, tip: picturePoint{.45, 1}},
			}}
	case actorAnsel:
		leg := rigPicture{"ART-OBJECT-ANSEL-LEG", 24, 52}
		return pictureRig{core: rigPicture{"ART-OBJECT-ANSEL-CORE", 61, 88}, facing: -1, height: 56 * worldZoom,
			limbs: [4]paintedLimb{
				2: {picture: leg, collar: picturePoint{.40, .99}, pin: picturePoint{.68, .02}, tip: picturePoint{.50, 1}},
				3: {picture: leg, collar: picturePoint{.72, .94}, pin: picturePoint{.68, .10}, tip: picturePoint{.50, 1}},
			}}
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
	if core.proxy {
		return append(items, actor)
	}
	pose := poseFor(actor, tick, still)
	facing := float32(1)
	if actor.facing < 0 {
		facing = -1
	}
	if seated {
		pose.legs = [2]float32{72 * facing, 82 * facing}
	}
	if actor.actor == actorAnsel {
		actor.mask = [4]bool{false, false, true, true}
	}
	items, joints := rig.appendBody(items, actor, pose, core, func(i int, picture rigPicture) (resolvedArt, rl.Color) {
		return limbPictureArt(resolver, group, picture, actor.actor == actorSol && actor.bright[i])
	})
	if joints.parts[1] >= 0 && actor.actor == actorRook && !seated {
		hook := rigPicture{"ART-OBJECT-ROOK-HOOK", 45, 66}
		// Counter the painted diagonal so the relaxed hook hangs downward.
		const hookHang = 33
		angle := hookHang * facing
		if actor.attackKey == "TXT-COUNTING-HOUSE-GATE-HOOK-WARNING" {
			switch actor.attackPose {
			case content.StateTelegraph:
				angle += 34 * facing
			case content.StateActive:
				angle -= 60 * facing
			}
		}
		mirror := facing > 0
		joints.hook = len(items)
		items = append(items, directedItem{layer: actor.layer, key: hook.key, art: resolveArt(resolver, group, hook.key),
			bounds: pictureEnvelope(x, y, hook.width, hook.height), fit: picturePinned, mirror: mirror, angle: angle,
			pin: (picturePoint{.73, .24}).faced(mirror), piece: true, tint: rl.White})
	}
	if joints.parts[0] >= 0 && actor.actor == actorRook && actor.attackPose == content.StateTelegraph && actor.attackKey == "TXT-COUNTING-HOUSE-GATE-WEIGHT-WARNING" {
		const weight content.PresentationID = "ART-OBJECT-TALLY-PROJECTILE"
		joints.weight = len(items)
		items = append(items, directedItem{layer: actor.layer, key: weight, art: resolveArt(resolver, group, weight), bounds: pictureEnvelope(x, y, 18, 18), fit: pictureCentered, piece: true, tint: rl.White})
	}
	if actor.actor == actorRook && actor.state == content.StateDefeated && actor.key != windedRook {
		hook := directedItem{layer: actor.layer, prop: propRestingHook, key: "ART-OBJECT-ROOK-HOOK-RESTING", bounds: pictureEnvelope(x-66, y, 29, 66), fit: pictureCentered, angle: restingHookAngle, piece: true, tint: rl.White}
		hook.art = pictureArt(resolver, group, resolvedArt{proxy: true}, hook.key, "ART-OBJECT-ROOK-HOOK")
		items = append(items, hook)
	}
	if seated {
		joints.writ = len(items)
		items = append(items, directedItem{layer: actor.layer, writ: true, bounds: session.WorldRect{X: x - 6, Y: y + 6, Width: 12, Height: 8}})
	}
	return items
}

// appendBody emits one contiguous rig in depth order, independent of which
// logical sockets are occupied. Its callers measure the enclosing draw pass.
func (rig pictureRig) appendBody(items []directedItem, actor directedItem, pose rigPose, core resolvedArt, artFor func(int, rigPicture) (resolvedArt, rl.Color)) ([]directedItem, *pictureJoints) {
	x := actor.bounds.X + actor.bounds.Width/2 + pose.lean
	y := actor.bounds.Y
	mirror := actor.facing != 0 && actor.facing != rig.facing
	joints := &pictureJoints{parts: [4]int{-1, -1, -1, -1}, hook: -1, weight: -1, writ: -1, floor: y, rig: rig, actor: actor.actor}
	angles := [4]float32{pose.arms[0], pose.arms[1], pose.legs[0], pose.legs[1]}
	for _, i := range [...]int{3 - rig.near, 1 - rig.near, -1, 2 + rig.near, rig.near} {
		if i < 0 {
			items = append(items, directedItem{layer: actor.layer, key: rig.core.key, art: core, bounds: pictureEnvelope(x, y, rig.core.width, rig.core.height), mirror: mirror, joints: joints, piece: true, tint: rl.White})
			continue
		}
		limb := rig.limbs[i]
		if limb.picture.key == "" || !actor.mask[i] {
			continue
		}
		art, tint := artFor(i, limb.picture)
		joints.parts[i] = len(items)
		items = append(items, directedItem{layer: actor.layer, key: limb.picture.key, art: art, bounds: pictureEnvelope(x, y, limb.picture.width, limb.picture.height),
			mirror: mirror, angle: angles[i], fit: picturePinned, pin: limb.pin.faced(mirror), piece: true, tint: tint})
	}
	return items, joints
}

// pictureJoints links contiguous pieces after their textures have been loaded.
// Socket offsets are relative to the fitted torso, not its outer envelope.
type pictureJoints struct {
	parts              [4]int
	hook, weight, writ int
	floor              float64
	rig                pictureRig
	actor              actorKind
}

func fitPictureRigs(ctx context.Context, items []directedItem, textures map[string]rl.Texture2D) {
	defer mon.Task()(&ctx)(nil)

	var (
		grip     session.Point
		hasGrip  bool
		receiver *directedItem
	)
	for i := range items {
		item := &items[i]
		if i > 0 && items[i-1].key == interlockArmPicture && items[i-1].fit == picturePinned {
			fitInterlockArm(&items[i-1], *item, textures)
		}
		if item.prop == propRestingHook && !item.art.proxy {
			w, h := fittedPartSize(*item, textures[item.art.id])
			sin, cos := math.Sincos(float64(item.angle) * math.Pi / 180)
			item.bounds.Y += (math.Abs(w*sin) + math.Abs(h*cos) - item.bounds.Height) / 2
		}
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
		if item.key == stairsReceiver && !item.art.proxy {
			receiver = item
		}
		switch item.looseState {
		case session.LimbSeated:
			if receiver != nil && item.key == "ART-OBJECT-SOL-ARM-LOOSE" {
				contact := item.bounds.X + item.bounds.Width/2
				box := receiver.support
				if contact >= box.X && contact <= box.X+box.Width && item.bounds.Y >= box.Y && item.bounds.Y <= box.Y+box.Height {
					fitReceiverArm(item, *receiver, textures)
				}
			}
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
	var sizes [4]session.Point
	var rise float64
	for i, index := range joints.parts {
		if index < 0 {
			continue
		}
		part := parts[index]
		limb := rig.limbs[i]
		w, h := fittedPartSize(part, textures[part.art.id])
		if i >= 2 {
			// Both soles reach the same line in the neutral pose, even
			// though their cropped lengths and collar heights differ.
			length := (rig.height-rig.core.height)/worldZoom + (1-limb.collar.y)*height
			factor := length / ((limb.tip.y - limb.pin.y) * h)
			w, h = w*factor, h*factor
			foot := limb.tip.faced(part.mirror).rotated(part.pin, w, h, part.angle)
			rise = max(rise, -foot.Y-(1-limb.collar.y)*height)
		}
		sizes[i] = session.Point{X: w, Y: h}
	}
	core.bounds = session.WorldRect{X: center - width/2, Y: joints.floor + rise, Width: width, Height: height}

	var hands [2]session.Point
	for i, index := range joints.parts {
		if index < 0 {
			continue
		}
		part, limb, size := &parts[index], rig.limbs[i], sizes[i]
		anchor := limb.collar.faced(core.mirror).world(core.bounds)
		part.bounds = pinnedBounds(anchor, part.pin, size.X, size.Y)
		if i < 2 {
			reach := limb.tip.faced(part.mirror).rotated(part.pin, size.X, size.Y, part.angle)
			hands[i] = session.Point{X: anchor.X + reach.X, Y: anchor.Y + reach.Y}
		}
	}
	if joints.weight >= 0 {
		weight := &parts[joints.weight]
		weight.bounds = pinnedBounds(hands[0], picturePoint{.5, .5}, weight.bounds.Width, weight.bounds.Height)
	}
	if joints.hook >= 0 {
		hook := &parts[joints.hook]
		w, h := fittedPartSize(*hook, textures[hook.art.id])
		hook.angle += parts[joints.parts[1]].angle
		hook.bounds = pinnedBounds(hands[1], hook.pin, w, h)
	}
	grip := 0
	if joints.parts[1] >= 0 {
		grip = 1
	}
	if joints.parts[grip] < 0 {
		return session.Point{}, false
	}
	if joints.writ >= 0 {
		writHand := hands[grip]
		if joints.parts[0] >= 0 {
			writHand = hands[0]
		}
		writ := &parts[joints.writ]
		writ.bounds = pinnedBounds(writHand, picturePoint{.5, .5}, writ.bounds.Width, writ.bounds.Height)
	}
	return hands[grip], true
}

// drawOpenCollars gives unoccupied joints a dark recess with a warm rim.
// The near limbs draw afterwards, so they still occlude the far joins.
func drawOpenCollars(graphics graphicsAPI, view input.Viewport, core directedItem) {
	joints := core.joints
	for i, limb := range joints.rig.limbs {
		if limb.picture.key == "" || joints.parts[i] >= 0 {
			continue
		}
		point := screenPoint(view, limb.collar.faced(core.mirror).world(core.bounds))
		const nearRadius, farRadius = 6.0 / worldZoom, 4.5 / worldZoom
		radius := float32(farRadius * worldScale(view))
		if i%2 == joints.rig.near {
			radius = float32(nearRadius * worldScale(view))
		}
		graphics.circle(point, radius, rl.Color{R: 191, G: 151, B: 98, A: 255})
		graphics.circle(point, radius*.59, rl.Color{R: 42, G: 34, B: 30, A: 255})
	}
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
			return base, solLimbTint(false)
		}
		return base, rl.White
	}
	var key content.PresentationID = "ART-OBJECT-SOL-LEG-REGROWN"
	if picture.key == "ART-OBJECT-SOL-ARM" {
		key = "ART-OBJECT-SOL-ARM-REGROWN"
	}
	return pictureArt(resolver, group, base, key), solLimbTint(true)
}

func solLimbTint(regrown bool) rl.Color {
	if regrown {
		return rl.Color{R: 255, G: 243, B: 198, A: 255}
	}
	return rl.Color{R: 216, G: 211, B: 200, A: 255}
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
