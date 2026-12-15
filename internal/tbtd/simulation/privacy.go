// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"too-broke-to-die/internal/tbtd/content"
)

func (world *World) privacyImpacts() {
	service := &world.service
	for _, impact := range world.feces.impacts {
		if impact.Kind != "receptor" {
			continue
		}
		if impact.Target != string(service.roles[content.RoleCamera]) || impact.Ticket != service.attempt.Deed {
			service.invalid = "invalid_camera_target"
			continue
		}
		if !service.recorder {
			service.fouled = true
			world.failService()
			return
		}
		if service.timed != nil {
			elapsed := world.state.Tick - service.clockStart
			// The stamped interval bounds conversion and rejects an expired trial.
			maximum := uint64(service.timed.StampedTicks) + uint64(service.timed.ToleranceTicks)
			if elapsed == 0 || elapsed > maximum || elapsed > uint64(^uint(0)>>1) {
				world.failService()
				return
			}
			service.measured = int(elapsed)
			difference := service.measured - service.timed.StampedTicks
			if difference < -service.timed.ToleranceTicks || difference > service.timed.ToleranceTicks {
				world.failService()
				return
			}
		}
		service.camera = true
	}
}
