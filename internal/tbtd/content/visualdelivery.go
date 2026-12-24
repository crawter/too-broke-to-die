// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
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

func validateCatalogueBinding(ctx context.Context, filesystem fs.FS, key string) (err error) {
	defer mon.Task()(&ctx)(&err)

	catalogue, err := LoadEnglish(ctx, filesystem)
	if err != nil {
		return ErrInvalid.Wrap(err)
	}
	if _, exists := catalogue.Entry(key); !exists {
		return ErrInvalid.New("dangling English catalogue binding %s", key)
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
