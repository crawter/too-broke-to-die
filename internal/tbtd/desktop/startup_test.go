// Copyright (C) 2026 crawter
// All rights reserved.

package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// TestNativeStartup exercises native construction and cleanup, not a playthrough
// or visual acceptance. It deliberately supplies no replacement media or device.
func TestNativeStartup(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("native startup unexecuted: DISPLAY is not set")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	config := Config{
		ContentDir: root, DataDir: t.TempDir(), ProductVersion: "baseline-probe",
		Sensitive: []string{"qualification-user"}, Windowed: true, DrainBudget: 5 * time.Second,
	}

	program, err := New(t.Context(), config)
	if err != nil {
		t.Fatalf("native startup failed (not a pass): %v", err)
	}
	defer func() {
		if err := program.Close(); err != nil {
			t.Error(err)
		}
		if rl.IsWindowReady() {
			t.Error("native window remained open after Close")
		}
	}()

	if !rl.IsWindowReady() {
		t.Fatal("native construction did not open a window")
	}
}
