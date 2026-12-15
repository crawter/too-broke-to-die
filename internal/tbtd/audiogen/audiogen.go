// Copyright (C) 2026 crawter
// All rights reserved.

// Package audiogen synthesizes The Last Receipt's original, recording-free audio.
package audiogen

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/spacemonkeygo/monkit/v3"
)

const (
	// SampleRate matches the desktop stream mixer's PCM contract.
	SampleRate      = 48000
	maxSeconds      = 60
	peakCeiling     = 0.5 // At least 6 dB of sample-peak headroom before mixing.
	minRMSDB        = -48.0
	maxRMSDB        = -14.0
	maxDC           = 0.005
	maxSeam         = 0.002
	pcmScale        = 32767.0
	attackFraction  = 0.04
	releaseFraction = 0.12
)

var mon = monkit.Package()

// Kind distinguishes positional effects from looping beds.
type Kind string

const (
	// Cue is a short mono PCM WAV.
	Cue Kind = "cue"
	// Stream is a mono Ogg Vorbis bed with an exclusive loop end.
	Stream Kind = "stream"
)

// Pulse is an enveloped chirp plus deterministic white noise. Times are seconds;
// frequencies are Hz. Each pulse has its own noise seed and no delay or reverb.
type Pulse struct {
	Start    float64 `json:"start_seconds"`
	Duration float64 `json:"duration_seconds"`
	Hz       float64 `json:"start_hz"`
	EndHz    float64 `json:"end_hz"`
	Gain     float64 `json:"gain"`
	Noise    float64 `json:"noise_mix"`
	Decay    float64 `json:"decay"`
	Seed     uint32  `json:"noise_seed"`
}

// Partial is a periodic tone. Integer cycles and modulation cycles over the
// entire buffer make both value and slope continuous across the loop seam.
type Partial struct {
	Cycles    int     `json:"cycles"`
	Gain      float64 `json:"gain"`
	ModCycles int     `json:"mod_cycles"`
	ModDepth  float64 `json:"mod_depth"`
}

// Recipe is the complete reproducible synthesis input for one stable asset id.
type Recipe struct {
	ID         string    `json:"id"`
	Kind       Kind      `json:"kind"`
	Seconds    float64   `json:"seconds"`
	TargetPeak float64   `json:"target_peak"`
	Pulses     []Pulse   `json:"pulses,omitempty"`
	Partials   []Partial `json:"partials,omitempty"`
	Bindings   []string  `json:"bindings,omitempty"`
	Direction  string    `json:"direction"`
}

// PCM contains normalized mono samples and sample-index loop boundaries.
type PCM struct {
	Samples   []float64
	LoopStart int
	LoopEnd   int
}

// Metrics are sample-peak and whole-buffer unweighted RMS measurements, not
// integrated LUFS or a claim of perceptual loudness qualification.
type Metrics struct {
	Peak  float64 `json:"sample_peak"`
	RMSDB float64 `json:"rms_dbfs"`
	DC    float64 `json:"dc"`
	Seam  float64 `json:"loop_seam"`
}

// Synthesize renders and validates one recipe without opening any device.
func Synthesize(ctx context.Context, recipe Recipe) (_ PCM, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = recipe.validate(); err != nil {
		return PCM{}, err
	}
	pcm := PCM{Samples: make([]float64, int(math.Round(recipe.Seconds*SampleRate)))}
	if recipe.Kind == Stream {
		pcm.LoopEnd = len(pcm.Samples)
	}
	for _, pulse := range recipe.Pulses {
		addPulse(pcm.Samples, pulse)
	}
	for i := range pcm.Samples {
		if i%SampleRate == 0 {
			if err = ctx.Err(); err != nil {
				return PCM{}, err
			}
		}
		phase := float64(i) / float64(len(pcm.Samples))
		for _, partial := range recipe.Partials {
			modulation := 1 + partial.ModDepth*math.Sin(2*math.Pi*float64(partial.ModCycles)*phase)
			pcm.Samples[i] += partial.Gain * modulation * math.Sin(2*math.Pi*float64(partial.Cycles)*phase)
		}
	}

	var peak float64
	for _, sample := range pcm.Samples {
		peak = math.Max(peak, math.Abs(sample))
	}
	if peak == 0 {
		return PCM{}, errors.New("silent synthesis")
	}
	// Round the peak down to a representable PCM16 value so quantization
	// cannot exceed the requested ceiling by half a quantization step.
	targetPeak := math.Floor(recipe.TargetPeak*pcmScale) / pcmScale
	for i := range pcm.Samples {
		pcm.Samples[i] = math.Round(pcm.Samples[i]*targetPeak/peak*pcmScale) / pcmScale
	}
	if _, err = Validate(ctx, pcm); err != nil {
		return PCM{}, fmt.Errorf("%s: %w", recipe.ID, err)
	}
	return pcm, nil
}

func (recipe Recipe) validate() error {
	if recipe.ID == "" || !finite(recipe.Seconds) || recipe.Seconds <= 0 || recipe.Seconds > maxSeconds || !finite(recipe.TargetPeak) || recipe.TargetPeak <= 0 || recipe.TargetPeak > peakCeiling {
		return errors.New("invalid synthesis duration or peak")
	}
	if (recipe.Kind != Cue && recipe.Kind != Stream) || (recipe.Kind == Cue && len(recipe.Partials) != 0) || (recipe.Kind == Stream && len(recipe.Pulses) != 0) {
		return errors.New("invalid synthesis kind or source")
	}
	for _, pulse := range recipe.Pulses {
		if !finite(pulse.Start) || !finite(pulse.Duration) || !finite(pulse.Hz) || !finite(pulse.EndHz) || !finite(pulse.Gain) || !finite(pulse.Noise) || !finite(pulse.Decay) || pulse.Start < 0 || pulse.Duration*SampleRate < 2 || pulse.Start+pulse.Duration > recipe.Seconds || pulse.Hz <= 0 || pulse.EndHz <= 0 || pulse.Hz >= SampleRate/2 || pulse.EndHz >= SampleRate/2 || pulse.Gain <= 0 || pulse.Noise < 0 || pulse.Noise > 1 || pulse.Decay < 0 || pulse.Seed == 0 {
			return errors.New("invalid pulse")
		}
	}
	for _, partial := range recipe.Partials {
		if partial.Cycles <= 0 || float64(partial.Cycles)/recipe.Seconds >= SampleRate/2 || partial.ModCycles < 0 || !finite(partial.Gain) || partial.Gain <= 0 || !finite(partial.ModDepth) || partial.ModDepth < 0 || partial.ModDepth > 1 {
			return errors.New("invalid loop partial")
		}
	}
	return nil
}

// Validate rejects silence, non-finite samples, clipping, excessive DC,
// unsuitable RMS levels and discontinuous or out-of-range loop boundaries.
func Validate(ctx context.Context, pcm PCM) (_ Metrics, err error) {
	defer mon.Task()(&ctx)(&err)

	if len(pcm.Samples) == 0 || len(pcm.Samples) > maxSeconds*SampleRate {
		return Metrics{}, errors.New("invalid PCM length")
	}
	if (pcm.LoopStart != 0 || pcm.LoopEnd != 0) && (pcm.LoopStart < 0 || pcm.LoopEnd <= pcm.LoopStart || pcm.LoopEnd > len(pcm.Samples)) {
		return Metrics{}, errors.New("invalid loop boundaries")
	}
	var (
		metrics Metrics
		energy  float64
	)
	for _, sample := range pcm.Samples {
		if !finite(sample) {
			return Metrics{}, errors.New("non-finite PCM")
		}
		metrics.Peak = math.Max(metrics.Peak, math.Abs(sample))
		metrics.DC += sample
		energy += sample * sample
	}
	if energy == 0 {
		return Metrics{}, errors.New("silent PCM")
	}
	metrics.DC /= float64(len(pcm.Samples))
	metrics.RMSDB = 10 * math.Log10(energy/float64(len(pcm.Samples)))
	if pcm.LoopEnd != 0 {
		metrics.Seam = math.Abs(pcm.Samples[pcm.LoopStart] - pcm.Samples[pcm.LoopEnd-1])
	}
	if metrics.Peak > peakCeiling || metrics.RMSDB < minRMSDB || metrics.RMSDB > maxRMSDB || math.Abs(metrics.DC) > maxDC || metrics.Seam > maxSeam {
		return metrics, errors.New("PCM exceeds peak, RMS, DC or seam limits")
	}
	return metrics, ctx.Err()
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// addPulse is measured by Synthesize, rather than creating a span per sample.
func addPulse(samples []float64, pulse Pulse) {
	start := int(math.Round(pulse.Start * SampleRate))
	count := int(math.Round(pulse.Duration * SampleRate))
	seed := pulse.Seed
	for i := 0; i < count && start+i < len(samples); i++ {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		noise := float64(seed)/float64(^uint32(0))*2 - 1
		u := float64(i) / float64(count-1)
		t := float64(i) / SampleRate
		phase := 2 * math.Pi * (pulse.Hz*t + (pulse.EndHz-pulse.Hz)*t*t/(2*pulse.Duration))
		// A short sine-squared attack and release prevent boundary clicks.
		attack := math.Sin(math.Pi / 2 * math.Min(1, u/attackFraction))
		release := math.Sin(math.Pi / 2 * math.Min(1, (1-u)/releaseFraction))
		envelope := attack * attack * release * release * math.Exp(-pulse.Decay*u)
		samples[start+i] += pulse.Gain * envelope * ((1-pulse.Noise)*math.Sin(phase) + pulse.Noise*noise)
	}
}
