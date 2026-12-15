// Copyright (C) 2026 crawter
// All rights reserved.

package persistence

import (
	"context"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

type saveFormat struct {
	magic          string
	schema         int
	contentVersion string
}

// NewLevelCodec binds The Last Receipt's save identity to validated level
// content. Explicit digest aliases may describe the same content version only;
// neither legacy schemas nor other products can be enabled as migrations.
// Schema-2 development saves carrying retired campaign fields are refused as
// content-incompatible, even when those fields are empty. Their operation-result
// digests cover a different state representation and are not normalized.
// It borrows the campaign and uses the retained revision transaction.
func NewLevelCodec(ctx context.Context, service *campaign.Campaign, manifest *content.Campaign, current Compatibility, compatible []ContentIdentity) (_ *Codec, err error) {
	defer mon.Task()(&ctx)(&err)

	return newCodec(ctx, service, manifest, current, compatible, saveFormat{
		magic: ProductSaveMagic, schema: ProductSchemaVersion, contentVersion: content.ProductContentVersion,
	})
}
