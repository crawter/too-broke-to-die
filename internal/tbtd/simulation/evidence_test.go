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

func readyDeposit(t *testing.T) *World {
	t.Helper()
	world, _ := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	levelPosition(t, world, 310, 0)
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.RemoveLimb)}})
	levelTicks(t, world, 41)
	levelTick(t, world, PlayerCommand{Aim: Vector{X: 1}, Edges: []PlayerEdge{press(settings.Throw)}})
	for ticks := 0; ticks < 80 && !world.service.paddle; ticks++ {
		levelTick(t, world, PlayerCommand{})
	}
	if !world.service.paddle {
		t.Fatal("graft did not seat")
	}
	levelHold(t, world, "stairs-switch")
	levelHold(t, world, "stairs-terminal")
	return world
}

func TestEvidenceRequiresExactCertificationAcknowledgment(t *testing.T) {
	ctx := t.Context()
	world := readyDeposit(t)
	attempt := world.service.attempt
	before := world.LimbView(ctx)
	proposal, err := world.PrepareLevelService(ctx, levelTransition(t, world))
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
		{attempt: attempt, proposal: "saved-proof"},
	} {
		if err = world.AckEvidenceSaved(ctx, mismatch.attempt, mismatch.proposal); err == nil {
			t.Fatal("unacknowledged proof released")
		}
	}
	failed := serviceAck(proposal)
	failed.Succeeded = false
	if err = world.AcknowledgeLevelService(ctx, failed); err == nil {
		t.Fatal("failed save accepted")
	}
	if err = world.AcknowledgeLevelService(ctx, serviceAck(proposal)); err != nil {
		t.Fatal(err)
	}
	if err = world.AckEvidenceSaved(ctx, campaign.Attempt{Deed: attempt.Deed, Number: attempt.Number + 1}, "saved-proof"); err == nil {
		t.Fatal("another attempt released saved proof")
	}
	if err = world.AckEvidenceSaved(ctx, attempt, "saved-proof"); err != nil {
		t.Fatal(err)
	}
	levelTick(t, world, PlayerCommand{Edges: []PlayerEdge{press(settings.Regenerate)}})
	levelTicks(t, world, 179)

	after := world.LimbView(ctx)
	if after.Invalid != "" || after.Generation != before.Generation+1 || after.Attached != AllLimbs || len(after.Objects) != 0 {
		t.Fatalf("saved proof blocked ordinary regeneration: %+v", after)
	}
}

func TestAttemptTransitionsDiscardEvidenceOnlyAfterCommit(t *testing.T) {
	for _, action := range []campaign.AttemptAction{campaign.AttemptReset, campaign.AttemptAbandon} {
		t.Run(string(action), func(t *testing.T) {
			world, committed := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
			levelProof(t, world, content.RolePaddle, true)
			levelTick(t, world, PlayerCommand{})
			levelHold(t, world, "stairs-terminal")
			before := world.LimbView(t.Context())
			if _, err := world.RequestLevelService(t.Context(), action, world.service.attempt.Deed); err != nil {
				t.Fatal(err)
			}
			proposal, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))
			if err != nil {
				t.Fatal(err)
			}
			restored, err := NewLevelWorld(t.Context(), world.level.owner, world.level.manifest, committed)
			if err != nil {
				t.Fatal(err)
			}

			err = world.AcknowledgeLevelService(t.Context(), serviceAck(proposal))
			if err != nil {
				t.Fatal(err)
			}

			view := world.LimbView(t.Context())
			if len(restored.limbs.evidence) != 0 || len(restored.LimbView(t.Context()).Objects) != 0 || restored.LimbView(t.Context()).Invalid != "" {
				t.Fatal("uncommitted protection survived restart")
			}
			if len(world.limbs.evidence) != 0 || view.Invalid != "" || len(view.Objects) != 1 || view.Objects[0].Position == before.Objects[0].Position || view.Generation != before.Generation {
				t.Fatalf("attempt transition retained proof or lost the limb: %+v", view)
			}
		})
	}
}

func TestFailedTrialCannotSaveLimbProof(t *testing.T) {
	world, _ := levelWorldFixture(t, content.LevelBrassStairs, true, nil)
	levelProof(t, world, content.RolePaddle, false)
	levelTick(t, world, PlayerCommand{})
	before := world.LimbView(t.Context())
	world.failService()

	_, err := world.PrepareLevelService(t.Context(), levelTransition(t, world))

	if err == nil || world.LimbView(t.Context()).Invalid != RegenEvidenceUnsaved || !reflect.DeepEqual(before.Objects, world.LimbView(t.Context()).Objects) {
		t.Fatal("failed trial published proof or changed its limb")
	}
	if err = world.MarkEvidenceProposed(t.Context(), world.service.attempt, "failure-snapshot"); err == nil {
		t.Fatal("failed trial accepted as proof proposal")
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
