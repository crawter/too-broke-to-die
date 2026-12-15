// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

// Certification is a completed evidence candidate from the active attempt.
// EvidenceObjects are the ticket-specific authored objects, in manifest order;
// Terminal and Trigger name the actual certification interaction. Simulation
// must establish that the described evidence and hold actually occurred.
type Certification struct {
	Deed content.DeedID `json:"deed"`

	Attempt uint64 `json:"attempt"`

	Evidence string `json:"evidence"`

	EvidenceObjects []content.ObjectID `json:"evidence_objects"`

	Trigger string `json:"trigger"`

	Terminal content.ObjectID `json:"terminal"`

	HoldMilliseconds int64 `json:"hold_ms"`

	// MeasuredTicks is supplied by the completed timed equipment test.
	MeasuredTicks int `json:"measured_ticks,omitempty"`
}

// Receipt records a single certification event and its authored bindings.
type Receipt struct {
	Certification Certification `json:"certification"`

	Title string `json:"title"`

	TitleID content.PresentationID `json:"title_id"`

	Institution content.LocationID `json:"institution"`

	InstitutionName string `json:"institution_name"`

	Ordinal int `json:"ordinal"`

	Anchor content.AnchorID `json:"anchor"`
}

func cloneCertification(event Certification) Certification {
	event.EvidenceObjects = slices.Clone(event.EvidenceObjects)
	return event
}

func cloneReceipt(receipt Receipt) Receipt {
	receipt.Certification = cloneCertification(receipt.Certification)
	return receipt
}

func sameCertification(left, right Certification) bool {
	return left.Deed == right.Deed && left.Attempt == right.Attempt && left.Evidence == right.Evidence && slices.Equal(left.EvidenceObjects, right.EvidenceObjects) && left.Trigger == right.Trigger && left.Terminal == right.Terminal && left.HoldMilliseconds == right.HoldMilliseconds && left.MeasuredTicks == right.MeasuredTicks
}

// checkEvidence is a hot per-receipt helper; the enclosing operation is measured.
func (campaign *Campaign) checkEvidence(deed content.CampaignDeed, event Certification) error {
	return campaign.checkLevelEvidence(deed, event)
}
