// Copyright (C) 2026 crawter
// All rights reserved.

package simulation

import (
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
)

func evidenceWorld(t *testing.T, kind ObjectKind) *World {
	t.Helper()
	world := combatWorld(t)
	world.initLimbs()
	if err := world.SetPlayerLimbs(t.Context(), AllLimbs&^LeftArm); err != nil {
		t.Fatal(err)
	}
	world.service.attempt = campaign.Attempt{Deed: "evidence-request", Number: 1}
	world.service.status = ServiceActive
	world.service.roles = map[content.ObjectRole]content.ObjectID{content.RolePlate: "holder", content.RolePaddle: "holder"}
	box := Rect{X: 100, Width: 40, Height: 4}
	if kind == ObjectPaddle {
		box = Rect{X: 40, Y: 10, Width: 2, Height: 40}
	}
	addObject(t, world, "holder", kind, box)
	if kind == ObjectPlate {
		gate := PuzzleObject{ID: "route", Kind: ObjectGate, Plate: "holder", Bounds: Rect{X: 200, Width: 16, Height: 80}, Origin: Rect{X: 200, Width: 16, Height: 80}, Reachable: Rect{X: -900, Y: -100, Width: 1800, Height: 500}}
		if err := world.AddPuzzleObject(t.Context(), gate); err != nil {
			t.Fatal(err)
		}
	}
	return world
}

func heldEvidence(t *testing.T, world *World) {
	t.Helper()
	box := world.objects.items[0].Bounds
	world.limbs.objects = []LimbObject{{ID: "proof", Socket: SocketLeftArm, Generation: 1, Position: Vector{X: centerX(box), Y: box.Y + Tolerance}}}
	world.objects.items[0].Latched = true
	objectTick(t, world, PlayerCommand{})
	if world.objects.items[0].Kind == ObjectPlate {
		if err := world.LatchPlate(t.Context(), "holder"); err != nil {
			t.Fatal(err)
		}
	}
	if len(world.limbs.evidence) != 1 {
		t.Fatal("settled evidence was not bound")
	}
}

func TestRegenerationPreservesBoundEvidenceAtBothBoundaries(t *testing.T) {
	for _, kind := range []ObjectKind{ObjectPlate, ObjectPaddle} {
		for _, late := range []bool{false, true} {
			t.Run(string(kind)+map[bool]string{false: "/start", true: "/completion"}[late], func(t *testing.T) {
				world := evidenceWorld(t, kind)
				if late {
					objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
					for range 89 {
						objectTick(t, world, PlayerCommand{})
					}
				}
				heldEvidence(t, world)
				before := world.LimbView(t.Context())
				holders := world.Objects(t.Context())

				if !late {
					objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
				}
				for range 180 {
					objectTick(t, world, PlayerCommand{})
				}

				after := world.LimbView(t.Context())
				if after.Invalid != RegenEvidenceUnsaved || after.Channel != "" || after.Attached != before.Attached || after.Generation != before.Generation || !reflect.DeepEqual(after.Objects, before.Objects) || !reflect.DeepEqual(world.Objects(t.Context()), holders) {
					t.Fatalf("regeneration changed unsaved proof: before %+v, after %+v, holders %+v", before, after, world.Objects(t.Context()))
				}
				if got := world.limbs.evidence[0]; got.attempt != world.service.attempt || got.limb != "proof" || got.holder != "holder" {
					t.Fatalf("incomplete evidence identity: %+v", got)
				}
			})
		}
	}
}

func TestEvidenceSettlingOnRegenerationCompletionTick(t *testing.T) {
	for _, kind := range []ObjectKind{ObjectPlate, ObjectPaddle} {
		t.Run(string(kind), func(t *testing.T) {
			world := evidenceWorld(t, kind)
			objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
			for range 178 {
				objectTick(t, world, PlayerCommand{})
			}
			limb := LimbObject{ID: "proof", Socket: SocketLeftArm, Generation: 1, Position: Vector{X: 110, Y: Tolerance}, Velocity: Vector{Y: -10}, Airborne: true, Bounced: true, FlightTick: world.state.Tick}
			if kind == ObjectPaddle {
				limb.Position, limb.Velocity = Vector{X: 38, Y: 20}, Vector{X: 600}
				limb.Damaging = true
			}
			world.limbs.objects = []LimbObject{limb}

			objectTick(t, world, PlayerCommand{})

			view := world.LimbView(t.Context())
			if view.Invalid != RegenEvidenceUnsaved || view.Generation != 1 || view.Attached != AllLimbs&^LeftArm || len(view.Objects) != 1 || view.Objects[0].Airborne || !world.Objects(t.Context())[0].Active {
				t.Fatalf("completion destroyed newly settled proof: %+v %+v", view, world.Objects(t.Context()))
			}
		})
	}
}

func TestProtectedEvidenceCannotBeRetrievedOrResetThroughObjects(t *testing.T) {
	world := evidenceWorld(t, ObjectPaddle)
	heldEvidence(t, world)
	before := world.LimbView(t.Context())
	holders := world.Objects(t.Context())

	objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Interact)}})
	world.ResetObjects(t.Context())
	objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})

	after := world.LimbView(t.Context())
	if after.Invalid != RegenEvidenceUnsaved || after.Carried != "" || after.Attached != before.Attached || !reflect.DeepEqual(after.Objects, before.Objects) || !reflect.DeepEqual(world.Objects(t.Context()), holders) {
		t.Fatalf("object interaction bypassed evidence protection: %+v", after)
	}
}

func TestEvidenceRequiresExactCertificationAcknowledgment(t *testing.T) {
	ctx := t.Context()
	owner, manifest, bays, committed, world := activeService(t, 2)
	completeServiceActions(t, world)
	attempt := world.service.attempt
	before := world.LimbView(ctx)
	if before.Invalid != RegenEvidenceUnsaved {
		t.Fatal("pending certification released evidence")
	}
	proposal, err := world.PrepareService(ctx, owner, committed, campaign.Transition{CampaignID: serviceCampaignID, Sequence: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err = world.MarkEvidenceProposed(ctx, attempt, "saved-proof"); err != nil {
		t.Fatal(err)
	}

	for _, mismatch := range []struct {
		attempt  campaign.Attempt
		proposal EvidenceProposalID
	}{
		{attempt: campaign.Attempt{Deed: attempt.Deed, Number: attempt.Number + 1}, proposal: "saved-proof"},
		{attempt: campaign.Attempt{Deed: "another-request", Number: attempt.Number}, proposal: "saved-proof"},
		{attempt: attempt, proposal: "another-snapshot"},
		{attempt: attempt},
	} {
		if err = world.AckEvidenceSaved(ctx, mismatch.attempt, mismatch.proposal); err == nil {
			t.Fatal("mismatched acknowledgment accepted")
		}
	}
	if err = world.AckEvidenceSaved(ctx, attempt, "saved-proof"); err == nil {
		t.Fatal("pending proposal released evidence before certification acknowledgment")
	}
	failed := serviceAck(proposal)
	failed.Succeeded = false
	if err = world.AcknowledgeService(ctx, owner, manifest, bays, failed); err == nil {
		t.Fatal("failed save accepted")
	}
	if got := world.LimbView(ctx); got.Invalid != RegenEvidenceUnsaved || got.Generation != before.Generation || !reflect.DeepEqual(got.Objects, before.Objects) {
		t.Fatalf("failed save lost proof: %+v", got)
	}
	if err = world.MarkEvidenceProposed(ctx, attempt, "saved-proof"); err != nil {
		t.Fatal(err)
	}
	if err = world.AcknowledgeService(ctx, owner, manifest, bays, serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if err = world.AckEvidenceSaved(ctx, attempt, "saved-proof"); err != nil {
		t.Fatal(err)
	}
	objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
	for range 179 {
		objectTick(t, world, PlayerCommand{})
	}

	after := world.LimbView(ctx)
	if after.Invalid != "" || after.Generation != before.Generation+1 || after.Attached != AllLimbs || len(after.Objects) != 0 {
		t.Fatalf("saved proof blocked ordinary regeneration: %+v", after)
	}
}

func TestAttemptTransitionsDiscardEvidenceOnlyAfterCommit(t *testing.T) {
	for _, action := range []campaign.AttemptAction{campaign.AttemptReset, campaign.AttemptAbandon} {
		t.Run(string(action), func(t *testing.T) {
			ctx := t.Context()
			owner, manifest, bays, committed, world := activeService(t, 2)
			world.initLimbs()
			if err := world.SetPlayerLimbs(ctx, AllLimbs&^LeftArm); err != nil {
				t.Fatal(err)
			}
			var box Rect
			for _, holder := range world.objects.items {
				if holder.ID == string(world.service.roles[content.RolePaddle]) {
					box = holder.Bounds
				}
			}
			world.limbs.objects = []LimbObject{{ID: "proof", Socket: SocketLeftArm, Generation: 1, Position: Vector{X: centerX(box), Y: centerY(box)}}}
			world.captureLimbEvidence(ctx)
			if len(world.limbs.evidence) != 1 {
				t.Fatal("receiver did not bind reset evidence")
			}
			serviceHold(t, world, 160, nil)
			if _, err := world.RequestService(ctx, owner, manifest, committed, action, world.service.attempt.Deed); err != nil {
				t.Fatal(err)
			}
			proposal, err := world.PrepareService(ctx, owner, committed, campaign.Transition{CampaignID: serviceCampaignID, Sequence: 1})
			if err != nil {
				t.Fatal(err)
			}
			if world.LimbView(ctx).Invalid != RegenEvidenceUnsaved {
				t.Fatal("uncommitted attempt transition released proof")
			}
			restored, err := NewWorld(ctx, owner, manifest, committed, bays, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(restored.limbs.evidence) != 0 || len(restored.LimbView(ctx).Objects) != 0 || restored.LimbView(ctx).Invalid != "" {
				t.Fatal("uncommitted proof survived restoration")
			}

			err = world.AcknowledgeService(ctx, owner, manifest, bays, serviceAck(proposal))
			if err != nil {
				t.Fatal(err)
			}

			view := world.LimbView(ctx)
			if len(world.limbs.evidence) != 0 || view.Invalid != "" || len(view.Objects) != 1 || view.Objects[0].Position == (Vector{X: centerX(box), Y: centerY(box)}) || view.Generation != 1 {
				t.Fatalf("attempt transition retained old evidence binding or placement: %+v", view)
			}
		})
	}
}

func TestSavedAttemptFailureDoesNotSaveLimbProof(t *testing.T) {
	ctx := t.Context()
	owner, manifest, bays, committed, world := activeService(t, 2)
	world.initLimbs()
	if err := world.SetPlayerLimbs(ctx, AllLimbs&^LeftArm); err != nil {
		t.Fatal(err)
	}
	for _, holder := range world.objects.items {
		if holder.ID == string(world.service.roles[content.RolePaddle]) {
			world.limbs.objects = []LimbObject{{ID: "proof", Socket: SocketLeftArm, Generation: 1, Position: Vector{X: centerX(holder.Bounds), Y: centerY(holder.Bounds)}}}
		}
	}
	world.captureLimbEvidence(ctx)
	serviceHold(t, world, 970, nil)
	if world.ServiceView(ctx).Status != ServiceFailed {
		t.Fatal("premature switch did not fail the attempt")
	}
	proposal, err := world.PrepareService(ctx, owner, committed, campaign.Transition{CampaignID: serviceCampaignID, Sequence: 1})
	if err != nil {
		t.Fatal(err)
	}

	err = world.AcknowledgeService(ctx, owner, manifest, bays, serviceAck(proposal))
	if err != nil {
		t.Fatal(err)
	}

	if world.LimbView(ctx).Invalid != RegenEvidenceUnsaved || len(world.limbs.evidence) != 1 {
		t.Fatal("saving failure released unsaved proof")
	}
	if err = world.MarkEvidenceProposed(ctx, world.service.attempt, "failure-snapshot"); err == nil {
		t.Fatal("failure snapshot was accepted as a proof proposal")
	}
}

func TestRegenerationStillRefusesCompleteBody(t *testing.T) {
	world := combatWorld(t)

	objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})

	view := world.LimbView(t.Context())
	if view.Invalid != "no_missing_limbs" || view.Attached != AllLimbs || view.Generation != 1 || view.Channel != "" || len(view.Objects) != 0 {
		t.Fatalf("complete body regeneration changed: %+v", view)
	}
}

func TestOnlyBoundActiveAttemptEvidenceBlocksRegeneration(t *testing.T) {
	for _, test := range []struct {
		name   string
		active bool
		bound  bool
	}{
		{name: "no attempt", bound: true},
		{name: "unbound holder", active: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := evidenceWorld(t, ObjectPlate)
			if !test.active {
				world.service.attempt = campaign.Attempt{}
			}
			if !test.bound {
				world.service.roles = nil
			}
			world.limbs.objects = []LimbObject{{ID: "ordinary", Socket: SocketLeftArm, Generation: 1, Position: Vector{X: 110, Y: Tolerance}}}

			objectTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
			for range 179 {
				objectTick(t, world, PlayerCommand{})
			}

			view := world.LimbView(t.Context())
			if view.Attached != AllLimbs || view.Generation != 2 || len(view.Objects) != 0 || view.Invalid != "" {
				t.Fatalf("ordinary regeneration blocked: %+v", view)
			}
		})
	}
}
