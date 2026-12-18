// Copyright (C) 2026 crawter
// All rights reserved.

package audio

import (
	"context"
	"io/fs"
	"math"
	"slices"
	"strings"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

const stepDistance = 64

type sceneUnit struct {
	level content.LocationID
	scene string
	unit  string
}

// Director translates published state into presentation cues without owning a
// device. Its captions therefore survive muted, absent and failed audio output.
// The frame-loop owner calls it once per frame; it starts no goroutines.
type Director struct {
	bindings             *content.SoundBindings
	knocks               map[sceneUnit]bool
	previous             session.FrameViewData
	haveView             bool
	distance             float64
	sequence             uint32
	backgroundLevel      content.LocationID
	backgroundGeneration uint64
}

// NewDirector borrows the campaign's authored scene identities, not its rules.
func NewDirector(ctx context.Context, filesystem fs.FS, campaign *content.Campaign) (_ *Director, err error) {
	defer mon.Task()(&ctx)(&err)

	if campaign == nil {
		return nil, content.ErrInvalid.New("missing sound campaign")
	}
	bindings, err := content.LoadSoundBindings(ctx, filesystem)
	if err != nil {
		return nil, err
	}
	levels, err := campaign.LevelData(ctx)
	if err != nil {
		return nil, err
	}
	director := &Director{bindings: bindings, knocks: make(map[sceneUnit]bool)}
	if levels != nil {
		for _, document := range levels.Levels {
			for _, scene := range document.Scenes {
				perception := (document.Level.ID == content.LevelPierNine && scene.Observation == content.ObservationPierNine) ||
					(document.Level.ID == content.LevelVault && scene.Observation == content.ObservationVaultDeclaration)
				for _, unit := range scene.Units {
					if perception && unit.Kind == content.UnitCaption && unit.Perceiver == "CHR-SOL" {
						director.knocks[sceneUnit{level: document.Level.ID, scene: scene.ID, unit: unit.ID}] = true
					}
				}
			}
		}
	}
	return director, nil
}

// Advance emits cues only at visible state edges and keeps live warnings in
// its caption packet. Background selections are explicit and can be restored
// without replaying historical action or save cues.
func (director *Director) Advance(ctx context.Context, view session.FrameView, elapsed time.Duration, focused bool) (_ []session.SemanticEvent, _ []session.TextView, err error) {
	defer mon.Task()(&ctx)(&err)

	if director == nil || director.bindings == nil || elapsed < 0 {
		return nil, nil, session.InvalidAction
	}
	data := view.Data(ctx)
	old := director.previous
	fresh := !director.haveView || old.World.Generation != data.World.Generation || old.World.Location != data.World.Location || old.Progress.Campaign != data.Progress.Campaign
	cues := make([]session.SemanticEvent, 0)
	var captions []session.TextView
	emit := func(event content.SoundEvent) {
		cue, ok := director.bindings.Cue(event)
		if !ok {
			return
		}
		director.sequence++
		cues = append(cues, session.SemanticEvent{Kind: string(event), Tick: data.World.Tick, Entity: "sound-direction", Ordinal: director.sequence, Parameters: []session.EventParameter{{Name: "asset", Value: cue.ID}}})
		caption := session.TextView{Kind: content.UnitCaption, ID: cue.Caption}
		if event == content.SoundKnock {
			caption.Perceiver = "CHR-SOL"
		}
		captions = append(captions, caption)
	}
	if focused && (data.State == session.StateActive || data.State == session.StateScene) {
		if data.Boss.ID != "" && data.Boss.Telegraph && (fresh || old.Boss.ID != data.Boss.ID || !old.Boss.Telegraph) {
			emit(content.SoundLethal)
		}
		if director.backgroundLevel != data.World.Location || director.backgroundGeneration != data.World.Generation {
			if ambience, _, ok := levelSound(data.World.Location); ok {
				emit(ambience)
				emit(content.SoundMusic)
				director.backgroundLevel, director.backgroundGeneration = data.World.Location, data.World.Generation
			}
		}
		unit := sceneUnit{level: data.World.Location, scene: data.Scene.ID, unit: data.Scene.Unit}
		if director.knocks[unit] && (fresh || old.Scene.ID != data.Scene.ID || old.Scene.Unit != data.Scene.Unit || old.State != session.StateScene) {
			emit(content.SoundKnock)
		}
	}
	if focused && director.haveView && old.Save != data.Save && data.Save == session.SaveError {
		emit(content.SoundSaveFailed)
	}
	if focused && director.haveView && !old.RestorationReady && old.State != session.StateRestoring && !data.RestorationReady && data.State != session.StateRestoring {
		for _, event := range data.Events {
			if !fresh && !event.Durable && event.Tick > old.World.Tick {
				switch content.SoundEvent(event.Kind) {
				case content.SoundImpact:
					emit(content.SoundImpact)
				case content.SoundHitBody:
					emit(content.SoundHitBody)
				case content.SoundQuay, content.SoundInterior, content.SoundPumps, content.SoundMusic,
					content.SoundStepMetal, content.SoundStepWood, content.SoundJump, content.SoundLand,
					content.SoundEvade, content.SoundDetach, content.SoundAttach, content.SoundRegenerate,
					content.SoundHitMetal, content.SoundLethal, content.SoundThrow, content.SoundRefill,
					content.SoundGateOpen, content.SoundGateClose, content.SoundCart, content.SoundPump,
					content.SoundAccept, content.SoundSaved, content.SoundSaveFailed, content.SoundKnock:
					// These cues use published state edges rather than contact events.
				}
			}
			if event.Durable && event.Revision > old.Progress.Revision && event.Revision <= data.Progress.Revision {
				switch event.Kind {
				case "saved", "receipt", "victory":
					emit(content.SoundSaved)
					if len(cues) > 0 {
						cue := &cues[len(cues)-1]
						cue.Durable, cue.Revision, cue.Operation = true, event.Revision, event.Operation
					}
				}
			}
		}
	}
	if focused && !fresh && (data.State == session.StateActive || data.State == session.StateScene) {
		if data.ServiceStatus == "active" && (old.Tracked != data.Tracked || old.ServiceStatus != data.ServiceStatus) {
			emit(content.SoundAccept)
		}
		if data.ServiceStatus == "certified" && old.ServiceStatus != data.ServiceStatus && data.World.Location == content.LevelBrassStairs {
			emit(content.SoundCart)
		}
		// A completed simulation action can open a scene on the same tick.
		// The scene pauses future ticks, not the feedback for that action.
		if old.State == session.StateActive && data.World.Tick > old.World.Tick {
			director.actionCues(ctx, old, data, emit)
		}
	}
	if data.Boss.ID != "" && data.Boss.Telegraph && (data.State == session.StateActive || data.State == session.StateScene || data.State == session.StatePause || data.State == session.StateLedger) {
		// Captions describe the live warning even between sound edges or while
		// paused; otherwise the interface would present it as historical.
		if cue, ok := director.bindings.Cue(content.SoundLethal); ok {
			caption := session.TextView{Kind: content.UnitCaption, ID: cue.Caption}
			if !slices.Contains(captions, caption) {
				captions = append(captions, caption)
			}
		}
	}
	if fresh || !data.Player.Grounded || !focused || data.State != session.StateActive {
		director.distance = 0
	}
	director.previous, director.haveView = data, true
	return cues, captions, nil
}

func (director *Director) actionCues(ctx context.Context, old, data session.FrameViewData, emit func(content.SoundEvent)) {
	defer mon.Task()(&ctx)(nil)

	player, before := data.Player, old.Player
	if before.Grounded && !player.Grounded && player.Velocity.Y > 0 {
		emit(content.SoundJump)
	}
	if !before.Grounded && player.Grounded {
		emit(content.SoundLand)
	}
	if player.Action == "evade" && before.Action != "evade" {
		emit(content.SoundEvade)
	}
	if player.Channel == "regenerate" && before.Channel != "regenerate" {
		emit(content.SoundRegenerate)
	}
	for socket, attached := range player.Limbs {
		if before.Limbs[socket] && !attached {
			emit(content.SoundDetach)
			break
		}
		if !before.Limbs[socket] && attached {
			emit(content.SoundAttach)
			break
		}
	}
	if player.Health < before.Health {
		emit(content.SoundHitBody)
	}
	if data.Boss.ID != "" && data.Boss.ID == old.Boss.ID && data.Boss.Health < old.Boss.Health {
		sound := content.SoundHitBody
		if data.Boss.ID == content.BossInterlock {
			sound = content.SoundHitMetal
		}
		emit(sound)
	}
	if player.Action == "throw" && player.AttackReleased && (!before.AttackReleased || before.AttackStart != player.AttackStart) {
		emit(content.SoundThrow)
	}
	if player.Feces > before.Feces {
		emit(content.SoundRefill)
	}
	if player.Grounded && before.Grounded && (player.Limbs[2] || player.Limbs[3]) {
		for _, entity := range data.Entities {
			if entity.ID != "player" {
				continue
			}
			for _, previous := range old.Entities {
				if previous.ID != "player" {
					continue
				}
				distance := math.Abs(entity.X - previous.X)
				if distance < stepDistance {
					director.distance += distance
				}
			}
		}
		if director.distance >= stepDistance {
			director.distance = math.Mod(director.distance, stepDistance)
			_, surface, ok := levelSound(data.World.Location)
			if ok {
				emit(surface)
			}
		}
	}
	for _, marker := range data.World.Markers {
		previous, exists := markerState(old.World.Markers, marker.ID, marker.Kind)
		if exists && previous == marker.Key {
			continue
		}
		switch marker.Kind {
		case "danger":
			// Boss envelopes share the danger kind with ordinary enemies, but
			// their warning sound is driven by the encounter's telegraph edge.
			bossDanger := data.Boss.ID != "" && strings.HasPrefix(marker.ID, string(data.Boss.ID)+":danger:")
			if marker.Key == content.StateTelegraph && !bossDanger {
				emit(content.SoundLethal)
			}
		case "hazard":
			if marker.Key == content.StateTelegraph {
				emit(content.SoundLethal)
			}
			if data.World.Location == content.LevelDrownedPumps && marker.Key == content.StateWaiting && previous == content.StateActive {
				emit(content.SoundPump)
			}
		case "gate":
			if exists && marker.Key == content.StateSaved {
				emit(content.SoundGateOpen)
			} else if exists && previous == content.StateSaved {
				emit(content.SoundGateClose)
			}
		}
	}
	for _, effect := range data.World.Effects {
		if effect.Tick <= old.World.Tick {
			continue
		}
		switch effect.Kind {
		case "hit":
			if effect.Entity != "player" {
				emit(content.SoundHitBody)
			}
		case "feces":
			emit(content.SoundImpact)
		}
	}
}

func markerState(markers []session.WorldMarker, id, kind string) (content.StateKey, bool) {
	for _, marker := range markers {
		if marker.ID == id && marker.Kind == kind {
			return marker.Key, true
		}
	}
	return "", false
}

// levelSound is explicit material and acoustic direction, not an asset-name rule.
func levelSound(level content.LocationID) (content.SoundEvent, content.SoundEvent, bool) {
	switch level {
	case content.LevelLanternQuay, content.LevelPierNine:
		return content.SoundQuay, content.SoundStepWood, true
	case content.LevelTallyLoft:
		return content.SoundInterior, content.SoundStepWood, true
	case content.LevelDrownedPumps:
		return content.SoundPumps, content.SoundStepMetal, true
	case content.LevelBrassStairs, content.LevelCountingHouseGate, content.LevelSutureAnnex, content.LevelCountingHouseHall, content.LevelVault, content.LevelClosingSeal:
		return content.SoundInterior, content.SoundStepMetal, true
	default:
		return "", "", false
	}
}
