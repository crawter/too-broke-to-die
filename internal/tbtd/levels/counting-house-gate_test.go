// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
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

func TestCountingHouseGateAuthoredContent(t *testing.T) {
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

	document := gateDocument(t, set)
	if document.Level.LoadGroup != "level-counting-house-gate" || len(document.Level.Sections) != 3 || len(document.Tasks) != 1 || document.Level.Boss != content.BossRook {
		t.Fatal("Counting House Gate is not the three-section Rook and Passage route")
	}
	for _, section := range document.Level.Sections {
		if len(section.Enemies) != 0 || (section.ID == "gate-arena" && len(section.Placements) != 0) {
			t.Fatal("another combatant or a noncombatant was placed in the arena")
		}
	}
	if document.Level.Exit.Checkpoint != content.CheckpointCountingHouseGate || document.Level.Exit.NextLevel != content.LevelSutureAnnex {
		t.Fatal("Act I does not end at its canonical checkpoint")
	}
	if len(document.Level.Sections[0].Pickups) != 1 || document.Level.Sections[0].Pickups[0].Kind != content.PickupMedical {
		t.Fatal("health is not provided before the arena")
	}
}

func TestCountingHouseGateRejectsMissingReceiptPrerequisites(t *testing.T) {
	fixture := newGateFixture(t)
	text, err := content.LoadEnglish(t.Context(), fixture.filesystem)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []content.PrerequisiteID{"t-freight-quay", "t-deposit-stairs", "t-witness-loft", "t-passage-pier"} {
		t.Run(string(id), func(t *testing.T) {
			set, loadErr := fixture.manifest.LevelData(t.Context())
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			set.Bosses[0].Prerequisites = slices.DeleteFunc(set.Bosses[0].Prerequisites, func(requirement content.Prerequisite) bool {
				return requirement.ID == id
			})

			validationErr := set.Validate(content.Incremental, text)

			if validationErr == nil {
				t.Fatal("Rook accepted an arena without one of the four saved-ticket prerequisites")
			}
		})
	}
}

func TestCountingHouseGateOfferInspectionAndRecovery(t *testing.T) {
	fixture := newGateFixture(t)
	route := fixture.route(t, fixture.before)
	route.Start(t.Context())
	tick := route.view.World.Tick
	route.Frame(t.Context(), session.FrameInput{Elapsed: 10 * routeTickInterval})
	_, skipErr := route.TryFrame(t.Context(), session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})

	units := route.ReadScenes(t.Context())

	if route.view.World.Tick != tick || !errors.Is(skipErr, session.InvalidAction) {
		t.Fatal("unrecorded offer was skippable or inspection advanced gameplay")
	}
	want := []session.TextView{
		{Text: "SETTLEMENT OFFER. The Concern will withdraw the claim and clear the reference in exchange for silence and immediate examination. Another witness must take Ansel through. Signature: blank."},
		{Speaker: "CHR-CLERK", Text: "If you sign, I can clear the reference before lunch."},
		{Speaker: "CHR-SOL", Text: "And the examination?"},
		{Speaker: "CHR-CLERK", Text: "They have a room ready. You'd have to go straight there."},
		{Speaker: "CHR-SOL", Text: "Who takes him through?"},
		{Speaker: "CHR-CLERK", Text: "He'll need another witness."},
		{Perceiver: "CHR-SOL", Text: "Sol returns the paper unsigned. At the arena doorway Rook blocks the lane; her pale left graft leg shows below her black oilskin. Ansel stays at the separate Passage entry."},
		{Speaker: "CHR-ROOK", Text: "I need one more collection this quarter. My left leg's already on the notice."},
		{Speaker: "CHR-SOL", Text: "There's no delivery order. It says hearing."},
		{Speaker: "CHR-ROOK", Text: "They'll count it if I bring you in. The Concern pays more for you than an ordinary debtor."},
		{Evidence: content.Evidence09, Text: "The settlement trades withdrawal of the claim for silence and examination. Sol returns it unsigned. Rook says the Concern pays more for Sol than for an ordinary debtor; the writ still says hearing, not delivery."},
	}
	if !slices.EqualFunc(units, want, func(a, b session.TextView) bool {
		return a.Text == b.Text && a.Speaker == b.Speaker && a.Perceiver == b.Perceiver && a.Evidence == b.Evidence
	}) {
		t.Fatalf("offer, refusal, bounty or K9 changed: %+v", units)
	}
	requests := route.store.Requests()
	route.Action(t.Context(), session.RereadObservation, string(content.ObservationCountingHouseGate))
	route.ReadScenes(t.Context())
	if route.store.Requests() != requests {
		t.Fatal("rereading the offer mutated progress")
	}
	route.Action(t.Context(), session.RecordObservation, string(content.ObservationCountingHouseGate))
	gateRejectWrites(t, route, 0, 4)
	route.Reply(t.Context(), SaveExactly)
	if !slices.Equal(route.store.Snapshot().Data(t.Context()).Observations[4].Evidence, []content.EvidenceID{content.Evidence09}) {
		t.Fatal("K9 was not recorded after the first eight evidence entries")
	}
	route = route.Restart(t.Context())
	if route.view.State != session.StateActive {
		t.Fatal("committed settlement replay was not skipped")
	}
	route.Action(t.Context(), session.RereadObservation, string(content.ObservationCountingHouseGate))
	if !route.view.Scene.CanSkip || !route.view.Scene.Replay {
		t.Fatal("saved offer is not rereadable and skippable")
	}
	route.Action(t.Context(), session.SkipLevelScene, "")
	route.Settle(t.Context())
	route.Press(t.Context(), settings.RemoveLimb)
	route.Wait(t.Context(), 41)
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	if route.view.Player.Health != 92 || route.view.Player.Limbs[0] {
		t.Fatal("safe offer landing did not retain limb removal")
	}
	route.Press(t.Context(), settings.Regenerate)
	route.Wait(t.Context(), 179)
	if route.view.Player.Limbs != [4]bool{true, true, true, true} {
		t.Fatal("reduced-limb player cannot recover before the arena")
	}
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Regenerate, Kind: session.Released}}})
	route.Walk(t.Context(), 360)
	route.Press(t.Context(), settings.Throw)
	route.Wait(t.Context(), 48)
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Throw, Kind: session.Released}}})
	if route.view.Player.Feces != 4 {
		t.Fatal("test did not spend a tally weight")
	}
	route.Settle(t.Context())
	route.Press(t.Context(), settings.Interact)
	route.Wait(t.Context(), 179)
	if route.view.Player.Feces != 5 {
		t.Fatal("pre-arena refill did not restore the five tally weights")
	}
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	medicalPicture := func(marker session.WorldMarker) bool {
		return marker.ID == "gate-medical" && marker.Kind == "pickup" && marker.Key == content.StateActive &&
			marker.Label != "" && marker.Bounds == (session.WorldRect{X: 450, Width: 24, Height: 32})
	}
	if !slices.ContainsFunc(route.view.World.Markers, medicalPicture) {
		t.Fatal("uncollected case was not published at its authored position")
	}

	route.Walk(t.Context(), 470)

	if route.view.Player.Health != 100 {
		t.Fatal("pre-arena medical pickup did not heal Sol")
	}
	if slices.ContainsFunc(route.view.World.Markers, func(marker session.WorldMarker) bool {
		return marker.ID == "gate-medical" && marker.Kind == "pickup"
	}) {
		t.Fatal("collected case remained visible")
	}
}

func TestCountingHouseGateVictoryPassageAndCheckpoint(t *testing.T) {
	fixture := newGateFixture(t)
	route := fixture.route(t, fixture.before)
	route.Start(t.Context())
	route.ReadScenes(t.Context())
	route.Action(t.Context(), session.RecordObservation, string(content.ObservationCountingHouseGate))
	route.Reply(t.Context(), SaveExactly)
	route.Walk(t.Context(), 700)
	route.Action(t.Context(), session.EnterLevelSection, "gate-arena")
	route.ReadScenes(t.Context())
	// Save the reached anchor for interrupted-victory recovery, but continue
	// directly from the offer into combat without restoring the world.
	route.Action(t.Context(), session.SaveCheckpoint, "gate-arena-start")
	route.Reply(t.Context(), SaveExactly)

	gateFight(t, route)

	if route.view.Save != session.SavePending || route.view.Boss.Health != 0 || len(route.store.Snapshot().Data(t.Context()).Defeated) != 0 || slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.Kind == "projectile" }) {
		t.Fatal("zero health did not stop combat with a private victory")
	}
	proposal := route.store.Last()
	tick := route.view.World.Tick
	route.Frame(t.Context(), session.FrameInput{Elapsed: 10 * routeTickInterval})
	if route.view.World.Tick != tick || gateMarker(t, route.view, "gate-arena-exit").Key != content.StateWaiting {
		t.Fatal("pending victory advanced combat or opened the exit")
	}
	gateRejectWrites(t, route, 0, 4)
	if gateMarker(t, route.view, "b-rook").Key != content.StatePending || gateMarker(t, route.view, "gate-arena-exit").Key != content.StateWaiting {
		t.Fatal("failed or mismatched victory released Rook's arena")
	}
	interrupted := route.Restart(t.Context())
	interrupted.ReadScenes(t.Context())
	if interrupted.view.Boss.Health != 120 || len(interrupted.store.Snapshot().Data(t.Context()).Defeated) != 0 {
		t.Fatal("an unacknowledged defeat survived restart")
	}
	route.Reply(t.Context(), SaveExactly)
	if !reflect.DeepEqual(proposal.Proposal.Data(t.Context()), route.store.Snapshot().Data(t.Context())) || !slices.Equal(route.store.Snapshot().Data(t.Context()).Defeated, []content.EncounterID{content.BossRook}) {
		t.Fatal("exact victory acknowledgment did not publish the proposed defeat")
	}
	if gateMarker(t, route.view, "b-rook").Key != content.StateDefeated || gateMarker(t, route.view, "gate-arena-exit").Key != content.StateSaved {
		t.Fatal("the exact saved defeat was not published to the arena and its exit")
	}
	restored := route.Restart(t.Context())
	restored.ReadScenes(t.Context())
	if restored.view.Boss.Health != 0 || gateMarker(t, restored.view, "b-rook").Key != content.StateDefeated {
		t.Fatal("committed Rook was not restored defeated")
	}
	route.Walk(t.Context(), 970)
	route.Action(t.Context(), session.EnterLevelSection, "gate-passage")
	units := route.ReadScenes(t.Context())
	if len(units) != 3 || units[1].Text != "Go, then. I can't catch you like this." || units[1].Speaker != "CHR-ROOK" || units[0].Perceiver != "CHR-SOL" {
		t.Fatal("winded Rook did not retain her writ and release Sol")
	}
	if gateMarker(t, route.view, "gate-ansel").Key != content.StateWaiting || route.view.Boss.ID != "" {
		t.Fatal("Ansel followed before acceptance or another encounter was inserted")
	}
	checkGateAftermath(t, route)
	gateAccept(t, route)
	gateEscort(t, route)
	gateReturnToTerminal(t, route)
	route.Hold(t.Context())
	route.Action(t.Context(), session.CertifyRequest, "")
	gateRejectWrites(t, route, 1, 4)
	if gateMarker(t, route.view, "gate-act-exit").Key != content.StateWaiting {
		t.Fatal("the Act I exit opened for an unacknowledged Passage")
	}
	route.Reply(t.Context(), SaveExactly)
	if gateMarker(t, route.view, "gate-act-exit").Key != content.StateSaved {
		t.Fatal("the saved Passage did not open the Act I exit")
	}
	if len(route.view.Progress.Receipts) != 5 || route.view.Progress.Receipts[4].Text != "PASSAGE CERTIFIED. Filing witness: Sol Varga. Pier Nine reference retained." || route.view.Progress.Active != "" {
		t.Fatal("saved Passage did not publicly name Sol or end the attempt")
	}
	route.Action(t.Context(), "resume", "")
	units = route.ReadScenes(t.Context())
	if len(units) != 5 || units[0].Text != "You could still settle it." || units[1].Text != "I know. Has he got somewhere to sleep?" || units[2].Text != "Here." {
		t.Fatal("Act I conversation or saved receipt is missing")
	}
	if gateMarker(t, route.view, "gate-ansel").Key != content.StateRefuge {
		t.Fatal("Ansel did not remain safe after certification")
	}
	route.Action(t.Context(), "resume", "")
	route.Walk(t.Context(), 270)
	gateCrossBlock(t, route, 430)
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "hazard-gate-passage-00").Key == content.StateTelegraph
	})
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "hazard-gate-passage-00").Key == content.StateWaiting
	})
	route.Walk(t.Context(), 980)
	for range 100 {
		if route.view.Save == session.SavePending {
			break
		}
		route.Step(t.Context(), motion(1))
	}
	if route.view.Save != session.SavePending || len(route.view.Progress.Checkpoints) != 4 {
		t.Fatal("Act I checkpoint was not proposed privately at the exit")
	}
	gateRejectWrites(t, route, 1, 5)
	route.Reply(t.Context(), SaveExactly)
	if route.view.Progress.Level != content.LevelSutureAnnex || route.view.Progress.Checkpoints[4].ID != content.CheckpointCountingHouseGate || !slices.Equal(route.store.Snapshot().Data(t.Context()).Defeated, []content.EncounterID{content.BossRook}) {
		t.Fatal("Act I did not publish its checkpoint without another encounter")
	}
	restarted := NewHarness(t.Context(), t, fixture.filesystem, route.store.Restart())
	restarted.Frame(t.Context(), session.FrameInput{})
	view := restarted.Reply(t.Context(), SaveExactly)
	if view.Progress.Level != content.LevelSutureAnnex || len(view.Progress.Receipts) != 5 || len(view.Progress.Checkpoints) != 5 {
		t.Fatal("Act I checkpoint or receipt was lost on title inspection")
	}
}

func TestCountingHouseGateAftermathRequiresCommittedVictory(t *testing.T) {
	ctx := t.Context()
	fixture := newGateFixture(t)
	set, err := fixture.manifest.LevelData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	document := gateDocument(t, set)
	defeated, err := fixture.owner.DefeatBoss(ctx, fixture.before, content.BossRook)
	if err != nil {
		t.Fatal(err)
	}
	atPassage, err := fixture.owner.Checkpoint(ctx, defeated, "gate-passage-start")
	if err != nil {
		t.Fatal(err)
	}
	route := fixture.route(t, atPassage)

	route.Start(ctx)
	route.ReadScenes(ctx)
	restored := route.Restart(ctx)
	restored.ReadScenes(ctx)

	incoming := 0
	for _, link := range document.Level.Links {
		if link.To != "gate-passage" {
			continue
		}
		incoming++
		checkRoute(t, slices.Contains(link.Prerequisites, content.Prerequisite{Kind: content.PrerequisiteBoss, ID: "b-rook"}), "post-fight section has an ungated entry")
		before, checkErr := fixture.owner.RequirementsMet(ctx, fixture.before, link.Prerequisites)
		if checkErr != nil {
			t.Fatal(checkErr)
		}
		after, checkErr := fixture.owner.RequirementsMet(ctx, defeated, link.Prerequisites)
		if checkErr != nil {
			t.Fatal(checkErr)
		}
		checkRoute(t, !before && after, "Passage entry does not distinguish unsaved and committed victory")
	}
	checkRoute(t, incoming > 0, "post-fight section has no incoming route")
	placementIndex := slices.IndexFunc(document.Level.Sections[2].Placements, func(placement content.ActorPlacement) bool { return placement.Actor == "gate-rook-winded" })
	checkRoute(t, placementIndex >= 0 && document.Level.Sections[2].Placements[placementIndex].State == content.PlacementPlaced, "post-fight Rook is not an ordinary placed actor")
	checkGateAftermath(t, route)
	checkGateAftermath(t, restored)
}

func checkGateAftermath(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	checkRoute(t, slices.Contains(route.store.Snapshot().Data(ctx).Defeated, content.BossRook), "post-fight presentation appeared without saved victory")
	actor := route.Entity(ctx, "gate-rook-winded")
	checkRoute(t, actor.Kind != "enemy" && actor.X == 250 && actor.Y == 0, "winded Rook is missing from the Passage landing")
	marker := gateMarker(t, route.view, "gate-rook-winded:object")
	checkRoute(t, marker.TextID == "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED" && marker.Bounds.Height == 48, "winded actor lacks its dedicated seated presentation")
	hook := gateMarker(t, route.view, "gate-rook-hook-resting:object")
	checkRoute(t, hook.TextID == "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING" && hook.Bounds.X+hook.Bounds.Width+48 < marker.Bounds.X && hook.Bounds.Y == 0, "resting hook is not separately placed out of Rook's reach")
}

func TestCountingHouseGateFollowingEndsWithAttempt(t *testing.T) {
	for _, action := range []session.MenuAction{"reset_request", "abandon_request"} {
		t.Run(string(action), func(t *testing.T) {
			fixture := newGateFixture(t)
			defeated, err := fixture.owner.DefeatBoss(t.Context(), fixture.before, content.BossRook)
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := fixture.owner.Checkpoint(t.Context(), defeated, "gate-passage-start")
			if err != nil {
				t.Fatal(err)
			}
			route := fixture.route(t, snapshot)
			route.Start(t.Context())
			route.ReadScenes(t.Context())
			gateAccept(t, route)
			gateLatch(t, route)
			route.Walk(t.Context(), 430)
			gateHold(t, route)
			if gateMarker(t, route.view, "gate-ansel").Key != content.StateFollowing {
				t.Fatal("accepted, latched Passage did not start following")
			}
			interrupted := route.Restart(t.Context())
			interrupted.ReadScenes(t.Context())
			if interrupted.view.Progress.Active != content.TaskPassageGate || gateMarker(t, interrupted.view, "gate-ansel").Key != content.StateWaiting {
				t.Fatal("following survived restoration of unfinished Passage work")
			}
			gateReturnToTerminal(t, route)
			route.Hold(t.Context())

			route.Action(t.Context(), action, string(content.TaskPassageGate))
			route.Action(t.Context(), "confirm", "")
			route.Reply(t.Context(), SaveExactly)

			if gateMarker(t, route.view, "gate-ansel").Key == content.StateFollowing || len(route.view.Progress.Receipts) != 4 {
				t.Fatal("following outlived its bound attempt or reset certified work")
			}
			if action == "abandon_request" && route.view.Progress.Active != "" {
				t.Fatal("abandonment retained an active Passage")
			}
		})
	}
}

func TestCountingHouseGateRookLockRelayAndThresholds(t *testing.T) {
	fixture := newGateFixture(t)
	snapshot, err := fixture.owner.Checkpoint(t.Context(), fixture.before, "gate-arena-start")
	if err != nil {
		t.Fatal(err)
	}
	world, err := simulation.NewLevelWorld(t.Context(), fixture.owner, fixture.manifest, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	gateWorldWalk(t, world, 700)
	gateWorldUntil(t, world, func(view simulation.BossView) bool { return view.Stage == simulation.BossTelegraph })
	gateWorldWalk(t, world, 700)
	before := world.Boss(t.Context()).Health

	gateWorldStrike(t, world)

	if world.Boss(t.Context()).Health != before {
		t.Fatal("a protected hook telegraph accepted damage")
	}
	gateWorldUntil(t, world, func(view simulation.BossView) bool { return !view.Protected })
	gateWorldWalk(t, world, 700)
	gateWorldStrike(t, world)
	gateWorldStrike(t, world)
	view := world.Boss(t.Context())
	if view.Health != 76 || view.Phase != 2 || view.Stage != simulation.BossTransition || len(view.LockedTargets) != 0 || len(view.Danger) != 0 || !view.Protected {
		t.Fatal("first threshold did not interrupt the current attack into a protected transition")
	}
	gateWorldWalk(t, world, 400)
	gateWorldUntil(t, world, func(view simulation.BossView) bool {
		return view.Stage == simulation.BossTelegraph && view.Remaining == 1
	})
	gateWorldTick(t, world, simulation.PlayerCommand{Move: 1})
	view = world.Boss(t.Context())
	_, state := world.Snapshot(t.Context()).Data(t.Context())
	if view.Stage != simulation.BossActive || len(view.LockedTargets) != 1 || view.LockedTargets[0].X != state.Player.Bounds.X+state.Player.Bounds.Width/2 {
		t.Fatal("thrown weight did not lock at the final post-movement telegraph position")
	}
	locked := slices.Clone(view.LockedTargets)
	for range 20 {
		gateWorldTick(t, world, simulation.PlayerCommand{Move: -1})
	}
	if !slices.Equal(world.Boss(t.Context()).LockedTargets, locked) || world.Boss(t.Context()).Attack.Behavior != content.BossThrownWeight {
		t.Fatal("released tally weight followed a moving target or selected the wrong behavior")
	}
	gateWorldWalk(t, world, 700)
	gateWorldUntil(t, world, func(view simulation.BossView) bool { return !view.Protected })
	gateWorldWalk(t, world, 700)
	gateWorldStrike(t, world)
	gateWorldStrike(t, world)
	view = world.Boss(t.Context())
	if view.Health != 32 || view.Phase != 3 || view.Stage != simulation.BossTransition || !view.Protected {
		t.Fatal("second threshold did not start the restraint transition")
	}
	gateWorldUntil(t, world, func(view simulation.BossView) bool { return view.Stage == simulation.BossTelegraph })
	for range 35 {
		gateWorldTick(t, world, simulation.PlayerCommand{Move: 1})
	}
	_, state = world.Snapshot(t.Context()).Data(t.Context())
	if state.Player.Bounds.X+state.Player.Bounds.Width > 740.001 || world.Boss(t.Context()).Barrier != content.BossRestraintBarrier {
		t.Fatal("live marked relay did not impose a physical restraint")
	}
	gateWorldWalk(t, world, 540)
	gateWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
	contact := false
	for range 54 {
		gateWorldTick(t, world, simulation.PlayerCommand{})
		contact = contact || slices.ContainsFunc(world.FecesView(t.Context()).Impacts, func(impact simulation.FecesImpact) bool {
			return impact.Target == "gate-relay" && impact.Kind == "source"
		})
	}
	if !contact || world.Boss(t.Context()).Relays[0].Health != 22 {
		t.Fatal("a tally weight missed the marked relay or cut it through distraction")
	}
	gateWorldUntil(t, world, func(view simulation.BossView) bool { return view.Stage == simulation.BossRecovery })
	if !world.Boss(t.Context()).Protected {
		t.Fatal("recovery exposed Rook with a live relay")
	}
	gateWorldWalk(t, world, 540)
	gateWorldStrike(t, world)
	if world.Boss(t.Context()).Protected || world.Boss(t.Context()).Barrier != "" || world.Boss(t.Context()).Relays[0].Health != 0 {
		t.Fatal("a physical target strike did not release the restraint and expose recovery")
	}
}

// gateFixture supplies only the preceding four synthetic levels, not replacements
// for this level or Rook. Prefix receipts are valid campaign setup, not claims
// that the earlier authored levels have been played by this route.
type gateFixture struct {
	filesystem fs.FS
	manifest   *content.Campaign
	owner      *campaign.Campaign
	before     campaign.Snapshot
}

func newGateFixture(t *testing.T) gateFixture {
	t.Helper()
	files := fstest.MapFS{}
	copyFile := func(source fs.FS, name string) {
		t.Helper()
		data, err := fs.ReadFile(source, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	for _, id := range []string{"lantern-quay", "brass-stairs", "tally-loft", "pier-nine"} {
		copyFile(contenttest.FS(), "content/data/levels/"+id+".json")
	}
	copyFile(contenttest.FS(), "content/catalogue/en/levels/lantern-quay.json")
	for _, name := range []string{"content/data/levels/counting-house-gate.json", "content/data/bosses/b-rook.json", "content/catalogue/en/levels/counting-house-gate.json"} {
		copyFile(os.DirFS("../../.."), name)
	}
	entries := make(map[string]content.TextEntry)
	for _, source := range []fs.FS{contenttest.FS(), os.DirFS("../../..")} {
		names, err := fs.Glob(source, "content/catalogue/en/*.json")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			data, readErr := fs.ReadFile(source, name)
			if readErr != nil {
				t.Fatal(readErr)
			}
			var document struct {
				Entries []content.TextEntry `json:"entries"`
			}
			if err = json.Unmarshal(data, &document); err != nil {
				t.Fatal(err)
			}
			for _, entry := range document.Entries {
				entries[entry.ID] = entry
			}
		}
	}
	keys := make([]string, 0, len(entries))
	for id := range entries {
		keys = append(keys, id)
	}
	slices.Sort(keys)
	ordered := make([]content.TextEntry, 0, len(keys))
	for _, id := range keys {
		ordered = append(ordered, entries[id])
	}
	data, err := json.Marshal(struct {
		SchemaVersion int                 `json:"schema_version"`
		Entries       []content.TextEntry `json:"entries"`
	}{SchemaVersion: 1, Entries: ordered})
	if err != nil {
		t.Fatal(err)
	}
	files["content/catalogue/en/shared.json"] = &fstest.MapFile{Data: data}
	set, err := content.LoadLevels(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Incremental, text); err != nil {
		t.Fatal(err)
	}
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot campaign.Snapshot
	for _, document := range set.Levels {
		if document.Level.ID == content.LevelCountingHouseGate {
			break
		}
		ready, checkErr := owner.RequirementsMet(t.Context(), snapshot, set.Bosses[0].Prerequisites)
		if checkErr != nil || ready {
			t.Fatalf("Rook became available before all four receipts: %v", checkErr)
		}
		for _, task := range document.Tasks {
			snapshot, err = owner.Accept(t.Context(), snapshot, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, _ := snapshot.ActiveAttempt()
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
			snapshot, _, err = owner.Apply(t.Context(), snapshot, event)
			if err != nil {
				t.Fatal(err)
			}
		}
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
		}
		snapshot, err = owner.ExitLevel(t.Context(), snapshot, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	ready, err := owner.RequirementsMet(t.Context(), snapshot, set.Bosses[0].Prerequisites)
	if err != nil || !ready {
		t.Fatalf("four receipts did not unlock Rook: %v", err)
	}
	if _, err = owner.Accept(t.Context(), snapshot, content.TaskPassageGate); !errors.Is(err, campaign.ErrBlocked) {
		t.Fatalf("post-boss Passage was available before committed victory: %v", err)
	}
	return gateFixture{filesystem: files, manifest: manifest, owner: owner, before: snapshot}
}

func (fixture gateFixture) route(t *testing.T, snapshot campaign.Snapshot) *Harness {
	t.Helper()
	store := NewMemoryStore(t.Context())
	store.snapshot, store.digest = snapshot, snapshotDigest(t.Context(), snapshot)
	return NewHarness(t.Context(), t, fixture.filesystem, store)
}

func gateDocument(t *testing.T, set *content.LevelSet) content.LevelDocument {
	t.Helper()
	for _, document := range set.Levels {
		if document.Level.ID == content.LevelCountingHouseGate {
			return document
		}
	}
	t.Fatal("Counting House Gate was not discovered")
	return content.LevelDocument{}
}

func gateMarker(t *testing.T, view session.FrameViewData, id string) session.WorldMarker {
	t.Helper()
	for _, marker := range view.World.Markers {
		if marker.ID == id {
			return marker
		}
	}
	t.Fatalf("missing Counting House marker %s", id)
	return session.WorldMarker{}
}

func gateUntil(t *testing.T, route *Harness, reached func(session.FrameViewData) bool) {
	t.Helper()
	for range 2400 {
		if reached(route.view) {
			return
		}
		route.Step(t.Context(), motion(0))
	}
	t.Fatal("Counting House route did not reach its bounded condition")
}

func gateHold(t *testing.T, route *Harness) {
	t.Helper()
	route.Settle(t.Context())
	route.Press(t.Context(), settings.Interact)
	route.Wait(t.Context(), 35)
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
}

func gateRejectWrites(t *testing.T, route *Harness, defeats, receipts int) {
	t.Helper()
	original := route.store.Last()
	committed := route.view.Progress
	for _, outcome := range []SaveOutcome{FailSave, MismatchSave} {
		route.Reply(t.Context(), outcome)
		if route.view.State != session.StateError || len(route.store.Snapshot().Data(t.Context()).Defeated) != defeats || len(route.view.Progress.Receipts) != receipts || !reflect.DeepEqual(committed, route.view.Progress) {
			t.Fatal("failed or mismatched save published proposed progress")
		}
		route.Retry(t.Context())
		if !reflect.DeepEqual(original, route.store.Last()) {
			t.Fatal("retry changed the exact proposed snapshot")
		}
	}
}

func gateFight(t *testing.T, route *Harness) {
	t.Helper()
	route.Walk(t.Context(), 700)
	for phase := 1; phase <= 2; phase++ {
		gateUntil(t, route, func(view session.FrameViewData) bool { return !view.Boss.Protected })
		if route.view.Boss.Phase != phase {
			t.Fatal("Rook skipped a learned phase")
		}
		route.Walk(t.Context(), 700)
		gateStrike(t, route)
		gateStrike(t, route)
		if route.view.Boss.Phase != phase+1 || !route.view.Boss.Protected {
			t.Fatal("health threshold did not interrupt recovery with a protected transition")
		}
	}
	route.Walk(t.Context(), 540)
	// The third phase starts with a 60-tick transition, a 144-tick warning
	// and a 36-tick hook sweep. Waiting here leaves the relay in reach.
	route.Wait(t.Context(), 241)
	if !route.view.Boss.Protected {
		t.Fatal("live relay did not guard recovery")
	}
	route.Walk(t.Context(), 540)
	gateStrike(t, route)
	gateUntil(t, route, func(view session.FrameViewData) bool { return !view.Boss.Protected })
	route.Walk(t.Context(), 700)
	gateStrike(t, route)
	// The final hit can begin saving on any active tick; do not advance the
	// stopped world just to finish an arbitrary test wait.
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: 1})
	input.Edges = []session.ActionEdge{{Action: settings.Melee, Kind: session.Released}, {Action: settings.Melee, Kind: session.Pressed}}
	route.Step(t.Context(), input)
	for range 55 {
		if route.view.Save == session.SavePending {
			route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Melee, Kind: session.Released}}})
			return
		}
		route.Step(t.Context(), motion(0))
	}
	t.Fatal("final exposed strike did not propose Rook's victory")
}

func gateStrike(t *testing.T, route *Harness) {
	t.Helper()
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: 1})
	input.Edges = []session.ActionEdge{{Action: settings.Melee, Kind: session.Released}, {Action: settings.Melee, Kind: session.Pressed}}
	route.Step(t.Context(), input)
	route.Wait(t.Context(), 54)
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Melee, Kind: session.Released}}})
}

func gateAccept(t *testing.T, route *Harness) {
	t.Helper()
	route.Walk(t.Context(), 80)
	route.Hold(t.Context())
	route.Action(t.Context(), "accept_request", string(content.TaskPassageGate))
	if route.view.Progress.Active != "" || gateMarker(t, route.view, "gate-ansel").Key != content.StateWaiting {
		t.Fatal("Ansel followed a proposed acceptance")
	}
	route.Reply(t.Context(), SaveExactly)
	route.Action(t.Context(), "resume", "")
}

func gateLatch(t *testing.T, route *Harness) {
	t.Helper()
	route.Walk(t.Context(), 280)
	gateCrossBlock(t, route, 370)
	route.Walk(t.Context(), 430)
	gateHold(t, route)
	if gateMarker(t, route.view, "gate-ansel").Key != content.StateWaiting || route.view.Player.RejectionCode != "latch_gate_before_following" {
		t.Fatal("Ansel followed before the attempt's separate grille was latched")
	}
	route.Walk(t.Context(), 370)
	gateHold(t, route)
	if route.view.Player.RejectionCode != "" {
		t.Fatalf("spare block did not permit the grille latch: %s", route.view.Player.RejectionCode)
	}
}

func gateEscort(t *testing.T, route *Harness) {
	t.Helper()
	gateLatch(t, route)
	route.Walk(t.Context(), 430)
	gateHold(t, route)
	if gateMarker(t, route.view, "gate-ansel").Key != content.StateFollowing {
		t.Fatal("Ansel did not follow the accepted, latched Passage")
	}
	route.Walk(t.Context(), 520)
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "gate-ansel").Key == content.StateWaiting
	})
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "hazard-gate-passage-00").Key == content.StateTelegraph
	})
	gateHold(t, route)
	if gateMarker(t, route.view, "gate-ansel").Key != content.StateWaiting {
		t.Fatal("Ansel left the dry wait during the hazard warning")
	}
	gateUntil(t, route, func(view session.FrameViewData) bool {
		return gateMarker(t, view, "hazard-gate-passage-00").Key == content.StateWaiting
	})
	gateHold(t, route)
	gateUntil(t, route, func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
	if gateMarker(t, route.view, "gate-ansel").Key != content.StateRefuge || route.view.Progress.Active != content.TaskPassageGate || len(route.view.Progress.Receipts) != 4 {
		t.Fatal("safe-window crossing did not reach refuge with private evidence")
	}
}

func gateCrossBlock(t *testing.T, route *Harness, x float64) {
	t.Helper()
	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(t.Context(), input)
	route.Walk(t.Context(), x)
	route.Settle(t.Context())
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}}})
}

func gateReturnToTerminal(t *testing.T, route *Harness) {
	t.Helper()
	route.Walk(t.Context(), 380)
	input := motion(-1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(t.Context(), input)
	route.Walk(t.Context(), 80)
	route.Settle(t.Context())
	route.Frame(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}}})
}

func gateWorldTick(t *testing.T, world *simulation.World, input simulation.PlayerCommand) {
	t.Helper()
	_, state := world.Snapshot(t.Context()).Data(t.Context())
	body := state.Player.Bounds
	command := simulation.ObjectCommand{Feces: simulation.FecesCommand{Limb: simulation.LimbCommand{Combat: simulation.CombatCommand{Player: input, Visible: simulation.Rect{X: body.X - 640, Y: body.Y - 360, Width: 1280, Height: 720}}}}}
	if err := world.StepBoss(t.Context(), command); err != nil {
		t.Fatal(err)
	}
}

func gateWorldUntil(t *testing.T, world *simulation.World, reached func(simulation.BossView) bool) {
	t.Helper()
	for range 2400 {
		if reached(world.Boss(t.Context())) {
			return
		}
		gateWorldTick(t, world, simulation.PlayerCommand{})
	}
	t.Fatalf("Rook did not reach the expected stage: %+v", world.Boss(t.Context()))
}

func gateWorldWalk(t *testing.T, world *simulation.World, x float64) {
	t.Helper()
	for range 1200 {
		_, state := world.Snapshot(t.Context()).Data(t.Context())
		difference := x - state.Player.Bounds.X - state.Player.Bounds.Width/2
		if math.Abs(difference) <= 3 {
			gateWorldTick(t, world, simulation.PlayerCommand{})
			return
		}
		gateWorldTick(t, world, simulation.PlayerCommand{Move: math.Copysign(1, difference)})
	}
	t.Fatal("Rook route movement did not reach its position")
}

func gateWorldStrike(t *testing.T, world *simulation.World) {
	t.Helper()
	gateWorldTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Melee}, {Action: settings.Melee, Pressed: true}}})
	for range 54 {
		gateWorldTick(t, world, simulation.PlayerCommand{})
	}
}
