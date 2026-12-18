// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func performanceCandidate() CandidateIdentity {
	return CandidateIdentity{Revision: "candidate", ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("b", 64)}
}

func gameplayCapture() *GameplayMeasurement {
	return &GameplayMeasurement{
		Revision: "candidate", ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("b", 64),
		Build:            "Go 1.26.0; linux amd64; -trimpath; fixture executable identity",
		ReferenceMachine: "test fixture, not a production reference machine", Hardware: "fixture CPU, GPU and memory",
		Software: "fixture OS, kernel, graphics driver and window system", Display: "1280x720 window; 60 Hz; vsync off",
		Input: "keyboard and mouse", Settings: "audio muted; default captions; reduced motion; 100 percent text",
		Scenario: "fixture consecutive presented frames during active gameplay", Method: "fixture present-to-present monotonic intervals; warm-up excluded",
		Executor: "test fixture, not a human measurement", ObservedAt: time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC),
		FrameNanoseconds: []int64{10_000_000, 20_000_000, 30_000_000},
	}
}

func TestPerformanceUsesObservedFramesNotTargetsOrProcessDuration(t *testing.T) {
	capture := gameplayCapture()

	report, err := MeasureGameplay(t.Context(), performanceCandidate(), capture)
	if err != nil {
		t.Fatal(err)
	}

	if report.Status != Fail || report.TargetFPS != 60 || report.Frames != 3 || report.ElapsedNS != 60_000_000 || report.MeanMS != 20 || report.P95MS != 30 || report.WorstMS != 30 || report.FPS != 50 {
		t.Fatalf("inaccurate observed timings: %+v", report)
	}
	capture.FrameNanoseconds[0] = 1
	if report.Observation.FrameNanoseconds[0] != 10_000_000 {
		t.Fatal("retained capture aliases mutable input")
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var restored PerformanceReport
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Observation.Build != capture.Build || restored.Observation.Hardware != capture.Hardware || restored.Observation.Software != capture.Software || restored.Observation.Display != capture.Display || restored.Observation.Input != capture.Input || restored.Observation.Method != capture.Method || restored.Observation.ExecutableSHA256 != capture.ExecutableSHA256 || restored.FPS != 50 {
		t.Fatal("persisted performance lost build, environment, method or actual FPS")
	}
}

func TestPerformanceThresholdAndDistribution(t *testing.T) {
	for _, test := range []struct {
		name   string
		frames []int64
		fps    float64
		status Status
	}{
		{name: "above target", frames: []int64{10_000_000, 10_000_000}, fps: 100, status: Pass},
		{name: "below target", frames: []int64{20_000_000, 20_000_000}, fps: 50, status: Fail},
		{name: "weighted frame rate not mean reciprocals", frames: []int64{5_000_000, 35_000_000}, fps: 50, status: Fail},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := gameplayCapture()
			capture.FrameNanoseconds = test.frames

			report, err := MeasureGameplay(t.Context(), performanceCandidate(), capture)
			if err != nil {
				t.Fatal(err)
			}

			if report.Status != test.status || report.FPS != test.fps {
				t.Fatalf("wrong frame-rate calculation: %+v", report)
			}
		})
	}
}

func TestPerformanceRetainsStutterWhenMeanMeetsTarget(t *testing.T) {
	capture := gameplayCapture()
	capture.FrameNanoseconds = make([]int64, 20)
	for i := range capture.FrameNanoseconds {
		capture.FrameNanoseconds[i] = 10_000_000
	}
	capture.FrameNanoseconds[19] = 100_000_000

	report, err := MeasureGameplay(t.Context(), performanceCandidate(), capture)
	if err != nil {
		t.Fatal(err)
	}

	if report.Status != Pass || report.ElapsedNS != 290_000_000 || report.MeanMS != 14.5 || report.P95MS != 10 || report.WorstMS != 100 {
		t.Fatalf("mean target comparison hid pacing distribution: %+v", report)
	}
}

func TestAbsentPerformanceIsUnverified(t *testing.T) {
	report, err := MeasureGameplay(t.Context(), performanceCandidate(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if report.Status != Unverified || report.TargetComparison != Unverified || report.FPS != 0 || report.Frames != 0 || report.Observation != nil || report.Reason == "" {
		t.Fatalf("absent representative run promoted to a measurement: %+v", report)
	}
}

func TestPerformanceRequiresIndependentCandidateIdentity(t *testing.T) {
	for _, test := range []struct {
		name      string
		candidate CandidateIdentity
		status    Status
		reason    string
	}{
		{name: "matching", candidate: performanceCandidate(), status: Fail, reason: "identities match"},
		{name: "different revision", candidate: CandidateIdentity{Revision: "other", ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("b", 64)}, status: Unverified, reason: "revision"},
		{name: "different executable", candidate: CandidateIdentity{Revision: "candidate", ExecutableSHA256: strings.Repeat("c", 64), ContentSHA256: strings.Repeat("b", 64)}, status: Unverified, reason: "executable SHA-256"},
		{name: "different content", candidate: CandidateIdentity{Revision: "candidate", ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("c", 64)}, status: Unverified, reason: "content SHA-256"},
		{name: "unavailable candidate", status: Unverified, reason: "identity unavailable"},
		{name: "unavailable revision", candidate: CandidateIdentity{ExecutableSHA256: strings.Repeat("a", 64), ContentSHA256: strings.Repeat("b", 64)}, status: Unverified, reason: "identity unavailable"},
		{name: "unavailable executable", candidate: CandidateIdentity{Revision: "candidate", ContentSHA256: strings.Repeat("b", 64)}, status: Unverified, reason: "identity unavailable"},
		{name: "unavailable content", candidate: CandidateIdentity{Revision: "candidate", ExecutableSHA256: strings.Repeat("a", 64)}, status: Unverified, reason: "identity unavailable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := gameplayCapture()

			report, err := MeasureGameplay(t.Context(), test.candidate, capture)
			if err != nil {
				t.Fatal(err)
			}

			if report.Status != test.status || report.Candidate != test.candidate || !strings.Contains(report.Reason, test.reason) {
				t.Fatalf("capture attributed without matching candidate identity: %+v", report)
			}
			if report.TargetComparison != Fail || report.FPS != 50 || report.Frames != 3 || report.MeanMS != 20 || report.P95MS != 30 || report.WorstMS != 30 {
				t.Fatalf("unattributed capture lost its actual statistics: %+v", report)
			}
		})
	}
}

func TestUnavailableCandidateDoesNotBypassCaptureValidation(t *testing.T) {
	capture := gameplayCapture()
	capture.FrameNanoseconds[0] = 0

	report, err := MeasureGameplay(t.Context(), CandidateIdentity{}, capture)

	if err == nil || report.Status != Unverified || report.TargetComparison != Unverified || report.Frames != 0 {
		t.Fatalf("unavailable identity bypassed interval validation: %+v, %v", report, err)
	}
}

func TestPerformanceRejectsIncompleteAndInvalidCaptures(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*GameplayMeasurement)
	}{
		{name: "no revision", mutate: func(capture *GameplayMeasurement) { capture.Revision = "" }},
		{name: "no build", mutate: func(capture *GameplayMeasurement) { capture.Build = "" }},
		{name: "no content hash", mutate: func(capture *GameplayMeasurement) { capture.ContentSHA256 = "invalid" }},
		{name: "no hardware", mutate: func(capture *GameplayMeasurement) { capture.Hardware = "" }},
		{name: "no reference identity", mutate: func(capture *GameplayMeasurement) { capture.ReferenceMachine = "" }},
		{name: "no software", mutate: func(capture *GameplayMeasurement) { capture.Software = "" }},
		{name: "no display", mutate: func(capture *GameplayMeasurement) { capture.Display = "" }},
		{name: "no input", mutate: func(capture *GameplayMeasurement) { capture.Input = "" }},
		{name: "no scenario", mutate: func(capture *GameplayMeasurement) { capture.Scenario = "" }},
		{name: "no method", mutate: func(capture *GameplayMeasurement) { capture.Method = "" }},
		{name: "no actual build", mutate: func(capture *GameplayMeasurement) { capture.ExecutableSHA256 = "not a digest" }},
		{name: "no date", mutate: func(capture *GameplayMeasurement) { capture.ObservedAt = time.Time{} }},
		{name: "no frames", mutate: func(capture *GameplayMeasurement) { capture.FrameNanoseconds = nil }},
		{name: "zero interval", mutate: func(capture *GameplayMeasurement) { capture.FrameNanoseconds[0] = 0 }},
		{name: "negative interval", mutate: func(capture *GameplayMeasurement) { capture.FrameNanoseconds[0] = -1 }},
		{name: "overflow", mutate: func(capture *GameplayMeasurement) { capture.FrameNanoseconds = []int64{math.MaxInt64, 1} }},
		{name: "inexact conversion", mutate: func(capture *GameplayMeasurement) { capture.FrameNanoseconds = []int64{(1 << 53) + 1} }},
		{name: "inexact sum", mutate: func(capture *GameplayMeasurement) { capture.FrameNanoseconds = []int64{1 << 53, 1} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := gameplayCapture()
			test.mutate(capture)

			report, err := MeasureGameplay(t.Context(), performanceCandidate(), capture)

			if err == nil || report.Status != Unverified || report.Frames != 0 || report.FPS != 0 {
				t.Fatalf("invalid capture became measured evidence: %+v, %v", report, err)
			}
		})
	}
}
