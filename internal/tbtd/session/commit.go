// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/simulation"
)

type progressOwner string

const (
	ownerService progressOwner = "service"

	ownerBoss progressOwner = "boss"

	ownerLevelProgress progressOwner = "level-progress"

	ownerLevelExit progressOwner = "level-exit"

	ownerClosing progressOwner = "closing"
)

func (service *Service) beginCommit(ctx context.Context, proposal campaign.Snapshot, operation OperationID, owner progressOwner, label string, destination AppState) (err error) {
	defer mon.Task()(&ctx)(&err)
	if service.pending != nil || service.id == "" || service.revision == math.MaxUint64 || !validPayloadDigest(service.digest) {
		return fmt.Errorf("%w: no writable acknowledged revision", StorageConflict)
	}
	if err = service.campaign.Validate(ctx, proposal); err != nil {
		return err
	}
	id, err := service.nextID(ctx)
	if err != nil {
		return err
	}
	request, err := NewProgressRequest(ctx, ProgressInput{ID: id, Kind: CommitProgress, Campaign: service.id, ExpectedRevision: service.revision, ExpectedDigest: service.digest, Operation: operation, Proposal: proposal})
	if err != nil {
		return err
	}

	pending := &pendingProgress{request: request, owner: owner, label: label, destination: destination}
	if owner == ownerService && service.world.ServiceView(ctx).Status == simulation.ServicePending {
		view := service.world.ServiceView(ctx)
		pending.evidenceAttempt = campaign.Attempt{Deed: view.Deed, Number: view.Attempt}
		pending.evidenceProposal = simulation.EvidenceProposalID(id)
		if err = service.world.MarkEvidenceProposed(ctx, pending.evidenceAttempt, pending.evidenceProposal); err != nil {
			return err
		}
	}
	if err = service.policy.Transition(ctx, BeginSave, ""); err != nil {
		return err
	}
	service.pending = pending
	service.save, service.failure = SavePending, ""
	service.submit(ctx, request, false)
	return nil
}

func (service *Service) submit(ctx context.Context, request ProgressRequest, discard bool) {
	defer mon.Task()(&ctx)(nil)
	pending := service.pending
	pending.active = request
	var err error
	if discard {
		boundary, ok := service.store.(ProgressDiscarder)
		if !ok {
			err = fmt.Errorf("%w: store cannot confirm discard", StorageConflict)
		} else {
			err = boundary.DiscardProgress(ctx, request)
		}
	} else {
		err = service.store.Submit(ctx, request)
	}
	if err != nil {
		pending.inFlight = false
		service.fail(ctx, StorageDenied)
		return
	}
	pending.inFlight, pending.discarding = true, discard
	pending.elapsed = 0
}

func (service *Service) fail(ctx context.Context, code ErrorCode) {
	defer mon.Task()(&ctx)(nil)
	if code == "" {
		code = StorageDenied
	}
	service.failure, service.save = code, SaveError
	if service.policy.State() == StateTitle && service.pending != nil && service.pending.label == "new_game_lookup" {
		if err := service.policy.Transition(ctx, ContinueGame, ""); err != nil {
			service.failure = Internal
			return
		}
	}
	if service.policy.State() == StateSaving || service.policy.State() == StateRestoring {
		if err := service.policy.Transition(ctx, SaveFailure, ""); err != nil {
			service.failure = Internal
		}
	}
}

func (service *Service) poll(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	pending := service.pending
	active := pending.active.Data()
	result, pollErr := service.store.Poll(ctx, active.ID)
	if pollErr != nil {
		pending.inFlight = false
		service.fail(ctx, StorageDenied)
		return nil
	}
	data := result.Data(ctx)
	if data.Status == StoragePending && data.ID == active.ID {
		return nil
	}
	pending.inFlight = false
	if data.ID != active.ID {
		service.fail(ctx, StorageConflict)
		return nil
	}
	original := pending.request.Data()
	if original.Kind == CommitProgress {
		return service.commitResult(ctx, data)
	}
	return service.loadResult(ctx, data)
}

func validPayloadDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, digit := range value {
		if (digit < '0' || digit > '9') && (digit < 'a' || digit > 'f') {
			return false
		}
	}
	return true
}

func (service *Service) commitResult(ctx context.Context, data ProgressResultData) (err error) {
	defer mon.Task()(&ctx)(&err)
	pending := service.pending
	input := pending.request.Data()
	// A confirmed reload may report the original operation rather than the
	// previous revision. Resolve identity before deciding anything was lost.
	loading := pending.active.Data().Kind == LoadActive
	if data.Status == StorageSucceeded && loading && data.Operation == (OperationID{}) {
		previous, normalizeErr := service.campaign.Restore(ctx, service.committed.Data(ctx))
		if normalizeErr != nil || data.Campaign != input.Campaign || !data.RevisionKnown || data.Revision != input.ExpectedRevision || data.PayloadDigest != input.ExpectedDigest || service.campaign.Validate(ctx, data.Snapshot) != nil || !reflect.DeepEqual(data.Snapshot.Data(ctx), previous.Data(ctx)) {
			service.fail(ctx, StorageConflict)
			return nil
		}
		service.pending = nil
		service.setNotice(NoticeDiscarded, pending.label, "Discarded: "+pending.label)
		service.save, service.failure = SaveNone, ""
		if err = service.policy.Transition(ctx, SaveFailure, ""); err != nil {
			return err
		}
		return service.restore(ctx, ReloadProgress)
	}
	if data.Campaign != input.Campaign || data.Operation != input.Operation {
		service.fail(ctx, StorageConflict)
		return nil
	}
	if data.PayloadDigest != "" {
		if !validPayloadDigest(data.PayloadDigest) || (pending.digest != "" && pending.digest != data.PayloadDigest) {
			service.fail(ctx, StorageConflict)
			return nil
		}
		pending.digest = data.PayloadDigest
	}
	switch data.Status {
	case StorageSucceeded:
		normalized, normalizeErr := service.campaign.Restore(ctx, input.Proposal.Data(ctx))
		if normalizeErr != nil || !data.RevisionKnown || data.Revision != input.ExpectedRevision+1 || !validPayloadDigest(data.PayloadDigest) || service.campaign.Validate(ctx, data.Snapshot) != nil || !reflect.DeepEqual(normalized.Data(ctx), data.Snapshot.Data(ctx)) {
			service.fail(ctx, StorageConflict)
			return nil
		}
		if err = service.acknowledge(ctx, data); err != nil {
			service.fail(ctx, Internal)
			return err
		}
		return nil
	case StorageNotInstalled:
		if !pending.resolving && !pending.discarding {
			service.fail(ctx, StorageConflict)
			return nil
		}
		return service.notInstalled(ctx)
	default:
		service.fail(ctx, resultCode(data))
		return nil
	}
}

func resultCode(data ProgressResultData) ErrorCode {
	switch data.Status {
	case StorageConflicting:
		return StorageConflict
	case StorageCorrupt:
		return SaveCorrupt
	case StorageTooNew:
		return SaveTooNew
	case StorageIncompatible:
		return ContentIncompatible
	default:
		return data.Code
	}
}

func (service *Service) acknowledge(ctx context.Context, data ProgressResultData) (err error) {
	defer mon.Task()(&ctx)(&err)
	input := service.pending.request.Data()
	ack := simulation.ServiceAcknowledgment{Succeeded: true, CampaignID: string(service.id), Sequence: input.Operation.Sequence, Snapshot: input.Proposal}
	return service.acknowledgeLevel(ctx, data, ack)
}
