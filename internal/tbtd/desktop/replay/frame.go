// Copyright (C) 2026 crawter
// All rights reserved.

// Package replay describes the sampled-input stream used by desktop qualification.
package replay

import (
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

// Frame carries a sampled command and its expected semantic result. Acknowledge
// releases one real writer response at the same point as in the recorded route.
type Frame struct {
	Input       session.FrameInput
	Acknowledge bool
	Want        State
}

// State tracks deterministic presentation and progress without profile identity.
type State struct {
	Screen  session.AppState
	Save    session.SaveIndicator
	Level   content.LocationID
	Section content.EncounterID
	Tick    uint64
	Unit    string
	Ending  content.EndingID
}

// StateOf reduces a publication to replay checkpoints.
func StateOf(view session.FrameViewData) State {
	return State{
		Screen: view.State, Save: view.Save, Level: view.World.Location,
		Section: view.World.Encounter, Tick: view.World.Tick, Unit: view.Scene.Unit,
		Ending: view.Progress.SealedEnding,
	}
}
