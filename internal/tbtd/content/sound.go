// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"io/fs"
	"path"
	"slices"

	"too-broke-to-die/internal/tbtd/audiogen"
)

// SoundEvent identifies presentation feedback independently of prose and files.
type SoundEvent string

const (
	SoundQuay       SoundEvent = "quay"
	SoundInterior   SoundEvent = "interior"
	SoundPumps      SoundEvent = "pumps"
	SoundMusic      SoundEvent = "music"
	SoundStepMetal  SoundEvent = "step-metal"
	SoundStepWood   SoundEvent = "step-wood"
	SoundJump       SoundEvent = "jump"
	SoundLand       SoundEvent = "land"
	SoundEvade      SoundEvent = "evade"
	SoundDetach     SoundEvent = "detach"
	SoundAttach     SoundEvent = "attach"
	SoundRegenerate SoundEvent = "regenerate"
	SoundHitBody    SoundEvent = "hit-body"
	SoundHitMetal   SoundEvent = "hit-metal"
	SoundLethal     SoundEvent = "lethal-warning"
	SoundThrow      SoundEvent = "throw"
	SoundImpact     SoundEvent = "impact"
	SoundRefill     SoundEvent = "refill"
	SoundGateOpen   SoundEvent = "gate-open"
	SoundGateClose  SoundEvent = "gate-close"
	SoundCart       SoundEvent = "cart-bell"
	SoundPump       SoundEvent = "pump-bell"
	SoundAccept     SoundEvent = "accept"
	SoundSaved      SoundEvent = "saved"
	SoundSaveFailed SoundEvent = "save-failed"
	SoundKnock      SoundEvent = "knock"
)

// SoundCue is an explicit event, caption and export binding. Group ownership is
// derived from Levels by the same rule as visual assets; no runtime name is built.
type SoundCue struct {
	Event   SoundEvent     `json:"event"`
	ID      string         `json:"id"`
	Path    string         `json:"path"`
	Caption PresentationID `json:"caption"`
	Levels  []string       `json:"levels"`
}

// SoundBindings is the validated sound inventory shared by playback and captions.
type SoundBindings struct {
	SchemaVersion int        `json:"schema_version"`
	Cues          []SoundCue `json:"cues"`
}

// LoadSoundBindings rejects missing recipes, duplicate events and unresolved captions.
func LoadSoundBindings(ctx context.Context, filesystem fs.FS) (_ *SoundBindings, err error) {
	defer mon.Task()(&ctx)(&err)

	var bindings SoundBindings
	if err = readCampaignDocument(ctx, filesystem, "content/data/audio/bindings.json", &bindings); err != nil {
		return nil, err
	}
	recipes := audiogen.Recipes()
	if bindings.SchemaVersion != 1 || len(bindings.Cues) != len(recipes) {
		return nil, ErrInvalid.New("sound bindings must cover the synthesis inventory")
	}
	catalogue, err := LoadEnglish(ctx, filesystem)
	if err != nil {
		return nil, err
	}
	seenEvents, seenIDs := make(map[SoundEvent]bool), make(map[string]bool)
	for _, cue := range bindings.Cues {
		index := slices.IndexFunc(recipes, func(recipe audiogen.Recipe) bool { return recipe.ID == cue.ID })
		if index < 0 || seenEvents[cue.Event] || seenIDs[cue.ID] || !validSoundEvent(cue.Event) || !safeContentPath(cue.Path) {
			return nil, ErrInvalid.New("invalid or duplicate sound binding %s", cue.ID)
		}
		// This is a production-contract check, not runtime filename resolution.
		if cue.Path != path.Join("content", "audio", cue.ID+"."+string(recipes[index].Format)) {
			return nil, ErrInvalid.New("%s: export differs from generator contract", cue.ID)
		}
		if _, ok := catalogue.Entry(string(cue.Caption)); !ok {
			return nil, ErrInvalid.New("%s: missing caption %s", cue.ID, cue.Caption)
		}
		scopes := make(map[string]bool)
		for _, level := range cue.Levels {
			if scopes[level] || (level != string(SharedLoadGroup) && !registeredEnglishLevel(ctx, level)) {
				return nil, ErrInvalid.New("%s: unknown or duplicate sound scope %s", cue.ID, level)
			}
			scopes[level] = true
		}
		if len(cue.Levels) == 0 {
			return nil, ErrInvalid.New("%s: missing sound scope", cue.ID)
		}
		seenEvents[cue.Event], seenIDs[cue.ID] = true, true
	}
	return &bindings, nil
}

// Cue resolves an event without interpreting a filename or caption.
func (bindings *SoundBindings) Cue(event SoundEvent) (SoundCue, bool) {
	if bindings != nil {
		for _, cue := range bindings.Cues {
			if cue.Event == event {
				cue.Levels = slices.Clone(cue.Levels)
				return cue, true
			}
		}
	}
	return SoundCue{}, false
}

func validSoundEvent(event SoundEvent) bool {
	switch event {
	case SoundQuay, SoundInterior, SoundPumps, SoundMusic, SoundStepMetal, SoundStepWood,
		SoundJump, SoundLand, SoundEvade, SoundDetach, SoundAttach, SoundRegenerate,
		SoundHitBody, SoundHitMetal, SoundLethal, SoundThrow, SoundImpact, SoundRefill,
		SoundGateOpen, SoundGateClose, SoundCart, SoundPump, SoundAccept, SoundSaved, SoundSaveFailed, SoundKnock:
		return true
	default:
		return false
	}
}
