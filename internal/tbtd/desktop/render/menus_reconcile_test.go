// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ session.ProgressStore = (*menuProgressStore)(nil)

// menuProgressStore loads acknowledged progress and holds writes pending so a
// menu test cannot accidentally treat a proposed attempt reset as committed.
type menuProgressStore struct {
	snapshot campaign.Snapshot
	digest   string
	requests []session.ProgressInput
}

func (store *menuProgressStore) Submit(ctx context.Context, request session.ProgressRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.requests = append(store.requests, request.Data())
	return nil
}

func (store *menuProgressStore) Poll(ctx context.Context, id session.RequestID) (session.ProgressResult, error) {
	if err := ctx.Err(); err != nil {
		return session.ProgressResult{}, err
	}
	request := store.requests[len(store.requests)-1]
	data := session.ProgressResultData{ID: id, Status: session.StoragePending}
	if request.Kind == session.InspectActive || request.Kind == session.LoadActive || request.Kind == session.LoadCampaign {
		data.Status = session.StorageSucceeded
		data.Campaign = "00000000-0000-4000-8000-000000000001"
		data.Snapshot, data.Revision, data.RevisionKnown, data.PayloadDigest = store.snapshot, 5, true, store.digest
	}
	return session.NewProgressResult(ctx, data), nil
}

func TestSemanticNoticePresentationIgnoresFallbackProse(t *testing.T) {
	for _, test := range []struct {
		name string
		key  session.NoticeKey
		want string
	}{
		{name: "attempt recovery", key: session.NoticeAttemptWorkReset, want: "Uncertified attempt work resets; saved receipts and checkpoints remain."},
		{name: "live rollback", key: session.NoticeLiveWorkReset, want: "Live position and uncertified work reset; saved receipts and checkpoints remain."},
		{name: "incremental destination", key: session.NoticeNextLevelUnavailable, want: "The next level is not installed. Your exit is saved."},
		{name: "discarded event", key: session.NoticeEventDiscarded, want: "Discarded: Freight — Lantern Quay"},
		{name: "installed event", key: session.NoticeEventAlreadySaved, want: "Already saved: Freight — Lantern Quay"},
		{name: "no semantic message", key: session.NoticeNoMessage},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, prose := range []string{"", "The next level is not installed. Your exit is saved.", "Different localized prose / private/technical-label"} {
				ui := englishInterface(t)
				view := frameView(t, session.FrameViewData{State: session.StatePause, NoticeKey: test.key, Notice: prose, NoticeKind: session.NoticeDiscarded, NoticeEvent: "t-freight-quay"})

				err := ui.Advance(t.Context(), view, 0)
				if err != nil {
					t.Fatal(err)
				}
				screen, err := ui.Plan(t.Context(), view)
				if err != nil {
					t.Fatal(err)
				}

				if screen.Notice != test.want {
					t.Fatalf("fallback %q selected notice %q, want %q", prose, screen.Notice, test.want)
				}
			}
		})
	}
}

func TestUnknownSemanticNoticeFailsClosed(t *testing.T) {
	ui := englishInterface(t)
	view := frameView(t, session.FrameViewData{NoticeKey: "unknown-outcome", Notice: "Uncertified attempt work resets; saved receipts and checkpoints remain."})

	err := ui.Advance(t.Context(), view, 0)

	if !content.ErrInvalid.Has(err) || len(ui.notices) != 0 {
		t.Fatalf("unknown notice used fallback prose: %v", err)
	}
}

func TestContextualRecoveryMenuInvokesSession(t *testing.T) {
	for _, test := range []struct {
		name   string
		action session.MenuAction
		label  string
	}{
		{name: "retrieve", action: session.RecoverLimbs, label: "Retrieve loose limbs"},
		{name: "attempt reset", action: session.RecoveryReset, label: "Reset attempt"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			owner, err := campaign.New(t.Context(), ui.campaign)
			if err != nil {
				t.Fatal(err)
			}
			snapshot := menuProgressBefore(t, ui, owner, content.LevelBrassStairs)
			snapshot, err = owner.Accept(t.Context(), snapshot, content.TaskDepositStairs)
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err = owner.Checkpoint(t.Context(), snapshot, "stairs-test")
			if err != nil {
				t.Fatal(err)
			}
			service, store, _ := loadMenuSession(t, ui, owner, snapshot)
			menuFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: "resume"}}})
			for range 2 {
				menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60})
			}
			// Removing both arms leaves the grafts on the floor rather than
			// carried; recovery deliberately leaves a carried payload alone.
			for _, socket := range []settings.Action{settings.SelectLeftArm, settings.SelectRightArm} {
				menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60, Edges: []session.ActionEdge{{Action: socket, Kind: session.Pressed}, {Action: settings.RemoveLimb, Kind: session.Pressed}}})
				for range 30 {
					menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60})
				}
				menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60, Edges: []session.ActionEdge{{Action: socket, Kind: session.Released}, {Action: settings.RemoveLimb, Kind: session.Released}}})
			}
			// Stay within the safe anchor's reach while leaving the limbs
			// behind, so successful retrieval must visibly move them.
			for range 4 {
				menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60, Values: []session.ActionValue{{Action: settings.MoveRight, X: 1}}})
			}
			menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60, Values: []session.ActionValue{{Action: settings.MoveRight}}})
			paused := menuFrame(t, service, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Pause, Kind: session.Pressed}}})
			before := paused.Data(t.Context())
			if before.State != session.StatePause || before.Player.Limbs != [4]bool{false, false, true, true} || !slices.ContainsFunc(before.Entities, func(entity session.EntityView) bool { return entity.Kind == "limb" }) {
				t.Fatal("recovery preparation did not leave loose limbs at the safe hoist anchor")
			}
			requests := len(store.requests)

			openJournal(t, ui, paused)
			result := selectMenuAction(t, ui, service, paused, test.action, "stairs-test")

			after := result.Data(t.Context())
			if !reflect.DeepEqual(before.Progress, after.Progress) {
				t.Fatal("contextual recovery published unacknowledged campaign work")
			}
			if test.action == session.RecoveryReset {
				last := store.requests[len(store.requests)-1]
				attempt, active := last.Proposal.ActiveAttempt()
				if after.Save != session.SavePending || len(store.requests) != requests+1 || last.Kind != session.CommitProgress || !active || attempt.Number != 2 {
					t.Fatal("menu reset did not reach the session's durable attempt boundary")
				}
			} else {
				index := slices.IndexFunc(after.Entities, func(entity session.EntityView) bool { return entity.Kind == "limb" })
				oldIndex := slices.IndexFunc(before.Entities, func(entity session.EntityView) bool { return entity.Kind == "limb" })
				if index < 0 || oldIndex < 0 || len(store.requests) != requests || before.Player.Limbs != after.Player.Limbs || (before.Entities[oldIndex].X == after.Entities[index].X && before.Entities[oldIndex].Y == after.Entities[index].Y) {
					t.Fatal("menu retrieval did not move the loose limb without attaching, regenerating or saving it")
				}
			}
			openJournal(t, ui, paused)
			screen, planErr := ui.Plan(t.Context(), paused)
			if planErr != nil {
				t.Fatal(planErr)
			}
			if !slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Action == test.action && item.Label == test.label }) {
				t.Fatalf("contextual action lacks a readable label: %+v", screen.Items)
			}
		})
	}
}

func TestEvidenceMenuUsesPublishedChoicesAndDisarmsWithdrawnRereads(t *testing.T) {
	for _, test := range []struct {
		name  string
		scene session.SceneView
	}{
		{name: "queued scene"},
		{name: "paused current scene", scene: session.SceneView{ID: "gate-conversation", Unit: "counter", Kind: content.UnitDialogue, Paused: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			owner, err := campaign.New(t.Context(), ui.campaign)
			if err != nil {
				t.Fatal(err)
			}
			snapshot := menuProgressBefore(t, ui, owner, content.LevelCountingHouseGate)
			menu := []session.MenuItem{{Action: session.RereadObservation, Target: string(content.ObservationBrassStairs), Label: "Stairs papers"}}
			available, err := session.NewFrameView(t.Context(), session.FrameViewData{State: session.StatePause, Menu: menu}, snapshot, "00000000-0000-4000-8000-000000000001", 5)
			if err != nil {
				t.Fatal(err)
			}
			ui.section = "evidence"
			stale, err := ui.Plan(t.Context(), available)
			if err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(stale.Items, func(item Item) bool { return item.Action == session.RereadObservation })
			if index < 0 || len(stale.Items) != 2 {
				t.Fatal("evidence index invented unpublished saved observations or omitted the published choice")
			}
			withheld, err := session.NewFrameView(t.Context(), session.FrameViewData{State: session.StatePause, Scene: test.scene}, snapshot, "00000000-0000-4000-8000-000000000001", 5)
			if err != nil {
				t.Fatal(err)
			}

			ui.SetFocus(stale, index)
			press, err := session.NewFrameCommand(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.MenuConfirm, Kind: session.Pressed}}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = ui.Navigate(t.Context(), available, press, input.Point{}, measuredEnglish); err != nil {
				t.Fatal(err)
			}
			release, err := session.NewFrameCommand(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.MenuConfirm, Kind: session.Released}}})
			if err != nil {
				t.Fatal(err)
			}

			command, err := ui.Navigate(t.Context(), withheld, release, input.Point{}, measuredEnglish)
			if err != nil {
				t.Fatal(err)
			}

			if len(command.Data(t.Context()).Selections) != 0 {
				t.Fatal("confirmation release dispatched a withdrawn reread")
			}
			screen, err := ui.Plan(t.Context(), withheld)
			if err != nil {
				t.Fatal(err)
			}
			if slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Action == session.RereadObservation }) {
				t.Fatal("evidence panel rebuilt a withheld action from saved progress")
			}
			restored, err := ui.Plan(t.Context(), available)
			if err != nil {
				t.Fatal(err)
			}
			if !ui.SetFocus(restored, index) {
				t.Fatal("published reread did not return")
			}
			if selection, sent := ui.Activate(restored); !sent || selection.Target != string(content.ObservationBrassStairs) {
				t.Fatal("returned reread cannot be selected")
			}
		})
	}
}

func TestRecordedEvidencePlayerPathPausesHazardsAndSupportsSkipping(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	owner, err := campaign.New(t.Context(), ui.campaign)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := menuProgressBefore(t, ui, owner, content.LevelCountingHouseGate)
	service, store, queued := loadMenuSession(t, ui, owner, snapshot)
	ui.section = "evidence"
	queuedScreen, err := ui.Plan(t.Context(), queued)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(queuedScreen.Items, func(item Item) bool { return item.Action == session.RereadObservation }) {
		t.Fatal("restoration's queued scene exposed a reread")
	}
	ui.section = ""
	view := menuFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: "resume"}}})
	for range 64 {
		if view.Data(t.Context()).State != session.StateScene {
			break
		}
		view = selectMenuAction(t, ui, service, view, "scene_advance", "")
	}
	if view.Data(t.Context()).State != session.StateActive {
		t.Fatal("ordinary play did not become available after the queued conversation")
	}
	view = menuFrame(t, service, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Pause, Kind: session.Pressed}}})
	progress, requests := view.Data(t.Context()).Progress, len(store.requests)

	for _, id := range []content.ObservationID{content.ObservationBrassStairs, content.ObservationTallyLoft, content.ObservationPierNine} {
		openJournal(t, ui, view)
		view = selectMenuAction(t, ui, service, view, "ui_evidence", "")
		view = selectMenuAction(t, ui, service, view, session.RereadObservation, string(id))
		reading := view.Data(t.Context())
		if reading.State != session.StateScene || !reading.Scene.Paused || !reading.Scene.Replay || !reading.Scene.CanSkip || reading.Scene.Observation != id {
			t.Fatalf("player evidence choice did not open a safe recorded replay: %+v", reading.Scene)
		}
		if _, err = ui.Plan(t.Context(), view); err != nil {
			t.Fatal(err)
		}
		tick := reading.World.Tick
		for range 60 {
			view = menuFrame(t, service, session.FrameInput{Elapsed: time.Second / 60})
			waiting := view.Data(t.Context())
			if waiting.State != session.StateScene || waiting.World.Tick != tick {
				t.Fatal("reading evidence ended the replay or advanced the hazard clock")
			}
		}
		for range 8 {
			if view.Data(t.Context()).State != session.StateScene {
				break
			}
			view = selectMenuAction(t, ui, service, view, session.SkipLevelScene, "")
		}
		if view.Data(t.Context()).State != session.StatePause {
			t.Fatal("skip did not return to the player's pause menu")
		}
	}

	if !reflect.DeepEqual(progress, view.Data(t.Context()).Progress) || len(store.requests) != requests {
		t.Fatal("evidence rereading or skipping changed saved progress")
	}
}

func TestEndingReplayHasDistinctPlayerLabel(t *testing.T) {
	ui := englishInterface(t)
	view := frameView(t, session.FrameViewData{State: session.StateEnd})

	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	reread, err := ui.levelAction(t.Context(), session.MenuItem{Action: session.RereadObservation, Label: "Pier Nine"})
	if err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(screen.Items, func(item Item) bool { return item.Action == session.ReplayLevelEnding })
	if index < 0 || screen.Items[index].Label != "Replay ending" || reread.Label != "Reread recorded evidence — Pier Nine" {
		t.Fatalf("ending and evidence replay are not distinguished: %+v / %+v", screen.Items, reread)
	}
	ui.SetFocus(screen, index)
	if selection, sent := ui.Activate(screen); !sent || selection.Action != session.ReplayLevelEnding {
		t.Fatal("ending label did not retain its separate action")
	}
}

func TestMutedEvidenceAndRecoveryLayoutAtMinimumWindow(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	for _, size := range []int{100, 125, 150} {
		ui.values.Interface.TextSize = size
		for _, document := range ui.levels.Levels {
			if document.Level.ID != content.LevelBrassStairs && document.Level.ID != content.LevelTallyLoft && document.Level.ID != content.LevelPierNine {
				continue
			}
			for _, scene := range document.Scenes {
				for _, unit := range scene.Units {
					data := session.FrameViewData{
						State:  session.StateScene,
						Scene:  session.SceneView{ID: scene.ID, Unit: unit.ID, Kind: unit.Kind, Paused: true, CanSkip: true},
						Texts:  []session.TextView{{ID: unit.Text, Kind: unit.Kind, Speaker: unit.Speaker, Perceiver: unit.Perceiver, Evidence: unit.Evidence}},
						Player: session.PlayerView{RejectionKey: content.RejectionRegenEvidence},
					}
					view := frameView(t, data)

					screen, err := ui.Plan(t.Context(), view)
					if err != nil {
						t.Fatal(err)
					}
					rows, err := ui.MenuLayout(t.Context(), screen, measuredEnglish)
					if err != nil {
						t.Fatal(err)
					}

					assertReadableRows(t, rows, float64(size)*24/100)
					if screen.Warning != "[X] Save the proof before regenerating." || len(screen.Lines) == 0 || !slices.ContainsFunc(rows, func(row LayoutRow) bool { return row.ItemIndex == 1 && row.Text == "Skip scene" }) {
						t.Fatal("muting hid mandatory prose, a non-color refusal or the replay control")
					}
					if unit.Kind == content.UnitCaption && !strings.HasPrefix(screen.Lines[0], "Sol perceives: ") {
						t.Fatal("caption lost its subjective perceiver")
					}
					assertMenuProsePages(t, ui, screen, float64(size)*24/100)
				}
			}
		}
	}
}

func TestMutedContextualAndEvidenceMenusAtMinimumWindow(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	owner, err := campaign.New(t.Context(), ui.campaign)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := menuProgressBefore(t, ui, owner, content.LevelCountingHouseGate)
	menu := []session.MenuItem{
		{Action: session.RecoverLimbs, ID: "TXT-CTRL-INTERACT", Target: "stairs-test"},
		{Action: session.RecoveryReset, ID: "TXT-LED-RESET", Target: "stairs-test"},
	}
	for _, observation := range snapshot.Data(t.Context()).Observations {
		menu = append(menu, session.MenuItem{Action: session.RereadObservation, Target: string(observation.ID), Label: "Recorded paper"})
	}
	view, err := session.NewFrameView(t.Context(), session.FrameViewData{State: session.StatePause, Menu: menu}, snapshot, "00000000-0000-4000-8000-000000000001", 5)
	if err != nil {
		t.Fatal(err)
	}

	for _, size := range []int{100, 125, 150} {
		ui.values.Interface.TextSize = size
		ui.section = "journal"
		screen, planErr := ui.Plan(t.Context(), view)
		if planErr != nil {
			t.Fatal(planErr)
		}
		for index := range screen.Items {
			screen.Focus = index
			rows, layoutErr := ui.MenuLayout(t.Context(), screen, measuredEnglish)
			if layoutErr != nil {
				t.Fatal(layoutErr)
			}
			assertReadableRows(t, rows, float64(size)*24/100)
			if !slices.ContainsFunc(rows, func(row LayoutRow) bool { return row.Focused && row.ItemIndex == index }) {
				t.Fatal("minimum window hid the focused contextual control")
			}
		}
		ui.section = "evidence"
		screen, planErr = ui.Plan(t.Context(), view)
		if planErr != nil {
			t.Fatal(planErr)
		}
		rows, layoutErr := ui.MenuLayout(t.Context(), screen, measuredEnglish)
		if layoutErr != nil {
			t.Fatal(layoutErr)
		}
		assertReadableRows(t, rows, float64(size)*24/100)
		seen := make(map[int]bool)
		for _, row := range rows {
			if row.ItemIndex >= 0 {
				seen[row.ItemIndex] = true
			}
		}
		if len(seen) != 5 || len(screen.Items) != 5 {
			t.Fatal("recorded evidence index is not visible on one screen")
		}
	}
}

func assertMenuProsePages(t *testing.T, ui *Interface, screen Screen, size float64) {
	t.Helper()
	var prose []string
	for page := range 128 {
		ui.detailPage = page
		rows, err := ui.MenuLayout(t.Context(), screen, measuredEnglish)
		if err != nil {
			t.Fatal(err)
		}
		assertReadableRows(t, rows, size)
		last := true
		for _, row := range rows {
			if row.ItemIndex == -2 && !row.LastPage {
				last = false
			}
			if row.ItemIndex == -1 && ((screen.panel == panelDialogue && row.Y >= 480) || (screen.panel == panelCard && row.X == 240)) {
				prose = append(prose, row.Text)
			}
		}
		if last {
			break
		}
	}
	ui.detailPage = 0
	got := strings.Join(strings.Fields(strings.Join(prose, " ")), " ")
	want := strings.Join(strings.Fields(strings.Join(screen.Lines, " ")), " ")
	if got != want {
		t.Fatalf("manual paging lost muted-readable prose: got %q, want %q", got, want)
	}
}

func menuProgressBefore(t *testing.T, ui *Interface, owner *campaign.Campaign, destination content.LocationID) campaign.Snapshot {
	t.Helper()
	var snapshot campaign.Snapshot
	for _, document := range ui.levels.Levels {
		if document.Level.ID == destination {
			return snapshot
		}
		for _, task := range document.Tasks {
			for _, observation := range document.Observations {
				if !slices.ContainsFunc(task.Prerequisites, func(prerequisite content.Prerequisite) bool {
					return prerequisite.Kind == content.PrerequisiteObservation && prerequisite.ID == content.PrerequisiteID(observation.ID)
				}) {
					continue
				}
				observed, err := owner.Observe(t.Context(), snapshot, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
				if err != nil {
					t.Fatal(err)
				}
				snapshot = observed
			}
			active, err := owner.Accept(t.Context(), snapshot, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, exists := active.ActiveAttempt()
			if !exists {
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
			snapshot, _, err = owner.Apply(t.Context(), active, event)
			if err != nil {
				t.Fatal(err)
			}
		}
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
		}
		var err error
		snapshot, err = owner.ExitLevel(t.Context(), snapshot, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("missing menu fixture destination")
	return campaign.Snapshot{}
}

func loadMenuSession(t *testing.T, ui *Interface, owner *campaign.Campaign, snapshot campaign.Snapshot) (*session.Service, *menuProgressStore, session.FrameView) {
	t.Helper()
	payload, err := json.Marshal(snapshot.Data(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	store := &menuProgressStore{snapshot: snapshot, digest: hex.EncodeToString(digest[:])}
	service, err := session.NewWithLevels(t.Context(), owner, ui.campaign, store, ui.texts)
	if err != nil {
		t.Fatal(err)
	}
	menuFrame(t, service, session.FrameInput{Selections: []session.MenuSelection{{Action: "continue"}}})
	view := menuFrame(t, service, session.FrameInput{})
	if view.Data(t.Context()).State != session.StatePause {
		t.Fatalf("saved fixture did not restore: %+v", view.Data(t.Context()))
	}
	return service, store, view
}

func menuFrame(t *testing.T, service *session.Service, data session.FrameInput) session.FrameView {
	t.Helper()
	command, err := session.NewFrameCommand(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.HandleFrame(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

// selectMenuAction exercises the same press/release translation used by the
// desktop, then hands its emitted command to the real session boundary.
func selectMenuAction(t *testing.T, ui *Interface, service *session.Service, view session.FrameView, action session.MenuAction, target string) session.FrameView {
	t.Helper()
	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(screen.Items, func(item Item) bool { return item.Action == action && item.Target == target })
	if !ui.SetFocus(screen, index) {
		t.Fatalf("player action %s/%s is absent: %+v", action, target, screen.Items)
	}
	for _, kind := range []session.EdgeKind{session.Pressed, session.Released} {
		command, commandErr := session.NewFrameCommand(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.MenuConfirm, Kind: kind}}})
		if commandErr != nil {
			t.Fatal(commandErr)
		}
		command, commandErr = ui.Navigate(t.Context(), view, command, input.Point{}, measuredEnglish)
		if commandErr != nil {
			t.Fatal(commandErr)
		}
		if kind == session.Pressed {
			if len(command.Data(t.Context()).Selections) != 0 {
				t.Fatal("menu dispatched before confirmation release")
			}
			continue
		}
		if action == "ui_evidence" {
			if len(command.Data(t.Context()).Selections) != 0 {
				t.Fatal("local evidence index dispatched a session action")
			}
			return view
		}
		if len(command.Data(t.Context()).Selections) != 1 || command.Data(t.Context()).Selections[0] != (session.MenuSelection{Action: action, Target: target}) {
			t.Fatalf("menu did not dispatch the selected action: %+v", command.Data(t.Context()).Selections)
		}
		view, err = service.HandleFrame(t.Context(), command)
		if err != nil {
			t.Fatal(err)
		}
	}
	return view
}
