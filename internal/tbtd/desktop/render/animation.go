// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

type rigPose struct {
	arms, legs [2]float32
	lean       float64
}

// poseFor articulates the same socket pictures rather than selecting a strip
// that would bake in a particular mask. Reduced motion keeps the pose but
// removes the stride oscillation.
func poseFor(actor directedItem, tick uint64, still bool) rigPose {
	direction := float32(1)
	if actor.facing < 0 {
		direction = -1
	}
	stride := 1.0
	const strideHalfPeriod = 8
	if !still && tick/strideHalfPeriod%2 != 0 {
		stride = -1
	}
	var pose rigPose
	switch actor.pose {
	case "AN-PLAYER-RUN", "AN-PLAYER-HOP":
		step := float32(stride) * direction
		pose.legs, pose.arms = [2]float32{18 * step, -18 * step}, [2]float32{-22 * step, 22 * step}
		pose.lean = float64(direction) * 2
	case "AN-PLAYER-JUMP":
		pose.arms = [2]float32{-42 * direction, -25 * direction}
		pose.legs = [2]float32{18 * direction, -28 * direction}
	case "AN-PLAYER-CRAWL", "AN-PLAYER-EVADE", "AN-PLAYER-DEAD":
		pose.arms = [2]float32{-52 * direction, 40 * direction}
		pose.legs = [2]float32{60 * direction, 68 * direction}
	case "AN-PLAYER-HURT":
		pose.lean = -3 * float64(direction)
		pose.arms = [2]float32{30 * direction, -24 * direction}
	case "AN-PLAYER-MELEE", "AN-PLAYER-THROW", "AN-PLAYER-INTERACT", "AN-PLAYER-REMOVE", "AN-PLAYER-REPLACE", "AN-PLAYER-REGEN":
		arm := 1
		if !actor.mask[arm] {
			arm = 0
		}
		pose.arms[arm] = -65 * direction
	case "AN-PLAYER-MELEE-HEADBUTT", "AN-PLAYER-TEETH":
		pose.lean = 4 * float64(direction)
		pose.legs = [2]float32{30 * direction, -30 * direction}
	}
	if actor.actor == actorRook && actor.attackPose == content.StateTelegraph && actor.attackKey == "TXT-COUNTING-HOUSE-GATE-WEIGHT-WARNING" {
		pose.arms[0] = 100 * direction
	}
	if actor.actor == actorRook && (actor.state == content.StatePending || actor.state == content.StateExposed) {
		pose.lean = 2 * float64(direction)
	}
	return pose
}

func loosePicture(entity session.EntityView, point session.Point, tick uint64) directedItem {
	item := directedItem{layer: layerLoose, key: entity.Asset, bounds: pictureEnvelope(point.X, point.Y-4, 18, 18)}
	if entity.Kind == "projectile" {
		if item.key == "" {
			item.key = "ART-OBJECT-TALLY-PROJECTILE"
		}
		return item
	}
	var key content.PresentationID
	var width, height float64
	switch entity.Variant {
	case "LIM-LA", "LIM-RA":
		key, width, height = "ART-OBJECT-SOL-ARM-LOOSE", 24, 54
	case "LIM-LL", "LIM-RL":
		key, width, height = "ART-OBJECT-SOL-LEG-LOOSE", 25, 58
	default:
		return item
	}
	if item.key == "" {
		item.key = key
	}
	item.bounds = pictureEnvelope(point.X, point.Y, width, height)
	item.looseState = session.LooseLimbState(entity.State)
	switch item.looseState {
	case session.LimbInFlight:
		item.fit = pictureCentered
		const spinPeriod = 30
		item.bounds.Y -= item.bounds.Height / 2
		item.angle = float32(tick%spinPeriod) * 360 / spinPeriod
	case session.LimbCarried:
		item.fit = pictureCentered
	case session.LimbSeated:
		// A supported graft stays upright at the contact.
	default:
		item.looseState = session.LimbResting
		item.fit = pictureCentered
		item.bounds.Y += (width - height) / (2 * worldZoom)
		item.angle = 90
	}
	return item
}

// playerClip selects from the current state, never from interpolated state.
// Interruptions therefore replace the old clip on the very next view.
func playerClip(player session.PlayerView) content.PresentationID {
	switch player.Action {
	case "dead":
		return "AN-PLAYER-DEAD"
	case "hurt":
		return "AN-PLAYER-HURT"
	case "evade":
		return "AN-PLAYER-EVADE"
	case "remove":
		if (player.SelectedSocket == "LIM-LA" && !player.Limbs[1]) || (player.SelectedSocket == "LIM-RA" && !player.Limbs[0]) {
			return "AN-PLAYER-TEETH"
		}
		return "AN-PLAYER-REMOVE"
	case "interact":
		switch player.Channel {
		case "regenerate":
			return "AN-PLAYER-REGEN"
		case "replace":
			return "AN-PLAYER-REPLACE"
		default:
			return "AN-PLAYER-INTERACT"
		}
	case "throw":
		return "AN-PLAYER-THROW"
	case "melee":
		if !player.Limbs[0] && !player.Limbs[1] {
			return "AN-PLAYER-MELEE-HEADBUTT"
		}
		return "AN-PLAYER-MELEE"
	}
	if !player.Grounded {
		return "AN-PLAYER-JUMP"
	}
	if player.Velocity.X == 0 {
		return "AN-PLAYER-IDLE"
	}
	legs := 0
	if player.Limbs[2] {
		legs++
	}
	if player.Limbs[3] {
		legs++
	}
	switch legs {
	case 0:
		return "AN-PLAYER-CRAWL"
	case 1:
		return "AN-PLAYER-HOP"
	default:
		return "AN-PLAYER-RUN"
	}
}
