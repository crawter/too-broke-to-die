// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

const (
	stairsWorkOrder = "BRASS STAIRS HOIST OFFICE — Stair-lift continuity test. Seat a graft collar in the receiving cradle to close the contact, then operate the switch. Rail cart release follows the test. Fee paid by the hoist office on the certified receipt."
	stairsReceipt   = "DEPOSIT CERTIFIED. Payer: Brass Stairs hoist office. Work: stair-lift continuity test. Fee approved. Graft-collar contact and switch operation recorded. Rail cart release authorized. Temporary equipment test; no sale."
)

func TestBrassStairsRoute(t *testing.T) {
	route := stairsRoute(t)

	proposal := playStairsRoute(t, route)

	checkRoute(t, proposal.Level == content.LevelTallyLoft && proposal.Anchor == "loft-start" && len(proposal.Checkpoints) == 2 && proposal.Checkpoints[1].ID == content.CheckpointBrassStairs, "stairs exit did not propose its canonical destination")
	checkRoute(t, route.view.Progress.Level == content.LevelTallyLoft && len(route.view.Progress.Receipts) == 2, "crossing did not publish the saved exit")
}

func playStairsRoute(t *testing.T, route *Harness) campaign.State {
	t.Helper()
	playStairsWrit(t, route)
	playStairsDepositProof(t, route)
	saveStairsDeposit(t, route)
	readStairsEvidenceAndReplay(t, route)

	return crossStairsCart(t, route)
}

func playStairsWrit(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	want := []session.TextView{
		{Text: "Varga? The Concern wants you at a hearing.", Speaker: "CHR-ROOK"},
		{Text: "Send me the date.", Speaker: "CHR-SOL"},
		{Text: "They want you at the clinic first.", Speaker: "CHR-ROOK"},
		{Text: "It says hearing. Not examination.", Speaker: "CHR-SOL"},
		{Text: "Take it up with them.", Speaker: "CHR-ROOK"},
	}

	units := route.ReadScenes(ctx)

	checkRoute(t, len(units) == 8 && slices.EqualFunc(units[:5], want, sameSpokenText), "writ dialogue differs from the screenplay")
	checkRoute(t, units[6].Text == "Rook steps down. Her left graft leg is pale; her right leg is dark." && units[7].Kind == content.UnitCaption, "Rook's unexplained leg or bailiff call is absent")
	checkRoute(t, route.Entity(ctx, "stairs-rook-writ").Y == 0 && route.Entity(ctx, "stairs-bailiff").Kind == "enemy", "writ actors are not staged")
	route.Walk(ctx, 205)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool {
			return marker.ID == "stairs-bailiff:attack" && marker.Key == content.StateTelegraph
		})
	})
	health := route.view.Player.Health
	route.Wait(ctx, 45)
	route.Press(ctx, settings.Evade)
	checkRoute(t, route.view.Player.Immune, "ordinary bailiff cannot be evaded")
	route.Wait(ctx, 21)
	checkRoute(t, route.view.Player.Health == health, "bailiff hit through the timed evade")
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "stairs-work")
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 0 && route.view.State == session.StateActive, "work order appeared before using the public terminal")
}

func playStairsDepositProof(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()

	stairsAccept(t, route)
	stairsSeat(t, route, 310, session.Point{X: 1})
	stairsRefusal(t, route.view)
	stairsCrossGap(t, route, 500)
	route.Walk(ctx, 550)
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)
	checkRoute(t, route.view.ServiceStatus == "evidence_ready", "switch did not complete continuity proof")
	stairsRefusal(t, route.view)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	route.Walk(ctx, 760)
	route.Hold(ctx)
}

func saveStairsDeposit(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	before := stairsLoose(route.view)

	route.Action(ctx, session.CertifyRequest, "")
	stairsPrivateReceipt(t, route.view)
	stairsRefusal(t, route.view)
	pending := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == pending, "pending save advanced the hoist world")
	route.Reply(ctx, FailSave)
	stairsPrivateReceipt(t, route.view)
	stairsRefusal(t, route.view)
	route.Retry(ctx)
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && reflect.DeepEqual(before, stairsLoose(route.view)), "mismatched acknowledgment changed proof")
	stairsPrivateReceipt(t, route.view)
	stairsRefusal(t, route.view)
	route.Retry(ctx)
	view := route.Reply(ctx, SaveExactly)

	checkRoute(t, len(view.Progress.Receipts) == 2 && view.Progress.Receipts[1].Deed == content.TaskDepositStairs && view.Progress.Receipts[1].Text == stairsReceipt, "saved fee receipt lost its payer, work or approved fee")
	checkRoute(t, view.Player.RejectionCode == "" && !slices.Contains(view.StateKeys, content.StateProtected), "exact proof acknowledgment did not release RF-12")
}

func readStairsEvidenceAndReplay(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()

	route.Action(ctx, "resume", "")
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 3 && units[0].Text == stairsReceipt && units[1].Evidence == content.Evidence03, "saved receipt did not safely present K3")
	checkRoute(t, route.view.State == session.StateActive, "saved receipt replayed the completed terminal hold")
	route.Press(ctx, settings.Regenerate)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool { return view.State == session.StateScene })
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(stairsLoose(route.view)) == 0, "saved graft did not crumble on regrowth")
	units = route.ReadScenes(ctx)
	checkRoute(t, len(units) == 5 && units[1].Text == "What did you just do?" && units[1].Speaker == "CHR-ROOK" && units[2].Evidence == content.Evidence04, "Rook did not witness the unexplained regrown graft after K3")
	checkRoute(t, units[3].Kind == content.UnitCaption && units[3].Perceiver == "CHR-SOL", "Sol explained regeneration instead of continuing")
	route.Action(ctx, session.RereadObservation, string(content.ObservationBrassStairs))
	checkRoute(t, !route.view.Scene.CanSkip, "unsaved evidence is skippable")
	units = route.ReadScenes(ctx)
	checkRoute(t, slices.Equal(stairsEvidence(units), []content.EvidenceID{content.Evidence03, content.Evidence04}), "K3/K4 cannot be reread in order")
	route.Action(ctx, session.RecordObservation, string(content.ObservationBrassStairs))
	view := route.Reply(ctx, SaveExactly)
	checkRoute(t, len(view.Progress.Observations) == 2 && slices.Equal(view.Progress.Observations[1].Evidence, []content.EvidenceID{content.Evidence03, content.Evidence04}), "ordered inspection was not saved")
	if route.view.State == session.StatePause {
		route.Action(ctx, "resume", "")
	}
	replayed := route.Restart(ctx)
	units = replayed.ReadScenes(ctx)
	checkRoute(t, len(stairsEvidence(units)) == 0, "recorded evidence replayed automatically after restart")
	requests := replayed.store.Requests()
	replayed.Action(ctx, session.RereadObservation, string(content.ObservationBrassStairs))
	checkRoute(t, replayed.view.Scene.CanSkip && replayed.view.Scene.Replay, "recorded evidence cannot be skipped on replay")
	tick := replayed.view.World.Tick
	for range 30 {
		replayed.Frame(ctx, session.FrameInput{Elapsed: routeTickInterval})
	}
	checkRoute(t, replayed.view.State == session.StateScene, "ordinary inspection frames interrupted the replay scene")
	checkRoute(t, replayed.view.World.Tick == tick, "safe evidence inspection advanced hazard timing")
	replayed.Action(ctx, session.SkipLevelScene, "")
	replayed.Action(ctx, session.SkipLevelScene, "")
	checkRoute(t, replayed.store.Requests() == requests, "rereading rewrote progress")
}

func crossStairsCart(t *testing.T, route *Harness) campaign.State {
	t.Helper()
	ctx := t.Context()

	route.Walk(ctx, 980)
	route.Action(ctx, session.EnterLevelSection, "stairs-crossing")
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 2 && routeMarker(ctx, t, route.view, "stairs-cart-stop").Key == content.StateSaved, "static cart release is not visible through saved route state")
	route.Walk(ctx, 470)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "hazard-stairs-crossing-00").Key == content.StateTelegraph
	})
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "hazard-stairs-crossing-00").Key == content.StateActive
	})
	health := route.view.Player.Health
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "hazard-stairs-crossing-00").Key == content.StateWaiting
	})
	route.Walk(ctx, 750)
	checkRoute(t, route.view.Player.Health == health, "readable safe cart window damaged the player")
	stairsUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	proposal := route.store.Last().Proposal.Data(ctx)
	route.Reply(ctx, SaveExactly)

	return proposal
}

func TestBrassStairsExitCommitsInspectedEvidence(t *testing.T) {
	route := stairsActiveRoute(t)
	ctx := t.Context()
	stairsSeat(t, route, 310, session.Point{X: 1})
	stairsCertify(t, route)
	route.Reply(ctx, SaveExactly)
	route.Action(ctx, "resume", "")
	units := route.ReadScenes(ctx)
	checkRoute(t, slices.Equal(stairsEvidence(units), []content.EvidenceID{content.Evidence03}), "saved Deposit did not present K3")
	route.Press(ctx, settings.Regenerate)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool { return view.State == session.StateScene })
	units = route.ReadScenes(ctx)
	checkRoute(t, slices.Equal(stairsEvidence(units), []content.EvidenceID{content.Evidence04}), "regrowth did not present K4 after K3")
	saved := route.store.Snapshot().Data(ctx)
	checkRoute(t, saved.Level == content.LevelBrassStairs && len(saved.Observations) == 1 && len(saved.Checkpoints) == 1, "inspection was saved before the exit")
	requests := route.store.Requests()

	route.Walk(ctx, 980)
	route.Action(ctx, session.EnterLevelSection, "stairs-crossing")
	route.ReadScenes(ctx)
	route.Walk(ctx, 470)
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return routeMarker(ctx, t, view, "hazard-stairs-crossing-00").Key == content.StateWaiting
	})
	stairsUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })

	proposal := route.store.Last().Proposal.Data(ctx)
	checkRoute(t, route.store.Requests() == requests+1, "exit required a separate observation save")
	checkRoute(t, proposal.Level == content.LevelTallyLoft && proposal.Anchor == "loft-start", "exit omitted its destination")
	checkRoute(t, len(proposal.Observations) == 2 && len(proposal.Checkpoints) == 2, "exit did not include the newly inspected evidence and checkpoint together")
	want := campaign.ObservationRecord{ID: content.ObservationBrassStairs, Evidence: []content.EvidenceID{content.Evidence03, content.Evidence04}, Scenes: []string{"stairs-paid-paper", "stairs-regrown-proof"}}
	checkRoute(t, reflect.DeepEqual(proposal.Observations[1], want), "exit lost the ordered K3/K4 inspection payload")
	checkRoute(t, proposal.Checkpoints[1] == (campaign.CheckpointRecord{ID: content.CheckpointBrassStairs, Level: content.LevelBrassStairs, NextLevel: content.LevelTallyLoft, Anchor: "loft-start"}), "exit lost its canonical checkpoint")
	checkRoute(t, route.view.Progress.Level == content.LevelBrassStairs && len(route.view.Progress.Observations) == 1 && len(route.view.Progress.Checkpoints) == 1, "pending exit published evidence or its destination early")
	route.Reply(ctx, FailSave)
	checkRoute(t, reflect.DeepEqual(saved, route.store.Snapshot().Data(ctx)) && len(route.view.Progress.Observations) == 1 && len(route.view.Progress.Checkpoints) == 1, "failed exit partially saved its inspection or checkpoint")
	route.Retry(ctx)
	view := route.Reply(ctx, SaveExactly)
	checkRoute(t, view.Progress.Level == content.LevelTallyLoft && len(view.Progress.Observations) == 2 && len(view.Progress.Checkpoints) == 2, "acknowledged exit did not publish evidence and checkpoint together")
	checkRoute(t, reflect.DeepEqual(proposal, route.store.Snapshot().Data(ctx)), "exit acknowledgment installed a different snapshot")
}

func TestBrassStairsRegenerationBoundaries(t *testing.T) {
	for _, test := range []struct {
		name string
		x    float64
		aim  session.Point
		late bool
	}{
		{name: "before channel", x: 310, aim: session.Point{X: 1}},
		{name: "settles during channel", x: 110, aim: session.Point{X: 1, Y: 0.8}, late: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			world, _, _, _ := stairsWorld(t, true)
			stairsWorldWalk(t, world, test.x)
			stairsWorldPress(t, world, settings.RemoveLimb)
			stairsWorldTicks(t, world, 41)
			stairsWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: test.aim.X, Y: test.aim.Y}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
			stairsWorldTicks(t, world, 48)
			if test.late {
				checkRoute(t, !world.ServiceView(t.Context()).PaddleLatched, "late flight seated before regeneration started")
			}
			stairsWorldPress(t, world, settings.Regenerate)
			if test.late {
				checkRoute(t, world.LimbView(t.Context()).Channel == "regenerate", "late-proof channel did not begin")
			}
			for range 120 {
				if world.ServiceView(t.Context()).PaddleLatched {
					break
				}
				stairsWorldTick(t, world, simulation.PlayerCommand{})
			}
			checkRoute(t, world.ServiceView(t.Context()).PaddleLatched, "authored throw did not seat a graft")
			body := world.LimbView(t.Context())
			holders := world.Objects(t.Context())

			stairsWorldTicks(t, world, 180)

			after := world.LimbView(t.Context())
			checkRoute(t, after.Invalid == simulation.RegenEvidenceUnsaved && after.Channel == "" && after.Attached == body.Attached && after.Generation == body.Generation && reflect.DeepEqual(after.Objects, body.Objects) && reflect.DeepEqual(holders, world.Objects(t.Context())), "RF-12 changed limbs, generation, receiver contact or latch")
			view, err := world.LevelView(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, len(view.Evidence) == 1 && view.Evidence[0].Attempt.Deed == content.TaskDepositStairs && view.Evidence[0].Holder == "stairs-receiver", "RF-12 did not bind the authored receiver and active attempt")
		})
	}
}

func TestBrassStairsGraftOnlyContact(t *testing.T) {
	world, _, _, _ := stairsWorld(t, true)
	stairsWorldWalk(t, world, 310)
	stairsWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})

	stairsWorldTicks(t, world, 80)

	checkRoute(t, !world.ServiceView(t.Context()).PaddleLatched && len(world.LimbView(t.Context()).Objects) == 0, "a tally weight closed the graft-collar contact")
	stairsWorldPress(t, world, settings.RemoveLimb)
	stairsWorldTicks(t, world, 41)
	stairsWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw}, {Action: settings.Throw, Pressed: true}}})
	stairsWorldTicks(t, world, 80)
	checkRoute(t, world.ServiceView(t.Context()).PaddleLatched && world.ServiceView(t.Context()).Status == simulation.ServiceActive, "graft contact failed or bypassed the required switch")
}

func TestBrassStairsAttemptRecovery(t *testing.T) {
	for _, test := range []struct {
		name     string
		action   session.MenuAction
		active   content.DeedID
		recovery bool
	}{
		{name: "terminal reset", action: "reset_request", active: content.TaskDepositStairs},
		{name: "safe reset", action: session.RecoveryReset, active: content.TaskDepositStairs, recovery: true},
		{name: "abandon", action: "abandon_request"},
	} {
		t.Run(test.name, func(t *testing.T) {
			route := stairsActiveRoute(t)
			ctx := t.Context()
			stairsSeat(t, route, 310, session.Point{X: 1})
			route.Walk(ctx, 100)
			before := stairsLoose(route.view)
			_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.RecoverLimbs, Target: "stairs-test"}}})
			checkRoute(t, err != nil && reflect.DeepEqual(before, stairsLoose(route.view)), "safe retrieval bypassed protected proof")
			if !test.recovery {
				route.Walk(ctx, 310)
				stairsCrossGap(t, route, 500)
				route.Walk(ctx, 760)
				route.Hold(ctx)
			}

			if test.recovery {
				route.Action(ctx, test.action, "stairs-test")
			} else {
				route.Action(ctx, test.action, string(content.TaskDepositStairs))
				route.Action(ctx, "confirm", "")
			}
			stairsRefusal(t, route.view)
			route.Reply(ctx, FailSave)
			stairsRefusal(t, route.view)
			checkRoute(t, reflect.DeepEqual(before, stairsLoose(route.view)), "failed attempt change discarded the graft")
			route.Retry(ctx)
			route.Reply(ctx, SaveExactly)

			checkRoute(t, route.view.Progress.Active == test.active && route.view.Player.RejectionCode == "" && len(stairsLoose(route.view)) == 1 && !route.view.Player.Limbs[0], "saved attempt transition regenerated or destroyed a recoverable graft")
			if route.view.State == session.StatePause {
				route.Action(ctx, "resume", "")
			}
			if !test.recovery {
				route.Walk(ctx, 470)
				stairsCrossGap(t, route, 310)
				route.Walk(ctx, 100)
			}
			route.Settle(ctx)
			route.Action(ctx, session.RecoverLimbs, "stairs-test")
			route.Press(ctx, settings.Regenerate)
			checkRoute(t, route.view.Player.Channel == "regenerate", "safe attempt recovery did not start regeneration")
			route.Wait(ctx, 179)
			checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(stairsLoose(route.view)) == 0 && len(route.view.Progress.Receipts) == 1 && route.view.State != session.StateScene, "attempt recovery bypassed the receipt or blocked safe regrowth")
		})
	}
}

func TestBrassStairsReducedLimbRecovery(t *testing.T) {
	for _, test := range []struct {
		name    string
		sockets []settings.Action
	}{
		{name: "one leg", sockets: []settings.Action{settings.SelectLeftLeg}},
		{name: "no legs", sockets: []settings.Action{settings.SelectLeftLeg, settings.SelectRightLeg}},
		{name: "no arms", sockets: []settings.Action{settings.SelectLeftArm, settings.SelectRightArm}},
	} {
		t.Run(test.name, func(t *testing.T) {
			route := stairsActiveRoute(t)
			ctx := t.Context()
			for _, socket := range test.sockets {
				route.Press(ctx, socket)
				route.Press(ctx, settings.RemoveLimb)
				route.Wait(ctx, 41)
				stairsRelease(t, route, settings.RemoveLimb)
			}
			requests := route.store.Requests()

			route.Press(ctx, settings.Regenerate)
			route.Wait(ctx, 179)

			checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(stairsLoose(route.view)) == 0 && route.store.Requests() == requests && route.view.State == session.StateActive, "reduced-limb recovery required the gap, invented a receipt or triggered Rook before payment")
			route.Press(ctx, settings.SelectLeftArm)
			stairsSeat(t, route, 310, session.Point{X: 1})
			stairsRefusal(t, route.view)
		})
	}
}

func TestBrassStairsOneArmCombat(t *testing.T) {
	world, _, _, _ := stairsWorld(t, false)
	ctx := t.Context()
	if err := world.SetPlayerLimbs(ctx, simulation.AllLimbs&^simulation.LeftArm); err != nil {
		t.Fatal(err)
	}
	stairsWorldWalk(t, world, 205)
	for range routeWaitLimit {
		if world.CombatView(ctx).Enemies[0].Phase == simulation.EnemyTelegraph {
			break
		}
		stairsWorldTick(t, world, simulation.PlayerCommand{})
	}
	checkRoute(t, world.CombatView(ctx).Enemies[0].Phase == simulation.EnemyTelegraph, "ordinary bailiff did not approach")
	stairsWorldPress(t, world, settings.Melee)

	stairsWorldTicks(t, world, 15)

	combat := world.CombatView(ctx)
	checkRoute(t, len(combat.Enemies) == 1 && combat.Enemies[0].Health == 44, "one-arm strike did not retain 16 damage against the ordinary bailiff")
}

func TestBrassStairsAuthoredValidation(t *testing.T) {
	ctx := t.Context()
	set, err := content.LoadLevels(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(set.Levels, func(document content.LevelDocument) bool { return document.Level.ID == content.LevelBrassStairs })
	checkRoute(t, index >= 0, "Brass Stairs is not discovered")
	stairs := set.Levels[index]
	checkRoute(t, len(stairs.Level.Sections) == 3 && stairs.Level.LoadGroup == "level-brass-stairs" && len(stairs.Tasks) == 1 && stairs.Tasks[0].Family == content.FamilyDeposit, "Brass Stairs is not the canonical three-section Deposit")
	checkRoute(t, len(stairs.Level.Sections[1].Enemies) == 0 && len(stairs.Level.Sections[2].Enemies) == 0, "hoist proof or evidence is exposed to combat")
	for _, receipt := range []content.DeedID{"", "t-unknown-deposit"} {
		stairs.Scenes[3].Trigger.Receipt = receipt
		set.Levels[index] = stairs
		checkRoute(t, set.Validate(content.Incremental, text) != nil, "regrowth scene accepted a missing or unregistered receipt")
	}
}

func TestBrassStairsReceiptOnlyRestart(t *testing.T) {
	route := stairsActiveRoute(t)
	ctx := t.Context()
	stairsSeat(t, route, 310, session.Point{X: 1})
	stairsCertify(t, route)
	route.Reply(ctx, SaveExactly)

	restarted := route.Restart(ctx)
	units := restarted.ReadScenes(ctx)

	checkRoute(t, slices.Contains(stairsEvidence(units), content.Evidence03) && len(restarted.view.Progress.Receipts) == 2, "receipt-only restart lost the unread writ evidence")
	checkRoute(t, restarted.view.Player.Limbs == [4]bool{true, true, true, true}, "restart did not restore the ordinary body")
	restarted.Walk(ctx, 310)
	stairsCrossGap(t, restarted, 500)
	restarted.Walk(ctx, 980)
	restarted.Action(ctx, session.EnterLevelSection, "stairs-crossing")
	restarted.ReadScenes(ctx)
	restarted.Action(ctx, session.EnterLevelSection, "stairs-work")
	checkRoute(t, restarted.view.World.Encounter == "stairs-work", "unread regrowth evidence cannot be recovered from the cart landing")
	restarted.ReadScenes(ctx)
	restarted.Walk(ctx, 470)
	stairsCrossGap(t, restarted, 310)
	restarted.Walk(ctx, 100)
	restarted.Press(ctx, settings.RemoveLimb)
	restarted.Wait(ctx, 41)
	stairsRelease(t, restarted, settings.RemoveLimb)
	restarted.Press(ctx, settings.Interact)
	restarted.Wait(ctx, 47)
	checkRoute(t, restarted.view.State == session.StateActive, "replacement masqueraded as observed regeneration")
	restarted.Press(ctx, settings.RemoveLimb)
	restarted.Wait(ctx, 41)
	stairsRelease(t, restarted, settings.RemoveLimb)
	restarted.Press(ctx, settings.Regenerate)
	stairsUntil(t, restarted, motion(0), func(view session.FrameViewData) bool { return view.State == session.StateScene })
	units = restarted.ReadScenes(ctx)
	checkRoute(t, slices.Equal(stairsEvidence(units), []content.EvidenceID{content.Evidence04}), "restart cannot recover the regrowth inspection")
}

func stairsRoute(t *testing.T) *Harness {
	t.Helper()
	_, _, _, snapshot := stairsWorld(t, false)
	store := NewMemoryStore(t.Context())
	store.snapshot, store.digest = snapshot, snapshotDigest(t.Context(), snapshot)
	route := NewHarness(t.Context(), t, os.DirFS("../../.."), store)
	route.Start(t.Context())
	return route
}

func stairsActiveRoute(t *testing.T) *Harness {
	t.Helper()
	route := stairsRoute(t)
	ctx := t.Context()
	route.ReadScenes(ctx)
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "stairs-work")
	route.ReadScenes(ctx)
	stairsAccept(t, route)
	return route
}

func stairsAccept(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, 310)
	stairsCrossGap(t, route, 500)
	route.Walk(ctx, 760)
	route.Settle(ctx)
	checkRoute(t, route.view.State == session.StateActive, "approaching the terminal displayed its work order without interaction")
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 34)
	checkRoute(t, route.view.State == session.StateActive, "work order appeared before completing the terminal hold")
	route.Wait(ctx, 1)
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 2 && units[0].Kind == content.UnitDocument && units[0].Text == stairsWorkOrder, "terminal hold did not display the hoist-office work-order card")
	checkRoute(t, route.view.State == session.StatePause, "reading the work order did not open the terminal request menu")
	route.Action(ctx, "accept_request", string(content.TaskDepositStairs))
	stairsPrivateReceipt(t, route.view)
	route.Reply(ctx, SaveExactly)
	route.Action(ctx, "resume", "")
	route.Walk(ctx, 470)
	stairsCrossGap(t, route, 310)
	route.Walk(ctx, 100)
}

func stairsSeat(t *testing.T, route *Harness, x float64, aim session.Point) {
	t.Helper()
	ctx := t.Context()
	route.Walk(ctx, x)
	route.Settle(ctx)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	stairsRelease(t, route, settings.RemoveLimb)
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: aim.X, Y: aim.Y})
	input.Edges = []session.ActionEdge{{Action: settings.Throw, Kind: session.Released}, {Action: settings.Throw, Kind: session.Pressed}}
	route.Step(ctx, input)
	route.Wait(ctx, 80)
	stairsRelease(t, route, settings.Throw)
	checkRoute(t, len(stairsLoose(route.view)) == 1 && slices.Contains(route.view.StateKeys, content.StateProtected), "thrown graft did not become protected receiver proof")
	route.Press(ctx, settings.Regenerate)
}

func stairsRelease(t *testing.T, route *Harness, action settings.Action) {
	t.Helper()
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: action, Kind: session.Released}}})
}

func stairsCertify(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	stairsCrossGap(t, route, 500)
	route.Walk(ctx, 550)
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)
	checkRoute(t, route.view.ServiceStatus == "evidence_ready", "switch failed")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	route.Walk(ctx, 760)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
}

func stairsCrossGap(t *testing.T, route *Harness, destination float64) {
	t.Helper()
	ctx := t.Context()
	direction := 1.0
	if route.Entity(ctx, "player").X > destination {
		direction = -1
	}
	route.Settle(ctx)
	route.Press(ctx, settings.Jump)
	stairsUntil(t, route, motion(direction), func(view session.FrameViewData) bool {
		return (route.Entity(ctx, "player").X-destination)*direction >= 0
	})
	route.Settle(ctx)
}

func stairsUntil(t *testing.T, route *Harness, input session.FrameInput, done func(session.FrameViewData) bool) {
	t.Helper()
	for range routeWaitLimit {
		if done(route.view) {
			return
		}
		route.Step(t.Context(), input)
	}
	t.Fatalf("stairs route did not reach its next state: %+v", route.view.Player)
}

func stairsRefusal(t *testing.T, view session.FrameViewData) {
	t.Helper()
	checkRoute(t, view.Player.RejectionCode == "regen_evidence_unsaved" && view.Player.RejectionID == "TXT-REASON-REGEN-EVIDENCE" && view.Player.RejectionKey == content.RejectionRegenEvidence && slices.Contains(view.StateKeys, content.StateProtected), "typed visible RF-12 refusal was lost")
	text, err := content.LoadEnglish(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := text.Entry(string(view.Player.RejectionID))
	checkRoute(t, ok && entry.Text == "Save the proof before regenerating.", "RF-12 has no readable English explanation")
}

func stairsPrivateReceipt(t *testing.T, view session.FrameViewData) {
	t.Helper()
	checkRoute(t, len(view.Progress.Receipts) == 1 && view.Progress.Receipts[0].Deed == content.TaskFreightQuay, "unacknowledged Deposit published a fee receipt")
}

func stairsLoose(view session.FrameViewData) []session.EntityView {
	var limbs []session.EntityView
	for _, entity := range view.Entities {
		if entity.Kind == "limb" {
			limbs = append(limbs, entity)
		}
	}
	return limbs
}

func stairsEvidence(units []session.TextView) []content.EvidenceID {
	var evidence []content.EvidenceID
	for _, unit := range units {
		if unit.Evidence != "" {
			evidence = append(evidence, unit.Evidence)
		}
	}
	return evidence
}

// stairsWorld prepares only predecessor progress through the campaign contract;
// every test action in Brass Stairs uses authored geometry and real simulation.
func stairsWorld(t *testing.T, active bool) (*simulation.World, *campaign.Campaign, *content.Campaign, campaign.Snapshot) {
	t.Helper()
	ctx := t.Context()
	set, err := content.LoadLevels(ctx, os.DirFS("../../.."))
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
	snapshot, err := owner.Accept(ctx, campaign.Snapshot{}, content.TaskFreightQuay)
	if err != nil {
		t.Fatal(err)
	}
	attempt, _ := snapshot.ActiveAttempt()
	snapshot, _, err = owner.Apply(ctx, snapshot, campaign.Certification{Deed: content.TaskFreightQuay, Attempt: attempt.Number, Evidence: "delivery", Trigger: "TXT-LANTERN-QUAY-RECEIPT", Terminal: "quay-terminal", EvidenceObjects: []content.ObjectID{"quay-crate", "quay-pad"}, HoldMilliseconds: 300})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = owner.ExitLevel(ctx, snapshot, campaign.LevelExitCandidate{Level: content.LevelLanternQuay, Observations: []campaign.ObservationCandidate{{ID: content.ObservationLanternQuay, Evidence: []content.EvidenceID{content.Evidence01, content.Evidence02}, Scenes: []string{"quay-proof"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if active {
		snapshot, err = owner.Accept(ctx, snapshot, content.TaskDepositStairs)
		if err != nil {
			t.Fatal(err)
		}
	}
	world, err := simulation.NewLevelWorld(ctx, owner, manifest, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return world, owner, manifest, snapshot
}

func stairsWorldTick(t *testing.T, world *simulation.World, player simulation.PlayerCommand) {
	t.Helper()
	command := simulation.ServiceCommand{Objects: simulation.ObjectCommand{Feces: simulation.FecesCommand{Limb: simulation.LimbCommand{Combat: simulation.CombatCommand{Player: player, Visible: simulation.Rect{X: 0, Y: -20, Width: 1200, Height: 520}}}}}}
	if err := world.StepLevel(t.Context(), command); err != nil {
		t.Fatal(err)
	}
}

func stairsWorldTicks(t *testing.T, world *simulation.World, ticks int) {
	t.Helper()
	for range ticks {
		stairsWorldTick(t, world, simulation.PlayerCommand{})
	}
}

func stairsWorldPress(t *testing.T, world *simulation.World, action settings.Action) {
	t.Helper()
	stairsWorldTick(t, world, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: action}, {Action: action, Pressed: true}}})
}

func stairsWorldWalk(t *testing.T, world *simulation.World, x float64) {
	t.Helper()
	for range routeWaitLimit {
		_, state := world.Snapshot(t.Context()).Data(t.Context())
		position := state.Player.Bounds.X + state.Player.Bounds.Width/2
		if position >= x-3 && position <= x+3 {
			for range routeWaitLimit {
				stairsWorldTick(t, world, simulation.PlayerCommand{})
				body, _ := world.PlayerState(t.Context())
				if body.Support != "" && body.Velocity == (simulation.Vector{}) {
					return
				}
			}
			t.Fatal("authored stair deck body did not settle")
		}
		direction := 1.0
		if position > x {
			direction = -1
		}
		stairsWorldTick(t, world, simulation.PlayerCommand{Move: direction})
	}
	t.Fatal("authored stair deck destination is unreachable")
}

func TestBrassStairsUnrecordedEvidenceCannotBeSkipped(t *testing.T) {
	route := stairsActiveRoute(t)
	ctx := t.Context()
	stairsSeat(t, route, 310, session.Point{X: 1})
	stairsCertify(t, route)
	route.Reply(ctx, SaveExactly)
	route.Action(ctx, "resume", "")

	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})

	checkRoute(t, errors.Is(err, session.InvalidAction), "unrecorded K3 could be skipped")
}

func TestBrassStairsLateProofVisibleRefusal(t *testing.T) {
	route := stairsActiveRoute(t)
	ctx := t.Context()
	route.Walk(ctx, 110)
	route.Settle(ctx)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	stairsRelease(t, route, settings.RemoveLimb)
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: 1, Y: 0.8})
	input.Edges = []session.ActionEdge{{Action: settings.Throw, Kind: session.Released}, {Action: settings.Throw, Kind: session.Pressed}}
	route.Step(ctx, input)
	route.Wait(ctx, 48)
	stairsRelease(t, route, settings.Throw)
	checkRoute(t, !slices.Contains(route.view.StateKeys, content.StateProtected), "proof settled before the completion-boundary trial")

	route.Press(ctx, settings.Regenerate)
	checkRoute(t, route.view.Player.Channel == "regenerate", "late-flight regeneration did not start")
	stairsUntil(t, route, motion(0), func(view session.FrameViewData) bool { return slices.Contains(view.StateKeys, content.StateProtected) })
	before := stairsLoose(route.view)
	route.Wait(ctx, 180)

	stairsRefusal(t, route.view)
	checkRoute(t, route.view.Player.Channel == "" && !route.view.Player.Limbs[0] && reflect.DeepEqual(before, stairsLoose(route.view)), "completion refusal lost its held graft or stayed in a channel")
}

func TestBrassStairsCatchDeckRecovery(t *testing.T) {
	route := stairsActiveRoute(t)
	ctx := t.Context()
	input := motion(0)
	input.Values[2].Y = 1
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	route.Settle(ctx)
	checkRoute(t, route.Entity(ctx, "player").Y == 0, "safe catch deck did not catch a drop")
	route.Press(ctx, settings.SelectLeftLeg)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	stairsRelease(t, route, settings.RemoveLimb)
	route.Press(ctx, settings.SelectRightLeg)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	stairsRelease(t, route, settings.RemoveLimb)

	route.Action(ctx, session.RecoverLimbs, "stairs-test")
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)

	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(stairsLoose(route.view)) == 0 && route.Entity(ctx, "player").Y == 0, "catch-deck recovery required legs or lost a limb")
	route.Press(ctx, settings.Jump)
	route.Settle(ctx)
	checkRoute(t, route.Entity(ctx, "player").Y == 88, "recovered player cannot regain the work deck")
}

func TestBrassStairsExactProofPreservesHolderUntilAcknowledged(t *testing.T) {
	world, snapshot := stairsReadyWorld(t)
	ctx := t.Context()
	attempt, _ := snapshot.ActiveAttempt()
	before := world.LimbView(ctx)
	holders := world.Objects(ctx)
	proposal, err := world.PrepareLevelService(ctx, campaign.Transition{CampaignID: string(routeCampaignID), Sequence: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err = world.MarkEvidenceProposed(ctx, attempt, "stairs-proof-snapshot"); err != nil {
		t.Fatal(err)
	}
	data := proposal.Data(ctx)
	ack := simulation.ServiceAcknowledgment{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence, Snapshot: proposal}

	err = world.AckEvidenceSaved(ctx, attempt, "stairs-proof-snapshot")
	checkRoute(t, err != nil, "proposal identity alone released pending proof")
	failed := ack
	failed.Succeeded = false
	checkRoute(t, world.AcknowledgeLevelService(ctx, failed) != nil, "failed save acknowledged proof")
	mismatched := ack
	mismatched.Snapshot = snapshot
	checkRoute(t, world.AcknowledgeLevelService(ctx, mismatched) != nil, "mismatched snapshot acknowledged proof")
	checkRoute(t, reflect.DeepEqual(before, world.LimbView(ctx)) && reflect.DeepEqual(holders, world.Objects(ctx)), "pending, failed or mismatched save changed body, generation, receiver weight or latch")
	if err = world.AcknowledgeLevelService(ctx, ack); err != nil {
		t.Fatal(err)
	}
	checkRoute(t, world.AckEvidenceSaved(ctx, attempt, "another-snapshot") != nil, "wrong proof proposal released the receiver")
	otherAttempt := attempt
	otherAttempt.Number++
	checkRoute(t, world.AckEvidenceSaved(ctx, otherAttempt, "stairs-proof-snapshot") != nil, "wrong attempt released the receiver")
	checkRoute(t, reflect.DeepEqual(before.Objects, world.LimbView(ctx).Objects) && reflect.DeepEqual(holders, world.Objects(ctx)), "nonmatching proof acknowledgment mutated the holder")
	if err = world.AckEvidenceSaved(ctx, attempt, "stairs-proof-snapshot"); err != nil {
		t.Fatal(err)
	}
	stairsWorldPress(t, world, settings.Regenerate)
	stairsWorldTicks(t, world, 179)

	after := world.LimbView(ctx)
	checkRoute(t, after.Invalid == "" && after.Attached == simulation.AllLimbs && after.Generation == before.Generation+1 && len(after.Objects) == 0, "exact saved proof did not allow retained regrowth and crumbling")
}

func TestBrassStairsAttemptChangePreservesLimbGeneration(t *testing.T) {
	for _, action := range []campaign.AttemptAction{campaign.AttemptReset, campaign.AttemptAbandon} {
		t.Run(string(action), func(t *testing.T) {
			world, _ := stairsReadyWorld(t)
			ctx := t.Context()
			before := world.LimbView(ctx)
			_, err := world.RequestLevelService(ctx, action, content.TaskDepositStairs)
			if err != nil {
				t.Fatal(err)
			}
			proposal, err := world.PrepareLevelService(ctx, campaign.Transition{CampaignID: string(routeCampaignID), Sequence: 1})
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, reflect.DeepEqual(before, world.LimbView(ctx)), "preparing an attempt change discarded proof")
			data := proposal.Data(ctx)

			err = world.AcknowledgeLevelService(ctx, simulation.ServiceAcknowledgment{Succeeded: true, CampaignID: data.CampaignID, Sequence: data.OperationSequence, Snapshot: proposal})
			if err != nil {
				t.Fatal(err)
			}

			after := world.LimbView(ctx)
			view, err := world.LevelView(ctx)
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, len(view.Evidence) == 0 && after.Generation == before.Generation && after.Attached == before.Attached && len(after.Objects) == 1 && after.Objects[0].Position != before.Objects[0].Position, "acknowledged attempt change lost the graft, advanced generation or retained its unsaved binding")
			checkRoute(t, !world.Objects(ctx)[0].Active && !world.Objects(ctx)[0].Latched, "discarded evidence kept the receiver closed")
		})
	}
}

func stairsReadyWorld(t *testing.T) (*simulation.World, campaign.Snapshot) {
	t.Helper()
	world, _, _, snapshot := stairsWorld(t, true)
	stairsWorldWalk(t, world, 310)
	stairsWorldPress(t, world, settings.RemoveLimb)
	stairsWorldTicks(t, world, 41)
	stairsWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
	stairsWorldTicks(t, world, 80)
	stairsWorldPress(t, world, settings.Jump)
	for range routeWaitLimit {
		body, _ := world.PlayerState(t.Context())
		if body.Bounds.X >= 480 {
			break
		}
		stairsWorldTick(t, world, simulation.PlayerCommand{Move: 1})
	}
	stairsWorldTicks(t, world, 100)
	stairsWorldWalk(t, world, 550)
	stairsWorldPress(t, world, settings.Interact)
	stairsWorldTicks(t, world, 35)
	checkRoute(t, world.ServiceView(t.Context()).Status == simulation.ServiceEvidenceReady, "authored switch did not produce continuity evidence")
	stairsWorldWalk(t, world, 760)
	stairsWorldPress(t, world, settings.Interact)
	stairsWorldTicks(t, world, 35)
	return world, snapshot
}
