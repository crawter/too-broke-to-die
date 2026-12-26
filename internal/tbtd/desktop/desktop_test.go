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
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var (
	_ frameDevice           = (*queuedFrames)(nil)
	_ session.ProgressStore = (*endingProgress)(nil)
)

var errFramesComplete = errors.New("scripted native input exhausted")

// nativePacket represents events made visible by one native presentation.
// Digital events pass through the real sampler and interface navigation.
type nativePacket struct {
	buttons           map[input.Control]bool
	width, height     int
	worldOffset       float64
	selections        []session.MenuSelection
	pointer           input.Point
	close             bool
	failPointerLayout bool
	failDrawLayout    bool
	drawError         error
}

type queuedFrames struct {
	program *Program
	packets []nativePacket
	index   int
	samples []session.FrameInput
	views   []session.FrameViewData
	screens []render.Screen
	groups  []content.LocationID
}

func (device *queuedFrames) Screen(context.Context) (frameScreen, error) {
	if device.index >= len(device.packets) {
		return frameScreen{}, errFramesComplete
	}
	packet := device.packets[device.index]
	width, height := packet.width, packet.height
	if width == 0 || height == 0 {
		width, height = 1280, 720
	}
	return frameScreen{width: width, height: height, focused: true, close: packet.close}, nil
}

func (device *queuedFrames) Sample(ctx context.Context, frame input.Frame) (session.FrameCommand, error) {
	packet := device.packets[device.index]
	command, err := device.program.sampler.SampleSnapshot(ctx, frame, input.Snapshot{Focused: true, Buttons: packet.buttons, Pointer: packet.pointer})
	if err != nil {
		return session.FrameCommand{}, err
	}
	data := command.Data(ctx)
	data.Selections = slices.Clone(packet.selections)
	device.samples = append(device.samples, data)
	return session.NewFrameCommand(ctx, data)
}

func (device *queuedFrames) LoadLevel(_ context.Context, location content.LocationID) error {
	device.groups = append(device.groups, location)
	return nil
}

func (device *queuedFrames) Measure(text string, size float64) float64 {
	if device.index < len(device.packets) && device.packets[device.index].failPointerLayout {
		return 2000
	}
	return float64(len(text)) * size / 2
}

func (device *queuedFrames) Draw(ctx context.Context, view session.FrameView, width, height int, elapsed time.Duration, _ settings.Accessibility) (input.Viewport, error) {
	if err := device.program.ui.Advance(ctx, view, elapsed); err != nil {
		return input.Viewport{}, err
	}
	screen, err := device.program.ui.Plan(ctx, view)
	if err != nil {
		return input.Viewport{}, err
	}
	device.views = append(device.views, view.Data(ctx))
	device.screens = append(device.screens, screen)
	packet := device.packets[device.index]
	device.index++
	viewport := (render.Camera{}).Viewport(width, height)
	viewport.Offset.X += packet.worldOffset
	if packet.failDrawLayout {
		_, err := device.program.ui.MenuLayout(ctx, screen, func(string, float64) float64 { return 2000 })
		return viewport, err
	}
	return viewport, packet.drawError
}

func (device *queuedFrames) SetFPS(int32) {}

func TestFrameLoopAimsThroughLastDrawnTransformAfterResize(t *testing.T) {
	config := testConfig(t)
	first := composedProgram(t, config)
	drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})

	synctest.Test(t, func(t *testing.T) {
		route := newDesktopRoute(t, config)
		route.start()
		route.choose("resume", "")
		device := &queuedFrames{program: route.program, packets: []nativePacket{
			{worldOffset: 4},
			{width: 1600, height: 1200, pointer: input.Point{X: 1142.5, Y: 405.9375}},
		}}

		err := route.program.runFramesWith(t.Context(), device)
		if !errors.Is(err, errFramesComplete) {
			t.Fatal(err)
		}

		if len(device.samples) != len(device.packets) {
			t.Fatalf("sampled %d frames, want %d", len(device.samples), len(device.packets))
		}
		last := device.samples[1]
		// Sol's launch origin is (80, 29) and the cursor is over (120, 69).
		if !slices.ContainsFunc(last.Values, func(value session.ActionValue) bool {
			return value.Action == settings.Aim && value.X > .707 && value.X < .7072 && value.Y > .707 && value.Y < .7072
		}) {
			t.Fatalf("resized pointer did not aim through the drawn world from the projectile origin: %+v", last.Values)
		}
		if last.Reticle != (session.ReticleInput{Pointer: true, Visible: true, X: 914, Y: 204.75}) {
			t.Fatalf("resized mouse reticle did not stay at the logical cursor: %+v", last.Reticle)
		}
	})
}

func TestFrameLoopKeepsSoundCaptionsWhenMuted(t *testing.T) {
	program := recoveryProgram(t)
	program.texts = endingCatalogue(t)
	var err error
	program.ui, err = render.NewLevelInterface(t.Context(), program.texts, program.definitions, program.sampler, program.values)
	if err != nil {
		t.Fatal(err)
	}
	program.sound, err = audio.NewDirector(t.Context(), os.DirFS("../../.."), program.definitions)
	if err != nil {
		t.Fatal(err)
	}
	program.values.Audio.Master = 0
	if err = program.ui.SetSettings(t.Context(), program.values); err != nil {
		t.Fatal(err)
	}
	device := &queuedFrames{program: program, packets: []nativePacket{
		{selections: []session.MenuSelection{{Action: "continue"}}},
		{},
		{selections: []session.MenuSelection{{Action: "resume"}}},
		{},
	}}

	err = program.runFramesWith(t.Context(), device)
	if !errors.Is(err, errFramesComplete) {
		t.Fatal(err)
	}

	if !program.values.Interface.SoundCaptions {
		t.Fatal("meaningful-sound captions are not default-on")
	}
	// The same device-independent path remains usable with no mixer at all.
	data := session.FrameViewData{State: session.StateActive, World: session.WorldView{Location: content.LevelLanternQuay, Generation: 900, Tick: 1}}
	previous, err := session.NewFrameView(t.Context(), data, campaign.Snapshot{}, "campaign", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = program.sound.Advance(t.Context(), previous, 0, true); err != nil {
		t.Fatal(err)
	}
	data.World.Tick++
	data.Events = []session.SemanticEvent{{Kind: string(content.SoundImpact), Tick: data.World.Tick, Entity: "player"}}
	view, err := session.NewFrameView(t.Context(), data, campaign.Snapshot{}, "campaign", 0)
	if err != nil {
		t.Fatal(err)
	}
	_, captions, err := program.sound.Advance(t.Context(), view, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = program.ui.SetSoundCaptions(t.Context(), captions); err != nil {
		t.Fatal(err)
	}
	if err = program.ui.Advance(t.Context(), view, 0); err != nil {
		t.Fatal(err)
	}
	screen, err := program.ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(screen.Captions, "Tally weight strikes") {
		t.Fatalf("muted captions did not reach runtime UI: %v", screen.Captions)
	}
	rows, err := program.ui.ActiveLayout(t.Context(), screen, nil, nil, device.Measure)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.X < 0 || row.Y < 0 || row.X+row.Width > 1280 || row.Y >= 720 {
			t.Fatalf("caption layout leaves minimum window: %+v", row)
		}
	}
}

func TestSoundCaptionsVisibleInMutedScenesAndErrors(t *testing.T) {
	program := recoveryProgram(t)
	owner, err := campaign.New(t.Context(), program.definitions)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := owner.Checkpoint(t.Context(), campaign.Snapshot{}, "quay-start")
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name     string
		state    session.AppState
		scene    session.SceneView
		text     session.TextView
		failSave bool
		want     string
	}{
		{name: "opening caption", state: session.StateScene, scene: session.SceneView{ID: "quay-caught-strap", Unit: "quay-strap-caption", Kind: content.UnitCaption, Paused: true}, text: session.TextView{ID: "CAP-LANTERN-QUAY-STRAP", Kind: content.UnitCaption, Perceiver: "CHR-SOL"}, want: "Tally weight strikes"},
		{name: "dialogue", state: session.StateScene, scene: session.SceneView{ID: "quay-caught-strap", Unit: "quay-worker-offer", Kind: content.UnitDialogue, Paused: true}, text: session.TextView{ID: "DLG-LANTERN-QUAY-WORKER-01", Kind: content.UnitDialogue, Speaker: "CHR-WORKER"}, want: "Tally weight strikes"},
		{name: "document", state: session.StateScene, scene: session.SceneView{ID: "quay-caught-strap", Unit: "quay-remove-tutorial", Kind: content.UnitDocument, Paused: true}, text: session.TextView{ID: "TUT-LANTERN-QUAY-REMOVE", Kind: content.UnitDocument}, want: "Tally weight strikes"},
		{name: "failed save", state: session.StateError, failSave: true, want: "Save failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, size := range []int{100, 125, 150} {
				t.Run(strconv.Itoa(size), func(t *testing.T) {
					values := settings.Defaults(t.Context())
					values.Audio.Master, values.Interface.TextSize = 0, size
					ui, err := render.NewLevelInterface(t.Context(), program.texts, program.definitions, program.sampler, values)
					if err != nil {
						t.Fatal(err)
					}
					director, err := audio.NewDirector(t.Context(), os.DirFS("../../.."), program.definitions)
					if err != nil {
						t.Fatal(err)
					}
					data := session.FrameViewData{State: session.StateActive, World: session.WorldView{Location: content.LevelLanternQuay, Generation: 1, Tick: 1}}
					previous, err := session.NewFrameView(t.Context(), data, committed, "campaign", 0)
					if err != nil {
						t.Fatal(err)
					}
					if _, _, err = director.Advance(t.Context(), previous, 0, true); err != nil {
						t.Fatal(err)
					}
					data.World.Tick++
					if test.failSave {
						data.Save, data.Error = session.SaveError, session.StorageFull
						data.Choices = []session.RecoveryChoice{session.RetrySave, session.ReloadSaved, session.ExitUnsaved}
					} else {
						data.Events = []session.SemanticEvent{{Kind: string(content.SoundImpact), Tick: data.World.Tick, Entity: "player"}}
					}
					data.State, data.Scene = test.state, test.scene
					if test.text.ID != "" {
						data.Texts = []session.TextView{test.text}
					}
					view, err := session.NewFrameView(t.Context(), data, committed, "campaign", 0)
					if err != nil {
						t.Fatal(err)
					}
					_, captions, err := director.Advance(t.Context(), view, 0, true)
					if err != nil {
						t.Fatal(err)
					}
					measure := (&queuedFrames{}).Measure

					if err = ui.SetSoundCaptions(t.Context(), captions); err != nil {
						t.Fatal(err)
					}
					if err = ui.Advance(t.Context(), view, 0); err != nil {
						t.Fatal(err)
					}
					screen, err := ui.Plan(t.Context(), view)
					if err != nil {
						t.Fatal(err)
					}
					rows, err := ui.MenuLayout(t.Context(), screen, measure)
					if err != nil {
						t.Fatal(err)
					}

					if !values.Interface.SoundCaptions || !slices.Contains(screen.Captions, test.want) || !slices.ContainsFunc(rows, func(row render.LayoutRow) bool { return row.Text == test.want }) {
						t.Fatalf("muted feedback not visibly laid out: %v %+v", screen.Captions, rows)
					}
					if !slices.ContainsFunc(rows, func(row render.LayoutRow) bool { return row.Focused }) {
						t.Fatal("caption displaced the focused scene or recovery control")
					}
					height := 30 * float64(size) / 100
					for i, row := range rows {
						if row.X < 0 || row.Y < 0 || row.X+row.Width > 1280 || row.Y+height > 720 {
							t.Fatalf("caption or panel leaves minimum window: %+v", row)
						}
						for _, other := range rows[i+1:] {
							if row.X < other.X+other.Width && other.X < row.X+row.Width && row.Y < other.Y+height && other.Y < row.Y+height {
								t.Fatalf("caption or panel overlaps another row: %+v %+v", row, other)
							}
						}
					}
					if err = ui.Advance(t.Context(), view, 0); err != nil {
						t.Fatal(err)
					}
					retained, err := ui.Plan(t.Context(), view)
					if err != nil || !slices.Contains(retained.Captions, test.want) {
						t.Fatalf("caption disappeared on the next silent frame: %v %v", retained.Captions, err)
					}
					if _, err = ui.MenuLayout(t.Context(), retained, measure); err != nil {
						t.Fatal(err)
					}
					if err = ui.Advance(t.Context(), view, 6*time.Second); err != nil {
						t.Fatal(err)
					}
					expired, err := ui.Plan(t.Context(), view)
					if err != nil || slices.Contains(expired.Captions, test.want) {
						t.Fatalf("caption did not expire after visible reading time: %v %v", expired.Captions, err)
					}
				})
			}
		})
	}
}

func TestFrameLoopDeliversEachSampledEdgeOnce(t *testing.T) {
	program := recoveryProgram(t)
	device := &queuedFrames{program: program, packets: []nativePacket{
		{},
		{buttons: map[input.Control]bool{{Device: settings.Keyboard, Name: "Enter"}: true}},
		{},
		{close: true},
	}}

	err := program.runFramesWith(t.Context(), device)
	if err != nil {
		t.Fatal(err)
	}

	var edges []session.ActionEdge
	for _, frame := range device.samples {
		for _, edge := range frame.Edges {
			if edge.Action == settings.MenuConfirm {
				edges = append(edges, edge)
			}
		}
	}
	if !slices.Equal(edges, []session.ActionEdge{{Action: settings.MenuConfirm, Kind: session.Pressed}, {Action: settings.MenuConfirm, Kind: session.Released}}) || len(device.samples) != 4 || len(device.views) != 3 {
		t.Fatalf("native input lost or repeated: %+v", edges)
	}
	if !slices.ContainsFunc(device.screens[2].Items, func(item render.Item) bool { return item.Action == "new_game" || item.Action == "continue" }) {
		t.Fatal("sampled confirmation did not reach title navigation")
	}
}

func TestFrameLoopSignalsReadinessAfterRecoveringFromLayoutFailures(t *testing.T) {
	program := recoveryProgram(t)
	var log bytes.Buffer
	program.log = slog.New(slog.NewTextHandler(&log, nil))
	device := &queuedFrames{program: program, packets: []nativePacket{
		{failDrawLayout: true},
		{failPointerLayout: true, pointer: input.Point{X: 300, Y: 200}, buttons: map[input.Control]bool{{Device: settings.Mouse, Name: "Left"}: true}},
		{},
		{buttons: map[input.Control]bool{{Device: settings.Keyboard, Name: "Enter"}: true}},
		{},
	}}

	err := program.runFramesWith(t.Context(), device)
	if !errors.Is(err, errFramesComplete) {
		t.Fatal(err)
	}

	output := log.String()
	if !strings.Contains(output, "screen layout failed") || !strings.Contains(output, "phase=drawing") || !strings.Contains(output, "phase=navigation") {
		t.Fatalf("layout failure was not logged on both paths: %s", output)
	}
	const ready = "event=desktop_first_frame"
	if strings.Count(output, ready) != 1 || strings.Index(output, ready) < strings.Index(output, "phase=navigation") {
		t.Fatalf("expected one readiness event after the first successful draw: %s", output)
	}
	if len(device.screens) != len(device.packets) || device.screens[2].Items[0].Action != "ui_adult_continue" || (device.screens[4].Items[0].Action != "continue" && device.screens[4].Items[0].Action != "new_game") {
		t.Fatal("layout failure consumed a menu action or prevented subsequent input")
	}
}

func TestFrameLoopReturnsOtherDrawErrors(t *testing.T) {
	program := recoveryProgram(t)
	var log bytes.Buffer
	program.log = slog.New(slog.NewTextHandler(&log, nil))
	device := &queuedFrames{program: program, packets: []nativePacket{{drawError: session.GraphicsUnavailable}, {}}}

	err := program.runFramesWith(t.Context(), device)
	if !errors.Is(err, session.GraphicsUnavailable) {
		t.Fatal(err)
	}

	if len(device.screens) != 1 || log.Len() != 0 {
		t.Fatal("a graphics error was handled as a retryable layout failure")
	}
}

func TestFrameLoopConsecutiveCloseRequestsAfterCancel(t *testing.T) {
	config := testConfig(t)
	first := composedProgram(t, config)
	drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})

	synctest.Test(t, func(t *testing.T) {
		route := newDesktopRoute(t, config)
		route.start()
		route.choose("resume", "")
		before := route.data()
		route.program.mixer = &recoverableAudio{}
		device := &queuedFrames{program: route.program, packets: []nativePacket{
			{},
			{close: true, selections: []session.MenuSelection{{Action: "cancel"}}},
			{close: true},
		}}

		err := route.program.runFramesWith(t.Context(), device)
		if !errors.Is(err, errFramesComplete) {
			t.Fatal(err)
		}

		if len(device.views) != 3 || device.views[1].Confirmation != "" || device.views[2].Confirmation != "quit_to_title" {
			t.Fatalf("consecutive close requests were collapsed: %+v", device.views)
		}
		if device.views[2].State != session.StatePause || device.views[2].Scene.ID != before.Scene.ID || device.views[2].World.Tick != before.World.Tick {
			t.Fatal("close confirmation advanced or discarded the restored narrative")
		}
	})
}

func TestFrameLoopPlaysRestoredEnglishScenes(t *testing.T) {
	config := testConfig(t)
	first := composedProgram(t, config)
	drainProgress(t, first, session.ProgressInput{ID: "create", Kind: session.CreateCampaign, Campaign: "00000000-0000-4000-8000-000000000001"})

	synctest.Test(t, func(t *testing.T) {
		route := newDesktopRoute(t, config)
		route.start()
		route.program.mixer = &recoverableAudio{}
		device := &queuedFrames{program: route.program, packets: []nativePacket{
			{},
			{selections: []session.MenuSelection{{Action: "resume"}}},
			{selections: []session.MenuSelection{{Action: "scene_advance"}}},
			{selections: []session.MenuSelection{{Action: "scene_advance"}}},
		}}

		err := route.program.runFramesWith(t.Context(), device)
		if !errors.Is(err, errFramesComplete) {
			t.Fatal(err)
		}

		var lines []string
		for _, screen := range device.screens {
			lines = append(lines, screen.Lines...)
		}
		text := strings.Join(lines, " ")
		if !strings.Contains(text, "You need a hand?") || !strings.Contains(text, "Hold the crate. Thanks.") || device.views[1].State != session.StateScene {
			t.Fatalf("restored screenplay did not reach native presentation: %s", text)
		}
		if !slices.Equal(device.groups, []content.LocationID{"lantern-quay"}) {
			t.Fatalf("scene restoration selected wrong native resources: %+v", device.groups)
		}
	})
}

func TestFrameLoopRemainsResponsiveDuringPendingSettings(t *testing.T) {
	program := recoveryProgram(t)
	program.preferences = &recoverableSettings{status: session.StoragePending}
	if err := program.beginSettings(t.Context()); err != nil {
		t.Fatal(err)
	}
	device := &queuedFrames{program: program, packets: []nativePacket{{}, {}, {close: true}}}

	err := program.runFramesWith(t.Context(), device)
	if err != nil {
		t.Fatal(err)
	}

	if len(device.views) != 2 || !program.desktopExit || program.settingsWork == nil {
		t.Fatal("pending settings blocked frames, window close, or discarded accepted work")
	}
	for _, screen := range device.screens {
		if !strings.Contains(strings.Join(screen.Lines, " "), "Saving") || len(screen.Items) != 1 || screen.Items[0].Action != render.ExitDesktop {
			t.Fatalf("pending settings were not presented safely: %+v", screen)
		}
	}
}

func TestSettingsSaveKeepsOriginatingMenuUntilAcknowledged(t *testing.T) {
	ctx := t.Context()
	program := recoveryProgram(t)
	store := &recoverableSettings{status: session.StoragePending}
	program.preferences = store
	view := nativeCommand(t, program, session.FrameInput{})
	activate := func(action session.MenuAction, target string) render.Screen {
		t.Helper()
		screen := recoveryScreen(t, program, view)
		for index, item := range screen.Items {
			if item.Action == action && item.Target == target && program.ui.SetFocus(screen, index) {
				program.ui.Activate(screen)
				return recoveryScreen(t, program, view)
			}
		}
		t.Fatalf("missing menu action %s/%s", action, target)
		return render.Screen{}
	}
	activate("ui_settings", "1")
	activate("ui_setting", "TXT-SET-MASTER")
	before := activate("ui_settings_apply", "")
	liveVolume := program.values.Audio.Master

	view = nativeCommand(t, program, session.FrameInput{})
	pending := recoveryScreen(t, program, view)
	if len(store.requests) != 1 || pending.Saving != "Saving…" {
		t.Fatalf("settings save not visibly pending: %+v", pending)
	}
	for _, kind := range []session.EdgeKind{session.Pressed, session.Released} {
		command, err := session.NewFrameCommand(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.MenuConfirm, Kind: kind}}})
		if err != nil {
			t.Fatal(err)
		}
		command, err = program.ui.Navigate(ctx, view, command, input.Point{}, (&queuedFrames{}).Measure)
		if err != nil || len(command.Data(ctx).Selections) != 0 {
			t.Fatalf("pending settings accepted input: %v", err)
		}
		view = nativeCommand(t, program, command.Data(ctx))
	}

	if !slices.Equal(pending.Items, before.Items) || pending.Focus != before.Focus || program.values.Audio.Master != liveVolume || len(store.requests) != 1 {
		t.Fatal("pending settings displaced focus, applied early, or submitted twice")
	}
	store.status, store.values = session.StorageSucceeded, store.requests[0].Values
	view = nativeCommand(t, program, session.FrameInput{})
	finished := recoveryScreen(t, program, view)
	if finished.Saving != "" || finished.Focus != before.Focus || finished.Items[finished.Focus].Action != "ui_back" || slices.ContainsFunc(finished.Items, func(item render.Item) bool { return item.Action == "ui_settings_apply" }) || program.values.Audio.Master == liveVolume {
		t.Fatalf("settings menu not restored after acknowledgment: %+v", finished)
	}
}

// endingProgress is a read-only external save boundary for the synthetic ending
// fixture. Campaign mutation is rejected, including during native playback.
type endingProgress struct {
	snapshot campaign.Snapshot
	request  session.ProgressInput
	writes   int
}

func (store *endingProgress) Submit(_ context.Context, request session.ProgressRequest) error {
	store.request = request.Data()
	if store.request.Kind != session.LoadActive && store.request.Kind != session.InspectActive {
		store.writes++
		return session.StorageDenied
	}
	return nil
}

func (store *endingProgress) Poll(ctx context.Context, id session.RequestID) (session.ProgressResult, error) {
	if id != store.request.ID {
		return session.ProgressResult{}, session.ErrUnknownRequest
	}
	data, err := json.Marshal(store.snapshot.Data(ctx))
	if err != nil {
		return session.ProgressResult{}, err
	}
	digest := sha256.Sum256(data)
	return session.NewProgressResult(ctx, session.ProgressResultData{ID: id, Status: session.StorageSucceeded, Campaign: "00000000-0000-4000-8000-000000000001", Revision: 1, RevisionKnown: true, PayloadDigest: hex.EncodeToString(digest[:]), Snapshot: store.snapshot}), nil
}

func endingCatalogue(t *testing.T) *content.Text {
	t.Helper()
	entries := make(map[string]content.TextEntry)
	files := make(fstest.MapFS)
	for _, filesystem := range []fs.FS{contenttest.FS(), os.DirFS(testConfig(t).ContentDir)} {
		names, err := content.EnglishCatalogueFiles(t.Context(), filesystem)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if strings.Contains(name, "/levels/") {
				continue
			}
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
		SchemaVersion int                 `json:"schema_version"`
		Entries       []content.TextEntry `json:"entries"`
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

func endingProgram(t *testing.T) (*Program, *endingProgress) {
	t.Helper()
	set, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := content.NewLevelCampaign(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(t.Context(), definitions)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot campaign.Snapshot
	for _, document := range set.Levels {
		if document.Level.Boss != "" {
			snapshot, err = owner.DefeatBoss(t.Context(), snapshot, document.Level.Boss)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, task := range document.Tasks {
			snapshot, err = owner.Accept(t.Context(), snapshot, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, ok := snapshot.ActiveAttempt()
			if !ok {
				t.Fatal("ending fixture has no active ticket")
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
			snapshot, _, err = owner.Apply(t.Context(), snapshot, event)
			if err != nil {
				t.Fatal(err)
			}
		}
		if document.Level.Ending != nil {
			break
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
	text := endingCatalogue(t)
	store := &endingProgress{snapshot: snapshot}
	service, err := session.NewWithLevels(t.Context(), owner, definitions, store, text)
	if err != nil {
		t.Fatal(err)
	}
	values := settings.Defaults(t.Context())
	sampler, err := input.New(t.Context(), values, func() uint64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	ui, err := render.NewLevelInterface(t.Context(), text, definitions, sampler, values)
	if err != nil {
		t.Fatal(err)
	}
	return &Program{definitions: definitions, texts: text, session: service, sampler: sampler, ui: ui, values: values, mixer: &recoverableAudio{}}, store
}

func TestNativeFrameLoopRestoresAndReplaysSealedEnding(t *testing.T) {
	program, store := endingProgram(t)
	device := &queuedFrames{program: program, packets: []nativePacket{
		{selections: []session.MenuSelection{{Action: "continue"}}},
		{},
		{selections: []session.MenuSelection{{Action: session.ReplayLevelEnding}}},
		{selections: []session.MenuSelection{{Action: "scene_advance"}}},
	}}

	err := program.runFramesWith(t.Context(), device)
	if !errors.Is(err, errFramesComplete) {
		t.Fatal(err)
	}

	if len(device.views) != 4 || device.views[1].State != session.StateEnd || device.views[1].Progress.SealedEnding != "ending-dispute-registered" {
		t.Fatalf("sealed save did not restore through the desktop: %+v", device.views)
	}
	if !slices.ContainsFunc(device.screens[1].Items, func(item render.Item) bool { return item.Action == session.ReplayLevelEnding }) {
		t.Fatal("ending replay is unreachable in the native menu")
	}
	if device.views[2].State != session.StateScene || !device.views[2].Scene.Replay || !strings.Contains(strings.Join(device.screens[2].Lines, " "), "Dispute registered.") {
		t.Fatalf("native playback omitted the committed ending: %+v", device.views[2])
	}
	if device.views[3].State != session.StateEnd || device.views[3].Progress.Revision != 1 || len(device.views[3].Progress.Receipts) != 8 || store.writes != 0 {
		t.Fatal("ending playback changed sealed progress")
	}
}
