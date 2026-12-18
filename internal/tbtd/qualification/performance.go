// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// Unverified means a comparison lacks the required observation.
const Unverified Status = "unverified"

// TargetFPS is the provisional representative gameplay target, not a result.
const TargetFPS = 60

const maxFrameSamples = 2_000_000

// Integer nanoseconds through this bound remain exact when converted to float64.
const maxExactNanoseconds = 1 << 53

// GameplayMeasurement is a supplied representative desktop capture, not a
// scripted session duration. FrameNanoseconds contains consecutive presented
// frame intervals, after the warm-up described in Method. Its provenance must be
// independently reviewed; this type cannot establish that a human run occurred.
type GameplayMeasurement struct {
	Revision         string    `json:"revision"`
	ExecutableSHA256 string    `json:"executable_sha256"`
	ContentSHA256    string    `json:"content_sha256"`
	Build            string    `json:"build"`
	ReferenceMachine string    `json:"reference_machine"`
	Hardware         string    `json:"hardware"`
	Software         string    `json:"software"`
	Display          string    `json:"display"`
	Input            string    `json:"input"`
	Settings         string    `json:"settings"`
	Scenario         string    `json:"scenario"`
	Method           string    `json:"method"`
	Executor         string    `json:"executor"`
	ObservedAt       time.Time `json:"observed_at"`
	FrameNanoseconds []int64   `json:"frame_nanoseconds"`
}

// CandidateIdentity identifies independently recorded working-tree artifacts.
// Empty fields mean identity is unavailable; captures must never populate them.
// ContentSHA256 fingerprints the canonical runtime inventory generated from
// current content inputs, not a potentially stale committed manifest.
type CandidateIdentity struct {
	Revision         string `json:"revision"`
	ExecutableSHA256 string `json:"executable_sha256"`
	ContentSHA256    string `json:"content_sha256"`
}

// PerformanceReport retains the candidate, original observation and timing.
// Status attributes the target comparison only when all candidate identities
// match. TargetComparison retains the observed comparison even on a mismatch.
// Neither a match nor a passing comparison establishes provenance or G5 approval.
type PerformanceReport struct {
	Candidate        CandidateIdentity    `json:"candidate"`
	TargetComparison Status               `json:"target_comparison"`
	Status           Status               `json:"status"`
	Reason           string               `json:"reason"`
	TargetFPS        int                  `json:"target_fps"`
	Observation      *GameplayMeasurement `json:"observation"`
	Frames           int                  `json:"frames"`
	ElapsedNS        int64                `json:"elapsed_nanoseconds"`
	MeanMS           float64              `json:"mean_frame_ms"`
	P95MS            float64              `json:"p95_frame_ms"`
	WorstMS          float64              `json:"worst_frame_ms"`
	FPS              float64              `json:"observed_fps"`
}

// MeasureGameplay summarizes actual submitted intervals without replacing absent
// data with simulation ticks, process duration or the 60 FPS target.
func MeasureGameplay(ctx context.Context, candidate CandidateIdentity, measurement *GameplayMeasurement) (_ PerformanceReport, err error) {
	defer mon.Task()(&ctx)(&err)

	report := PerformanceReport{Candidate: candidate, Status: Unverified, TargetComparison: Unverified, TargetFPS: TargetFPS, Reason: "No representative gameplay capture supplied; reference-hardware performance is unverified."}
	if measurement == nil {
		return report, nil
	}
	copyOf := *measurement
	copyOf.FrameNanoseconds = slices.Clone(measurement.FrameNanoseconds)
	report.Observation = &copyOf
	for _, value := range []string{copyOf.Revision, copyOf.Build, copyOf.ReferenceMachine, copyOf.Hardware, copyOf.Software, copyOf.Display, copyOf.Input, copyOf.Settings, copyOf.Scenario, copyOf.Method, copyOf.Executor} {
		if strings.TrimSpace(value) == "" {
			return report, errors.New("incomplete representative gameplay metadata")
		}
	}
	if !validSHA256(copyOf.ExecutableSHA256) || !validSHA256(copyOf.ContentSHA256) || copyOf.ObservedAt.IsZero() || len(copyOf.FrameNanoseconds) == 0 || len(copyOf.FrameNanoseconds) > maxFrameSamples {
		return report, errors.New("missing build/content hashes, observation date or valid frame sample count")
	}
	var total int64
	for _, interval := range copyOf.FrameNanoseconds {
		if interval <= 0 || interval > maxExactNanoseconds || total > maxExactNanoseconds-interval {
			return report, errors.New("presented frame intervals are invalid or exceed the exact nanosecond range")
		}
		total += interval
	}
	ordered := slices.Clone(copyOf.FrameNanoseconds)
	slices.Sort(ordered)
	report.Frames, report.ElapsedNS = len(ordered), total
	report.MeanMS = float64(total) / float64(report.Frames) / float64(time.Millisecond)
	report.P95MS = float64(ordered[(len(ordered)*95+99)/100-1]) / float64(time.Millisecond)
	report.WorstMS = float64(ordered[len(ordered)-1]) / float64(time.Millisecond)
	report.FPS = float64(report.Frames) * float64(time.Second) / float64(total)
	report.TargetComparison = Fail
	if report.FPS >= TargetFPS {
		report.TargetComparison = Pass
	}
	if strings.TrimSpace(candidate.Revision) == "" || !validSHA256(candidate.ExecutableSHA256) || !validSHA256(candidate.ContentSHA256) {
		report.Reason = "Candidate identity unavailable; observed timings cannot be attributed to this candidate."
		return report, nil
	}
	var mismatched []string
	if copyOf.Revision != candidate.Revision {
		mismatched = append(mismatched, "revision")
	}
	if copyOf.ExecutableSHA256 != candidate.ExecutableSHA256 {
		mismatched = append(mismatched, "executable SHA-256")
	}
	if copyOf.ContentSHA256 != candidate.ContentSHA256 {
		mismatched = append(mismatched, "content SHA-256")
	}
	if len(mismatched) > 0 {
		report.Reason = "Capture does not match candidate: " + strings.Join(mismatched, ", ") + ". Observed timings are not attributed to this candidate."
		return report, nil
	}
	report.Status = report.TargetComparison
	report.Reason = "Capture identities match the recorded candidate: mean presented FPS compared with the provisional target. Frame distribution and capture provenance require review; this is not full release qualification."
	return report, nil
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, digit := range value {
		if (digit < '0' || digit > '9') && (digit < 'a' || digit > 'f') {
			return false
		}
	}
	return true
}
