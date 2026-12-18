// Copyright (C) 2026 crawter
// All rights reserved.

package input

import (
	"context"
	"errors"
	"maps"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// A bounded callback buffer fails explicitly rather than silently losing a
// transition and leaving gameplay or a menu with an incorrect held state.
const maxButtonEvents = 4096

var (
	errNativeEvents  = errors.New("ordered native input is unavailable")
	errEventOverflow = errors.New("native button event buffer overflow")
)

type nativeDevice int32

const (
	nativeKeyboard nativeDevice = 0
	nativeMouse    nativeDevice = 1
)

type nativeAction int32

const (
	nativeRelease nativeAction = 0
	nativePress   nativeAction = 1
)

// ButtonEvent is one physical digital transition in native delivery order.
// Repeats are not transitions. Buttons in the same Snapshot report final state.
type ButtonEvent struct {
	Control Control
	Kind    session.EdgeKind
}

// eventQueue belongs to the window thread, including while its native
// callbacks run. It has no goroutine, global registry, or independent poll.
type eventQueue struct {
	events   []ButtonEvent
	overflow bool
}

// record is a callback hot path, measured by the enclosing native frame. Codes
// share raylib's GLFW keyboard and mouse tokens; repeat and unknown codes do
// not become gameplay presses.
func (queue *eventQueue) record(device nativeDevice, code int32, action nativeAction) {
	if action != nativePress && action != nativeRelease {
		return
	}
	var control Control
	switch device {
	case nativeKeyboard:
		control.Device = settings.Keyboard
		if (code >= 'A' && code <= 'Z') || (code >= '0' && code <= '9') {
			control.Name = string(rune(code))
		} else {
			for name, token := range keyCodes {
				if token == code {
					control.Name = name
					break
				}
			}
		}
	case nativeMouse:
		control.Device = settings.Mouse
		switch code {
		case int32(rl.MouseButtonLeft):
			control.Name = "Left"
		case int32(rl.MouseButtonRight):
			control.Name = "Right"
		case int32(rl.MouseButtonMiddle):
			control.Name = "Middle"
		}
	}
	if control.Name == "" {
		return
	}
	if len(queue.events) == maxButtonEvents {
		queue.overflow = true
		return
	}
	kind := session.Released
	if action == nativePress {
		kind = session.Pressed
	}
	queue.events = append(queue.events, ButtonEvent{Control: control, Kind: kind})
}

func (queue *eventQueue) take() ([]ButtonEvent, error) {
	if queue.overflow {
		return nil, errEventOverflow
	}
	events := queue.events
	queue.events = nil
	return events, nil
}

// NewNative creates the sampler and, where available, attaches an ordered
// callback buffer to the current native window. Other backends use raylib's
// per-frame button state; taps wholly between polls cannot be ordered there.
// Close must run on the owner thread before the window closes, even if Run
// never starts. Attached raylib callbacks remain chained.
func NewNative(ctx context.Context, values settings.Values, threadID ThreadID) (_ *Sampler, err error) {
	defer mon.Task()(&ctx)(&err)

	return newNativeSampler(ctx, values, threadID, attachNativeEvents)
}

// newNativeSampler receives the native callback acquisition boundary. Ownership
// of a returned detach function transfers immediately, including on failure.
func newNativeSampler(ctx context.Context, values settings.Values, threadID ThreadID, attach func(context.Context, *eventQueue) (func(), error)) (_ *Sampler, err error) {
	defer mon.Task()(&ctx)(&err)

	if attach == nil {
		return nil, errNativeEvents
	}
	sampler, err := New(ctx, values, threadID)
	if err != nil {
		return nil, err
	}
	queue := &eventQueue{}
	detach, err := attach(ctx, queue)
	if err != nil {
		if detach != nil {
			detach()
		}
		if errors.Is(err, errNativeEvents) {
			return sampler, nil
		}
		return nil, err
	}
	if detach == nil {
		return nil, errNativeEvents
	}

	sampler.events, sampler.detachEvents = queue, detach
	return sampler, nil
}

// Close detaches native callbacks exactly once. A display-free sampler owns
// no native resources. The caller must stop sampling before Close.
func (sampler *Sampler) Close(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if sampler == nil || sampler.detachEvents == nil {
		return nil
	}
	if sampler.threadID() != sampler.owner {
		return ErrThread
	}
	sampler.detachEvents()
	sampler.detachEvents = nil
	sampler.events = nil
	return nil
}

// buttonEdges replays physical transitions before final-state reconciliation.
// Aggregate each action over all its bindings so that releasing one alias does
// not release an action still held by another key, mouse button, or controller.
// This per-event hot path is measured by SampleSnapshot.
func (sampler *Sampler) buttonEdges(snapshot Snapshot, blocked map[Control]bool, interrupted bool) []session.ActionEdge {
	if !snapshot.Focused || interrupted || len(snapshot.Events) == 0 {
		return nil
	}
	state := snapshot
	state.Buttons = maps.Clone(snapshot.Buttons)
	if state.Buttons == nil {
		state.Buttons = make(map[Control]bool)
	}
	for _, event := range snapshot.Events {
		state.Buttons[event.Control] = sampler.previous.Buttons[event.Control]
	}
	var edges []session.ActionEdge
	for _, event := range snapshot.Events {
		state.Buttons[event.Control] = event.Kind == session.Pressed
		for _, binding := range sampler.bindings {
			if binding.Action == settings.Aim || binding.Device != event.Control.Device || binding.Control != event.Control.Name || blocked[event.Control] {
				continue
			}
			down := sampler.actionDown(state, binding.Action, blocked)
			if down == sampler.held[binding.Action] {
				continue
			}
			kind := session.Released
			if down {
				kind = session.Pressed
			}
			edges = append(edges, session.ActionEdge{Action: binding.Action, Kind: kind})
			sampler.held[binding.Action] = down
		}
	}
	return edges
}

func (sampler *Sampler) actionDown(snapshot Snapshot, action settings.Action, blocked map[Control]bool) bool {
	for _, binding := range sampler.bindings {
		if binding.Action != action || (binding.Device == settings.Mouse && binding.Control == "Wheel") {
			continue
		}
		control := Control{Device: binding.Device, Name: binding.Control}
		if !blocked[control] && controlValue(snapshot, control) != 0 {
			return true
		}
	}
	return false
}
