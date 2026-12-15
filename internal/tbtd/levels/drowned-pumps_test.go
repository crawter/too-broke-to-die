// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestDrownedPumpsFreightNoticeAndSafeExit(t *testing.T) {
	ctx := t.Context()
	route := annexRouteFixture(t, content.LevelDrownedPumps)
	route.Start(ctx)
	before := route.store.Snapshot().Data(ctx)
	opening := route.ReadScenes(ctx)
	checkRoute(t, len(opening) == 3 && opening[1].Text == "After the second bell. First one's for the pump." && opening[1].Speaker == "CHR-OPERATOR", "operator warning differs from the screenplay")
	checkPumpsNoncombatants(t, route)
	route.Walk(ctx, 360)
	route.Hold(ctx)
	route.Action(ctx, "accept_request", string(content.TaskFreightPumps))
	checkRoute(t, route.view.Progress.Active == "", "Freight acceptance published before saving")
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
	checkRoute(t, route.Entity(ctx, "pumps-valve-weight").X >= 670 && len(route.view.Progress.Receipts) == len(before.Receipts), "valve weight did not privately reach its marked place")
	checkRoute(t, routeMarker(ctx, t, route.view, "pumps-work-gate").Key == content.StateWaiting, "unsaved Freight opened flood access")
	route.Walk(ctx, 360)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	certification := route.store.Last()
	checkRoute(t, route.view.Save == session.SavePending && len(route.view.Progress.Receipts) == len(before.Receipts), "Freight certification did not wait for acknowledgment")
	route.Reply(ctx, FailSave)
	interrupted := route.Restart(ctx)
	checkRoute(t, interrupted.view.Progress.Active == content.TaskFreightPumps && len(interrupted.view.Progress.Receipts) == len(before.Receipts), "interrupted Freight created a receipt")
	interrupted.ReadScenes(ctx)
	checkRoute(t, interrupted.Entity(ctx, "pumps-valve-weight").X == 420, "unfinished valve work was persisted")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(certification, route.store.Last()), "Freight retry changed the exact proposal")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && len(route.view.Progress.Receipts) == len(before.Receipts), "mismatched Freight snapshot was accepted")
	route.Retry(ctx)
	view := route.Reply(ctx, SaveExactly)

	checkRoute(t, len(view.Progress.Receipts) == len(before.Receipts)+1 && view.Progress.Active == "", "exact Freight save did not publish one receipt")
	receipt := view.Progress.Receipts[len(view.Progress.Receipts)-1]
	checkRoute(t, receipt.Deed == content.TaskFreightPumps && receipt.Text == "FREIGHT DELIVERED. Pump valve weight seated. Fee approved. Filing witness: Sol Varga.", "pump receipt changed")
	checkRoute(t, routeMarker(ctx, t, view, "pumps-work-gate").Key == content.StateSaved, "saved Freight did not release flood access")
	annexResume(t, route)
	route.ReadScenes(ctx)
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	checkRoute(t, len(route.view.Progress.Receipts) == len(before.Receipts)+1 && route.view.Progress.Active == "", "receipt restart duplicated or reactivated Freight")
	// The restored load is at its origin; only the saved receipt opens access.
	route.Walk(ctx, 340)
	annexJumpTo(t, route, 500)
	route.Walk(ctx, 970)
	crossPumpsWindow(t, route, 1260)
	route.Action(ctx, session.EnterLevelSection, "pumps-notice")
	units := annexEvidence(t, route, []content.EvidenceID{content.Evidence12, content.Evidence13})
	checkRoute(t, len(units) == 8 && slices.EqualFunc(units[3:], []session.TextView{
		{Text: "See the north yard? Four families are still using it. They fence it when the sale goes through.", Speaker: "CHR-WREN"},
		{Text: "On the old clearance?", Speaker: "CHR-SOL"},
		{Text: "Same number. Ilka was on that roll. My niece keeps asking me for the certificate.", Speaker: "CHR-WREN"},
		{Text: "I'll need the original.", Speaker: "CHR-SOL"},
		{Text: "The cooperative has an accession number. Don't lose it.", Speaker: "CHR-WREN"},
	}, sameSpokenText), "notice dialogue changed order, wording or speaker")
	checkRoute(t, units[1].Text == "SALE NOTICE — NORTH YARD. Transfer offered under the existing Pier Nine empty-site clearance. The new sale relies on Sol's old clearance; it has not been replaced by a new inspection.", "sale notice lost its reliance on the old clearance")
	checkRoute(t, units[2].Text == "DUPLICATE CLINIC ROLL — PIER NINE. Ilka is named on the roll. Wren identifies her as her niece's mother. Cooperative accession: PN-ANNEX. The roll does not establish the cause of the fire or of Sol's regeneration.", "duplicate roll lost Ilka, the accession or its disclosure limit")
	checkPumpsNoncombatants(t, route)
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationDrownedPumps))
	route.ReadScenes(ctx)
	checkRoute(t, route.store.Requests() == requests, "rereading the notice saved progress")
	route.Action(ctx, session.SaveCheckpoint, "pumps-notice-safe")
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)
	verifyPumpsRecordedReplay(t, route)
	route.Walk(ctx, 560)
	route.Action(ctx, session.EnterLevelSection, "pumps-crossing")
	route.ReadScenes(ctx)
	route.Walk(ctx, 220)
	annexRemove(t, route, settings.SelectLeftLeg)
	annexRemove(t, route, settings.SelectRightLeg)
	checkRoute(t, !route.view.Player.Limbs[2] && !route.view.Player.Limbs[3], "reduced-limb crossing setup failed")
	// Regrowth cannot erase narrative evidence already inspected in the dry room.
	annexRegenerate(t, route)
	crossPumpsWindow(t, route, 650)
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	exitRequest := route.store.Last()
	exit := exitRequest.Proposal.Data(ctx)
	checkRoute(t, exit.Level == content.LevelCountingHouseHall && exit.Anchor == "hall-start" && len(exit.Receipts) == len(before.Receipts)+1 && len(exit.Observations) == len(before.Observations)+1 && len(exit.Checkpoints) == len(before.Checkpoints)+1, "pumps exit did not save next level and required evidence together")
	checkRoute(t, route.view.Progress.Level == content.LevelDrownedPumps && len(route.view.Progress.Observations) == len(before.Observations), "pumps exit published before acknowledgment")
	interruptedExit := route.Restart(ctx)
	checkRoute(t, interruptedExit.view.Progress.Level == content.LevelDrownedPumps && interruptedExit.view.World.Encounter == "pumps-notice" && len(interruptedExit.view.Progress.Receipts) == len(before.Receipts)+1 && len(interruptedExit.view.Progress.Observations) == len(before.Observations), "interrupted exit lost the receipt or installed unacknowledged evidence")
	annexEvidence(t, interruptedExit, []content.EvidenceID{content.Evidence12, content.Evidence13})
	route.Reply(ctx, FailSave)
	checkRoute(t, route.view.Progress.Level == content.LevelDrownedPumps && len(route.view.Progress.Checkpoints) == len(before.Checkpoints), "failed exit installed its checkpoint")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(exitRequest, route.store.Last()), "pumps exit retry changed the exact snapshot")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && route.view.Progress.Level == content.LevelDrownedPumps, "mismatched pumps exit acknowledgment published the destination")
	route.Retry(ctx)
	view = route.Reply(ctx, SaveExactly)
	checkRoute(t, view.Progress.Level == content.LevelCountingHouseHall && len(view.Progress.Receipts) == len(before.Receipts)+1, "final safe crossing did not commit")
	last := view.Progress.Observations[len(view.Progress.Observations)-1]
	checkRoute(t, last.ID == content.ObservationDrownedPumps && slices.Equal(last.Evidence, []content.EvidenceID{content.Evidence12, content.Evidence13}), "pumps evidence did not survive recovery and exit")
	restarted := route.Restart(ctx)
	checkRoute(t, restarted.view.Progress.Level == content.LevelCountingHouseHall && len(restarted.view.Progress.Checkpoints) == len(before.Checkpoints)+1 && len(restarted.view.Progress.Receipts) == len(before.Receipts)+1, "restart lost or duplicated the pumps checkpoint or receipt")
}

func TestDrownedPumpsReducedLimbFreightReset(t *testing.T) {
	ctx := t.Context()
	route := annexRouteFixture(t, content.LevelDrownedPumps)
	route.Start(ctx)
	route.ReadScenes(ctx)
	before := route.store.Snapshot().Data(ctx)
	annexRemove(t, route, settings.SelectLeftLeg)
	annexRemove(t, route, settings.SelectRightLeg)
	annexRegenerate(t, route)
	route.Walk(ctx, 360)
	route.Hold(ctx)
	route.Action(ctx, "accept_request", string(content.TaskFreightPumps))
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)
	route.Walk(ctx, 480)
	route.Walk(ctx, 80)
	attempt := route.view.Progress.Active
	route.Action(ctx, session.RecoveryReset, "pumps-start")
	checkRoute(t, route.view.Save == session.SavePending, "safe Freight reset did not await storage")
	route.Reply(ctx, FailSave)
	checkRoute(t, route.view.Progress.Active == attempt && len(route.view.Progress.Receipts) == len(before.Receipts), "failed reset discarded the attempt or invented a receipt")
	route.Retry(ctx)
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)

	checkRoute(t, route.Entity(ctx, "pumps-valve-weight").X == 420 && route.view.Progress.Active == content.TaskFreightPumps && len(route.view.Progress.Observations) == len(before.Observations), "acknowledged reset lost existing evidence or failed to restore the load")
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
	checkRoute(t, len(route.view.Progress.Receipts) == len(before.Receipts), "retryable physical work certified itself")
}

func verifyPumpsRecordedReplay(t *testing.T, original *Harness) {
	t.Helper()
	ctx := t.Context()
	// A separate storage boundary keeps this observation-only branch from
	// changing the main route's atomic evidence-and-exit proposal.
	route := original.Restart(ctx)
	annexEvidence(t, route, []content.EvidenceID{content.Evidence12, content.Evidence13})
	route.Action(ctx, session.RecordObservation, string(content.ObservationDrownedPumps))
	route.Reply(ctx, SaveExactly)
	replayed := route.Restart(ctx)
	checkRoute(t, replayed.view.State == session.StateActive && replayed.view.Scene.ID == "", "saved pump documents replayed automatically")
	requests := replayed.store.Requests()
	replayed.Action(ctx, session.RereadObservation, string(content.ObservationDrownedPumps))
	checkRoute(t, replayed.view.Scene.CanSkip && replayed.view.Scene.Replay, "saved notice and roll cannot be reread or skipped")
	replayed.Action(ctx, session.SkipLevelScene, "")
	replayed.Action(ctx, session.RecordObservation, string(content.ObservationDrownedPumps))
	checkRoute(t, replayed.store.Requests() == requests, "pump evidence replay duplicated a write")
}

func crossPumpsWindow(t *testing.T, route *Harness, destination float64) {
	t.Helper()
	ctx := t.Context()
	id := "hazard-" + string(route.view.World.Encounter) + "-00"
	health := route.view.Player.Health
	// Wait through an entire visible warning/active cycle before moving. This
	// uses semantic hazard state, not a hard-coded tick offset or audio cue.
	annexUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, id).Key == content.StateTelegraph
	})
	annexUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, id).Key == content.StateActive
	})
	annexUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, id).Key == content.StateWaiting
	})
	route.Walk(ctx, destination)
	checkRoute(t, route.view.Player.Health == health && route.view.State == session.StateActive, "marked safe flood crossing hurt or stopped Sol")
}

func checkPumpsNoncombatants(t *testing.T, route *Harness) {
	t.Helper()
	for _, entity := range route.view.Entities {
		checkRoute(t, entity.Kind != "enemy", "Drowned Pumps contains an unplanned fight")
	}
	for _, marker := range route.view.World.Markers {
		if marker.Kind == "actor" {
			checkRoute(t, marker.Key != content.StateFollowing, "pump noncombatant enabled following outside Passage")
		}
	}
}
