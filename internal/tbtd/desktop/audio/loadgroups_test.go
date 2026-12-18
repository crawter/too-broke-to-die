// Copyright (C) 2026 crawter
// All rights reserved.

package audio

import (
	"errors"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestLevelAudioGroupReplacement(t *testing.T) {
	files, inventory, native := fixture(t)
	records := append([]content.ManifestRecord(nil), inventory[:3]...)
	records[1].LoadGroup = "level-lantern-quay"
	records[2].LoadGroup = "level-vault"
	mixer, err := newMixer(t.Context(), files, records, func() uint64 { return 1 }, "shared", native)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mixer.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})

	err = mixer.LoadGroup(t.Context(), "level-lantern-quay")
	if err != nil {
		t.Fatal(err)
	}

	if mixer.assets[records[0].ID] == nil || mixer.assets[records[1].ID] == nil || mixer.assets[records[2].ID] != nil {
		t.Fatal("level selection did not load shared plus only the current level")
	}
	if err = mixer.LoadGroup(t.Context(), "level-vault"); err != nil {
		t.Fatal(err)
	}
	if mixer.assets[records[0].ID] == nil || mixer.assets[records[1].ID] != nil || mixer.assets[records[2].ID] == nil {
		t.Fatal("level replacement retained the previous level or lost shared audio")
	}
	for _, invalid := range []string{"", "level-", "level-../vault", "level-Vault", "level-vault--exit"} {
		if err = mixer.LoadGroup(t.Context(), invalid); !errors.Is(err, session.ContentInvalid) {
			t.Fatalf("accepted group %q: %v", invalid, err)
		}
		if mixer.group != "level-vault" || mixer.assets[records[2].ID] == nil {
			t.Fatal("invalid group disturbed the loaded set")
		}
	}
}
