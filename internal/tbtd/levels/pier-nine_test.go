// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestPierNineInspectionAndPassage(t *testing.T) {
	ctx := t.Context()
	route := NewHarness(ctx, t, pierFilesystem(t), NewMemoryStore(ctx))

	route.Start(ctx)
	pierInspect(t, route)
	pierAccept(t, route)
	pierWeightPlate(t, route)
	pierGuide(t, route)
	pierCertify(t, route)

	checkRoute(t, route.view.Progress.Active == "" && len(route.view.Progress.Receipts) == 1, "Passage did not publish exactly one receipt")
	checkRoute(t, route.view.Progress.Receipts[0].Text == "PASSAGE CERTIFIED. Ansel reached the dry refuge through the maintenance grille. Filing witness: Sol Varga. Historical gate remains shut.", "Passage receipt lost its route or witness")
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true}, "saved proof still blocked regrowth")
	pierCheckHistoricalGate(t, route)
	pierCheckReplay(t, route)
	pierExit(t, route)
}

func TestPierNineAuthoredContract(t *testing.T) {
	ctx := t.Context()
	filesystem := os.DirFS("../../..")
	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(set.Levels, func(document content.LevelDocument) bool { return document.Level.ID == content.LevelPierNine })
	if index < 0 {
		t.Fatal("Pier Nine is not directory-discovered")
	}
	pier := set.Levels[index]

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		t.Fatal(err)
	}

	checkRoute(t, pier.Level.Order == 4 && pier.Level.LoadGroup == "level-pier-nine" && len(pier.Level.Sections) == 2, "Pier Nine lost its campaign order or short sections")
	checkRoute(t, len(pier.Tasks) == 1 && pier.Tasks[0].ID == content.TaskPassagePier && pier.Tasks[0].Family == content.FamilyPassage, "Pier Nine is not the first Passage")
	following := pier.Tasks[0].Following
	checkRoute(t, following != nil && following.Actor == "pier-ansel" && following.Gate == "pier-grille-gate" && following.Latch == "pier-latch" && following.Refuge == "pier-refuge", "following is not explicitly bound to the Passage")
	for _, binding := range pier.Tasks[0].Bindings {
		checkRoute(t, binding.Object != "pier-boarded-gate", "Passage can open the historical gate")
	}
	for _, section := range pier.Level.Sections {
		checkRoute(t, len(section.Enemies) == 0, "safe inspection or escort acquired an unplanned fight")
		for _, placement := range section.Placements {
			checkRoute(t, placement.State == content.PlacementWaiting, "Ansel's meeting placement became general following")
		}
	}
	checkRoute(t, len(pier.Observations) == 1 && slices.Equal(pier.Observations[0].Evidence, []content.EvidenceID{content.Evidence07, content.Evidence08}), "subjective perception and plate evidence changed order")
}

func TestPierNineRegenerationCompletionKeepsLateEvidence(t *testing.T) {
	ctx := t.Context()
	route := NewHarness(ctx, t, pierFilesystem(t), NewMemoryStore(ctx))
	route.Start(ctx)
	pierInspect(t, route)
	pierAccept(t, route)
	route.Walk(ctx, 550)
	pierRemoveLeg(t, route)
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, Y: 1})
	input.Edges = []session.ActionEdge{{Action: settings.Throw, Kind: session.Pressed}}
	route.Step(ctx, input)
	route.Wait(ctx, 48)
	checkRoute(t, !pierHasMarker(route.view, "evidence", content.StateProtected), "upward throw settled before the completion-boundary scenario")

	route.Press(ctx, settings.Regenerate)
	checkRoute(t, route.view.Player.Channel == "regenerate", "regeneration did not start before evidence settled")
	pierUntil(t, route, func(view session.FrameViewData) bool { return pierHasMarker(view, "evidence", content.StateProtected) })
	before := pierLoose(route.view)
	attached := route.view.Player.Limbs
	pierUntil(t, route, func(view session.FrameViewData) bool { return view.Player.Channel == "" })

	pierCheckRefusal(t, route)
	checkRoute(t, attached == route.view.Player.Limbs && reflect.DeepEqual(before, pierLoose(route.view)), "completion destroyed the leg that settled during regeneration")
	checkRoute(t, route.view.Player.Health == 84 && len(route.view.Progress.Receipts) == 0, "completion invented healing or saved proof")
}

func TestPierNineAttemptChangesDiscardOnlyAcknowledgedProof(t *testing.T) {
	for _, test := range []struct {
		name   string
		action session.MenuAction
		active content.DeedID
	}{
		{name: "reset", action: "reset_request", active: content.TaskPassagePier},
		{name: "abandon", action: "abandon_request"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			route := NewHarness(ctx, t, pierFilesystem(t), NewMemoryStore(ctx))
			route.Start(ctx)
			pierInspect(t, route)
			pierAccept(t, route)
			pierWeightPlate(t, route)
			pierStartFollowing(t, route)
			route.Walk(ctx, 150)
			route.Hold(ctx)
			before := pierLoose(route.view)
			proposalCount := route.store.Requests()

			route.Action(ctx, test.action, string(content.TaskPassagePier))
			checkRoute(t, route.store.Requests() == proposalCount, "confirmation discarded evidence before a proposal")
			route.Action(ctx, "confirm", "")
			pierCheckRefusal(t, route)
			checkRoute(t, reflect.DeepEqual(before, pierLoose(route.view)), "pending attempt change discarded evidence")
			route.Reply(ctx, FailSave)
			pierCheckRefusal(t, route)
			checkRoute(t, reflect.DeepEqual(before, pierLoose(route.view)), "failed attempt change discarded evidence")
			route.Retry(ctx)
			route.Reply(ctx, SaveExactly)
			pierResume(t, route)
			route.Press(ctx, settings.Regenerate)
			route.Wait(ctx, 179)

			checkRoute(t, route.view.Progress.Active == test.active && len(route.view.Progress.Receipts) == 0, "attempt transition changed receipt facts")
			checkRoute(t, !pierHasMarker(route.view, "actor", content.StateFollowing) && !pierHasMarker(route.view, "evidence", content.StateProtected), "following or evidence binding outlived the discarded attempt")
			checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(pierLoose(route.view)) == 0, "acknowledged attempt change did not allow safe recovery")
		})
	}
}

func TestPierNineOrdinaryHitCanBeRecovered(t *testing.T) {
	ctx := t.Context()
	route := NewHarness(ctx, t, pierFilesystem(t), NewMemoryStore(ctx))
	route.Start(ctx)
	pierInspect(t, route)
	pierAccept(t, route)
	pierWeightPlate(t, route)
	pierStartFollowing(t, route)
	// The bound adult is just ahead after the completed following hold.
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: 1})
	input.Edges = []session.ActionEdge{{Action: settings.Melee, Kind: session.Pressed}}

	route.Step(ctx, input)
	pierUntil(t, route, func(view session.FrameViewData) bool { return view.ServiceStatus == string(simulation.ServiceFailed) })

	checkRoute(t, !pierHasMarker(route.view, "actor", content.StateFollowing) && len(route.view.Progress.Receipts) == 0, "ordinary hit did not stop the escort privately")
	pierCheckRefusal(t, route)
	route.Wait(ctx, 60)
	route.Walk(ctx, 350)
	route.Action(ctx, session.RecoveryReset, "pier-throw-rest")
	route.Reply(ctx, SaveExactly)
	pierResume(t, route)
	route.Settle(ctx)
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	checkRoute(t, route.view.Progress.Active == content.TaskPassagePier && route.view.Player.Limbs == [4]bool{true, true, true, true}, "safe reset did not recover the reduced-limb escort")
	pierWeightPlate(t, route)
	pierGuide(t, route)
	checkRoute(t, route.view.ServiceStatus == string(simulation.ServiceEvidenceReady), "recovered Ansel could not reach refuge")
}

// pierFilesystem isolates the real authored level, not a substitute route. A
// standalone incremental install starts at its first installed level. These
// isolated routes do not establish earlier campaign chronology.
func pierFilesystem(t *testing.T) fstest.MapFS {
	t.Helper()
	root := os.DirFS("../../..")
	filesystem := make(fstest.MapFS)
	for _, pattern := range []string{"content/catalogue/en/*.json", "content/catalogue/en/levels/pier-nine.json", "content/data/levels/pier-nine.json"} {
		names, err := fs.Glob(root, pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(names) == 0 {
			t.Fatalf("missing authored input %s", pattern)
		}
		for _, name := range names {
			data, err := fs.ReadFile(root, name)
			if err != nil {
				t.Fatal(err)
			}
			filesystem[name] = &fstest.MapFile{Data: data, Mode: 0o444}
		}
	}
	return filesystem
}

func pierInspect(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	pierRemoveLeg(t, route)
	route.Walk(ctx, 180)
	pierSafeWindow(t, route, "hazard-pier-old-gate-00")
	route.Walk(ctx, 400)
	pierSafeWindow(t, route, "hazard-pier-old-gate-01")
	route.Walk(ctx, 640)
	checkRoute(t, !route.view.Player.Limbs[2] && route.view.Player.Health == 92, "one-leg ledge route was not safely traversable")
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 47)
	checkRoute(t, route.view.Player.Limbs[2], "matching leg could not be replaced on the dry landing")
	route.Walk(ctx, 870)
	checkRoute(t, !slices.ContainsFunc(route.view.Menu, func(item session.MenuItem) bool {
		return item.Action == session.RecordObservation || item.Action == session.EnterLevelSection
	}), "uninspected evidence offered recording or unlocked the grille")
	pierHold(t, route)
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.ID == "pier-inspection", "brass plate hold did not open the safe inspection")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick && route.view.Scene.Paused && !route.view.Scene.CanSkip, "unrecorded inspection advanced the flood or allowed skipping")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})
	if !errors.Is(err, session.InvalidAction) {
		t.Fatalf("unsaved evidence was skippable: %v", err)
	}
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 9, "old gate screenplay is incomplete")
	checkRoute(t, units[0].Text == "CLEARANCE FILED 02:13 — VARGA\nEMERGENCY OPEN 02:24 — VARGA", "plate entries changed")
	checkRoute(t, units[1].Text == "Eleven minutes." && units[1].Speaker == "CHR-ANSEL" && units[2].Text == "I can read it." && units[2].Speaker == "CHR-SOL", "timestamp exchange changed")
	checkRoute(t, units[3].Text == "Sol sees Ansel look at the empty emergency-release housing." && units[4].Text == "You were here, then." && units[4].Speaker == "CHR-ANSEL" && units[5].Text == "Yes." && units[5].Speaker == "CHR-SOL", "empty housing exchange changed")
	checkRoute(t, units[6].Kind == content.UnitCaption && units[6].Perceiver == "CHR-SOL" && units[6].Text == "Sol hears one knock, a pause, then two knocks. Ansel does not react. No source is visible.", "knock lost its subjective, readable caption")
	checkRoute(t, units[7].Evidence == content.Evidence07 && units[8].Evidence == content.Evidence08 && units[7].Text != "" && units[8].Text != "", "perception and plate were not readable in evidence order")
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationPierNine))
	route.ReadScenes(ctx)
	checkRoute(t, route.store.Requests() == requests, "rereading wrote progress")
	route.Press(ctx, settings.Pause)
	pierRecordEvidence(t, route)
	checkRoute(t, route.view.Save == session.SavePending && len(route.view.Progress.Observations) == 0, "inspection published before acknowledgment")
	checkRoute(t, !slices.ContainsFunc(route.view.Menu, func(item session.MenuItem) bool {
		return item.Action == session.RecordObservation || item.Action == session.EnterLevelSection
	}), "pending evidence offered another write or unlocked the grille")
	route.Reply(ctx, SaveExactly)
	pierResume(t, route)
	checkRoute(t, len(route.view.Progress.Observations) == 1 && slices.Equal(route.view.Progress.Observations[0].Evidence, []content.EvidenceID{content.Evidence07, content.Evidence08}), "saved observation lost its canonical order")
	checkRoute(t, !slices.ContainsFunc(route.view.Menu, func(item session.MenuItem) bool { return item.Action == session.RecordObservation }), "saved evidence still offered duplicate recording")
	index := slices.IndexFunc(route.view.Menu, func(item session.MenuItem) bool {
		return item.Action == session.EnterLevelSection && item.Target == "pier-grille"
	})
	checkRoute(t, index >= 0, "recorded evidence did not publish the grille entry control")
	entry := route.view.Menu[index]
	route.Action(ctx, entry.Action, entry.Target)
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 2 && units[0].Text == "The other passage is round the corner." && units[0].Speaker == "CHR-ANSEL", "separate Passage introduction changed")
	checkRoute(t, !pierHasMarker(route.view, "actor", content.StateFollowing), "authored meeting enabled following before acceptance")
}

// pierRecordEvidence selects the rendered pause-menu control rather than
// constructing an observation action that a player cannot reach.
func pierRecordEvidence(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	set, err := content.LoadLevels(ctx, route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := content.NewLevelCampaign(ctx, set)
	if err != nil {
		t.Fatal(err)
	}
	values := settings.Defaults(ctx)
	sampler, err := input.New(ctx, values, func() uint64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	ui, err := render.NewLevelInterface(ctx, text, definitions, sampler, values)
	if err != nil {
		t.Fatal(err)
	}
	command, err := session.NewFrameCommand(ctx, session.FrameInput{})
	if err != nil {
		t.Fatal(err)
	}
	view, err := route.service.HandleFrame(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	screen, err := ui.Plan(ctx, view)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(screen.Items, func(item render.Item) bool {
		return item.Action == session.RecordObservation && item.Target == string(content.ObservationPierNine)
	})
	checkRoute(t, index >= 0, "inspected plate has no rendered recording control")
	checkRoute(t, screen.Items[index].Label == "Record evidence: Old gate: Sol's perception and the brass log", "recording control lost its English action label")
	checkRoute(t, ui.SetFocus(screen, index), "recording control cannot receive focus")

	selection, ok := ui.Activate(screen)
	checkRoute(t, ok, "recording control is not selectable")
	route.Frame(ctx, session.FrameInput{Selections: []session.MenuSelection{selection}})
}

func pierAccept(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 250)
	pierHold(t, route)
	checkRoute(t, !pierHasMarker(route.view, "actor", content.StateFollowing), "actor interaction started following without an active Passage")
	route.Walk(ctx, 150)
	route.Hold(ctx)
	route.Action(ctx, "accept_request", string(content.TaskPassagePier))
	checkRoute(t, route.view.Progress.Active == "" && !pierHasMarker(route.view, "actor", content.StateFollowing), "Passage acceptance published before storage")
	route.Reply(ctx, SaveExactly)
	pierResume(t, route)
	checkRoute(t, route.view.Progress.Active == content.TaskPassagePier && !pierHasMarker(route.view, "actor", content.StateFollowing), "accepted Passage started unlatched following")
}

func pierRemoveLeg(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, settings.SelectLeftLeg)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	checkRoute(t, !route.view.Player.Limbs[2] && route.view.Player.SelectedPayload == "LIM-LL", "grounded removal did not supply a throwable leg")
}

func pierWeightPlate(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 350)
	pierRemoveLeg(t, route)
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: 1})
	input.Edges = []session.ActionEdge{{Action: settings.Throw, Kind: session.Released}, {Action: settings.Throw, Kind: session.Pressed}}
	route.Step(ctx, input)
	pierUntil(t, route, func(view session.FrameViewData) bool { return pierHasMarker(view, "evidence", content.StateProtected) })
	before := pierLoose(route.view)
	attached := route.view.Player.Limbs
	checkRoute(t, len(before) == 1 && before[0].Variant == "LIM-LL" && before[0].X >= 480 && before[0].X <= 640, "thrown leg did not settle on the bound plate")
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 180)
	pierCheckRefusal(t, route)
	checkRoute(t, route.view.Player.Limbs == attached && reflect.DeepEqual(before, pierLoose(route.view)), "start refusal changed the attached or settled leg")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.RecoverLimbs, Target: "pier-throw-rest"}}})
	checkRoute(t, err != nil && reflect.DeepEqual(before, pierLoose(route.view)), "safe retrieval bypassed protected evidence")
}

func pierStartFollowing(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 250)
	pierHold(t, route)
	checkRoute(t, !pierHasMarker(route.view, "actor", content.StateFollowing), "unlatched grille allowed following")
	route.Walk(ctx, 400)
	pierHold(t, route)
	route.Walk(ctx, 250)
	pierHold(t, route)
	checkRoute(t, pierHasMarker(route.view, "actor", content.StateFollowing), "latched Passage did not start its bound actor")
}

func pierGuide(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	pierStartFollowing(t, route)
	route.Walk(ctx, 760)
	pierUntil(t, route, func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "pier-ansel").Key == content.StateWaiting
	})
	checkRoute(t, route.Entity(ctx, "pier-ansel").X < 820, "Ansel entered the flood before his safe-window action")
	pierSafeWindow(t, route, "hazard-pier-grille-00")
	pierHold(t, route)
	checkRoute(t, pierHasMarker(route.view, "actor", content.StateFollowing), "safe-window action did not release Ansel")
	route.Walk(ctx, 1050)
	pierUntil(t, route, func(view session.FrameViewData) bool { return pierHasMarker(view, "actor", content.StateRefuge) })
	checkRoute(t, route.view.ServiceStatus == string(simulation.ServiceEvidenceReady) && !pierHasMarker(route.view, "actor", content.StateFollowing), "refuge did not end following with ready private proof")
	pierCheckRefusal(t, route)
	route.Walk(ctx, 960)
	pierSafeWindow(t, route, "hazard-pier-grille-00")
	route.Walk(ctx, 150)
}

func pierCertify(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	before := pierLoose(route.view)
	attached := route.view.Player.Limbs
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	proposal := route.store.Last()
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 100 * routeTickInterval})
	checkRoute(t, route.view.Save == session.SavePending && route.view.World.Tick == tick && len(route.view.Progress.Receipts) == 0, "pending Passage advanced or published")
	pierCheckRefusal(t, route)
	route.Reply(ctx, FailSave)
	pierCheckRefusal(t, route)
	interrupted := route.Restart(ctx)
	checkRoute(t, interrupted.view.Progress.Active == content.TaskPassagePier && len(interrupted.view.Progress.Receipts) == 0 && !pierHasMarker(interrupted.view, "actor", content.StateFollowing), "restart restored unsaved following or certification")
	interrupted.ReadScenes(ctx)
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(proposal, route.store.Last()), "retry changed the protected proof proposal")
	route.Reply(ctx, MismatchSave)
	pierCheckRefusal(t, route)
	checkRoute(t, route.view.Error == session.StorageConflict && route.view.Player.Limbs == attached && reflect.DeepEqual(before, pierLoose(route.view)), "mismatched snapshot released or altered the proof")
	route.Retry(ctx)
	route.Reply(ctx, SaveExactly)
	checkRoute(t, route.view.Player.RejectionCode != simulation.RegenEvidenceUnsaved && route.view.Player.RejectionID != "TXT-REASON-REGEN-EVIDENCE" && !pierHasMarker(route.view, "evidence", content.StateProtected), "exact acknowledgment did not release RF-12")
	pierResume(t, route)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 3 && units[1].Text == "I'll wait here." && units[1].Speaker == "CHR-ANSEL" && units[2].Text == "Go up another step. It's drier." && units[2].Speaker == "CHR-SOL", "saved Passage lost its refuge exchange")
	// Completing the receipt scene can reopen the completed terminal's menu.
	pierResume(t, route)
	checkRoute(t, route.view.State == session.StateActive, "saved Passage did not resume for safe regrowth")
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	checkRoute(t, len(pierLoose(route.view)) == 0 && route.view.Player.Health == 84, "saved proof did not crumble without healing")
}

func pierCheckHistoricalGate(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 60)
	route.Action(ctx, session.EnterLevelSection, "pier-old-gate")
	route.Walk(ctx, 980)
	for range 90 {
		route.Step(ctx, motion(1))
	}
	gate := routeMarker(ctx, t, route.view, "pier-boarded-gate:object")
	checkRoute(t, route.Entity(ctx, "player").X <= 986 && route.Entity(ctx, "player").X >= 980 && gate.Key == content.StateWaiting, "Passage opened or bypassed the boarded historical gate")
	route.Walk(ctx, 870)
	route.Action(ctx, session.EnterLevelSection, "pier-grille")
	route.ReadScenes(ctx)
}

func pierCheckReplay(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	replayed := route.Restart(ctx)
	replayed.ReadScenes(ctx)
	requests := replayed.store.Requests()
	replayed.Action(ctx, session.RereadObservation, string(content.ObservationPierNine))
	checkRoute(t, replayed.view.Scene.CanSkip && replayed.view.Scene.Replay, "recorded gate evidence was not replay-skippable")
	replayed.Action(ctx, session.SkipLevelScene, "")
	checkRoute(t, replayed.store.Requests() == requests && len(replayed.view.Progress.Observations) == 1, "replay duplicated the observation")
}

func pierExit(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 760)
	pierSafeWindow(t, route, "hazard-pier-grille-00")
	for range routeWaitLimit {
		if route.view.Save == session.SavePending {
			break
		}
		route.Step(ctx, motion(1))
	}
	checkRoute(t, route.view.Save == session.SavePending, "saved Passage did not reach its level exit")
	proposal := route.store.Last().Proposal.Data(ctx)
	checkRoute(t, proposal.Level == content.LevelCountingHouseGate && proposal.Anchor == "gate-start" && len(proposal.Checkpoints) == 1 && proposal.Checkpoints[0].ID == content.CheckpointPierNine && len(proposal.Observations) == 1, "exit did not propose canonical destination and evidence together")
	route.Reply(ctx, SaveExactly)
	checkRoute(t, route.view.Progress.Level == content.LevelCountingHouseGate && len(route.view.Progress.Receipts) == 1 && len(route.view.Progress.Observations) == 1, "exact exit acknowledgment lost Passage progress")
}

func pierHold(t *testing.T, route *Harness) {
	t.Helper()
	route.Settle(t.Context())
	route.Press(t.Context(), settings.Interact)
	route.Wait(t.Context(), 35)
}

func pierResume(t *testing.T, route *Harness) {
	t.Helper()
	if route.view.State != session.StatePause {
		return
	}
	input := motion(0)
	for _, action := range []settings.Action{settings.Melee, settings.Throw, settings.RemoveLimb, settings.MenuConfirm, settings.Interact, settings.Regenerate} {
		input.Edges = append(input.Edges, session.ActionEdge{Action: action, Kind: session.Released})
	}
	route.Frame(t.Context(), input)
	route.Action(t.Context(), "resume", "")
}

func pierSafeWindow(t *testing.T, route *Harness, id string) {
	t.Helper()
	// Observe a complete fall rather than entering a nearly expired safe phase.
	pierUntil(t, route, func(view session.FrameViewData) bool {
		return routeMarker(t.Context(), t, view, id).Key != content.StateWaiting
	})
	pierUntil(t, route, func(view session.FrameViewData) bool {
		return routeMarker(t.Context(), t, view, id).Key == content.StateWaiting
	})
}

func pierUntil(t *testing.T, route *Harness, reached func(session.FrameViewData) bool) {
	t.Helper()
	for range routeWaitLimit {
		if reached(route.view) {
			return
		}
		route.Step(t.Context(), motion(0))
	}
	t.Fatalf("Pier Nine condition not reached: state=%s player=%+v", route.view.State, route.view.Player)
}

func pierCheckRefusal(t *testing.T, route *Harness) {
	t.Helper()
	text, err := content.LoadEnglish(t.Context(), route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := text.Render(t.Context(), string(route.view.Player.RejectionID), nil)
	if err != nil {
		t.Fatal(err)
	}
	checkRoute(t, route.view.Player.RejectionCode == "regen_evidence_unsaved" && route.view.Player.RejectionID == "TXT-REASON-REGEN-EVIDENCE" && visible == "Save the proof before regenerating.", "protected proof lost its typed reason or visible English text")
}

func pierHasMarker(view session.FrameViewData, kind string, key content.StateKey) bool {
	return slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool { return marker.Kind == kind && marker.Key == key })
}

func pierLoose(view session.FrameViewData) []session.EntityView {
	var limbs []session.EntityView
	for _, entity := range view.Entities {
		if entity.Kind == "limb" {
			limbs = append(limbs, entity)
		}
	}
	return limbs
}

// This boundary test observes generation and holder latches that deliberately
// do not belong in the renderer-facing session view. It uses the authored level
// and the same simulation executor as the session route, without a display.
func TestPierNineRegenerationPreservesGenerationAndHolder(t *testing.T) {
	for _, test := range []struct {
		name string
		late bool
	}{
		{name: "channel start"},
		{name: "channel completion", late: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			filesystem := pierFilesystem(t)
			set, err := content.LoadLevels(ctx, filesystem)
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
			observation := campaign.ObservationCandidate{ID: content.ObservationPierNine, Evidence: []content.EvidenceID{content.Evidence07, content.Evidence08}, Scenes: []string{"pier-inspection"}}
			committed, err := owner.Observe(ctx, campaign.Snapshot{}, observation)
			if err != nil {
				t.Fatal(err)
			}
			committed, err = owner.Accept(ctx, committed, content.TaskPassagePier)
			if err != nil {
				t.Fatal(err)
			}
			world, err := simulation.NewLevelWorld(ctx, owner, manifest, committed)
			if err != nil {
				t.Fatal(err)
			}
			// An active attempt always restores at the public terminal. Move by
			// ordinary commands into the authored wide plate's dry throw area.
			for range 150 {
				pierWorldTick(t, world, simulation.PlayerCommand{Move: 1})
			}
			for range 60 {
				pierWorldTick(t, world, simulation.PlayerCommand{})
			}
			pierWorldTick(t, world, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.SelectLeftLeg, Pressed: true}, {Action: settings.RemoveLimb, Pressed: true}}})
			for range 41 {
				pierWorldTick(t, world, simulation.PlayerCommand{})
			}
			pierWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{Y: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
			for range 48 {
				pierWorldTick(t, world, simulation.PlayerCommand{})
			}
			if test.late {
				checkRoute(t, world.LimbView(ctx).Invalid != simulation.RegenEvidenceUnsaved, "late proof was already held")
				pierWorldTick(t, world, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}})
				checkRoute(t, world.LimbView(ctx).Channel == "regenerate", "completion scenario did not begin regeneration")
			}
			for range 240 {
				if world.LimbView(ctx).Invalid == simulation.RegenEvidenceUnsaved {
					break
				}
				pierWorldTick(t, world, simulation.PlayerCommand{})
			}
			if err = world.LatchPlate(ctx, "pier-plate"); err != nil {
				t.Fatal(err)
			}
			before := world.LimbView(ctx)
			holders := world.Objects(ctx)
			checkRoute(t, before.Invalid == simulation.RegenEvidenceUnsaved && before.Generation == 1 && len(before.Objects) == 1, "leg did not become unsaved plate evidence")
			view, err := world.LevelView(ctx)
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, len(view.Evidence) == 1 && view.Evidence[0].Attempt.Deed == content.TaskPassagePier && view.Evidence[0].Attempt.Number == 1 && view.Evidence[0].Limb == before.Objects[0].ID && view.Evidence[0].Holder == "pier-plate", "plate protection lost its attempt, limb or holder identity")

			if !test.late {
				pierWorldTick(t, world, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}})
			}
			for range 180 {
				pierWorldTick(t, world, simulation.PlayerCommand{})
			}

			after := world.LimbView(ctx)
			checkRoute(t, after.Invalid == simulation.RegenEvidenceUnsaved && after.Channel == "", "authored plate did not refuse regeneration at its channel boundary")
			checkRoute(t, after.Generation == before.Generation && after.Attached == before.Attached && reflect.DeepEqual(after.Objects, before.Objects) && reflect.DeepEqual(world.Objects(ctx), holders), "RF-12 changed generation, loose limbs or the weighted, latched holder")
		})
	}
}

func pierWorldTick(t *testing.T, world *simulation.World, player simulation.PlayerCommand) {
	t.Helper()
	command := simulation.ServiceCommand{Objects: simulation.ObjectCommand{Feces: simulation.FecesCommand{Limb: simulation.LimbCommand{Combat: simulation.CombatCommand{Player: player, Visible: simulation.Rect{X: 0, Y: -20, Width: 1400, Height: 520}}}}}}
	if err := world.StepLevel(t.Context(), command); err != nil {
		t.Fatal(err)
	}
}
