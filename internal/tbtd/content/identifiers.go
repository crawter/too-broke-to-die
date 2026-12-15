// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"regexp"
	"strings"
)

// LocationID identifies a campaign level independently of its display name.
type LocationID string

// EncounterID identifies an authored section or boss.
type EncounterID string

// ObjectID identifies an authored interactive object or actor.
type ObjectID string

// AnchorID identifies a named recovery point.
type AnchorID string

// DeedID identifies one non-repeatable task receipt.
type DeedID string

// EndingID identifies the sealed campaign ending.
type EndingID string

// GateID identifies an authored route gate.
type GateID string

// PresentationID identifies a presentation resource independently of its path.
type PresentationID string

// ObservationID identifies replay-safe recorded evidence.
type ObservationID string

// CheckpointID identifies durable progress between levels.
type CheckpointID string

// EvidenceID identifies one ordered clue in the campaign.
type EvidenceID string

// PrerequisiteID is interpreted only together with its PrerequisiteKind.
type PrerequisiteID string

// LoadGroupID identifies shared assets or one level's asset group.
type LoadGroupID string

var (
	identifierPattern         = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)+$`)
	campaignIdentifierPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
)

// ValidCampaignID reports lowercase authored identity syntax, not membership.
func ValidCampaignID(id string) bool {
	return len(id) <= 160 && campaignIdentifierPattern.MatchString(id)
}

func validID(id, prefix string) bool {
	if prefix == "OBJ" || prefix == "CON" {
		return ValidCampaignID(id)
	}
	return len(id) <= 160 && strings.HasPrefix(id, prefix+"-") && identifierPattern.MatchString(id)
}

func validPresentationID(id string) bool {
	for _, prefix := range []string{"ART", "AN", "FX", "UI", "MUS", "AMB", "SFX", "STG", "VOC", "TXT", "DLG", "TUT", "CAP", "FONT"} {
		if validID(id, prefix) {
			return true
		}
	}
	return false
}
