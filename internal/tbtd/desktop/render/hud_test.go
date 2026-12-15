// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestBossCaptionsAndRejectedAction(t *testing.T) {
	ui, _ := interfaceFixture(t)
	ui.levels.Bosses = []content.BossSpec{{ID: "b-rook", Name: ui.levels.Levels[0].Level.Name}}
	data := session.FrameViewData{
		State:  session.StateActive,
		Boss:   session.BossView{ID: "b-rook", Health: 294, MaximumHealth: 420, Phase: 2, Protected: true},
		Player: session.PlayerView{Health: 100, Channel: "regenerate", ChannelProgress: .5, RejectionKey: content.RejectionRegenEvidence, RejectionCode: "regen_evidence_unsaved"},
		Texts:  []session.TextView{{ID: "CAP-WARN-CRUSHER", Direction: "left"}},
	}

	boss, captions, err := ui.hudExtras(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}

	if len(boss) != 2 || !strings.Contains(boss[0], "Lantern Quay") || !strings.Contains(boss[0], "PROTECTED") || len(captions) != 1 {
		t.Fatalf("boss and captions: %v / %v", boss, captions)
	}
	left, _, err := ui.hudText(t.Context(), data)
	if err != nil || !strings.Contains(strings.Join(left, " "), "Save the proof before regenerating.") {
		t.Fatalf("typed RF-12 rejection: %v %v", left, err)
	}
	data.Boss.MaximumHealth = 0
	if _, _, err = ui.hudExtras(t.Context(), data); err == nil {
		t.Fatal("invalid boss maximum accepted")
	}
}
