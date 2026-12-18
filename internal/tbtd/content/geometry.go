// Copyright (C) 2026 crawter
// All rights reserved.

package content

// BayFeature describes a named action feature, not a collider.
type BayFeature struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// BayCollider is physical terrain. Player-only barriers allow projectiles
// through; gate and crusher colliders are controlled by their bound actions.
type BayCollider struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Bounds Rect   `json:"bounds"`
}

// BayHazard describes a marked hazard and its safe waiting area. Durations are
// milliseconds; the capitalized JSON field names are part of the data contract.
type BayHazard struct {
	Bounds     Rect
	Waiting    Rect
	WarningMS  int
	ActiveMS   int
	InactiveMS int
	OffsetMS   int
	Lethal     bool
}

// GeometryPoint is a bottom-centre position in world pixels, with Y upward.
type GeometryPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
