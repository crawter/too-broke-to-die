// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"os"
	"slices"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
	"too-broke-to-die/internal/tbtd/desktop/audio"
	"too-broke-to-die/internal/tbtd/desktop/render"
	"too-broke-to-die/internal/tbtd/session"
)

func TestBossWarningVisibleWhenMuted(t *testing.T) {
	program := recoveryProgram(t)
	program.values.Audio.Master = 0
	definitions, view := publishedBossWarning(t)
	program.definitions = definitions
	program.texts = endingCatalogue(t)
	var err error
	program.ui, err = render.NewLevelInterface(t.Context(), program.texts, program.definitions, program.sampler, program.values)
	if err != nil {
		t.Fatal(err)
	}
	director, err := audio.NewDirector(t.Context(), os.DirFS("../../.."), program.definitions)
	if err != nil {
		t.Fatal(err)
	}

	for _, frame := range []struct {
		elapsed   time.Duration
		wantSound bool
	}{
		{wantSound: true},
		{elapsed: time.Second / 60},
		{elapsed: 7 * time.Second},
		{elapsed: time.Second / 60},
	} {
		cues, captions, err := director.Advance(t.Context(), view, frame.elapsed, true)
		if err != nil {
			t.Fatal(err)
		}
		if err = program.ui.SetSoundCaptions(t.Context(), captions); err != nil {
			t.Fatal(err)
		}
		if err = program.ui.Advance(t.Context(), view, frame.elapsed); err != nil {
			t.Fatal(err)
		}
		screen, err := program.ui.Plan(t.Context(), view)
		if err != nil {
			t.Fatal(err)
		}

		if !program.values.Interface.SoundCaptions || !slices.Contains(screen.Captions, "Danger preparing. Keep clear of the marked area.") {
			t.Fatalf("muted sustained warning is absent or marked historical: %v", screen.Captions)
		}
		heard := slices.ContainsFunc(cues, func(cue session.SemanticEvent) bool { return cue.Kind == string(content.SoundLethal) })
		if heard != frame.wantSound {
			t.Fatalf("boss warning sound edge: want %v, got %v", frame.wantSound, cues)
		}
	}
}

func publishedBossWarning(t *testing.T) (*content.Campaign, session.FrameView) {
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
		if document.Level.ID == content.LevelCountingHouseGate {
			break
		}
		for _, task := range document.Tasks {
			snapshot, err = owner.Accept(t.Context(), snapshot, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempt, ok := snapshot.ActiveAttempt()
			if !ok {
				t.Fatal("boss audio fixture has no active ticket")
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
		exit := campaign.LevelExitCandidate{Level: document.Level.ID}
		for _, observation := range document.Observations {
			exit.Observations = append(exit.Observations, campaign.ObservationCandidate{ID: observation.ID, Scenes: observation.Scenes, Evidence: observation.Evidence})
		}
		snapshot, err = owner.ExitLevel(t.Context(), snapshot, exit)
		if err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err = owner.Checkpoint(t.Context(), snapshot, "gate-arena-start")
	if err != nil {
		t.Fatal(err)
	}
	store := &endingProgress{snapshot: snapshot}
	service, err := session.NewWithLevels(t.Context(), owner, definitions, store, endingCatalogue(t))
	if err != nil {
		t.Fatal(err)
	}
	advance := func(input session.FrameInput) session.FrameView {
		command, commandErr := session.NewFrameCommand(t.Context(), input)
		if commandErr != nil {
			t.Fatal(commandErr)
		}
		view, frameErr := service.HandleFrame(t.Context(), command)
		if frameErr != nil {
			t.Fatal(frameErr)
		}
		return view
	}
	advance(session.FrameInput{Selections: []session.MenuSelection{{Action: "continue"}}})
	advance(session.FrameInput{})
	view := advance(session.FrameInput{Selections: []session.MenuSelection{{Action: "resume"}}})
	for range 400 {
		data := view.Data(t.Context())
		if data.Boss.Telegraph {
			return definitions, view
		}
		input := session.FrameInput{Elapsed: desktopRouteTick}
		if data.State == session.StateScene {
			input.Selections = []session.MenuSelection{{Action: "scene_advance"}}
		}
		view = advance(input)
	}
	t.Fatal("real session did not publish a boss warning")
	return nil, session.FrameView{}
}
