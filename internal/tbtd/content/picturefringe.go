// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"image"
	"image/color"
	"image/draw"
)

const (
	redFringeMargin = 64
	redFringeDepth  = 4
	paintRadius     = 8
)

func correctRedFringe(ctx context.Context, pixels *image.NRGBA) {
	defer mon.Task()(&ctx)(nil)

	source := image.NewNRGBA(pixels.Bounds())
	draw.Draw(source, source.Bounds(), pixels, pixels.Bounds().Min, draw.Src)
	for y := source.Rect.Min.Y; y < source.Rect.Max.Y; y++ {
		for x := source.Rect.Min.X; x < source.Rect.Max.X; x++ {
			pixel := source.NRGBAAt(x, y)
			if !hasRedFringe(source, x, y, pixel) {
				continue
			}
			if paint, ok := nearbyCleanPaint(source, x, y); ok {
				pixel.R, pixel.G, pixel.B = paint.R, paint.G, paint.B
			} else {
				// Do not leave the saturated rim on fine contours with no nearby opaque paint.
				pixel.R = max(pixel.G, pixel.B)
			}
			pixels.SetNRGBA(x, y, pixel)
		}
	}
}

func hasRedFringe(pixels *image.NRGBA, x, y int, pixel color.NRGBA) bool {
	if !hasSaturatedRed(pixel) {
		return false
	}
	if pixel.A < 255 {
		return true
	}
	for dy := -redFringeDepth; dy <= redFringeDepth; dy++ {
		for dx := -redFringeDepth; dx <= redFringeDepth; dx++ {
			if pixels.NRGBAAt(x+dx, y+dy).A == 0 {
				return true
			}
		}
	}
	return false
}

func hasSaturatedRed(pixel color.NRGBA) bool {
	return pixel.A > 0 && int(pixel.R)-int(max(pixel.G, pixel.B)) >= redFringeMargin
}

func nearbyCleanPaint(pixels *image.NRGBA, x, y int) (color.NRGBA, bool) {
	bestDistance := paintRadius*paintRadius + 1
	var best color.NRGBA
	for dy := -paintRadius; dy <= paintRadius; dy++ {
		for dx := -paintRadius; dx <= paintRadius; dx++ {
			distance := dx*dx + dy*dy
			if distance >= bestDistance {
				continue
			}
			paint := pixels.NRGBAAt(x+dx, y+dy)
			if paint.A != 255 || hasSaturatedRed(paint) || hasGreenScreenResidue(paint) {
				continue
			}
			best, bestDistance = paint, distance
		}
	}
	return best, best.A != 0
}
