// Copyright (C) 2026 crawter
// All rights reserved.

package audio

import (
	"errors"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestMixedAudioRecordsKeepRuntimeValidation(t *testing.T) {
	for _, test := range []struct {
		name    string
		corrupt bool
	}{
		{name: "valid export"},
		{name: "corrupt export", corrupt: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, inventory, native := fixture(t)
			runtime := inventory[0]
			runtime.Status = content.AssetAccepted
			records := []content.ManifestRecord{
				runtime,
				{ID: "SFX-REFERENCE", Kind: "effect", LoadGroup: "shared", Status: content.AssetReferenceOnly},
				{ID: "SFX-REJECTED", Kind: "effect", LoadGroup: "shared", Status: content.AssetRejected},
			}
			if test.corrupt {
				files[runtime.ExportPath].Data = []byte("changed runtime export")
			}

			mixer, err := newMixer(t.Context(), files, records, func() uint64 { return 1 }, "shared", native)
			if test.corrupt {
				if !errors.Is(err, session.ContentInvalid) {
					t.Fatalf("runtime corruption was ignored: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}

			if test.corrupt {
				if mixer != nil || native.opened || native.loads != 0 {
					t.Fatal("invalid runtime export reached native acquisition")
				}
				return
			}
			t.Cleanup(func() {
				if err := mixer.Close(t.Context()); err != nil {
					t.Error(err)
				}
			})
			if native.loads != 1 || len(mixer.assets) != 1 || mixer.assets[runtime.ID] == nil {
				t.Fatalf("non-runtime records disturbed runtime acquisition: %d %+v", native.loads, mixer.assets)
			}
		})
	}
}
