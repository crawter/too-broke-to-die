// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"math"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const (
	// LogicalWidth is the fixed presentation width in logical pixels.
	LogicalWidth = 1280.0
	// LogicalHeight is the fixed presentation height in logical pixels.
	LogicalHeight = 720.0

	worldZoom       = 2.25
	worldHalfWidth  = LogicalWidth / (2 * worldZoom)
	worldHalfHeight = LogicalHeight / (2 * worldZoom)
	playerHalfWidth = 14
	playerHeight    = 64
	floorHeadroom   = 80
	cameraDeadZone  = 120
	cameraLeadLimit = 120
	cameraLeadRate  = 600
	landingMargin   = 20
	framingInset    = 5 // Keeps geometry clear of the maximum four-pixel shake.
)

const quayLookout content.EncounterID = "quay-exit"

// Camera is presentation-only. X and Y are world coordinates at screen centre;
// Y increases upward. The caller resets it when the encounter changes.
type Camera struct {
	X, Y        float64
	baseX       float64
	baseY       float64
	look        float64
	initialized bool
}

// Follow applies the camera policy for point markers. Use FollowBounds when
// authored landing areas are available, so their full extents are visible.
func (camera *Camera) Follow(ctx context.Context, player session.Point, velocityX float64, elapsed time.Duration, locked bool, arenaLeft float64, landings []session.Point) {
	defer mon.Task()(&ctx)(nil)
	bounds := make([]session.WorldRect, 0, len(landings))
	for _, point := range landings {
		bounds = append(bounds, session.WorldRect{X: point.X, Y: point.Y})
	}
	if err := camera.FollowBounds(ctx, player, velocityX, elapsed, locked, arenaLeft, bounds); err != nil {
		return // This compatibility method retains the previous camera on invalid input.
	}
}

// FollowBounds simultaneously frames every supplied landing. An impossible or
// invalid constraint returns a content error without changing the camera.
func (camera *Camera) FollowBounds(ctx context.Context, player session.Point, velocityX float64, elapsed time.Duration, locked bool, arenaLeft float64, landings []session.WorldRect) (err error) {
	defer mon.Task()(&ctx)(&err)
	if camera == nil || !validPoint(player) || !validPoint(session.Point{X: velocityX, Y: arenaLeft}) || elapsed < 0 {
		return content.ErrInvalid.New("invalid camera input")
	}
	if err = validateLandings(ctx, landings); err != nil {
		return err
	}
	frame := playerFrame(player)
	if !locked {
		frame = frame.withLandings(landings, landingMargin)
	}
	if locked || !frame.fits() {
		frame = playerFrame(player).withLandings(landings, 0)
	}
	if !frame.fits() {
		return content.ErrInvalid.New("mandatory landing bounds cannot fit in camera")
	}
	next := camera.followPosition(player, velocityX, elapsed)
	if locked {
		anchor := arenaLeft + worldHalfWidth
		next.baseX, next.baseY, next.X, next.Y, next.look = anchor, floorHeadroom, anchor, floorHeadroom, 0
		if !frame.contains(next.X, next.Y) {
			return content.ErrInvalid.New("mandatory landing bounds outside locked arena")
		}
	}
	*camera = frame.clamp(next)
	return nil
}

// followLevel removes decorative lead immediately when reduced motion is
// selected. Failed framing preserves the last valid transform.
func (camera *Camera) followLevel(ctx context.Context, player session.Point, velocity float64, elapsed time.Duration, access settings.Accessibility, landings []session.WorldRect) (err error) {
	defer mon.Task()(&ctx)(&err)

	if camera == nil {
		return content.ErrInvalid.New("missing presentation camera")
	}
	next := *camera
	if access.ReducedMotion {
		next.look = 0
	}
	if err = next.FollowBounds(ctx, player, cameraLead(velocity, access), elapsed, false, 0, landings); err != nil {
		return err
	}
	*camera = next
	return nil
}

// frameSection keeps the near, playable part of a room in view at fixed zoom.
// Explicit landing constraints remain mandatory. Authored platforms and dry
// exits are framed when they can fit together with the player.
func (camera *Camera) frameSection(ctx context.Context, player session.Point, data session.FrameViewData, frame directedFrame, elapsed time.Duration, access settings.Accessibility) (err error) {
	defer mon.Task()(&ctx)(&err)

	next := *camera
	geometry := frame.geometry
	floor := geometry.Floor.Y + geometry.Floor.Height
	if err = next.followLevel(ctx, player, data.Player.Velocity.X, elapsed, access, data.World.Landings); err != nil {
		return err
	}
	allowed := playerFrame(player).withLandings(data.World.Landings, 0)
	if frame.arena && geometry.Bounds.Width >= 2*worldHalfWidth {
		arena := allowed
		arena.minX = max(arena.minX, geometry.Bounds.X+worldHalfWidth)
		arena.maxX = min(arena.maxX, geometry.Bounds.X+geometry.Bounds.Width-worldHalfWidth)
		if arena.fits() {
			allowed = arena
		}
	}

	const lookoutHeight = 70
	const lookoutFloorHeadroom = 45
	const dialogueFloorHeadroom = 120
	if data.World.Encounter == quayLookout {
		next.Y = max(next.Y, floor+worldHalfHeight-lookoutFloorHeadroom)
	}
	if data.State == session.StateScene && data.Scene.Kind == content.UnitDialogue {
		next.Y = min(next.Y, floor+worldHalfHeight-dialogueFloorHeadroom)
	}
	for _, platform := range geometry.OneWay {
		area := session.WorldRect(platform)
		// A long walkway has many valid landing spots, not one full-width target.
		const localLandingWidth = 160
		if area.Width > 2*(worldHalfWidth-landingMargin) {
			area.X = clamp(area.X, area.X+area.Width-localLandingWidth, player.X-localLandingWidth/2)
			area.Width = localLandingWidth
		}
		margin := float64(landingMargin)
		if data.World.Encounter == quayLookout {
			area.Height += lookoutHeight
			// Rook needs clearance from shake, not the extra space reserved
			// for approaching a playable landing.
			margin = framingInset
		}
		allowed = includeLanding(allowed, area, margin)
	}
	for _, hazard := range geometry.Hazards {
		if !atWaitingArea(player, hazard.Waiting) {
			continue
		}
		allowed = includeLanding(allowed, farLanding(geometry, hazard), landingMargin)
	}
	*camera = allowed.clamp(next)
	return nil
}

func atWaitingArea(player session.Point, waiting content.Rect) bool {
	return player.X >= waiting.X && player.X <= waiting.X+waiting.Width && player.Y >= waiting.Y && player.Y <= waiting.Y+waiting.Height
}

// farLanding marks a step's worth of dry floor on the far side of a timed crossing.
func farLanding(geometry content.SectionGeometry, hazard content.BayHazard) session.WorldRect {
	const dryLandingWidth = 32
	x := hazard.Bounds.X + hazard.Bounds.Width
	if hazard.Waiting.X >= x {
		x = hazard.Bounds.X - dryLandingWidth
	}
	x = max(x, geometry.Floor.X)
	width := clamp(0, dryLandingWidth, geometry.Floor.X+geometry.Floor.Width-x)
	return session.WorldRect{X: x, Y: geometry.Floor.Y + geometry.Floor.Height, Width: width}
}

func includeLanding(frame cameraFrame, area session.WorldRect, margin float64) cameraFrame {
	if next := frame.withLandings([]session.WorldRect{area}, margin); next.fits() {
		return next
	}
	if next := frame.withLandings([]session.WorldRect{area}, 0); next.fits() {
		return next
	}
	return frame
}

// followPosition sets the preferred composition before visibility constraints.
func (camera Camera) followPosition(player session.Point, velocity float64, elapsed time.Duration) Camera {
	if !camera.initialized {
		camera.baseX, camera.baseY = player.X, player.Y+floorHeadroom
		camera.initialized = true
	}
	camera.baseX = clamp(player.X-cameraDeadZone, player.X+cameraDeadZone, camera.baseX)
	target := 0.0
	if velocity != 0 {
		target = math.Copysign(cameraLeadLimit, velocity)
	}
	step := elapsed.Seconds() * cameraLeadRate
	camera.look += clamp(-step, step, target-camera.look)
	camera.X = camera.baseX + camera.look
	camera.baseY = clamp(player.Y-floorHeadroom/2, player.Y+floorHeadroom, camera.baseY)
	camera.Y = camera.baseY
	return camera
}

type cameraFrame struct {
	minX, maxX, minY, maxY float64
}

func playerFrame(player session.Point) cameraFrame {
	return cameraFrame{
		minX: player.X + playerHalfWidth + framingInset - worldHalfWidth,
		maxX: player.X - playerHalfWidth - framingInset + worldHalfWidth,
		minY: player.Y + playerHeight + framingInset - worldHalfHeight,
		maxY: player.Y - framingInset + worldHalfHeight,
	}
}

func (frame cameraFrame) withLandings(landings []session.WorldRect, margin float64) cameraFrame {
	for _, area := range landings {
		frame.minX = max(frame.minX, area.X+area.Width-worldHalfWidth+margin)
		frame.maxX = min(frame.maxX, area.X+worldHalfWidth-margin)
		frame.minY = max(frame.minY, area.Y+area.Height-worldHalfHeight+margin)
		frame.maxY = min(frame.maxY, area.Y+worldHalfHeight-margin)
	}
	return frame
}

func (frame cameraFrame) fits() bool {
	return frame.minX <= frame.maxX && frame.minY <= frame.maxY
}

func (frame cameraFrame) contains(x, y float64) bool {
	return x >= frame.minX && x <= frame.maxX && y >= frame.minY && y <= frame.maxY
}

func (frame cameraFrame) clamp(camera Camera) Camera {
	camera.X = clamp(frame.minX, frame.maxX, camera.X)
	camera.Y = clamp(frame.minY, frame.maxY, camera.Y)
	return camera
}

func clamp(low, high, value float64) float64 {
	return max(low, min(high, value))
}

func validateLandings(ctx context.Context, landings []session.WorldRect) (err error) {
	defer mon.Task()(&ctx)(&err)

	for _, area := range landings {
		if !validItem(drawItem{bounds: area}) {
			return content.ErrInvalid.New("invalid landing bounds")
		}
	}
	return nil
}

// Viewport returns the nominal transform before any world-only shake.
func (camera Camera) Viewport(width, height int) input.Viewport {
	if width <= 0 || height <= 0 {
		return input.Viewport{}
	}
	scale := math.Min(float64(width)/LogicalWidth, float64(height)/LogicalHeight)
	w, h := LogicalWidth*scale, LogicalHeight*scale
	return input.Viewport{X: (float64(width) - w) / 2, Y: (float64(height) - h) / 2, Width: w, Height: h, LogicalWidth: LogicalWidth, LogicalHeight: LogicalHeight, Target: input.Point{X: camera.X, Y: camera.Y}, Offset: input.Point{X: LogicalWidth / 2, Y: LogicalHeight / 2}, Zoom: worldZoom}
}

func interpolate(entity session.EntityView, fraction float64) session.Point {
	fraction = math.Max(0, math.Min(1, fraction))
	return session.Point{X: entity.PreviousX + (entity.X-entity.PreviousX)*fraction, Y: entity.PreviousY + (entity.Y-entity.PreviousY)*fraction}
}
