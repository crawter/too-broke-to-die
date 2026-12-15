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

func TestSutureAnnexTreatmentRecordsAndCheckpoint(t *testing.T) {
	ctx := t.Context()
	route := annexRouteFixture(t, content.LevelSutureAnnex)
	route.Start(ctx)
	before := route.store.Snapshot().Data(ctx)
	opening := route.ReadScenes(ctx)
	checkRoute(t, len(opening) == 4 && opening[0].Perceiver == "CHR-SOL" && opening[1].Text == "I can send someone down. Has he been out in this weather?" && opening[1].Speaker == "CHR-THESSALY" && opening[2].Text == "Since yesterday. I want to see my fitting record.", "clinic treatment and fitting request changed")
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.Kind == "enemy" }), "clinic contains a fight")
	annexRemove(t, route, settings.SelectLeftArm)
	checkRoute(t, route.view.Player.Health == 92 && !route.view.Player.Limbs[0], "clinic did not retain removal cost")
	route.Walk(ctx, 112)
	checkRoute(t, route.view.Player.Health == 100, "optional clinic pickup did not heal Sol")
	annexRegenerate(t, route)
	playAnnexBlock(t, route)
	units := annexEvidence(t, route, []content.EvidenceID{content.Evidence10, content.Evidence11})

	checkRoute(t, len(units) == 11, "records inspection lost a document, exchange or refusal")
	checkRoute(t, units[0].Text == "FITTING CHART — SOL VARGA. Treatment date: 17 October 1924, the night of the Pier Nine fire. Trial batch: PN-04. Four fitted grafts failing; final dose administered. This chart records treatment, not an explanation of Sol's regeneration.", "fitting chart lost the treatment date, batch or disclosure limit")
	checkRoute(t, units[1].Text == "TRIAL REGISTER — PIER NINE PROGRAMME. Batch PN-04. Patient names continued in the transfer annex. The ward roll supplied the names; this register contains no signed consent.", "register lost the programme, annex reference or consent distinction")
	want := []session.TextView{
		{Text: "You used this on me?", Speaker: "CHR-SOL"},
		{Text: "You'd lost all four limbs. The grafts were failing. We had one dose left.", Speaker: "CHR-THESSALY"},
		{Text: "Who had the others?", Speaker: "CHR-SOL"},
		{Text: "The names will be in the transfer annex.", Speaker: "CHR-THESSALY"},
		{Text: "Did they agree to it?", Speaker: "CHR-SOL"},
		{Text: "They were on the ward roll. I can't give you a better answer than that.", Speaker: "CHR-THESSALY"},
		{Text: "Let me examine a new limb.", Speaker: "CHR-THESSALY"},
		{Text: "No.", Speaker: "CHR-SOL"},
	}
	checkRoute(t, slices.EqualFunc(units[2:10], want, sameSpokenText), "records dialogue differs from the screenplay")
	checkRoute(t, len(route.view.Progress.Receipts) == len(before.Receipts) && route.view.Progress.Active == "", "clinic invented a service ticket")
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationSutureAnnex))
	route.ReadScenes(ctx)
	checkRoute(t, route.store.Requests() == requests, "rereading clinic evidence wrote progress")
	// The reached alcove anchor survives a crash, but inspection is not durable
	// until its own acknowledgment or the atomic level exit acknowledgment.
	route.Action(ctx, session.SaveCheckpoint, "annex-records-safe")
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	exit := route.store.Last()
	proposed := exit.Proposal.Data(ctx)
	checkRoute(t, proposed.Level == content.LevelDrownedPumps && proposed.Anchor == "pumps-start" && len(proposed.Checkpoints) == len(before.Checkpoints)+1 && len(proposed.Observations) == len(before.Observations)+1 && len(proposed.Receipts) == len(before.Receipts), "ticket-free exit did not propose destination, evidence and checkpoint atomically")
	checkRoute(t, route.view.Progress.Level == content.LevelSutureAnnex && len(route.view.Progress.Observations) == len(before.Observations), "pending exit published evidence or destination")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 100 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick, "pending checkpoint advanced gameplay")
	route.Reply(ctx, FailSave)
	interrupted := route.Restart(ctx)
	checkRoute(t, interrupted.view.World.Encounter == "annex-records" && interrupted.view.State == session.StateScene, "failed exit did not recover at the saved alcove with retryable evidence")
	annexEvidence(t, interrupted, []content.EvidenceID{content.Evidence10, content.Evidence11})
	checkRoute(t, len(interrupted.view.Progress.Checkpoints) == len(before.Checkpoints), "interrupted exit installed a checkpoint")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(exit, route.store.Last()), "retry changed the immutable annex exit")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && route.view.Progress.Level == content.LevelSutureAnnex, "mismatched exit acknowledgment was published")
	route.Retry(ctx)
	view := route.Reply(ctx, SaveExactly)
	checkRoute(t, view.Progress.Level == content.LevelDrownedPumps && len(view.Progress.Receipts) == len(before.Receipts) && len(view.Progress.Checkpoints) == len(before.Checkpoints)+1, "exact clinic exit did not publish its ticket-free checkpoint")
	last := view.Progress.Observations[len(view.Progress.Observations)-1]
	checkRoute(t, last.ID == content.ObservationSutureAnnex && slices.Equal(last.Evidence, []content.EvidenceID{content.Evidence10, content.Evidence11}), "clinic evidence was lost at acknowledgment")
	restarted := route.Restart(ctx)
	checkRoute(t, restarted.view.Progress.Level == content.LevelDrownedPumps && len(restarted.view.Progress.Checkpoints) == len(before.Checkpoints)+1 && len(restarted.view.Progress.Receipts) == len(before.Receipts), "restart lost or duplicated the clinic checkpoint")
}

func TestSutureAnnexPlateAlternativesAndReducedLimbs(t *testing.T) {
	for _, test := range []struct {
		name  string
		graft bool
	}{
		{name: "spare weight after leg recovery", graft: false},
		{name: "settled graft and latched retrieval", graft: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			route := annexRouteFixture(t, content.LevelSutureAnnex)
			route.Start(ctx)
			route.ReadScenes(ctx)
			before := route.store.Snapshot().Data(ctx)

			if test.graft {
				route.Walk(ctx, 160)
				annexJumpTo(t, route, 300)
				route.Walk(ctx, 360)
				annexRemove(t, route, settings.SelectLeftArm)
				// Removing the other arm sets down the carried graft. With
				// neither arm fitted, both remain as settled plate weights.
				annexRemove(t, route, settings.SelectRightArm)
				route.Wait(ctx, 120)
				route.Walk(ctx, 460)
				latchAnnexRecords(t, route)
				// Non-service proof is not RF-12 evidence: there is no active
				// attempt. The latched route must survive ordinary regrowth.
				annexRegenerate(t, route)
				enterAnnexRecords(t, route)
			} else {
				annexRemove(t, route, settings.SelectLeftLeg)
				annexRemove(t, route, settings.SelectRightLeg)
				checkRoute(t, !route.view.Player.Limbs[2] && !route.view.Player.Limbs[3], "reduced-leg setup failed")
				annexRegenerate(t, route)
				playAnnexBlock(t, route)
			}
			annexEvidence(t, route, []content.EvidenceID{content.Evidence10, content.Evidence11})

			checkRoute(t, route.view.World.Encounter == "annex-records" && route.view.Progress.Active == "" && len(route.view.Progress.Receipts) == len(before.Receipts), "plate alternative did not reach records without a ticket")
		})
	}
}

func TestSutureAnnexRecordedInspectionReplay(t *testing.T) {
	ctx := t.Context()
	route := annexRouteFixture(t, content.LevelSutureAnnex)
	route.Start(ctx)
	route.ReadScenes(ctx)
	playAnnexBlock(t, route)
	annexEvidence(t, route, []content.EvidenceID{content.Evidence10, content.Evidence11})
	route.Action(ctx, session.RecordObservation, string(content.ObservationSutureAnnex))
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)
	route.Action(ctx, session.SaveCheckpoint, "annex-records-safe")
	route.Reply(ctx, SaveExactly)

	replayed := route.Restart(ctx)

	checkRoute(t, replayed.view.State == session.StateActive && replayed.view.Scene.ID == "", "committed clinic inspection replayed automatically")
	requests := replayed.store.Requests()
	replayed.Action(ctx, session.RereadObservation, string(content.ObservationSutureAnnex))
	checkRoute(t, replayed.view.Scene.CanSkip && replayed.view.Scene.Replay, "recorded clinic documents cannot be reread or skipped")
	replayed.Action(ctx, session.SkipLevelScene, "")
	replayed.Action(ctx, session.RecordObservation, string(content.ObservationSutureAnnex))
	checkRoute(t, replayed.store.Requests() == requests, "clinic replay duplicated durable progress")
}

func TestSutureAnnexObservationAcknowledgmentAndInterruption(t *testing.T) {
	ctx := t.Context()
	route := annexRouteFixture(t, content.LevelSutureAnnex)
	route.Start(ctx)
	route.ReadScenes(ctx)
	playAnnexBlock(t, route)
	annexEvidence(t, route, []content.EvidenceID{content.Evidence10, content.Evidence11})
	route.Action(ctx, session.SaveCheckpoint, "annex-records-safe")
	route.Reply(ctx, SaveExactly)
	annexResume(t, route)
	before := route.store.Snapshot().Data(ctx)

	route.Action(ctx, session.RecordObservation, string(content.ObservationSutureAnnex))

	checkRoute(t, route.view.Save == session.SavePending && len(route.view.Progress.Observations) == len(before.Observations), "pending chart save published its observation")
	proposal := route.store.Last()
	interrupted := route.Restart(ctx)
	checkRoute(t, len(interrupted.view.Progress.Observations) == len(before.Observations) && interrupted.view.World.Encounter == "annex-records", "interrupted observation changed durable records or the reached checkpoint")
	annexEvidence(t, interrupted, []content.EvidenceID{content.Evidence10, content.Evidence11})
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && len(route.view.Progress.Observations) == len(before.Observations), "mismatched chart acknowledgment published evidence")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(proposal, route.store.Last()), "chart retry changed the exact proposed snapshot")
	route.Reply(ctx, SaveExactly)
	checkRoute(t, len(route.view.Progress.Observations) == len(before.Observations)+1 && len(route.view.Progress.Receipts) == len(before.Receipts), "chart acknowledgment did not publish exactly one ticket-free observation")
	restarted := route.Restart(ctx)
	checkRoute(t, restarted.view.State == session.StateActive && len(restarted.view.Progress.Observations) == len(before.Observations)+1, "acknowledged chart inspection was lost or automatically replayed")
}

func playAnnexBlock(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 300)
	checkRoute(t, route.Entity(ctx, "annex-weight").X > 300, "spare weight was not pushed onto the plate")
	annexJumpTo(t, route, 460)
	latchAnnexRecords(t, route)
	enterAnnexRecords(t, route)
}

func latchAnnexRecords(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	checkRoute(t, route.view.State == session.StateActive, "records latch created a service menu")
}

func enterAnnexRecords(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 740)
	route.Action(ctx, session.EnterLevelSection, "annex-records")
	checkRoute(t, route.view.World.Encounter == "annex-records", "weighted clinic gate did not open the alcove route")
}
