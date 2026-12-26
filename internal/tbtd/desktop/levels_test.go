// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/platform"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

const desktopRouteTick = (time.Second + session.TickRate - 1) / session.TickRate

func installedContent(t *testing.T) fstest.MapFS {
	t.Helper()
	return checkoutContentFiles(t, "content", "internal/tbtd/content", "internal/tbtd/campaign")
}

func checkoutContentFiles(t *testing.T, sources ...string) fstest.MapFS {
	t.Helper()
	filesystem := os.DirFS(testConfig(t).ContentDir)
	files := make(fstest.MapFS)
	for _, source := range sources {
		if err := fs.WalkDir(filesystem, source, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || name == "content/manifest.json" {
				return nil
			}
			data, err := fs.ReadFile(filesystem, name)
			if err != nil {
				return err
			}
			files[name] = &fstest.MapFile{Data: data, Mode: 0600}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func contentDirectory(t *testing.T, files fstest.MapFS) string {
	t.Helper()
	directory := t.TempDir()
	for name, file := range files {
		target := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, file.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestInstalledLevelsAndEnglishValidation(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*testing.T, fstest.MapFS)
		fail   bool
	}{
		{name: "complete campaign"},
		{name: "missing later level", fail: true, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			delete(files, "content/data/levels/closing-seal.json")
		}},
		{name: "missing shared key", fail: true, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			file := files["content/catalogue/en/interface.json"]
			file.Data = bytes.ReplaceAll(file.Data, []byte("TXT-MENU-CONTINUE"), []byte("TXT-MENU-UNUSED"))
		}},
		{name: "missing level key", fail: true, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			delete(files, "content/catalogue/en/levels/lantern-quay.json")
		}},
		{name: "invalid present reference", fail: true, change: func(t *testing.T, files fstest.MapFS) {
			t.Helper()
			file := files["content/data/levels/lantern-quay.json"]
			file.Data = bytes.ReplaceAll(file.Data, []byte("brass-stairs"), []byte("unregistered-destination"))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := checkoutContentFiles(t, "content/data", "content/catalogue")
			if test.change != nil {
				test.change(t, files)
			}

			definitions, text, err := loadLevelContent(t.Context(), files)
			if (err != nil) != test.fail {
				t.Fatalf("load: %v", err)
			}

			if test.fail {
				if definitions != nil || text != nil {
					t.Fatal("invalid content published")
				}
				return
			}
			set, err := definitions.LevelData(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(set.Levels) != 10 || len(set.Bosses) != 2 || set.Levels[0].Level.ID != "lantern-quay" {
				t.Fatalf("unexpected installed inventory: %+v", set)
			}
			if err = set.Validate(content.Complete, text); err != nil {
				t.Fatal(err)
			}
			entry, ok := text.Entry("TXT-REASON-REGEN-EVIDENCE")
			if !ok || entry.Text != "Save the proof before regenerating." {
				t.Fatalf("RF-12 catalogue contract: %+v", entry)
			}
		})
	}
}

func TestDesktopForwardsAssetModeAndRollsBack(t *testing.T) {
	for _, mode := range []content.VerifyMode{content.VerifyRelease, content.VerifyDevelopmentProxy} {
		t.Run(string(mode), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			config := testConfig(t)
			config.AssetMode = mode
			window := &recordingWindow{}
			failure := errors.New("asset acquisition stopped")
			var received content.VerifyMode
			load := func(_ context.Context, _ fs.FS, _ *content.Manifest, _ assets.ThreadID, _ []string, policy content.VerifyMode) (*assets.Cache, error) {
				received = policy
				return nil, failure
			}
			files := filesystemBoundary{open: os.OpenRoot, create: platform.CreateRoot, close: func(root *os.Root) error { return root.Close() }}

			program, err := newWithAssetLoader(t.Context(), config, files, window, load)
			if !errors.Is(err, failure) {
				t.Fatalf("asset acquisition: %v", err)
			}

			if program != nil || received != mode || window.title != "The Last Receipt" || window.closed != 1 {
				t.Fatalf("mode/title/rollback: %q, %+v", received, window)
			}
			root, err := platform.OpenRoot(t.Context(), config.DataDir)
			if err != nil {
				t.Fatal(err)
			}
			lock, err := root.LockProfile(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if err = errors.Join(lock.Close(), root.Close()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func composedProgram(t *testing.T, config Config) *Program {
	t.Helper()
	program, err := testNew(t.Context(), config, &recordingWindow{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := program.Close(); err != nil {
			t.Error(err)
		}
	})
	return program
}

// drainProgress exercises the real serialized writer without polling time or
// running a native frame loop. Close drains accepted work and joins the worker.
func drainProgress(t *testing.T, program *Program, input session.ProgressInput) session.ProgressResultData {
	t.Helper()
	request, err := session.NewProgressRequest(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if err = program.store.Submit(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	pending, err := program.store.Poll(t.Context(), input.ID)
	if err != nil || pending.Data(t.Context()).Status != session.StoragePending {
		t.Fatalf("request did not remain pending before worker execution: %v", err)
	}
	if err = program.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := program.store.Poll(t.Context(), input.ID)
	if err != nil {
		t.Fatal(err)
	}
	data := result.Data(t.Context())
	if data.Status != session.StorageSucceeded {
		t.Fatalf("storage result: %+v", data)
	}
	return data
}

func composedFrame(t *testing.T, program *Program, input session.FrameInput) session.FrameViewData {
	t.Helper()
	command, err := session.NewFrameCommand(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	view, err := program.session.HandleFrame(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}
	return view.Data(t.Context())
}

func TestComposedLevelSessionRestoresAcknowledgedFreight(t *testing.T) {
	config := testConfig(t)
	// The composition must work without the committed generated artifact.
	config.ContentDir = contentDirectory(t, installedContent(t))
	first := composedProgram(t, config)
	created := drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})
	owner, err := campaign.New(t.Context(), first.definitions)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := owner.Prepare(t.Context(), created.Snapshot, campaign.Transition{CampaignID: string(created.Campaign), Sequence: 1, Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: content.TaskFreightQuay}})
	if err != nil {
		t.Fatal(err)
	}
	second := composedProgram(t, config)
	ack := drainProgress(t, second, session.ProgressInput{ID: "accept", Kind: session.CommitProgress, Campaign: created.Campaign, ExpectedRevision: created.Revision, ExpectedDigest: created.PayloadDigest, Operation: session.OperationID{Event: "freight-accept", Sequence: 1}, Proposal: accepted})
	set, err := first.definitions.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	task := set.Levels[0].Tasks[0]
	attempt, active := accepted.ActiveAttempt()
	if !active {
		t.Fatal("accepted ticket is not active")
	}
	certification := campaign.Certification{Deed: task.ID, Attempt: attempt.Number, Evidence: string(task.Evidence), Trigger: string(task.ReceiptText), HoldMilliseconds: 300}
	for _, binding := range task.Bindings {
		if binding.Role == content.RoleTerminal {
			certification.Terminal = binding.Object
		} else {
			certification.EvidenceObjects = append(certification.EvidenceObjects, binding.Object)
		}
	}
	proposal, err := owner.Prepare(t.Context(), accepted, campaign.Transition{CampaignID: string(created.Campaign), Sequence: 2, Certification: &campaign.CertificationCandidate{Completed: true, Event: certification}})
	if err != nil {
		t.Fatal(err)
	}
	third := composedProgram(t, config)
	drainProgress(t, third, session.ProgressInput{ID: "certify", Kind: session.CommitProgress, Campaign: created.Campaign, ExpectedRevision: ack.Revision, ExpectedDigest: ack.PayloadDigest, Operation: session.OperationID{Event: "freight-certify", Sequence: 2}, Proposal: proposal})
	restarted := composedProgram(t, config)

	pending := composedFrame(t, restarted, session.FrameInput{Selections: []session.MenuSelection{{Action: "continue"}}})
	if err = restarted.Close(); err != nil {
		t.Fatal(err)
	}
	restored := composedFrame(t, restarted, session.FrameInput{})

	if pending.State != session.StateRestoring || len(pending.Progress.Receipts) != 0 {
		t.Fatalf("unacknowledged restore leaked progress: %+v", pending)
	}
	if restored.State != session.StatePause || restored.Progress.Level != "lantern-quay" || restored.Progress.Anchor != "quay-work" || len(restored.Progress.Receipts) != 1 || restored.Progress.Receipts[0].Deed != "t-freight-quay" {
		t.Fatalf("composed restoration: %+v", restored)
	}
	if restored.Progress.Receipts[0].Text != "FREIGHT DELIVERED. Fee approved. Loan deduction recorded. Witness: Varga. Cross-reference: Pier Nine clearance." {
		t.Fatal("restored receipt is not English screenplay text")
	}
	group, err := restarted.levelLoadGroup(t.Context(), restored.World.Location)
	if err != nil || group != "level-lantern-quay" {
		t.Fatalf("current group: %q, %v", group, err)
	}
	if _, err = restarted.levelLoadGroup(t.Context(), "unregistered"); err == nil {
		t.Fatal("unknown level selected an asset group")
	}
	view := composedFrame(t, restarted, session.FrameInput{Selections: []session.MenuSelection{{Action: "resume"}}})
	if view.State != session.StateScene || len(view.Texts) == 0 {
		t.Fatalf("restored level scenes are unreachable: %+v", view)
	}
	data, err := os.ReadFile(filepath.Join(config.DataDir, "campaigns", string(created.Campaign), "progress.a.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Magic         string                    `json:"magic"`
		Schema        int                       `json:"schema_version"`
		Compatibility persistence.Compatibility `json:"compatibility"`
	}
	if err = json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := content.ManifestBytes(t.Context(), first.manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(manifestBytes)
	if envelope.Magic != "THE-LAST-RECEIPT-SAVE" || envelope.Schema != 2 || envelope.Compatibility.ContentVersion != "the-last-receipt-1" || envelope.Compatibility.ManifestDigest != hex.EncodeToString(digest[:]) {
		t.Fatalf("wrong product or runtime digest: %+v", envelope)
	}
}

// desktopRoute uses the native loop's navigation and session boundaries without
// acquiring a display. Only the serialized disk writer runs asynchronously.
type desktopRoute struct {
	t       *testing.T
	program *Program
	view    session.FrameView
}

func newDesktopRoute(t *testing.T, config Config) *desktopRoute {
	t.Helper()
	program := composedProgram(t, config)
	values := settings.Defaults(t.Context())
	sampler, err := input.New(t.Context(), values, func() uint64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	program.sampler, program.values = sampler, values
	program.ui, err = render.NewLevelInterface(t.Context(), program.texts, program.definitions, sampler, values)
	if err != nil {
		t.Fatal(err)
	}
	view, err := session.NewFrameView(t.Context(), session.FrameViewData{State: session.StateTitle}, campaign.Snapshot{}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	program.mu.Lock()
	program.startWriter(t.Context())
	program.mu.Unlock()
	return &desktopRoute{t: t, program: program, view: view}
}

func (route *desktopRoute) frame(frame session.FrameInput) session.FrameViewData {
	route.t.Helper()
	ctx := route.t.Context()
	if frame.Values == nil {
		frame.Values = []session.ActionValue{{Action: settings.MoveRight}, {Action: settings.MoveLeft}, {Action: settings.Down}}
	}
	command, err := session.NewFrameCommand(ctx, frame)
	if err != nil {
		route.t.Fatal(err)
	}
	command, err = route.program.ui.Navigate(ctx, route.view, command, input.Point{X: -1, Y: -1}, func(text string, size float64) float64 { return float64(len(text)) * size / 2 })
	if err != nil {
		route.t.Fatal(err)
	}
	route.view, err = route.program.handleFrame(ctx, command)
	if err != nil {
		route.t.Fatal(err)
	}
	if err = route.program.ui.Advance(ctx, route.view, frame.Elapsed); err != nil {
		route.t.Fatal(err)
	}
	return route.view.Data(ctx)
}

func (route *desktopRoute) data() session.FrameViewData {
	route.t.Helper()
	return route.view.Data(route.t.Context())
}

func (route *desktopRoute) tap(action settings.Action) session.FrameViewData {
	route.t.Helper()
	route.frame(session.FrameInput{Edges: []session.ActionEdge{{Action: action, Kind: session.Pressed}}})
	return route.frame(session.FrameInput{Edges: []session.ActionEdge{{Action: action, Kind: session.Released}}})
}

func (route *desktopRoute) choose(action session.MenuAction, target string) session.FrameViewData {
	route.t.Helper()
	for range 32 {
		screen, err := route.program.ui.Plan(route.t.Context(), route.view)
		if err != nil {
			route.t.Fatal(err)
		}
		if len(screen.Items) > 0 {
			item := screen.Items[screen.Focus]
			if item.Action == action && item.Target == target {
				if item.DisabledReason != "" {
					route.t.Fatalf("disabled route action: %+v", item)
				}
				return route.tap(settings.MenuConfirm)
			}
		}
		route.tap(settings.MenuDown)
	}
	route.t.Fatalf("desktop action not reachable: %s %s: %+v", action, target, route.data())
	return session.FrameViewData{}
}

func (route *desktopRoute) acknowledged() session.FrameViewData {
	route.t.Helper()
	synctest.Wait()
	return route.frame(session.FrameInput{})
}

func (route *desktopRoute) start() {
	route.t.Helper()
	route.choose("ui_adult_continue", "")
	route.acknowledged()
	route.choose("continue", "")
	view := route.acknowledged()
	if view.State != session.StatePause {
		route.t.Fatalf("restore did not pause: %+v", view)
	}
}

func (route *desktopRoute) step(direction float64, edges ...session.ActionEdge) session.FrameViewData {
	route.t.Helper()
	return route.frame(session.FrameInput{Elapsed: desktopRouteTick, Values: []session.ActionValue{{Action: settings.MoveRight, X: max(0, direction)}, {Action: settings.MoveLeft, X: max(0, -direction)}, {Action: settings.Down}}, Edges: edges})
}

func (route *desktopRoute) until(direction float64, reached func(session.FrameViewData) bool) {
	route.t.Helper()
	for range 2400 {
		if reached(route.data()) {
			return
		}
		if route.data().State != session.StateActive {
			route.t.Fatalf("route stopped before reaching destination: %+v", route.data())
		}
		route.step(direction)
	}
	route.t.Fatalf("route destination not reached: %+v", route.data())
}

func (route *desktopRoute) playerX() float64 {
	route.t.Helper()
	for _, entity := range route.data().Entities {
		if entity.ID == "player" {
			return entity.X
		}
	}
	route.t.Fatal("player not published")
	return 0
}

func (route *desktopRoute) walk(x float64) {
	route.t.Helper()
	for range 2400 {
		if math.Abs(route.playerX()-x) <= 3 {
			route.step(0)
			return
		}
		direction := 1.0
		if route.playerX() > x {
			direction = -1
		}
		route.step(direction)
		if route.data().State != session.StateActive {
			route.t.Fatalf("walk interrupted: %+v", route.data())
		}
	}
	route.t.Fatalf("walk did not reach %.1f", x)
}

func (route *desktopRoute) readScenes() []session.TextView {
	route.t.Helper()
	var units []session.TextView
	for range 32 {
		if route.data().State != session.StateScene {
			return units
		}
		units = append(units, route.data().Texts...)
		route.tap(settings.MenuConfirm)
	}
	route.t.Fatal("scene did not finish")
	return nil
}

func (route *desktopRoute) enter(section string) {
	route.t.Helper()
	route.tap(settings.Pause)
	route.choose("ui_journal", "")
	route.choose(session.EnterLevelSection, section)
	route.choose("resume", "")
}

func (route *desktopRoute) holdTerminal() {
	route.t.Helper()
	route.until(0, func(view session.FrameViewData) bool {
		return view.Player.Grounded && view.Player.Velocity == (session.Point{})
	})
	route.step(0, session.ActionEdge{Action: settings.Interact, Kind: session.Released}, session.ActionEdge{Action: settings.Interact, Kind: session.Pressed})
	for range 35 {
		route.step(0)
	}
	if route.data().State != session.StatePause {
		route.t.Fatalf("terminal did not offer a choice: %+v", route.data())
	}
	route.frame(session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
}

func TestDesktopControlsCompleteAndRestoreQuayFreight(t *testing.T) {
	config := testConfig(t)

	synctest.Test(t, func(t *testing.T) {
		route := newDesktopRoute(t, config)
		route.choose("ui_adult_continue", "")
		empty := route.acknowledged()
		screen, err := route.program.ui.Plan(t.Context(), route.view)
		if err != nil {
			t.Fatal(err)
		}
		if !empty.TitleEmpty || len(screen.Items) != 3 || screen.Focus != 0 || screen.Items[0].DisabledReason != "" || screen.Items[screen.Focus].Action != "new_game" {
			t.Fatalf("empty profile did not offer New game without recovery: %+v", screen)
		}

		route.tap(settings.MenuConfirm)
		for range 3 {
			if view := route.acknowledged(); view.State == session.StateActive || view.State == session.StateScene {
				break
			}
		}

		if started := route.data(); started.Error != "" || started.Progress.Level != content.LevelLanternQuay || started.Progress.Campaign == "" || started.Save != session.SaveConfirmed {
			t.Fatalf("fresh campaign was not saved and opened: %+v", started)
		}
		route.readScenes()
		if len(route.data().Menu) != 0 {
			t.Fatalf("unreached section or terminal offered a choice: %+v", route.data().Menu)
		}
		route.walk(700)
		route.enter("quay-freight")
		route.readScenes()
		route.until(0, func(view session.FrameViewData) bool {
			return slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool {
				return marker.ID == "quay-guard:attack" && marker.Key == content.StateTelegraph
			})
		})
		for range 45 {
			route.step(0)
		}
		route.step(0, session.ActionEdge{Action: settings.Evade, Kind: session.Pressed})
		for range 21 {
			route.step(0)
		}
		route.until(1, func(view session.FrameViewData) bool { return view.State == session.StateScene })
		route.readScenes()
		route.walk(620)
		route.holdTerminal()
		route.choose("ui_journal", "")
		pending := route.choose("accept_request", "t-freight-quay")
		if pending.Save != session.SavePending || pending.Progress.Active != "" || len(pending.Progress.Receipts) != 0 || len(pending.Menu) != 0 {
			t.Fatalf("acceptance published before acknowledgment: %+v", pending)
		}
		accepted := route.acknowledged()
		if accepted.Progress.Active != "t-freight-quay" || accepted.Save != session.SaveConfirmed {
			t.Fatalf("acceptance not acknowledged: %+v", accepted)
		}
		route.choose("resume", "")
		route.until(1, func(view session.FrameViewData) bool { return view.ServiceStatus == "evidence_ready" })
		route.walk(620)
		route.holdTerminal()
		route.choose("ui_journal", "")
		pending = route.choose(session.CertifyRequest, "t-freight-quay")
		if pending.Save != session.SavePending || len(pending.Progress.Receipts) != 0 || len(pending.Menu) != 0 {
			t.Fatalf("certification published before acknowledgment: %+v", pending)
		}
		for _, marker := range pending.World.Markers {
			if marker.ID == "quay-toll" && marker.Key != content.StateWaiting {
				t.Fatal("pending receipt opened the toll bar")
			}
		}
		saved := route.acknowledged()
		if saved.Save != session.SaveConfirmed || len(saved.Progress.Receipts) != 1 || saved.Progress.Active != "" {
			t.Fatalf("receipt not acknowledged: %+v", saved)
		}
		route.choose("ui_journal", "")
		route.choose("open_ledger", "")
		screen, err = route.program.ui.Plan(t.Context(), route.view)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(screen.Lines, " "), "FREIGHT DELIVERED. Fee approved.") {
			t.Fatalf("saved receipt unavailable in ledger: %+v", screen)
		}
		route.choose("close_ledger", "")
		if err = route.program.Close(); err != nil {
			t.Fatal(err)
		}
		restarted := newDesktopRoute(t, config)
		restarted.start()
		if len(restarted.data().Progress.Receipts) != 1 || restarted.data().Progress.Receipts[0].Deed != "t-freight-quay" {
			t.Fatalf("desktop restart lost or duplicated Freight: %+v", restarted.data())
		}
		restarted.choose("resume", "")
		restarted.readScenes()
		restarted.step(0)
		restarted.readScenes()
		restarted.walk(690)
		restarted.step(1, session.ActionEdge{Action: settings.Jump, Kind: session.Pressed})
		restarted.until(1, func(session.FrameViewData) bool { return restarted.playerX() >= 830 })
		restarted.until(0, func(view session.FrameViewData) bool {
			return view.Player.Grounded && view.Player.Velocity == (session.Point{})
		})
		restarted.walk(1180)
		restarted.enter("quay-exit")
		units := restarted.readScenes()
		var evidence []content.EvidenceID
		for _, unit := range units {
			if unit.Evidence != "" {
				evidence = append(evidence, unit.Evidence)
				if unit.Text == "" {
					t.Fatal("evidence has no readable text")
				}
			}
		}
		if !slices.Equal(evidence, []content.EvidenceID{"k01", "k02"}) {
			t.Fatalf("ordered paper evidence not reachable: %+v", units)
		}
		restarted.until(1, func(view session.FrameViewData) bool { return view.Save == session.SavePending })
		exited := restarted.acknowledged()
		if len(exited.Progress.Receipts) != 1 || len(exited.Progress.Checkpoints) != 1 || len(exited.Progress.Observations) != 1 || exited.Progress.Level != "brass-stairs" {
			t.Fatalf("normal exit did not commit destination and proof: %+v", exited)
		}
	})
}

func TestComposedSessionRefusesForeignSaveWithoutChangingSlots(t *testing.T) {
	for _, test := range []struct {
		name   string
		magic  string
		schema int
		code   session.ErrorCode
	}{
		{name: "old product", magic: "TBTD-SAVE", schema: 1, code: session.ContentIncompatible},
		{name: "old product schema", magic: "THE-LAST-RECEIPT-SAVE", schema: 1, code: session.ContentIncompatible},
		{name: "future schema", magic: "THE-LAST-RECEIPT-SAVE", schema: 3, code: session.SaveTooNew},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := testConfig(t)
			first := composedProgram(t, config)
			created := drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})
			directory := filepath.Join(config.DataDir, "campaigns", string(created.Campaign))
			original := make(map[string][]byte)
			for _, slot := range []string{"progress.a.json", "progress.b.json"} {
				name := filepath.Join(directory, slot)
				data, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				var envelope map[string]json.RawMessage
				if err = json.Unmarshal(data, &envelope); err != nil {
					t.Fatal(err)
				}
				envelope["magic"], err = json.Marshal(test.magic)
				if err != nil {
					t.Fatal(err)
				}
				envelope["schema_version"], err = json.Marshal(test.schema)
				if err != nil {
					t.Fatal(err)
				}
				original[name], err = json.Marshal(envelope)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(name, original[name], 0600); err != nil {
					t.Fatal(err)
				}
			}
			synctest.Test(t, func(t *testing.T) {
				program := composedProgram(t, config)
				program.mu.Lock()
				program.startWriter(t.Context())
				program.mu.Unlock()

				pending := composedFrame(t, program, session.FrameInput{Selections: []session.MenuSelection{{Action: "continue"}}})
				// Process the refusal during normal operation, not shutdown draining.
				synctest.Wait()
				view := composedFrame(t, program, session.FrameInput{})
				if err := program.Close(); err != nil {
					t.Fatal(err)
				}

				if pending.State != session.StateRestoring || pending.Progress.Campaign != "" || len(pending.Entities) != 0 {
					t.Fatalf("pending restore published foreign progress: %+v", pending)
				}
				if view.State != session.StateError || view.Error != test.code || view.Progress.Campaign != "" || len(view.Entities) != 0 || slices.Contains(view.Choices, session.ChooseOlder) {
					t.Fatalf("incompatible save became playable or recoverable: %+v", view)
				}
				for name, want := range original {
					got, err := os.ReadFile(name)
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("refused slot changed: %s: %v", name, err)
					}
				}
			})
		})
	}
}
