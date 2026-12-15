// Copyright (C) 2026 crawter
// All rights reserved.

// Package audiogen produces original receipt-campaign audio and verifies its font handoff.
package audiogen

import (
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"
)

// SampleRate is the runtime stream rate, in frames per second.
const SampleRate = 48000

// Family identifies a directed sound family.
type Family string

const (
	Quay     Family = "amb-quay"
	Interior Family = "amb-interior"
	Pumps    Family = "amb-pumps"
	Music    Family = "music-bed"
	Step     Family = "sfx-step"
	Motion   Family = "sfx-motion"
	Limb     Family = "sfx-limb"
	Hit      Family = "sfx-hit"
	Throw    Family = "sfx-throw"
	Gate     Family = "sfx-gate"
	Service  Family = "sfx-service"
	Knock    Family = "sfx-knock"
)

// Format determines the production container and codec.
type Format string

const (
	WAV    Format = "wav"
	Vorbis Format = "ogg"
)

const noiseSeed uint64 = 61

var mon = monkit.Package()

// Recipe holds reproducible synthesis parameters. Durations serialize as nanoseconds.
// Pulses are dry source onsets, not echoes. A stream repeats the entire sample range.
// IDs are the stable integration keys; filenames are ID plus the format extension.
type Recipe struct {
	ID            string          `json:"id"`
	Family        Family          `json:"family"`
	Format        Format          `json:"format"`
	Duration      time.Duration   `json:"duration_ns"`
	Frequency     float64         `json:"frequency_hz"`
	EndFrequency  float64         `json:"end_frequency_hz"`
	Noise         float64         `json:"noise_mix"`
	Decay         float64         `json:"decay"`
	Seed          uint64          `json:"seed"`
	Pulses        []time.Duration `json:"pulses_ns"`
	PulseDuration time.Duration   `json:"pulse_duration_ns"`
	TargetRMSDB   float64         `json:"target_rms_dbfs"`
}

// Recipes returns an independent, ordered production inventory of 26 cues.
// The single sfx-knock recording is shared by Pier Nine and Vault.
func Recipes() []Recipe {
	return []Recipe{
		streamRecipe("amb-quay", Quay, 8*time.Second, 53),
		streamRecipe("amb-interior", Interior, 8*time.Second, 71),
		streamRecipe("amb-pumps", Pumps, 8*time.Second, 41),
		streamRecipe("music-bed", Music, 12*time.Second, 110),
		pulseRecipe("sfx-step-metal", Step, 180, 940, 620, .35, 8, []time.Duration{0}),
		pulseRecipe("sfx-step-wood", Step, 160, 170, 95, .5, 9, []time.Duration{0}),
		pulseRecipe("sfx-motion-jump", Motion, 220, 160, 380, .1, 2, []time.Duration{0}),
		pulseRecipe("sfx-motion-land", Motion, 240, 120, 60, .55, 7, []time.Duration{0}),
		pulseRecipe("sfx-motion-evade", Motion, 260, 500, 150, .75, 3, []time.Duration{0}),
		pulseRecipe("sfx-limb-detach", Limb, 300, 320, 110, .3, 7, []time.Duration{0}),
		pulseRecipe("sfx-limb-attach", Limb, 280, 180, 680, .2, 5, []time.Duration{0}),
		pulseRecipe("sfx-limb-regenerate", Limb, 1500, 90, 440, .15, 1, []time.Duration{0}),
		pulseRecipe("sfx-hit-body", Hit, 220, 95, 45, .65, 8, []time.Duration{0}),
		pulseRecipe("sfx-hit-metal", Hit, 350, 1100, 700, .25, 6, []time.Duration{0}),
		pulseRecipe("sfx-hit-lethal-warning", Hit, 900, 1200, 1600, 0, 1, []time.Duration{0, 300 * time.Millisecond, 600 * time.Millisecond}),
		pulseRecipe("sfx-throw-release", Throw, 200, 600, 200, .7, 3, []time.Duration{0}),
		pulseRecipe("sfx-throw-impact", Throw, 300, 750, 300, .3, 7, []time.Duration{0}),
		pulseRecipe("sfx-throw-refill", Throw, 450, 450, 900, .2, 5, []time.Duration{0, 200 * time.Millisecond}),
		pulseRecipe("sfx-gate-open", Gate, 700, 140, 280, .5, 2, []time.Duration{0}),
		pulseRecipe("sfx-gate-close", Gate, 600, 280, 70, .6, 4, []time.Duration{0}),
		pulseRecipe("sfx-gate-cart-bell", Gate, 800, 880, 880, .03, 8, []time.Duration{0}),
		pulseRecipe("sfx-gate-pump-bell", Gate, 1000, 440, 440, .03, 7, []time.Duration{0, 500 * time.Millisecond}),
		pulseRecipe("sfx-service-accept", Service, 300, 440, 660, 0, 2, []time.Duration{0}),
		pulseRecipe("sfx-service-saved", Service, 500, 660, 990, .1, 4, []time.Duration{0, 250 * time.Millisecond}),
		pulseRecipe("sfx-service-save-failed", Service, 650, 320, 120, .3, 2, []time.Duration{0, 350 * time.Millisecond}),
		{
			ID:            "sfx-knock",
			Family:        Knock,
			Format:        WAV,
			Duration:      1600 * time.Millisecond,
			Frequency:     185,
			EndFrequency:  110,
			Noise:         .25,
			Decay:         9,
			Seed:          noiseSeed,
			Pulses:        []time.Duration{100 * time.Millisecond, 850 * time.Millisecond, 1100 * time.Millisecond},
			PulseDuration: 120 * time.Millisecond,
			TargetRMSDB:   -26,
		},
	}
}

func streamRecipe(id string, family Family, duration time.Duration, frequency float64) Recipe {
	return Recipe{
		ID:           id,
		Family:       family,
		Format:       Vorbis,
		Duration:     duration,
		Frequency:    frequency,
		EndFrequency: frequency,
		TargetRMSDB:  -30,
	}
}

func pulseRecipe(id string, family Family, milliseconds int, start, end, noise, decay float64, pulses []time.Duration) Recipe {
	duration := time.Duration(milliseconds) * time.Millisecond
	pulseDuration := duration
	if len(pulses) > 1 {
		pulseDuration = min(pulses[1]-pulses[0]-20*time.Millisecond, duration-pulses[len(pulses)-1])
	}
	return Recipe{
		ID:            id,
		Family:        family,
		Format:        WAV,
		Duration:      duration,
		Frequency:     start,
		EndFrequency:  end,
		Noise:         noise,
		Decay:         decay,
		Seed:          noiseSeed,
		Pulses:        pulses,
		PulseDuration: pulseDuration,
		TargetRMSDB:   -22,
	}
}
