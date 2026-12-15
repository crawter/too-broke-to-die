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

var (
	_ catalogue = englishCatalogue{}
	_ catalogue = retainedCatalogue{}
)

// catalogue permits both installed English and retained text without choosing
// locale or loading content inside presentation methods.
type catalogue interface {
	Entry(string) (content.TextEntry, bool)
	Render(context.Context, string, map[string]string) (string, error)
}

type englishCatalogue struct {
	text *content.Text
}

func (catalogue englishCatalogue) Entry(id string) (content.TextEntry, bool) {
	return catalogue.text.Entry(id)
}

func (catalogue englishCatalogue) Render(ctx context.Context, id string, fields map[string]string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	return catalogue.text.Render(ctx, id, fields)
}

type retainedCatalogue struct {
	text *content.RussianText
}

func (catalogue retainedCatalogue) Entry(id string) (content.TextEntry, bool) {
	return catalogue.text.Entry(id)
}

func (catalogue retainedCatalogue) Render(ctx context.Context, id string, fields map[string]string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	return catalogue.text.Render(ctx, id, fields)
}

// NewLevelInterface constructs presentation over the installed English catalogue
// and the validated level campaign. It does not select an asset delivery mode.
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
	return newInterface(ctx, englishCatalogue{text: text}, campaign, sampler, values)
}
