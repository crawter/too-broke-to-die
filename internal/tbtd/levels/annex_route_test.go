// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// annexRouteFixture supplies synthetic predecessors only to establish a valid
// acknowledged profile. The annex and pumps documents and English are copied
// byte-for-byte from shipped inputs; gameplay under test uses the real session.
func annexRouteFixture(t *testing.T, target content.LocationID) *Harness {
	t.Helper()
	ctx := t.Context()
	files := fstest.MapFS{}
	fixture := contenttest.FS()
	err := fs.WalkDir(fixture, "content", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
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
	set, err := contenttest.Complete(ctx)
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
	root := os.DirFS("../../..")
	// Merge shared vocabulary by identity so the runtime interface takes
	// precedence over the deliberately small fixture vocabulary.
	entries := make(map[string]content.TextEntry)
	for _, source := range []fs.FS{fixture, root} {
		names, globErr := fs.Glob(source, "content/catalogue/en/*.json")
		if globErr != nil {
			t.Fatal(globErr)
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
		SchemaVersion int `json:"schema_version"`

		Entries []content.TextEntry `json:"entries"`
	}{SchemaVersion: 1, Entries: ordered})
	if err != nil {
		t.Fatal(err)
	}
	files["content/catalogue/en/shared.json"] = &fstest.MapFile{Data: data}
	for _, id := range []content.LocationID{content.LevelSutureAnnex, content.LevelDrownedPumps} {
		for _, directory := range []string{"content/data/levels", "content/catalogue/en/levels"} {
			name := path.Join(directory, string(id)+".json")
			data, err = fs.ReadFile(root, name)
			if err != nil {
				t.Fatal(err)
			}
			files[name] = &fstest.MapFile{Data: data}
		}
	}
	set, err = content.LoadLevels(ctx, files)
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
	found := false
	for _, document := range set.Levels {
		if document.Level.ID == target {
			found = true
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
			attempt, active := snapshot.ActiveAttempt()
			if !active {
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
	if !found {
		t.Fatal("route target is not installed")
	}
	store := NewMemoryStore(ctx)
	store.snapshot, store.digest = snapshot, snapshotDigest(ctx, snapshot)
	return NewHarness(ctx, t, files, store)
}

func annexResume(t *testing.T, route *Harness) {
	t.Helper()
	if route.view.State == session.StatePause {
		route.Action(t.Context(), "resume", "")
	}
}

func annexUntil(t *testing.T, route *Harness, input session.FrameInput, reached func(session.FrameViewData) bool) {
	t.Helper()
	for range routeWaitLimit {
		if reached(route.view) {
			return
		}
		route.Step(t.Context(), input)
	}
	t.Fatalf("route did not reach condition: state=%s player=%+v", route.view.State, route.view.Player)
}

func annexRemove(t *testing.T, route *Harness, socket settings.Action) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, socket)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
}

func annexRegenerate(t *testing.T, route *Harness) {
	t.Helper()
	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Regenerate, Kind: session.Released}}})
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true}, "safe regeneration did not restore fitted limbs")
}

func annexJumpTo(t *testing.T, route *Harness, x float64) {
	t.Helper()
	ctx := t.Context()
	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}, {Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	annexUntil(t, route, motion(1), func(session.FrameViewData) bool { return route.Entity(ctx, "player").X >= x })
	route.Settle(ctx)
}

func annexEvidence(t *testing.T, route *Harness, expected []content.EvidenceID) []session.TextView {
	t.Helper()
	ctx := t.Context()
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.Paused && !route.view.Scene.CanSkip, "unrecorded inspection is not safely paused")
	tick, unit := route.view.World.Tick, route.view.Scene.Unit
	// Each frame stays below the stall-pause threshold while the combined
	// reading time spans many simulation ticks.
	for range 20 {
		route.Frame(ctx, session.FrameInput{Elapsed: 5 * routeTickInterval})
	}
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.Unit == unit && route.view.World.Tick == tick, "inspection advanced its card or hazard timing")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})
	if !errors.Is(err, session.InvalidAction) {
		t.Fatalf("unrecorded evidence skip did not fail closed: %v", err)
	}
	units := route.ReadScenes(ctx)
	var evidence []content.EvidenceID
	for _, unit := range units {
		if unit.Evidence != "" {
			evidence = append(evidence, unit.Evidence)
			checkRoute(t, unit.Text != "", "evidence is not readable without sound")
		}
	}
	checkRoute(t, slices.Equal(evidence, expected), "evidence was absent or out of campaign order")
	return units
}
