// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"image"
	"image/color"
)

const (
	redFringeMargin = 64
	redFringeDepth  = 4
	paintRadius     = 8
)

func correctRedFringe(ctx context.Context, pixels *image.NRGBA) {
	defer mon.Task()(&ctx)(nil)

	// Delay each write until no later search can see the original row.
	// This prevents recoloured pixels from becoming replacement paint.
	bounds := pixels.Bounds()
	delay := max(paintRadius, redFringeDepth)
	rows := min(delay+1, bounds.Dy())
	pending := image.NewNRGBA(image.Rect(bounds.Min.X, 0, bounds.Max.X, rows))
	rowBytes := bounds.Dx() * 4
	for y := range bounds.Dy() {
		at := bounds.Min.Y + y
		slot := y % rows
		sourceOffset := pixels.PixOffset(bounds.Min.X, at)
		copy(pending.Pix[slot*rowBytes:], pixels.Pix[sourceOffset:sourceOffset+rowBytes])
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := pixels.NRGBAAt(x, at)
			if !hasRedFringe(pixels, x, at, pixel) {
				continue
			}
			if paint, ok := nearbyCleanPaint(pixels, x, at); ok {
				pixel.R, pixel.G, pixel.B = paint.R, paint.G, paint.B
			} else {
				// Do not leave the saturated rim on fine contours with no nearby opaque paint.
				pixel.R = max(pixel.G, pixel.B)
			}
			pending.SetNRGBA(x, slot, pixel)
		}
		if y >= delay {
			copyPictureRow(pixels, pending, y-delay)
		}
	}
	for y := max(0, bounds.Dy()-delay); y < bounds.Dy(); y++ {
		copyPictureRow(pixels, pending, y)
	}
}

func copyPictureRow(pixels, pending *image.NRGBA, row int) {
	width := pixels.Rect.Dx() * 4
	dst := row * pixels.Stride
	src := (row % pending.Rect.Dy()) * pending.Stride
	copy(pixels.Pix[dst:dst+width], pending.Pix[src:src+width])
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
