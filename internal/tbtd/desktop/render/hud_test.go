// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"slices"
	"strings"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestScheduledHUDPicturesFollowLiveInventory(t *testing.T) {
	ui := englishInterface(t)
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	files := openLayoutRoot(t, "../../../..").FS()
	delivered := newLayoutResources(t, files, checkoutPictures(t), nil)

	t.Run("synthetic proportions", func(t *testing.T) {
		checkHUDPictures(t, ui, bindings, resources)
	})
	t.Run("delivered pictures", func(t *testing.T) {
		checkHUDPictures(t, ui, delivered, delivered.scheduledResources)
	})
}

func checkHUDPictures(t *testing.T, ui *Interface, bindings AssetResolver, resources *scheduledResources) {
	t.Helper()
	renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	player := session.PlayerView{
		Health: 70, Feces: 3, Limbs: [4]bool{true, false, true, true}, RegrownLimbs: [4]bool{true},
		SelectedSocket: "LIM-RA", SelectedPayload: "feces", Facing: -1,
	}
	view := frameView(t, session.FrameViewData{State: session.StateActive, Player: player})
	var shoulder rl.Vector2
	var rigOrder []uint32
	core, arm, leg := resources.pictures["char-sol-core"].ID, resources.pictures["char-sol-arm-tarnished"].ID, resources.pictures["char-sol-leg-tarnished"].ID
	draw := renderer.graphics.texture
	renderer.graphics.texture = func(texture rl.Texture2D, src, dest rl.Rectangle, origin rl.Vector2, angle float32, tint rl.Color) {
		switch texture.ID {
		case core, arm, leg:
			rigOrder = append(rigOrder, texture.ID)
			if src.Width >= 0 {
				t.Error("HUD picture ignored Sol's facing")
			}
		}
		if texture.ID == arm {
			shoulder = rl.Vector2{X: dest.X, Y: dest.Y}
			if tint.G != 243 {
				t.Error("HUD arm lost its regrown tint")
			}
		}
		draw(texture, src, dest, origin, angle, tint)
	}

	err := renderer.drawInterface(t.Context(), view, Camera{}.Viewport(1280, 720))
	if err != nil {
		t.Fatal(err)
	}

	for id, want := range map[string]int{"char-sol-core": 1, "char-sol-arm-tarnished": 1, "char-sol-leg-tarnished": 2, "item-tally-projectile": 3} {
		pictures := draws[resources.pictures[id].ID]
		if len(pictures) != want {
			t.Errorf("%s: got %d draws, want %d", id, len(pictures), want)
		}
		right := float32(220)
		if id != "item-tally-projectile" {
			right = 84 // The figure must stop before the first tally pip.
		}
		for _, rect := range pictures {
			if (rect.X < 28 && !nearPicturePixel(rect.X, 28)) || (rect.X+rect.Width > right && !nearPicturePixel(rect.X+rect.Width, right)) || rect.Y < 84 || rect.Y+rect.Height > 154 {
				t.Errorf("%s escaped the HUD picture band: %+v", id, rect)
			}
		}
	}
	if !slices.Equal(rigOrder, []uint32{leg, arm, core, leg}) {
		t.Errorf("HUD did not leave the near arm collar exposed: %v", rigOrder)
	}
	if torsos := draws[core]; len(torsos) == 1 {
		torso := torsos[0]
		if !nearPicturePixel(shoulder.X, torso.X+(1-66.0/541)*torso.Width) || !nearPicturePixel(shoulder.Y, torso.Y+.40*torso.Height) {
			t.Errorf("HUD arm misses the far shoulder at the live facing: shoulder %v, torso %+v", shoulder, torso)
		}
	}
	if surface.colorAt(35, 68) != lamp || surface.colorAt(194, 68) != ink {
		t.Fatal("the segmented meter did not distinguish filled from empty health")
	}
	for _, text := range []string{"Health: 70/100", "[X] Right arm", "Tally weights: 3/5", "Saved tickets: 0/7"} {
		if !slices.Contains(surface.texts, text) {
			t.Errorf("live HUD lost %q: %v", text, surface.texts)
		}
	}
}

func TestWorldMarkerLabelsKeepHUDGraphicsVisible(t *testing.T) {
	ui := englishInterface(t)
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	data := session.FrameViewData{
		State:  session.StateActive,
		Boss:   session.BossView{ID: content.BossRook, Health: 100, MaximumHealth: 120},
		Player: session.PlayerView{Health: 70, Limbs: [4]bool{true, true, true, true}},
	}
	screen := Screen{state: session.StateActive, bossStatus: data.Boss}
	labels := []markerLabel{
		{text: "Danger", box: rl.Rectangle{X: 27, Y: 60, Width: 90, Height: 20}},
		{text: "Hold", box: rl.Rectangle{X: 27, Y: 88, Width: 90, Height: 24}},
		{text: "Protected", box: rl.Rectangle{X: 361, Y: 26, Width: 114, Height: 20}},
	}
	for i := range labels {
		labels[i].at = rl.Vector2{X: labels[i].box.X + 2, Y: labels[i].box.Y}
		labels[i].size, labels[i].spacing, labels[i].color = 20, 1, paper
	}
	var labelBoxes []rl.Rectangle
	rectangle := renderer.graphics.rectangle
	renderer.graphics.rectangle = func(box rl.Rectangle, color rl.Color) {
		if color == rl.Black {
			labelBoxes = append(labelBoxes, box)
		}
		rectangle(box, color)
	}

	if err := renderer.drawScreenWithLabels(t.Context(), Camera{}.Viewport(1280, 720), screen, data, labels); err != nil {
		t.Fatal(err)
	}

	for _, label := range labels {
		if !slices.Contains(surface.texts, label.text) {
			t.Errorf("missing world marker label %q", label.text)
		}
	}
	if len(labelBoxes) != len(labels) {
		t.Fatalf("drew %d label backings, want %d", len(labelBoxes), len(labels))
	}
	if surface.colorAt(35, 68) != lamp || surface.colorAt(372, 33) != lamp {
		t.Error("a marker label obscured health or boss meter segments")
	}
	for _, id := range []string{"char-sol-core", "char-sol-arm-tarnished", "char-sol-leg-tarnished"} {
		parts := draws[resources.pictures[id].ID]
		if len(parts) == 0 {
			t.Errorf("HUD rig lost %s", id)
		}
		for _, part := range parts {
			for _, box := range labelBoxes {
				if overlap := layoutIntersection(part, box); overlap.Width > 0 && overlap.Height > 0 {
					t.Errorf("marker label at %+v overlaps HUD rig part %s at %+v", box, id, part)
				}
			}
		}
	}
}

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
