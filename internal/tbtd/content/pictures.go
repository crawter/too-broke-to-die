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
	maxPaintedPixels    = 64 << 20
	maxPaintedBytes     = 256 << 20
	backgroundTolerance = 8
	whiteScreenMinimum  = 239
	greenScreenMargin   = 64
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
	file, err := art.Open(name)
	if err != nil {
		return Error.Wrap(err)
	}
	original, readErr := io.ReadAll(io.LimitReader(file, maxPaintedBytes+1))
	if err = errors.Join(readErr, file.Close()); err != nil {
		return Error.Wrap(err)
	}
	if len(original) > maxPaintedBytes {
		return ErrInvalid.New("painted PNG exceeds size limit")
	}
	if fmt.Sprintf("%x", sha256.Sum256(original)) == sidecar.SHA256 {
		return nil
	}
	config, err := png.DecodeConfig(bytes.NewReader(original))
	if err != nil {
		return ErrInvalid.Wrap(err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxPaintedPixels/config.Height {
		return ErrInvalid.New("painted PNG exceeds pixel limit")
	}
	decoded, err := png.Decode(bytes.NewReader(original))
	if err != nil {
		return ErrInvalid.Wrap(err)
	}
	pixels, ok := decoded.(*image.NRGBA)
	if !ok {
		pixels = image.NewNRGBA(decoded.Bounds())
		draw.Draw(pixels, pixels.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	}
	if sidecar.Outline != nil {
		if err = sidecar.Outline.apply(ctx, pixels, key); err != nil {
			return err
		}
	} else if sidecar.Cutout && pixels.Opaque() {
		mode := screenKeyMode(key)
		if !borderHasBackground(ctx, pixels, key, mode) {
			return ErrInvalid.New("opaque cut-out border does not contain the declared background")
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
	bounds := subjectBounds(ctx, pixels)
	if bounds.Empty() {
		return ErrInvalid.New("picture has no visible subject")
	}
	cropped := pixels.SubImage(bounds).(*image.NRGBA)
	if sidecar.Cutout && cropped.Opaque() {
		// A rectangular subject needs a minimal alpha edge. Without it,
		// losing the hash would make the crop look like unkeyed input.
		bounds = retainAlphaEdge(bounds, pixels.Rect)
		cropped = pixels.SubImage(bounds).(*image.NRGBA)
	}
	prepared := reducePicture(ctx, cropped, maxImageDimension)
	if sidecar.Cutout && prepared != cropped {
		prepared = ensureTransparentPixel(ctx, cropped, prepared)
	}
	var output bytes.Buffer
	if err = png.Encode(&output, rgbaPicture{prepared}); err != nil {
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

func subjectBounds(ctx context.Context, pixels *image.NRGBA) image.Rectangle {
	defer mon.Task()(&ctx)(nil)

	var subject image.Rectangle
	for y := pixels.Rect.Min.Y; y < pixels.Rect.Max.Y; y++ {
		for x := pixels.Rect.Min.X; x < pixels.Rect.Max.X; x++ {
			if pixels.NRGBAAt(x, y).A != 0 {
				subject = subject.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return subject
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

func ensureTransparentPixel(ctx context.Context, source, prepared *image.NRGBA) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	for y := prepared.Rect.Min.Y; y < prepared.Rect.Max.Y; y++ {
		for x := prepared.Rect.Min.X; x < prepared.Rect.Max.X; x++ {
			if prepared.NRGBAAt(x, y).A == 0 {
				return prepared
			}
		}
	}

	// Averaging can absorb the last fully transparent pixels into a visible edge.
	// Restore an empty edge without clearing visible paint or exceeding the cap.
	if prepared.Rect.Dx() == maxImageDimension && prepared.Rect.Dy() == maxImageDimension {
		prepared = reducePicture(ctx, source, maxImageDimension-1)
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

func reducePicture(ctx context.Context, pixels *image.NRGBA, limit int) *image.NRGBA {
	defer mon.Task()(&ctx)(nil)

	width, height := pixels.Rect.Dx(), pixels.Rect.Dy()
	longer := max(width, height)
	if longer <= limit {
		return pixels
	}
	outWidth := max(1, int(int64(width)*int64(limit)/int64(longer)))
	outHeight := max(1, int(int64(height)*int64(limit)/int64(longer)))
	result := image.NewNRGBA(image.Rect(0, 0, outWidth, outHeight))
	for y := range outHeight {
		top := pixels.Rect.Min.Y + int(int64(y)*int64(height)/int64(outHeight))
		bottom := pixels.Rect.Min.Y + int(int64(y+1)*int64(height)/int64(outHeight))
		for x := range outWidth {
			left := pixels.Rect.Min.X + int(int64(x)*int64(width)/int64(outWidth))
			right := pixels.Rect.Min.X + int(int64(x+1)*int64(width)/int64(outWidth))
			result.SetNRGBA(x, y, averagePixels(pixels, image.Rect(left, top, right, bottom)))
		}
	}
	return result
}

func averagePixels(pixels *image.NRGBA, area image.Rectangle) color.NRGBA {
	// Weight color by alpha so transparent pixels do not tint the subject.
	var red, green, blue, alpha int64
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			pixel := pixels.NRGBAAt(x, y)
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
