// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// TestCampaignCrashRestart replays storage cuts from an actual complete route,
// not manufactured preceding levels. The two cuts distinguish interruption
// before installation from installation whose acknowledgment never arrived.
func TestCampaignCrashRestart(t *testing.T) {
	route := newCampaignRoute(t)

	playCampaign(t, route)

	verifyCampaignCrashCuts(t, route)
}

func verifyCampaignCrashCuts(t *testing.T, route *Harness) {
	t.Helper()

	requests := slices.Clone(route.store.requests)
	var preceding campaign.Snapshot
	seen := make(map[uint64]bool)
	levels := make(map[content.LocationID]bool)
	var certifications, victories, exits int

	for _, request := range requests {
		if request.Kind != session.CommitProgress || seen[request.Operation.Sequence] {
			continue
		}
		seen[request.Operation.Sequence] = true
		checkRoute(t, request.Operation.Sequence == uint64(len(seen)) && request.ExpectedRevision == uint64(len(seen)), "route skipped a save boundary or changed its predecessor revision")
		before, installed := preceding, request.Proposal
		data := installed.Data(t.Context())
		previous := before.Data(t.Context())
		level := data.Level
		if level == "" {
			level = content.LevelLanternQuay
		}
		levels[level] = true
		certifications += len(data.Receipts) - len(previous.Receipts)
		victories += len(data.Defeated) - len(previous.Defeated)
		exits += len(data.Checkpoints) - len(previous.Checkpoints)
		for _, cut := range []struct {
			name     string
			snapshot campaign.Snapshot
			revision uint64
		}{
			{name: "before installation", snapshot: before, revision: request.ExpectedRevision},
			{name: "installed without acknowledgment", snapshot: installed, revision: request.ExpectedRevision + 1},
		} {
			t.Run(fmt.Sprintf("%s/%d/%s", level, request.Operation.Sequence, cut.name), func(t *testing.T) {
				store := restoredCampaignStore(t, route, cut.snapshot, cut.revision)
				restarted := NewHarness(t.Context(), t, route.filesystem, store)

				restarted.Action(t.Context(), "continue", "")
				view := restarted.Reply(t.Context(), SaveExactly)

				want := cut.snapshot.Data(t.Context())
				checkRoute(t, reflect.DeepEqual(store.Snapshot().Data(t.Context()), want), "restart rewrote a durable snapshot")
				checkRoute(t, len(view.Progress.Receipts) == len(want.Receipts) && reflect.DeepEqual(view.Progress.Observations, want.Observations) && reflect.DeepEqual(view.Progress.Checkpoints, want.Checkpoints) && view.Progress.Active == want.Active, "restart lost or duplicated committed receipts, evidence, checkpoints or an active attempt")
				checkRoute(t, store.Requests() == 1 && store.Last().Kind == session.LoadActive, "restoration silently submitted a progress write")
				if want.Completed {
					checkRoute(t, view.State == session.StateEnd && view.Progress.SealedEnding == "ending-dispute-registered", "installed ending did not restore sealed")
					verifyCampaignSealed(t, restarted)
					return
				}
				checkRoute(t, view.State == session.StatePause && !slices.Contains(view.StateKeys, content.StateFollowing) && !slices.Contains(view.StateKeys, content.StateProtected), "restart restored transient following or evidence protection")
				restarted.Action(t.Context(), "resume", "")
				checkRoute(t, restarted.view.State == session.StateActive || restarted.view.State == session.StateScene, "uncommitted action did not restore a playable retry boundary")
				if want.Active != "" {
					restarted.ReadScenes(t.Context())
					checkRoute(t, restarted.view.Progress.Active == want.Active && restarted.view.ServiceStatus != "evidence_ready", "restart installed unfinished physical proof")
				}
			})
		}
		if len(data.Receipts) > len(previous.Receipts) {
			id := data.Receipts[len(data.Receipts)-1].Certification.Deed
			t.Run("retry interrupted "+string(id), func(t *testing.T) {
				store := restoredCampaignStore(t, route, before, request.ExpectedRevision)
				restarted := NewHarness(t.Context(), t, route.filesystem, store)
				restarted.Start(t.Context())

				retryCampaignCertification(t, restarted, id)

				checkRoute(t, len(restarted.view.Progress.Receipts) == len(previous.Receipts)+1 && restarted.view.Progress.Active == "", "interrupted certification was not physically retryable without duplication")
				checkRoute(t, restarted.view.Progress.Receipts[len(previous.Receipts)].Deed == id, "retry certified a different ticket")
			})
		}
		preceding = installed
	}

	checkRoute(t, len(levels) == 10 && certifications == 8 && victories == 2 && exits == 9, "crash cuts did not cover every level, receipt, encounter and exit")
	checkRoute(t, reflect.DeepEqual(preceding.Data(t.Context()), route.store.Snapshot().Data(t.Context())), "crash replay omitted the final installed proposal")
}

func restoredCampaignStore(t *testing.T, route *Harness, snapshot campaign.Snapshot, revision uint64) *MemoryStore {
	t.Helper()
	ctx := t.Context()
	// Round-trip only acknowledged domain state. No live world, inspection,
	// following state, limb protection or pending request crosses this boundary.
	encoded, err := json.Marshal(snapshot.Data(ctx))
	if err != nil {
		t.Fatal(err)
	}
	var decoded campaign.State
	if err = json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	definitions, _, err := content.LoadCompleteCampaign(ctx, route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(ctx, definitions)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := owner.Restore(ctx, decoded)
	if err != nil {
		t.Fatal(err)
	}
	store := NewMemoryStore(ctx)
	store.snapshot, store.revision, store.digest = restored, revision, snapshotDigest(ctx, restored)
	return store
}

// retryCampaignCertification performs fresh physical work after restoration at
// the task's safe anchor. None of the pre-crash world or evidence is reused.
func retryCampaignCertification(t *testing.T, route *Harness, id content.DeedID) {
	t.Helper()
	ctx := t.Context()
	route.ReadScenes(ctx)
	switch id {
	case content.TaskFreightQuay:
		// The restored work anchor is inside the work-order region.
		route.Step(ctx, motion(0))
		route.ReadScenes(ctx)
		untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
		route.Walk(ctx, 620)
	case content.TaskDepositStairs:
		stairsSeat(t, route, 310, session.Point{X: 1})
		stairsCrossGap(t, route, 500)
		route.Walk(ctx, 550)
		route.Settle(ctx)
		route.Press(ctx, settings.Interact)
		route.Wait(ctx, 35)
		stairsRelease(t, route, settings.Interact)
		checkRoute(t, route.view.ServiceStatus == "evidence_ready", "restored Deposit could not establish continuity")
		route.Walk(ctx, 760)
	case content.TaskWitnessLoft:
		loftTrial(t, route, 90, "evidence_ready")
		route.Walk(ctx, 600)
	case content.TaskPassagePier:
		pierWeightPlate(t, route)
		pierGuide(t, route)
	case content.TaskPassageGate:
		gateEscort(t, route)
		gateReturnToTerminal(t, route)
	case content.TaskFreightPumps:
		route.Walk(ctx, 360)
		annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
		route.Walk(ctx, 360)
	case content.TaskWitnessVault:
		measured := vaultTrial(t, route, 90)
		checkRoute(t, measured >= 108 && measured <= 132 && route.view.ServiceStatus == "evidence_ready", "restored equipment clock was not retryable")
		route.Wait(ctx, 60)
		route.Walk(ctx, 520)
	case content.TaskClosingSeal:
		checkRoute(t, route.view.World.Encounter == "seal-counter" && route.view.Progress.Active == id, "closing attempt did not restore at the intact public counter")
		route.Walk(ctx, 240)
		vaultHoldObject(t, route)
		campaignSave(t, route)
		route.ReadScenes(ctx)
		checkRoute(t, route.view.State == session.StateEnd && route.view.Progress.Receipts[7].Text == closingSealReceipt, "interrupted closing could not reach its sealed ending")
		verifyCampaignSealed(t, route)
		return
	default:
		t.Fatalf("unsupported interrupted certification %s", id)
	}
	// A terminal's practical instructions can recur after a crash. Finish
	// reading them before choosing certification in the resulting pause menu.
	vaultHoldObject(t, route)
	route.ReadScenes(ctx)
	checkRoute(t, route.view.State == session.StatePause, "restored terminal did not offer certification")
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
}
