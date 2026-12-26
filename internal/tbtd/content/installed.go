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
	manifest, err := decodeInstalledManifest(ctx, committedBytes)
	if err != nil {
		return nil, err
	}
	if err = ValidateManifest(ctx, filesystem, manifest, mode); err != nil {
		return nil, err
	}

	return manifest, nil
}

// LoadInstalledRuntimeManifest loads canonical installed content for play,
// with the same silence policy as ValidateRuntimeManifest.
func LoadInstalledRuntimeManifest(ctx context.Context, filesystem fs.FS, committedBytes []byte, mode VerifyMode) (_ *Manifest, err error) {
	defer mon.Task()(&ctx)(&err)

	manifest, err := decodeInstalledManifest(ctx, committedBytes)
	if err != nil {
		return nil, err
	}
	if _, err = ValidateRuntimeManifest(ctx, filesystem, manifest, mode); err != nil {
		return nil, err
	}

	return manifest, nil
}

func decodeInstalledManifest(ctx context.Context, committedBytes []byte) (_ *Manifest, err error) {
	defer mon.Task()(&ctx)(&err)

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
	return &manifest, nil
}

func validateSourceMetadata(record ManifestRecord) error {
	if !validFileMetadata(record.SourceFile, record.SourcePath) {
		return ErrInvalid.New("%s: invalid visual source provenance", record.ID)
	}
	return nil
}

func validFileMetadata(file *FileMetadata, path string) bool {
	if !safeContentPath(path) || file == nil || file.Path != path || file.Size <= 0 {
		return false
	}
	if len(file.SHA256) != hex.EncodedLen(sha256.Size) || file.SHA256 != strings.ToLower(file.SHA256) {
		return false
	}
	_, err := hex.DecodeString(file.SHA256)
	return err == nil
}
