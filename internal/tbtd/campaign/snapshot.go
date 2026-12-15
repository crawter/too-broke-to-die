// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

const maximumRegrownMask uint8 = 15

// Attempt identifies the latest accepted attempt for a ticket.
type Attempt struct {
	Deed content.DeedID `json:"deed"`

	Number uint64 `json:"number"`

	// Failed is transient work and must be empty in a durable snapshot.
	Failed string `json:"failed,omitempty"`
}

// State contains durable campaign facts, never live physical evidence.
type State struct {
	Level content.LocationID `json:"level,omitempty"`

	Observations []ObservationRecord `json:"observations,omitempty"`

	Checkpoints []CheckpointRecord `json:"checkpoints,omitempty"`

	Progress []ProgressRecord `json:"progress,omitempty"`

	SealedEnding content.EndingID `json:"sealed_ending,omitempty"`

	Receipts []Receipt `json:"receipts"`

	Attempts []Attempt `json:"attempts"`

	Active content.DeedID `json:"active"`

	Defeated []content.EncounterID `json:"defeated"`

	CampaignID string `json:"campaign_id,omitempty"`

	OperationSequence uint64 `json:"operation_sequence,omitempty"`

	LatestOperation *OperationRecord `json:"latest_operation,omitempty"`

	Anchor content.AnchorID `json:"anchor"`

	Completed bool `json:"completed"`

	// Regrown preserves socket tint independently of attached limbs:
	// 1 left arm, 2 right arm, 4 left leg, 8 right leg.
	Regrown uint8 `json:"regrown,omitempty"`
}

// Snapshot owns its state; Data returns deep copies. Its zero value is empty.
type Snapshot struct{ data State }

// Data returns an independent serializable copy.
func (snapshot Snapshot) Data(ctx context.Context) State {
	defer mon.Task()(&ctx)(nil)

	data := snapshot.data
	data.Receipts = make([]Receipt, len(snapshot.data.Receipts))
	for i, receipt := range snapshot.data.Receipts {
		data.Receipts[i] = cloneReceipt(receipt)
	}
	data.Observations = cloneObservations(data.Observations)
	data.Checkpoints = slices.Clone(data.Checkpoints)
	data.Progress = slices.Clone(data.Progress)
	data.Attempts = slices.Clone(data.Attempts)
	data.Defeated = slices.Clone(data.Defeated)
	if data.LatestOperation != nil {
		record := *data.LatestOperation
		data.LatestOperation = &record
	}
	return data
}

// Credits counts receipt identities, not a stored balance.
func (snapshot Snapshot) Credits() int { return len(snapshot.data.Receipts) }

// Restore validates decoded data without claiming that it is durable.
func (campaign *Campaign) Restore(ctx context.Context, state State) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	candidate := Snapshot{data: state}
	candidate = Snapshot{data: candidate.Data(ctx)}
	if err = campaign.Validate(ctx, candidate); err != nil {
		return Snapshot{}, err
	}
	if state.LatestOperation != nil {
		digest, digestErr := digestState(ctx, candidate.data)
		if digestErr != nil {
			return Snapshot{}, digestErr
		}
		if digest != state.LatestOperation.ResultDigest {
			return Snapshot{}, fmt.Errorf("%w: operation result digest", ErrConflict)
		}
	}
	return campaign.clearWork(ctx, candidate), nil
}

// Validate checks membership, chronology and authored prerequisite bindings.
func (campaign *Campaign) Validate(ctx context.Context, snapshot Snapshot) (err error) {
	defer mon.Task()(&ctx)(&err)

	if campaign == nil || campaign.levels == nil {
		return fmt.Errorf("%w: missing level campaign", ErrInvalid)
	}
	return campaign.validateLevels(ctx, snapshot.data)
}
