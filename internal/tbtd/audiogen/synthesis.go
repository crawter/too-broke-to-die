// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

const (
	maxDuration = time.Minute
	maxPeak     = .89
	minRMSDB    = -42.0
	maxRMSDB    = -12.0
	loopJump    = .02
	masterPeak  = .75
)

// Clip contains interleaved normalized PCM and frame-indexed half-open loop bounds.
// LoopEnd == 0 means a one-shot, not an empty loop.
type Clip struct {
	Samples    []float64
	SampleRate int
	Channels   int
	LoopStart  int
	LoopEnd    int
}

// Measurements are sample peak and unweighted whole-clip RMS, not LUFS or true peak.
type Measurements struct {
	Peak  float64 `json:"sample_peak"`
	RMSDB float64 `json:"rms_dbfs"`
}

// Synthesize renders one recipe without files, network, devices or external recordings.
func Synthesize(ctx context.Context, recipe Recipe) (_ Clip, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = validateRecipe(recipe); err != nil {
		return Clip{}, err
	}
	frames := int(recipe.Duration * SampleRate / time.Second)
	clip := Clip{Samples: make([]float64, frames), SampleRate: SampleRate, Channels: 1}
	if recipe.Format == Vorbis {
		clip.LoopEnd = frames
	}
	random := rand.New(rand.NewPCG(recipe.Seed, recipe.Seed+1))
	for i := range clip.Samples {
		if i%SampleRate == 0 {
			if err = ctx.Err(); err != nil {
				return Clip{}, err
			}
		}
		t := float64(i) / SampleRate
		if recipe.Format == Vorbis {
			// Integer-cycle partials and modulation share the full loop period.
			period := recipe.Duration.Seconds()
			phase := 2 * math.Pi * math.Round(recipe.Frequency*period) * t / period
			clip.Samples[i] = (math.Sin(phase) + .3*math.Sin(phase*2) + .15*math.Sin(phase*5)) * (1 + .3*math.Sin(2*math.Pi*t/period))
			continue
		}
		for _, onset := range recipe.Pulses {
			start := int(onset * SampleRate / time.Second)
			length := int(recipe.PulseDuration * SampleRate / time.Second)
			if length == 0 {
				continue
			}
			x := float64(i-start) / float64(length)
			if x <= 0 || x >= 1 {
				continue
			}
			phase := 2 * math.Pi * recipe.PulseDuration.Seconds() * (recipe.Frequency*x + (recipe.EndFrequency-recipe.Frequency)*x*x/2)
			tone := math.Sin(phase) + .25*math.Sin(phase*2.7)
			envelope := math.Pow(math.Sin(math.Pi*x), 2) * math.Exp(-recipe.Decay*x)
			clip.Samples[i] += envelope * ((1-recipe.Noise)*tone + recipe.Noise*(random.Float64()*2-1))
		}
	}
	measured := measure(clip.Samples)
	if measured.Peak == 0 {
		return Clip{}, errors.New("synthesis produced silence")
	}
	gain := math.Min(math.Pow(10, (recipe.TargetRMSDB-measured.RMSDB)/20), masterPeak/measured.Peak)
	for i := range clip.Samples {
		clip.Samples[i] *= gain
	}
	if _, err = Validate(ctx, clip); err != nil {
		return Clip{}, fmt.Errorf("cue %s: %w", recipe.ID, err)
	}

	return clip, nil
}

// Validate checks decoded PCM, loudness, peaks and loop bounds before publication.
func Validate(ctx context.Context, clip Clip) (_ Measurements, err error) {
	defer mon.Task()(&ctx)(&err)

	if clip.SampleRate != SampleRate || (clip.Channels != 1 && clip.Channels != 2) || len(clip.Samples) == 0 || len(clip.Samples)%clip.Channels != 0 || len(clip.Samples)/clip.Channels > SampleRate*int(maxDuration/time.Second) {
		return Measurements{}, errors.New("invalid PCM dimensions")
	}
	for _, sample := range clip.Samples {
		if math.IsNaN(sample) || math.IsInf(sample, 0) {
			return Measurements{}, errors.New("non-finite PCM sample")
		}
	}
	measured := measure(clip.Samples)
	if measured.Peak > maxPeak || measured.RMSDB < minRMSDB || measured.RMSDB > maxRMSDB {
		return Measurements{}, fmt.Errorf("PCM outside mastering limits: peak %.4f, RMS %.2f dBFS", measured.Peak, measured.RMSDB)
	}
	frames := len(clip.Samples) / clip.Channels
	if clip.LoopStart < 0 || clip.LoopEnd < 0 || (clip.LoopEnd == 0 && clip.LoopStart != 0) || (clip.LoopEnd != 0 && (clip.LoopEnd <= clip.LoopStart || clip.LoopEnd > frames)) {
		return Measurements{}, errors.New("invalid half-open loop bounds")
	}
	if clip.LoopEnd != 0 {
		for channel := range clip.Channels {
			first := clip.Samples[clip.LoopStart*clip.Channels+channel]
			last := clip.Samples[(clip.LoopEnd-1)*clip.Channels+channel]
			if math.Abs(first-last) > loopJump {
				return Measurements{}, errors.New("loop boundary discontinuity")
			}
		}
	}

	return measured, ctx.Err()
}

func validateRecipe(recipe Recipe) error {
	switch recipe.Family {
	case Quay, Interior, Pumps, Music, Step, Motion, Limb, Hit, Throw, Gate, Service, Knock:
	default:
		return errors.New("unsupported sound family")
	}
	if recipe.Duration <= 0 || recipe.Duration > maxDuration || !finite(recipe.Frequency) || !finite(recipe.EndFrequency) || recipe.Frequency <= 0 || recipe.EndFrequency <= 0 || recipe.Frequency >= SampleRate/8 || recipe.EndFrequency >= SampleRate/8 || !finite(recipe.Noise) || recipe.Noise < 0 || recipe.Noise > 1 || !finite(recipe.Decay) || recipe.Decay < 0 || !finite(recipe.TargetRMSDB) || recipe.TargetRMSDB < minRMSDB || recipe.TargetRMSDB > maxRMSDB {
		return errors.New("invalid synthesis parameters")
	}
	switch recipe.Format {
	case Vorbis:
		return nil
	case WAV:
		if recipe.PulseDuration <= 0 || len(recipe.Pulses) == 0 {
			return errors.New("missing dry pulse envelope")
		}
		for _, pulse := range recipe.Pulses {
			if pulse < 0 || pulse > recipe.Duration || recipe.PulseDuration > recipe.Duration-pulse {
				return errors.New("pulse outside cue")
			}
		}
		return nil
	default:
		return errors.New("unsupported production format")
	}
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// measure is a per-buffer primitive measured by the enclosing production operation.
func measure(samples []float64) Measurements {
	var peak, sum float64
	for _, sample := range samples {
		peak = math.Max(peak, math.Abs(sample))
		sum += sample * sample
	}
	return Measurements{Peak: peak, RMSDB: 10 * math.Log10(sum/float64(len(samples)))}
}
