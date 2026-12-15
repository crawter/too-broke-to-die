// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"io/fs"
	"strings"
)

// EnglishCatalogueFiles discovers every shipped English JSON document, including
// nested additions. The same discovery drives locale loading and glyph coverage.
func EnglishCatalogueFiles(ctx context.Context, filesystem fs.FS) (_ []string, err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return nil, ErrInvalid.New("missing English filesystem")
	}
	var names []string
	err = fs.WalkDir(filesystem, englishDirectory, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !entry.IsDir() && strings.HasSuffix(name, ".json") {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		return nil, Error.Wrap(err)
	}
	return names, nil
}
