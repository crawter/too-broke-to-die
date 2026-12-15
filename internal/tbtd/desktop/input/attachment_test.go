// Copyright (C) 2026 crawter
// All rights reserved.

package input

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestUnavailableAttachmentKeepsPolledInputUsable(t *testing.T) {
	for _, partial := range []bool{false, true} {
		t.Run(fmt.Sprint(partial), func(t *testing.T) {
			detached := 0
			attach := func(context.Context, *eventQueue) (func(), error) {
				if partial {
					return func() { detached++ }, fmt.Errorf("backend attachment: %w", errNativeEvents)
				}
				return nil, errNativeEvents
			}
			sampler, err := newNativeSampler(t.Context(), settings.Defaults(t.Context()), func() uint64 { return 1 }, attach)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := sampler.Close(t.Context()); err != nil {
					t.Error(err)
				}
			})
			var edges []session.ActionEdge

			for _, pressed := range []bool{false, true, true, false, false} {
				command, sampleErr := sampler.SampleSnapshot(t.Context(), Frame{View: Viewport{Width: 1280, Height: 720}}, Snapshot{Focused: true, Buttons: map[Control]bool{{Device: settings.Keyboard, Name: "Enter"}: pressed}})
				if sampleErr != nil {
					t.Fatal(sampleErr)
				}
				edges = append(edges, command.Data(t.Context()).Edges...)
			}
			if err = sampler.Close(t.Context()); err != nil {
				t.Fatal(err)
			}

			wantDetached := 0
			if partial {
				wantDetached = 1
			}
			if sampler.events != nil || sampler.detachEvents != nil || detached != wantDetached {
				t.Fatal("polling fallback retained a partial native attachment")
			}
			if !slices.Equal(edges, []session.ActionEdge{{Action: settings.MenuConfirm, Kind: session.Pressed}, {Action: settings.MenuConfirm, Kind: session.Released}}) {
				t.Fatalf("polled input lost or repeated transitions: %+v", edges)
			}
		})
	}
}
