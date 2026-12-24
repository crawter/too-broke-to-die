// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"image"
	"image/color"
	"slices"
)

const (
	outlineSamples     = 4
	maxOutlineVertices = 1024
)

// pictureOutline is a hand-traced matte in source pixel coordinates. Rings use
// even-odd fill so a ring inside the silhouette can clear an enclosed gap.
type pictureOutline struct {
	Width  int        `json:"width"`
	Height int        `json:"height"`
	Rings  [][][2]int `json:"rings"`
}

func (outline *pictureOutline) apply(ctx context.Context, pixels *image.NRGBA, key color.NRGBA) (err error) {
	defer mon.Task()(&ctx)(&err)

	vertices := 0
	for _, ring := range outline.Rings {
		vertices += len(ring)
		if len(ring) < 3 || vertices > maxOutlineVertices {
			return ErrInvalid.New("invalid cut-out outline vertex count")
		}
		for _, point := range ring {
			if point[0] <= 0 || point[0] >= outline.Width || point[1] <= 0 || point[1] >= outline.Height {
				return ErrInvalid.New("cut-out outline must lie inside the source frame")
			}
		}
	}
	if vertices == 0 || outline.Width <= 0 || outline.Height <= 0 {
		return ErrInvalid.New("cut-out outline requires a source size and a contour")
	}
	if pixels.Bounds().Size() != image.Pt(outline.Width, outline.Height) {
		if !pixels.Opaque() && pixels.Rect.Dx() < outline.Width && pixels.Rect.Dy() < outline.Height {
			return nil // An already cropped cut-out does not use the source coordinates.
		}
		return ErrInvalid.New("cut-out outline does not match the source size")
	}

	crossings := make([]float64, 0, vertices)
	coverage := make([]int, outline.Width)
	blackMatte := key.R == 0 && key.G == 0 && key.B == 0
	const fullCoverage = outlineSamples * outlineSamples
	for y := range outline.Height {
		if err = ctx.Err(); err != nil {
			return err
		}
		clear(coverage)
		for sample := range outlineSamples {
			row := float64(y) + (float64(sample)+0.5)/outlineSamples
			crossings = outline.crossingsAt(crossings[:0], row)
			slices.Sort(crossings)
			for i := 1; i < len(crossings); i += 2 {
				accumulateCoverage(coverage, crossings[i-1], crossings[i])
			}
		}
		for x, samples := range coverage {
			offset := pixels.PixOffset(x+pixels.Rect.Min.X, y+pixels.Rect.Min.Y)
			alpha := (int(pixels.Pix[offset+3])*samples + fullCoverage/2) / fullCoverage
			if alpha == 0 {
				clear(pixels.Pix[offset : offset+4])
				continue
			}
			if blackMatte {
				// The outline owns visibility. Lift near-black paint out of the
				// reserved matte range without punching holes in the subject.
				rgb := pixels.Pix[offset : offset+3]
				brightest := max(rgb[0], rgb[1], rgb[2])
				if brightest <= backgroundTolerance {
					lift := backgroundTolerance + 1 - brightest
					for channel := range rgb {
						rgb[channel] += lift
					}
				}
			}
			pixels.Pix[offset+3] = uint8(alpha) // Coverage is at most fullCoverage.
		}
	}
	return nil
}

func (outline *pictureOutline) crossingsAt(crossings []float64, row float64) []float64 {
	for _, ring := range outline.Rings {
		previous := ring[len(ring)-1]
		for _, next := range ring {
			if (float64(previous[1]) > row) != (float64(next[1]) > row) {
				fraction := (row - float64(previous[1])) / float64(next[1]-previous[1])
				crossings = append(crossings, float64(previous[0])+fraction*float64(next[0]-previous[0]))
			}
			previous = next
		}
	}
	return crossings
}

func accumulateCoverage(coverage []int, left, right float64) {
	// Endpoints are inside the frame. Visit subpixel centres only in this span.
	for subpixel := int(left * outlineSamples); subpixel < len(coverage)*outlineSamples; subpixel++ {
		centre := (float64(subpixel) + 0.5) / outlineSamples
		if centre >= right {
			break
		}
		if centre >= left {
			coverage[subpixel/outlineSamples]++
		}
	}
}
