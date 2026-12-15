// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func evidenceView(t *testing.T, service *Service) FrameViewData {
	t.Helper()
	view, err := service.view(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return view.Data(t.Context())
}

func TestUnsavedEvidencePublicationSurvivesSaveFailureAndRetry(t *testing.T) {
	service, store := depositSessionProof(t)
	before := service.world.LimbView(t.Context())
	holders := service.world.Objects(t.Context())
	view := evidenceView(t, service)
	visible, err := service.levels.text.Render(t.Context(), string(view.Player.RejectionID), nil)
	if err != nil {
		t.Fatal(err)
	}

	view = choose(t, service, CertifyRequest, "")

	if view.Player.RejectionCode != "regen_evidence_unsaved" || view.Player.RejectionID != "TXT-REASON-REGEN-EVIDENCE" || visible != "Save the proof before regenerating." || service.pending.evidenceProposal == "" || view.Save != SavePending {
		t.Fatalf("pending save lost proof or visible refusal: %+v %q", view.Player, visible)
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	view = frame(t, service, FrameInput{})
	if view.State != StateError || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved {
		t.Fatal("failed save released proof")
	}
	choose(t, service, "retry_save", "")
	resolution := store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: request.ExpectedRevision + 1, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: service.committed})
	view = frame(t, service, FrameInput{})
	if view.State != StateError || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved {
		t.Fatal("different acknowledged snapshot released proof")
	}
	if got := service.world.LimbView(t.Context()); got.Generation != before.Generation || got.Attached != before.Attached || !reflect.DeepEqual(got.Objects, before.Objects) || !reflect.DeepEqual(holders, service.world.Objects(t.Context())) {
		t.Fatal("save attempts changed limbs, holder weight or latch")
	}
	choose(t, service, "retry_save", "")
	view = acknowledgeLevelSave(t, service, store)
	if view.Player.RejectionCode == simulation.RegenEvidenceUnsaved || view.Player.RejectionID == "TXT-REASON-REGEN-EVIDENCE" || service.world.ServiceView(t.Context()).Status != simulation.ServiceCertified {
		t.Fatal("exact acknowledgment did not release refusal")
	}
	choose(t, service, "resume", "")
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}})
	for range 179 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	regenerated := service.world.LimbView(t.Context())
	if regenerated.Attached != simulation.AllLimbs || regenerated.Generation != before.Generation+1 || len(regenerated.Objects) != 0 {
		t.Fatal("acknowledged proof blocked regrowth")
	}
}
