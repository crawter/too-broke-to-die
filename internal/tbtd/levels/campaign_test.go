// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

// This is a deterministic session route, not a human playthrough, timing
// measurement, visual acceptance or qualification of final media.
func TestCompleteCampaignRoute(t *testing.T) {
	route := newCampaignRoute(t)

	playCampaign(t, route)

	state := route.store.Snapshot().Data(t.Context())
	wantReceipts := []content.DeedID{"t-freight-quay", "t-deposit-stairs", "t-witness-loft", "t-passage-pier", "t-passage-gate", "t-freight-pumps", "t-witness-vault", "t-closing-seal"}
	var receipts []content.DeedID
	for _, receipt := range state.Receipts {
		receipts = append(receipts, receipt.Certification.Deed)
	}
	checkRoute(t, slices.Equal(receipts, wantReceipts), "full route lost, duplicated or reordered a receipt")
	checkRoute(t, slices.Equal(state.Defeated, []content.EncounterID{"b-rook", "b-interlock"}), "an emergency batch inserted or replaced an encounter")
	checkRoute(t, len(state.Checkpoints) == 9 && state.Completed && state.SealedEnding == "ending-dispute-registered", "campaign did not commit its nine exits and one sealed ending")
	var evidence []content.EvidenceID
	for _, observation := range state.Observations {
		evidence = append(evidence, observation.Evidence...)
	}
	checkRoute(t, slices.Equal(evidence, []content.EvidenceID{"k01", "k02", "k03", "k04", "k05", "k06", "k07", "k08", "k09", "k10", "k11", "k12", "k13", "k14", "k15", "k16", "k17"}), "full route lost or reordered the evidence")
	verifyCampaignScreenplay(t, route)
	verifyCampaignReceipts(t, route)
	verifyCampaignSealed(t, route)
}

func newCampaignRoute(t *testing.T) *Harness {
	t.Helper()
	filesystem := os.DirFS("../../..")
	_, _, err := content.LoadCompleteCampaign(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	route := NewHarness(t.Context(), t, filesystem, NewMemoryStore(t.Context()))
	route.Start(t.Context())
	return route
}

func playCampaign(t *testing.T, route *Harness) {
	t.Helper()
	playCampaignObserved(t, route, nil)
}

func playCampaignObserved(t *testing.T, route *Harness, entered func(content.LocationID)) {
	t.Helper()
	for _, stage := range []struct {
		level content.LocationID
		play  func(*testing.T, *Harness)
	}{
		{level: content.LevelLanternQuay, play: campaignQuay},
		{level: content.LevelBrassStairs, play: campaignStairs},
		{level: content.LevelTallyLoft, play: campaignLoft},
		{level: content.LevelPierNine, play: campaignPier},
		{level: content.LevelCountingHouseGate, play: campaignGate},
		{level: content.LevelSutureAnnex, play: campaignAnnex},
		{level: content.LevelDrownedPumps, play: campaignPumps},
		{level: content.LevelCountingHouseHall, play: campaignHall},
		{level: content.LevelVault, play: campaignVault},
		{level: content.LevelClosingSeal, play: campaignClosing},
	} {
		// Keep the same session, real geometry and acknowledged profile between
		// levels: no synthetic prerequisite receipts or teleporting fixtures.
		checkRoute(t, route.view.World.Location == stage.level, "session did not install the next authored level")
		t.Logf("scripted route: %s", stage.level)
		if entered != nil {
			entered(route.view.World.Location)
		}
		stage.play(t, route)
	}
}

// campaignSave probes publication before installing the exact proposal. Recovery
// never substitutes a newly prepared snapshot for the failed immutable request.
func campaignSave(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	checkRoute(t, route.view.Save == session.SavePending, "route expected a pending snapshot")
	if route.observe != nil {
		// The executable uses the actual writer; storage fault injection remains
		// in the independently exercised session route.
		route.Reply(ctx, SaveExactly)
		return
	}
	request := route.store.Last()
	before := route.store.Snapshot().Data(ctx)
	published := route.view.Progress
	proof := route.view
	tick := route.view.World.Tick

	route.Frame(ctx, session.FrameInput{Elapsed: 3 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick && reflect.DeepEqual(route.view.Progress, published), "pending save advanced or published gameplay")
	route.Reply(ctx, FailSave)
	checkRoute(t, route.view.State == session.StateError && reflect.DeepEqual(before, route.store.Snapshot().Data(ctx)) && reflect.DeepEqual(route.view.Progress, published), "failed save published progress")
	checkCampaignProtectedProof(t, route.view, proof)
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(request, route.store.Last()), "retry changed the exact proposed request")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && reflect.DeepEqual(before, route.store.Snapshot().Data(ctx)) && reflect.DeepEqual(route.view.Progress, published), "mismatched save published another snapshot")
	checkCampaignProtectedProof(t, route.view, proof)
	route.Retry(ctx)
	route.Reply(ctx, SaveExactly)

	checkRoute(t, reflect.DeepEqual(request.Proposal.Data(ctx), route.store.Snapshot().Data(ctx)), "acknowledgment installed something other than the proposed snapshot")
}

func checkCampaignProtectedProof(t *testing.T, view, before session.FrameViewData) {
	t.Helper()
	if !slices.Contains(before.StateKeys, content.StateProtected) || len(stairsLoose(before)) == 0 {
		return
	}
	checkRoute(t, view.Player.Limbs == before.Player.Limbs && reflect.DeepEqual(stairsLoose(view), stairsLoose(before)) && view.Player.RejectionCode == before.Player.RejectionCode && slices.Contains(view.StateKeys, content.StateProtected), "failed or mismatched save discarded protected limb evidence")
}

func campaignResume(t *testing.T, route *Harness) {
	t.Helper()
	pierResume(t, route)
}

func campaignAccept(t *testing.T, route *Harness, id content.DeedID) {
	t.Helper()
	ctx := t.Context()
	route.Hold(ctx)
	route.Action(ctx, "accept_request", string(id))
	checkRoute(t, route.view.Progress.Active == "", "proposed acceptance activated a ticket")
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, route.view.Progress.Active == id, "saved acceptance did not activate its ticket")
}

// campaignCycleTicket checks the attempt lifecycle at an actually reached
// terminal, for each of the four families, before completing its physical work.
func campaignCycleTicket(t *testing.T, route *Harness, id content.DeedID) {
	t.Helper()
	ctx := t.Context()
	before := route.store.Snapshot().Data(ctx)
	other := content.TaskFreightQuay
	if id == other {
		other = content.TaskDepositStairs
	}
	route.Hold(ctx)
	requests := route.store.Requests()
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: "accept_request", Target: string(other)}}})
	checkRoute(t, err != nil && route.store.Requests() == requests && route.view.Progress.Active == id, "another ticket replaced the active attempt")
	route.Action(ctx, "reset_request", string(id))
	route.Action(ctx, "confirm", "")
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, route.view.Progress.Active == id && !slices.Contains(route.view.StateKeys, content.StateFollowing), "reset lost the bound attempt or retained following")
	route.Hold(ctx)
	route.Action(ctx, "abandon_request", string(id))
	route.Action(ctx, "confirm", "")
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, route.view.Progress.Active == "" && !slices.Contains(route.view.StateKeys, content.StateFollowing), "abandonment retained a ticket or following")
	campaignAccept(t, route, id)

	after := route.store.Snapshot().Data(ctx)
	checkRoute(t, reflect.DeepEqual(before.Receipts, after.Receipts) && reflect.DeepEqual(before.Observations, after.Observations) && reflect.DeepEqual(before.Checkpoints, after.Checkpoints), "attempt lifecycle changed durable evidence or credit")
}

func campaignQuay(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	playQuayDock(ctx, t, route)
	playQuayApproach(ctx, t, route)
	campaignAccept(t, route, content.TaskFreightQuay)
	campaignCycleTicket(t, route, content.TaskFreightQuay)
	untilQuay(ctx, t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
	route.Walk(ctx, 620)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
	campaignResume(t, route)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 4 && units[0].Text == quayReceipt && units[1].Text == "Is the loan deducted? What's that last line?" && units[2].Text == "It came in this morning. Were you the witness?" && units[3].Text == "I used to work upstairs. Print me the number.", "quay receipt exchange changed")
	campaignResume(t, route)
	route.Walk(ctx, 850)
	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	untilQuay(ctx, t, route, motion(1), func(session.FrameViewData) bool { return route.Entity(ctx, "player").X >= 1070 })
	route.Settle(ctx)
	route.Walk(ctx, 1180)
	route.Action(ctx, session.EnterLevelSection, "quay-exit")
	readQuayEvidence(ctx, t, route)
	walkQuayExit(ctx, t, route)
	campaignSave(t, route)
}

func campaignStairs(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 8 && units[0].Text == "Varga? The Concern wants you at a hearing." && units[3].Text == "It says hearing. Not examination.", "writ lost its appearance-only authority")
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "stairs-work")
	route.ReadScenes(ctx)
	stairsAccept(t, route)
	// Reach the public terminal again before exercising its attempt controls.
	route.Walk(ctx, 310)
	stairsCrossGap(t, route, 500)
	route.Walk(ctx, 760)
	campaignCycleTicket(t, route, content.TaskDepositStairs)
	route.Walk(ctx, 470)
	stairsCrossGap(t, route, 310)
	route.Walk(ctx, 100)
	stairsSeat(t, route, 310, session.Point{X: 1})
	stairsRefusal(t, route.view)
	stairsCertify(t, route)
	protected := stairsLoose(route.view)
	campaignSave(t, route)
	checkRoute(t, !slices.Contains(route.view.StateKeys, content.StateProtected) && reflect.DeepEqual(protected, stairsLoose(route.view)), "exact Deposit save erased the recoverable graft or retained protection")
	campaignResume(t, route)
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 3 && units[0].Text == stairsReceipt && units[1].Evidence == "k03", "Deposit receipt lost payer, purpose, fee or writ evidence")
	campaignResume(t, route)
	route.Press(ctx, settings.Regenerate)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool { return view.State == session.StateScene })
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 5 && units[1].Text == "What did you just do?" && units[2].Evidence == "k04" && route.view.Player.Limbs == [4]bool{true, true, true, true}, "saved proof could not regrow or Rook missed the unmarked graft")
	route.Walk(ctx, 980)
	route.Action(ctx, session.EnterLevelSection, "stairs-crossing")
	route.ReadScenes(ctx)
	route.Walk(ctx, 470)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "hazard-stairs-crossing-00").Key == content.StateTelegraph
	})
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "hazard-stairs-crossing-00").Key == content.StateWaiting
	})
	stairsUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
}

func campaignLoft(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.ReadScenes(ctx)
	loftRefillAndGuard(t, route)
	loftRecoverArm(t, route)
	loftAccept(t, route)
	campaignCycleTicket(t, route, content.TaskWitnessLoft)
	loftTrial(t, route, 0, simulation.ServiceFailed)
	route.Walk(ctx, 540)
	route.Action(ctx, session.RecoveryReset, "loft-work-safe")
	campaignSave(t, route)
	campaignResume(t, route)
	loftTrial(t, route, 90, simulation.ServiceEvidenceReady)
	route.Walk(ctx, 600)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
	campaignResume(t, route)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 7 && units[1].Text == "That's the fee. Check it." && units[2].Text == "You put that number on my receipt." && units[5].Text == "Would you have come?", "loft fee scene changed")
	campaignResume(t, route)
	route.Walk(ctx, 1140)
	route.Action(ctx, session.EnterLevelSection, "loft-cellar")
	loftInspect(t, route)
	loftUntil(t, route, motion(1), func(session.FrameViewData) bool { return route.Entity(ctx, "loft-cellar-block").X >= 680 })
	route.Step(ctx, motion(0))
	loftJumpTo(t, route, 820)
	loftLatchAndPause(t, route)
	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 240, "off-screen departure did not reach the safe pause")
	route.Walk(ctx, 400)
	checkRoute(t, route.Entity(ctx, "loft-ansel").X == 240 && !slices.Contains(route.view.StateKeys, content.StateFollowing), "authored departure became pathfinding or following")
	loftUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
}

func campaignPier(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.ReadScenes(ctx)
	// One-leg ledges, safe retrieval and the historical gate are independent
	// of the later, attempt-bound maintenance grille.
	pierRemoveLeg(t, route)
	route.Walk(ctx, 180)
	pierSafeWindow(t, route, "hazard-pier-old-gate-00")
	route.Walk(ctx, 400)
	pierSafeWindow(t, route, "hazard-pier-old-gate-01")
	route.Walk(ctx, 640)
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 47)
	checkRoute(t, route.view.Player.Limbs[2], "reduced-limb ledge route lost its retrievable leg")
	route.Walk(ctx, 870)
	pierHold(t, route)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 9 && units[0].Text == "CLEARANCE FILED 02:13 — VARGA\nEMERGENCY OPEN 02:24 — VARGA" && units[6].Perceiver == "CHR-SOL" && units[6].Text == "Sol hears one knock, a pause, then two knocks. Ansel does not react. No source is visible.", "plate times or subjective knock changed")
	checkRoute(t, slices.Equal(vaultEvidence(units), []content.EvidenceID{"k07", "k08"}), "pier evidence order changed")
	route.Action(ctx, session.RecordObservation, "o-pier-nine-evidence")
	campaignSave(t, route)
	campaignResume(t, route)
	route.Action(ctx, session.EnterLevelSection, "pier-grille")
	route.ReadScenes(ctx)
	pierAccept(t, route)
	campaignCycleTicket(t, route, content.TaskPassagePier)
	pierWeightPlate(t, route)
	// Start real following, then prove that reset retires that binding only
	// after the exact save, without regrowing the recoverable proof limb.
	pierStartFollowing(t, route)
	route.Walk(ctx, 150)
	route.Hold(ctx)
	route.Action(ctx, "reset_request", "t-passage-pier")
	route.Action(ctx, "confirm", "")
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, !pierHasMarker(route.view, "actor", content.StateFollowing) && !pierHasMarker(route.view, "evidence", content.StateProtected) && !route.view.Player.Limbs[2], "saved reset retained following or destroyed the missing-limb state")
	route.Action(ctx, session.RecoverLimbs, "pier-work")
	annexRegenerate(t, route)
	pierWeightPlate(t, route)
	pierGuide(t, route)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
	checkRoute(t, route.view.Progress.Active == "" && !pierHasMarker(route.view, "actor", content.StateFollowing) && !pierHasMarker(route.view, "evidence", content.StateProtected), "certification retained following or protected unsaved proof")
	campaignResume(t, route)
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 3 && units[1].Text == "I'll wait here." && units[2].Text == "Go up another step. It's drier.", "refuge dialogue changed")
	campaignResume(t, route)
	annexRegenerate(t, route)
	pierCheckHistoricalGate(t, route)
	route.Walk(ctx, 760)
	pierSafeWindow(t, route, "hazard-pier-grille-00")
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
}

func campaignGate(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 11 && units[0].Kind == content.UnitDocument && units[9].Text == "They'll count it if I bring you in. The Concern pays more for you than an ordinary debtor." && units[10].Evidence == "k09", "offer or Rook's collection motive changed")
	route.Action(ctx, session.RecordObservation, "o-counting-house-gate-evidence")
	campaignSave(t, route)
	campaignResume(t, route)
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "gate-arena")
	route.ReadScenes(ctx)
	route.Action(ctx, session.SaveCheckpoint, "gate-arena-start")
	campaignSave(t, route)
	campaignResume(t, route)
	gateFight(t, route)
	campaignSave(t, route)
	campaignResume(t, route)
	route.Walk(ctx, 970)
	route.Action(ctx, session.EnterLevelSection, "gate-passage")
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 3 && units[1].Text == "Go, then. I can't catch you like this." && route.view.Boss.ID == "", "post-Rook Passage was obstructed by another encounter")
	gateAccept(t, route)
	gateEscort(t, route)
	gateReturnToTerminal(t, route)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
	campaignResume(t, route)
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 5 && units[0].Text == "You could still settle it." && units[1].Text == "I know. Has he got somewhere to sleep?" && units[2].Text == "Here." && route.view.Progress.Receipts[4].Text == "PASSAGE CERTIFIED. Filing witness: Sol Varga. Pier Nine reference retained.", "Act I ending lost Sol's public witness or Ansel's refuge")
	campaignResume(t, route)
	route.Walk(ctx, 270)
	gateCrossBlock(t, route, 430)
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "hazard-gate-passage-00").Key == content.StateTelegraph
	})
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "hazard-gate-passage-00").Key == content.StateWaiting
	})
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
}

func campaignAnnex(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 4 && units[1].Text == "I can send someone down. Has he been out in this weather?" && units[2].Text == "Since yesterday. I want to see my fitting record.", "clinic opening changed")
	annexRemove(t, route, settings.SelectLeftArm)
	route.Walk(ctx, 112)
	checkRoute(t, route.view.Player.Health == 100, "optional medical pickup was not reachable")
	annexRegenerate(t, route)
	playAnnexBlock(t, route)
	units = annexEvidence(t, route, []content.EvidenceID{"k10", "k11"})
	checkRoute(t, len(units) == 11 && strings.Contains(units[0].Text, "17 October 1924") && strings.Contains(units[0].Text, "not an explanation") && units[7].Text == "They were on the ward roll. I can't give you a better answer than that.", "treatment date or consent and causality limits changed")
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
	checkRoute(t, len(route.view.Progress.Receipts) == 5, "clinic checkpoint invented a ticket")
}

func campaignPumps(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 3 && units[1].Text == "After the second bell. First one's for the pump.", "pump warning changed")
	checkPumpsNoncombatants(t, route)
	route.Walk(ctx, 360)
	campaignAccept(t, route, content.TaskFreightPumps)
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
	route.Walk(ctx, 360)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
	campaignResume(t, route)
	route.ReadScenes(ctx)
	campaignResume(t, route)
	// The certified load stays at the pad in this uninterrupted session.
	route.Walk(ctx, 600)
	annexJumpTo(t, route, 820)
	route.Walk(ctx, 970)
	crossPumpsWindow(t, route, 1260)
	route.Action(ctx, session.EnterLevelSection, "pumps-notice")
	units = annexEvidence(t, route, []content.EvidenceID{"k12", "k13"})
	checkRoute(t, len(units) == 8 && strings.Contains(units[1].Text, "new sale relies on Sol's old clearance") && strings.Contains(units[2].Text, "Ilka") && units[5].Text == "Same number. Ilka was on that roll. My niece keeps asking me for the certificate.", "sale, roll or family stakes changed")
	route.Walk(ctx, 560)
	route.Action(ctx, session.EnterLevelSection, "pumps-crossing")
	route.ReadScenes(ctx)
	route.Walk(ctx, 220)
	annexRemove(t, route, settings.SelectLeftLeg)
	annexRemove(t, route, settings.SelectRightLeg)
	annexRegenerate(t, route)
	crossPumpsWindow(t, route, 650)
	annexUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
}

func campaignHall(t *testing.T, route *Harness) {
	t.Helper()
	playHallOffice(t, route)
	playHallInterview(t, route)
	readHallDispatch(t, route)
	walkHallExit(t, route)
	campaignSave(t, route)
	checkRoute(t, len(route.view.Progress.Receipts) == 6, "office checkpoint invented a service ticket")
}

func campaignVault(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.ReadScenes(ctx)
	vaultTraverse(t, route)
	vaultAccept(t, route)
	vaultTrial(t, route, 0)
	checkRoute(t, route.view.ServiceStatus == string(simulation.ServiceFailed), "early clock impact was certifiable")
	route.Wait(ctx, 60)
	route.Walk(ctx, 520)
	route.Hold(ctx)
	route.Action(ctx, "reset_request", "t-witness-vault")
	route.Action(ctx, "confirm", "")
	campaignSave(t, route)
	campaignResume(t, route)
	measured := vaultTrial(t, route, 90)
	checkRoute(t, measured >= 108 && measured <= 132 && route.view.ServiceStatus == "evidence_ready", "reset clock test was not retryable")
	route.Wait(ctx, 60)
	route.Walk(ctx, 520)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	campaignSave(t, route)
	campaignResume(t, route)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 2 && strings.Contains(units[0].Text, "Measured interval:") && strings.Contains(units[0].Text, "Tolerance: +/-12 ticks. Result: PASS.") && strings.Contains(units[0].Text, "Does not certify the truth of the clearance, signature, consent or fire's cause.") && units[1].Text == "The clock checks within tolerance. Eleven minutes between those entries. That doesn't tell us whether the lot was empty.", "clock certification exceeded equipment accuracy and the eleven-minute interval")
	campaignResume(t, route)
	route.Walk(ctx, 1120)
	route.Action(ctx, session.EnterLevelSection, "vault-compare")
	route.ReadScenes(ctx)
	route.Walk(ctx, 430)
	vaultHoldObject(t, route)
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 12 && strings.Contains(units[0].Text, "no ignition finding") && slices.Equal(vaultEvidence(units), []content.EvidenceID{"k15", "k16"}) && units[3].Text == "There's the received stamp. Hale's initials. The field copy didn't have that annex." && units[9].Text == "You know what that treatment did for you." && units[10].Text == "I know what happened after it.", "archive documents or limited testimony changed")
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "Thessaly did not leave after his request was refused")
	route.Walk(ctx, 880)
	route.Action(ctx, session.EnterLevelSection, "vault-declaration")
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 6 && units[0].Perceiver == "CHR-SOL" && units[0].Text == "Sol hears a knock. A pause. Then two knocks. Her perception; no source is shown. Ansel does not react." && units[4].Text == "They'd already warned me about my licence. I kept waiting for the office. I pulled it eleven minutes later. I could have done it sooner.", "declaration lost Sol's agency or turned perception into objective evidence")
	route.Walk(ctx, 450)
	vaultHoldObject(t, route)
	units = route.ReadScenes(ctx)
	checkRoute(t, slices.Equal(vaultEvidence(units), []content.EvidenceID{"k17"}), "declaration was not a separate safe observation")
	campaignSave(t, route)
	campaignResume(t, route)
	route.Walk(ctx, 750)
	route.Settle(ctx)
	vaultUntil(t, route, motion(0.125), func(session.FrameViewData) bool { return route.Entity(ctx, "player").X >= 774 })
	route.Settle(ctx)
	vaultHoldObject(t, route)
	route.ReadScenes(ctx)
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, route.view.Progress.Anchor == "vault-final", "pre-final checkpoint was not committed")
	vaultUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	campaignSave(t, route)
}

func campaignClosing(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 4 && units[1].Text == "The witness desk's still open. I can't release this lock from here." && units[2].Text == "Keep them back.", "security lane dialogue changed")
	checkRoute(t, !slices.Contains(route.view.StateKeys, content.StateFollowing), "waiting noncombatants followed into the final encounter")
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "seal-arena")
	route.ReadScenes(ctx)
	route.Action(ctx, session.SaveCheckpoint, "seal-arena-start")
	campaignSave(t, route)
	campaignResume(t, route)
	route.Walk(ctx, 815)
	closingSealSessionFight(t, route)
	campaignSave(t, route)
	campaignResume(t, route)
	checkRoute(t, route.view.Boss.Health == 0 && routeMarker(ctx, t, route.view, "b-interlock").Key == content.StateDefeated, "interlock did not stop on committed victory")
	route.Walk(ctx, 1340)
	route.Action(ctx, session.EnterLevelSection, "seal-counter")
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 6 && slices.EqualFunc(units[1:5], []session.TextView{
		{Text: "Both documents under your name?", Speaker: "CHR-CLERK"},
		{Text: "Yes.", Speaker: "CHR-SOL"},
		{Text: "Your licence will go for review.", Speaker: "CHR-HALE"},
		{Text: "Where do I sign?", Speaker: "CHR-SOL"},
	}, sameSpokenText), "final counter dialogue changed")
	route.Walk(ctx, 240)
	vaultHoldObject(t, route)
	// Closing has two durable boundaries: acceptance, then certification. The
	// acceptance acknowledgment must not publish the receipt or ending.
	route.Reply(ctx, SaveExactly)
	checkRoute(t, route.view.Progress.Active == content.TaskClosingSeal && !route.view.Progress.Completed && len(route.view.Progress.Receipts) == 7 && route.view.Save == session.SavePending, "closing acceptance prematurely sealed the campaign")
	campaignSave(t, route)
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 4 && units[0].Text == closingSealReceipt && units[1].Text == "You want a lift back?" && units[2].Text == "No. Get him home." && units[3].ID == "CAP-CLOSING-SEAL-QUIET", "fixed ending changed or appended an epilogue")
	checkRoute(t, route.view.State == session.StateEnd, "saved ending did not stop the campaign")
}

func verifyCampaignReceipts(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	definitions, _, err := content.LoadCompleteCampaign(ctx, route.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(ctx, definitions)
	if err != nil {
		t.Fatal(err)
	}
	committed := route.store.Snapshot()
	for _, receipt := range committed.Data(ctx).Receipts {
		repeated, got, applyErr := owner.Apply(ctx, committed, receipt.Certification)
		if applyErr != nil {
			t.Fatal(applyErr)
		}
		checkRoute(t, reflect.DeepEqual(got, receipt) && reflect.DeepEqual(repeated.Data(ctx), committed.Data(ctx)), "identical certification duplicated or changed the saved receipt")
		conflict := receipt.Certification
		conflict.HoldMilliseconds++
		_, _, applyErr = owner.Apply(ctx, committed, conflict)
		checkRoute(t, errors.Is(applyErr, campaign.ErrConflict), "conflicting certification reused a committed receipt identity")
	}
}

func verifyCampaignSealed(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	requests := route.store.Requests()
	for _, selection := range []session.MenuSelection{
		{Action: session.SaveCheckpoint, Target: "seal-out"},
		{Action: "accept_request", Target: "t-closing-seal"},
		{Action: session.EnterLevelSection, Target: "seal-arena"},
		{Action: session.RecordObservation, Target: "o-vault-declaration"},
	} {
		_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{selection}})
		checkRoute(t, err != nil, "sealed ending accepted a mutation")
	}
	checkRoute(t, route.store.Requests() == requests, "sealed mutation reached storage")
	restored := NewHarness(ctx, t, route.filesystem, route.store.Restart())
	restored.Action(ctx, "continue", "")
	view := restored.Reply(ctx, SaveExactly)
	checkRoute(t, view.State == session.StateEnd && view.Progress.SealedEnding == "ending-dispute-registered" && len(view.Progress.Receipts) == 8, "restart lost or duplicated the sealed ending")
}
