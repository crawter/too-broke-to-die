// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

func (campaign *Campaign) validateLevels(ctx context.Context, data State) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(data.Narratives) != 0 || len(data.Consequences) != 0 || len(data.Emergencies) != 0 || len(data.Incidents) != 0 || len(data.EncounterEvents) != 0 || len(data.CriticalItems) != 0 || data.DebtCents != 0 || data.Permit || data.Consent || data.Ending != "" || data.DonationTheft || data.SceneEntry != "" || data.SceneUnit != "" || data.TableauAcknowledged {
		return fmt.Errorf("%w: incompatible level campaign state", ErrInvalid)
	}
	if err = campaign.validateIncidents(ctx, data); err != nil {
		return err
	}
	seenAttempts := make(map[content.DeedID]bool)
	for _, attempt := range data.Attempts {
		_, exists := campaign.deeds[attempt.Deed]
		if !exists || seenAttempts[attempt.Deed] || attempt.Number == 0 || attempt.Failed != "" {
			return fmt.Errorf("%w: level attempt", ErrInvalid)
		}
		seenAttempts[attempt.Deed] = true
	}
	// Replay only durable facts. Attempts contain no live physical evidence.
	var prefix State
	for _, progress := range data.Progress {
		if prefix.SealedEnding != "" {
			return fmt.Errorf("%w: progress after ending", ErrInvalid)
		}
		if err = campaign.replayProgress(ctx, &prefix, data, progress); err != nil {
			return err
		}
	}
	if len(prefix.Receipts) != len(data.Receipts) || len(prefix.Defeated) != len(data.Defeated) || len(prefix.Observations) != len(data.Observations) || len(prefix.Checkpoints) != len(data.Checkpoints) || !slices.Equal(prefix.Progress, data.Progress) || prefix.Level != data.Level || prefix.SealedEnding != data.SealedEnding || prefix.Completed != data.Completed {
		return fmt.Errorf("%w: progress inventory or ending", ErrInvalid)
	}
	if data.Active != "" {
		deed, exists := campaign.deeds[data.Active]
		if !exists || data.SealedEnding != "" || !seenAttempts[data.Active] || receiptIndex(data.Receipts, data.Active) >= 0 || deed.Location != campaign.levels.current(data) || len(missingDeed(deed.Deed, data)) != 0 {
			return fmt.Errorf("%w: active level ticket", ErrInvalid)
		}
	}
	if !campaign.levelAnchorValid(ctx, data, data.Anchor) {
		return fmt.Errorf("%w: level restoration anchor", ErrInvalid)
	}
	return nil
}

func (campaign *Campaign) replayProgress(ctx context.Context, prefix *State, data State, progress ProgressRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	switch progress.Kind {
	case content.PrerequisiteReceipt:
		index := len(prefix.Receipts)
		if index >= len(data.Receipts) || progress.ID != content.PrerequisiteID(data.Receipts[index].Certification.Deed) {
			return fmt.Errorf("%w: receipt chronology", ErrInvalid)
		}
		receipt := data.Receipts[index]
		deed, exists := campaign.deeds[receipt.Certification.Deed]
		if !exists || receiptIndex(prefix.Receipts, deed.Deed.ID) >= 0 || receipt.Ordinal != index+1 || deed.Location != campaign.levels.current(*prefix) || len(missingDeed(deed.Deed, *prefix)) != 0 || receipt.Certification.Attempt != attemptNumber(data.Attempts, deed.Deed.ID) {
			return fmt.Errorf("%w: receipt prerequisites or attempt", ErrInvalid)
		}
		if receipt.Title != deed.Title || receipt.TitleID != deed.Deed.Title || receipt.Institution != deed.Location || receipt.InstitutionName != deed.InstitutionName || receipt.Anchor != deed.Deed.Anchor || receipt.Consequence != "" {
			return fmt.Errorf("%w: level receipt bindings", ErrInvalid)
		}
		if err = campaign.checkEvidence(deed, receipt.Certification); err != nil {
			return err
		}
		prefix.Receipts = append(prefix.Receipts, receipt)
		appendProgress(prefix, progress.Kind, progress.ID)
		if campaign.levels.tasks[deed.Deed.ID].Kind == content.TaskClosing {
			ending := campaign.levels.levels[deed.Location].Level.Ending
			if ending == nil || ending.Closing != deed.Deed.ID {
				return fmt.Errorf("%w: closing ending", ErrInvalid)
			}
			prefix.SealedEnding, prefix.Completed = ending.ID, true
		}
	case content.PrerequisiteBoss:
		index := len(prefix.Defeated)
		if index >= len(data.Defeated) || progress.ID != content.PrerequisiteID(data.Defeated[index]) || has(prefix.Defeated, data.Defeated[index]) {
			return fmt.Errorf("%w: boss chronology", ErrInvalid)
		}
		result, defeatErr := campaign.defeatLevelBoss(ctx, Snapshot{data: *prefix}, data.Defeated[index])
		if defeatErr != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, defeatErr)
		}
		*prefix = result.data
	case content.PrerequisiteObservation:
		index := len(prefix.Observations)
		if index >= len(data.Observations) || progress.ID != content.PrerequisiteID(data.Observations[index].ID) || len(missingDurable([]content.ObservationID{data.Observations[index].ID}, nil, *prefix)) == 0 {
			return fmt.Errorf("%w: observation chronology", ErrInvalid)
		}
		if err = campaign.recordObservation(prefix, data.Observations[index]); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	case content.PrerequisiteCheckpoint:
		return campaign.replayCheckpoint(ctx, prefix, data, progress)
	default:
		return fmt.Errorf("%w: progress kind", ErrInvalid)
	}
	return nil
}

func (campaign *Campaign) replayCheckpoint(ctx context.Context, prefix *State, data State, progress ProgressRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	index := len(prefix.Checkpoints)
	if index >= len(data.Checkpoints) {
		return fmt.Errorf("%w: checkpoint chronology", ErrInvalid)
	}
	record := data.Checkpoints[index]
	document, exists := campaign.levels.levels[record.Level]
	exit := document.Level.Exit
	if !exists || record.Level != campaign.levels.current(*prefix) || record.ID == "" || progress.ID != content.PrerequisiteID(record.ID) || record.ID != exit.Checkpoint || record.NextLevel != exit.NextLevel || record.Anchor != exit.NextAnchor || !requirementsMet(exit.Prerequisites, *prefix) || !requirementsMet(document.Level.Prerequisites, *prefix) || len(missingDurable(exit.Observations, nil, *prefix)) != 0 {
		return fmt.Errorf("%w: checkpoint bindings or prerequisites", ErrInvalid)
	}
	prefix.Checkpoints = append(prefix.Checkpoints, record)
	appendProgress(prefix, progress.Kind, progress.ID)
	if target, installed := campaign.levels.levels[exit.NextLevel]; installed && !requirementsMet(target.Level.Prerequisites, *prefix) {
		return fmt.Errorf("%w: checkpoint destination prerequisites", ErrInvalid)
	}
	prefix.Level, prefix.Anchor = record.NextLevel, record.Anchor
	return nil
}

func (campaign *Campaign) levelAnchorValid(ctx context.Context, data State, anchor content.AnchorID) bool {
	defer mon.Task()(&ctx)(nil)

	if anchor == "" {
		return data.Active == "" && len(data.Receipts) == 0 && len(data.Defeated) == 0 && len(data.Checkpoints) == 0
	}
	current := campaign.levels.current(data)
	if document, exists := campaign.levels.levels[current]; exists {
		return requirementsMet(document.Level.Prerequisites, data) && slices.ContainsFunc(document.Level.SafeAnchors, func(candidate content.Anchor) bool { return candidate.ID == anchor })
	}
	// Incremental content can save an authored destination before its level is
	// installed; only the exact last committed checkpoint can justify it.
	if len(data.Checkpoints) == 0 {
		return false
	}
	last := data.Checkpoints[len(data.Checkpoints)-1]
	return last.NextLevel == current && last.Anchor == anchor
}
