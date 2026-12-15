// Copyright (C) 2026 crawter
// All rights reserved.

//go:build linux && cgo && !nocgo && !rgfw && !drm && !sdl && !sdl3 && !android && !memory

package input

/*
#include "events_glfw.h"
*/
import (
	"C"
)

import (
	"context"
	"runtime/cgo"
)

func attachNativeEvents(ctx context.Context, queue *eventQueue) (_ func(), err error) {
	defer mon.Task()(&ctx)(&err)

	// C retains an integer cgo handle, never a Go pointer. The C allocation
	// and handle live until the sampler detaches on the owning window thread.
	handle := cgo.NewHandle(queue)
	input := C.receipt_input_attach(C.uintptr_t(handle))
	if input == nil {
		handle.Delete()
		return nil, errNativeEvents
	}
	return func() {
		C.receipt_input_detach(input)
		handle.Delete()
	}, nil
}

// lastReceiptButtonEvent is a fixed C callback. The native window thread owns
// the handle and queue; the enclosing Sample measures input translation.
//
//export lastReceiptButtonEvent
func lastReceiptButtonEvent(handle uintptr, device int32, code int32, action int32) {
	queue := cgo.Handle(handle).Value().(*eventQueue)
	queue.record(nativeDevice(device), code, nativeAction(action))
}
