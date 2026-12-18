// Copyright (C) 2026 crawter
// All rights reserved.

// Package campaign prepares, but does not persist, campaign transitions.
package campaign

import (
	"context"
	"errors"
	"fmt"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
)

var mon = monkit.Package()

var (
	// ErrInvalid means a snapshot or event violates the campaign contract.
	ErrInvalid = errors.New("invalid campaign data")
	// ErrConflict means a certification identity was reused with different data.
	ErrConflict = errors.New("campaign identity conflict")
	// ErrBlocked means a transition lacks prerequisites or another ticket is active.
	ErrBlocked = errors.New("campaign transition blocked")
)

// Campaign holds the validated authored level catalogue.
type Campaign struct {
	levels *levelCampaign
	deeds  map[content.DeedID]content.CampaignDeed
	gates  map[content.GateID]content.Gate
}

// New constructs a campaign from validated level content.
func New(ctx context.Context, manifest *content.Campaign) (_ *Campaign, err error) {
	defer mon.Task()(&ctx)(&err)

	if manifest == nil {
		return nil, fmt.Errorf("%w: nil manifest", ErrInvalid)
	}
	set, err := manifest.LevelData(ctx)
	if err != nil {
		return nil, err
	}
	if set == nil || len(set.Levels) == 0 {
		return nil, fmt.Errorf("%w: missing level content", ErrInvalid)
	}
	campaign := &Campaign{levels: newLevelCampaign(ctx, set), deeds: make(map[content.DeedID]content.CampaignDeed), gates: make(map[content.GateID]content.Gate)}
	for _, deed := range manifest.Deeds(ctx) {
		if _, exists := campaign.deeds[deed.Deed.ID]; exists || deed.Deed.ID == "" {
			return nil, fmt.Errorf("%w: duplicate task %s", ErrInvalid, deed.Deed.ID)
		}
		campaign.deeds[deed.Deed.ID] = deed
	}
	for _, gate := range manifest.Gates(ctx) {
		campaign.gates[gate.ID] = gate
	}
	return campaign, nil
}

// Accept prepares an active ticket. Switching tickets requires abandonment.
// Durable callers use Prepare so retries retain their operation identity.
func (campaign *Campaign) Accept(ctx context.Context, snapshot Snapshot, id content.DeedID) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	deed, exists := campaign.deeds[id]
	if !exists {
		return Snapshot{}, fmt.Errorf("%w: unknown task %s", ErrInvalid, id)
	}
	data := snapshot.Data(ctx)
	if data.SealedEnding != "" || (data.Active != "" && data.Active != id) || receiptIndex(data.Receipts, id) >= 0 {
		return Snapshot{}, fmt.Errorf("%w: sealed, active or certified ticket", ErrBlocked)
	}
	if missing := missingDeed(deed.Deed, data); len(missing) != 0 {
		return Snapshot{}, fmt.Errorf("%w: %v", ErrBlocked, missing)
	}
	if deed.Location != campaign.levels.current(data) {
		return Snapshot{}, fmt.Errorf("%w: ticket belongs to another level", ErrBlocked)
	}
	if data.Active == id {
		return Snapshot{data: data}, nil
	}
	if data.Anchor == "" {
		data.Anchor = deed.Deed.Anchor
	}
	for i := range data.Attempts {
		if data.Attempts[i].Deed == id {
			if data.Attempts[i].Number == ^uint64(0) {
				return Snapshot{}, fmt.Errorf("%w: attempt overflow", ErrInvalid)
			}
			data.Attempts[i].Number++
			data.Active = id
			return Snapshot{data: data}, nil
		}
	}
	data.Attempts = append(data.Attempts, Attempt{Deed: id, Number: 1})
	data.Active = id
	return Snapshot{data: data}, nil
}

// Reset prepares a fresh attempt without changing committed proof.
func (campaign *Campaign) Reset(ctx context.Context, snapshot Snapshot) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	data := snapshot.Data(ctx)
	if data.SealedEnding != "" || data.Active == "" {
		return Snapshot{}, fmt.Errorf("%w: no mutable active ticket", ErrBlocked)
	}
	for i := range data.Attempts {
		if data.Attempts[i].Deed == data.Active {
			if data.Attempts[i].Number == ^uint64(0) {
				return Snapshot{}, fmt.Errorf("%w: attempt overflow", ErrInvalid)
			}
			data.Attempts[i].Number++
			data.Attempts[i].Failed = ""
			return Snapshot{data: data}, nil
		}
	}
	return Snapshot{}, fmt.Errorf("%w: missing active attempt", ErrInvalid)
}

// Abandon prepares clearing an uncertified ticket, retaining its attempt history.
func (campaign *Campaign) Abandon(ctx context.Context, snapshot Snapshot) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	data := snapshot.Data(ctx)
	if data.SealedEnding != "" {
		return Snapshot{}, fmt.Errorf("%w: campaign sealed", ErrBlocked)
	}
	data.Active = ""
	return Snapshot{data: data}, nil
}

// DefeatBoss prepares a durable boss victory, never a receipt.
func (campaign *Campaign) DefeatBoss(ctx context.Context, snapshot Snapshot, id content.EncounterID) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	return campaign.defeatLevelBoss(ctx, snapshot, id)
}

// Apply prepares a certification; only its caller can durably publish it.
func (campaign *Campaign) Apply(ctx context.Context, snapshot Snapshot, event Certification) (_ Snapshot, _ Receipt, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, Receipt{}, err
	}
	return campaign.applyLevelCertification(ctx, snapshot, event)
}

func has[T comparable](values []T, value T) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func attemptNumber(attempts []Attempt, id content.DeedID) uint64 {
	for _, attempt := range attempts {
		if attempt.Deed == id {
			return attempt.Number
		}
	}
	return 0
}

func receiptIndex(receipts []Receipt, id content.DeedID) int {
	for i := range receipts {
		if receipts[i].Certification.Deed == id {
			return i
		}
	}
	return -1
}
