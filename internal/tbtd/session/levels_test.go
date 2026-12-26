// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

// levelEnglish combines the predecessor's small fixture vocabulary with the
// shipped shared interface. All test files stay in memory, not the checkout.
func levelEnglish(t *testing.T) *content.Text {
	t.Helper()
	files := fstest.MapFS{}
	entries := make(map[string]content.TextEntry)
	for _, filesystem := range []fs.FS{contenttest.FS(), os.DirFS("../../..")} {
		names, err := fs.Glob(filesystem, "content/catalogue/en/*.json")
		if err != nil {
			t.Fatal(err)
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
	for id := range entries {
		keys = append(keys, id)
	}
	slices.Sort(keys)
	ordered := make([]content.TextEntry, 0, len(keys))
	for _, id := range keys {
		ordered = append(ordered, entries[id])
	}
	data, err := json.Marshal(struct {
		SchemaVersion int `json:"schema_version"`

		Entries []content.TextEntry `json:"entries"`
	}{SchemaVersion: 1, Entries: ordered})
	if err != nil {
		t.Fatal(err)
	}
	files["content/catalogue/en/shared.json"] = &fstest.MapFile{Data: data}
	names, err := fs.Glob(contenttest.FS(), "content/catalogue/en/levels/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err = fs.ReadFile(contenttest.FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	text, err := content.LoadEnglish(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func levelSessionFixture(t *testing.T, customize func(*content.LevelSet)) (*Service, *recordingStore, *content.LevelSet) {
	t.Helper()
	set, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if customize != nil {
		customize(set)
	}
	text := levelEnglish(t)
	if err = set.Validate(content.Complete, text); err != nil {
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
	store := &recordingStore{}
	service, err := NewWithLevels(t.Context(), owner, manifest, store, text)
	if err != nil {
		t.Fatal(err)
	}
	return service, store, set
}

func levelProgressBefore(t *testing.T, service *Service, set *content.LevelSet, id content.LocationID) campaign.Snapshot {
	t.Helper()
	var snapshot campaign.Snapshot
	for _, document := range set.Levels {
		if document.Level.ID == id {
			return snapshot
		}
		if document.Level.Boss != "" {
			var err error
			snapshot, err = service.campaign.DefeatBoss(t.Context(), snapshot, document.Level.Boss)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, task := range document.Tasks {
			snapshot = levelCertifyFixture(t, service, snapshot, task)
		}
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
		}
		var err error
		snapshot, err = service.campaign.ExitLevel(t.Context(), snapshot, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("fixture level missing")
	return campaign.Snapshot{}
}

func levelCertifyFixture(t *testing.T, service *Service, snapshot campaign.Snapshot, task content.TaskSpec) campaign.Snapshot {
	t.Helper()
	active, err := service.campaign.Accept(t.Context(), snapshot, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	attempt, _ := active.ActiveAttempt()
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
	result, _, err := service.campaign.Apply(t.Context(), active, event)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func levelSessionTick(t *testing.T, service *Service, command simulation.PlayerCommand) {
	t.Helper()
	if service.policy.State() != StateActive {
		t.Fatalf("tick while %s", service.policy.State())
	}
	if err := service.step(t.Context(), command); err != nil {
		t.Fatal(err)
	}
}

func levelWalk(t *testing.T, service *Service, x float64) {
	t.Helper()
	for range 1400 {
		_, state := service.world.Snapshot(t.Context()).Data(t.Context())
		if state.Player.Bounds.X >= x {
			return
		}
		levelSessionTick(t, service, simulation.PlayerCommand{Move: 1})
	}
	t.Fatal("walk did not reach target")
}

func levelSettle(t *testing.T, service *Service) {
	t.Helper()
	for range 120 {
		_, state := service.world.Snapshot(t.Context()).Data(t.Context())
		if state.Player.Support != "" && state.Player.Velocity.X == 0 && state.Player.Velocity.Y <= 0 {
			return
		}
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	t.Fatal("player did not come to rest on the ground")
}

func levelTerminalHold(t *testing.T, service *Service) {
	t.Helper()
	levelSettle(t, service)
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Interact}, {Action: settings.Interact, Pressed: true}}})
	for range 35 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
}

func acknowledgeLevelSave(t *testing.T, service *Service, store *recordingStore) FrameViewData {
	t.Helper()
	if service.pending == nil {
		t.Fatalf("no save proposal to acknowledge in state %s", service.policy.State())
	}
	request := service.pending.request.Data()
	active := store.last()
	store.reply(ProgressResultData{ID: active.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: request.ExpectedRevision + 1, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: request.Proposal})
	return frame(t, service, FrameInput{})
}

func compactFreight(set *content.LevelSet) {
	level := &set.Levels[0].Level
	for i := range level.Objects {
		object := &level.Objects[i]
		switch object.ID {
		case "quay-crate":
			object.Position.X, object.Bounds.X = 300, 280
		case "quay-pad":
			object.Position.X, object.Bounds.X = 300, 260
		case "quay-terminal":
			object.Position.X, object.Bounds.X = 80, 70
		}
	}
	level.Links[0].Region = content.Rect{X: 20, Width: 100, Height: 120}
	level.Exit.Region = content.Rect{X: 20, Width: 100, Height: 120}
}

func TestLevelSessionTransientScenesAndSafeInspection(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		document := &set.Levels[0]
		document.Level.Sections[1].Geometry.Hazards = []content.BayHazard{{Bounds: content.Rect{X: 600, Width: 100, Height: 120}, Waiting: content.Rect{X: 400, Width: 100, Height: 120}, WarningMS: 10, ActiveMS: 10, InactiveMS: 10}}
		document.Scenes = append([]content.LevelScene{{ID: "quay-conversation", Trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: "quay-work"}, Units: []content.LevelSceneUnit{
			{ID: "worker-line", Kind: content.UnitDialogue, Text: "DLG-LANTERN-QUAY-WORKER", Speaker: "CHR-WORKER"},
			{ID: "paper", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"},
			{ID: "heard", Kind: content.UnitCaption, Text: "CAP-LIMB-IMPACT", Perceiver: "CHR-SOL"},
		}}}, document.Scenes...)
		document.Scenes = append(document.Scenes, content.LevelScene{ID: "quay-proof-filed", Trigger: content.SceneTrigger{Kind: content.TriggerObservationRecorded, Section: "quay-exit", Observation: content.ObservationLanternQuay}, Units: []content.LevelSceneUnit{{ID: "quay-filed-card", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}}})
	})

	choose(t, service, "continue", "")
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest})
	frame(t, service, FrameInput{})
	view := choose(t, service, "resume", "")

	if view.Scene.Unit != "worker-line" || view.Texts[0].Text != "Hold the crate." || view.Texts[0].Speaker != "CHR-WORKER" || view.State != StateScene {
		t.Fatalf("dialogue: %+v", view)
	}
	view = choose(t, service, "scene_advance", "")
	if view.Scene.Kind != content.UnitDocument || view.Texts[0].Text != "Inspect the equipment record." {
		t.Fatalf("document: %+v", view.Scene)
	}
	view = choose(t, service, "scene_advance", "")
	if view.Scene.Perceiver != "CHR-SOL" || view.Texts[0].Perceiver != "CHR-SOL" {
		t.Fatal("caption lost its perceiver")
	}
	choose(t, service, "scene_advance", "")
	if len(store.requests) != 1 || service.committed.Data(t.Context()).OperationSequence != 0 {
		t.Fatal("transient units created durable operations")
	}
	// The inspection is physically reached through the section link. No receipt
	// is invented: this test inspects only, and the exit remains blocked.
	view = choose(t, service, "enter_section", "quay-exit")
	if view.State != StateScene || view.Scene.Evidence != "k01" || !view.Scene.Paused || view.Scene.CanSkip {
		t.Fatalf("first evidence: %+v", view.Scene)
	}
	before, err := service.world.LevelView(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	hazards := service.world.Hazards(t.Context())
	_, state := service.world.Snapshot(t.Context()).Data(t.Context())
	for range 20 {
		frame(t, service, FrameInput{Elapsed: 25 * time.Millisecond})
	}
	_, after := service.world.Snapshot(t.Context()).Data(t.Context())
	if state.Tick != after.Tick || !reflect.DeepEqual(before.Events, mustLevelView(t, service).Events) || !reflect.DeepEqual(hazards, service.world.Hazards(t.Context())) {
		t.Fatal("inspection advanced hazards or gameplay")
	}
	command, err := NewFrameCommand(t.Context(), FrameInput{Selections: []MenuSelection{{Action: "scene_skip"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.HandleFrame(t.Context(), command); !errors.Is(err, InvalidAction) {
		t.Fatalf("unrecorded evidence skipped: %v", err)
	}
	view = choose(t, service, "scene_advance", "")
	if view.Scene.Evidence != "k02" {
		t.Fatal("evidence order changed")
	}
	choose(t, service, "scene_advance", "")
	if len(store.requests) != 1 {
		t.Fatal("inspection itself wrote a scene unit")
	}
	choose(t, service, "record_observation", "o-lantern-quay-evidence")
	pending := frame(t, service, FrameInput{})
	if pending.Save != SavePending || len(pending.Progress.Observations) != 0 {
		t.Fatal("unsaved inspection published")
	}
	view = acknowledgeLevelSave(t, service, store)
	if len(view.Progress.Observations) != 1 || view.Save != SaveConfirmed || view.Scene.ID != "quay-proof-filed" {
		t.Fatal("exact observation or its recorded trigger not published")
	}
	choose(t, service, "scene_advance", "")
	choose(t, service, "reread_observation", "o-lantern-quay-evidence")
	view = choose(t, service, "scene_skip", "")
	if view.State != StateActive || len(store.requests) != 2 {
		t.Fatal("recorded reread was not transient and skippable")
	}
	if err = service.policy.Transition(t.Context(), OpenPause, ""); err != nil {
		t.Fatal(err)
	}
	beforeReread := service.committed.Data(t.Context())
	_, pausedWorld := service.world.Snapshot(t.Context()).Data(t.Context())
	for range 2 {
		view = choose(t, service, RereadObservation, "o-lantern-quay-evidence")
		if view.State != StateScene || !view.Scene.Paused || !view.Scene.CanSkip || view.Scene.Evidence != "k01" {
			t.Fatal("paused reread was queued without opening the document")
		}
		for range 40 {
			view = frame(t, service, FrameInput{Elapsed: 25 * time.Millisecond})
			if view.State != StateScene {
				t.Fatal("reread did not keep gameplay paused")
			}
		}
		view = choose(t, service, SkipLevelScene, "")
		if view.State != StatePause || len(service.levels.queue) != 0 || service.levels.current != nil {
			t.Fatal("reread did not return to an empty, reusable pause menu")
		}
	}
	_, rereadWorld := service.world.Snapshot(t.Context()).Data(t.Context())
	if len(store.requests) != 2 || !reflect.DeepEqual(beforeReread, service.committed.Data(t.Context())) || pausedWorld.Tick != rereadWorld.Tick {
		t.Fatal("paused rereading mutated progress or advanced hazards")
	}
}

func TestLevelSessionPublishesPerSocketBrassAge(t *testing.T) {
	service, store, _ := levelSessionFixture(t, nil)
	loadFixture(t, service, store, campaign.Snapshot{})
	if err := service.world.SetPlayerLimbs(t.Context(), simulation.AllLimbs&^simulation.LeftLeg); err != nil {
		t.Fatal(err)
	}

	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}})
	for range 179 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	view, err := service.view(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	player := view.Data(t.Context()).Player
	if player.RegrownLimbs != [4]bool{false, false, true, false} || player.LimbGeneration != 2 || player.Limbs != [4]bool{true, true, true, true} {
		t.Fatalf("session did not preserve anatomical brass age: %+v", player)
	}
}

func mustLevelView(t *testing.T, service *Service) simulation.LevelView {
	t.Helper()
	view, err := service.world.LevelView(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestLevelSessionAtomicExitFailureMismatchRetryAndRestart(t *testing.T) {
	service, store, set := levelSessionFixture(t, compactFreight)
	committed := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
	loadFixture(t, service, store, committed)
	choose(t, service, "enter_section", "quay-exit")
	choose(t, service, "scene_advance", "")

	view := choose(t, service, "scene_advance", "")

	request := store.last()
	proposal := request.Proposal.Data(t.Context())
	if view.Save != SavePending || len(view.Progress.Checkpoints) != 0 || len(view.Progress.Observations) != 0 || proposal.Level != "brass-stairs" || len(proposal.Checkpoints) != 1 || len(proposal.Observations) != 1 {
		t.Fatalf("exit was not one private transaction: %+v", view.Progress)
	}
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	view = frame(t, service, FrameInput{})
	if view.State != StateError || view.Save != SaveError || len(view.Progress.Checkpoints) != 0 || view.Progress.Credits != 1 {
		t.Fatal("failed exit published progress")
	}
	interrupted, interruptedStore, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, interrupted, interruptedStore, committed)
	unread := choose(t, interrupted, "enter_section", "quay-exit")
	if unread.Scene.Evidence != "k01" || len(unread.Progress.Observations) != 0 || len(unread.Progress.Checkpoints) != 0 {
		t.Fatal("restart treated an interrupted exit as committed")
	}
	choose(t, service, "retry_save", "")
	resolution := store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: 8, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: committed})
	view = frame(t, service, FrameInput{})
	if view.State != StateError || view.Error != StorageConflict || len(view.Progress.Observations) != 0 {
		t.Fatal("mismatched exit acknowledged")
	}
	choose(t, service, "retry_save", "")
	view = acknowledgeLevelSave(t, service, store)
	if view.World.Location != "brass-stairs" || len(view.Progress.Checkpoints) != 1 || len(view.Progress.Observations) != 1 || view.Progress.Credits != 1 || !slices.Contains(view.StateKeys, content.StateSaved) {
		t.Fatalf("saved exit: %+v", view)
	}
	restarted, restartStore, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, restarted, restartStore, service.committed)
	restored := evidenceView(t, restarted)
	if restored.World.Location != "brass-stairs" || len(restored.Progress.Checkpoints) != 1 || len(restored.Progress.Receipts) != 1 || len(restored.Progress.Observations) != 1 {
		t.Fatal("restart lost or duplicated progress")
	}
}

func TestLevelSessionIncrementalExitSavesAbsentDestinationAndStopsSource(t *testing.T) {
	original, _, set := levelSessionFixture(t, compactFreight)
	set.Levels, set.Bosses = set.Levels[:1], nil
	manifest, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	store := &recordingStore{}
	service, err := NewWithLevels(t.Context(), owner, manifest, store, original.levels.text)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
	loadFixture(t, service, store, snapshot)
	choose(t, service, "enter_section", "quay-exit")
	choose(t, service, "scene_advance", "")
	choose(t, service, "scene_advance", "")

	view := acknowledgeLevelSave(t, service, store)

	if view.State != StatePause || view.Progress.Level != "brass-stairs" || len(view.Progress.Checkpoints) != 1 || view.World.Location != "lantern-quay" {
		t.Fatal("incremental exit did not save its registered destination")
	}
	before := view.World.Tick
	choose(t, service, "resume", "")
	view = frame(t, service, FrameInput{Elapsed: 25 * time.Millisecond})
	if view.State != StatePause || view.World.Tick != before || view.Error != "" || service.pending != nil {
		t.Fatal("absent destination resumed or faulted the exited source")
	}
}

func TestLevelSessionExitPlaysRecordedTriggerBeforeInstallingDestination(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		set.Levels[0].Scenes = append(set.Levels[0].Scenes, content.LevelScene{ID: "quay-exit-filed", Trigger: content.SceneTrigger{Kind: content.TriggerObservationRecorded, Section: "quay-exit", Observation: content.ObservationLanternQuay}, Units: []content.LevelSceneUnit{{ID: "quay-exit-filed-card", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}}})
	})
	snapshot := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
	loadFixture(t, service, store, snapshot)
	choose(t, service, "enter_section", "quay-exit")
	choose(t, service, "scene_advance", "")
	choose(t, service, "scene_advance", "")

	view := acknowledgeLevelSave(t, service, store)

	if view.Scene.ID != "quay-exit-filed" || view.Progress.Level != "brass-stairs" || view.World.Location != "lantern-quay" || len(view.Progress.Checkpoints) != 1 {
		t.Fatal("atomic exit dropped its observation-recorded presentation")
	}
	view = choose(t, service, "scene_advance", "")
	if view.World.Location != "brass-stairs" || len(store.requests) != 2 {
		t.Fatal("exit presentation created another save or lost the destination")
	}
}

func TestLevelSessionSavedObservationSkipsOnRestartAndCheckpointIsPrivate(t *testing.T) {
	service, store, set := levelSessionFixture(t, compactFreight)
	snapshot := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
	observation := set.Levels[0].Observations[0]
	var err error
	snapshot, err = service.campaign.Observe(t.Context(), snapshot, campaign.ObservationCandidate{ID: observation.ID, Evidence: observation.Evidence, Scenes: observation.Scenes})
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, snapshot)
	choose(t, service, "enter_section", "quay-exit")

	view := evidenceView(t, service)

	if view.State != StateActive || view.Scene.ID != "" {
		t.Fatal("committed observation replayed automatically")
	}
	choose(t, service, "save_checkpoint", "quay-out")
	if service.committed.Data(t.Context()).Anchor == "quay-out" || store.last().Proposal.Data(t.Context()).Anchor != "quay-out" {
		t.Fatal("checkpoint published before save")
	}
	view = acknowledgeLevelSave(t, service, store)
	if view.Progress.Anchor != "quay-out" || len(view.Progress.Checkpoints) != 0 || len(view.Progress.Observations) != 1 {
		t.Fatal("local checkpoint duplicated level-exit progress")
	}
	requests := len(store.requests)
	choose(t, service, "save_checkpoint", "quay-out")
	if service.pending != nil || len(store.requests) != requests {
		t.Fatal("identical checkpoint wrote duplicate progress")
	}
}

func TestLevelSessionServiceAcceptanceCertificationAndAttemptChanges(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		for _, id := range []string{"quay-receipt-first", "quay-receipt-second"} {
			set.Levels[0].Scenes = append(set.Levels[0].Scenes, content.LevelScene{ID: id, Trigger: content.SceneTrigger{Kind: content.TriggerReceiptCommitted, Section: "quay-work", Receipt: content.TaskFreightQuay}, Units: []content.LevelSceneUnit{{ID: id + "-card", Kind: content.UnitDocument, Text: "TXT-FIXTURE-RECEIPT"}}})
		}
	})
	loadFixture(t, service, store, campaign.Snapshot{})
	levelTerminalHold(t, service)

	view := choose(t, service, "accept_request", "t-freight-quay")

	if view.Save != SavePending || view.Progress.Active != "" || store.last().Proposal.Data(t.Context()).Active != "t-freight-quay" {
		t.Fatal("acceptance was not private")
	}
	acknowledgeLevelSave(t, service, store)
	choose(t, service, "resume", "")
	levelTerminalHold(t, service)
	choose(t, service, "reset_request", "t-freight-quay")
	choose(t, service, "confirm", "")
	attempt, _ := service.committed.ActiveAttempt()
	if attempt.Number != 1 {
		t.Fatal("reset published before save")
	}
	acknowledgeLevelSave(t, service, store)
	choose(t, service, "resume", "")
	levelTerminalHold(t, service)
	choose(t, service, "abandon_request", "t-freight-quay")
	choose(t, service, "confirm", "")
	if service.committed.Data(t.Context()).Active == "" {
		t.Fatal("abandonment published before save")
	}
	acknowledgeLevelSave(t, service, store)
	choose(t, service, "resume", "")
	levelTerminalHold(t, service)
	choose(t, service, "accept_request", "t-freight-quay")
	acknowledgeLevelSave(t, service, store)
	choose(t, service, "resume", "")
	levelTerminalHold(t, service)
	view = choose(t, service, "certify_request", "")
	if view.Progress.Credits != 0 || service.pending.evidenceProposal == "" {
		t.Fatal("certification bypassed exact proposal binding")
	}
	view = acknowledgeLevelSave(t, service, store)
	if view.Progress.Credits != 1 || view.Progress.Active != "" || len(view.Progress.Receipts) != 1 || service.world.ServiceView(t.Context()).Status != simulation.ServiceCertified {
		t.Fatal("saved receipt missing")
	}
	if view.Progress.Receipts[0].TextID != "TXT-FIXTURE-RECEIPT" || view.Progress.Receipts[0].Text != "Work certified." || view.Progress.Receipts[0].Title != "Equipment work" {
		t.Fatal("saved receipt did not resolve its authored English card")
	}
	if !slices.ContainsFunc(view.Tickets, func(ticket TicketView) bool {
		return ticket.Deed == "t-freight-quay" && ticket.StateKey == content.StateSaved
	}) {
		t.Fatal("ticket selector did not publish the saved semantic state")
	}
	view = choose(t, service, "resume", "")
	if view.Scene.ID != "quay-receipt-first" {
		t.Fatal("first receipt-committed scene missing")
	}
	view = choose(t, service, "scene_advance", "")
	if view.Scene.ID != "quay-receipt-second" {
		t.Fatal("same-trigger authored scene order changed")
	}
	choose(t, service, "scene_advance", "")
}

func depositSessionProof(t *testing.T) (*Service, *recordingStore) {
	t.Helper()
	service, store, set := levelSessionFixture(t, nil)
	snapshot := levelProgressBefore(t, service, set, content.LevelBrassStairs)
	active, err := service.campaign.Accept(t.Context(), snapshot, content.TaskDepositStairs)
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, active)
	levelWalk(t, service, 310)
	levelSettle(t, service)
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}})
	for range 41 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
	for range 80 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	if !service.world.ServiceView(t.Context()).PaddleLatched {
		t.Fatal("fixture graft missed the receiver")
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}})
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate}}})
	levelWalk(t, service, 550)
	levelTerminalHold(t, service)
	if service.world.ServiceView(t.Context()).Status != simulation.ServiceEvidenceReady {
		t.Fatal("fixture continuity proof was not ready")
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Interact}}})
	levelWalk(t, service, 750)
	levelTerminalHold(t, service)
	return service, store
}

func TestLevelSessionProtectedProofSurvivesFailedMismatchedAndRetriedSave(t *testing.T) {
	service, store := depositSessionProof(t)
	before, holders := service.world.LimbView(t.Context()), service.world.Objects(t.Context())
	binding := mustLevelView(t, service).Evidence
	view := evidenceView(t, service)
	text, err := service.levels.text.Render(t.Context(), string(view.Player.RejectionKey), nil)
	if err != nil {
		t.Fatal(err)
	}

	view = choose(t, service, "certify_request", "")

	if !slices.ContainsFunc(view.Entities, func(entity EntityView) bool {
		return entity.Kind == "limb" && entity.State == string(LimbSeated)
	}) {
		t.Fatal("protected graft was not seated in its receiver")
	}
	if text != "Save the proof before regenerating." || view.Player.RejectionID != "TXT-REASON-REGEN-EVIDENCE" || view.Player.RejectionKey != content.RejectionRegenEvidence || view.Player.RejectionCode != "regen_evidence_unsaved" || !slices.Contains(view.StateKeys, content.StateProtected) || service.pending.evidenceProposal == "" {
		t.Fatal("RF-12 reason or proposal binding lost")
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	view = frame(t, service, FrameInput{})
	if !slices.Contains(view.StateKeys, content.StateFailed) || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved {
		t.Fatal("failed save released protection")
	}
	choose(t, service, "retry_save", "")
	resolution := store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageSucceeded, Revision: request.ExpectedRevision + 1, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: service.committed})
	view = frame(t, service, FrameInput{})
	if view.Error != StorageConflict || view.Player.RejectionCode != simulation.RegenEvidenceUnsaved || !reflect.DeepEqual(binding, mustLevelView(t, service).Evidence) || !reflect.DeepEqual(before.Objects, service.world.LimbView(t.Context()).Objects) || !reflect.DeepEqual(holders, service.world.Objects(t.Context())) {
		t.Fatal("mismatched save changed proof, holder or refusal")
	}
	choose(t, service, "retry_save", "")
	resolution = store.last()
	store.reply(ProgressResultData{ID: resolution.ID, Campaign: testID, Operation: request.Operation, Status: StorageNotInstalled})
	frame(t, service, FrameInput{})
	if !reflect.DeepEqual(request, store.last()) {
		t.Fatal("retry did not resubmit the identical proposal")
	}
	view = acknowledgeLevelSave(t, service, store)
	if view.Player.RejectionKey == content.RejectionRegenEvidence || view.Player.RejectionCode == simulation.RegenEvidenceUnsaved || len(mustLevelView(t, service).Evidence) != 0 || service.world.ServiceView(t.Context()).Status != simulation.ServiceCertified {
		t.Fatal("exact acknowledgment did not release proof")
	}
	choose(t, service, "resume", "")
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Regenerate, Pressed: true}}})
	for range 179 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	after := service.world.LimbView(t.Context())
	if after.Attached != simulation.AllLimbs || after.Generation != before.Generation+1 || len(after.Objects) != 0 {
		t.Fatal("saved proof prevented retained regeneration")
	}
}

func TestLevelSessionSafeRecoveryResetRetainsProofUntilAcknowledged(t *testing.T) {
	service, store := depositSessionProof(t)
	choose(t, service, "resume", "")
	for ticks := 0; ticks < 500; ticks++ {
		_, state := service.world.Snapshot(t.Context()).Data(t.Context())
		if state.Player.Bounds.X <= 40 {
			break
		}
		levelSessionTick(t, service, simulation.PlayerCommand{Move: -1})
	}
	levelSessionTick(t, service, simulation.PlayerCommand{})
	before := service.world.LimbView(t.Context())

	command, err := NewFrameCommand(t.Context(), FrameInput{Selections: []MenuSelection{{Action: RecoverLimbs, Target: "stairs-start"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.HandleFrame(t.Context(), command)

	if err == nil || len(mustLevelView(t, service).Evidence) != 1 {
		t.Fatal("safe retrieval released protected proof")
	}
	choose(t, service, "recovery_reset", "stairs-start")
	if len(mustLevelView(t, service).Evidence) != 1 || service.pending == nil || service.pending.evidenceProposal != "" {
		t.Fatal("recovery reset did not retain the unacknowledged binding")
	}
	view := acknowledgeLevelSave(t, service, store)
	if view.Progress.Active != "t-deposit-stairs" || len(mustLevelView(t, service).Evidence) != 0 || service.world.LimbView(t.Context()).Generation != before.Generation {
		t.Fatal("acknowledged recovery reset lost the attempt or regenerated a limb")
	}
	choose(t, service, "recover_limbs", "stairs-start")
}

func TestLevelSessionAuthoredDepartureNeverStartsFollowing(t *testing.T) {
	service, store, set := levelSessionFixture(t, nil)
	snapshot := levelProgressBefore(t, service, set, content.LevelTallyLoft)
	loadFixture(t, service, store, snapshot)
	before := service.committed.Data(t.Context())

	choose(t, service, "complete_departure", "loft-adult")

	if len(mustLevelView(t, service).Actors) != 0 || mustLevelView(t, service).Following.Following || !reflect.DeepEqual(before, service.committed.Data(t.Context())) || len(store.requests) != 1 {
		t.Fatal("authored departure became following or a durable mutation")
	}
}

func TestLevelSessionAttemptChangesDiscardProtectedBindingOnlyAfterSave(t *testing.T) {
	for _, action := range []MenuAction{"reset_request", "abandon_request"} {
		t.Run(string(action), func(t *testing.T) {
			service, store := depositSessionProof(t)
			before := service.world.LimbView(t.Context())
			original := service.committed.Data(t.Context())

			choose(t, service, action, "t-deposit-stairs")
			choose(t, service, "confirm", "")

			if len(mustLevelView(t, service).Evidence) != 1 || service.pending.evidenceProposal != "" || !reflect.DeepEqual(original, service.committed.Data(t.Context())) {
				t.Fatal("attempt choice bypassed unsaved protection")
			}
			acknowledgeLevelSave(t, service, store)
			after := service.world.LimbView(t.Context())
			if len(mustLevelView(t, service).Evidence) != 0 || after.Attached != before.Attached || after.Generation != before.Generation || len(after.Objects) != len(before.Objects) || service.committed.Credits() != len(original.Receipts) {
				t.Fatal("saved attempt change destroyed body or committed evidence")
			}
		})
	}
}

func TestLevelSessionTriggersUseCompletedWorldEventsInOrder(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		document := &set.Levels[0]
		for _, trigger := range []struct {
			id string

			kind content.SceneTriggerKind
		}{
			{id: "quay-removal", kind: content.TriggerLimbRemoved},
			{id: "quay-replacement", kind: content.TriggerLimbReplaced},
			{id: "quay-interaction", kind: content.TriggerInteractionCompleted},
			{id: "quay-region", kind: content.TriggerRegionEntered},
		} {
			scene := content.LevelScene{ID: trigger.id, Trigger: content.SceneTrigger{Kind: trigger.kind, Section: "quay-work"}, Units: []content.LevelSceneUnit{{ID: trigger.id + "-card", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}}}
			if trigger.kind == content.TriggerInteractionCompleted {
				scene.Trigger.Object = "quay-terminal"
			}
			if trigger.kind == content.TriggerRegionEntered {
				scene.Trigger.Region = &content.Rect{X: 700, Width: 300, Height: 120}
			}
			document.Scenes = append(document.Scenes, scene)
		}
	})
	loadFixture(t, service, store, campaign.Snapshot{})

	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}})
	for range 41 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}

	removed := evidenceView(t, service)
	if removed.Scene.ID != "quay-removal" {
		t.Fatal("removal trigger missing")
	}
	if !slices.ContainsFunc(removed.Entities, func(entity EntityView) bool {
		return entity.Kind == "limb" && entity.Variant == "LIM-LA" && entity.State == string(LimbCarried)
	}) {
		t.Fatal("held graft was not published as carried")
	}
	choose(t, service, "scene_advance", "")
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Interact, Pressed: true}}})
	for range 47 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	if evidenceView(t, service).Scene.ID != "quay-replacement" {
		t.Fatal("replacement trigger missing")
	}
	choose(t, service, "scene_advance", "")
	// The unaccepted crate is a physical blocker. Jump over it using the
	// retained movement contract, then approach the marked region.
	levelSessionTick(t, service, simulation.PlayerCommand{Move: 1, Edges: []simulation.PlayerEdge{{Action: settings.Interact}, {Action: settings.Jump, Pressed: true}}})
	for ticks := 0; ticks < 100 && service.policy.State() == StateActive; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{Move: 1})
	}
	for ticks := 0; ticks < 400 && service.policy.State() == StateActive; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{Move: 1})
	}
	if service.policy.State() != StateScene || evidenceView(t, service).Scene.ID != "quay-region" {
		t.Fatal("region trigger missing")
	}
	choose(t, service, "scene_advance", "")
	levelWalk(t, service, 750)
	levelTerminalHold(t, service)
	if evidenceView(t, service).Scene.ID != "quay-interaction" || len(store.requests) != 1 {
		t.Fatal("completed interaction did not remain transient")
	}
}

func TestLevelSessionUnreadReceiptEvidenceIsRetryableAfterRestart(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		set.Levels[0].Scenes[0].Trigger = content.SceneTrigger{Kind: content.TriggerReceiptCommitted, Section: "quay-work", Receipt: content.TaskFreightQuay}
	})
	snapshot := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
	choose(t, service, "continue", "")
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: snapshot})
	frame(t, service, FrameInput{})

	view := choose(t, service, "resume", "")

	if view.Scene.Evidence != "k01" || view.Scene.CanSkip || len(view.Progress.Observations) != 0 || view.Progress.Credits != 1 {
		t.Fatal("saved receipt stranded its unrecorded inspection on restart")
	}
	choose(t, service, "scene_advance", "")
	choose(t, service, "scene_advance", "")
	choose(t, service, "enter_section", "quay-exit")
	choose(t, service, "record_observation", "o-lantern-quay-evidence")
	view = acknowledgeLevelSave(t, service, store)
	if len(view.Progress.Observations) != 1 || len(view.Progress.Receipts) != 1 {
		t.Fatal("retry lost evidence or duplicated the committed receipt")
	}
}

func TestLevelSessionEvidenceWaitsForEarlierInspectionScene(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		document := &set.Levels[0]
		first := document.Scenes[0]
		second := first
		first.Trigger.Kind = content.TriggerLimbRemoved
		first.Units = slices.Clone(first.Units[:1])
		second.ID = "quay-proof-later"
		second.Units = slices.Clone(second.Units[1:])
		document.Scenes = []content.LevelScene{first, second}
		document.Observations[0].Scenes = []string{first.ID, second.ID}
	})
	loadFixture(t, service, store, campaign.Snapshot{})

	view := choose(t, service, "enter_section", "quay-exit")

	if view.State != StateActive || view.Scene.ID != "" {
		t.Fatal("later evidence disclosed before the earlier scene")
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}})
	for range 41 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	if evidenceView(t, service).Scene.Evidence != "k01" {
		t.Fatal("earlier triggered evidence did not play first")
	}
	view = choose(t, service, "scene_advance", "")
	if view.Scene.Evidence != "k02" {
		t.Fatal("queued later evidence did not follow its inspection predecessor")
	}
}

func TestLevelSessionTypedKeysResolveAndViewsOwnTheirState(t *testing.T) {
	service, store, set := levelSessionFixture(t, compactFreight)
	snapshot := levelCertifyFixture(t, service, campaign.Snapshot{}, set.Levels[0].Tasks[0])
	spec := set.Levels[0].Observations[0]
	snapshot, err := service.campaign.Observe(t.Context(), snapshot, campaign.ObservationCandidate{ID: spec.ID, Evidence: spec.Evidence, Scenes: spec.Scenes})
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, snapshot)

	view, err := service.view(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	data := view.Data(t.Context())
	if data.Player.ObjectiveKey == "" || data.ObjectiveKey != data.Player.ObjectiveKey || len(data.World.Markers) == 0 || len(data.Player.StateKeys) == 0 {
		t.Fatal("semantic view keys missing")
	}
	if _, exists := service.levels.text.Entry(string(data.Player.ObjectiveKey)); !exists {
		t.Fatal("objective has no English entry")
	}
	for _, marker := range data.World.Markers {
		if _, exists := service.levels.text.Entry(string(marker.Key)); !exists || marker.Label == "" {
			t.Fatalf("marker lacks a resolved semantic key: %+v", marker)
		}
	}
	data.Player.StateKeys[0] = "TXT-MUTATED"
	data.StateKeys[0] = "TXT-MUTATED"
	data.World.Markers[0].Key = "TXT-MUTATED"
	data.Progress.Observations[0].Evidence[0] = "k99"
	data.Progress.Observations[0].Scenes[0] = "mutated"
	unchanged := view.Data(t.Context())
	if unchanged.Player.StateKeys[0] == "TXT-MUTATED" || unchanged.StateKeys[0] == "TXT-MUTATED" || unchanged.World.Markers[0].Key == "TXT-MUTATED" || unchanged.Progress.Observations[0].Evidence[0] != "k01" || unchanged.Progress.Observations[0].Scenes[0] != "quay-proof" {
		t.Fatal("frame view exposes mutable semantic slices")
	}
}

func TestLevelSessionRequiresEnglishSemanticKeysAtConstruction(t *testing.T) {
	service, store, _ := levelSessionFixture(t, nil)
	incomplete, err := content.LoadEnglish(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}

	_, err = NewWithLevels(t.Context(), service.campaign, service.manifest, store, incomplete)

	if !errors.Is(err, content.ErrMissingReference) {
		t.Fatalf("missing semantic text accepted: %v", err)
	}
}

func TestLevelSessionTransientDeathRestoresCommittedCheckpoint(t *testing.T) {
	service, store, _ := levelSessionFixture(t, func(set *content.LevelSet) {
		compactFreight(set)
		set.Levels[0].Level.Sections[0].Geometry.Lethal = []content.Rect{{X: 180, Width: 40, Height: 80}}
	})
	loadFixture(t, service, store, campaign.Snapshot{})
	before := service.committed.Data(t.Context())

	for ticks := 0; ticks < 100 && service.policy.State() == StateActive; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{Move: 1})
	}

	if service.policy.State() != StateDead || !service.world.PlayerStatus().Dead || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("transient death changed committed campaign or kept ticking")
	}
	view := choose(t, service, "retry_death", "")
	if view.State != StatePause || view.Player.Health != 100 || len(store.requests) != 1 || !reflect.DeepEqual(before, service.committed.Data(t.Context())) {
		t.Fatal("death retry did not restore the committed checkpoint")
	}
}

func TestLevelSessionClosingRejectsUncommittedVictory(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		level := &set.Levels[len(set.Levels)-1].Level
		for i := range level.Objects {
			if level.Objects[i].ID == "seal-terminal" {
				level.Objects[i].Position.X, level.Objects[i].Bounds.X = 80, 70
			}
		}
	})
	before := levelProgressBefore(t, service, set, content.LevelClosingSeal)
	before, err := service.campaign.Checkpoint(t.Context(), before, "seal-out")
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, before)

	levelTerminalHold(t, service)

	view := evidenceView(t, service)
	if service.pending != nil || len(store.requests) != 1 || view.Player.RejectionKey != content.RejectionPrerequisite || view.Player.RejectionCode != "prerequisite_uncommitted" || view.Progress.Completed {
		t.Fatal("closing accepted an unsaved victory or failed internally")
	}
}

func TestLevelSessionClosingSealsOnlyAfterExactSave(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		level := &set.Levels[len(set.Levels)-1].Level
		for i := range level.Objects {
			if level.Objects[i].ID == "seal-terminal" {
				level.Objects[i].Position.X, level.Objects[i].Bounds.X = 80, 70
			}
		}
	})
	before := levelProgressBefore(t, service, set, content.LevelClosingSeal)
	before, err := service.campaign.DefeatBoss(t.Context(), before, content.BossInterlock)
	if err != nil {
		t.Fatal(err)
	}
	before, err = service.campaign.Checkpoint(t.Context(), before, "seal-out")
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, before)
	levelWalk(t, service, 150)
	levelSettle(t, service)
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}})
	for range 41 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Aim: simulation.Vector{X: 1}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
	for range 80 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	for ticks := 0; ticks < 500; ticks++ {
		_, state := service.world.Snapshot(t.Context()).Data(t.Context())
		if state.Player.Bounds.X <= 40 {
			break
		}
		levelSessionTick(t, service, simulation.PlayerCommand{Move: -1})
	}
	levelSessionTick(t, service, simulation.PlayerCommand{})
	body := service.world.LimbView(t.Context())
	levelTerminalHold(t, service)
	accepted := acknowledgeLevelSave(t, service, store)
	if accepted.Player.Health != 92 || service.world.LimbView(t.Context()).Attached != body.Attached || service.world.LimbView(t.Context()).Generation != body.Generation {
		t.Fatal("closing acceptance healed or regenerated the live body")
	}

	pending := evidenceView(t, service)

	if pending.Save != SavePending || pending.Progress.Active != "t-closing-seal" || service.committed.Data(t.Context()).SealedEnding != "" || service.pending == nil {
		t.Fatal("closing sealed before save")
	}
	closing := store.last()
	store.reply(ProgressResultData{ID: closing.ID, Campaign: testID, Operation: closing.Operation, Status: StorageFailed, Code: StorageDenied})
	failed := frame(t, service, FrameInput{})
	if failed.State != StateError || failed.Progress.SealedEnding != "" || failed.Progress.Completed {
		t.Fatal("failed closing published an ending")
	}
	choose(t, service, "retry_save", "")
	view := acknowledgeLevelSave(t, service, store)
	if view.Progress.SealedEnding != "ending-dispute-registered" || !view.Progress.Completed || view.Scene.ID != "seal-ending" || view.Scene.Kind != content.UnitDocument {
		t.Fatalf("saved ending not presented: %+v", view)
	}
	view = choose(t, service, "scene_advance", "")
	if view.State != StateEnd {
		t.Fatal("ending scene did not finish at the sealed menu")
	}
	requests := len(store.requests)
	view = choose(t, service, "reread_observation", "o-vault-documents")
	if view.State != StateScene || !view.Scene.CanSkip || view.Scene.Evidence != "k15" {
		t.Fatal("sealed evidence was not available for a read-only reread")
	}
	view = choose(t, service, "scene_skip", "")
	if view.State != StateEnd || len(store.requests) != requests {
		t.Fatal("sealed reread changed campaign state")
	}
	if _, err = service.levelTransition(t.Context()); !errors.Is(err, campaign.ErrBlocked) {
		t.Fatalf("sealed campaign allowed mutation: %v", err)
	}
	restarted, restartStore, _ := levelSessionFixture(t, nil)
	choose(t, restarted, "continue", "")
	request := restartStore.last()
	restartStore.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: service.revision, RevisionKnown: true, PayloadDigest: newDigest, Snapshot: service.committed})
	view = frame(t, restarted, FrameInput{})
	if view.State != StateEnd || view.Progress.SealedEnding != "ending-dispute-registered" {
		t.Fatal("restart did not restore sealed ending")
	}
}

func TestLevelSessionEmptyThrowPublishesRefillReason(t *testing.T) {
	service, store, _ := levelSessionFixture(t, nil)
	loadFixture(t, service, store, campaign.Snapshot{})
	for range 5 {
		levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Throw}, {Action: settings.Throw, Pressed: true}}})
		for range 47 {
			levelSessionTick(t, service, simulation.PlayerCommand{})
		}
	}
	if service.world.FecesView(t.Context()).Portions != 0 {
		t.Fatal("fixture did not spend all five tally weights")
	}

	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Throw}, {Action: settings.Throw, Pressed: true}}})
	view := evidenceView(t, service)

	if view.Player.RejectionCode != "throw_empty" || view.Player.RejectionKey != "TXT-HUD-EMPTY" || view.Player.RejectionID != "TXT-HUD-EMPTY" {
		t.Fatalf("empty throw published the wrong refusal: %+v", view.Player)
	}
	entry, exists := service.levels.text.Entry(string(view.Player.RejectionKey))
	if !exists || entry.Text != "No tally weights. Refill at a marked chest." {
		t.Fatalf("empty throw has no matching English explanation: %+v", entry)
	}
}

func TestLevelSessionUnweightedPlatePublishesPhysicalReason(t *testing.T) {
	service, store, set := levelSessionFixture(t, nil)
	snapshot := levelProgressBefore(t, service, set, content.LevelPierNine)
	active, err := service.campaign.Accept(t.Context(), snapshot, content.TaskPassagePier)
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, active)
	levelWalk(t, service, 436)
	levelSettle(t, service)

	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Interact, Pressed: true}}})
	view := evidenceView(t, service)

	if view.Player.RejectionCode != "requires_weighted_plate" || view.Player.RejectionKey != "TXT-REASON-PLATE" || view.Player.RejectionID != "TXT-REASON-PLATE" {
		t.Fatalf("unweighted latch published the wrong refusal: %+v", view.Player)
	}
	entry, exists := service.levels.text.Entry(string(view.Player.RejectionKey))
	if !exists || entry.Text != "Weight the plate with a block or settled limb, then latch the gate." {
		t.Fatalf("unweighted latch has no matching English explanation: %+v", entry)
	}
}

func TestLevelSessionProjectileViewTracksThrowFlight(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, service, store, campaign.Snapshot{})
	levelWalk(t, service, 160)
	levelSettle(t, service)
	levelSessionTick(t, service, simulation.PlayerCommand{Aim: simulation.Vector{X: 1, Y: 0.5}, Edges: []simulation.PlayerEdge{{Action: settings.Throw, Pressed: true}}})
	for ticks := 0; ticks < 24 && len(service.world.CombatView(t.Context()).Projectiles) == 0; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	shots := service.world.CombatView(t.Context()).Projectiles
	if len(shots) != 1 || shots[0].ID != "player-1" || !shots[0].PlayerOwned {
		t.Fatalf("fixture did not release one tally weight: %+v", shots)
	}
	shot := shots[0]

	view := evidenceView(t, service)

	index := slices.IndexFunc(view.Entities, func(entity EntityView) bool { return entity.ID == "player-1" })
	if index < 0 {
		t.Fatal("live tally weight missing from frame entities")
	}
	entity := view.Entities[index]
	if entity.Kind != "projectile" || entity.Variant != "player:feces" || entity.Asset != "" || entity.X != shot.Position.X || entity.Y != shot.Position.Y {
		t.Fatalf("projectile identity or position lost: %+v", entity)
	}
	markerIndex := slices.IndexFunc(view.World.Markers, func(marker WorldMarker) bool { return marker.ID == "player-1" })
	if markerIndex < 0 {
		t.Fatal("live tally weight missing from world markers")
	}
	marker := view.World.Markers[markerIndex]
	if marker.Kind != "projectile" || marker.Key != "TXT-STATE-ACTIVE" || marker.Bounds.X != shot.Position.X || marker.Bounds.Y != shot.Position.Y {
		t.Fatalf("projectile marker lost its live position or typed state: %+v", marker)
	}
	levelSessionTick(t, service, simulation.PlayerCommand{})
	moving := evidenceView(t, service)
	index = slices.IndexFunc(moving.Entities, func(entity EntityView) bool { return entity.ID == "player-1" })
	if index < 0 || moving.Entities[index].X <= entity.X {
		t.Fatal("projectile view did not move with the flight")
	}
	for ticks := 0; ticks < 120 && len(service.world.CombatView(t.Context()).Projectiles) != 0; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	if len(service.world.CombatView(t.Context()).Projectiles) != 0 {
		t.Fatal("fixture projectile did not land")
	}
	landed := evidenceView(t, service)
	if slices.ContainsFunc(landed.Entities, func(entity EntityView) bool { return entity.ID == "player-1" }) || slices.ContainsFunc(landed.World.Markers, func(marker WorldMarker) bool { return marker.ID == "player-1" }) {
		t.Fatal("consumed projectile remained in the frame")
	}
}

func TestLevelSessionProjectileViewPublishesRangedShot(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, service, store, campaign.Snapshot{})
	levelWalk(t, service, 160)
	levelSettle(t, service)
	if err := service.world.AddEnemy(t.Context(), "quay-ranged", simulation.RangedEnemy, simulation.Rect{X: 500, Width: 28, Height: 58}); err != nil {
		t.Fatal(err)
	}
	for ticks := 0; ticks < 150 && len(service.world.CombatView(t.Context()).Projectiles) == 0; ticks++ {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	shots := service.world.CombatView(t.Context()).Projectiles
	if len(shots) != 1 || shots[0].PlayerOwned || shots[0].Attacker != "quay-ranged" {
		t.Fatalf("fixture did not release a ranged shot: %+v", shots)
	}
	shot := shots[0]

	view := evidenceView(t, service)

	index := slices.IndexFunc(view.Entities, func(entity EntityView) bool { return entity.ID == shot.ID })
	if index < 0 {
		t.Fatal("live ranged shot missing from frame entities")
	}
	entity := view.Entities[index]
	if entity.Kind != "projectile" || entity.Variant != "enemy:ranged" || entity.Asset != "" || entity.X != shot.Position.X || entity.Y != shot.Position.Y {
		t.Fatalf("ranged projectile identity or position lost: %+v", entity)
	}
	markerIndex := slices.IndexFunc(view.World.Markers, func(marker WorldMarker) bool { return marker.ID == shot.ID })
	if markerIndex < 0 || view.World.Markers[markerIndex].Key != "TXT-STATE-ACTIVE" {
		t.Fatal("ranged shot missing its typed world marker")
	}
}

func TestLevelSessionFreightMarkerTracksPushedTrolley(t *testing.T) {
	service, store, _ := levelSessionFixture(t, nil)
	active, err := service.campaign.Accept(t.Context(), campaign.Snapshot{}, content.TaskFreightQuay)
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, active)
	before := evidenceView(t, service)
	beforeIndex := slices.IndexFunc(before.World.Markers, func(marker WorldMarker) bool { return marker.ID == "quay-crate:object" })
	if beforeIndex < 0 {
		t.Fatal("fixture has no Freight marker")
	}

	for range 120 {
		levelSessionTick(t, service, simulation.PlayerCommand{Move: 1})
	}
	view := evidenceView(t, service)

	objects := service.world.Objects(t.Context())
	objectIndex := slices.IndexFunc(objects, func(object simulation.PuzzleObject) bool { return object.ID == "quay-crate" })
	if objectIndex < 0 || objects[objectIndex].Bounds.X <= before.World.Markers[beforeIndex].Bounds.X {
		t.Fatal("fixture did not push the Freight trolley")
	}
	index := slices.IndexFunc(view.World.Markers, func(marker WorldMarker) bool { return marker.ID == "quay-crate:object" })
	if index < 0 {
		t.Fatal("moved trolley lost its marker")
	}
	marker, bounds := view.World.Markers[index], objects[objectIndex].Bounds
	if marker.Bounds != (WorldRect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height}) || marker.Key != "TXT-STATE-WAITING" {
		t.Fatalf("Freight marker stayed at the authored spawn: %+v; live bounds: %+v", marker, bounds)
	}
}
