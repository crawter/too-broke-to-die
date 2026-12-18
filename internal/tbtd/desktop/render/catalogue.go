// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/settings"
)

// NewLevelInterface constructs presentation over the installed English catalogue
// and validated level campaign. It does not select an asset delivery mode.
func NewLevelInterface(ctx context.Context, text *content.Text, campaign *content.Campaign, sampler *input.Sampler, values settings.Values) (_ *Interface, err error) {
	defer mon.Task()(&ctx)(&err)

	if text == nil {
		return nil, content.ErrInvalid.New("missing English catalogue")
	}
	for _, id := range strings.Fields(levelInterfaceKeys) {
		if _, exists := text.Entry(id); !exists {
			return nil, content.ErrMissingReference
		}
	}
	return newInterface(ctx, text, campaign, sampler, values)
}
