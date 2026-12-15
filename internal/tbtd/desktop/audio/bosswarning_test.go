// Copyright (C) 2026 crawter
// All rights reserved.

package audio

import (
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestBossTelegraphWarningEdges(t *testing.T) {
	for _, encounter := range []struct {
		level content.LocationID
		boss  content.EncounterID
	}{
		{level: content.LevelCountingHouseGate, boss: content.BossRook},
		{level: content.LevelClosingSeal, boss: content.BossInterlock},
	} {
		t.Run(string(encounter.boss), func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(encounter.level)
			data.Boss.ID = encounter.boss
			frames := []struct {
				telegraph    bool
				markers      []session.WorldMarker
				wantCues     int
				wantCaptions int
			}{
				{telegraph: true, wantCues: 1, wantCaptions: 1},
				{telegraph: true, wantCaptions: 1},
				{telegraph: true, markers: []session.WorldMarker{
					{ID: string(encounter.boss) + ":danger:0", Kind: "danger", Key: content.StateTelegraph},
					{ID: string(encounter.boss) + ":danger:1", Kind: "danger", Key: content.StateTelegraph},
				}, wantCaptions: 1},
				{markers: []session.WorldMarker{{ID: string(encounter.boss) + ":danger:0", Kind: "danger", Key: content.StateActive}}},
				{telegraph: true, markers: []session.WorldMarker{{ID: string(encounter.boss) + ":danger:0", Kind: "danger", Key: content.StateTelegraph}}, wantCues: 1, wantCaptions: 1},
				{telegraph: true, wantCaptions: 1},
			}

			for _, frame := range frames {
				data.World.Tick++
				data.Boss.Telegraph, data.World.Markers = frame.telegraph, frame.markers
				cues, captions, err := director.Advance(t.Context(), directionView(t, data), 0, true)
				if err != nil {
					t.Fatal(err)
				}

				heard, shown := 0, 0
				for _, cue := range cueIDs(cues) {
					if cue == "sfx-hit-lethal-warning" {
						heard++
					}
				}
				for _, caption := range captions {
					if caption.ID == "CAP-WARN-LETHAL" {
						shown++
					}
				}
				if heard != frame.wantCues || shown != frame.wantCaptions {
					t.Fatalf("tick %d: wanted %d sounds and %d captions, got %v %v", data.World.Tick, frame.wantCues, frame.wantCaptions, cueIDs(cues), captions)
				}
			}
		})
	}
}

func TestBossWarningCaptionSurvivesPresentationSuspension(t *testing.T) {
	for _, test := range []struct {
		state   session.AppState
		focused bool
	}{
		{state: session.StatePause, focused: true},
		{state: session.StateLedger, focused: true},
		{state: session.StateActive, focused: false},
	} {
		t.Run(string(test.state), func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(content.LevelCountingHouseGate)
			data.Boss = session.BossView{ID: content.BossRook, Telegraph: true}
			if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
				t.Fatal(err)
			}
			data.State = test.state

			cues, captions, err := director.Advance(t.Context(), directionView(t, data), 0, test.focused)
			if err != nil {
				t.Fatal(err)
			}

			if len(cues) != 0 || !slices.Contains(captions, session.TextView{Kind: content.UnitCaption, ID: "CAP-WARN-LETHAL"}) {
				t.Fatalf("live warning was replayed or marked historical during suspension: %v %v", cues, captions)
			}
		})
	}
}

func TestEnemyDangerWarningsKeepTheirOwnEdges(t *testing.T) {
	for _, test := range []struct {
		name string
		boss session.BossView
	}{
		{name: "ordinary encounter"},
		{name: "alongside boss", boss: session.BossView{ID: content.BossRook, Telegraph: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			director := directedAudio(t)
			data := directionData(content.LevelCountingHouseGate)
			data.Boss = test.boss
			var bossMarkers []session.WorldMarker
			if test.boss.ID != "" {
				bossMarkers = []session.WorldMarker{{ID: "b-rook:danger:0", Kind: "danger", Key: content.StateTelegraph}}
			}
			data.World.Markers = bossMarkers
			if _, _, err := director.Advance(t.Context(), directionView(t, data), 0, true); err != nil {
				t.Fatal(err)
			}
			frames := []struct {
				key  content.StateKey
				want int
			}{
				{key: content.StateTelegraph, want: 1},
				{key: content.StateTelegraph},
				{key: content.StateActive},
				{key: content.StateTelegraph, want: 1},
				{},
				{key: content.StateTelegraph, want: 1},
			}

			for _, frame := range frames {
				data.World.Tick++
				data.World.Markers = slices.Clone(bossMarkers)
				if frame.key != "" {
					data.World.Markers = append(data.World.Markers, session.WorldMarker{ID: "guard:attack", Kind: "danger", Key: frame.key})
				}
				cues, captions, err := director.Advance(t.Context(), directionView(t, data), 0, true)
				if err != nil {
					t.Fatal(err)
				}

				if len(cues) != frame.want || (frame.want > 0 && !slices.Contains(cueIDs(cues), "sfx-hit-lethal-warning")) {
					t.Fatalf("enemy warning was lost or repeated: tick %d, want %d, got %v", data.World.Tick, frame.want, cueIDs(cues))
				}
				if frame.want > 0 && !slices.ContainsFunc(captions, func(caption session.TextView) bool { return caption.ID == "CAP-WARN-LETHAL" }) {
					t.Fatal("enemy warning lost its accessible caption")
				}
			}
		})
	}
}

func TestBossWarningDoesNotDependOnMarkerText(t *testing.T) {
	director := directedAudio(t)
	data := directionData(content.LevelCountingHouseGate)
	data.Boss = session.BossView{ID: content.BossRook, Telegraph: true}
	data.World.Markers = []session.WorldMarker{{ID: "rook", Kind: "boss", Label: "arbitrary translated label"}}

	cues, captions, err := director.Advance(t.Context(), directionView(t, data), 0, true)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(cueIDs(cues), "sfx-hit-lethal-warning") || !slices.ContainsFunc(captions, func(caption session.TextView) bool { return caption.ID == "CAP-WARN-LETHAL" }) {
		t.Fatalf("session telegraph did not produce accessible warning: %v %v", cues, captions)
	}
}
