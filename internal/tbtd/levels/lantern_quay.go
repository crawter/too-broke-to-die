// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const quayReceipt = "FREIGHT DELIVERED. Fee approved. Loan deduction recorded. Witness: Varga. Cross-reference: Pier Nine clearance."

// RunLanternQuay exercises authored content through the public session API,
// including failed/mismatched writes, exact publication, inspection and restart.
// It is reusable against repository-layout packaged filesystems. It establishes
// no human approval of the first frame, body rig, scale, UI or final media.
func RunLanternQuay(ctx context.Context, t testing.TB, filesystem fs.FS) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	route := NewHarness(ctx, t, filesystem, NewMemoryStore(ctx))
	route.Start(ctx)
	playQuayDock(ctx, t, route)
	playQuayApproach(ctx, t, route)
	playQuayFreight(ctx, t, route)
	certification := route.store.Last()
	checkQuayPrivate(t, route.view, 0, 0, 0)
	checkQuayGate(ctx, t, route.view, content.StateWaiting)
	pendingTick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 3 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == pendingTick && slices.Contains(route.view.StateKeys, content.StatePending), "pending Freight advanced gameplay or lost its typed state")

	view := route.Reply(ctx, FailSave)
	checkRoute(t, view.State == session.StateError && view.Save == session.SaveError, "failed Freight save did not open recovery")
	checkQuayPrivate(t, view, 0, 0, 0)
	checkQuayGate(ctx, t, view, content.StateWaiting)
	interrupted := route.Restart(ctx)
	checkRoute(t, interrupted.view.Progress.Active == content.TaskFreightQuay && len(interrupted.view.Progress.Receipts) == 0, "interrupted certification became a receipt")
	checkRoute(t, interrupted.view.World.Encounter == "quay-freight", "active Freight did not restart at its safe work anchor")
	checkRoute(t, interrupted.Entity(ctx, "quay-crate").X == 760, "interrupted Freight restored partial crate work")

	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(certification, route.store.Last()), "retry changed the certification request")
	view = route.Reply(ctx, MismatchSave)
	checkRoute(t, view.Error == session.StorageConflict && view.State == session.StateError, "mismatched Freight snapshot was accepted")
	checkQuayPrivate(t, view, 0, 0, 0)
	checkQuayGate(ctx, t, view, content.StateWaiting)
	route.Retry(ctx)
	view = route.Reply(ctx, SaveExactly)
	checkQuayPrivate(t, view, 1, 0, 0)
	checkRoute(t, view.Save == session.SaveConfirmed && slices.Contains(view.StateKeys, content.StateSaved), "exact acknowledgment lost its saved state")
	checkRoute(t, view.Progress.Receipts[0].Text == quayReceipt && view.Progress.Receipts[0].Deed == content.TaskFreightQuay, "saved Freight receipt differs from the screenplay")
	checkQuayGate(ctx, t, view, content.StateSaved)
	route.Action(ctx, "resume", "")
	units := route.ReadScenes(ctx)
	checkRoute(t, slices.EqualFunc(units, []session.TextView{
		{Text: quayReceipt},
		{Text: "Is the loan deducted? What's that last line?", Speaker: "CHR-SOL"},
		{Text: "It came in this morning. Were you the witness?", Speaker: "CHR-CLERK"},
		{Text: "I used to work upstairs. Print me the number.", Speaker: "CHR-SOL"},
	}, sameSpokenText), "receipt card or dialogue changed order, wording or speaker")

	// A receipt-only restart leaves the inspection unread and the exit unsaved.
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	checkQuayPrivate(t, route.view, 1, 0, 0)
	crossQuayFreight(ctx, t, route)
	readQuayEvidence(ctx, t, route)
	route.Action(ctx, session.SaveCheckpoint, "quay-out")
	view = route.Reply(ctx, SaveExactly)
	checkRoute(t, view.Progress.Anchor == "quay-out" && len(view.Progress.Checkpoints) == 0, "local safe anchor masqueraded as the exit checkpoint")

	// Exit must carry both ordered evidence and the next level/checkpoint in one
	// snapshot. Neither a denied write nor a forged acknowledgment may publish it.
	walkQuayExit(ctx, t, route)
	exit := route.store.Last()
	proposal := exit.Proposal.Data(ctx)
	checkRoute(t, proposal.Level == content.LevelBrassStairs && proposal.Anchor == "stairs-start" && len(proposal.Observations) == 1 && len(proposal.Checkpoints) == 1, "exit did not propose destination, checkpoint and evidence together")
	checkQuayPrivate(t, route.view, 1, 0, 0)
	route.Reply(ctx, FailSave)
	checkQuayPrivate(t, route.view, 1, 0, 0)
	interrupted = route.Restart(ctx)
	checkRoute(t, interrupted.view.State == session.StateScene && interrupted.view.Scene.Observation == content.ObservationLanternQuay, "failed exit lost its retryable inspection")
	checkQuayPrivate(t, interrupted.view, 1, 0, 0)
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(exit, route.store.Last()), "exit retry changed the original proposal")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict, "mismatched exit did not fail closed")
	checkQuayPrivate(t, route.view, 1, 0, 0)
	route.Retry(ctx)
	view = route.Reply(ctx, SaveExactly)
	checkQuayPrivate(t, view, 1, 1, 1)
	checkRoute(t, view.Progress.Level == content.LevelBrassStairs && view.Progress.Checkpoints[0].ID == content.CheckpointLanternQuay, "normal exit did not publish the canonical checkpoint")
	checkRoute(t, slices.Equal(view.Progress.Observations[0].Evidence, []content.EvidenceID{content.Evidence01, content.Evidence02}), "committed evidence order changed")

	// The next authored level is deliberately optional in an incremental install.
	// Title inspection can still expose and validate the saved destination without
	// pretending the absent destination is playable or substituting another room.
	restarted := NewHarness(ctx, t, filesystem, route.store.Restart())
	restarted.Frame(ctx, session.FrameInput{})
	view = restarted.Reply(ctx, SaveExactly)
	checkQuayPrivate(t, view, 1, 1, 1)
	checkRoute(t, view.Progress.Level == content.LevelBrassStairs, "restart lost the exit destination")

	verifyQuayRecordedReplay(ctx, t, filesystem, interrupted)
}

func playQuayDock(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 4 && units[1].Text == "You need a hand?" && units[1].Speaker == "CHR-WORKER" && units[2].Text == "Hold the crate. Thanks." && units[2].Speaker == "CHR-SOL", "Dock opening dialogue changed")
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.Kind == "enemy" }), "safe Dock opening contains combat")
	strap := routeMarker(ctx, t, route.view, "quay-freight-strap:object")
	checkRoute(t, strap.Bounds.Width > strap.Bounds.Height && strap.Bounds.Height == 2, "freight strap is not a simple line")
	route.Settle(ctx)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	checkRoute(t, !route.view.Player.Limbs[0] && route.view.Player.Health == 92, "grounded arm removal did not finish")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	route.ReadScenes(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 47)
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true}, "matching arm replacement did not finish")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	route.ReadScenes(ctx)
	route.Walk(ctx, 320)
	route.Press(ctx, settings.Jump)
	checkRoute(t, route.view.Player.Velocity.Y > 0, "safe jump did not launch")
	untilQuay(ctx, t, route, motion(0), func(view session.FrameViewData) bool {
		return view.Player.Grounded && route.Entity(ctx, "player").Y == 108
	})
	input := motion(0)
	input.Values[2].Y = 1
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	checkRoute(t, route.view.Player.Velocity.Y < 0 && !route.view.Player.Grounded, "Down and Jump did not drop through the slats")
	// The support probe can report ground one pixel before contact; wait for
	// vertical motion to stop before checking the deck landing.
	route.Settle(ctx)
	checkRoute(t, route.Entity(ctx, "player").Y == 0 && route.view.Player.Health == 92, "safe deck failed to catch drop-through")
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "quay-freight")
	route.ReadScenes(ctx)
}

func playQuayApproach(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	untilQuay(ctx, t, route, motion(0), func(view session.FrameViewData) bool {
		return slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool {
			return marker.ID == "quay-guard:attack" && marker.Key == content.StateTelegraph
		})
	})
	health := route.view.Player.Health
	route.Wait(ctx, 45)
	route.Press(ctx, settings.Evade)
	checkRoute(t, route.view.Player.Action == "evade" && route.view.Player.Immune, "ordinary-strike evade did not begin")
	route.Wait(ctx, 21)
	checkRoute(t, route.view.Player.Health == health, "telegraphed strike hit through the timed evade")
	untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return view.State == session.StateScene })
	checkRoute(t, route.view.Scene.ID == "quay-work-order", "Freight approach did not reach the work order")
	route.ReadScenes(ctx)
	route.Walk(ctx, 620)
	checkQuayGate(ctx, t, route.view, content.StateWaiting)
}

func playQuayFreight(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	route.Hold(ctx)
	view := route.Action(ctx, "accept_request", string(content.TaskFreightQuay))
	checkRoute(t, view.Save == session.SavePending && view.Progress.Active == "", "Freight acceptance published before acknowledgment")
	view = route.Reply(ctx, SaveExactly)
	checkRoute(t, view.Progress.Active == content.TaskFreightQuay, "exact acceptance did not activate Freight")
	route.Action(ctx, "resume", "")
	untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
	checkRoute(t, route.Entity(ctx, "quay-crate").X >= 950 && len(route.view.Progress.Receipts) == 0, "sealed crate did not reach its marked zone privately")
	probeQuayToll(ctx, t, route)
	route.Walk(ctx, 620)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	checkRoute(t, route.view.Save == session.SavePending, "Freight did not wait for storage")
}

func probeQuayToll(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return route.Entity(ctx, "player").X >= 1060 })
	route.Settle(ctx)
	for range 90 {
		route.Step(ctx, motion(1))
	}
	checkRoute(t, route.Entity(ctx, "player").X <= 1086 && route.Entity(ctx, "player").X >= 1080, "unsaved toll bar did not physically block passage")
	input = motion(-1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	untilQuay(ctx, t, route, motion(-1), func(view session.FrameViewData) bool { return route.Entity(ctx, "player").X <= 850 })
	route.Settle(ctx)
}

func crossQuayFreight(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	// A receipt-only restart uses the committed anchor, not a remembered position.
	if route.view.World.Encounter == "quay-dock" {
		route.Walk(ctx, 700)
		route.Action(ctx, session.EnterLevelSection, "quay-freight")
		route.ReadScenes(ctx)
		playQuayApproach(ctx, t, route)
	} else {
		// The restored work anchor is inside the work-order region. Its
		// transient scene is triggered by the first gameplay tick.
		route.Step(ctx, motion(0))
		checkRoute(t, route.view.State == session.StateScene && route.view.Scene.ID == "quay-work-order", "restored Freight anchor did not present its work order")
		route.ReadScenes(ctx)
	}
	checkQuayGate(ctx, t, route.view, content.StateSaved)
	route.Walk(ctx, 690)
	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return route.Entity(ctx, "player").X >= 830 })
	route.Settle(ctx)
	route.Walk(ctx, 1180)
	route.Action(ctx, session.EnterLevelSection, "quay-exit")
}

func readQuayEvidence(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	checkRoute(t, route.view.State == session.StateScene && !route.view.Scene.CanSkip, "unsaved evidence was not opened for safe inspection")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick && route.view.Scene.Paused, "evidence inspection advanced hazard time")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})
	checkRoute(t, errors.Is(err, session.InvalidAction), "unrecorded evidence could be skipped")
	units := route.ReadScenes(ctx)
	var evidence []content.EvidenceID
	for _, unit := range units {
		if unit.Evidence != "" {
			evidence = append(evidence, unit.Evidence)
			checkRoute(t, unit.Text != "", "evidence needs sound instead of readable text")
		}
	}
	checkRoute(t, slices.Equal(evidence, []content.EvidenceID{content.Evidence01, content.Evidence02}), "clearance reference and named witness were not presented in order")
	checkRoute(t, len(units) == 5 && units[1].Text == "Cross-reference: Pier Nine clearance. The old clearance reference is printed on Sol's new Freight receipt." && units[2].Text == "Witness: Varga. The receipt names Sol as the witness; the clerk asks whether she was there.", "receipt evidence wording changed")
	checkRoute(t, units[4].Kind == content.UnitCaption && units[4].Perceiver == "CHR-SOL", "Sol did not pocket the paper without replying")
	rook := route.Entity(ctx, "quay-rook")
	checkRoute(t, rook.Y == 192 && !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.Kind == "enemy" }), "Rook is not a nonattacking upper-landing placement")
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationLanternQuay))
	route.ReadScenes(ctx)
	checkRoute(t, route.store.Requests() == requests, "rereading inspected paper wrote progress")
}

func walkQuayExit(ctx context.Context, t testing.TB, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	checkRoute(t, route.view.State == session.StateSaving, "normal exit did not propose a snapshot")
}

func verifyQuayRecordedReplay(ctx context.Context, t testing.TB, filesystem fs.FS, route *Harness) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	// Use the independently restarted, uncommitted-exit profile. Recording the
	// observation alone proves automatic replay skipping without leaving L1.
	route.ReadScenes(ctx)
	route.Action(ctx, session.RecordObservation, string(content.ObservationLanternQuay))
	route.Reply(ctx, SaveExactly)
	replayed := NewHarness(ctx, t, filesystem, route.store.Restart())
	view := replayed.Start(ctx)
	checkRoute(t, view.State == session.StateActive && view.Scene.ID == "", "recorded evidence replayed on section restoration")
	requests := replayed.store.Requests()
	replayed.Action(ctx, session.RereadObservation, string(content.ObservationLanternQuay))
	checkRoute(t, replayed.view.Scene.CanSkip && replayed.view.Scene.Replay, "recorded paper cannot be reread or skipped")
	units := replayed.ReadScenes(ctx)
	checkRoute(t, len(units) == 5 && units[1].Evidence == content.Evidence01 && units[2].Evidence == content.Evidence02, "recorded evidence disappeared on restart")
	replayed.Action(ctx, session.RereadObservation, string(content.ObservationLanternQuay))
	replayed.Action(ctx, session.SkipLevelScene, "")
	checkRoute(t, replayed.view.State == session.StateActive && replayed.store.Requests() == requests, "recorded replay skip mutated progress")
	view = replayed.Action(ctx, session.RecordObservation, string(content.ObservationLanternQuay))
	checkQuayPrivate(t, view, 1, 1, 0)
	checkRoute(t, replayed.store.Requests() == requests, "identical observation duplicated a save")
}

func untilQuay(ctx context.Context, t testing.TB, route *Harness, input session.FrameInput, reached func(session.FrameViewData) bool) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	for range routeWaitLimit {
		if reached(route.view) {
			return
		}
		route.Step(ctx, input)
	}
	t.Fatalf("route condition not reached: state=%s player=%+v", route.view.State, route.view.Player)
}

func checkRoute(t testing.TB, condition bool, message string) {
	t.Helper()
	if !condition {
		t.Fatal(message)
	}
}

func checkQuayPrivate(t testing.TB, view session.FrameViewData, receipts, observations, checkpoints int) {
	t.Helper()
	if len(view.Progress.Receipts) != receipts || len(view.Progress.Observations) != observations || len(view.Progress.Checkpoints) != checkpoints {
		t.Fatalf("unexpected published progress: %+v", view.Progress)
	}
}

func routeMarker(ctx context.Context, t testing.TB, view session.FrameViewData, id string) session.WorldMarker {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	for _, marker := range view.World.Markers {
		if marker.ID == id {
			return marker
		}
	}
	t.Fatalf("missing marker %q", id)
	return session.WorldMarker{}
}

func checkQuayGate(ctx context.Context, t testing.TB, view session.FrameViewData, key content.StateKey) {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	marker := routeMarker(ctx, t, view, "quay-toll")
	if marker.Key != key {
		t.Fatalf("toll bar state = %s, want %s", marker.Key, key)
	}
}

func sameSpokenText(got, want session.TextView) bool {
	return got.Text == want.Text && got.Speaker == want.Speaker
}
