// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"strings"
)

// LoadInstalledManifest loads canonical committed bytes for an installation
// without editable visual canvases. Optional canvas metadata is checked without
// opening those canvases. Runtime files and applicable rights evidence are validated.
// filesystem must confine symlinks to its root, as os.Root.FS does.
func LoadInstalledManifest(ctx context.Context, filesystem fs.FS, committedBytes []byte, mode VerifyMode) (_ *Manifest, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = mode.Validate(); err != nil {
		return nil, err
	}
	if filesystem == nil {
		return nil, ErrInvalid.New("missing installed filesystem")
	}
	var manifest Manifest
	if err = decodeDocument(ctx, committedBytes, "installed manifest", &manifest, allowJSONNil); err != nil {
		return nil, err
	}
	canonical, err := ManifestBytes(ctx, &manifest)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(canonical, committedBytes) {
		return nil, ErrInvalid.New("installed manifest is not canonical")
	}
	if manifest.ContentVersion != ProductContentVersion {
		return nil, ErrInvalid.New("incompatible installed content version")
	}
	manifest.installed = true
	if err = ValidateManifest(ctx, filesystem, &manifest, mode); err != nil {
		return nil, err
	}

	return &manifest, nil
}

func validateSourceMetadata(record ManifestRecord) error {
	file := record.SourceFile
	if !safeContentPath(record.SourcePath) || file == nil || file.Path != record.SourcePath || file.Size <= 0 {
		return ErrInvalid.New("%s: invalid visual source provenance", record.ID)
	}
	if len(file.SHA256) != hex.EncodedLen(sha256.Size) || file.SHA256 != strings.ToLower(file.SHA256) {
		return ErrInvalid.New("%s: invalid visual source digest", record.ID)
	}
	if _, err := hex.DecodeString(file.SHA256); err != nil {
		return ErrInvalid.Wrap(err)
	}

	return nil
}
