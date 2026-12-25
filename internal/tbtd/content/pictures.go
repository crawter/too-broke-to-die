// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

var _ image.Image = rgbaPicture{}

const (
	pictureDirectory    = "content/art"
	maxImageDimension   = 2048
	maxPaintedPixels    = 16384 * 16384
	maxPaintedBytes     = 1 << 30
	marginAlpha         = 8
	backgroundTolerance = 8
	whiteScreenMinimum  = 239
	greenScreenMargin   = 64
)

type faintReach uint8

const (
	unlimitedFaintReach faintReach = 0
	screenHazeReach     faintReach = 8
)

type pictureKeyMode uint8

const (
	keyUniform pictureKeyMode = iota
	keyWhiteScreen
	keyGreenScreen
)

type pictureSidecar struct {
	Cutout           bool            `json:"cutout"`
	Background       string          `json:"background,omitempty"`
	LogicalWidth     int             `json:"logical_width"`
	LogicalHeight    int             `json:"logical_height"`
	SHA256           string          `json:"sha256,omitempty"`
	Outline          *pictureOutline `json:"outline,omitempty"`
	CleanGreenFringe bool            `json:"clean_green_fringe,omitempty"`
	CleanRedFringe   bool            `json:"clean_red_fringe,omitempty"`
}

func cutoutFaintReach(name string) faintReach {
	switch name {
	case "char-annex-nurse.png", "item-gate-service-pier.png", "item-rail-cart.png", "item-switch.png", "terrain-hall.png", "terrain-quay.png":
		return screenHazeReach
	default:
		return unlimitedFaintReach
	}
}

func (sidecar pictureSidecar) key() (color.NRGBA, error) {
	if sidecar.LogicalWidth <= 0 || sidecar.LogicalHeight <= 0 {
		return color.NRGBA{}, ErrInvalid.New("logical dimensions must be positive")
	}
	if sidecar.Outline != nil && !sidecar.Cutout {
		return color.NRGBA{}, ErrInvalid.New("only cut-outs declare an outline")
	}
	if (sidecar.CleanGreenFringe || sidecar.CleanRedFringe) && (!sidecar.Cutout || sidecar.Outline != nil || !strings.EqualFold(sidecar.Background, "#00FF00")) {
		return color.NRGBA{}, ErrInvalid.New("fringe colour correction requires a green-screen cut-out without an outline")
	}
	if !sidecar.Cutout && sidecar.Background == "" {
		return color.NRGBA{}, nil
	}
	if !sidecar.Cutout || len(sidecar.Background) != len("#RRGGBB") || sidecar.Background[0] != '#' {
		return color.NRGBA{}, ErrInvalid.New("only cut-outs declare a background, as #RRGGBB")
	}
	rgb, err := hex.DecodeString(sidecar.Background[1:])
	if err != nil {
		return color.NRGBA{}, ErrInvalid.New("invalid background color")
	}
	key := color.NRGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
	if matchesBackground(key, color.NRGBA{R: 255, B: 255, A: 255}) {
		return color.NRGBA{}, ErrInvalid.New("magenta is not a cut-out background")
	}
	return key, nil
}

// rgbaPicture keeps the PNG encoder from dropping the alpha channel on opaque frames.
type rgbaPicture struct{ *image.NRGBA }

func (rgbaPicture) Opaque() bool { return false }

// ProcessPictures prepares the pictures independently of runtime bindings.
// root is the borrowed repository root; no files outside its art directory are written.
func ProcessPictures(ctx context.Context, root *os.Root) (err error) {
	defer mon.Task()(&ctx)(&err)

	if root == nil {
		return ErrInvalid.New("missing picture repository root")
	}
	art, err := root.OpenRoot(pictureDirectory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return Error.Wrap(err)
	}
	defer func() { err = errors.Join(err, art.Close()) }()

	return visitPictures(ctx, art.FS(), func(ctx context.Context, name string) error {
		return processPicture(ctx, art, name)
	})
}

func visitPictures(ctx context.Context, filesystem fs.FS, visit func(context.Context, string) error) (err error) {
	defer mon.Task()(&ctx)(&err)

	entries, err := fs.ReadDir(filesystem, ".")
	if err != nil {
		return Error.Wrap(err)
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		if !strings.EqualFold(".png", path.Ext(entry.Name())) {
			continue
		}
		if !entry.Type().IsRegular() {
			return ErrInvalid.New("%s: expected a regular picture file", entry.Name())
		}
		if err = visit(ctx, entry.Name()); err != nil {
			return fmt.Errorf("%s: %w", entry.Name(), err)
		}
	}
	return nil
}

func processPicture(ctx context.Context, art *os.Root, name string) (err error) {
	defer mon.Task()(&ctx)(&err)

	filesystem := art.FS()
	metadataName := strings.TrimSuffix(name, path.Ext(name)) + ".json"
	var sidecar pictureSidecar
	if err = readLevelDocument(ctx, filesystem, metadataName, &sidecar); err != nil {
		return err
	}
	key, err := sidecar.key()
	if err != nil {
		return err
	}
	decoded, err := decodePicture(ctx, art, name, sidecar.SHA256)
	if err != nil || decoded == nil {
		return err
	}
	pixels, err := preparePicture(ctx, decoded, sidecar, key, cutoutFaintReach(name))
	if err != nil {
		return err
	}
	var output bytes.Buffer
	if err = png.Encode(&output, rgbaPicture{pixels}); err != nil {
		return Error.Wrap(err)
	}
	sidecar.SHA256 = fmt.Sprintf("%x", sha256.Sum256(output.Bytes()))
	metadata, err := json.MarshalIndent(sidecar, "", "  ")
	if err != nil {
		return Error.Wrap(err)
	}
	if err = replacePictureFile(ctx, art, name, output.Bytes()); err != nil {
		return err
	}
	return replacePictureFile(ctx, art, metadataName, append(metadata, '\n'))
}

// decodePicture returns no image when the source already matches the prepared digest.
func decodePicture(ctx context.Context, art *os.Root, name, preparedDigest string) (_ image.Image, err error) {
	defer mon.Task()(&ctx)(&err)

	file, err := art.Open(name)
	if err != nil {
		return nil, Error.Wrap(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	info, err := file.Stat()
	if err != nil {
		return nil, Error.Wrap(err)
	}
	if info.Size() > maxPaintedBytes {
		return nil, ErrInvalid.New("painted PNG exceeds size limit")
	}
	source := io.NewSectionReader(file, 0, info.Size())
	config, err := png.DecodeConfig(source)
	if err != nil {
		return nil, ErrInvalid.Wrap(err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxPaintedPixels/config.Height {
		return nil, ErrInvalid.New("painted PNG exceeds pixel limit")
	}
	if preparedDigest != "" {
		digest := sha256.New()
		if _, err = io.Copy(digest, io.NewSectionReader(file, 0, info.Size())); err != nil {
			return nil, Error.Wrap(err)
		}
		if hex.EncodeToString(digest.Sum(nil)) == preparedDigest {
			return nil, nil
		}
	}
	decoded, err := png.Decode(io.NewSectionReader(file, 0, info.Size()))
	if err != nil {
		return nil, ErrInvalid.Wrap(err)
	}
	return decoded, nil
}

func preparePicture(ctx context.Context, decoded image.Image, sidecar pictureSidecar, key color.NRGBA, reach faintReach) (_ *image.NRGBA, err error) {
	defer mon.Task()(&ctx)(&err)

	bounds := decoded.Bounds()
	opaque, hasOpacity := decoded.(interface{ Opaque() bool })
	isOpaque := hasOpacity && opaque.Opaque()
	if !sidecar.Cutout && isOpaque {
		return reducePicture(ctx, decoded, bounds, maxImageDimension), nil
	}
	if sidecar.Outline == nil && !isOpaque {
		bounds = subjectBounds(ctx, decoded, sidecar.Cutout, reach)
		if bounds.Empty() {
			return nil, ErrInvalid.New("picture has no visible subject")
		}
		if indexed, ok := decoded.(*image.Paletted); ok && sidecar.Cutout &&
			!sidecar.CleanRedFringe && !sidecar.CleanGreenFringe && max(bounds.Dx(), bounds.Dy()) > maxImageDimension {
			// No operation needs mutable RGB pixels before reduction. Keep the
			// crop in the indexed source instead of expanding its whole canvas.
			if indexed.SubImage(bounds).(*image.Paletted).Opaque() {
				bounds = retainAlphaEdge(bounds, indexed.Bounds())
			}
			return reduceCutout(ctx, indexed, bounds, reach), nil
		}
		// Keep the original neighbourhood used to classify and correct the rim.
		if sidecar.CleanRedFringe {
			bounds = bounds.Inset(-paintRadius).Intersect(decoded.Bounds())
		} else if sidecar.Cutout {
			bounds = retainAlphaEdge(bounds, decoded.Bounds())
		}
	}
	pixels := straightPixels(ctx, decoded, bounds)
	if sidecar.Outline != nil {
		if err = sidecar.Outline.apply(ctx, pixels, key); err != nil {
			return nil, err
		}
	} else if sidecar.Cutout && isOpaque {
		mode := screenKeyMode(key)
		if !borderHasBackground(ctx, pixels, key, mode) {
			return nil, ErrInvalid.New("opaque cut-out border does not contain the declared background")
		}
		for y := pixels.Rect.Min.Y; y < pixels.Rect.Max.Y; y++ {
			for x := pixels.Rect.Min.X; x < pixels.Rect.Max.X; x++ {
				if matchesScreenKey(pixels.NRGBAAt(x, y), key, mode) {
					pixels.SetNRGBA(x, y, color.NRGBA{})
				}
			}
		}
	} else {
		if sidecar.CleanRedFringe {
			correctRedFringe(ctx, pixels)
		}
		if sidecar.CleanGreenFringe {
			correctGreenFringe(ctx, pixels)
		}
	}
	bounds = subjectBounds(ctx, pixels, sidecar.Cutout, reach)
	if bounds.Empty() {
		return nil, ErrInvalid.New("picture has no visible subject")
	}
	cropped := pixels.SubImage(bounds).(*image.NRGBA)
	if sidecar.Cutout && cropped.Opaque() {
		// A rectangular subject needs a minimal alpha edge. Without it,
		// losing the hash would make the crop look like unkeyed input.
		bounds = retainAlphaEdge(bounds, pixels.Rect)
		cropped = pixels.SubImage(bounds).(*image.NRGBA)
	}
	if !sidecar.Cutout {
		return reducePicture(ctx, cropped, bounds, maxImageDimension), nil
	}
	if max(bounds.Dx(), bounds.Dy()) > maxImageDimension {
		return reduceCutout(ctx, cropped, bounds, reach), nil
	}
	return ensureTransparentPixel(ctx, cropped, bounds, cropped, reach), nil
}

func reduceCutout(ctx context.Context, source image.Image, bounds image.Rectangle, reach faintReach) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	prepared := croppedReduction(ctx, source, bounds, maxImageDimension, reach)
	return ensureTransparentPixel(ctx, source, bounds, prepared, reach)
}

func croppedReduction(ctx context.Context, source image.Image, bounds image.Rectangle, limit int, reach faintReach) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	prepared := reducePicture(ctx, source, bounds, limit)
	// Classify the averaged coverage just as on a subsequent run without a hash.
	return prepared.SubImage(subjectBounds(ctx, prepared, true, reach)).(*image.NRGBA)
}

func straightPixels(ctx context.Context, decoded image.Image, bounds image.Rectangle) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	switch pixels := decoded.(type) {
	case *image.NRGBA:
		return pixels.SubImage(bounds).(*image.NRGBA)
	case *image.RGBA:
		// The PNG decoder uses RGBA for opaque RGB data. With full alpha the
		// layouts are identical, including their RGB values.
		straight := &image.NRGBA{Pix: pixels.Pix, Stride: pixels.Stride, Rect: pixels.Rect}
		return straight.SubImage(bounds).(*image.NRGBA)
	case *image.NRGBA64:
		return compactPicture(ctx, pixels.Pix, pixels.Stride, pixels.Rect, bounds)
	case *image.RGBA64:
		return compactPicture(ctx, pixels.Pix, pixels.Stride, pixels.Rect, bounds)
	default:
		straight := image.NewNRGBA(bounds)
		draw.Draw(straight, bounds, decoded, bounds.Min, draw.Src)
		return straight
	}
}

func compactPicture(ctx context.Context, pixels []byte, stride int, source, bounds image.Rectangle) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	// The PNG formats store the high byte first. Compact forwards in the
	// decoder's storage: each destination is before the next unread source.
	next := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		start := (y-source.Min.Y)*stride + (bounds.Min.X-source.Min.X)*8
		row := pixels[start : start+bounds.Dx()*8]
		for x := 0; x < len(row); x += 8 {
			alpha := pngAlpha(uint32(row[x+6])<<8 | uint32(row[x+7]))
			pixels[next], pixels[next+1], pixels[next+2], pixels[next+3] = row[x], row[x+2], row[x+4], alpha
			next += 4
		}
	}
	return &image.NRGBA{Pix: pixels[:next], Stride: bounds.Dx() * 4, Rect: bounds}
}

func matchesBackground(pixel, key color.NRGBA) bool {
	return channelNear(pixel.R, key.R) && channelNear(pixel.G, key.G) && channelNear(pixel.B, key.B)
}

func channelNear(a, b uint8) bool {
	return int(max(a, b))-int(min(a, b)) <= backgroundTolerance
}

func screenKeyMode(key color.NRGBA) pictureKeyMode {
	switch key {
	case color.NRGBA{R: 255, G: 255, B: 255, A: 255}:
		return keyWhiteScreen
	case color.NRGBA{G: 255, A: 255}:
		return keyGreenScreen
	default:
		return keyUniform
	}
}

func matchesScreenKey(pixel, key color.NRGBA, mode pictureKeyMode) bool {
	switch mode {
	case keyWhiteScreen:
		return min(pixel.R, pixel.G, pixel.B) >= whiteScreenMinimum
	case keyGreenScreen:
		return matchesBackground(pixel, key) || hasGreenScreenResidue(pixel)
	default:
		return matchesBackground(pixel, key)
	}
}

func hasGreenScreenResidue(pixel color.NRGBA) bool {
	return pixel.A > 0 && int(pixel.G)-int(max(pixel.R, pixel.B)) >= greenScreenMargin
}

func correctGreenFringe(ctx context.Context, pixels *image.NRGBA) {
	defer mon.Task()(&ctx)(nil)

	for y := pixels.Rect.Min.Y; y < pixels.Rect.Max.Y; y++ {
		for x := pixels.Rect.Min.X; x < pixels.Rect.Max.X; x++ {
			pixel := pixels.NRGBAAt(x, y)
			if pixel.A < 255 && hasGreenScreenResidue(pixel) {
				// Remove the screen colour, not the existing edge coverage.
				pixel.G = max(pixel.R, pixel.B)
				pixels.SetNRGBA(x, y, pixel)
			}
		}
	}
}

func borderHasBackground(ctx context.Context, pixels *image.NRGBA, key color.NRGBA, mode pictureKeyMode) bool {
	defer mon.Task()(&ctx)(nil)

	bounds := pixels.Bounds()
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		if matchesScreenKey(pixels.NRGBAAt(x, bounds.Min.Y), key, mode) || matchesScreenKey(pixels.NRGBAAt(x, bounds.Max.Y-1), key, mode) {
			return true
		}
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if matchesScreenKey(pixels.NRGBAAt(bounds.Min.X, y), key, mode) || matchesScreenKey(pixels.NRGBAAt(bounds.Max.X-1, y), key, mode) {
			return true
		}
	}
	return false
}

func subjectBounds(ctx context.Context, pixels image.Image, cutout bool, reach faintReach) image.Rectangle {
	defer mon.Task()(&ctx)(nil)

	bounds := pixels.Bounds()
	alphaAt := func(x, y int) uint8 {
		_, _, _, alpha := pixels.At(x, y).RGBA()
		return pngAlpha(alpha)
	}
	switch source := pixels.(type) {
	case *image.NRGBA:
		alphaAt = func(x, y int) uint8 { return source.Pix[source.PixOffset(x, y)+3] }
	case *image.Paletted:
		var alpha [256]uint8
		for i, entry := range source.Palette {
			_, _, _, a := entry.RGBA()
			alpha[i] = pngAlpha(a)
		}
		alphaAt = func(x, y int) uint8 { return alpha[source.ColorIndexAt(x, y)] }
	case image.RGBA64Image:
		alphaAt = func(x, y int) uint8 { return pngAlpha(uint32(source.RGBA64At(x, y).A)) }
	}
	var visible, strong image.Rectangle
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			alpha := alphaAt(x, y)
			if alpha == 0 {
				continue
			}
			pixel := image.Rect(x, y, x+1, y+1)
			visible = visible.Union(pixel)
			if cutout && alpha > marginAlpha {
				strong = strong.Union(pixel)
			}
		}
	}
	if strong.Empty() || strong == visible {
		return visible
	}
	connected := connectedBounds(ctx, alphaAt, visible, strong)
	if reach == unlimitedFaintReach || connected.In(strong.Inset(-int(reach))) {
		return connected
	}
	return boundedFringe(ctx, alphaAt, connected, strong, reach)
}

func pngAlpha(alpha uint32) uint8 {
	if alpha == 0 {
		return 0
	}
	return uint8(max(1, alpha>>8))
}

// Opposite steps have indices that add up to len(faintSteps)-1.
var faintSteps = [...]image.Point{{X: -1, Y: -1}, {Y: -1}, {X: 1, Y: -1}, {X: -1}, {X: 1}, {X: -1, Y: 1}, {Y: 1}, {X: 1, Y: 1}}

// faintMarks records a traversal direction or wave distance in four bits per pixel.
type faintMarks struct {
	bounds image.Rectangle
	bits   []byte
}

func newFaintMarks(bounds image.Rectangle) faintMarks {
	return faintMarks{bounds: bounds, bits: make([]byte, (bounds.Dx()*bounds.Dy()+1)/2)}
}

func (marks faintMarks) slot(point image.Point) (int, uint) {
	offset := (point.Y-marks.bounds.Min.Y)*marks.bounds.Dx() + point.X - marks.bounds.Min.X
	return offset / 2, uint(offset%2) * 4
}

func (marks faintMarks) at(point image.Point) byte {
	cell, shift := marks.slot(point)
	return (marks.bits[cell] >> shift) & 15
}

func (marks faintMarks) set(point image.Point, value byte) {
	cell, shift := marks.slot(point)
	marks.bits[cell] |= value << shift
}

func connectedBounds(ctx context.Context, alphaAt func(int, int) uint8, visible, strong image.Rectangle) image.Rectangle {
	defer mon.Task()(&ctx)(nil)

	// Walk only faint components that can grow the bounds. Four bits per
	// pixel encode the direction back to the parent, bounding scratch space
	// even if a connected fringe snakes across the entire image.
	parents := newFaintMarks(visible)
	const rootDirection = byte(len(faintSteps) + 1)
	retained := strong
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		for x := visible.Min.X; x < visible.Max.X; x++ {
			point := image.Pt(x, y)
			if point.In(retained) || alphaAt(x, y) == 0 || parents.at(point) != 0 {
				continue
			}
			component, joined := image.Rectangle{}, false
			parents.set(point, rootDirection)
		walk:
			for {
				component = component.Union(image.Rect(point.X, point.Y, point.X+1, point.Y+1))
				for i, step := range faintSteps {
					neighbor := point.Add(step)
					if !neighbor.In(visible) {
						continue
					}
					alpha := alphaAt(neighbor.X, neighbor.Y)
					if alpha > marginAlpha {
						joined = true
					} else if alpha != 0 && parents.at(neighbor) == 0 {
						parents.set(neighbor, byte(len(faintSteps)-i))
						point = neighbor
						continue walk
					}
				}
				direction := parents.at(point)
				if direction == rootDirection {
					break
				}
				point = point.Add(faintSteps[direction-1])
			}
			if joined {
				retained = retained.Union(component)
			}
		}
	}
	return retained
}

func boundedFringe(ctx context.Context, alphaAt func(int, int) uint8, connected, strong image.Rectangle, reach faintReach) image.Rectangle {
	defer mon.Task()(&ctx)(nil)

	area := connected.Intersect(strong.Inset(-int(reach)))
	layers := newFaintMarks(area)
	retained := strong
	for distance := faintReach(1); distance <= reach; distance++ {
		wave := area.Intersect(strong.Inset(-int(distance)))
		for y := wave.Min.Y; y < wave.Max.Y; y++ {
			for x := wave.Min.X; x < wave.Max.X; x++ {
				point := image.Pt(x, y)
				alpha := alphaAt(x, y)
				if alpha == 0 || alpha > marginAlpha || layers.at(point) != 0 {
					continue
				}
				for _, step := range faintSteps {
					neighbor := point.Add(step)
					if !neighbor.In(area) {
						continue
					}
					if (distance == 1 && alphaAt(neighbor.X, neighbor.Y) > marginAlpha) || (distance > 1 && layers.at(neighbor) == byte(distance-1)) {
						layers.set(point, byte(distance))
						retained = retained.Union(image.Rect(x, y, x+1, y+1))
						break
					}
				}
			}
		}
	}
	return retained
}

func retainAlphaEdge(subject, source image.Rectangle) image.Rectangle {
	switch {
	case subject.Max.Y < source.Max.Y:
		subject.Max.Y++
	case subject.Max.X < source.Max.X:
		subject.Max.X++
	case subject.Min.Y > source.Min.Y:
		subject.Min.Y--
	case subject.Min.X > source.Min.X:
		subject.Min.X--
	}
	return subject
}

func ensureTransparentPixel(ctx context.Context, source image.Image, bounds image.Rectangle, prepared *image.NRGBA, reach faintReach) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	if hasTransparentPixel(ctx, prepared) {
		return prepared
	}

	// Keep a transparent edge even if averaging absorbed the original one.
	// A square at the cap needs one less pixel of paint to make room.
	if prepared.Rect.Dx() == maxImageDimension && prepared.Rect.Dy() == maxImageDimension {
		prepared = croppedReduction(ctx, source, bounds, maxImageDimension-1, reach)
		if hasTransparentPixel(ctx, prepared) {
			return prepared
		}
	}
	width, height := prepared.Rect.Dx(), prepared.Rect.Dy()
	if height < maxImageDimension {
		height++
	} else {
		width++
	}
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(result, result.Bounds(), prepared, prepared.Rect.Min, draw.Src)
	return result
}

func hasTransparentPixel(ctx context.Context, pixels *image.NRGBA) bool {
	defer mon.Task()(&ctx)(nil)

	for y := pixels.Rect.Min.Y; y < pixels.Rect.Max.Y; y++ {
		for x := pixels.Rect.Min.X; x < pixels.Rect.Max.X; x++ {
			if pixels.NRGBAAt(x, y).A == 0 {
				return true
			}
		}
	}
	return false
}

func reducePicture(ctx context.Context, pixels image.Image, bounds image.Rectangle, limit int) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	width, height := bounds.Dx(), bounds.Dy()
	longer := max(width, height)
	if longer <= limit {
		if straight, ok := pixels.(*image.NRGBA); ok && straight.Bounds() == bounds {
			return straight
		}
		return straightPixels(ctx, pixels, bounds)
	}
	pixelAt := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(pixels.At(x, y)).(color.NRGBA)
	}
	switch source := pixels.(type) {
	case *image.NRGBA:
		pixelAt = source.NRGBAAt
	case *image.Paletted:
		palette := make([]color.NRGBA, len(source.Palette))
		for i, entry := range source.Palette {
			palette[i] = color.NRGBAModel.Convert(entry).(color.NRGBA)
		}
		pixelAt = func(x, y int) color.NRGBA { return palette[source.ColorIndexAt(x, y)] }
	}
	outWidth := max(1, int(int64(width)*int64(limit)/int64(longer)))
	outHeight := max(1, int(int64(height)*int64(limit)/int64(longer)))
	result := image.NewNRGBA(image.Rect(0, 0, outWidth, outHeight))
	for y := range outHeight {
		top := bounds.Min.Y + int(int64(y)*int64(height)/int64(outHeight))
		bottom := bounds.Min.Y + int(int64(y+1)*int64(height)/int64(outHeight))
		for x := range outWidth {
			left := bounds.Min.X + int(int64(x)*int64(width)/int64(outWidth))
			right := bounds.Min.X + int(int64(x+1)*int64(width)/int64(outWidth))
			result.SetNRGBA(x, y, averagePixels(pixelAt, image.Rect(left, top, right, bottom)))
		}
	}
	return result
}

func averagePixels(pixelAt func(int, int) color.NRGBA, area image.Rectangle) color.NRGBA {
	// Weight color by alpha so transparent pixels do not tint the subject.
	var red, green, blue, alpha int64
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			pixel := pixelAt(x, y)
			a := int64(pixel.A)
			red += int64(pixel.R) * a
			green += int64(pixel.G) * a
			blue += int64(pixel.B) * a
			alpha += a
		}
	}
	if alpha == 0 {
		return color.NRGBA{}
	}
	count := int64(area.Dx()) * int64(area.Dy())
	opacity := max(1, (alpha+count/2)/count)
	if alpha < count*255 {
		opacity = min(opacity, 254)
	}
	return color.NRGBA{
		R: uint8((red + alpha/2) / alpha), G: uint8((green + alpha/2) / alpha),
		B: uint8((blue + alpha/2) / alpha), A: uint8(opacity),
	}
}

func replacePictureFile(ctx context.Context, art *os.Root, name string, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return err
	}
	staging := ".picture-" + rand.Text() + ".tmp"
	file, err := art.OpenFile(staging, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return Error.Wrap(err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, art.Remove(staging))
		}
	}()
	_, writeErr := file.Write(data)
	if err = errors.Join(writeErr, file.Close()); err != nil {
		return Error.Wrap(err)
	}
	return Error.Wrap(art.Rename(staging, name))
}
