// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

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
