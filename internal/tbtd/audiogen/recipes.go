// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"context"
)

// Recipes returns independent synthesis inputs in stable export order. All
// sources are mathematical oscillators or seeded noise, never recordings.
func Recipes(ctx context.Context) []Recipe {
	defer mon.Task()(&ctx)(nil)

	return []Recipe{
		bed("amb-quay", "Slow estuary wash and tensioned mooring wire; no voices.", 0.065, []Partial{
			{Cycles: 240, Gain: 1, ModCycles: 2, ModDepth: 0.7},
			{Cycles: 407, Gain: 0.3, ModCycles: 3, ModDepth: 0.8},
			{Cycles: 961, Gain: 0.2, ModCycles: 1, ModDepth: 0.6},
		}),
		bed("amb-interior", "Quiet mechanical room tone; dialogue takes priority.", 0.045, []Partial{
			{Cycles: 400, Gain: 1, ModCycles: 1, ModDepth: 0.2},
			{Cycles: 803, Gain: 0.2, ModCycles: 2, ModDepth: 0.3},
		}),
		bed("amb-pumps", "Steady powered pump with a slow pressure cycle; bells are separate cues.", 0.075, []Partial{
			{Cycles: 320, Gain: 1, ModCycles: 8, ModDepth: 0.6},
			{Cycles: 640, Gain: 0.3, ModCycles: 8, ModDepth: 0.4},
			{Cycles: 1283, Gain: 0.1, ModCycles: 3, ModDepth: 0.3},
		}),
		bed("music-bed", "Optional restrained nondiegetic open fifth; silence preferred for dialogue and knock.", 0.04, []Partial{
			{Cycles: 880, Gain: 1, ModCycles: 1, ModDepth: 0.7},
			{Cycles: 1320, Gain: 0.4, ModCycles: 2, ModDepth: 0.5},
			{Cycles: 1760, Gain: 0.1, ModCycles: 1, ModDepth: 0.5},
		}),
		cue("sfx-step-metal", "Grounded metal footfall; never play in air.", 0.25, 0.22,
			pulse(0, 0.18, 610, 370, 1, 0.35, 7), pulse(0, 0.08, 120, 75, 0.7, 0.1, 5)),
		cue("sfx-step-wood", "Grounded timber footfall; never play in air.", 0.22, 0.22,
			pulse(0, 0.16, 180, 90, 1, 0.15, 8)),
		cue("sfx-motion-jump", "Short upward cloth motion.", 0.24, 0.22,
			pulse(0, 0.2, 180, 440, 1, 0.65, 3)),
		cue("sfx-motion-evade", "Low, fast lateral cloth motion.", 0.3, 0.22,
			pulse(0, 0.26, 320, 90, 1, 0.8, 2)),
		cue("sfx-motion-land", "Weighted landing, not an extra walking step.", 0.3, 0.27,
			pulse(0, 0.22, 95, 50, 1, 0.3, 6)),
		cue("sfx-limb-remove", "Dry collar disengagement, not gore.", 0.38, 0.25,
			pulse(0, 0.12, 920, 460, 1, 0.2, 5), pulse(0.16, 0.15, 220, 130, 0.8, 0.15, 5)),
		cue("sfx-limb-replace", "Collar contact then latch.", 0.4, 0.25,
			pulse(0, 0.2, 240, 280, 0.5, 0.1, 5), pulse(0.23, 0.1, 750, 750, 1, 0.2, 6)),
		cue("sfx-limb-regenerate", "Close, neutral fitted-limb swell; no explanation or supernatural voice.", 1.6, 0.25,
			pulse(0, 1.5, 110, 330, 1, 0.12, 0.5)),
		cue("sfx-hit", "Compact ordinary impact.", 0.3, 0.32,
			pulse(0, 0.22, 170, 65, 1, 0.4, 7)),
		cue("sfx-hit-lethal-warning", "Mandatory danger: three rising sharp pulses, unlike impacts and bells.", 0.8, 0.4,
			pulse(0, 0.16, 1100, 1500, 1, 0, 0.5), pulse(0.24, 0.16, 1300, 1700, 1, 0, 0.5), pulse(0.48, 0.24, 1500, 2100, 1, 0, 0.5)),
		cue("sfx-throw", "Tally weight release.", 0.32, 0.26,
			pulse(0, 0.24, 580, 160, 1, 0.5, 3)),
		cue("sfx-throw-impact", "Small hard tally weight strike.", 0.3, 0.3,
			pulse(0, 0.22, 1550, 750, 1, 0.15, 8)),
		cue("sfx-gate", "Service grille slide and stop; never the boarded historical gate.", 1.1, 0.28,
			pulse(0, 0.8, 140, 110, 0.6, 0.7, 1), pulse(0.85, 0.16, 100, 70, 1, 0.25, 7)),
		cue("sfx-gate-cart", "Released rail cart rattle.", 0.9, 0.27,
			pulse(0, 0.16, 220, 180, 1, 0.6, 5), pulse(0.22, 0.16, 200, 160, 0.8, 0.6, 5), pulse(0.44, 0.16, 180, 140, 0.6, 0.6, 5)),
		cue("sfx-gate-cart-bell", "Single bright cart-release bell.", 1.3, 0.28,
			pulse(0, 1.2, 880, 880, 1, 0, 5), pulse(0, 0.9, 2376, 2376, 0.35, 0, 7)),
		cue("sfx-gate-pump-bell", "Lower pump bell; repeat this cue for first and second cycle bells.", 1.5, 0.3,
			pulse(0, 1.4, 440, 440, 1, 0, 5), pulse(0, 1.1, 1188, 1188, 0.4, 0, 7)),
		cue("sfx-service-accept", "Two modest rising terminal contacts, not saved proof.", 0.5, 0.22,
			pulse(0, 0.14, 440, 440, 1, 0, 2), pulse(0.22, 0.18, 550, 550, 1, 0, 2)),
		cue("sfx-service-pending", "One soft neutral contact; pending never sounds certified.", 0.3, 0.18,
			pulse(0, 0.22, 330, 330, 1, 0, 3)),
		cue("sfx-service-saved", "Ascending three-note receipt acknowledgment; only after durable save.", 0.8, 0.27,
			pulse(0, 0.16, 440, 440, 1, 0, 2), pulse(0.2, 0.16, 550, 550, 1, 0, 2), pulse(0.4, 0.3, 660, 660, 1, 0, 3)),
		cue("sfx-service-failed-save", "Two separated descending rough contacts, never a success chime.", 0.8, 0.34,
			pulse(0, 0.23, 260, 180, 1, 0.2, 1), pulse(0.38, 0.3, 180, 95, 1, 0.2, 2)),
		cue("sfx-service-refused", "Short low refusal contact; show the visible reason.", 0.35, 0.24,
			pulse(0, 0.24, 170, 140, 1, 0.1, 2)),
		{
			ID:         "sfx-knock",
			Kind:       Cue,
			Seconds:    2.4,
			TargetPeak: 0.3,
			Pulses:     []Pulse{pulse(0.1, 0.12, 190, 110, 1, 0.12, 9), pulse(1.3, 0.12, 190, 110, 1, 0.12, 9), pulse(1.58, 0.12, 190, 110, 1, 0.12, 9)},
			Bindings:   []string{"pier-nine", "vault"},
			Direction:  "Sol's subjective perception: one dry knock, pause, two identical dry knocks. Mono, no echo, no reverb, no implied source; caption names Sol. Reuse this exact file in both scenes and prefer silence around it.",
		},
	}
}

func pulse(start, duration, hz, endHz, gain, noise, decay float64) Pulse {
	return Pulse{Start: start, Duration: duration, Hz: hz, EndHz: endHz, Gain: gain, Noise: noise, Decay: decay, Seed: 17957}
}

func cue(id, direction string, seconds, peak float64, pulses ...Pulse) Recipe {
	return Recipe{ID: id, Kind: Cue, Seconds: seconds, TargetPeak: peak, Pulses: pulses, Direction: direction}
}

func bed(id, direction string, peak float64, partials []Partial) Recipe {
	return Recipe{ID: id, Kind: Stream, Seconds: 8, TargetPeak: peak, Partials: partials, Direction: direction}
}
