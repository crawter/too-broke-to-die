// Copyright (C) 2026 crawter
// All rights reserved.

package campaign

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
)

func (campaign *Campaign) levelCheckpoint(ctx context.Context, snapshot Snapshot, anchor content.AnchorID) (_ Snapshot, err error) {
	defer mon.Task()(&ctx)(&err)

	if snapshot.data.SealedEnding != "" || anchor == "" {
		return Snapshot{}, fmt.Errorf("%w: sealed campaign or missing anchor", ErrBlocked)
	}
	data := snapshot.Data(ctx)
	if !campaign.levelAnchorValid(ctx, data, anchor) {
		return Snapshot{}, fmt.Errorf("%w: checkpoint outside current level", ErrBlocked)
	}
	data.Anchor = anchor
	return Snapshot{data: data}, nil
}

func (campaign *Campaign) restoreLevelPlan(ctx context.Context, snapshot Snapshot) (_ RestorationPlan, err error) {
	defer mon.Task()(&ctx)(&err)

	data := snapshot.Data(ctx)
	plan := RestorationPlan{Location: campaign.levels.current(data), Anchor: data.Anchor,
		Receipts: data.Receipts, Defeated: data.Defeated, Observations: data.Observations, Checkpoints: data.Checkpoints,
		SealedEnding: data.SealedEnding, StateKey: content.StateSaved, Regrown: data.Regrown,
		Health: 100, Limbs: 4, Feces: 5, ClearTransient: true, ResetPartialBosses: true,
		ClearPositions: true, ClearProjectiles: true, ClearSmears: true, ClearCarriedLimbs: true,
		ClearEnemyDamage: true, ClearPartialEvidence: true, RestoreObjectOrigins: true, ResetEnemies: true}
	document, installed := campaign.levels.levels[plan.Location]
	if !installed {
		return plan, nil
	}
	plan.ObjectiveKey = document.Level.Goal
	if plan.Anchor == "" {
		for _, anchor := range document.Level.SafeAnchors {
			if anchor.Encounter == document.Level.Sections[0].ID {
				plan.Anchor = anchor.ID
				break
			}
		}
	}
	for _, anchor := range document.Level.SafeAnchors {
		if anchor.ID == plan.Anchor {
			plan.Section = anchor.Encounter
		}
	}
	for _, object := range document.Level.Objects {
		switch object.Role {
		case content.RoleActor:
			plan.MandatoryActors = append(plan.MandatoryActors, object.ID)
		case content.RoleTerminal:
			plan.ProtectedTerminals = append(plan.ProtectedTerminals, object.ID)
		}
	}
	for _, section := range document.Level.Sections {
		for _, gate := range section.Gates {
			if requirementsMet(gate.Prerequisites, data) {
				plan.Routes = append(plan.Routes, content.GateID(gate.Object))
			}
		}
	}
	if data.Active != "" {
		deed := campaign.deeds[data.Active]
		plan.ActiveTicket = data.Active
		plan.InitialObjects = slices.Clone(deed.Deed.Objects)
		plan.ObjectiveKey = campaign.levels.tasks[data.Active].Objective
	}
	if data.SealedEnding != "" {
		plan.StateKey = content.StateSealed
	}
	return plan, nil
}
