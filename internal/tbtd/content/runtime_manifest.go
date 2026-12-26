// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
)

// ValidateRuntimeManifest checks desktop delivery and returns the cue IDs that
// must play silently. Only audio may be absent in release play; this check is
// not a substitute for release verification or packaging. The filesystem must
// confine symlinks to its root.
func ValidateRuntimeManifest(ctx context.Context, filesystem fs.FS, manifest *Manifest, mode VerifyMode) (_ map[string]bool, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = mode.Validate(); err != nil {
		return nil, err
	}
	if mode == VerifyDevelopmentProxy {
		return nil, ValidateManifest(ctx, filesystem, manifest, mode)
	}
	if filesystem == nil || manifest == nil {
		return nil, ErrInvalid.New("missing manifest or filesystem")
	}

	var canonical *Manifest
	if !manifest.installed {
		canonical, err = generateManifest(ctx, filesystem, manifest.decodedPictures)
		if err != nil {
			return nil, err
		}
	} else if err = validateInstalledCues(ctx, filesystem, manifest); err != nil {
		return nil, err
	}
	absent, err := absentRuntimeAudio(ctx, filesystem, manifest)
	if err != nil {
		return nil, err
	}
	if err = validateDelivery(ctx, filesystem, manifest, true, canonical, absent); err != nil {
		return nil, err
	}

	return absent, nil
}

func absentRuntimeAudio(ctx context.Context, filesystem fs.FS, manifest *Manifest) (_ map[string]bool, err error) {
	defer mon.Task()(&ctx)(&err)

	absent := make(map[string]bool)
	for _, record := range manifest.Records {
		if record.Audio == nil || !audioKind(record.Kind) || record.Font != nil || record.Visual != nil {
			continue
		}
		if record.Status == AssetProxy {
			absent[record.ID] = true // The status check requires an empty delivery.
			continue
		}
		if record.Status != AssetAccepted || !safeContentPath(record.ExportPath) {
			continue
		}
		if _, err = fs.Stat(filesystem, record.ExportPath); errors.Is(err, fs.ErrNotExist) {
			absent[record.ID] = true
		} else if err != nil {
			return nil, Error.Wrap(err)
		}
	}

	return absent, nil
}

// An installation can bypass source manifest generation when canvases are
// omitted. Recheck the authored cue handoff so a file cannot hide behind a
// committed proxy, even if the committed record declares no path for it.
func validateInstalledCues(ctx context.Context, filesystem fs.FS, manifest *Manifest) (err error) {
	defer mon.Task()(&ctx)(&err)

	delivered, err := loadSoundRecords(ctx, filesystem)
	if err != nil {
		return err
	}
	records := make(map[string]ManifestRecord, len(manifest.Records))
	for _, record := range manifest.Records {
		records[record.ID] = record
	}
	for _, record := range delivered {
		if record.Audio != nil && record.Status == AssetAccepted && !reflect.DeepEqual(records[record.ID], record) {
			return ErrInvalid.New("%s: installed audio differs from delivered cue", record.ID)
		}
	}

	return nil
}
