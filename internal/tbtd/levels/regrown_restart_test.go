// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ session.ProgressStore = (*socketSaveBoundary)(nil)

// socketSaveBoundary drives the production file-backed revision system
// synchronously. Only delivery of its completed acknowledgment is controlled.
// The test owns the profile lock and closes the root before reopening it.
type socketSaveBoundary struct {
	revisions *persistence.Revisions
	result    session.ProgressResultData
	hold      bool
}

func (store *socketSaveBoundary) Submit(ctx context.Context, request session.ProgressRequest) error {
	input := request.Data()
	result := session.ProgressResultData{ID: input.ID, Campaign: routeCampaignID, Operation: input.Operation, Status: session.StorageSucceeded, RevisionKnown: true}
	switch input.Kind {
	case session.LoadActive:
		inspection, err := store.revisions.Inspect(ctx)
		if err != nil {
			return err
		}
		var newest persistence.Revision
		for _, slot := range inspection.Slots {
			if slot.Err != nil {
				return slot.Err
			}
			if slot.Revision.Number >= newest.Number {
				newest = slot.Revision
			}
		}
		result.Revision, result.PayloadDigest, result.Snapshot = newest.Number, newest.PayloadDigest, newest.Snapshot
	case session.CommitProgress:
		saved, err := store.revisions.Commit(ctx, input.ExpectedRevision, input.ExpectedDigest, input.Operation, input.Proposal)
		if err != nil {
			return err
		}
		result.Status, result.Code = saved.Status, saved.Code
		result.Revision, result.PayloadDigest, result.Snapshot = saved.Revision.Number, saved.PayloadDigest, saved.Revision.Snapshot
	default:
		return session.InvalidAction
	}
	store.result = result
	return nil
}

func (store *socketSaveBoundary) Poll(ctx context.Context, id session.RequestID) (session.ProgressResult, error) {
	if store.hold {
		return session.NewProgressResult(ctx, session.ProgressResultData{ID: id, Status: session.StoragePending}), nil
	}
	return session.NewProgressResult(ctx, store.result), nil
}

func TestRegrownSocketTintSurvivesFileSaveAndRestart(t *testing.T) {
	for _, test := range []struct {
		name        string
		actions     []settings.Action
		want        [4]bool
		acknowledge bool
	}{
		{name: "left arm", actions: []settings.Action{settings.SelectLeftArm}, want: [4]bool{true, false, false, false}, acknowledge: true},
		{name: "right arm", actions: []settings.Action{settings.SelectRightArm}, want: [4]bool{false, true, false, false}, acknowledge: true},
		{name: "left leg", actions: []settings.Action{settings.SelectLeftLeg}, want: [4]bool{false, false, true, false}, acknowledge: true},
		{name: "right leg", actions: []settings.Action{settings.SelectRightLeg}, want: [4]bool{false, false, false, true}, acknowledge: true},
		{name: "opposite sockets", actions: []settings.Action{settings.SelectLeftArm, settings.SelectRightLeg}, want: [4]bool{true, false, false, true}, acknowledge: true},
		{name: "installed before acknowledgment", actions: []settings.Action{settings.SelectRightArm, settings.SelectLeftLeg}, want: [4]bool{false, true, true, false}, acknowledge: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, owner, manifest, initial := stairsWorld(t, false)
			initial, err := owner.Checkpoint(t.Context(), initial, "stairs-test")
			if err != nil {
				t.Fatal(err)
			}
			text, err := content.LoadEnglish(t.Context(), os.DirFS("../../.."))
			if err != nil {
				t.Fatal(err)
			}
			compatibility := persistence.Compatibility{ProductVersion: "socket-restoration-test", ContentVersion: content.ProductContentVersion, ManifestDigest: strings.Repeat("a", 64)}
			codec, err := persistence.NewLevelCodec(t.Context(), owner, manifest, compatibility, nil)
			if err != nil {
				t.Fatal(err)
			}
			path := t.TempDir()
			revisions, closeProfile := openSocketRevisions(t, path, codec)
			initialized, err := revisions.Initialize(t.Context(), persistence.Revision{CampaignID: string(routeCampaignID), Compatibility: compatibility, Snapshot: initial, Metadata: persistence.Metadata{LastWriteUTC: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), BuildDescription: "socket restoration fixture"}})
			if err != nil {
				t.Fatal(err)
			}
			// Zero tint omits the optional field, exercising the legacy payload
			// through the real codec before the first tinted session commit.
			if initialized.Revision.Snapshot.Data(t.Context()).Regrown != 0 {
				t.Fatal("legacy initial snapshot has tint")
			}
			legacyBytes, err := os.ReadFile(filepath.Join(path, "campaigns", string(routeCampaignID), "progress.a.json"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(legacyBytes), `"regrown"`) {
				t.Fatal("zero-mask file changed the legacy wire representation")
			}
			store := &socketSaveBoundary{revisions: revisions}
			service, err := session.NewWithLevels(t.Context(), owner, manifest, store, text)
			if err != nil {
				t.Fatal(err)
			}
			socketFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: "continue"}}})
			legacy := socketFrame(t, service, session.FrameInput{})
			if legacy.Player.RegrownLimbs != [4]bool{} || legacy.Player.Limbs != [4]bool{true, true, true, true} {
				t.Fatal("legacy file did not restore the four-attached untinted body")
			}
			socketFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: "resume"}}})
			for range 10 {
				socketFrame(t, service, session.FrameInput{Elapsed: routeTickInterval})
			}
			for _, action := range test.actions {
				socketFrame(t, service, session.FrameInput{Elapsed: routeTickInterval, Edges: []session.ActionEdge{{Action: action, Kind: session.Pressed}, {Action: settings.RemoveLimb, Kind: session.Released}, {Action: settings.RemoveLimb, Kind: session.Pressed}}})
				for range 41 {
					socketFrame(t, service, session.FrameInput{Elapsed: routeTickInterval})
				}
			}
			socketFrame(t, service, session.FrameInput{Elapsed: routeTickInterval, Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}, {Action: settings.Regenerate, Kind: session.Pressed}}})
			for range 179 {
				socketFrame(t, service, session.FrameInput{Elapsed: routeTickInterval})
			}
			grown := socketFrame(t, service, session.FrameInput{Elapsed: routeTickInterval, Edges: []session.ActionEdge{{Action: settings.Regenerate, Kind: session.Released}}})
			if grown.Player.RegrownLimbs != test.want {
				t.Fatalf("physical route did not regrow selected sockets: %+v", grown.Player)
			}
			store.hold = true

			pending := socketFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SaveCheckpoint, Target: "stairs-test"}}})

			if pending.Save != session.SavePending || pending.Progress.Revision != 0 || store.result.Revision != 1 {
				t.Fatal("file installation published before its exact acknowledgment")
			}
			if test.acknowledge {
				store.hold = false
				saved := socketFrame(t, service, session.FrameInput{})
				if saved.Save != session.SaveConfirmed || saved.Progress.Revision != 1 {
					t.Fatal("real file acknowledgment did not publish the checkpoint")
				}
			}
			closeProfile()
			reopened, _ := openSocketRevisions(t, path, codec)
			restartStore := &socketSaveBoundary{revisions: reopened}
			restarted, err := session.NewWithLevels(t.Context(), owner, manifest, restartStore, text)
			if err != nil {
				t.Fatal(err)
			}

			socketFrame(t, restarted, session.FrameInput{Selections: []session.MenuSelection{{Action: "continue"}}})
			restored := socketFrame(t, restarted, session.FrameInput{})

			if restored.Player.RegrownLimbs != test.want || restored.Player.Limbs != [4]bool{true, true, true, true} || restored.Progress.Revision != 1 || len(restored.Progress.Receipts) != 1 || len(restored.Progress.Checkpoints) != 1 {
				t.Fatal("disk restart lost socket tint or duplicated committed progress")
			}
		})
	}
}

func openSocketRevisions(t *testing.T, path string, codec *persistence.Codec) (*persistence.Revisions, func()) {
	t.Helper()
	root, err := platform.OpenRoot(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	closeRoot := sync.OnceValue(root.Close)
	t.Cleanup(func() {
		if err := closeRoot(); err != nil {
			t.Error(err)
		}
	})
	lock, err := root.LockProfile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	closeLock := sync.OnceValue(lock.Close)
	t.Cleanup(func() {
		if err := closeLock(); err != nil {
			t.Error(err)
		}
	})
	revisions, err := persistence.NewRevisions(t.Context(), root, codec, string(routeCampaignID))
	if err != nil {
		t.Fatal(err)
	}
	return revisions, func() {
		t.Helper()
		if err := errors.Join(closeLock(), closeRoot()); err != nil {
			t.Fatal(err)
		}
	}
}

func socketFrame(t *testing.T, service *session.Service, input session.FrameInput) session.FrameViewData {
	t.Helper()
	command, err := session.NewFrameCommand(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.HandleFrame(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}
	return view.Data(t.Context())
}
