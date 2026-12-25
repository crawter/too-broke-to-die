// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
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
	"too-broke-to-die/internal/tbtd/simulation"
)

var _ content.TextResolver = closingSealMissingText{}

const closingSealReceipt = "DISPUTE REGISTERED. Pier Nine transfer stayed pending inquiry. Prior clearance retained. Filing witness: Sol Varga. Licence review referred. Duplicate issued to the cooperative."

// closingSealFixture supplies synthetic preceding levels, not an alleged full
// campaign playthrough. Only Closing Seal and its boss use shipped level data.
type closingSealFixture struct {
	files    fstest.MapFS
	set      *content.LevelSet
	text     *content.Text
	manifest *content.Campaign
	owner    *campaign.Campaign
	before   campaign.Snapshot
}

func newClosingSealFixture(t *testing.T) *closingSealFixture {
	t.Helper()
	ctx := t.Context()
	repository := os.DirFS("../../..")
	authored, err := content.LoadLevels(ctx, repository)
	if err != nil {
		t.Fatal(err)
	}
	set, err := contenttest.Complete(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var foundLevel, foundBoss bool
	for _, document := range authored.Levels {
		if document.Level.ID == content.LevelClosingSeal {
			set.Levels[len(set.Levels)-1] = document
			foundLevel = true
		}
	}
	for _, boss := range authored.Bosses {
		if boss.ID == content.BossInterlock {
			for i := range set.Bosses {
				if set.Bosses[i].ID == content.BossInterlock {
					set.Bosses[i] = boss
					foundBoss = true
				}
			}
		}
	}
	if !foundLevel || !foundBoss {
		t.Fatal("Closing Seal and its equipment encounter must be directory-discovered")
	}
	files := fstest.MapFS{}
	for _, document := range set.Levels {
		closingSealJSON(t, files, path.Join("content/data/levels", string(document.Level.ID)+".json"), document)
	}
	for _, boss := range set.Bosses {
		closingSealJSON(t, files, path.Join("content/data/bosses", string(boss.ID)+".json"), boss)
	}
	entries, err := contenttest.Texts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := fs.Glob(repository, "content/catalogue/en/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(shared, "content/catalogue/en/levels/closing-seal.json") {
		data, readErr := fs.ReadFile(repository, name)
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
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	ordered := make([]content.TextEntry, 0, len(keys))
	for _, key := range keys {
		ordered = append(ordered, entries[key])
	}
	closingSealJSON(t, files, "content/catalogue/en/shared.json", struct {
		SchemaVersion int                 `json:"schema_version"`
		Entries       []content.TextEntry `json:"entries"`
	}{SchemaVersion: 1, Entries: ordered})
	text, err := content.LoadEnglish(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Complete, text); err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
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
	fixture := &closingSealFixture{files: files, set: set, text: text, manifest: manifest, owner: owner}
	fixture.before = fixture.priorProgress(t)
	return fixture
}

func closingSealJSON(t *testing.T, files fstest.MapFS, name string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files[name] = &fstest.MapFile{Data: data}
}

func (fixture *closingSealFixture) priorProgress(t *testing.T) campaign.Snapshot {
	t.Helper()
	ctx := t.Context()
	var snapshot campaign.Snapshot
	for _, document := range fixture.set.Levels {
		if document.Level.ID == content.LevelClosingSeal {
			return snapshot
		}
		if document.Level.Boss != "" {
			var err error
			snapshot, err = fixture.owner.DefeatBoss(ctx, snapshot, document.Level.Boss)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, task := range document.Tasks {
			active, err := fixture.owner.Accept(ctx, snapshot, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, ok := active.ActiveAttempt()
			if !ok {
				t.Fatal("fixture ticket was not accepted")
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
			snapshot, _, err = fixture.owner.Apply(ctx, active, event)
			if err != nil {
				t.Fatal(err)
			}
		}
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
		}
		var err error
		snapshot, err = fixture.owner.ExitLevel(ctx, snapshot, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("Closing Seal is absent")
	return campaign.Snapshot{}
}

func (fixture *closingSealFixture) route(t *testing.T, snapshot campaign.Snapshot) *Harness {
	t.Helper()
	store := NewMemoryStore(t.Context())
	store.snapshot, store.digest = snapshot, snapshotDigest(t.Context(), snapshot)
	route := NewHarness(t.Context(), t, fixture.files, store)
	route.Start(t.Context())
	return route
}

func TestClosingSealShippedData(t *testing.T) {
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
	set.Levels = slices.DeleteFunc(set.Levels, func(document content.LevelDocument) bool { return document.Level.ID != content.LevelClosingSeal })
	set.Bosses = slices.DeleteFunc(set.Bosses, func(boss content.BossSpec) bool { return boss.ID != content.BossInterlock })

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		t.Fatal(err)
	}

	if len(set.Levels) != 1 || len(set.Levels[0].Level.Sections) != 3 || len(set.Bosses) != 1 || set.Levels[0].Level.LoadGroup != "level-closing-seal" {
		t.Fatal("Closing Seal is not an independently loadable three-section route")
	}
}

type closingSealMissingText struct {
	source content.TextResolver
	key    content.PresentationID
}

func (resolver closingSealMissingText) Entry(id string) (content.TextEntry, bool) {
	if id == string(resolver.key) {
		return content.TextEntry{}, false
	}
	return resolver.source.Entry(id)
}

func TestClosingSealMissingEnglishRefusesValidation(t *testing.T) {
	fixture := newClosingSealFixture(t)
	keys := []content.PresentationID{
		"DLG-CLOSING-SEAL-ROOK-01",
		"TXT-CLOSING-SEAL-RELAY-MARKER",
		"TXT-CLOSING-SEAL-RECEIPT",
		"CAP-CLOSING-SEAL-QUIET",
	}
	for _, key := range keys {
		t.Run(string(key), func(t *testing.T) {
			resolver := closingSealMissingText{source: fixture.text, key: key}

			err := fixture.set.Validate(content.Incremental, resolver)

			if !errors.Is(err, content.ErrMissingReference) {
				t.Fatalf("missing English key %s did not refuse content: %v", key, err)
			}
		})
	}
}

func TestClosingSealAuthoredPrerequisites(t *testing.T) {
	fixture := newClosingSealFixture(t)
	requirements := []content.Prerequisite{
		{Kind: content.PrerequisiteReceipt, ID: "t-freight-quay"},
		{Kind: content.PrerequisiteReceipt, ID: "t-deposit-stairs"},
		{Kind: content.PrerequisiteReceipt, ID: "t-witness-loft"},
		{Kind: content.PrerequisiteReceipt, ID: "t-passage-pier"},
		{Kind: content.PrerequisiteReceipt, ID: "t-passage-gate"},
		{Kind: content.PrerequisiteReceipt, ID: "t-freight-pumps"},
		{Kind: content.PrerequisiteReceipt, ID: "t-witness-vault"},
		{Kind: content.PrerequisiteObservation, ID: "o-vault-documents"},
	}
	bossIndex := slices.IndexFunc(fixture.set.Bosses, func(boss content.BossSpec) bool { return boss.ID == content.BossInterlock })
	if bossIndex < 0 {
		t.Fatal("interlock missing")
	}

	met, err := fixture.owner.RequirementsMet(t.Context(), fixture.before, fixture.set.Bosses[bossIndex].Prerequisites)
	if err != nil {
		t.Fatal(err)
	}

	if !met || !slices.Equal(requirements, fixture.set.Bosses[bossIndex].Prerequisites) {
		t.Fatal("interlock does not require the seven receipts and document inspection")
	}
	for _, requirement := range requirements {
		t.Run(string(requirement.ID), func(t *testing.T) {
			set, loadErr := content.LoadLevels(t.Context(), fixture.files)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			set.Bosses[bossIndex].Prerequisites = slices.DeleteFunc(set.Bosses[bossIndex].Prerequisites, func(item content.Prerequisite) bool { return item == requirement })

			err := set.Validate(content.Incremental, fixture.text)

			if err == nil {
				t.Fatal("missing encounter prerequisite was accepted")
			}
		})
	}
	for _, requirement := range []content.Prerequisite{{Kind: content.PrerequisiteBoss, ID: "b-interlock"}, {Kind: content.PrerequisiteObservation, ID: "o-vault-declaration"}} {
		t.Run(string(requirement.ID), func(t *testing.T) {
			set, loadErr := content.LoadLevels(t.Context(), fixture.files)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			task := &set.Levels[len(set.Levels)-1].Tasks[0]
			task.Prerequisites = slices.DeleteFunc(task.Prerequisites, func(item content.Prerequisite) bool { return item == requirement })

			err := set.Validate(content.Incremental, fixture.text)

			if err == nil {
				t.Fatal("closing prerequisite was optional")
			}
		})
	}
}

func TestClosingSealRouteAndExactEnding(t *testing.T) {
	ctx := t.Context()
	fixture := newClosingSealFixture(t)
	route := fixture.route(t, fixture.before)

	opening := route.ReadScenes(ctx)

	if len(opening) != 4 || opening[1].Text != "The witness desk's still open. I can't release this lock from here." || opening[1].Speaker != "CHR-ROOK" || opening[2].Text != "Keep them back." || opening[2].Speaker != "CHR-SOL" {
		t.Fatal("security lane lost its planned dialogue")
	}
	for _, id := range []string{"seal-wren-waiting", "seal-ansel-waiting", "seal-rook-waiting"} {
		marker := routeMarker(ctx, t, route.view, id)
		if marker.Key == content.StateFollowing {
			t.Fatal("safe-door placement activated following")
		}
	}
	// Recovery is exercised with an actually removed graft, not a changed speed.
	route.Settle(ctx)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	if route.view.Player.Limbs[0] || route.view.Player.Health != 92 {
		t.Fatal("safe arm removal did not retain its health cost")
	}
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	if route.view.Player.Limbs != [4]bool{true, true, true, true} || len(route.view.Progress.Receipts) != 7 {
		t.Fatal("safe recovery changed durable proof or failed to restore the graft")
	}
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Regenerate, Kind: session.Released}}})
	route.Walk(ctx, 500)
	if route.view.Player.Health != 100 {
		t.Fatal("medical pickup before the arena was unreachable")
	}
	route.Walk(ctx, 540)
	route.Settle(ctx)
	route.Press(ctx, settings.Throw)
	route.Wait(ctx, 48)
	if route.view.Player.Feces != 4 {
		t.Fatal("pre-arena supply check did not spend a tally weight")
	}
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 179)
	if route.view.Player.Feces != 5 {
		t.Fatal("marked refill before the arena did not replenish the five weights")
	}
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "seal-arena")
	route.ReadScenes(ctx)
	route.Action(ctx, session.SaveCheckpoint, "seal-arena-start")
	route.Reply(ctx, SaveExactly)
	for _, entity := range route.view.Entities {
		if entity.Kind == string(content.RoleActor) {
			t.Fatal("noncombatant entered the interlock arena")
		}
	}
	route.Walk(ctx, 815)
	closingSealSessionFight(t, route)
	victory := route.store.Last()
	pendingTick, health := route.view.World.Tick, route.view.Player.Health
	if route.view.Save != session.SavePending || route.view.Boss.Health != 0 || slices.Contains(route.store.Snapshot().Data(ctx).Defeated, content.BossInterlock) || slices.Contains(route.view.Progress.Defeated, content.BossInterlock) {
		t.Fatal("stopped equipment published victory before acknowledgment")
	}
	route.Frame(ctx, session.FrameInput{Elapsed: 4 * routeTickInterval})
	if route.view.World.Tick != pendingTick || route.view.Player.Health != health {
		t.Fatal("pending victory continued combat")
	}
	closingSealFailedWrites(t, route)
	if !reflect.DeepEqual(victory, route.store.Last()) || slices.Contains(route.store.Snapshot().Data(ctx).Defeated, content.BossInterlock) || slices.Contains(route.view.Progress.Defeated, content.BossInterlock) {
		t.Fatal("victory retry changed the exact proposal or published it early")
	}
	unfinished := route.Restart(ctx)
	unfinished.ReadScenes(ctx)
	if unfinished.view.Boss.Health != 150 || slices.Contains(unfinished.store.Snapshot().Data(ctx).Defeated, content.BossInterlock) {
		t.Fatal("unacknowledged victory survived a restart")
	}
	route.Reply(ctx, SaveExactly)
	if !slices.Contains(route.store.Snapshot().Data(ctx).Defeated, content.BossInterlock) || !slices.Contains(route.view.Progress.Defeated, content.BossInterlock) || routeMarker(ctx, t, route.view, "b-interlock").Key != content.StateDefeated {
		t.Fatal("saved victory did not stop the assembly durably")
	}
	// The saved boss anchor restores the assembly, not a fresh encounter.
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	if route.view.Boss.Health != 0 || !slices.Contains(route.view.Progress.Defeated, content.BossInterlock) || routeMarker(ctx, t, route.view, "b-interlock").Key != content.StateDefeated {
		t.Fatal("committed interlock restarted undefeated")
	}
	route.Walk(ctx, 1340)
	route.Action(ctx, session.EnterLevelSection, "seal-counter")
	counter := route.ReadScenes(ctx)
	if len(counter) != 6 || !slices.EqualFunc(counter[1:5], []session.TextView{
		{Text: "Both documents under your name?", Speaker: "CHR-CLERK"},
		{Text: "Yes.", Speaker: "CHR-SOL"},
		{Text: "Your licence will go for review.", Speaker: "CHR-HALE"},
		{Text: "Where do I sign?", Speaker: "CHR-SOL"},
	}, sameSpokenText) {
		t.Fatal("counter dialogue changed")
	}
	if counter[5].Text != "Verify Sol's attached declaration at the witness desk. Hold the public terminal to file the copies and declaration. Wait for acknowledgment before treating the receipt as registered. The dispute stays the Pier Nine transfer pending inquiry; it does not erase the prior clearance, cancel debts or establish liability." {
		t.Fatal("filing instructions changed the dispute's limited consequences")
	}
	terminal := route.Entity(ctx, "seal-terminal")
	if terminal.Kind != string(content.RoleTerminal) {
		t.Fatal("interlock combat destroyed or replaced the separate public terminal")
	}
	route.Walk(ctx, 240)
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 34)
	if route.view.Save == session.SavePending || route.view.Progress.Completed {
		t.Fatal("short hold certified the filing")
	}
	route.Wait(ctx, 1)
	if route.view.Save != session.SavePending || route.view.Progress.Active != "" {
		t.Fatal("closing hold did not propose private acceptance")
	}
	route.Reply(ctx, SaveExactly)
	if route.view.Save != session.SavePending || route.view.Progress.Active != content.TaskClosingSeal || route.view.Progress.Completed {
		t.Fatal("acceptance acknowledgment published the closing receipt")
	}
	closing := route.store.Last()
	closingSealFailedWrites(t, route)
	if !reflect.DeepEqual(closing, route.store.Last()) || route.view.Progress.Completed || route.view.Progress.SealedEnding != "" || len(route.view.Progress.Receipts) != 7 {
		t.Fatal("failed or mismatched closing escaped its private proposal")
	}
	if route.view.Scene.ID == "seal-ending" || slices.ContainsFunc(route.view.Texts, func(text session.TextView) bool { return text.ID == "TXT-CLOSING-SEAL-RECEIPT" }) {
		t.Fatal("closing receipt or ending text appeared without an exact acknowledgment")
	}
	installed := route.store.Snapshot().Data(ctx)

	interrupted := route.Restart(ctx)
	interrupted.ReadScenes(ctx)

	if interrupted.view.Progress.Completed || interrupted.view.Progress.Active != content.TaskClosingSeal || interrupted.view.World.Encounter != "seal-counter" || !reflect.DeepEqual(installed, interrupted.store.Snapshot().Data(ctx)) {
		t.Fatal("interrupted closing did not restore committed progress at the retryable counter")
	}

	interrupted.Walk(ctx, 240)
	interrupted.Settle(ctx)
	interrupted.Press(ctx, settings.Interact)
	interrupted.Wait(ctx, 35)

	if interrupted.view.Save != session.SavePending || interrupted.store.Last().Proposal.Data(ctx).SealedEnding != content.EndingDisputeRegistered || !reflect.DeepEqual(installed, interrupted.store.Snapshot().Data(ctx)) {
		t.Fatal("restored counter did not propose a private, retryable certification")
	}
	retryClosing := interrupted.store.Last()

	closingSealFailedWrites(t, interrupted)

	if !reflect.DeepEqual(retryClosing, interrupted.store.Last()) || !reflect.DeepEqual(installed, interrupted.store.Snapshot().Data(ctx)) || interrupted.view.Progress.SealedEnding != "" || len(interrupted.view.Progress.Receipts) != 7 || len(interrupted.view.Progress.Checkpoints) != len(installed.Checkpoints) {
		t.Fatal("restored filing retry changed its proposal, committed receipts, checkpoints or ending")
	}
	if interrupted.view.Scene.ID == "seal-ending" || slices.ContainsFunc(interrupted.view.Texts, func(text session.TextView) bool { return text.ID == "TXT-CLOSING-SEAL-RECEIPT" }) {
		t.Fatal("restored filing published receipt or ending prose before exact acknowledgment")
	}

	route = interrupted
	route.Reply(ctx, SaveExactly)
	ending := route.ReadScenes(ctx)
	if len(ending) != 4 || ending[0].Text != closingSealReceipt || ending[1].Text != "You want a lift back?" || ending[1].Speaker != "CHR-WREN" || ending[2].Text != "No. Get him home." || ending[2].Speaker != "CHR-SOL" || ending[3].ID != "CAP-CLOSING-SEAL-QUIET" {
		t.Fatal("fixed receipt or quiet closing scene changed")
	}
	if route.view.State != session.StateEnd || route.view.Progress.SealedEnding != content.EndingDisputeRegistered || !route.view.Progress.Completed || len(route.view.Progress.Receipts) != 8 || route.view.Progress.Receipts[7].Text != closingSealReceipt {
		t.Fatal("exact saved closing did not publish the single specified ending")
	}
	requests := route.store.Requests()
	for _, selection := range []session.MenuSelection{
		{Action: session.SaveCheckpoint, Target: "seal-out"},
		{Action: "accept_request", Target: "t-closing-seal"},
		{Action: session.EnterLevelSection, Target: "seal-arena"},
		{Action: session.RecordObservation, Target: "o-vault-declaration"},
	} {
		if _, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{selection}}); err == nil {
			t.Fatalf("sealed ending allowed mutation: %s", selection.Action)
		}
	}
	if route.store.Requests() != requests {
		t.Fatal("sealed mutation reached storage")
	}
	restarted := NewHarness(ctx, t, fixture.files, route.store.Restart())
	restarted.Action(ctx, "continue", "")
	view := restarted.Reply(ctx, SaveExactly)
	if view.State != session.StateEnd || view.Progress.SealedEnding != content.EndingDisputeRegistered || len(view.Progress.Receipts) != 8 {
		t.Fatal("restart duplicated or lost the fixed ending")
	}
}

func closingSealFailedWrites(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	before := route.store.Snapshot().Data(ctx)

	view := route.Reply(ctx, FailSave)

	if view.State != session.StateError || view.Save != session.SaveError || !reflect.DeepEqual(before, route.store.Snapshot().Data(ctx)) {
		t.Fatal("denied write published progress")
	}
	route.Retry(ctx)
	view = route.Reply(ctx, MismatchSave)
	if view.State != session.StateError || view.Error != session.StorageConflict || !reflect.DeepEqual(before, route.store.Snapshot().Data(ctx)) {
		t.Fatal("mismatched acknowledgment published progress")
	}
	route.Retry(ctx)
}

func closingSealSessionFight(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	relayHit := false
	for range 4000 {
		if route.view.Save == session.SavePending {
			return
		}
		if route.view.Boss.Phase == 2 && !relayHit {
			route.Walk(ctx, 705)
			closingSealSessionStrike(t, route)
			route.Wait(ctx, 55)
			relayHit = true
			route.Walk(ctx, 815)
		}
		if route.view.Boss.Protected {
			route.Step(ctx, motion(0))
			continue
		}
		closingSealSessionStrike(t, route)
		for range 55 {
			if route.view.Save == session.SavePending {
				return
			}
			route.Step(ctx, motion(0))
		}
	}
	t.Fatalf("interlock route did not reach a pending victory: %+v", route.view.Boss)
}

func closingSealSessionStrike(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	for range 120 {
		if route.view.Player.Action == "" {
			break
		}
		route.Step(ctx, motion(0))
	}
	input := motion(0)
	input.Values = append(input.Values, session.ActionValue{Action: settings.Aim, X: 1})
	input.Edges = []session.ActionEdge{{Action: settings.Melee, Kind: session.Released}, {Action: settings.Melee, Kind: session.Pressed}}
	route.Step(ctx, input)
}

func TestClosingSealTerminalRefusesUnsavedVictory(t *testing.T) {
	ctx := t.Context()
	fixture := newClosingSealFixture(t)
	snapshot, err := fixture.owner.Checkpoint(ctx, fixture.before, "seal-out")
	if err != nil {
		t.Fatal(err)
	}
	route := fixture.route(t, snapshot)
	route.ReadScenes(ctx)
	route.Walk(ctx, 240)
	route.Settle(ctx)
	requests := route.store.Requests()

	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)

	if route.view.Player.RejectionKey != content.RejectionPrerequisite || route.view.Progress.Completed || route.store.Requests() != requests {
		t.Fatal("the intact public terminal accepted an uncommitted interlock victory")
	}
}

func (fixture *closingSealFixture) arena(t *testing.T) *simulation.World {
	t.Helper()
	snapshot, err := fixture.owner.Checkpoint(t.Context(), fixture.before, "seal-arena-start")
	if err != nil {
		t.Fatal(err)
	}
	world, err := simulation.NewLevelWorld(t.Context(), fixture.owner, fixture.manifest, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return world
}

func closingSealTick(t *testing.T, world *simulation.World, player simulation.PlayerCommand) simulation.BossView {
	t.Helper()
	command := simulation.ObjectCommand{Feces: simulation.FecesCommand{Limb: simulation.LimbCommand{Combat: simulation.CombatCommand{Player: player, Visible: simulation.Rect{X: 0, Y: -20, Width: 1440, Height: 520}}}}}
	if err := world.StepBoss(t.Context(), command); err != nil {
		t.Fatal(err)
	}
	if world.PlayerStatus().Dead {
		t.Fatal("scripted interlock route exhausted health")
	}
	return world.Boss(t.Context())
}

func closingSealWalk(t *testing.T, world *simulation.World, x float64) {
	t.Helper()
	for range 1200 {
		_, state := world.Snapshot(t.Context()).Data(t.Context())
		center := state.Player.Bounds.X + state.Player.Bounds.Width/2
		if math.Abs(center-x) <= 3 {
			closingSealTick(t, world, simulation.PlayerCommand{})
			return
		}
		direction := 1.0
		if center > x {
			direction = -1
		}
		closingSealTick(t, world, simulation.PlayerCommand{Move: direction})
	}
	t.Fatal("interlock movement did not reach its physical target")
}

func closingSealStage(t *testing.T, world *simulation.World, stage simulation.BossStage) simulation.BossView {
	t.Helper()
	for range 1200 {
		view := world.Boss(t.Context())
		if view.Stage == stage {
			return view
		}
		closingSealTick(t, world, simulation.PlayerCommand{})
	}
	t.Fatalf("interlock did not reach %s", stage)
	return simulation.BossView{}
}

func closingSealStrike(t *testing.T, world *simulation.World) simulation.BossView {
	t.Helper()
	for range 120 {
		if world.PlayerStatus().Action == simulation.FreeAction {
			break
		}
		closingSealTick(t, world, simulation.PlayerCommand{})
	}
	closingSealTick(t, world, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Melee}, {Action: settings.Melee, Pressed: true}}})
	for range 14 {
		closingSealTick(t, world, simulation.PlayerCommand{})
	}
	return world.Boss(t.Context())
}

func TestClosingSealInterlockLearnedPatterns(t *testing.T) {
	ctx := t.Context()
	fixture := newClosingSealFixture(t)
	world := fixture.arena(t)
	closingSealWalk(t, world, 815)
	closingSealStage(t, world, simulation.BossTelegraph)
	before := world.Boss(ctx)

	protected := closingSealStrike(t, world)

	if protected.Health != before.Health || !protected.Protected || protected.Body != content.BossBodyEquipment || protected.TargetObject != "seal-housing" {
		t.Fatal("telegraph allowed damage or targeted Hale instead of the housing")
	}
	closingSealStage(t, world, simulation.BossRecovery)
	for _, phase := range []int{1, 2} {
		if phase == 2 {
			closingSealStage(t, world, simulation.BossRecovery)
			blocked := closingSealStrike(t, world)
			if !blocked.Protected || blocked.Health != 84 || len(blocked.Relays) != 1 || !blocked.Relays[0].Required {
				t.Fatal("live restraint relay did not protect recovery")
			}
			closingSealWalk(t, world, 705)
			opened := closingSealStrike(t, world)
			if opened.Relays[0].Health != 0 || opened.Protected {
				t.Fatal("physical relay strike did not expose the housing")
			}
			closingSealWalk(t, world, 815)
		}
		for range 4 {
			view := world.Boss(ctx)
			if view.Stage == simulation.BossTransition {
				break
			}
			if view.Stage != simulation.BossRecovery || view.Remaining < 70 {
				closingSealStage(t, world, simulation.BossRecovery)
			}
			view = closingSealStrike(t, world)
			if view.Stage == simulation.BossTransition {
				break
			}
		}
		transition := world.Boss(ctx)
		if transition.Stage != simulation.BossTransition || transition.Phase != phase+1 || !transition.Protected || len(transition.LockedTargets) != 0 || len(transition.Danger) != 0 || transition.Elapsed != 0 {
			t.Fatalf("health threshold failed to interrupt immediately: %+v", transition)
		}
		for range 59 {
			closingSealTick(t, world, simulation.PlayerCommand{})
		}
		if world.Boss(ctx).Stage != simulation.BossTransition {
			t.Fatal("health transition ended before its authored interval")
		}
		closingSealTick(t, world, simulation.PlayerCommand{})
	}
	// The last phase must actually execute both learned attacks before the
	// assembly stops; there is no extra action or deadline at this boundary.
	closingSealWalk(t, world, 1100)
	for _, attack := range []string{"powered-sweep", "restraint-zone", "powered-sweep"} {
		view := closingSealStage(t, world, simulation.BossTelegraph)
		if view.Attack.ID != attack || view.Phase != 3 || !view.Protected {
			t.Fatalf("final phase did not alternate the learned patterns: %+v", view)
		}
		for world.Boss(ctx).Remaining > 1 {
			closingSealTick(t, world, simulation.PlayerCommand{})
		}
		active := closingSealTick(t, world, simulation.PlayerCommand{Move: -1})
		if active.Stage != simulation.BossActive || len(active.LockedTargets) != 1 || len(active.Danger) == 0 {
			t.Fatal("attack did not lock its warned target at telegraph end")
		}
		if active.Attack.Target == content.BossTargetLane {
			_, state := world.Snapshot(ctx).Data(ctx)
			if active.LockedTargets[0].X != state.Player.Bounds.X+state.Player.Bounds.Width/2 {
				t.Fatal("zone did not sample the player's final telegraph position")
			}
		}
		locked := slices.Clone(active.LockedTargets)
		for range 20 {
			closingSealTick(t, world, simulation.PlayerCommand{Move: -1})
		}
		if !slices.Equal(locked, world.Boss(ctx).LockedTargets) {
			t.Fatal("active restraint followed the player after target lock")
		}
		closingSealStage(t, world, simulation.BossRecovery)
	}
	closingSealWalk(t, world, 815)
	for range 3 {
		if world.Boss(ctx).Stage == simulation.BossPending {
			break
		}
		closingSealStage(t, world, simulation.BossRecovery)
		closingSealStrike(t, world)
	}
	stopped := world.Boss(ctx)
	if stopped.Stage != simulation.BossPending || stopped.Health != 0 || stopped.Pending == nil || stopped.Confirmed || len(stopped.Danger) != 0 {
		t.Fatal("zero health did not stop equipment combat pending its save")
	}
	if err := world.StepBoss(ctx, simulation.ObjectCommand{}); err == nil {
		t.Fatal("pending assembly continued combat")
	}
	if _, err := fixture.owner.Accept(ctx, fixture.before, content.TaskClosingSeal); !errors.Is(err, campaign.ErrBlocked) {
		t.Fatalf("simulation victory bypassed storage before closing: %v", err)
	}
}
