// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

const (
	hallTerrain     content.PresentationID = "ART-WORLD-HALL-TERRAIN"
	grateTerrain    content.PresentationID = "ART-WORLD-DROPTHROUGH"
	registryConsole content.PresentationID = "ART-OBJECT-CONSOLE"
)

type pictureFit uint8

const (
	pictureContain pictureFit = iota
	picturePinned
	pictureCover
	pictureTilesAcross
	pictureTilesUp
	pictureCentered
	pictureFloor
	pictureContainLeft
)

// picturePoint locates a feature in the cropped export, from its top left.
type picturePoint struct{ x, y float64 }

func (point picturePoint) faced(mirror bool) picturePoint {
	if mirror {
		point.x = 1 - point.x
	}
	return point
}

func (point picturePoint) world(bounds session.WorldRect) session.Point {
	return session.Point{X: bounds.X + point.x*bounds.Width, Y: bounds.Y + (1-point.y)*bounds.Height}
}

func (point picturePoint) rotated(other picturePoint, width, height float64, angle float32) session.Point {
	x, y := (point.x-other.x)*width, (point.y-other.y)*height
	sin, cos := math.Sincos(float64(angle) * math.Pi / 180)
	return session.Point{X: x*cos - y*sin, Y: -(x*sin + y*cos)}
}

func pinnedBounds(anchor session.Point, pin picturePoint, width, height float64) session.WorldRect {
	return session.WorldRect{X: anchor.X - pin.x*width, Y: anchor.Y - (1-pin.y)*height, Width: width, Height: height}
}

func worldPictures(ctx context.Context, frame directedFrame, resolver AssetResolver, data session.FrameViewData, reducedMotion bool) []directedItem {
	defer mon.Task()(&ctx)(nil)

	items := make([]directedItem, 0, len(frame.items))
	for _, item := range frame.items {
		if item.actor != "" {
			items = appendRigPictures(items, resolver, frame.group, item, data.World.Tick, reducedMotion)
			continue
		}
		switch item.layer {
		case layerBackground:
			item.fit = pictureCover
		case layerLoose:
			switch item.key {
			case "ART-OBJECT-SOL-ARM-LOOSE":
				item.art = pictureArt(resolver, frame.group, item.art, item.key, "ART-OBJECT-SOL-ARM")
			case "ART-OBJECT-SOL-LEG-LOOSE":
				item.art = pictureArt(resolver, frame.group, item.art, item.key, "ART-OBJECT-SOL-LEG")
			}
			if reducedMotion && item.looseState == session.LimbInFlight {
				item.angle = 0
			}
		case layerInteractive, layerStatic:
			items = appendPropPictures(items, resolver, frame.group, item)
			continue
		}
		items = append(items, item)
	}
	return items
}

// pictureArt prefers a scheduled state or canonical key, then its authored
// alias. An existing proxy must not mask an accepted picture of the subject.
func pictureArt(resolver AssetResolver, group string, base resolvedArt, keys ...content.PresentationID) resolvedArt {
	for _, key := range keys {
		if key == "" {
			continue
		}
		art := resolveArt(resolver, group, key)
		if !art.proxy {
			return art
		}
	}
	return base
}

// drawWorldPicture is per-picture work measured by drawLevel. Tile crops are
// expressed in source pixels at the same scale as the full tile.
func drawWorldPicture(graphics graphicsAPI, view input.Viewport, texture rl.Texture2D, item directedItem) {
	var dest rl.Rectangle
	if item.layer == layerBackground {
		// The distant backdrop fills the frame independently of the play plane.
		dest = rl.Rectangle{X: float32(view.X), Y: float32(view.Y), Width: float32(view.Width), Height: float32(view.Height)}
	} else {
		bounds := item.bounds
		if bounds.Width <= 0 || bounds.Height <= 0 {
			return
		}
		point := screenPoint(view, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
		scale := float32(worldScale(view))
		dest = rl.Rectangle{X: point.X, Y: point.Y, Width: float32(bounds.Width) * scale, Height: float32(bounds.Height) * scale}
	}
	if item.prop == propHistoricalGate {
		drawBoardedGateSurround(graphics, view, item, texture)
	}
	if item.key == stairsCart {
		drawCartRail(graphics, view, item, texture)
	}
	drawPlacedPicture(graphics, view, texture, dest, item)
	if item.joints != nil && item.joints.actor != actorAnsel {
		drawOpenCollars(graphics, view, item)
	}
}

func drawPlacedPicture(graphics graphicsAPI, view input.Viewport, texture rl.Texture2D, dest rl.Rectangle, item directedItem) {
	if item.fit != picturePinned {
		drawPicture(graphics, view, texture, dest, item.fit, item.mirror, item.angle, item.tint)
		return
	}
	src := rl.Rectangle{Width: float32(texture.Width), Height: float32(texture.Height)}
	if item.mirror {
		src.Width = -src.Width
	}
	origin := rl.Vector2{X: float32(item.pin.x) * dest.Width, Y: float32(item.pin.y) * dest.Height}
	dest.X += origin.X
	dest.Y += origin.Y
	color := item.tint
	if color.A == 0 {
		color = rl.White
	}
	graphics.texture(texture, src, dest, origin, item.angle, color)
}

// drawPicture uses the same uniform mapping for world and screen pictures.
func drawPicture(graphics graphicsAPI, view input.Viewport, texture rl.Texture2D, dest rl.Rectangle, fit pictureFit, mirror bool, angle float32, color rl.Color) {
	src := rl.Rectangle{Width: float32(texture.Width), Height: float32(texture.Height)}
	if color.A == 0 {
		color = rl.White
	}
	switch fit {
	case pictureCover:
		factor := max(dest.Width/src.Width, dest.Height/src.Height)
		width, height := dest.Width/factor, dest.Height/factor
		src.X, src.Y = (src.Width-width)/2, (src.Height-height)/2
		src.Width, src.Height = width, height
	case pictureFloor:
		// Continue the floor facing beyond the collider into the margins the
		// camera can see. Align repeats to the authored edge during horizontal pans.
		dest.Height = max(dest.Height, float32(view.Y+view.Height)-dest.Y)
		left, right := float32(view.X), float32(view.X+view.Width)
		if dest.X > left {
			step := src.Width * (dest.Height / src.Height)
			if step >= 1 {
				dest.X -= float32(math.Ceil(float64((dest.X-left)/step))) * step
			} else {
				dest.X = left
			}
		}
		dest.Width = right - dest.X
		// The export can have transparent pixels around its painted lip.
		// A solid backing keeps the backdrop from showing through those gaps.
		graphics.rectangle(rl.Rectangle{X: left, Y: dest.Y, Width: right - left, Height: dest.Height}, ink)
		drawPictureTiles(graphics, view, texture, src, dest, pictureTilesAcross, color)
		return
	case pictureTilesAcross, pictureTilesUp:
		drawPictureTiles(graphics, view, texture, src, dest, fit, color)
		return
	case pictureContain, pictureCentered, pictureContainLeft:
		factor := min(dest.Width/src.Width, dest.Height/src.Height)
		width, height := src.Width*factor, src.Height*factor
		if fit != pictureContainLeft {
			dest.X += (dest.Width - width) / 2
		}
		if fit == pictureCentered {
			dest.Y += (dest.Height - height) / 2
		} else {
			dest.Y += dest.Height - height
		}
		dest.Width, dest.Height = width, height
	}
	if mirror {
		src.Width = -src.Width
	}
	var origin rl.Vector2
	if angle != 0 {
		origin = rl.Vector2{X: dest.Width / 2, Y: dest.Height / 2}
		dest.X += origin.X
		dest.Y += origin.Y
	}
	graphics.texture(texture, src, dest, origin, angle, color)
}

func drawPictureTiles(graphics graphicsAPI, view input.Viewport, texture rl.Texture2D, src, dest rl.Rectangle, fit pictureFit, color rl.Color) {
	span, start, end := dest.Width, float32(view.X)-dest.X, float32(view.X+view.Width)-dest.X
	factor := dest.Height / src.Height
	step := src.Width * factor
	if fit == pictureTilesUp {
		span, start, end = dest.Height, float32(view.Y)-dest.Y, float32(view.Y+view.Height)-dest.Y
		factor = dest.Width / src.Width
		step = src.Height * factor
	}
	// Subpixel tiles cannot show their repeating detail. Cover the strip
	// with a single crop rather than emitting thousands of subpixel quads.
	if step < 1 {
		factor = max(dest.Width/src.Width, dest.Height/src.Height)
		src.Width, src.Height = dest.Width/factor, dest.Height/factor
		graphics.texture(texture, src, dest, rl.Vector2{}, 0, color)
		return
	}
	for offset := float32(math.Floor(float64(max(0, start)/step))) * step; offset < min(span, end); offset += step {
		crop, tile := src, dest
		length := min(step, span-offset)
		if fit == pictureTilesUp {
			tile.Y, tile.Height = dest.Y+offset, length
			crop.Height *= length / step
		} else {
			tile.X, tile.Width = dest.X+offset, length
			crop.Width *= length / step
		}
		graphics.texture(texture, crop, tile, rl.Vector2{}, 0, color)
	}
}

func pictureEnvelope(x, y, width, height float64) session.WorldRect {
	width /= worldZoom
	height /= worldZoom
	return session.WorldRect{X: x - width/2, Y: y, Width: width, Height: height}
}
