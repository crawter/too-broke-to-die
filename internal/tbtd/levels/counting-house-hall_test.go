// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestCountingHouseHallAuthoredData(t *testing.T) {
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
	index := slices.IndexFunc(set.Levels, func(document content.LevelDocument) bool {
		return document.Level.ID == content.LevelCountingHouseHall
	})
	if index < 0 {
		t.Fatal("Counting House Hall was not directory-discovered")
	}
	document := set.Levels[index]
	set.Levels, set.Bosses = []content.LevelDocument{document}, nil

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		t.Fatal(err)
	}

	checkRoute(t, document.Level.LoadGroup == "level-counting-house-hall" && len(document.Level.Sections) == 3, "hall route or load group changed")
	checkRoute(t, len(document.Tasks) == 0 && len(document.Level.TaskIDs) == 0 && document.Level.Boss == "", "hall invented a service ticket or second Rook encounter")
	checkRoute(t, len(document.Observations) == 1, "hall does not own one inspection")
	checkRoute(t, slices.Equal(document.Observations[0].Evidence, []content.EvidenceID{content.Evidence14}), "hall does not own exactly K14")
	checkRoute(t, len(document.Level.Sections[0].Enemies) == 1 && len(document.Level.Sections[1].Enemies) == 0 && len(document.Level.Sections[2].Enemies) == 0, "patrol is not separated from the interview and inspection")
}

func TestCountingHouseHallRoute(t *testing.T) {
	ctx := t.Context()
	route := newHallRoute(t)
	route.Start(ctx)
	before := route.store.Snapshot().Data(ctx)

	playHallOffice(t, route)
	playHallInterview(t, route)
	readHallDispatch(t, route)
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	checkRoute(t, route.view.Player.Health == 100, "public witness route did not avoid the lower patrol")
	checkRoute(t, route.store.Requests() == 1, "office or interview invented a durable service operation")
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationCountingHouseHall))
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 7 && units[6].Evidence == content.Evidence14 && route.store.Requests() == requests, "unsaved K14 could not be reread without writing")
	walkHallExit(t, route)
	exit := route.store.Last()
	proposal := exit.Proposal.Data(ctx)
	checkRoute(t, proposal.Level == content.LevelVault && proposal.Anchor == "vault-start" && len(proposal.Observations) == 8 && len(proposal.Checkpoints) == 8, "exit did not propose evidence, checkpoint and archive destination atomically")
	checkRoute(t, proposal.Observations[7].ID == content.ObservationCountingHouseHall && slices.Equal(proposal.Observations[7].Evidence, []content.EvidenceID{content.Evidence14}) && proposal.Checkpoints[7].ID == content.CheckpointCountingHouseHall, "exit proposal lost canonical evidence or checkpoint")
	checkRoute(t, proposal.Observations[6].Evidence[1] == content.Evidence13, "K14 did not follow the pumps evidence")
	checkRoute(t, reflect.DeepEqual(before, route.store.Snapshot().Data(ctx)), "pending exit leaked into installed progress")
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick && slices.Contains(route.view.StateKeys, content.StatePending), "pending exit advanced gameplay")
	pendingRestart := route.Restart(ctx)
	checkHallProgress(t, pendingRestart.view, 7, 7, content.LevelCountingHouseHall)
	checkRoute(t, pendingRestart.view.Scene.ID == "hall-double-pledge", "unacknowledged exit survived an interrupted write")
	route.Reply(ctx, FailSave)
	checkRoute(t, route.view.State == session.StateError && route.view.Save == session.SaveError, "failed exit did not offer save recovery")
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	interrupted := route.Restart(ctx)
	checkRoute(t, interrupted.view.Scene.ID == "hall-double-pledge", "interrupted exit did not restore the last committed hall entrance")
	playHallOffice(t, interrupted)
	playHallInterview(t, interrupted)
	readHallDispatch(t, interrupted)
	walkHallExit(t, interrupted)
	interrupted.Reply(ctx, SaveExactly)
	checkHallProgress(t, interrupted.view, 8, 8, content.LevelVault)

	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(exit, route.store.Last()), "failed exit retry changed its immutable request")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict, "acknowledgment of another snapshot published the exit")
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	route.Retry(ctx)
	route.Reply(ctx, SaveExactly)
	checkHallProgress(t, route.view, 8, 8, content.LevelVault)
	checkRoute(t, route.view.Save == session.SaveConfirmed && route.view.Progress.Anchor == "vault-start", "exact acknowledgment lost the saved archive destination")
	restarted := route.Restart(ctx)
	checkHallProgress(t, restarted.view, 8, 8, content.LevelVault)
	requests = restarted.store.Requests()
	restarted.Action(ctx, session.RecordObservation, string(content.ObservationCountingHouseHall))
	restarted.Action(ctx, session.RereadObservation, string(content.ObservationCountingHouseHall))
	checkRoute(t, restarted.view.Scene.CanSkip && restarted.view.Scene.Replay, "committed K14 is not replay-skippable after restart")
	restarted.Action(ctx, session.SkipLevelScene, "")
	checkRoute(t, restarted.store.Requests() == requests && restarted.view.State == session.StateActive, "recorded replay or identical observation duplicated progress")
}

func TestCountingHouseHallInterruptedAcknowledgment(t *testing.T) {
	ctx := t.Context()
	route := newHallRoute(t)
	route.Start(ctx)
	playHallOffice(t, route)
	playHallInterview(t, route)
	readHallDispatch(t, route)
	walkHallExit(t, route)

	// Storage installs the exact proposal, but the session never polls its reply.
	if err := route.store.Reply(ctx, SaveExactly); err != nil {
		t.Fatal(err)
	}

	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	restarted := route.Restart(ctx)
	checkHallProgress(t, restarted.view, 8, 8, content.LevelVault)
	requests := restarted.store.Requests()
	restarted.Action(ctx, session.RecordObservation, string(content.ObservationCountingHouseHall))
	checkRoute(t, restarted.store.Requests() == requests, "lost acknowledgment caused duplicate evidence on restart")
}

func TestCountingHouseHallCheckpointAndObservationRecovery(t *testing.T) {
	ctx := t.Context()
	route := newHallRoute(t)
	route.Start(ctx)
	playHallOffice(t, route)
	playHallInterview(t, route)
	readHallDispatch(t, route)

	route.Action(ctx, session.SaveCheckpoint, "hall-stair")
	checkpoint := route.store.Last()
	route.Reply(ctx, FailSave)
	interrupted := route.Restart(ctx)
	checkRoute(t, interrupted.view.Progress.Anchor == "hall-start" && interrupted.view.Scene.ID == "hall-double-pledge", "failed local checkpoint survived restart")
	route.Retry(ctx)
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict && route.view.Progress.Anchor == "hall-start", "mismatched acknowledgment advanced the safe anchor")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(checkpoint, route.store.Last()), "checkpoint retry changed its proposal")
	route.Reply(ctx, SaveExactly)
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	checkRoute(t, route.view.Progress.Anchor == "hall-stair", "local checkpoint did not commit the reached anchor")
	route = route.Restart(ctx)
	checkRoute(t, route.view.Scene.ID == "hall-refused-dispatch" && !route.view.Scene.CanSkip, "unrecorded K14 disappeared at the restored stair checkpoint")
	readHallDispatch(t, route)
	route.Action(ctx, session.RecordObservation, string(content.ObservationCountingHouseHall))
	observation := route.store.Last()
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	route.Reply(ctx, FailSave)
	interrupted = route.Restart(ctx)
	checkRoute(t, interrupted.view.Scene.ID == "hall-refused-dispatch" && !interrupted.view.Scene.CanSkip, "failed observation became recorded after restart")
	checkHallProgress(t, interrupted.view, 7, 7, content.LevelCountingHouseHall)
	route.Retry(ctx)
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.Error == session.StorageConflict, "mismatched observation acknowledgment was accepted")
	checkHallProgress(t, route.view, 7, 7, content.LevelCountingHouseHall)
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(observation, route.store.Last()), "observation retry changed its proposal")
	route.Reply(ctx, SaveExactly)
	checkHallProgress(t, route.view, 8, 7, content.LevelCountingHouseHall)
	route = route.Restart(ctx)
	checkRoute(t, route.view.State == session.StateActive && route.view.Scene.ID == "", "recorded evidence was forced to replay at the checkpoint")
	requests := route.store.Requests()
	route.Action(ctx, session.RereadObservation, string(content.ObservationCountingHouseHall))
	checkRoute(t, route.view.Scene.CanSkip && route.view.Scene.Replay, "saved dispatch cannot be reread or skipped")
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 7 && units[6].Evidence == content.Evidence14, "restart lost the dispatch document or K14")
	route.Action(ctx, session.RecordObservation, string(content.ObservationCountingHouseHall))
	checkRoute(t, route.store.Requests() == requests, "identical K14 created another save")
	walkHallExit(t, route)
	route.Reply(ctx, SaveExactly)

	checkHallProgress(t, route.view, 8, 8, content.LevelVault)
	checkRoute(t, route.view.Progress.Observations[7].ID == content.ObservationCountingHouseHall, "exit duplicated a previously recorded observation")
}

func TestCountingHouseHallReducedLimbRoute(t *testing.T) {
	ctx := t.Context()
	route := newHallRoute(t)
	route.Start(ctx)
	route.ReadScenes(ctx)
	route.Settle(ctx)
	for _, socket := range []settings.Action{settings.SelectLeftLeg, settings.SelectRightLeg} {
		route.Press(ctx, socket)
		route.Press(ctx, settings.RemoveLimb)
		route.Wait(ctx, 41)
		route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	}
	checkRoute(t, !route.view.Player.Limbs[2] && !route.view.Player.Limbs[3] && route.view.Player.Health == 84, "safe hall removal did not retain the limb channels and health cost")

	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "hall-interview")
	checkRoute(t, route.view.Scene.ID == "hall-current-number", "legless public route did not reach Hale without a required jump")
	route.ReadScenes(ctx)
	route.Settle(ctx)
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && route.view.Player.Health == 84, "safe interview recovery failed or the patrol hit the upper route")
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "hall-dispatch")
	readHallDispatch(t, route)
	walkHallExit(t, route)
	route.Reply(ctx, SaveExactly)

	checkHallProgress(t, route.view, 8, 8, content.LevelVault)
}

func TestCountingHouseHallStaffLaneReturn(t *testing.T) {
	for _, test := range []struct {
		name       string
		sockets    []settings.Action
		indexes    []int
		regenerate bool
		limbs      [4]bool
		health     int
	}{
		{name: "two legs", limbs: [4]bool{true, true, true, true}, health: 100},
		{name: "one leg", sockets: []settings.Action{settings.SelectLeftLeg}, indexes: []int{2}, limbs: [4]bool{true, true, false, true}, health: 92},
		{name: "no legs recover first", sockets: []settings.Action{settings.SelectLeftLeg, settings.SelectRightLeg}, indexes: []int{2, 3}, regenerate: true, limbs: [4]bool{true, true, true, true}, health: 84},
		{name: "no arms recover first", sockets: []settings.Action{settings.SelectLeftArm, settings.SelectRightArm}, indexes: []int{0, 1}, regenerate: true, limbs: [4]bool{true, true, true, true}, health: 84},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			route := newHallRoute(t)
			route.Start(ctx)
			route.ReadScenes(ctx)
			for i, socket := range test.sockets {
				loftRemove(t, route, socket, test.indexes[i])
			}
			before := route.store.Snapshot().Data(ctx)
			requests := route.store.Requests()

			returned := returnFromHallStaffLane(t, route, test.regenerate)
			route.Walk(ctx, 700)
			route.Action(ctx, session.EnterLevelSection, "hall-interview")

			checkRoute(t, returned.Player.Limbs == test.limbs && returned.Player.Health == test.health, "staff-lane return changed the body or exposed safe recovery to the patrol")
			checkRoute(t, reflect.DeepEqual(before, route.store.Snapshot().Data(ctx)) && route.store.Requests() == requests, "staff-lane recovery lost committed evidence or invented a ticket")
			checkRoute(t, route.view.Scene.ID == "hall-current-number", "return route cannot reach Hale's interview")
		})
	}
}

func returnFromHallStaffLane(t *testing.T, route *Harness, regenerate bool) session.FrameViewData {
	t.Helper()
	ctx := t.Context()
	for range 2 {
		input := motion(0)
		input.Values[2].Y = 1
		input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
		route.Step(ctx, input)
		route.Settle(ctx)
	}
	checkRoute(t, route.Entity(ctx, "player").Y == 0, "drop-through did not reach the staff-lane floor")
	if regenerate {
		route.Action(ctx, session.RecoverLimbs, "hall-return")
		route.Press(ctx, settings.Regenerate)
		route.Wait(ctx, 179)
		checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && len(stairsLoose(route.view)) == 0, "staff-lane landing cannot recover the reduced body")
	}

	route.Press(ctx, settings.Jump)
	route.Settle(ctx)
	checkRoute(t, route.Entity(ctx, "player").Y == 76, "staff lane has no reachable return slat")
	route.Press(ctx, settings.Jump)
	route.Settle(ctx)

	checkRoute(t, route.Entity(ctx, "player").Y == 148, "return slat does not lead back to the public walkway")
	return route.view
}

func playHallOffice(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 6 && units[1].Text == "Same collar, same loan. This second entry's a duplicate." && units[2].Speaker == "CHR-CUSTOMER" && units[3].Text == "One pledge. Keep this copy.", "ordinary office did not resolve the customer's double pledge")
	checkRoute(t, units[5].Kind == content.UnitDocument && units[5].Text == "VARGA — The chief notary will see you now. Bring your current number. Use the public walkway to the far door.", "Hale's summons did not admit Sol")
	route.Walk(ctx, 700)
	checkRoute(t, route.Entity(ctx, "player").Y == 148 && route.Entity(ctx, "hall-patrol").Y == 0, "public walkway did not bypass the ordinary lower patrol")
	route.Action(ctx, session.EnterLevelSection, "hall-interview")
}

func playHallInterview(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	units := route.ReadScenes(ctx)
	want := []session.TextView{
		{Text: "Your number is still current. Is the signature yours?", Speaker: "CHR-HALE"},
		{Text: "Yes. Did your office have the occupancy annex?", Speaker: "CHR-SOL"},
		{Text: "We received a clinical-use flag.", Speaker: "CHR-HALE"},
		{Text: "And the clearance said empty.", Speaker: "CHR-SOL"},
		{Text: "You signed it. I can't correct that for you.", Speaker: "CHR-HALE"},
		{Text: "I want the original annex.", Speaker: "CHR-SOL"},
		{Text: "Archive. Give the clerk the accession number.", Speaker: "CHR-HALE"},
	}
	checkRoute(t, len(units) == 10 && slices.EqualFunc(units[:7], want, sameSpokenText), "Hale's interview changed wording, order or speaker")
	checkRoute(t, units[7].Kind == content.UnitCaption && units[7].Perceiver == "CHR-SOL" && units[7].Text == "Hale slides the settlement across his desk to Sol.", "settlement was not offered across the desk")
	checkRoute(t, units[8].Kind == content.UnitDocument && units[8].Text == "SETTLEMENT OFFER. Withdrawal of the claim in exchange for silence and examination. Sol leaves the paper unsigned on Hale's desk." && units[9].Text == "Sol leaves the settlement where it lies and takes the way to the archive stair.", "Sol did not leave the settlement unsigned")
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "hall-dispatch")
}

func readHallDispatch(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.ID == "hall-refused-dispatch" && route.view.Scene.Paused && !route.view.Scene.CanSkip, "unrecorded dispatch did not open safe inspection")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick, "dispatch inspection advanced gameplay time")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})
	checkRoute(t, errors.Is(err, session.InvalidAction), "unrecorded dispatch could be skipped")
	units := route.ReadScenes(ctx)
	checkRoute(t, len(units) == 7, "dispatch lost a playable scene unit")
	checkRoute(t, units[1].Kind == content.UnitDocument && units[1].Text == "ORIGINAL WRIT: appearance at a hearing. CURRENT DISPATCH: transport to the Concern clinic. Rook compares the destination with the authority in the writ. REFUSED — return dispatch; refusal logged. The ordinary witness route remains available.", "current dispatch was not compared with the original writ")
	checkRoute(t, slices.EqualFunc(units[2:5], []session.TextView{
		{Text: "This doesn't authorize transport to your clinic. Who signed the change?", Speaker: "CHR-ROOK"},
		{Text: "Came through the Concern.", Speaker: "CHR-GUARD"},
		{Text: "Send it back. I'm logging it as refused.", Speaker: "CHR-ROOK"},
	}, sameSpokenText), "Rook's refusal changed wording, order or speaker")
	checkRoute(t, units[5].Kind == content.UnitCaption && units[5].Perceiver == "CHR-SOL" && units[5].Text == "Rook returns the clinic dispatch to the guard and logs her refusal. The guard stands aside from the ordinary witness route. Sol can reach the archive without accepting the settlement.", "refusal did not open the ordinary witness route")
	checkRoute(t, units[6].Evidence == content.Evidence14 && units[6].Text == "Hale acknowledges that his office received the occupancy annex, which he calls a clinical-use flag. He directs Sol to the archive with the accession number. Beside the stair, Rook finds clinic transport in the current dispatch but no authority for it in the original writ, and logs the dispatch as refused. The original annex still needs inspection.", "K14 lost its readable evidence or exceeded the disclosure limit")
	checkRoute(t, route.Entity(ctx, "hall-rook").Kind != "enemy" && route.Entity(ctx, "hall-dispatch-guard").Kind != "enemy", "dispatch refusal became another encounter")
}

func walkHallExit(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	for range routeWaitLimit {
		if route.view.Save == session.SavePending {
			checkRoute(t, route.view.State == session.StateSaving, "exit did not stop for its checkpoint")
			return
		}
		route.Step(ctx, motion(1))
	}
	t.Fatal("ordinary witness route did not reach the hall exit")
}

func checkHallProgress(t *testing.T, view session.FrameViewData, observations, checkpoints int, level content.LocationID) {
	t.Helper()
	checkRoute(t, len(view.Progress.Receipts) == 6 && len(view.Progress.Observations) == observations && len(view.Progress.Checkpoints) == checkpoints && view.Progress.Level == level && view.Progress.Active == "", "hall published unexpected progress or invented a service receipt")
}

// newHallRoute uses synthetic predecessor progress only to enter the authored
// hall. All hall movement, scenes and writes use the real session boundary;
// these routes establish no human playthrough or visual qualification.
func newHallRoute(t *testing.T) *Harness {
	t.Helper()
	ctx := t.Context()
	filesystem := hallRouteFiles(t)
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
	var snapshot campaign.Snapshot
	for _, document := range set.Levels {
		if document.Level.ID == content.LevelCountingHouseHall {
			break
		}
		if document.Level.Boss != "" {
			snapshot, err = owner.DefeatBoss(ctx, snapshot, document.Level.Boss)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, task := range document.Tasks {
			snapshot, err = owner.Accept(ctx, snapshot, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, exists := snapshot.ActiveAttempt()
			if !exists {
				t.Fatal("predecessor ticket was not accepted")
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
			snapshot, _, err = owner.Apply(ctx, snapshot, event)
			if err != nil {
				t.Fatal(err)
			}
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
	return NewHarness(ctx, t, filesystem, store)
}

func hallRouteFiles(t *testing.T) fs.FS {
	t.Helper()
	files := fstest.MapFS{}
	fixture := contenttest.FS()
	err := fs.WalkDir(fixture, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, readErr := fs.ReadFile(fixture, name)
		if readErr != nil {
			return readErr
		}
		files[name] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	set, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, document := range set.Levels {
		data, marshalErr := json.Marshal(document)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		files[path.Join("content/data/levels", string(document.Level.ID)+".json")] = &fstest.MapFile{Data: data}
	}
	repository := os.DirFS("../../..")
	for _, name := range []string{"content/data/levels/counting-house-hall.json", "content/catalogue/en/levels/counting-house-hall.json"} {
		data, readErr := fs.ReadFile(repository, name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	entries := make(map[string]content.TextEntry)
	for _, filesystem := range []fs.FS{fixture, repository} {
		names, globErr := fs.Glob(filesystem, "content/catalogue/en/*.json")
		if globErr != nil {
			t.Fatal(globErr)
		}
		for _, name := range names {
			data, readErr := fs.ReadFile(filesystem, name)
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
	for key := range entries {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	ordered := make([]content.TextEntry, 0, len(keys))
	for _, key := range keys {
		ordered = append(ordered, entries[key])
	}
	data, err := json.Marshal(struct {
		SchemaVersion int                 `json:"schema_version"`
		Entries       []content.TextEntry `json:"entries"`
	}{SchemaVersion: 1, Entries: ordered})
	if err != nil {
		t.Fatal(err)
	}
	files["content/catalogue/en/shared.json"] = &fstest.MapFile{Data: data}
	return files
}
