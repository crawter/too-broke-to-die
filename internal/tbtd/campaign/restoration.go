// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"

	"too-broke-to-die/internal/tbtd/content"
)

// RestorationPlan describes recovery without live positions or partial proof.
type RestorationPlan struct {
	Section              content.EncounterID
	Observations         []ObservationRecord
	Checkpoints          []CheckpointRecord
	SealedEnding         content.EndingID
	ObjectiveKey         content.ObjectiveKey
	StateKey             content.StateKey
	Location             content.LocationID
	Anchor               content.AnchorID
	Routes               []content.GateID
	Receipts             []Receipt
	Defeated             []content.EncounterID
	MandatoryActors      []content.ObjectID
	ProtectedTerminals   []content.ObjectID
	ActiveTicket         content.DeedID
	InitialObjects       []content.ObjectID
	Health               int
	Limbs                int
	Regrown              uint8
	Feces                int
	ClearTransient       bool
	ClearPositions       bool
	ClearProjectiles     bool
	ClearSmears          bool
	ClearCarriedLimbs    bool
	ClearEnemyDamage     bool
	ClearPartialEvidence bool
	RestoreObjectOrigins bool
	ResetEnemies         bool
	ResetPartialBosses   bool
}

// Checkpoint prepares a reached safe anchor before resources are restored.
func (campaign *Campaign) Checkpoint(ctx context.Context, snapshot Snapshot, anchor content.AnchorID) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	return campaign.levelCheckpoint(ctx, snapshot, anchor)
}

// RestorePlan describes recovery without changing progress or attempt numbers.
func (campaign *Campaign) RestorePlan(ctx context.Context, snapshot Snapshot) (_ RestorationPlan, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return RestorationPlan{}, err
	}
	return campaign.restoreLevelPlan(ctx, snapshot)
}
