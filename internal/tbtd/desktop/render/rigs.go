// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

// Four luminance bands keep silhouettes, structure, brass and paper separate.
var (
	ink      = rl.Color{R: 16, G: 28, B: 32, A: 255}
	deepTeal = rl.Color{R: 33, G: 57, B: 62, A: 255}
	slate    = rl.Color{R: 70, G: 91, B: 99, A: 255}
	brass    = rl.Color{R: 157, G: 143, B: 102, A: 255}
	paper    = rl.Color{R: 239, G: 235, B: 215, A: 255}
	lamp     = rl.Color{R: 205, G: 177, B: 112, A: 255}
	danger   = rl.Color{R: 235, G: 78, B: 42, A: 255}
)

type actorKind string

const (
	actorSol      actorKind = "sol"
	actorRook     actorKind = "rook"
	actorGuard    actorKind = "guard"
	actorAnsel    actorKind = "ansel"
	actorWren     actorKind = "wren"
	actorHale     actorKind = "hale"
	actorThessaly actorKind = "thessaly"
	actorAdult    actorKind = "adult"
)

type rigSlot string

const (
	slotCore  rigSlot = "core"
	slotHead  rigSlot = "head"
	slotLA    rigSlot = "left-arm"
	slotRA    rigSlot = "right-arm"
	slotLL    rigSlot = "left-leg"
	slotRL    rigSlot = "right-leg"
	slotCuff  rigSlot = "collar"
	slotHook  rigSlot = "hook"
	slotPin   rigSlot = "pinned-sleeve"
	slotHorn  rigSlot = "hearing-horn"
	slotApron rigSlot = "apron"
	slotLens  rigSlot = "spectacle"
	slotRing  rigSlot = "ring"
	slotWrit  rigSlot = "writ"
)

type rigPart struct {
	slot   rigSlot
	bounds session.WorldRect
	color  rl.Color
}

// actorIdentity uses explicit identities, never substrings of an authored name.
// Semantic keys retain the directed silhouette even without an asset binding.
func actorIdentity(key content.PresentationID, asset string) actorKind {
	switch key {
	case "CHR-SOL":
		return actorSol
	case "CHR-ROOK", "TXT-LANTERN-QUAY-ROOK", "TXT-BRASS-STAIRS-ROOK", "TXT-COUNTING-HOUSE-GATE-ROOK", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED", "TXT-COUNTING-HOUSE-HALL-ROOK", "TXT-HALL-ROOK", "TXT-CLOSING-SEAL-ROOK":
		return actorRook
	case "CHR-GUARD", "TXT-LANTERN-QUAY-GUARD", "TXT-BRASS-STAIRS-GUARD", "TXT-BRASS-STAIRS-BAILIFF", "TXT-TALLY-LOFT-GUARD", "TXT-TALLY-LOFT-DOOR-GUARD", "TXT-HALL-PATROL", "TXT-HALL-GUARD":
		return actorGuard
	case "CHR-ANSEL", "TXT-TALLY-LOFT-ANSEL", "TXT-PIER-NINE-ANSEL", "TXT-COUNTING-HOUSE-GATE-ANSEL", "TXT-SUTURE-ANNEX-ANSEL", "TXT-DROWNED-PUMPS-ANSEL", "TXT-VAULT-ANSEL", "TXT-CLOSING-SEAL-ANSEL":
		return actorAnsel
	case "CHR-WREN", "TXT-TALLY-LOFT-WREN", "TXT-COUNTING-HOUSE-GATE-WREN", "TXT-DROWNED-PUMPS-WREN", "TXT-VAULT-WREN", "TXT-CLOSING-SEAL-WREN":
		return actorWren
	case "CHR-HALE", "TXT-COUNTING-HOUSE-HALL-HALE", "TXT-HALL-HALE", "TXT-CLOSING-SEAL-HALE":
		return actorHale
	case "CHR-THESSALY", "TXT-SUTURE-ANNEX-THESSALY", "TXT-VAULT-THESSALY":
		return actorThessaly
	}
	switch asset {
	case "char-sol-core":
		return actorSol
	case "char-rook-core":
		return actorRook
	case "char-bailiff-core":
		return actorGuard
	case "char-ansel-core", "char-ansel-down":
		return actorAnsel
	case "char-wren-sheet":
		return actorWren
	case "char-hale-sheet":
		return actorHale
	case "char-thessaly-sheet":
		return actorThessaly
	}
	return actorAdult
}

// rigParts is per-actor geometry measured by directedPlan/drawLevel. Anatomical
// slots keep their screen-side anchors when facing changes; only the nose turns.
// Proxy rigs have no flash, shake or decorative motion.
func rigParts(actor actorKind, mask, bright [4]bool, facing int, state content.StateKey) []rigPart {
	if actor == actorWren {
		facing = 1
	}
	coat := ink
	if actor == actorThessaly {
		coat = slate
	}
	parts := []rigPart{
		{slot: slotCore, bounds: session.WorldRect{X: -11, Y: 24, Width: 22, Height: 28}, color: coat},
		{slot: slotHead, bounds: session.WorldRect{X: -7, Y: 52, Width: 14, Height: 12}, color: paper},
		{slot: slotHead, bounds: session.WorldRect{X: -7, Y: 61, Width: 14, Height: 4}, color: ink},
	}
	if facing < 0 {
		parts = append(parts, rigPart{slot: slotHead, bounds: session.WorldRect{X: -9, Y: 55, Width: 2, Height: 4}, color: paper})
	} else {
		parts = append(parts, rigPart{slot: slotHead, bounds: session.WorldRect{X: 7, Y: 55, Width: 2, Height: 4}, color: paper})
	}
	slots := [4]rigSlot{slotLA, slotRA, slotLL, slotRL}
	bounds := [4]session.WorldRect{
		{X: -17, Y: 26, Width: 6, Height: 23},
		{X: 11, Y: 26, Width: 6, Height: 23},
		{X: -10, Y: 0, Width: 8, Height: 25},
		{X: 2, Y: 0, Width: 8, Height: 25},
	}
	articulated := actor == actorSol || actor == actorRook || actor == actorGuard
	for i, slot := range slots {
		present := mask[i]
		if !articulated {
			present = true
		}
		if actor == actorWren && i == 0 {
			present = false
		}
		if actor == actorAnsel && i < 2 {
			continue
		}
		color := coat
		if actor == actorSol {
			color = brass
			if bright[i] {
				color = lamp
			}
		}
		if actor == actorRook && i == 2 {
			color = paper
		}
		if present {
			parts = append(parts, rigPart{slot: slot, bounds: bounds[i], color: color})
		}
		if articulated {
			collar := bounds[i]
			collar.Y += collar.Height - 3
			collar.Height = 3
			collarColor := brass
			if actor == actorSol && bright[i] {
				collarColor = lamp
			}
			parts = append(parts, rigPart{slot: slotCuff, bounds: collar, color: collarColor})
		}
	}
	switch actor {
	case actorRook:
		parts = append(parts,
			rigPart{slot: slotHead, bounds: session.WorldRect{X: -9, Y: 63, Width: 20, Height: 4}, color: ink},
			rigPart{slot: slotHook, bounds: session.WorldRect{X: 18, Y: 15, Width: 3, Height: 22}, color: brass},
			rigPart{slot: slotHook, bounds: session.WorldRect{X: 15, Y: 15, Width: 6, Height: 3}, color: brass})
	case actorWren:
		parts = append(parts, rigPart{slot: slotPin, bounds: session.WorldRect{X: -15, Y: 39, Width: 6, Height: 3}, color: brass})
	case actorAnsel:
		parts[0].bounds = session.WorldRect{X: -14, Y: 22, Width: 28, Height: 30}
		parts = append(parts, rigPart{slot: slotHorn, bounds: session.WorldRect{X: 10, Y: 50, Width: 10, Height: 6}, color: brass})
	case actorHale:
		parts = append(parts,
			rigPart{slot: slotCuff, bounds: session.WorldRect{X: -17, Y: 26, Width: 6, Height: 4}, color: paper},
			rigPart{slot: slotCuff, bounds: session.WorldRect{X: 11, Y: 26, Width: 6, Height: 4}, color: paper},
			rigPart{slot: slotRing, bounds: session.WorldRect{X: 14, Y: 24, Width: 3, Height: 2}, color: brass})
	case actorThessaly:
		parts = append(parts,
			rigPart{slot: slotApron, bounds: session.WorldRect{X: -8, Y: 24, Width: 16, Height: 23}, color: paper},
			rigPart{slot: slotLens, bounds: session.WorldRect{X: -6, Y: 56, Width: 5, Height: 4}, color: ink},
			rigPart{slot: slotLens, bounds: session.WorldRect{X: 1, Y: 56, Width: 5, Height: 4}, color: ink})
	}
	if actor == actorRook && state == content.StateDefeated {
		for i := range parts {
			if parts[i].slot == slotHook {
				parts[i].bounds.X += 48
				parts[i].bounds.Y = 0
				continue
			}
			parts[i].bounds.Y *= .65
		}
		parts = append(parts, rigPart{slot: slotWrit, bounds: session.WorldRect{X: -21, Y: 20, Width: 12, Height: 8}, color: paper})
	}
	if actor == actorAnsel && state == content.StateFailed {
		for i := range parts {
			bounds := parts[i].bounds
			parts[i].bounds = session.WorldRect{X: bounds.Y - 32, Y: bounds.X + 18, Width: bounds.Height, Height: bounds.Width}
		}
	}
	return parts
}

// directedRigParts is per-actor geometry measured by drawLevel. The placed
// winded presentation has a separately authored hook object, not a held hook.
func directedRigParts(item directedItem) []rigPart {
	state := item.state
	winded := item.key == windedRook
	if winded {
		state = content.StateDefeated
	}
	parts := rigParts(item.actor, item.mask, item.bright, item.facing, state)
	if !winded {
		return parts
	}
	visible := parts[:0]
	for _, part := range parts {
		if part.slot != slotHook {
			visible = append(visible, part)
		}
	}
	return visible
}

// publishedMask is per-actor work measured by directedPlan. An absent part
// handoff uses the intact proxy; an explicit core-only rig has four empty slots.
func publishedMask(parts []session.VisualPart) [4]bool {
	if len(parts) == 0 {
		return [4]bool{true, true, true, true}
	}
	var mask [4]bool
	for _, part := range parts {
		switch rigSlot(part.Slot) {
		case slotLA:
			mask[0] = true
		case slotRA:
			mask[1] = true
		case slotLL:
			mask[2] = true
		case slotRL:
			mask[3] = true
		}
	}
	return mask
}
