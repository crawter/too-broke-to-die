// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"path"
	"strings"
)

// InspectionResult is a recorded disposition of an actual image review.
type InspectionResult string

const (
	InspectionPass InspectionResult = "pass"
	InspectionFail InspectionResult = "fail"
)

// ImageMeasurements are decoded export dimensions, never production targets.
type ImageMeasurements struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// VisualInspection records human inspection evidence, not an automated approval.
type VisualInspection struct {
	Result      InspectionResult `json:"result"`
	InspectedBy string           `json:"inspected_by"`
	Notes       string           `json:"notes"`
}

// PictureSidecarPath returns the authoring metadata path for a scheduled
// delivery. An empty result means the record has no scheduled sidecar.
func (record ManifestRecord) PictureSidecarPath() string {
	if record.Visual == nil || record.Visual.Status != AssetAccepted || record.Status != AssetAccepted || !ValidCampaignID(record.ID) {
		return ""
	}
	return pictureStem(record.ID) + ".json"
}

func pictureStem(id string) string {
	return path.Join(pictureDirectory, id)
}

// Scheduled exports use the processed image as runtime media. The sidecar is
// source metadata; installed bundles use the measurements and digest in the manifest.
func registerScheduledPicture(ctx context.Context, filesystem fs.FS, record *ManifestRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	if !ValidCampaignID(record.ID) || record.Status != AssetAccepted || record.ExportPath != "" || record.SourcePath != "" || len(record.AdditionalExports) != 0 || record.VisualHandoff != nil {
		return ErrInvalid.New("%s: conflicting scheduled picture delivery", record.ID)
	}
	stem := pictureStem(record.ID)
	file, err := fingerprint(ctx, filesystem, stem+".png")
	if err != nil {
		return err
	}
	if file == nil {
		return fmt.Errorf("%s: %w", stem+".png", ErrFinalMediaMissing)
	}
	if _, err = fs.Stat(filesystem, stem+".json"); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", stem+".json", ErrSourceOmitted)
	} else if err != nil {
		return Error.Wrap(err)
	}
	var sidecar pictureSidecar
	if err = readLevelDocument(ctx, filesystem, stem+".json", &sidecar); err != nil {
		return err
	}
	if _, err = sidecar.key(); err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: %w", stem, err))
	}
	if file.SHA256 != sidecar.SHA256 {
		return ErrInvalid.New("%s: processed PNG digest differs from sidecar", file.Path)
	}
	measurements, err := measureImage(ctx, filesystem, file.Path)
	if err != nil {
		return err
	}

	record.ExportPath, record.File, record.Measurements = file.Path, file, measurements
	record.VisualHandoff = &VisualHandoff{LogicalWidth: sidecar.LogicalWidth, LogicalHeight: sidecar.LogicalHeight, Pivot: "renderer-defined"}
	return nil
}

func validateExport(ctx context.Context, filesystem fs.FS, kind string, file *FileMetadata, decodedPictures map[FileMetadata]struct{}) (err error) {
	defer mon.Task()(&ctx)(&err)

	if kind != "visual" {
		return validateMediaHeader(ctx, filesystem, file.Path, kind, false)
	}
	// The caller has already checked the current fingerprint. Only an exact
	// match to bytes decoded in this process can reuse that verification.
	if _, decoded := decodedPictures[*file]; decoded {
		return nil
	}
	return verifyPNGExport(ctx, filesystem, file)
}

// verifyPNGExport ties the full decode to the very bytes fingerprinted in the
// manifest. A later pass can reuse the decode by matching that fingerprint.
func verifyPNGExport(ctx context.Context, filesystem fs.FS, expected *FileMetadata) (err error) {
	defer mon.Task()(&ctx)(&err)

	file, err := filesystem.Open(expected.Path)
	if err != nil {
		return Error.Wrap(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	remaining := &io.LimitedReader{R: file, N: expected.Size}
	digest := sha256.New()
	stream := bufio.NewReader(io.TeeReader(remaining, digest))
	const (
		pngChunkTypeOffset = 12
		pngWidthOffset     = 16
		pngHeightOffset    = 20
		pngColorTypeOffset = 25
		pngRGBAColorType   = 6
	)
	header, err := stream.Peek(pngColorTypeOffset + 1)
	if err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: invalid PNG header: %w", expected.Path, err))
	}
	if string(header[pngChunkTypeOffset:pngWidthOffset]) != "IHDR" {
		return ErrInvalid.New("%s: PNG does not start with IHDR", expected.Path)
	}
	if header[pngColorTypeOffset] != pngRGBAColorType {
		return ErrInvalid.New("%s: expected RGBA PNG", expected.Path)
	}
	width := binary.BigEndian.Uint32(header[pngWidthOffset:pngHeightOffset])
	height := binary.BigEndian.Uint32(header[pngHeightOffset:])
	if width == 0 || height == 0 || width > maxImageDimension || height > maxImageDimension {
		return ErrInvalid.New("%s: invalid PNG or atlas dimensions", expected.Path)
	}
	if _, err = png.Decode(stream); err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: incomplete PNG: %w", expected.Path, err))
	}
	// PNG decoding stops at IEND, but the manifest digest includes every byte.
	if _, err = io.Copy(io.Discard, stream); err != nil {
		return Error.Wrap(err)
	}
	var extra [1]byte
	if _, err = io.ReadFull(file, extra[:]); err != nil && !errors.Is(err, io.EOF) {
		return Error.Wrap(err)
	}
	if err == nil || remaining.N != 0 || hex.EncodeToString(digest.Sum(nil)) != expected.SHA256 {
		return ErrInvalid.New("%s: PNG changed during validation", expected.Path)
	}

	return nil
}

func measureImage(ctx context.Context, filesystem fs.FS, name string) (_ *ImageMeasurements, err error) {
	defer mon.Task()(&ctx)(&err)

	file, err := filesystem.Open(name)
	if err != nil {
		return nil, Error.Wrap(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	config, err := png.DecodeConfig(io.LimitReader(file, 1<<20))
	if err != nil {
		return nil, ErrInvalid.Wrap(fmt.Errorf("%s: PNG dimensions: %w", name, err))
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxImageDimension || config.Height > maxImageDimension {
		return nil, ErrInvalid.New("%s: invalid measured image dimensions", name)
	}

	return &ImageMeasurements{Width: config.Width, Height: config.Height}, nil
}

func validateImageDelivery(ctx context.Context, filesystem fs.FS, record ManifestRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	if record.Kind != "visual" || record.Status != AssetAccepted {
		return nil
	}
	if record.Visual == nil || record.File == nil || record.ExportPath == "" || record.File.Path != record.ExportPath || record.File.Size <= 0 || record.Measurements == nil {
		return fmt.Errorf("%s: accepted image has no measured export: %w", record.ID, ErrFinalMediaMissing)
	}
	actual, err := measureImage(ctx, filesystem, record.ExportPath)
	if err != nil {
		return err
	}
	if *actual != *record.Measurements {
		return ErrInvalid.New("%s: image measurements differ from decoded export", record.ID)
	}

	return nil
}

func validateDeclaredPictureRecords(ctx context.Context, filesystem fs.FS, record ManifestRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	if inspection := record.Inspection; inspection != nil &&
		(inspection.Result != InspectionPass || !allText(inspection.InspectedBy, inspection.Notes)) {
		return ErrInvalid.New("%s: declared image inspection must record a pass, inspector and notes", record.ID)
	}

	// Rights metadata alone does not declare how the picture was generated.
	if provenance := record.Provenance; provenance != nil &&
		(provenance.Model != "" || provenance.Prompt != "" || len(provenance.ReferenceIDs) != 0) {
		if !allText(provenance.Model) || (!allText(provenance.Prompt) && len(provenance.ReferenceIDs) == 0) {
			return ErrInvalid.New("%s: declared image generation requires a model and a prompt or references", record.ID)
		}
		seen := make(map[string]bool, len(provenance.ReferenceIDs))
		for _, id := range provenance.ReferenceIDs {
			if !ValidCampaignID(id) || seen[id] {
				return ErrInvalid.New("%s: invalid or duplicate image reference identity %q", record.ID, id)
			}
			seen[id] = true
		}
	}

	// Pictures need no evidence, but explicitly declared files must exist.
	if record.Provenance != nil {
		for _, name := range record.Provenance.Evidence {
			metadata, readErr := fingerprint(ctx, filesystem, name)
			if readErr != nil {
				return readErr
			}
			if metadata == nil {
				return ErrInvalid.New("%s: missing declared image evidence %s", record.ID, name)
			}
		}
	}
	return nil
}

func validateManifestCatalogue(ctx context.Context, filesystem fs.FS, records []ManifestRecord, identities map[string]bool) (err error) {
	defer mon.Task()(&ctx)(&err)

	var catalogue *Text
	validate := func(id, key string) error {
		if catalogue == nil {
			loaded, loadErr := LoadEnglish(ctx, filesystem)
			if loadErr != nil {
				return fmt.Errorf("%s: %w", id, ErrInvalid.Wrap(loadErr))
			}
			catalogue = loaded
		}
		if _, exists := catalogue.Entry(key); !exists {
			return fmt.Errorf("%s: %w", id, ErrInvalid.New("dangling English catalogue binding %s", key))
		}
		return nil
	}
	for _, record := range records {
		for _, binding := range record.Bindings {
			if !allText(binding) {
				return ErrInvalid.New("%s: empty binding", record.ID)
			}
			if catalogueTextKey(binding) || (validPresentationID(binding) && !identities[binding]) {
				if err = validate(record.ID, binding); err != nil {
					return err
				}
			}
		}
		if record.Audio != nil && record.Audio.Caption != "" {
			if err = validate(record.ID, record.Audio.Caption); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateVisualCatalogue(ctx context.Context, filesystem fs.FS, records []VisualRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	var catalogue *Text
	for _, record := range records {
		for _, key := range visualKeys(record) {
			if !catalogueTextKey(string(key)) {
				continue
			}
			if catalogue == nil {
				catalogue, err = LoadEnglish(ctx, filesystem)
				if err != nil {
					return err
				}
			}
			if _, exists := catalogue.Entry(string(key)); !exists {
				return ErrInvalid.Wrap(fmt.Errorf("%s: unresolved English state key %s: %w", record.ID, key, ErrMissingReference))
			}
		}
	}

	return nil
}

func catalogueTextKey(key string) bool {
	for _, prefix := range []string{"TXT-", "CAP-", "DLG-", "TUT-"} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// visualKeys is measured by the enclosing inventory validation.
func visualKeys(record VisualRecord) []PresentationID {
	keys := append([]PresentationID(nil), record.Keys...)
	for _, scoped := range record.ScopedKeys {
		keys = append(keys, scoped.Key)
	}
	return keys
}
