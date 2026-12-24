// Copyright (C) 2026 crawter
// All rights reserved.

package audio

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func directedAudio(t *testing.T) *Director {
	t.Helper()
	levels, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for i := range levels.Levels {
		document := &levels.Levels[i]
		for j := range document.Scenes {
			scene := &document.Scenes[j]
			if scene.Observation == content.ObservationPierNine || scene.Observation == content.ObservationVaultDeclaration {
				scene.Units = append(scene.Units, content.LevelSceneUnit{ID: "subjective-knock", Kind: content.UnitCaption, Text: "CAP-AUDIO-KNOCK", Perceiver: "CHR-SOL"})
			}
		}
	}
	definitions, err := content.NewLevelCampaign(t.Context(), levels)
	if err != nil {
		t.Fatal(err)
	}
	director, err := NewDirector(t.Context(), os.DirFS("../../../.."), definitions)
	if err != nil {
		t.Fatal(err)
	}
	return director
}

func directionView(t *testing.T, data session.FrameViewData) session.FrameView {
	t.Helper()
	view, err := session.NewFrameView(t.Context(), data, campaign.Snapshot{}, "campaign", 0)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func directionData(level content.LocationID) session.FrameViewData {
	return session.FrameViewData{
		State:    session.StateActive,
		World:    session.WorldView{Location: level, Generation: 1, Tick: 1},
		Player:   session.PlayerView{Health: 100, Grounded: true, Limbs: [4]bool{true, true, true, true}},
		Entities: []session.EntityView{{ID: "player", X: 20}},
	}
}

func cueIDs(events []session.SemanticEvent) []string {
	var ids []string
	for _, event := range events {
		ids = append(ids, eventAsset(event))
	}
	return ids
}

func TestDirectedFootstepsMaterialAndAirborneSilence(t *testing.T) {
	for _, test := range []struct {
		name     string
		level    content.LocationID
		grounded bool
		want     string
	}{
		{name: "wood", level: content.LevelLanternQuay, grounded: true, want: "sfx-step-wood"},
		{name: "metal", level: content.LevelBrassStairs, grounded: true, want: "sfx-step-metal"},
		{name: "air", level: content.LevelLanternQuay, grounded: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(test.level)
			data.Player.Grounded = test.grounded
			if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
				t.Fatal(err)
			}
			var ids []string

			for range 3 {
				data.World.Tick++
				data.Entities[0].X += 30
				cues, _, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, cueIDs(cues)...)
			}

			if test.want == "" && len(ids) != 0 {
				t.Fatalf("airborne movement sounded: %v", ids)
			}
			if test.want != "" && !slices.Equal(ids, []string{test.want}) {
				t.Fatalf("material footstep: %v", ids)
			}
		})
	}
}

func TestDirectedActionFeedbackAndCaptions(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*session.FrameViewData)
		want   string
	}{
		{name: "jump", change: func(data *session.FrameViewData) {
			data.Player.Grounded = false
			data.Player.Velocity.Y = 100
		}, want: "sfx-motion-jump"},
		{name: "evade", change: func(data *session.FrameViewData) { data.Player.Action = "evade" }, want: "sfx-motion-evade"},
		{name: "detach", change: func(data *session.FrameViewData) { data.Player.Limbs[0] = false }, want: "sfx-limb-detach"},
		{name: "regenerate", change: func(data *session.FrameViewData) { data.Player.Channel = "regenerate" }, want: "sfx-limb-regenerate"},
		{name: "hurt", change: func(data *session.FrameViewData) { data.Player.Health = 90 }, want: "sfx-hit-body"},
		{name: "throw", change: func(data *session.FrameViewData) {
			data.Player.Action = "throw"
			data.Player.AttackReleased = true
		}, want: "sfx-throw-release"},
		{name: "refill", change: func(data *session.FrameViewData) { data.Player.Feces = 5 }, want: "sfx-throw-refill"},
		{name: "impact", change: func(data *session.FrameViewData) {
			data.World.Effects = []session.EffectEvent{{Tick: 2, Entity: "target", Kind: "feces"}}
		}, want: "sfx-throw-impact"},
		{name: "accept", change: func(data *session.FrameViewData) { data.ServiceStatus = "active" }, want: "sfx-service-accept"},
		{name: "lethal", change: func(data *session.FrameViewData) {
			data.World.Markers = []session.WorldMarker{{ID: "tide", Kind: "hazard", Key: content.StateTelegraph}}
		}, want: "sfx-hit-lethal-warning"},
		{name: "failed save", change: func(data *session.FrameViewData) {
			data.State = session.StateError
			data.Save = session.SaveError
		}, want: "sfx-service-save-failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(content.LevelLanternQuay)
			if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
				t.Fatal(err)
			}
			data.World.Tick++
			test.change(&data)

			cues, captions, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Contains(cueIDs(cues), test.want) || len(captions) == 0 {
				t.Fatalf("feedback missing: %v %v", cueIDs(cues), captions)
			}
			again, _, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
			if err != nil || len(again) != 0 {
				t.Fatalf("state edge replayed: %v %v", again, err)
			}
		})
	}
}

func TestDirectedDetachAndRefitOpenScenesWithoutLosingCues(t *testing.T) {
	for _, action := range []struct {
		scene    string
		unit     string
		attached bool
		cue      string
		caption  content.PresentationID
	}{
		{scene: "quay-arm-free", unit: "quay-replace-tutorial", attached: false, cue: "sfx-limb-detach", caption: "CAP-TEAR"},
		{scene: "quay-arm-fitted", unit: "quay-worker-steady", attached: true, cue: "sfx-limb-attach", caption: "CAP-REPLACE"},
	} {
		t.Run(action.scene, func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(content.LevelLanternQuay)
			data.Player.Limbs[0] = !action.attached
			if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
				t.Fatal(err)
			}
			data.World.Tick++
			data.Player.Limbs[0] = action.attached
			data.State = session.StateScene
			data.Scene = session.SceneView{ID: action.scene, Unit: action.unit, Paused: true}

			cues, captions, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Contains(cueIDs(cues), action.cue) || !slices.ContainsFunc(captions, func(caption session.TextView) bool { return caption.ID == action.caption }) {
				t.Fatalf("action feedback lost when its scene opened: %v %v", cueIDs(cues), captions)
			}
			again, _, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
			if err != nil || len(again) != 0 {
				t.Fatalf("paused scene repeated action feedback: %v %v", cueIDs(again), err)
			}
			data.State, data.Scene = session.StateActive, session.SceneView{}
			resumed, _, err := director.Advance(t.Context(), directionView(t, data), 0, true)
			if err != nil || len(resumed) != 0 {
				t.Fatalf("scene exit repeated action feedback: %v %v", cueIDs(resumed), err)
			}
		})
	}
}

func TestKnockBindsAuthoredPerceptionIdentically(t *testing.T) {
	director := directedAudio(t)
	var heard []string

	for unit := range director.knocks {
		data := directionData(unit.level)
		data.State = session.StateScene
		data.Scene = session.SceneView{ID: unit.scene, Unit: unit.unit, Kind: content.UnitCaption, Perceiver: "CHR-SOL", Paused: true}
		cues, captions, err := director.Advance(t.Context(), directionView(t, data), 0, true)
		if err != nil {
			t.Fatal(err)
		}
		for i, cue := range cues {
			if eventAsset(cue) == "sfx-knock" {
				heard = append(heard, eventAsset(cue))
				if captions[i].Perceiver != "CHR-SOL" || captions[i].ID != "CAP-AUDIO-KNOCK" {
					t.Fatal("subjective caption lost Sol's perspective")
				}
			}
		}
	}

	if !slices.Equal(heard, []string{"sfx-knock", "sfx-knock"}) {
		t.Fatalf("the two perceptions did not share the dry recording: %v", heard)
	}
}

func TestProxyAudioIsSilentWithoutOpeningADevice(t *testing.T) {
	files, _, native := fixture(t)
	record := content.ManifestRecord{ID: "sfx-hit-body", Kind: "effect", LoadGroup: "shared", Status: content.AssetProxy, Audio: &content.AudioRequirement{Variations: 1}}

	mixer, err := newMixer(t.Context(), files, []content.ManifestRecord{record}, func() uint64 { return 1 }, "shared", native)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mixer.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})

	if !mixer.silent || native.opened || native.loads != 0 {
		t.Fatal("proxy acquired a native audio resource")
	}
	if err = mixer.Update(t.Context(), frameView(t, session.StateActive, event("sfx-hit-body", 1)), frame()); err != nil {
		t.Fatal(err)
	}
	mixer.mode = content.VerifyRelease
	if _, err = mixer.readGroup(t.Context(), "shared"); !errors.Is(err, content.ErrFinalMediaMissing) {
		t.Fatalf("release allowed proxy audio: %v", err)
	}
}

func TestMixerGroupsAndQuietBackgrounds(t *testing.T) {
	_, _, native := fixture(t)
	music, ambience := &stream{}, &stream{}
	mixer := &Mixer{
		native: native, musicDuck: 1, ambientDuck: 1,
		assets:  map[string]*asset{"music-bed": {record: content.ManifestRecord{Kind: "music"}, stream: music}, "amb-quay": {record: content.ManifestRecord{Kind: "ambience"}, stream: ambience}},
		streams: map[string]*streamPlayback{"music-bed": {gain: 1}, "amb-quay": {gain: 1}},
	}
	f := Frame{Settings: settings.Audio{Master: 100, Music: 100, Effects: 100, Ambience: 100}, Elapsed: time.Second}

	mixer.updateMix(f)

	if native.volumes[music] <= 0 || native.volumes[ambience] <= 0 {
		t.Fatal("enabled groups were inaudible")
	}
	f.Settings.Effects = 0
	mixer.updateMix(f)
	if native.volumes[ambience] != 0 || native.volumes[music] <= 0 {
		t.Fatal("SFX mute did not isolate music")
	}
	f.Settings.Effects, f.Settings.Music = 100, 0
	mixer.updateMix(f)
	if native.volumes[music] != 0 || native.volumes[ambience] <= 0 {
		t.Fatal("music mute did not isolate SFX")
	}
	f.Settings.Music, f.Dialogue = 100, true
	mixer.updateMix(f)
	if native.volumes[music] != 0 || native.volumes[ambience] != 0 {
		t.Fatal("background did not yield to dialogue")
	}
	f.Dialogue = false
	mixer.quietUntil = 1600 * time.Millisecond
	mixer.updateMix(f)
	if native.volumes[music] != 0 || native.volumes[ambience] != 0 {
		t.Fatal("background did not yield to the dry knock")
	}
	mixer.clock = 2 * time.Second
	f.Settings.Master = 0
	mixer.updateMix(f)
	if native.volumes[music] != 0 || native.volumes[ambience] != 0 {
		t.Fatal("master mute left a group audible")
	}
}

func TestDirectedContactsUseTheirSimulationTicks(t *testing.T) {
	director := directedAudio(t)
	data := directionData(content.LevelLanternQuay)
	if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
		t.Fatal(err)
	}
	data.World.Tick = 5
	data.Events = []session.SemanticEvent{{Kind: "impact", Tick: 3, Entity: "player-1"}}

	cues, captions, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(cueIDs(cues), []string{"sfx-throw-impact"}) || len(captions) != 1 || captions[0].ID != "CAP-FEC-HIT" {
		t.Fatalf("batched-tick impact lost audio or caption binding: %v %v", cueIDs(cues), captions)
	}
	again, _, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
	if err != nil || len(again) != 0 {
		t.Fatal("one tick-local contact replayed on repeated presentation")
	}
}

func TestDirectedLevelEntryAndTransitionsAreQuiet(t *testing.T) {
	director := directedAudio(t)
	levels := content.CanonicalRegistry(t.Context()).Levels
	if len(levels) != 10 {
		t.Fatalf("want ten campaign levels, got %d", len(levels))
	}
	for i, level := range levels {
		t.Run(string(level.ID), func(t *testing.T) {
			data := directionData(level.ID)
			data.World.Generation = uint64(i + 1)
			for _, state := range []session.AppState{session.StateActive, session.StateScene, session.StatePause, session.StateActive} {
				data.State = state

				cues, captions, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
				if err != nil {
					t.Fatal(err)
				}

				if cues == nil || len(cues) != 0 || len(captions) != 0 {
					t.Fatalf("idle %s frame selected audio or captions: %v %v", state, cueIDs(cues), captions)
				}
			}
		})
	}
}

func TestDirectedWorldTransitionFeedback(t *testing.T) {
	for _, test := range []struct {
		name   string
		level  content.LocationID
		before func(*session.FrameViewData)
		after  func(*session.FrameViewData)
		want   string
	}{
		{name: "landing", level: content.LevelLanternQuay,
			before: func(data *session.FrameViewData) { data.Player.Grounded = false },
			after:  func(data *session.FrameViewData) { data.Player.Grounded = true }, want: "sfx-motion-land"},
		{name: "fitting", level: content.LevelBrassStairs,
			before: func(data *session.FrameViewData) { data.Player.Limbs[0] = false },
			after:  func(data *session.FrameViewData) { data.Player.Limbs[0] = true }, want: "sfx-limb-attach"},
		{name: "equipment struck", level: content.LevelClosingSeal,
			before: func(data *session.FrameViewData) {
				data.Boss = session.BossView{ID: content.BossInterlock, Health: 100}
			},
			after: func(data *session.FrameViewData) { data.Boss.Health = 90 }, want: "sfx-hit-metal"},
		{name: "gate opens", level: content.LevelPierNine,
			before: func(data *session.FrameViewData) {
				data.World.Markers = []session.WorldMarker{{ID: "grille", Kind: "gate", Key: content.StateWaiting}}
			},
			after: func(data *session.FrameViewData) { data.World.Markers[0].Key = content.StateSaved }, want: "sfx-gate-open"},
		{name: "gate closes", level: content.LevelPierNine,
			before: func(data *session.FrameViewData) {
				data.World.Markers = []session.WorldMarker{{ID: "grille", Kind: "gate", Key: content.StateSaved}}
			},
			after: func(data *session.FrameViewData) { data.World.Markers[0].Key = content.StateWaiting }, want: "sfx-gate-close"},
		{name: "cart release", level: content.LevelBrassStairs,
			before: func(data *session.FrameViewData) { data.ServiceStatus = "active" },
			after: func(data *session.FrameViewData) {
				data.ServiceStatus = "certified"
				data.State = session.StateScene
			}, want: "sfx-gate-cart-bell"},
		{name: "pump safe window", level: content.LevelDrownedPumps,
			before: func(data *session.FrameViewData) {
				data.World.Markers = []session.WorldMarker{{ID: "flood", Kind: "hazard", Key: content.StateActive}}
			},
			after: func(data *session.FrameViewData) { data.World.Markers[0].Key = content.StateWaiting }, want: "sfx-gate-pump-bell"},
	} {
		t.Run(test.name, func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(test.level)
			test.before(&data)
			if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
				t.Fatal(err)
			}
			data.World.Tick++
			test.after(&data)

			cues, _, err := director.Advance(t.Context(), directionView(t, data), time.Second/60, true)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Contains(cueIDs(cues), test.want) {
				t.Fatalf("transition feedback missing: %v", cueIDs(cues))
			}
		})
	}
}

func TestDirectedSavedFeedbackRequiresAcknowledgment(t *testing.T) {
	director := directedAudio(t)
	levels, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := content.NewLevelCampaign(t.Context(), levels)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(t.Context(), definitions)
	if err != nil {
		t.Fatal(err)
	}
	const campaignID = "00000000-0000-4000-8000-000000000001"
	proposal, err := owner.Prepare(t.Context(), campaign.Snapshot{}, campaign.Transition{CampaignID: campaignID, Sequence: 1, Attempt: &campaign.AttemptChange{Action: campaign.AttemptAccept, Deed: content.TaskFreightQuay}})
	if err != nil {
		t.Fatal(err)
	}
	data := directionData(content.LevelLanternQuay)
	data.State, data.Save = session.StateSaving, session.SavePending
	pending, err := session.NewFrameView(t.Context(), data, campaign.Snapshot{}, campaignID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = director.Advance(t.Context(), pending, 0, true); err != nil {
		t.Fatal(err)
	}
	data.State, data.Save = session.StateActive, session.SaveConfirmed
	data.Events = []session.SemanticEvent{{Kind: "saved", Durable: true, Revision: 1, Operation: session.OperationID{Event: "accept", Sequence: 1}}}
	acknowledged, err := session.NewFrameView(t.Context(), data, proposal, campaignID, 1)
	if err != nil {
		t.Fatal(err)
	}

	cues, captions, err := director.Advance(t.Context(), acknowledged, 0, true)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(cueIDs(cues), "sfx-service-saved") || !slices.ContainsFunc(captions, func(caption session.TextView) bool { return caption.ID == "CAP-UI-SAVED" }) {
		t.Fatalf("acknowledged feedback missing: %v %v", cueIDs(cues), captions)
	}
	for _, cue := range cues {
		if eventAsset(cue) == "sfx-service-saved" && (!cue.Durable || cue.Revision != 1 || cue.Operation.Sequence != 1) {
			t.Fatal("saved sound lost exact acknowledgment identity")
		}
	}
	again, _, err := director.Advance(t.Context(), acknowledged, 0, true)
	if err != nil || slices.Contains(cueIDs(again), "sfx-service-saved") {
		t.Fatal("acknowledgment replayed a saved cue")
	}
}
