// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"

	"too-broke-to-die/internal/tbtd/content"
)

// startupContent holds the read-only definitions used to assemble the program.
// Each Program still acquires and owns its own directories and runtime resources.
type startupContent struct {
	manifest       *content.Manifest
	definitions    *content.Campaign
	texts          *content.Text
	manifestDigest string
}

type startupContentLoader func(context.Context, fs.FS, content.VerifyMode) (startupContent, error)

func loadStartupContent(ctx context.Context, filesystem fs.FS, mode content.VerifyMode) (_ startupContent, err error) {
	defer mon.Task()(&ctx)(&err)

	manifest, err := content.GenerateManifest(ctx, filesystem)
	if errors.Is(err, content.ErrSourceOmitted) {
		var committedBytes []byte
		committedBytes, err = fs.ReadFile(filesystem, "content/manifest.json")
		if err == nil {
			manifest, err = content.LoadInstalledRuntimeManifest(ctx, filesystem, committedBytes, mode)
		}
	}
	if err != nil {
		return startupContent{}, err
	}
	manifestBytes, err := content.ManifestBytes(ctx, manifest)
	if err != nil {
		return startupContent{}, err
	}
	digest := sha256.Sum256(manifestBytes)
	definitions, texts, err := loadLevelContent(ctx, filesystem)
	if err != nil {
		return startupContent{}, err
	}

	return startupContent{manifest: manifest, definitions: definitions, texts: texts, manifestDigest: hex.EncodeToString(digest[:])}, nil
}

// loadLevelContent requires the complete campaign and every English key before
// profile acquisition, independently of whether proxy assets are permitted.
func loadLevelContent(ctx context.Context, filesystem fs.FS) (_ *content.Campaign, _ *content.Text, err error) {
	defer mon.Task()(&ctx)(&err)

	return content.LoadCompleteCampaign(ctx, filesystem)
}

func (program *Program) levelLoadGroup(ctx context.Context, id content.LocationID) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	if id == "" {
		return "shared", nil
	}
	set, err := program.definitions.LevelData(ctx)
	if err != nil {
		return "", err
	}
	if set != nil {
		for _, document := range set.Levels {
			if document.Level.ID == id && document.Level.LoadGroup == content.LoadGroupID("level-"+string(id)) {
				return string(document.Level.LoadGroup), nil
			}
		}
	}
	return "", content.ErrInvalid.New("%s: level load group unavailable", id)
}
