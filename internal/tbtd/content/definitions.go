// Copyright (C) 2026 crawter
// All rights reserved.

package content

// Rect is an axis-aligned rectangle in world pixels.
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// ObjectRole identifies gameplay purpose independently of a displayed label.
type ObjectRole string

const (
	RoleCheckpoint ObjectRole = "CHECKPOINT"
	RoleRefill     ObjectRole = "REFILL"
	RoleConsole    ObjectRole = "CONSOLE"
	RoleBypass     ObjectRole = "BYPASS"
	RoleSwitch     ObjectRole = "SWITCH"
	RoleTerminal   ObjectRole = "TERMINAL"
	RoleTrolley    ObjectRole = "TROLLEY"
	RolePad        ObjectRole = "PAD"
	RoleCrusher    ObjectRole = "CRUSHER"
	RoleActor      ObjectRole = "ACTOR"
	RolePlate      ObjectRole = "PLATE"
	RoleCrate      ObjectRole = "CRATE"
	RoleGate       ObjectRole = "GATE"
	RoleLatch      ObjectRole = "LATCH"
	RoleRefuge     ObjectRole = "REFUGE"
	RolePaddle     ObjectRole = "PADDLE"
	RoleFuse       ObjectRole = "FUSE"
	RoleRecorder   ObjectRole = "RECORDER"
	RoleCamera     ObjectRole = "CAMERA"
)

// Object binds an interactive object to its section and optional task.
type Object struct {
	ID           ObjectID       `json:"id"`
	Encounter    EncounterID    `json:"encounter"`
	Deed         DeedID         `json:"deed,omitempty"`
	Role         ObjectRole     `json:"role,omitempty"`
	Presentation PresentationID `json:"presentation,omitempty"`
}

// Anchor places the player's bottom-center point in a safe section.
type Anchor struct {
	ID        AnchorID    `json:"id"`
	Encounter EncounterID `json:"encounter"`
	X         float64     `json:"x"`
	Y         float64     `json:"y"`
}

// Deed is the retained service contract for one non-repeatable task receipt.
type Deed struct {
	ID DeedID `json:"id"`

	Encounter EncounterID `json:"encounter"`

	Anchor AnchorID `json:"anchor"`

	Prerequisites []DeedID `json:"prerequisites"`

	Objects []ObjectID `json:"objects"`

	Defeated []EncounterID `json:"defeated,omitempty"`

	Observations []ObservationID `json:"observations,omitempty"`

	Checkpoints []CheckpointID `json:"checkpoints,omitempty"`

	Title PresentationID `json:"title"`

	HoldMilliseconds int64 `json:"hold_ms"`
}

// Gate declares the durable proof required for route access.
type Gate struct {
	ID           GateID          `json:"id"`
	Deeds        []DeedID        `json:"deeds"`
	Defeated     []EncounterID   `json:"defeated"`
	Observations []ObservationID `json:"observations,omitempty"`
	Checkpoints  []CheckpointID  `json:"checkpoints,omitempty"`
}

// Mode controls authored level validation, not release qualification.
type Mode uint8

// Incremental permits registered references into absent levels.
const Incremental Mode = 0
