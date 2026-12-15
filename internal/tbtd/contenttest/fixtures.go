// Copyright (C) 2026 crawter
// All rights reserved.

// Package contenttest provides synthetic authored content for engine tests.
// It contains no shipped screenplay or production assets.
package contenttest

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"strings"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
)

var _ content.TextResolver = TextResolver(nil)

//go:embed fixtures/content
var fixtures embed.FS

var mon = monkit.Package()

// FS returns the immutable fixture filesystem in repository layout.
func FS() fs.FS {
	// The embedded directory is guaranteed by the go:embed pattern.
	filesystem, err := fs.Sub(fixtures, "fixtures")
	if err != nil {
		panic(err)
	}
	return filesystem
}

// TextResolver is an independently mutable map-backed catalogue for tests.
type TextResolver map[string]content.TextEntry

// Entry implements content.TextResolver without interpreting wording.
func (resolver TextResolver) Entry(id string) (content.TextEntry, bool) {
	entry, ok := resolver[id]
	return entry, ok
}

// Texts reads fixture English documents without depending on LoadEnglish.
// Each call returns fresh map storage; tests can remove keys independently.
func Texts(ctx context.Context) (_ TextResolver, err error) {
	defer mon.Task()(&ctx)(&err)

	resolver := make(TextResolver)
	filesystem := FS()
	err = fs.WalkDir(filesystem, "content/catalogue/en", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || path.Ext(name) != ".json" {
			return nil
		}
		data, err := fs.ReadFile(filesystem, name)
		if err != nil {
			return err
		}
		var document struct {
			SchemaVersion int                 `json:"schema_version"`
			Entries       []content.TextEntry `json:"entries"`
		}
		if err = json.Unmarshal(data, &document); err != nil {
			return err
		}
		for _, text := range document.Entries {
			if _, exists := resolver[text.ID]; exists {
				return content.ErrInvalid.New("duplicate fixture text %s", text.ID)
			}
			if strings.Contains(name, "/levels/") && text.Reference != strings.TrimSuffix(path.Base(name), ".json") {
				return content.ErrInvalid.New("incorrect fixture text reference %s", text.ID)
			}
			resolver[text.ID] = text
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resolver, nil
}
