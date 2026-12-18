// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"slices"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/session"
)

// The route uses controlled storage responses. Every distinct physical-route
// proposal also crosses the production save codec; this is not native gameplay
// or a filesystem durability test.
func TestCampaignProposalsSurviveProductionCodec(t *testing.T) {
	route := newCampaignRoute(t)
	definitions, _, err := content.LoadCompleteCampaign(t.Context(), route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(t.Context(), definitions)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := content.GenerateManifest(t.Context(), route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	data, err := content.ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	compatibility := persistence.Compatibility{ProductVersion: "campaign-codec-fixture", ContentVersion: content.ProductContentVersion, ManifestDigest: hex.EncodeToString(digest[:])}
	codec, err := persistence.NewLevelCodec(t.Context(), owner, definitions, compatibility, nil)
	if err != nil {
		t.Fatal(err)
	}

	playCampaign(t, route)

	var (
		operations []session.OperationID
		last       persistence.Revision
	)
	seen := make(map[uint64]bool)
	regrown := false
	for _, request := range route.store.requests {
		if request.Kind != session.CommitProgress || seen[request.Operation.Sequence] {
			continue
		}
		seen[request.Operation.Sequence] = true
		operations = append(operations, request.Operation)
		if request.Operation.Sequence != uint64(len(operations)) {
			t.Fatal("route omitted a proposed durable operation")
		}
		revision := persistence.Revision{
			CampaignID: string(routeCampaignID), Number: request.ExpectedRevision + 1,
			Compatibility: compatibility, Snapshot: request.Proposal,
			Operation: request.Operation, Operations: slices.Clone(operations),
			Metadata: persistence.Metadata{LastWriteUTC: time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC), BuildDescription: "Scripted campaign codec fixture, not a release build"},
		}

		encoded, _, err := codec.Encode(t.Context(), revision)
		if err != nil {
			t.Fatalf("encode operation %d: %v", request.Operation.Sequence, err)
		}
		decoded, err := codec.Decode(t.Context(), encoded)
		if err != nil {
			t.Fatalf("decode operation %d: %v", request.Operation.Sequence, err)
		}
		repeated, _, err := codec.Encode(t.Context(), decoded)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(encoded, repeated) || !reflect.DeepEqual(request.Proposal.Data(t.Context()), decoded.Snapshot.Data(t.Context())) || !slices.Equal(operations, decoded.Operations) || decoded.Operation != request.Operation {
			t.Fatalf("production codec changed the exact campaign proposal at operation %d", request.Operation.Sequence)
		}
		regrown = regrown || decoded.Snapshot.Data(t.Context()).Regrown != 0
		last = decoded
	}
	state := last.Snapshot.Data(t.Context())
	if !regrown || len(state.Receipts) != 8 || len(state.Defeated) != 2 || len(state.Checkpoints) != 9 || !state.Completed || state.SealedEnding != "ending-dispute-registered" {
		t.Fatal("codec qualification omitted committed tint, receipts, checkpoints or the sealed ending")
	}
	if !reflect.DeepEqual(state, route.store.Snapshot().Data(t.Context())) {
		t.Fatal("codec replay did not reach the route's exact saved result")
	}
}
