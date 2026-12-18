// Copyright (C) 2026 crawter
// All rights reserved.

package audio

import (
	"testing"

	"too-broke-to-die/internal/tbtd/session"
)

func TestEmptyInventoryLifecycle(t *testing.T) {
	files, _, native := fixture(t)

	mixer, err := newMixer(t.Context(), files, nil, func() uint64 { return 1 }, "shared", native)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := mixer.Close(t.Context()); closeErr != nil {
			t.Error(closeErr)
		}
	})

	if len(mixer.assets) != 0 || !mixer.opened {
		t.Fatal("empty inventory did not acquire a manageable device")
	}
	if err = mixer.Update(t.Context(), frameView(t, session.StateActive, event("not-installed", 1)), frame()); err != nil {
		t.Fatal(err)
	}
	if err = mixer.LoadGroup(t.Context(), "level-lantern-quay"); err != nil {
		t.Fatal(err)
	}
	if err = mixer.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	count := len(native.calls)
	if err = mixer.Close(t.Context()); err != nil || len(native.calls) != count {
		t.Fatal("repeated close released resources twice")
	}
}
