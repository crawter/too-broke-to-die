// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// HazardPhase describes the authoritative station interval.
type HazardPhase string

const (
	// HazardDormant is visible before a station starts.
	HazardDormant HazardPhase = "dormant"
	// HazardWarning marks a station about to activate.
	HazardWarning HazardPhase = "warning"
	// HazardActive marks the interval in which a station can cause damage.
	HazardActive HazardPhase = "active"
	// HazardSafe marks the inactive interval between activations.
	HazardSafe HazardPhase = "inactive"
)

// HazardView contains marked danger and its waiting floor.
type HazardView struct {
	ID       string
	Kind     string
	Bounds   Rect
	Waiting  Rect
	Phase    HazardPhase
	Lethal   bool
	HeldOpen bool
}

type encounterState struct {
	hazards []content.BayHazard
	elapsed int
}

func cloneEncounter(state encounterState) encounterState {
	state.hazards = slices.Clone(state.hazards)
	return state
}

func msTicks(ms int) int { return (ms*120 + 999) / 1000 }

func (world *World) stationViews() []HazardView {
	if world.level == nil {
		return nil
	}
	return world.levelHazards()
}

// Hazards returns a detached, stable-order view of station phases.
func (world *World) Hazards(ctx context.Context) []HazardView {
	defer mon.Task()(&ctx)(nil)
	if world == nil {
		return nil
	}
	return world.stationViews()
}

func (world *World) copyEncounterWorld(ctx context.Context) *World {
	defer mon.Task()(&ctx)(nil)
	result := *world
	result.state, result.previous = cloneState(world.state), cloneState(world.previous)
	result.combat, result.limbs, result.feces = cloneCombat(world.combat), cloneLimbs(world.limbs), cloneFeces(world.feces)
	result.objects, result.service = cloneObjects(world.objects), copyService(world.service)
	result.encounter = cloneEncounter(world.encounter)
	result.boss = cloneBoss(world.boss)
	result.lethal = slices.Clone(world.lethal)
	return &result
}

// predictHazardHits uses the real solver on an isolated copy. Prediction cannot
// publish evidence, resource consumption, damage or a campaign transition.
func (world *World) predictHazardHits(ctx context.Context, command ServiceCommand, stations []HazardView) (_ []DamageHit, err error) {
	defer mon.Task()(&ctx)(&err)
	needed := false
	for _, station := range stations {
		needed = needed || station.Phase == HazardActive
	}
	if !needed {
		return nil, nil
	}
	trial := world.copyEncounterWorld(ctx)
	command.Objects.Feces.Limb.Combat.Hits = nil
	if err = trial.StepServices(ctx, command); err != nil {
		return nil, err
	}
	var hits []DamageHit
	for i, station := range stations {
		if station.Phase != HazardActive || trial.protected(trial.state.Player.Bounds) || !sweptOverlap(world.state.Player.Bounds, trial.state.Player.Bounds, station.Bounds) {
			continue
		}
		kind, amount := OrdinaryDamage, 15
		if station.Lethal {
			kind, amount = LethalDamage, 100
		}
		hazard := world.encounter.hazards[i]
		cycleTicks := msTicks(hazard.WarningMS) + msTicks(hazard.ActiveMS) + msTicks(hazard.InactiveMS)
		cycle := (world.encounter.elapsed - msTicks(hazard.OffsetMS)) / cycleTicks
		hits = append(hits, DamageHit{Attacker: station.ID, Attack: fmt.Sprint(cycle), Kind: kind, Amount: amount, Direction: 1})
	}
	return hits, nil
}

func sweptOverlap(from, to, area Rect) bool {
	if overlaps(from, area) || overlaps(to, area) {
		return true
	}
	_, hit := impactTime(from, Vector{X: to.X - from.X, Y: to.Y - from.Y}, Collider{Kind: Solid, Bounds: area})
	return hit
}
