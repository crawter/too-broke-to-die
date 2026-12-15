// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"math"
)

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func validRect(rect Rect) bool {
	return finite(rect.X) && finite(rect.Y) && finite(rect.Width) && finite(rect.Height) &&
		rect.Width > 0 && rect.Height > 0 && finite(rect.X+rect.Width) && finite(rect.Y+rect.Height)
}

func overlaps(a, b Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func inside(inner, outer Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func duration(value int64) bool { return value > 0 && value <= 24*60*60*1000 }

func validRole(role ObjectRole) bool {
	switch role {
	case RoleCheckpoint, RoleRefill, RoleConsole, RoleBypass, RoleSwitch, RoleTerminal,
		RoleTrolley, RolePad, RoleCrusher, RoleActor, RolePlate, RoleCrate,
		RoleGate, RoleLatch, RoleRefuge, RolePaddle, RoleFuse, RoleRecorder, RoleCamera:
		return true
	default:
		return false
	}
}
