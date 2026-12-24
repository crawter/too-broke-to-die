// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const warningPulseTicks = 60

type propKind string

const (
	propHistoricalGate propKind = "historical-gate"
	propEmptyRelease   propKind = "empty-release"
	propGrille         propKind = "maintenance-grille"
	propInterlock      propKind = "interlock"
	propRestingHook    propKind = "resting-hook"
)

// propIdentity describes visible construction, never eligibility or collision.
func propIdentity(key content.PresentationID, asset string) propKind {
	switch key {
	case "ART-OBJECT-HISTORICAL-GATE-CLOSED", "TXT-PIER-NINE-BOARDED", "TXT-PIER-NINE-GATE", "TXT-PIER-NINE-OLD-GATE", "TXT-PIER-NINE-HISTORICAL-GATE":
		return propHistoricalGate
	case "TXT-PIER-NINE-RELEASE", "TXT-PIER-NINE-EMERGENCY-RELEASE", "TXT-PIER-NINE-HOUSING":
		return propEmptyRelease
	case "TXT-PIER-NINE-GRILLE", "TXT-PIER-NINE-SERVICE-GATE", "TXT-PIER-NINE-MAINTENANCE":
		return propGrille
	case "TXT-CLOSING-SEAL-INTERLOCK", "TXT-CLOSING-SEAL-HOUSING":
		return propInterlock
	case "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING", "ART-OBJECT-ROOK-HOOK-RESTING":
		return propRestingHook
	}
	switch asset {
	case "item-gate-pier":
		return propHistoricalGate
	case "prop-emergency-release":
		return propEmptyRelease
	case "item-gate-service-pier":
		return propGrille
	case "item-interlock-arm":
		return propInterlock
	default:
		return ""
	}
}

// propParts is per-item geometry measured by drawLevel. The historical gate
// and its empty housing have no animated or open representation.
func propParts(item directedItem) []rigPart {
	bounds := item.bounds
	var parts []rigPart
	add := func(rect session.WorldRect, color rl.Color) {
		parts = append(parts, rigPart{bounds: rect, color: color})
	}
	switch item.prop {
	case propRestingHook:
		add(session.WorldRect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: 3}, brass)
		add(session.WorldRect{X: bounds.X, Y: bounds.Y, Width: 3, Height: bounds.Height}, brass)
		add(session.WorldRect{X: bounds.X, Y: bounds.Y + bounds.Height - 3, Width: bounds.Width / 3, Height: 3}, brass)
	case propHistoricalGate:
		add(bounds, ink)
		for i := 0; i < 3; i++ {
			board := bounds
			board.Y += float64(i+1) * bounds.Height / 4
			board.Height = 8
			add(board, brass)
		}
	case propEmptyRelease:
		add(bounds, brass)
		bounds.X, bounds.Y = bounds.X+4, bounds.Y+4
		bounds.Width, bounds.Height = max(1, bounds.Width-8), max(1, bounds.Height-8)
		add(bounds, ink)
	case propGrille:
		if item.state == content.StateSaved || item.state == content.StateExposed {
			bounds.Y += bounds.Height
			bounds.Height = 6
			add(bounds, paper)
			return parts
		}
		for i := 0; i < 5; i++ {
			bar := bounds
			bar.X += float64(i) * bounds.Width / 5
			bar.Width = 3
			add(bar, paper)
		}
	case propInterlock:
		add(bounds, slate)
		housing := bounds
		housing.X += bounds.Width / 3
		housing.Width /= 3
		add(housing, brass)
		// Equipment has no head, cuffs, face, blood or human silhouette.
		for i := 0; i < 2; i++ {
			arm := session.WorldRect{X: bounds.X, Y: bounds.Y + float64(i+1)*bounds.Height/3, Width: bounds.Width, Height: 8}
			add(arm, ink)
		}
	default:
		return nil
	}
	return parts
}

func drawDirectedProp(graphics graphicsAPI, view input.Viewport, item directedItem) bool {
	parts := propParts(item)
	for _, part := range parts {
		drawProxyRect(graphics, view, part.bounds, part.color)
	}
	return len(parts) > 0
}

func warningPulse(tick uint64, state content.StateKey, access settings.Accessibility) bool {
	return state == content.StateTelegraph && !access.ReducedMotion && tick%warningPulseTicks < warningPulseTicks/2
}

func cameraLead(velocity float64, access settings.Accessibility) float64 {
	if access.ReducedMotion {
		return 0
	}
	return velocity
}
