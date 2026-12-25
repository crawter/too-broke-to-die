// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"slices"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
)

const (
	counterPicture      content.PresentationID = "ART-OBJECT-COUNTER"
	medicalPicture      content.PresentationID = "ART-OBJECT-MEDICAL"
	interlockArmPicture content.PresentationID = "ART-OBJECT-INTERLOCK-ARM"
	closingCounter      content.EncounterID    = "seal-counter"
	restingHookAngle                           = 57 // places the diagonal painting on its side
)

func sectionFloor(sections []content.LevelSection, id content.EncounterID) float64 {
	i := slices.IndexFunc(sections, func(section content.LevelSection) bool { return section.ID == id })
	if i < 0 {
		return 0
	}
	floor := sections[i].Geometry.Floor
	return floor.Y + floor.Height
}

// sceneCounter supplies scenery companions where the authored encounter has
// an actor or station anchor, but no separate interactive furniture object.
func sceneCounter(section content.EncounterID) (directedItem, bool) {
	var x float64
	switch section {
	case "quay-freight":
		x = 525
	case "gate-offer":
		x = 175
	case "annex-records":
		x = 165
	case "vault-compare":
		x = 150
	case closingCounter:
		x = 312
	default:
		return directedItem{}, false
	}
	return directedItem{layer: layerStatic, key: counterPicture, bounds: pictureEnvelope(x, 0, 164, 90)}, true
}

func appendPropPictures(items []directedItem, resolver AssetResolver, group string, item directedItem) []directedItem {
	picture, variant := propPicture(item)
	if item.prop == propRestingHook {
		item.art = pictureArt(resolver, group, item.art, picture.key, "ART-OBJECT-ROOK-HOOK")
	} else {
		item.art = pictureArt(resolver, group, item.art, variant, picture.key)
	}
	if item.prop == propInterlock {
		arm := item
		arm.actor, arm.prop, arm.role = "", "", ""
		arm.key = interlockArmPicture
		var stopped content.PresentationID
		if item.state == content.StatePending || item.state == content.StateDefeated {
			stopped = "ART-OBJECT-INTERLOCK-ARM-STOPPED"
		}
		arm.art = pictureArt(resolver, group, resolvedArt{proxy: true}, stopped, arm.key)
		if item.art.proxy && arm.art.proxy {
			return append(items, item)
		}
		if item.art.proxy {
			item.prop = ""
		}
		center := item.bounds.X + item.bounds.Width/2
		const armWidth, armHeight = 180, 40
		arm.bounds = pictureEnvelope(center, item.bounds.Y, armWidth, armHeight)
		arm.fit = picturePinned
		arm.pin = picturePoint{.902, .50}
		arm.angle = -5
		switch {
		case item.state == content.StateDefeated:
			arm.angle = -70
		case item.state != content.StatePending && item.attackPose == content.StateActive && item.attackKey == "TXT-CLOSING-SEAL-SWEEP":
			arm.angle = -32
		}
		if picture.width > 0 {
			item.bounds = pictureEnvelope(center, item.bounds.Y, picture.width, picture.height)
		}
		return append(items, arm, item)
	}
	if item.art.proxy {
		return append(items, item)
	}
	bounds := item.bounds
	if picture.width > 0 && picture.height > 0 {
		item.bounds = pictureEnvelope(bounds.X+bounds.Width/2, bounds.Y, picture.width, picture.height)
	}
	switch picture.key {
	case "ART-OBJECT-TOLL-CLOSED", "ART-OBJECT-SERVICE-GATE-CLOSED":
		item.fit = pictureTilesUp
		item.bounds.Height = bounds.Height
		if gateLifted(item.state) {
			item.bounds.Y += bounds.Height
		}
	case "ART-OBJECT-PLATE":
		item.fit, item.bounds = pictureTilesAcross, bounds
		if variant != "" {
			item.bounds.Y -= 3
		}
	case "ART-OBJECT-ROOK-HOOK-RESTING":
		item.fit, item.angle = pictureCentered, restingHookAngle
	case "ART-OBJECT-RELAY":
		if variant != "" {
			item.tint = rl.Gray
		}
	case "ART-OBJECT-SWITCH", "ART-OBJECT-TARGET", "ART-OBJECT-TALLY-CHEST", registryConsole:
		if variant != "" && variant != "ART-OBJECT-CONSOLE-IDLE" {
			item.angle = -9
		}
	case "ART-OBJECT-LOG-PLATE":
		item.bounds.Y += bounds.Height - item.bounds.Height
	}
	return append(items, item)
}

// fitInterlockArm is measured by fitPictureRigs alongside the other fitted
// parts. The housing draws over the arm so its outer rim remains visible.
func fitInterlockArm(arm *directedItem, housing directedItem, textures map[string]rl.Texture2D) {
	w, h := fittedPartSize(housing, textures[housing.art.id])
	bounds := housing.bounds
	bounds.X += (bounds.Width - w) / 2
	bounds.Width, bounds.Height = w, h
	axle := (picturePoint{.136, .216}).world(bounds)
	w, h = fittedPartSize(*arm, textures[arm.art.id])
	arm.bounds = pinnedBounds(axle, arm.pin, w, h)
}

func gateLifted(state content.StateKey) bool {
	return state == content.StateSaved || state == content.StateExposed
}

// propPicture describes presentation aliases and states, not object behavior.
func propPicture(item directedItem) (picture rigPicture, variant content.PresentationID) {
	held := item.state == content.StateActive || item.state == content.StateEvidenceReady
	switch item.key {
	case "TXT-LANTERN-QUAY-STEADY-CRATE", "TXT-LANTERN-QUAY-CRATE":
		picture = rigPicture{"ART-OBJECT-CRATE", 90, 90}
		if held {
			variant = "ART-OBJECT-CRATE-DELIVERED"
		}
	case "TXT-TALLY-LOFT-BLOCK", "TXT-COUNTING-HOUSE-GATE-BLOCK", "TXT-SUTURE-ANNEX-WEIGHT", "TXT-DROWNED-PUMPS-WEIGHT", "TXT-VAULT-BLOCK":
		picture = rigPicture{"ART-OBJECT-BLOCK", 90, 90}
		if held {
			variant = "ART-OBJECT-BLOCK-SETTLED"
		}
	case "TXT-BRASS-STAIRS-RECEIVER":
		picture = rigPicture{"ART-OBJECT-RECEIVER", 90, 135}
		if held {
			variant = "ART-OBJECT-RECEIVER-HELD"
		}
	case "TXT-BRASS-STAIRS-CART":
		picture = rigPicture{"ART-OBJECT-CART", 225, 113}
		if gateLifted(item.state) {
			variant = "ART-OBJECT-CART-RELEASED"
		}
	case "TXT-PIER-NINE-PLATE":
		picture = rigPicture{"ART-OBJECT-LOG-PLATE", 72, 42}
	case "TXT-COUNTING-HOUSE-GATE-RELAY", "TXT-CLOSING-SEAL-RELAY":
		picture = rigPicture{"ART-OBJECT-RELAY", 52, 90}
		if item.state == content.StateDefeated {
			variant = "ART-OBJECT-RELAY-DISABLED"
		}
	case "TXT-CLOSING-SEAL-HOUSING", "TXT-CLOSING-SEAL-INTERLOCK":
		picture = rigPicture{"ART-OBJECT-INTERLOCK-HOUSING", 110, 180}
	case "TXT-VAULT-RECORDER":
		picture = rigPicture{"ART-OBJECT-ARCHIVE-READER", 92, 127}
	case counterPicture, "TXT-HALL-COUNTER", "TXT-HALL-SETTLEMENT", "TXT-HALL-PAPERS", "TXT-VAULT-TRAY", "TXT-VAULT-ATTACH", "TXT-VAULT-CHECKPOINT-DESK":
		picture = rigPicture{counterPicture, 164, 90}
	case registryConsole:
		picture = rigPicture{registryConsole, 57, 90}
		variant = "ART-OBJECT-CONSOLE-IDLE"
		if held {
			variant = "ART-OBJECT-CONSOLE-HOLD"
		}
	case medicalPicture:
		picture = rigPicture{item.key, 57, 45}
	case "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING":
		picture = rigPicture{"ART-OBJECT-ROOK-HOOK-RESTING", 29, 66}
	default:
		switch {
		case item.prop == propHistoricalGate:
			// Keep the whole grounded silhouette, including both jambs.
			picture = rigPicture{"ART-OBJECT-HISTORICAL-GATE-CLOSED", 230, 500}
		case item.prop == propEmptyRelease:
			picture = rigPicture{"ART-OBJECT-EMERGENCY-HOUSING-EMPTY", 63, 108}
		case item.key == "TXT-LANTERN-QUAY-TOLL":
			picture = rigPicture{"ART-OBJECT-TOLL-CLOSED", 110, 225}
			if gateLifted(item.state) {
				variant = "ART-OBJECT-TOLL-OPEN"
			}
		case item.role == content.RoleGate:
			picture = rigPicture{"ART-OBJECT-SERVICE-GATE-CLOSED", 81, 225}
			if gateLifted(item.state) {
				variant = "ART-OBJECT-SERVICE-GATE-OPEN"
			}
		case item.role == content.RolePlate:
			picture = rigPicture{"ART-OBJECT-PLATE", 135, 18}
			if held {
				variant = "ART-OBJECT-PLATE-HELD"
			}
		case item.role == content.RoleSwitch || item.role == content.RoleLatch || item.role == content.RoleRecorder:
			picture = rigPicture{"ART-OBJECT-SWITCH", 45, 72}
			if held {
				variant = "ART-OBJECT-SWITCH-ON"
			}
		case item.role == content.RoleCamera:
			picture = rigPicture{"ART-OBJECT-TARGET", 51, 153}
			if held {
				variant = "ART-OBJECT-TARGET-HIT"
			}
		case item.role == content.RoleTerminal:
			picture = rigPicture{"ART-OBJECT-CERTIFICATION-TERMINAL", 59, 94}
		case item.role == content.RoleRefill:
			picture = rigPicture{"ART-OBJECT-TALLY-CHEST", 72, 72}
			if held {
				variant = "ART-OBJECT-TALLY-CHEST-REFILL"
			}
		}
	}
	return picture, variant
}
