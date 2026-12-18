// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

var (
	campaignIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	digestPattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// OperationRecord binds a committed sequence to its exact request and result.
type OperationRecord struct {
	Sequence     uint64 `json:"sequence"`
	Digest       string `json:"digest"`
	ResultDigest string `json:"result_digest"`
}

// CertificationCandidate carries physical evidence only when work completed.
type CertificationCandidate struct {
	Completed bool          `json:"completed"`
	Event     Certification `json:"event"`
}

// EncounterCandidate identifies a completed or unfinished boss action.
type EncounterCandidate struct {
	Completed bool                `json:"completed"`
	Encounter content.EncounterID `json:"encounter"`
}

// AttemptAction identifies an explicit ticket lifecycle transition.
type AttemptAction string

const (
	// AttemptAccept starts an available ticket.
	AttemptAccept AttemptAction = "accept"
	// AttemptReset starts fresh work for the active ticket.
	AttemptReset AttemptAction = "reset"
	// AttemptAbandon clears the active ticket after confirmation.
	AttemptAbandon AttemptAction = "abandon"
)

// AttemptChange names the ticket affected by an identified operation.
type AttemptChange struct {
	Action AttemptAction  `json:"action"`
	Deed   content.DeedID `json:"deed"`
}

// AttemptFailure identifies the physical attempt that failed without certification.
type AttemptFailure struct {
	Deed    content.DeedID `json:"deed"`
	Attempt uint64         `json:"attempt"`
}

// Transition is an immutable request. Retries reuse its identity and payload.
// Exactly one operation is permitted; a level exit includes its observations.
// Gameplay death and service failure retain the committed snapshot, including
// its operation sequence: transient outcomes do not consume a durable identity.
type Transition struct {
	CampaignID    string                  `json:"campaign_id"`
	Sequence      uint64                  `json:"sequence"`
	Observation   *ObservationCandidate   `json:"observation,omitempty"`
	LevelExit     *LevelExitCandidate     `json:"level_exit,omitempty"`
	Attempt       *AttemptChange          `json:"attempt,omitempty"`
	Checkpoint    content.AnchorID        `json:"checkpoint,omitempty"`
	Certification *CertificationCandidate `json:"certification,omitempty"`
	Encounter     *EncounterCandidate     `json:"encounter,omitempty"`

	// Regrown uses State's socket bits. Nil keeps the committed mask;
	// a pointer to zero explicitly clears it in the private proposal.
	Regrown *uint8 `json:"regrown,omitempty"`

	GameplayDeath  bool            `json:"gameplay_death,omitempty"`
	ServiceFailure *AttemptFailure `json:"service_failure,omitempty"`
}

// Prepare returns a private proposal, never a persistence acknowledgment.
// The latest identical operation replays its result; conflicts fail closed.
func (campaign *Campaign) Prepare(ctx context.Context, snapshot Snapshot, transition Transition) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = campaign.Validate(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	if transition.Regrown != nil && *transition.Regrown > maximumRegrownMask {
		return Snapshot{}, fmt.Errorf("%w: regrown socket mask", ErrInvalid)
	}
	if !campaignIDPattern.MatchString(transition.CampaignID) || transition.Sequence == 0 || (snapshot.data.CampaignID != "" && snapshot.data.CampaignID != transition.CampaignID) {
		return Snapshot{}, fmt.Errorf("%w: campaign or operation identity", ErrInvalid)
	}
	encoded, err := json.Marshal(transition)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: encode operation: %w", ErrInvalid, err)
	}
	sum := sha256.Sum256(encoded)
	digest := hex.EncodeToString(sum[:])
	if transition.Sequence == snapshot.data.OperationSequence && snapshot.data.LatestOperation != nil {
		resultDigest, digestErr := digestState(ctx, snapshot.data)
		if digestErr != nil {
			return Snapshot{}, digestErr
		}
		if snapshot.data.LatestOperation.Digest != digest || snapshot.data.LatestOperation.ResultDigest != resultDigest {
			return Snapshot{}, fmt.Errorf("%w: operation %d", ErrConflict, transition.Sequence)
		}
		return Snapshot{data: snapshot.Data(ctx)}, nil
	}
	if snapshot.data.OperationSequence == math.MaxUint64 || transition.Sequence != snapshot.data.OperationSequence+1 {
		return Snapshot{}, fmt.Errorf("%w: stale or nonconsecutive operation", ErrConflict)
	}
	return campaign.prepareLevel(ctx, snapshot, transition, digest)
}

func (campaign *Campaign) recordNamedOperation(ctx context.Context, snapshot, proposed Snapshot, transition Transition, digest string) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	before, err := digestState(ctx, snapshot.data)
	if err != nil {
		return Snapshot{}, err
	}
	after, err := digestState(ctx, proposed.data)
	if err != nil {
		return Snapshot{}, err
	}
	if before == after {
		return proposed, nil
	}
	data := proposed.Data(ctx)
	data.CampaignID = transition.CampaignID
	data.OperationSequence = transition.Sequence
	after, err = digestState(ctx, data)
	if err != nil {
		return Snapshot{}, err
	}
	data.LatestOperation = &OperationRecord{Sequence: transition.Sequence, Digest: digest, ResultDigest: after}
	proposed = Snapshot{data: data}
	if err = campaign.Validate(ctx, proposed); err != nil {
		return Snapshot{}, err
	}
	return proposed, nil
}

func digestState(ctx context.Context, data State) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	data.LatestOperation = nil
	data.Attempts = slices.Clone(data.Attempts)
	for i := range data.Attempts {
		data.Attempts[i].Failed = ""
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("%w: encode operation result: %w", ErrInvalid, err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func validateOperation(data State) error {
	if data.OperationSequence == 0 {
		if data.CampaignID != "" || data.LatestOperation != nil {
			return fmt.Errorf("%w: operation metadata", ErrInvalid)
		}
		return nil
	}
	if !campaignIDPattern.MatchString(data.CampaignID) || data.LatestOperation == nil || data.LatestOperation.Sequence != data.OperationSequence || !digestPattern.MatchString(data.LatestOperation.Digest) || !digestPattern.MatchString(data.LatestOperation.ResultDigest) {
		return fmt.Errorf("%w: operation metadata", ErrInvalid)
	}
	return nil
}
