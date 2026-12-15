// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestObservationRereadWaitsForPendingScenes(t *testing.T) {
	for _, test := range []struct {
		name    string
		target  content.ObservationID
		current bool
		queued  bool
		paused  bool
	}{
		{name: "paused current", target: content.ObservationBrassStairs, current: true, paused: true},
		{name: "paused queue", target: content.ObservationBrassStairs, queued: true, paused: true},
		{name: "paused current and queue", target: content.ObservationBrassStairs, current: true, queued: true, paused: true},
		{name: "current", target: content.ObservationBrassStairs, current: true},
		{name: "queue", target: content.ObservationBrassStairs, queued: true},
		{name: "unrecorded during paused current", target: content.ObservationCountingHouseGate, current: true, paused: true},
		{name: "unrecorded during paused queue", target: content.ObservationCountingHouseGate, queued: true, paused: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, store, set := levelSessionFixture(t, nil)
			snapshot := levelProgressBefore(t, service, set, content.LevelCountingHouseGate)
			loadFixture(t, service, store, snapshot)
			scene := content.LevelScene{ID: "counter-conversation", Units: []content.LevelSceneUnit{
				{ID: "counter-first", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"},
				{ID: "counter-second", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"},
			}}
			if test.current {
				service.levels.queue = append(service.levels.queue, scene)
				if err := service.openNextLevelScene(t.Context()); err != nil {
					t.Fatal(err)
				}
				if err := service.advanceLevelScene(t.Context(), levelSceneAdvance); err != nil {
					t.Fatal(err)
				}
			}
			if test.queued {
				queued := scene
				queued.ID = "counter-followup"
				service.levels.queue = append(service.levels.queue, queued)
			}
			if test.paused {
				if err := service.policy.Transition(t.Context(), OpenPause, ""); err != nil {
					t.Fatal(err)
				}
			}
			before := evidenceView(t, service)
			current, queue, unit := service.levels.current, slices.Clone(service.levels.queue), service.levels.unit
			progress, requests := service.committed.Data(t.Context()), len(store.requests)
			command, err := NewFrameCommand(t.Context(), FrameInput{Selections: []MenuSelection{{Action: RereadObservation, Target: string(test.target)}}})
			if err != nil {
				t.Fatal(err)
			}

			_, err = service.HandleFrame(t.Context(), command)
			if !errors.Is(err, InvalidAction) {
				t.Fatalf("pending prose allowed a reread: %v", err)
			}

			after := evidenceView(t, service)
			if service.levels.current != current || service.levels.unit != unit || !reflect.DeepEqual(queue, service.levels.queue) || !reflect.DeepEqual(before.Scene, after.Scene) || before.State != after.State || !reflect.DeepEqual(progress, service.committed.Data(t.Context())) || len(store.requests) != requests {
				t.Fatal("rejected reread changed the paused scene, queue or progress")
			}
			if slices.ContainsFunc(after.Menu, func(item MenuItem) bool { return item.Action == RereadObservation }) {
				t.Fatal("pending prose published an unavailable reread")
			}

			if test.paused {
				choose(t, service, "resume", "")
			}
			frame(t, service, FrameInput{})
			for range 4 {
				if service.levels.current == nil && len(service.levels.queue) == 0 {
					break
				}
				choose(t, service, SkipLevelScene, "")
			}
			if test.paused {
				if err = service.policy.Transition(t.Context(), OpenPause, ""); err != nil {
					t.Fatal(err)
				}
			}
			progress = service.committed.Data(t.Context())
			returnState := service.policy.State()

			for _, id := range []content.ObservationID{content.ObservationBrassStairs, content.ObservationTallyLoft, content.ObservationPierNine} {
				available := evidenceView(t, service)

				if !slices.ContainsFunc(available.Menu, func(item MenuItem) bool {
					return item.Action == RereadObservation && item.Target == string(id) && item.Label != ""
				}) {
					t.Fatalf("recorded evidence %s was not offered after prose finished", id)
				}

				reading := choose(t, service, RereadObservation, string(id))

				if reading.State != StateScene || !reading.Scene.Replay || !reading.Scene.CanSkip || reading.Scene.Observation != id {
					t.Fatalf("recorded evidence %s was not a skippable replay", id)
				}

				finished := choose(t, service, SkipLevelScene, "")

				if finished.State != returnState {
					t.Fatal("evidence replay lost the ordinary play or pause destination")
				}
			}

			if !reflect.DeepEqual(progress, service.committed.Data(t.Context())) || len(store.requests) != requests {
				t.Fatal("evidence replay changed committed progress")
			}
		})
	}
}
