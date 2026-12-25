// Copyright (C) 2026 crawter
// All rights reserved.

// Package levels supplies display-free routes over the real campaign session.
// Filesystems use repository layout so the same routes can qualify packaged data.
package levels

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ session.ProgressStore = (*MemoryStore)(nil)

const (
	routeCampaignID session.CampaignID = "98b5e989-274c-49da-84b9-b70e3152b63e"

	routeTickInterval = (time.Second + session.TickRate - 1) / session.TickRate

	routeWaitLimit = 2400
)

var mon = monkit.Package()

// SaveOutcome selects a controlled external storage response, not a game mode.
type SaveOutcome uint8

const (
	// SaveExactly installs and acknowledges the entire requested snapshot.
	SaveExactly SaveOutcome = iota
	// FailSave reports a denied write without installing anything.
	FailSave
	// MismatchSave claims success with the predecessor snapshot, without writing.
	MismatchSave
)

// MemoryStore is a single-owner progress boundary with manually released results.
// It runs no goroutines. Restart copies only installed progress, never pending work.
// It is test support, not an alternative production persistence implementation.
type MemoryStore struct {
	snapshot campaign.Snapshot
	revision uint64
	digest   string
	requests []session.ProgressInput
	results  map[session.RequestID]session.ProgressResult
}

// NewMemoryStore creates an isolated empty profile with an acknowledged revision.
func NewMemoryStore(ctx context.Context) *MemoryStore {
	return &MemoryStore{revision: 1, digest: snapshotDigest(ctx, campaign.Snapshot{}), results: make(map[session.RequestID]session.ProgressResult)}
}

// Submit accepts one session request; Reply determines when its result is visible.
func (store *MemoryStore) Submit(ctx context.Context, request session.ProgressRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	input := request.Data()
	store.requests = append(store.requests, input)
	delete(store.results, input.ID)
	return nil
}

// Poll is nonblocking and never acknowledges an unreleased request.
func (store *MemoryStore) Poll(ctx context.Context, id session.RequestID) (session.ProgressResult, error) {
	if err := ctx.Err(); err != nil {
		return session.ProgressResult{}, err
	}
	if result, exists := store.results[id]; exists {
		return result, nil
	}
	return session.NewProgressResult(ctx, session.ProgressResultData{ID: id, Status: session.StoragePending}), nil
}

// Last returns the last accepted request, including its immutable proposal.
func (store *MemoryStore) Last() session.ProgressInput {
	if len(store.requests) == 0 {
		return session.ProgressInput{}
	}
	return store.requests[len(store.requests)-1]
}

// Requests returns the number of accepted requests, including loads and resolution.
func (store *MemoryStore) Requests() int { return len(store.requests) }

// Snapshot returns installed progress only; campaign snapshots own their storage.
func (store *MemoryStore) Snapshot() campaign.Snapshot { return store.snapshot }

// Restart creates a fresh boundary over the installed profile. Session request
// IDs are local to a session and must not collide with results from a prior run.
func (store *MemoryStore) Restart() *MemoryStore {
	return &MemoryStore{snapshot: store.snapshot, revision: store.revision, digest: store.digest, results: make(map[session.RequestID]session.ProgressResult)}
}

// Reply releases the last request. Failed and mismatched responses never write.
// Resolution checks installation before a retry; identical installed proposals
// return their existing acknowledgment instead of incrementing the revision.
func (store *MemoryStore) Reply(ctx context.Context, outcome SaveOutcome) error {
	if outcome != SaveExactly && outcome != FailSave && outcome != MismatchSave {
		return fmt.Errorf("invalid storage outcome")
	}
	input := store.Last()
	if input.ID == "" {
		return fmt.Errorf("no storage request")
	}
	data := session.ProgressResultData{ID: input.ID, Campaign: routeCampaignID, Operation: input.Operation, Status: session.StorageSucceeded, Revision: store.revision, RevisionKnown: true, PayloadDigest: store.digest, Snapshot: store.snapshot}
	if outcome == FailSave {
		data.Status, data.Code, data.PayloadDigest = session.StorageFailed, session.StorageDenied, ""
	} else {
		switch input.Kind {
		case session.InspectActive, session.LoadActive, session.LoadCampaign:
		case session.CommitProgress, session.ResolveProgress:
			digest := snapshotDigest(ctx, input.Proposal)
			same := reflect.DeepEqual(store.snapshot.Data(ctx), input.Proposal.Data(ctx))
			switch {
			case outcome == MismatchSave:
				data.Revision, data.PayloadDigest = input.ExpectedRevision+1, digest
			case same && store.revision == input.ExpectedRevision+1:
			case store.revision != input.ExpectedRevision || store.digest != input.ExpectedDigest:
				data.Status, data.Code = session.StorageConflicting, session.StorageConflict
			case input.Kind == session.ResolveProgress:
				data.Status, data.PayloadDigest = session.StorageNotInstalled, ""
			default:
				store.snapshot, store.revision, store.digest = input.Proposal, input.ExpectedRevision+1, digest
				data.Snapshot, data.Revision, data.PayloadDigest = store.snapshot, store.revision, store.digest
			}
		default:
			return fmt.Errorf("unsupported route storage operation %q", input.Kind)
		}
	}
	store.results[input.ID] = session.NewProgressResult(ctx, data)
	return nil
}

func snapshotDigest(ctx context.Context, snapshot campaign.Snapshot) string {
	// campaign.State contains only JSON-representable domain values.
	data, err := json.Marshal(snapshot.Data(ctx))
	if err != nil {
		panic(err)
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// Harness owns a real display-free session and the filesystem it was built from.
// Helpers fail the calling test at the first broken route prerequisite.
type Harness struct {
	t          testing.TB
	filesystem fs.FS
	service    *session.Service
	store      *MemoryStore
	view       session.FrameViewData
	transcript []session.TextView
	observe    func(session.FrameInput, bool, session.FrameViewData)
	releasing  bool
}

// NewHarness loads supplied authored content and English keys in Incremental mode.
// It never reads a manifest artifact or falls back to repository content.
func NewHarness(ctx context.Context, t testing.TB, filesystem fs.FS, store *MemoryStore) *Harness {
	t.Helper()
	defer mon.Task()(&ctx)(nil)

	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	if err = set.Validate(content.Incremental, text); err != nil {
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
	if store == nil {
		t.Fatal("route requires an explicit progress store")
	}
	service, err := session.NewWithLevels(ctx, owner, manifest, store, text)
	if err != nil {
		t.Fatal(err)
	}

	return &Harness{t: t, filesystem: filesystem, service: service, store: store}
}

// Store exposes the controlled external boundary for crash and acknowledgment tests.
func (route *Harness) Store() *MemoryStore { return route.store }

// View returns the last immutable publication, with independent nested storage.
func (route *Harness) View(ctx context.Context) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	return route.Frame(ctx, session.FrameInput{})
}

// Frame sends one sampled frame through the public session contract.
func (route *Harness) Frame(ctx context.Context, input session.FrameInput) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	view, err := route.TryFrame(ctx, input)
	if err != nil {
		route.t.Fatal(err)
	}
	return view
}

// TryFrame exposes refusals without treating an expected rejection as a test failure.
func (route *Harness) TryFrame(ctx context.Context, input session.FrameInput) (_ session.FrameViewData, err error) {
	route.t.Helper()
	defer mon.Task()(&ctx)(&err)

	command, err := session.NewFrameCommand(ctx, input)
	if err != nil {
		return session.FrameViewData{}, err
	}
	view, err := route.service.HandleFrame(ctx, command)
	if err != nil {
		return session.FrameViewData{}, err
	}
	route.view = view.Data(ctx)
	if route.observe != nil {
		route.observe(input, route.releasing, route.view)
	}
	return route.view, nil
}

// Action selects one semantic action without advancing gameplay time.
func (route *Harness) Action(ctx context.Context, action session.MenuAction, target string) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	return route.Frame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: action, Target: target}}})
}

// Reply releases a controlled storage result and polls it through the session.
func (route *Harness) Reply(ctx context.Context, outcome SaveOutcome) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	if err := route.store.Reply(ctx, outcome); err != nil {
		route.t.Fatal(err)
	}
	route.releasing = outcome == SaveExactly
	defer func() { route.releasing = false }()
	return route.Frame(ctx, session.FrameInput{})
}

// Start loads the installed snapshot and explicitly resumes from restoration pause.
func (route *Harness) Start(ctx context.Context) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	route.Action(ctx, "continue", "")
	view := route.Reply(ctx, SaveExactly)
	if view.State != session.StatePause {
		route.t.Fatalf("restoration did not pause: %s / %s", view.State, view.Error)
	}
	return route.Action(ctx, "resume", "")
}

// Restart discards transient state and unacknowledged requests, then loads progress.
func (route *Harness) Restart(ctx context.Context) *Harness {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	restarted := NewHarness(ctx, route.t, route.filesystem, route.store.Restart())
	restarted.Start(ctx)
	return restarted
}

// Retry resolves the failed immutable proposal, then leaves its resubmitted write
// pending. The caller must still release the exact acknowledgment explicitly.
func (route *Harness) Retry(ctx context.Context) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	route.Action(ctx, "retry_save", "")
	return route.Reply(ctx, SaveExactly)
}

// Step advances one deterministic tick with explicit movement and optional edges.
// It refuses to hide menus, scenes or saves by silently advancing a stopped world.
func (route *Harness) Step(ctx context.Context, input session.FrameInput) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	if route.view.State != session.StateActive {
		route.t.Fatalf("route tick while %s", route.view.State)
	}
	input.Elapsed = routeTickInterval
	return route.Frame(ctx, input)
}

// Wait advances bounded idle ticks. All movement values are explicitly released.
func (route *Harness) Wait(ctx context.Context, ticks int) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	for range ticks {
		route.Step(ctx, motion(0))
	}
	return route.view
}

// Press delivers a fresh press even if the preceding scene interrupted a release.
func (route *Harness) Press(ctx context.Context, action settings.Action) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	input := motion(0)
	input.Edges = []session.ActionEdge{{Action: action, Kind: session.Released}, {Action: action, Kind: session.Pressed}}
	return route.Step(ctx, input)
}

// Walk reaches a bottom-centre X by ordinary movement, never by teleportation.
// Unexpected scenes remain explicit: callers must read them before continuing.
func (route *Harness) Walk(ctx context.Context, x float64) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	for range routeWaitLimit {
		player := route.Entity(ctx, "player")
		if math.Abs(player.X-x) <= 3 {
			return route.Step(ctx, motion(0))
		}
		direction := 1.0
		if player.X > x {
			direction = -1
		}
		route.Step(ctx, motion(direction))
	}
	route.t.Fatalf("walk did not reach %.1f; player=%+v", x, route.Entity(ctx, "player"))
	return route.view
}

// Settle waits for a stationary grounded body before a channel or hold.
func (route *Harness) Settle(ctx context.Context) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	for range routeWaitLimit {
		if route.view.Player.Grounded && route.view.Player.Velocity == (session.Point{}) {
			return route.view
		}
		route.Step(ctx, motion(0))
	}
	route.t.Fatal("body did not settle")
	return route.view
}

// Hold completes the retained 36-tick terminal hold and requires its pause menu.
func (route *Harness) Hold(ctx context.Context) session.FrameViewData {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)
	if route.view.State != session.StatePause {
		route.t.Fatalf("terminal hold did not open the request menu: %+v", route.view.Player)
	}
	return route.view
}

// ReadScenes advances every currently queued unit without skipping evidence.
// Returned units preserve their authored order and can be checked without sound.
func (route *Harness) ReadScenes(ctx context.Context) []session.TextView {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	var units []session.TextView
	for range routeWaitLimit {
		if route.view.State != session.StateScene {
			return units
		}
		for _, text := range route.view.Texts {
			if text.ID != "" {
				units = append(units, text)
				route.transcript = append(route.transcript, text)
			}
		}
		route.Action(ctx, "scene_advance", "")
	}
	route.t.Fatal("scene playback did not terminate")
	return nil
}

// Entity finds an explicitly published entity; missing entities fail the route.
func (route *Harness) Entity(ctx context.Context, id string) session.EntityView {
	route.t.Helper()
	defer mon.Task()(&ctx)(nil)

	for _, entity := range route.view.Entities {
		if entity.ID == id {
			return entity
		}
	}
	route.t.Fatalf("missing route entity %q", id)
	return session.EntityView{}
}

func motion(direction float64) session.FrameInput {
	return session.FrameInput{Values: []session.ActionValue{{Action: settings.MoveRight, X: max(0, direction)}, {Action: settings.MoveLeft, X: max(0, -direction)}, {Action: settings.Down}}}
}
