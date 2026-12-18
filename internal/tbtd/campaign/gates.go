// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/content"
)

// MissingDeed reports identities blocking an authored certification.
func (campaign *Campaign) MissingDeed(ctx context.Context, snapshot Snapshot, id content.DeedID) (_ []string, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return nil, err
	}
	deed, exists := campaign.deeds[id]
	if !exists {
		return nil, fmt.Errorf("%w: unknown task %s", ErrInvalid, id)
	}
	return missingDeed(deed.Deed, snapshot.data), nil
}

// MissingGate reports identities blocking an authored route gate.
func (campaign *Campaign) MissingGate(ctx context.Context, snapshot Snapshot, id content.GateID) (_ []string, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return nil, err
	}
	gate, exists := campaign.gates[id]
	if !exists {
		return nil, fmt.Errorf("%w: unknown gate %s", ErrInvalid, id)
	}
	missing := missingRequirements(gate.Deeds, gate.Defeated, snapshot.data)
	return append(missing, missingDurable(gate.Observations, gate.Checkpoints, snapshot.data)...), nil
}

// These per-reference lookups are measured by their enclosing queries.
func missingDeed(deed content.Deed, data State) []string {
	missing := missingRequirements(deed.Prerequisites, deed.Defeated, data)
	return append(missing, missingDurable(deed.Observations, deed.Checkpoints, data)...)
}

func missingRequirements(deeds []content.DeedID, defeated []content.EncounterID, data State) []string {
	var missing []string
	for _, id := range deeds {
		if receiptIndex(data.Receipts, id) < 0 {
			missing = append(missing, string(id))
		}
	}
	for _, id := range defeated {
		if !has(data.Defeated, id) {
			missing = append(missing, string(id))
		}
	}
	return missing
}
