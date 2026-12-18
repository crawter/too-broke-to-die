// Copyright (C) 2026 crawter
// All rights reserved.

//go:build linux && cgo && !nocgo && !rgfw && !drm && !sdl && !sdl3 && !android && !memory

package input

import (
	"runtime/cgo"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestNativeButtonCallbackPreservesDeliveryOrderAndDrainsOnce(t *testing.T) {
	queue := &eventQueue{}
	handle := cgo.NewHandle(queue)
	t.Cleanup(handle.Delete)
	// Raw GLFW key, mouse-button and action tokens exercise the same exported
	// callback entry as the C window bridge, without a display or device.
	packets := []struct{ device, code, action int32 }{
		{device: 0, code: 69, action: 1},
		{device: 1, code: 1, action: 1},
		{device: 0, code: 69, action: 2},
		{device: 0, code: -1, action: 1},
		{device: 0, code: 69, action: 0},
		{device: 1, code: 1, action: 0},
		{device: 1, code: 1, action: 1},
		{device: 1, code: 1, action: 0},
		{device: 9, code: 69, action: 1},
		{device: 1, code: 99, action: 1},
	}
	want := []ButtonEvent{
		{Control: Control{Device: settings.Keyboard, Name: "E"}, Kind: session.Pressed},
		{Control: Control{Device: settings.Mouse, Name: "Right"}, Kind: session.Pressed},
		{Control: Control{Device: settings.Keyboard, Name: "E"}, Kind: session.Released},
		{Control: Control{Device: settings.Mouse, Name: "Right"}, Kind: session.Released},
		{Control: Control{Device: settings.Mouse, Name: "Right"}, Kind: session.Pressed},
		{Control: Control{Device: settings.Mouse, Name: "Right"}, Kind: session.Released},
	}

	for _, packet := range packets {
		lastReceiptButtonEvent(uintptr(handle), packet.device, packet.code, packet.action)
	}
	got, err := queue.take()
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("native callback lost or reordered quick taps: %+v", got)
	}
	again, err := queue.take()
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("callback events reached another frame: %+v", again)
	}
}
