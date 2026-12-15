// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestTallyLoftRoute(t *testing.T) {
	route, _, _ := loftRoute(t)
	ctx := t.Context()

	loftRefillAndGuard(t, route)
	loftRecoverArm(t, route)
	loftAccept(t, route)
	loftTrial(t, route, 0, simulation.ServiceFailed)
	route.Walk(ctx, 540)
	route.Action(ctx, session.RecoveryReset, "loft-work-safe")
	checkRoute(t, route.view.Save == session.SavePending, "reset did not propose a save")
	route.Reply(ctx, SaveExactly)
	loftResume(t, route)
	loftTrial(t, route, 90, simulation.ServiceEvidenceReady)
	// Regeneration with equipment proof is safe: this family has no receiver
	// or plate evidence binding. The already measured proof must survive it.
	route.Walk(ctx, 540)
	loftRemove(t, route, settings.SelectLeftLeg, 2)
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	checkRoute(t, route.view.ServiceStatus == string(simulation.ServiceEvidenceReady) && route.view.Player.Limbs == [4]bool{true, true, true, true}, "recovery lost the timed proof")
	route.Walk(ctx, 600)
	route.Hold(ctx)

	route.Action(ctx, session.CertifyRequest, "")
	checkRoute(t, route.view.Save == session.SavePending && len(route.view.Progress.Receipts) == 2, "equipment fee published before acknowledgment")

	proposal := route.store.Last()
	certified := proposal.Proposal.Data(ctx).Receipts[2].Certification
	checkRoute(t, certified.MeasuredTicks >= 108 && certified.MeasuredTicks <= 132 && certified.Attempt == 2, "retry did not record a measured interval within the authored tolerance")
	checkRoute(t, slices.Equal(certified.EvidenceObjects, []content.ObjectID{"loft-recorder", "loft-target"}), "equipment proof included unrelated people or historic claims")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick, "pending equipment proof advanced simulation")
	route.Reply(ctx, FailSave)
	checkRoute(t, len(route.view.Progress.Receipts) == 2, "failed equipment write published the fee")
	restarted := route.Restart(ctx)
	checkRoute(t, restarted.view.Progress.Active == content.TaskWitnessLoft && len(restarted.view.Progress.Receipts) == 2, "uncommitted trial was not retryable after restart")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(proposal, route.store.Last()), "retry changed the exact equipment proposal")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.State == session.StateError && len(route.view.Progress.Receipts) == 2, "mismatched equipment acknowledgment published the fee")
	route.Retry(ctx)
	route.Reply(ctx, SaveExactly)
	loftResume(t, route)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 7, "saved equipment receipt did not play the fee scene")
	checkRoute(t, units[0].Text == "WITNESSED ACT CERTIFIED. Tally Loft equipment record. Stamped interval: 120 ticks. Tolerance: +/-12 ticks. Equipment trial passed within tolerance. Fee approved, paid by Wren's cooperative. Equipment certified only; no finding about the clinic or the fire.", "receipt card claims an undisplayed measurement or changes the equipment-only result")
	checkRoute(t, route.store.Snapshot().Data(ctx).Receipts[2].Certification.MeasuredTicks == certified.MeasuredTicks, "saved receipt lost the measured equipment interval")
	checkRoute(t, slices.EqualFunc(units[1:6], []session.TextView{
		{Text: "That's the fee. Check it.", Speaker: "CHR-WREN"},
		{Text: "You put that number on my receipt.", Speaker: "CHR-SOL"},
		{Text: "Yes. We needed someone who could file.", Speaker: "CHR-WREN"},
		{Text: "You could've asked.", Speaker: "CHR-SOL"},
		{Text: "Would you have come?", Speaker: "CHR-WREN"},
	}, sameSpokenText), "fee dialogue wording, speaker or order changed")
	checkRoute(t, units[6].ID == "CAP-TALLY-LOFT-FEE" && units[6].Perceiver == "CHR-SOL" && len(route.view.Progress.Receipts) == 3, "Sol did not take the acknowledged fee")
	loftResume(t, route)

	route.Walk(ctx, 1140)
	route.Action(ctx, session.EnterLevelSection, "loft-cellar")
	loftInspect(t, route)
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.CompleteDeparture, Target: "loft-ansel"}}})
	checkRoute(t, err != nil, "semantic departure bypassed the weighted latch")
	loftNoFollowing(t, route.view)
	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 470, "Ansel left before the latch hold")

	// Use the ordinary spare-block route. The cellar deck catches a reduced
	// jump and the recovery alcove remains accessible before this obstacle.
	loftUntil(t, route, motion(1), func(view session.FrameViewData) bool {
		return route.Entity(ctx, "loft-cellar-block").X >= 680
	})
	route.Step(ctx, motion(0))
	loftJumpTo(t, route, 820)
	route.Walk(ctx, 1100)
	_, err = route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.EnterLevelSection, Target: "loft-exit"}}})
	checkRoute(t, err != nil, "weighted but unlatched passage bypassed Ansel's departure")
	route.Walk(ctx, 820)
	loftLatchAndPause(t, route)
	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 240, "off-screen departure did not place Ansel at the safe pause")
	route.Action(ctx, session.SaveCheckpoint, "loft-out")
	route.Reply(ctx, SaveExactly)
	loftResume(t, route)
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 240, "saved safe pause did not restore Ansel's placement")
	route.Walk(ctx, 400)
	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 240, "Ansel pathfound or followed Sol away from his safe placement")
	loftNoFollowing(t, route.view)
	loftUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	exit := route.store.Last()
	state := exit.Proposal.Data(ctx)
	checkRoute(t, state.Level == content.LevelPierNine && state.Anchor == "pier-start" && slices.ContainsFunc(state.Checkpoints, func(record campaign.CheckpointRecord) bool { return record.ID == content.CheckpointTallyLoft }), "exit omitted the Pier Nine destination or canonical checkpoint")
	checkRoute(t, len(route.view.Progress.Checkpoints) == 2, "exit checkpoint published before acknowledgment")
	route.Reply(ctx, FailSave)
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(exit, route.store.Last()), "retry changed the cellar exit proposal")
	route.Reply(ctx, SaveExactly)
	checkRoute(t, route.view.Progress.Level == content.LevelPierNine && len(route.view.Progress.Receipts) == 3 && len(route.view.Progress.Observations) == 3, "saved exit duplicated or lost the ticket or ordered evidence")
}

func TestTallyLoftReducedBodyRecovery(t *testing.T) {
	for _, test := range []struct {
		name     string
		sockets  []settings.Action
		indexes  []int
		detached [4]bool
	}{
		{name: "no arms", sockets: []settings.Action{settings.SelectLeftArm, settings.SelectRightArm}, indexes: []int{0, 1}, detached: [4]bool{false, false, true, true}},
		{name: "no legs", sockets: []settings.Action{settings.SelectLeftLeg, settings.SelectRightLeg}, indexes: []int{2, 3}, detached: [4]bool{true, true, false, false}},
	} {
		t.Run(test.name, func(t *testing.T) {
			route, _, _ := loftRoute(t)
			ctx := t.Context()
			loftCrossWork(t, route)
			for i, socket := range test.sockets {
				loftRemove(t, route, socket, test.indexes[i])
			}
			checkRoute(t, route.view.Player.Limbs == test.detached, "reduced-body setup did not remove the intended sockets")
			before := route.store.snapshot.Data(ctx)

			route.Press(ctx, settings.Regenerate)
			route.Wait(ctx, 179)

			checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true}, "work alcove could not restore required throw and jump capabilities")
			checkRoute(t, reflect.DeepEqual(before, route.store.snapshot.Data(ctx)), "reduced-body recovery changed acknowledged progress")
		})
	}
}

func TestTallyLoftLateTrialCanReset(t *testing.T) {
	route, _, _ := loftRoute(t)
	ctx := t.Context()
	loftCrossWork(t, route)
	loftAccept(t, route)
	route.Walk(ctx, 760)
	loftHoldObject(t, route)

	route.Wait(ctx, 133)

	checkRoute(t, route.view.ServiceStatus == string(simulation.ServiceFailed), "expired interval did not fail the attempt")
	checkRoute(t, len(route.view.Progress.Receipts) == 2, "expired interval became a receipt")
	route.Walk(ctx, 540)
	route.Action(ctx, session.RecoveryReset, "loft-work-safe")
	route.Reply(ctx, SaveExactly)
	loftResume(t, route)
	loftTrial(t, route, 90, simulation.ServiceEvidenceReady)
}

func TestTallyLoftSettledLegDepartureAndRecordedReplay(t *testing.T) {
	route, owner, set := loftRoute(t)
	ctx := t.Context()
	document := loftDocument(t, set)
	snapshot := loftCertifySetup(t, owner, route.store.snapshot, document.Tasks[0])
	observation := document.Observations[0]
	snapshot, err := owner.Observe(ctx, snapshot, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = owner.Checkpoint(ctx, snapshot, "loft-cellar-safe")
	if err != nil {
		t.Fatal(err)
	}
	store := NewMemoryStore(ctx)
	store.snapshot, store.digest = snapshot, snapshotDigest(ctx, snapshot)
	route = NewHarness(ctx, t, route.filesystem, store)
	route.Start(ctx)
	units := route.ReadScenes(ctx)
	checkRoute(t, !slices.ContainsFunc(units, func(unit session.TextView) bool { return unit.Evidence != "" }), "recorded evidence was not skipped on replay")

	route.Action(ctx, session.RereadObservation, string(content.ObservationTallyLoft))
	checkRoute(t, route.view.Scene.CanSkip && route.view.Scene.Replay, "recorded evidence could not be reread or skipped")
	route.Action(ctx, session.SkipLevelScene, "")
	// Clear the spare block without consuming it as proof; the leg route is
	// independently usable from the right side of the plate.
	loftJumpTo(t, route, 800)
	loftRemove(t, route, settings.SelectLeftLeg, 2)
	loftThrow(t, route, -1)
	route.Wait(ctx, 80)
	var leg session.EntityView
	for _, entity := range route.view.Entities {
		if entity.Kind == "limb" && entity.Variant == "LIM-LL" {
			leg = entity
		}
	}
	checkRoute(t, leg.ID != "" && leg.X >= 630 && leg.X <= 730 && leg.Y <= 8, "thrown leg did not settle on the cellar plate")
	route.Walk(ctx, 820)

	loftLatchAndPause(t, route)

	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 240 && !route.view.Player.Limbs[2], "reduced-leg departure did not reach the safe pause")
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(route.view.Progress.Receipts) == 3 && len(route.view.Progress.Observations) == 3, "safe regeneration lost saved equipment or paper evidence")
	loftNoFollowing(t, route.view)
}

func TestTallyLoftAuthoredContract(t *testing.T) {
	ctx := t.Context()
	set, err := content.LoadLevels(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	document := loftDocument(t, set)

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		t.Fatal(err)
	}

	checkRoute(t, document.Level.LoadGroup == "level-tally-loft" && len(document.Level.Sections) == 3 && len(document.Tasks) == 1, "loft is not a three-section single-ticket level")
	task := document.Tasks[0]
	checkRoute(t, task.ID == content.TaskWitnessLoft && task.Family == content.FamilyWitnessedAct && task.Following == nil && task.Timed != nil, "loft is not a timed equipment act without following")
	checkRoute(t, task.Timed.StampedTicks == 120 && task.Timed.ToleranceTicks == 12, "authored interval or tolerance changed")
	checkRoute(t, slices.Equal(document.Observations[0].Evidence, []content.EvidenceID{content.Evidence05, content.Evidence06}), "loft evidence differs from canonical order")
	resolver := omittedQuayText{source: text, omitted: "TXT-TALLY-LOFT-K06"}
	err = set.Validate(content.Incremental, resolver)
	checkRoute(t, errors.Is(err, content.ErrMissingReference), "missing ledger text did not fail validation")
	for _, test := range []struct {
		name  string
		latch content.ObjectID
		state content.PlacementState
	}{
		{name: "unknown latch", latch: "loft-unregistered-latch", state: content.PlacementDeparting},
		{name: "non latch role", latch: "loft-cellar-plate", state: content.PlacementDeparting},
		{name: "waiting actor", latch: "loft-cellar-latch", state: content.PlacementWaiting},
	} {
		t.Run(test.name, func(t *testing.T) {
			isolated := document
			isolated.Level.Sections = slices.Clone(document.Level.Sections)
			isolated.Level.Sections[1].Placements = slices.Clone(document.Level.Sections[1].Placements)
			isolated.Level.Sections[1].Placements[0].DepartureLatch = test.latch
			isolated.Level.Sections[1].Placements[0].State = test.state
			partial := content.LevelSet{ContentVersion: content.ProductContentVersion, Levels: []content.LevelDocument{isolated}}

			err := partial.Validate(content.Incremental, text)

			checkRoute(t, err != nil, "invalid departure binding passed validation")
		})
	}
}

func loftRefillAndGuard(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	loftThrow(t, route, 1)
	route.Wait(ctx, 48)
	checkRoute(t, route.view.Player.Feces == 4, "throw did not consume one tally weight")
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 179)
	checkRoute(t, route.view.Player.Feces == 5, "tally chest did not refill all five weights")
	route.Walk(ctx, 180)
	route.Settle(ctx)
	loftThrow(t, route, -1)
	loftUntil(t, route, motion(0), func(view session.FrameViewData) bool { return loftHasMarker(view, "loft-guard:distraction", "actor") })
	route.Walk(ctx, 80)
	loftUntil(t, route, motion(0), func(view session.FrameViewData) bool { return loftHasMarker(view, "loft-guard:distraction", "immune") })
	marker := routeMarker(ctx, t, route.view, "loft-guard:distraction")
	checkRoute(t, marker.Key == content.StateProtected && route.view.Player.Feces == 4, "distraction lost its typed immunity marker or consumed extra weights")
	loftUntil(t, route, motion(0), func(view session.FrameViewData) bool { return !loftHasMarker(view, "loft-guard:distraction", "immune") })
	loftCrossWork(t, route)
}

func loftCrossWork(t *testing.T, route *Harness) {
	t.Helper()
	loftJumpTo(t, route, 540)
}

func loftRecoverArm(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	loftRemove(t, route, settings.SelectLeftArm, 0)
	requests := route.store.Requests()

	route.Action(ctx, session.RecoverLimbs, "loft-work-safe")
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)

	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && route.store.Requests() == requests, "safe recovery fabricated progress or left the equipment throw unavailable")
}

func loftAccept(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 600)
	route.Hold(ctx)
	route.Action(ctx, "accept_request", string(content.TaskWitnessLoft))
	checkRoute(t, route.view.Progress.Active == "" && route.view.Save == session.SavePending, "Witnessed Act acceptance published early")
	route.Reply(ctx, SaveExactly)
	loftResume(t, route)
	checkRoute(t, route.view.Progress.Active == content.TaskWitnessLoft, "equipment attempt did not activate after exact acknowledgment")
}

func loftTrial(t *testing.T, route *Harness, idle int, want simulation.ServiceStatus) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 760)
	loftHoldObject(t, route)
	route.Wait(ctx, idle)
	loftThrow(t, route, 1)
	loftUntil(t, route, motion(0), func(view session.FrameViewData) bool { return view.ServiceStatus == string(want) })
	checkRoute(t, len(route.view.Progress.Receipts) == 2, "uncertified trial awarded a receipt")
}

func loftInspect(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	checkRoute(t, route.view.State == session.StateScene && !route.view.Scene.CanSkip, "new slip was not a mandatory safe inspection")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 20 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick && route.view.Scene.Paused, "paper inspection advanced hazard timing")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})
	checkRoute(t, errors.Is(err, session.InvalidAction), "unrecorded evidence could be skipped")
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 8 && slices.EqualFunc(units[:3], []session.TextView{
		{Text: "I copied the roll. The transfer was under this number. I kept the slip.", Speaker: "CHR-ANSEL"},
		{Text: "I want it off my account.", Speaker: "CHR-SOL"},
		{Text: "Then you want the old gate. The release time was stamped on the wall.", Speaker: "CHR-ANSEL"},
	}, sameSpokenText), "Ansel's testimony or the cellar door sequence changed")
	checkRoute(t, units[3].Evidence == content.Evidence05 && units[4].Evidence == content.Evidence06 && units[3].Text != "" && units[4].Text != "", "K5 and K6 were not readable in order")
	checkRoute(t, units[4].Text == "TALLY LEDGER. Working expenses occupy one part of Wren's book. A separate page lists the clinic dead:\nMara Bell\nOren Vale\nNessa Reed\nPartial list. Count: 61.\nThe list and count are testimony, not proof of what caused the deaths. No ignition finding is given.", "ledger omitted its partial list or count, or presented an unknown cause as fact")
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationTallyLoft))
	route.ReadScenes(ctx)
	checkRoute(t, route.store.Requests() == requests, "rereading wrote progress")
	route.Action(ctx, session.RecordObservation, string(content.ObservationTallyLoft))
	checkRoute(t, len(route.view.Progress.Observations) == 2, "inspection published before acknowledgment")
	route.Reply(ctx, SaveExactly)
	loftResume(t, route)
	loftNoFollowing(t, route.view)
}

func loftLatchAndPause(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	requests := route.store.Requests()
	loftHoldObject(t, route)
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.ID == "loft-offscreen-departure", "weighted latch did not present the off-screen departure")
	route.ReadScenes(ctx)
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "loft-ansel" }), "Ansel stayed in the cellar after departing")
	checkRoute(t, route.store.Requests() == requests && route.view.Progress.Active == "", "authored departure invented an escort ticket or durable service event")
	loftNoFollowing(t, route.view)
	route.Walk(ctx, 1100)
	route.Action(ctx, session.EnterLevelSection, "loft-exit")
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 2 && units[1].Text == "I'll take you to the pier. Wait here a moment." && units[1].Speaker == "CHR-SOL", "Sol did not agree to take Ansel to the pier")
	loftNoFollowing(t, route.view)
}

func loftRemove(t *testing.T, route *Harness, selectSocket settings.Action, index int) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, selectSocket)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	checkRoute(t, !route.view.Player.Limbs[index], "grounded removal did not finish")
}

func loftHoldObject(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)
}

func loftThrow(t *testing.T, route *Harness, direction float64) {
	t.Helper()
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: direction})
	input.Edges = []session.ActionEdge{{Action: settings.Throw, Kind: session.Released}, {Action: settings.Throw, Kind: session.Pressed}}
	route.Step(t.Context(), input)
}

func loftJumpTo(t *testing.T, route *Harness, x float64) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	loftUntil(t, route, motion(1), func(view session.FrameViewData) bool { return route.Entity(ctx, "player").X >= x })
	route.Step(ctx, motion(0))
	route.Settle(ctx)
	route.Walk(ctx, x)
}

func loftUntil(t *testing.T, route *Harness, input session.FrameInput, done func(session.FrameViewData) bool) {
	t.Helper()
	for range routeWaitLimit {
		if done(route.view) {
			return
		}
		route.Step(t.Context(), input)
		loftNoFollowing(t, route.view)
	}
	t.Fatalf("loft route did not reach its condition: %+v", route.view.Player)
}

func loftResume(t *testing.T, route *Harness) {
	t.Helper()
	if route.view.State == session.StatePause {
		route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{
			{Action: settings.Melee, Kind: session.Released},
			{Action: settings.Throw, Kind: session.Released},
			{Action: settings.RemoveLimb, Kind: session.Released},
			{Action: settings.MenuConfirm, Kind: session.Released},
		}})
		route.Action(t.Context(), "resume", "")
	}
}

func loftNoFollowing(t *testing.T, view session.FrameViewData) {
	t.Helper()
	checkRoute(t, view.Progress.Active != content.TaskPassagePier && view.Progress.Active != content.TaskPassageGate && !slices.Contains(view.StateKeys, content.StateFollowing), "loft activated Passage following")
	checkRoute(t, !slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool { return marker.Key == content.StateFollowing }), "authored placement published a following marker")
}

func loftHasMarker(view session.FrameViewData, id, kind string) bool {
	return slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool { return marker.ID == id && marker.Kind == kind })
}

func loftDocument(t *testing.T, set *content.LevelSet) content.LevelDocument {
	t.Helper()
	for _, document := range set.Levels {
		if document.Level.ID == content.LevelTallyLoft {
			return document
		}
	}
	t.Fatal("Tally Loft was not directory-discovered")
	return content.LevelDocument{}
}

// loftRoute isolates Tally Loft from parallel authors. The two predecessor
// fixtures establish only the durable entry precondition; authored loft data and every
// shared English interface key are read from the working tree.
func loftRoute(t *testing.T) (*Harness, *campaign.Campaign, *content.LevelSet) {
	t.Helper()
	ctx := t.Context()
	source := os.DirFS("../../..")
	files := fstest.MapFS{}
	copyFile := func(filesystem fs.FS, name string) {
		t.Helper()
		data, err := fs.ReadFile(filesystem, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	names, err := fs.Glob(source, "content/catalogue/en/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		copyFile(source, name)
	}
	for _, name := range []string{"content/data/levels/tally-loft.json", "content/catalogue/en/levels/tally-loft.json"} {
		copyFile(source, name)
	}
	text, err := content.LoadEnglish(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	fixtureData, err := fs.ReadFile(contenttest.FS(), "content/catalogue/en/shared.json")
	if err != nil {
		t.Fatal(err)
	}
	var vocabulary struct {
		SchemaVersion int                 `json:"schema_version"`
		Entries       []content.TextEntry `json:"entries"`
	}
	if err = json.Unmarshal(fixtureData, &vocabulary); err != nil {
		t.Fatal(err)
	}
	vocabulary.Entries = slices.DeleteFunc(vocabulary.Entries, func(entry content.TextEntry) bool {
		_, exists := text.Entry(entry.ID)
		return exists
	})
	data, err := json.Marshal(vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	files["content/catalogue/en/route-support.json"] = &fstest.MapFile{Data: data}
	for _, name := range []string{"content/data/levels/lantern-quay.json", "content/data/levels/brass-stairs.json", "content/catalogue/en/levels/lantern-quay.json"} {
		copyFile(contenttest.FS(), name)
	}
	set, err := content.LoadLevels(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(ctx, set)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot campaign.Snapshot
	for _, document := range set.Levels {
		if document.Level.ID == content.LevelTallyLoft {
			break
		}
		for _, task := range document.Tasks {
			snapshot = loftCertifySetup(t, owner, snapshot, task)
		}
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
		}
		snapshot, err = owner.ExitLevel(ctx, snapshot, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	store := NewMemoryStore(ctx)
	store.snapshot, store.digest = snapshot, snapshotDigest(ctx, snapshot)
	route := NewHarness(ctx, t, files, store)
	route.Start(ctx)
	route.ReadScenes(ctx)
	return route, owner, set
}

func loftCertifySetup(t *testing.T, owner *campaign.Campaign, snapshot campaign.Snapshot, task content.TaskSpec) campaign.Snapshot {
	t.Helper()
	ctx := t.Context()
	active, err := owner.Accept(ctx, snapshot, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	attempt, ok := active.ActiveAttempt()
	if !ok {
		t.Fatal("setup ticket did not activate")
	}
	event := campaign.Certification{Deed: task.ID, Attempt: attempt.Number, Evidence: string(task.Evidence), Trigger: string(task.ReceiptText), HoldMilliseconds: 300}
	for _, binding := range task.Bindings {
		if binding.Role == content.RoleTerminal {
			event.Terminal = binding.Object
		} else {
			event.EvidenceObjects = append(event.EvidenceObjects, binding.Object)
		}
	}
	if task.Timed != nil {
		event.MeasuredTicks = task.Timed.StampedTicks
	}
	result, _, err := owner.Apply(ctx, active, event)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
