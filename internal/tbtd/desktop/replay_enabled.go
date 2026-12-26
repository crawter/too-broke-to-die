// Copyright (C) 2026 crawter
// All rights reserved.

//go:build campaign_replay

package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/desktop/replay"
	"too-broke-to-die/internal/tbtd/persistence"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var (
	_                 session.ProgressStore = (*campaignReplay)(nil)
	_                 frameDevice           = (*replayFrames)(nil)
	errReplayComplete                       = errors.New("campaign replay complete")
)

// campaignReplay is confined to instrumented executables. Commands reach the
// desktop's real session; only the timing of its real writer's replies is gated.
type campaignReplay struct {
	store     *persistence.Store
	stream    *json.Decoder
	frame     replay.Frame
	index     int
	startSent bool
	playing   bool
}

func (route *campaignReplay) active() bool { return route.stream != nil }

func (route *campaignReplay) progressStore(store *persistence.Store) session.ProgressStore {
	route.store = store
	return route
}

func (route *campaignReplay) Submit(ctx context.Context, request session.ProgressRequest) (err error) {
	defer mon.Task()(&ctx)(&err)

	return route.store.Submit(ctx, request)
}

func (route *campaignReplay) Poll(ctx context.Context, id session.RequestID) (_ session.ProgressResult, err error) {
	defer mon.Task()(&ctx)(&err)

	if !route.playing {
		return route.store.Poll(ctx, id)
	}
	if !route.frame.Acknowledge {
		return session.NewProgressResult(ctx, session.ProgressResultData{ID: id, Status: session.StoragePending}), nil
	}

	const (
		pollInterval = 2 * time.Millisecond
		writeBudget  = 5 * time.Second
	)
	wait, cancel := context.WithTimeout(ctx, writeBudget)
	defer cancel()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		result, pollErr := route.store.Poll(wait, id)
		if pollErr != nil || result.Data(wait).Status != session.StoragePending {
			return result, pollErr
		}
		select {
		case <-wait.Done():
			return session.ProgressResult{}, wait.Err()
		case <-ticker.C:
		}
	}
}

func (route *campaignReplay) run(ctx context.Context, native *raylibFrames) (err error) {
	defer mon.Task()(&ctx)(&err)

	program := native.program
	route.stream = json.NewDecoder(os.Stdin)

	bindings, err := content.NewAssetBindings(ctx, program.manifest)
	if err != nil {
		return err
	}
	frames := &replayFrames{raylibFrames: native, route: route, bindings: bindings}
	runErr := program.runFramesWith(ctx, frames)
	if errors.Is(runErr, errReplayComplete) {
		program.log.InfoContext(ctx, "campaign replay complete", "event", "campaign_replay_complete")
		return nil
	}
	if runErr == nil {
		runErr = errors.New("desktop exited before the campaign replay ended")
	}
	program.log.ErrorContext(ctx, "campaign replay failed", "frame", route.index, "error", runErr)
	return runErr
}

func (route *campaignReplay) command(ctx context.Context, program *Program, view session.FrameView, native session.FrameCommand) (_ session.FrameCommand, err error) {
	defer mon.Task()(&ctx)(&err)

	if route.stream == nil {
		return native, nil
	}
	data := view.Data(ctx)
	if data.Error != "" {
		return session.FrameCommand{}, fmt.Errorf("campaign replay: %w", data.Error)
	}
	if !route.playing && data.World.Location == "" {
		var input session.FrameInput
		switch {
		case program.audioFailed && program.settingsWork == nil:
			input.Selections = []session.MenuSelection{{Action: render.ContinueSilent}}
		case !program.recovering() && !route.startSent && data.State == session.StateTitle && !data.TitleLoading:
			if data.Progress.Campaign != "" || data.TitleUnavailable {
				return session.FrameCommand{}, errors.New("campaign replay requires a clean profile")
			}
			input.Selections = []session.MenuSelection{{Action: "new_game"}}
			route.startSent = true
		}
		return session.NewFrameCommand(ctx, input)
	}
	if !route.playing && (data.Progress.Anchor != "quay-start" || data.Save != session.SaveConfirmed) {
		return session.FrameCommand{}, errors.New("campaign replay did not start at the durable Quay checkpoint")
	}
	route.playing = true
	route.frame = replay.Frame{}
	if err = route.stream.Decode(&route.frame); err != nil {
		if errors.Is(err, io.EOF) && data.State == session.StateEnd && data.Progress.Completed && data.Progress.SealedEnding != "" {
			return session.FrameCommand{}, errReplayComplete
		}
		return session.FrameCommand{}, fmt.Errorf("campaign replay input: %w", err)
	}
	route.index++
	return session.NewFrameCommand(ctx, route.frame.Input)
}

type replayFrames struct {
	*raylibFrames
	route    *campaignReplay
	bindings *content.AssetBindings
	level    content.LocationID
	section  content.EncounterID
	drew     bool
}

func (frames *replayFrames) Draw(ctx context.Context, view session.FrameView, width, height int, elapsed time.Duration, access settings.Accessibility) (_ input.Viewport, err error) {
	defer mon.Task()(&ctx)(&err)

	data := view.Data(ctx)
	state := replay.StateOf(data)
	if frames.route.playing && state != frames.route.frame.Want {
		return input.Viewport{}, fmt.Errorf("campaign replay diverged: got %+v, want %+v", state, frames.route.frame.Want)
	}
	// Keep the native startup responsive, then render the first playable frame
	// of each section and the ending. Repeating the same native draw for every
	// scripted simulation tick would tie the replay to the monitor refresh rate.
	active := state.Screen == session.StateActive
	if frames.route.playing && state.Screen != session.StateEnd && (!active || (state.Level == frames.level && state.Section == frames.section)) {
		return (render.Camera{}).Viewport(width, height), nil
	}
	viewport, drawErr := frames.raylibFrames.Draw(ctx, view, width, height, elapsed, access)
	if drawErr != nil {
		return viewport, fmt.Errorf("campaign replay native draw: %w", drawErr)
	}
	if !active || state.Level == "" {
		return viewport, nil
	}
	if !frames.drew || frames.level != state.Level {
		group, groupErr := frames.program.levelLoadGroup(ctx, state.Level)
		if groupErr != nil {
			return viewport, groupErr
		}
		id, proxy, ok := frames.bindings.ResolveAsset(group, content.AssetBackdrop)
		if !ok || proxy {
			return viewport, fmt.Errorf("campaign replay: no delivered backdrop for %s", state.Level)
		}
		status, statusErr := frames.program.cache.Status(ctx, id)
		if statusErr != nil {
			return viewport, statusErr
		}
		if status != content.AssetAccepted {
			return viewport, fmt.Errorf("campaign replay: backdrop %s has status %s", id, status)
		}
		frames.program.log.InfoContext(ctx, "campaign level presented", "event", "campaign_replay_level", "level", state.Level, "backdrop", id)
	}
	frames.level, frames.section, frames.drew = state.Level, state.Section, true
	return viewport, nil
}
