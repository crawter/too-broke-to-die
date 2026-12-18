// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// Diagnostic associates a solver problem with the affected encounter and body.
type Diagnostic struct {
	Name      string
	Encounter content.EncounterID
	Entity    string
}

// State is an independent copy of one authoritative tick, not a live world.
type State struct {
	Tick         uint64
	Location     content.LocationID
	Encounter    content.EncounterID
	Anchor       content.AnchorID
	Mode         string
	ActiveTicket content.DeedID
	Objective    string
	BossActive   bool
	Player       Body
	HasPlayer    bool
	Health       int
	Limbs        int
	Feces        int
	Routes       []content.GateID
	Receipts     []content.DeedID
	Defeated     []content.EncounterID
	Entities     []Entity
	Platforms    []Platform
	Diagnostics  []Diagnostic
}

func cloneState(state State) State {
	state.Routes = slices.Clone(state.Routes)
	state.Receipts = slices.Clone(state.Receipts)
	state.Defeated = slices.Clone(state.Defeated)
	state.Entities = slices.Clone(state.Entities)
	state.Platforms = slices.Clone(state.Platforms)
	state.Diagnostics = slices.Clone(state.Diagnostics)
	return state
}

// Snapshot owns previous and current states. Interpolation is presentation only.
type Snapshot struct {
	previous State
	current  State
}

// Data returns isolated copies of both states.
func (snapshot Snapshot) Data(ctx context.Context) (State, State) {
	defer mon.Task()(&ctx)(nil)
	return cloneState(snapshot.previous), cloneState(snapshot.current)
}

// Snapshot captures both authoritative states for a presentation consumer.
func (world *World) Snapshot(ctx context.Context) Snapshot {
	defer mon.Task()(&ctx)(nil)
	return Snapshot{previous: cloneState(world.previous), current: cloneState(world.state)}
}
