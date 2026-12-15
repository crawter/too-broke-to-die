// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

// evidenceSession keeps the real service and storage boundaries, with a short
// authored equipment layout so the test exercises proof rather than traversal.
func evidenceSession(t *testing.T) (*Service, *recordingStore) {
	t.Helper()
	ctx := t.Context()
	service, store := sessionFixture(t)
	for i := range service.bays {
		bay := &service.bays[i]
		if bay.Template.ID != "BAY-UTL" {
			continue
		}
		bay.Template.Objects = slices.Clone(bay.Template.Objects)
		bay.Objects = slices.Clone(bay.Objects)
		bay.Vestibule = slices.Clone(bay.Vestibule)
		bay.Template.Terrain, bay.Template.Features, bay.Template.Jumps = nil, nil, nil
		bay.Safety.VestibuleProtect.Width = 32
		for j := range bay.Vestibule {
			bay.Vestibule[j].X = 16
		}
		for j := range bay.Template.Objects {
			point := &bay.Template.Objects[j]
			switch point.Role {
			case content.RolePaddle:
				point.X, point.Y = 200, 40
			case content.RoleSwitch:
				point.X, point.Y = 128, 0
			case content.RoleTerminal:
				point.X, point.Y = 400, 0
			}
		}
		for j := range bay.Objects {
			placed := &bay.Objects[j]
			for _, point := range bay.Template.Objects {
				if point.Role == placed.Object.Role {
					placed.X, placed.Y = point.X, point.Y
				}
			}
		}
	}
	progress, err := service.campaign.Start(ctx, campaign.Snapshot{})
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range service.manifest.Batches(ctx)[:2] {
		for _, id := range batch.Deeds {
			progress = certifyAuthored(t, service, progress, id)
		}
	}
	progress, err = service.campaign.Accept(ctx, progress, "D-HOS-UTL-01")
	if err != nil {
		t.Fatal(err)
	}
	progress, err = service.campaign.Checkpoint(ctx, progress, "ANC-HOS-03")
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, progress)
	simulationServiceTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}}, nil)
	for range 41 {
		simulationServiceTick(t, service, simulation.PlayerCommand{}, nil)
	}
	simulationServiceTick(t, service, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}}, nil)
	for range 80 {
		simulationServiceTick(t, service, simulation.PlayerCommand{}, nil)
	}
	simulationServiceTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}}, nil)
	if service.world.LimbView(ctx).Channel != "" {
		t.Fatal("regeneration started while receiver proof was held")
	}
	simulationServiceTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate}}}, nil)
	if !service.world.ServiceView(ctx).PaddleLatched || service.world.LimbView(ctx).Invalid != simulation.RegenEvidenceUnsaved {
		t.Fatalf("receiver did not hold proof: %+v %+v", service.world.ServiceView(ctx), service.world.LimbView(ctx))
	}
	return service, store
}

func equipmentHold(t *testing.T, service *Service) {
	t.Helper()
	simulationServiceTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Interact}, {Action: settings.Interact, Pressed: true}}}, nil)
	for range 35 {
		simulationServiceTick(t, service, simulation.PlayerCommand{}, nil)
	}
}

func evidenceView(t *testing.T, service *Service) FrameViewData {
	t.Helper()
	view, err := service.view(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return view.Data(t.Context())
}

func TestUnsavedEvidencePublicationSurvivesSaveFailureAndRetry(t *testing.T) {
	ctx := t.Context()
	service, store := evidenceSession(t)
	before := service.world.LimbView(ctx)
	equipmentHold(t, service)
	if service.world.ServiceView(ctx).Status != simulation.ServiceEvidenceReady {
		t.Fatalf("equipment evidence not ready: %+v", service.world.ServiceView(ctx))
	}
	text, err := content.LoadRussian(ctx, os.DirFS("../../.."), service.manifest)
	if err != nil {
		t.Fatal(err)
	}

	view := evidenceView(t, service)
	visible, err := text.Render(ctx, string(view.Player.RejectionID), nil)
	if err != nil {
		t.Fatal(err)
	}

	if view.Player.RejectionCode != "regen_evidence_unsaved" || view.Player.RejectionID != "TXT-REASON-REGEN-EVIDENCE" || visible != "Save the proof before regenerating." {
		t.Fatalf("missing visible refusal: %+v %q", view.Player, visible)
	}
	for range 115 {
		simulationServiceTick(t, service, simulation.PlayerCommand{Move: 1}, nil)
	}
	for range 30 {
		simulationServiceTick(t, service, simulation.PlayerCommand{}, nil)
	}
	equipmentHold(t, service)
	if service.world.ServiceView(ctx).Status != simulation.ServicePending {
		t.Fatalf("certification did not become pending: %+v %+v", service.world.ServiceView(ctx), service.world.InteractionView(ctx))
	}
	if err = service.collect(ctx, true); err != nil {
		t.Fatal(err)
	}
	request := store.last()
	if service.pending.evidenceProposal == "" {
		t.Fatal("session did not bind the submitted snapshot")
	}
	view = frame(t, service, FrameInput{})
	if view.Save != SavePending || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved {
		t.Fatalf("pending save released proof: %+v", view)
	}
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	view = frame(t, service, FrameInput{})
	if view.State != StateError || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved {
		t.Fatalf("failed save released proof: %+v", view)
	}
	if err = service.recoverCommit(ctx, RetrySave); err != nil {
		t.Fatal(err)
	}
	resolution := store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: service.committed})
	view = frame(t, service, FrameInput{})
	if view.State != StateError || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved {
		t.Fatalf("different acknowledged snapshot released proof: %+v", view)
	}
	if got := service.world.LimbView(ctx); got.Generation != before.Generation || got.Attached != before.Attached || !reflect.DeepEqual(got.Objects, before.Objects) {
		t.Fatalf("save attempts changed evidence: %+v", got)
	}
	if err = service.recoverCommit(ctx, RetrySave); err != nil {
		t.Fatal(err)
	}
	resolution = store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: request.Proposal})
	view = frame(t, service, FrameInput{})
	if view.State != StateActive || view.Player.RejectionCode == simulation.RegenEvidenceUnsaved || view.Player.RejectionID == "TXT-REASON-REGEN-EVIDENCE" || service.world.ServiceView(ctx).Status != simulation.ServiceCertified {
		t.Fatalf("exact acknowledgment did not release refusal: %+v", view)
	}
	simulationServiceTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}}, nil)
	for range 179 {
		simulationServiceTick(t, service, simulation.PlayerCommand{}, nil)
	}
	regenerated := service.world.LimbView(ctx)
	if regenerated.Attached != simulation.AllLimbs || regenerated.Generation != before.Generation+1 || len(regenerated.Objects) != 0 {
		t.Fatalf("acknowledged proof blocked regrowth: %+v", regenerated)
	}
}
