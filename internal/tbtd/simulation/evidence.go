// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"context"
	"fmt"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
)

// LimbRejectionCode identifies a limb-action refusal independently of text.
type LimbRejectionCode string

// RegenEvidenceUnsaved means regeneration would destroy uncommitted proof.
const RegenEvidenceUnsaved LimbRejectionCode = "regen_evidence_unsaved"

// EvidenceProposalID identifies one immutable snapshot submitted for storage.
type EvidenceProposalID string

type limbEvidence struct {
	attempt campaign.Attempt
	limb    string
	holder  content.ObjectID
}

func evidenceAttempt(attempt campaign.Attempt) campaign.Attempt {
	return campaign.Attempt{Deed: attempt.Deed, Number: attempt.Number}
}

// limbEvidenceProtected is measured by the enclosing interaction tick.
func (world *World) limbEvidenceProtected(id string) bool {
	for _, evidence := range world.limbs.evidence {
		if evidence.limb == id {
			return true
		}
	}
	return false
}

// protectLimbEvidence is measured by the enclosing holder or projectile tick.
func (world *World) protectLimbEvidence(limb, holder string) {
	attempt := evidenceAttempt(world.service.attempt)
	if attempt.Deed == "" || attempt.Number == 0 || attempt == world.limbs.savedAttempt || world.service.status == ServiceCertified {
		return
	}
	binding := limbEvidence{attempt: attempt, limb: limb, holder: content.ObjectID(holder)}
	for _, existing := range world.limbs.evidence {
		if existing == binding {
			return
		}
	}
	world.limbs.evidence = append(world.limbs.evidence, binding)
	// A proposal cannot acknowledge evidence acquired after its preparation.
	world.limbs.proposal = ""
}

func (world *World) evidenceCanSettle() bool {
	return world.service.attempt.Deed != "" && world.service.status != ServiceCertified && (world.service.roles[content.RolePlate] != "" || world.service.roles[content.RolePaddle] != "")
}

func (world *World) captureLimbEvidence(ctx context.Context) {
	defer mon.Task()(&ctx)(nil)
	if !world.evidenceCanSettle() {
		return
	}
	for _, holder := range world.objects.items {
		plate := holder.Kind == ObjectPlate && holder.ID == string(world.service.roles[content.RolePlate])
		receiver := holder.Kind == ObjectPaddle && holder.ID == string(world.service.roles[content.RolePaddle])
		if !plate && !receiver {
			continue
		}
		for _, limb := range world.limbs.objects {
			if limb.Generation != world.limbs.generation || limb.Carried || limb.Airborne {
				continue
			}
			if limb.Position.X >= holder.Bounds.X && limb.Position.X <= holder.Bounds.X+holder.Bounds.Width && limb.Position.Y >= holder.Bounds.Y && limb.Position.Y <= holder.Bounds.Y+holder.Bounds.Height {
				world.protectLimbEvidence(limb.ID, holder.ID)
			}
		}
	}
}

func (world *World) finishRegeneration(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	state := &world.limbs
	if !state.regenDue {
		return nil
	}
	state.regenDue = false
	if len(state.evidence) != 0 {
		state.invalid = RegenEvidenceUnsaved
		return nil
	}
	state.objects = nil
	state.carried, state.payload = "", false
	state.generation++
	missing := AllLimbs &^ world.motion.limbs
	if err = world.SetPlayerLimbs(ctx, AllLimbs); err != nil {
		return err
	}
	state.regrown |= missing
	state.events = append(state.events, LimbEvent{Kind: "regenerated"}, LimbEvent{Kind: "capability"})
	return nil
}

// MarkEvidenceProposed associates proof with the immutable certification
// proposal. Failed trials and attempt-transition snapshots do not save proof.
func (world *World) MarkEvidenceProposed(ctx context.Context, attempt campaign.Attempt, proposalID EvidenceProposalID) (err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || proposalID == "" || evidenceAttempt(attempt) != evidenceAttempt(world.service.attempt) || world.service.pending == nil || world.service.prepared == nil {
		return fmt.Errorf("no matching evidence proposal")
	}
	if world.limbs.proposal != "" && world.limbs.proposal != proposalID {
		return fmt.Errorf("evidence proposal identity changed")
	}

	world.limbs.proposal = proposalID
	return nil
}

// AckEvidenceSaved releases only proof bound to the acknowledged proposal.
// The session calls it after validating storage's exact snapshot acknowledgment.
func (world *World) AckEvidenceSaved(ctx context.Context, attempt campaign.Attempt, proposalID EvidenceProposalID) (err error) {
	defer mon.Task()(&ctx)(&err)
	if world == nil || world.service.status != ServiceCertified || proposalID == "" || proposalID != world.limbs.proposal || evidenceAttempt(attempt) != evidenceAttempt(world.service.attempt) {
		return fmt.Errorf("evidence acknowledgment identity mismatch")
	}

	world.limbs.savedAttempt = evidenceAttempt(attempt)
	world.limbs.evidence = nil
	world.limbs.proposal = ""
	if world.limbs.invalid == RegenEvidenceUnsaved {
		world.limbs.invalid = ""
	}
	return nil
}
