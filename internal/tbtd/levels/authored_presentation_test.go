// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"os"
	"slices"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
)

func TestAuthoredActorAndBoundaryBindings(t *testing.T) {
	ctx := t.Context()
	filesystem := os.DirFS("../../..")
	manifest, err := content.GenerateManifest(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}

	bindings, err := content.NewAssetBindings(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}

	passages := 0
	for _, document := range set.Levels {
		for _, task := range document.Tasks {
			if task.Following == nil {
				continue
			}
			passages++
			actorIndex := slices.IndexFunc(document.Level.Objects, func(object content.LevelObject) bool { return object.ID == task.Following.Actor })
			checkRoute(t, actorIndex >= 0, "Passage actor is missing")
			actor := document.Level.Objects[actorIndex]
			id, proxy, ok := bindings.ResolveAsset(string(document.Level.LoadGroup), actor.Presentation)
			checkRoute(t, ok && !proxy && id == "char-ansel-core", "Ansel's identity does not resolve independently of his refuge state")
			id, proxy, ok = bindings.ResolveAsset(string(document.Level.LoadGroup), "ART-OBJECT-SERVICE-GATE-OPEN")
			checkRoute(t, ok && !proxy && id == "item-gate-service-pier", "Ansel's identity displaced the separate service grille")
			id, proxy, ok = bindings.ResolveAsset(string(document.Level.LoadGroup), content.PresentationID(content.StateRefuge))
			checkRoute(t, !ok && !proxy && id == "", "dotted refuge boundary must not select an actor or grille image")
		}
	}
	checkRoute(t, passages == 2, "actor binding checks did not cover both authored Passage routes")
	id, proxy, ok := bindings.ResolveAsset("level-lantern-quay", "TXT-LANTERN-QUAY-STRAP")
	checkRoute(t, !ok && !proxy && id == "", "tutorial strap still selects an image instead of a drawn line")
	id, proxy, ok = bindings.ResolveAsset("level-lantern-quay", "TXT-LANTERN-QUAY-STEADY-CRATE")
	checkRoute(t, ok && !proxy && id == "item-crate-sealed", "unbinding the strap removed the tutorial crate")
}

func TestEndingReplayCatalogueLabel(t *testing.T) {
	text, err := content.LoadEnglish(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}

	entry, exists := text.Entry("TXT-MENU-REPLAY")

	checkRoute(t, exists && entry.Text == "Replay ending", "ending replay is mislabeled as observation rereading")
}

func TestCountingHouseGateAftermathBindings(t *testing.T) {
	ctx := t.Context()
	manifest, err := content.GenerateManifest(ctx, os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}

	bindings, err := content.NewAssetBindings(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}

	parts := bindings.ResolveAssetParts("level-counting-house-gate", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED")

	checkRoute(t, slices.Equal(parts, []content.PresentationID{"ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING"}), "winded presentation does not explicitly associate both the rig and resting hook")
	checkRoute(t, len(bindings.ResolveAssetParts("level-counting-house-hall", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED")) == 0, "winded composition escaped its authored level")
	id, proxy, ok := bindings.ResolveAsset("level-counting-house-gate", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED")
	checkRoute(t, ok && !proxy && id == "char-rook-core", "post-fight actor has no explicit winded-rig binding")
	poseID, _, poseOK := bindings.ResolveAsset("level-counting-house-gate", "ART-OBJECT-ROOK-WINDED")
	checkRoute(t, poseOK && poseID == id, "post-fight presentation and winded rig resolve to different assets")
	index := slices.IndexFunc(manifest.Records, func(record content.ManifestRecord) bool { return record.ID == id })
	checkRoute(t, index >= 0 && manifest.Records[index].Visual != nil && strings.Contains(manifest.Records[index].Visual.Direction, "writ in her hand"), "winded rig omits the retained writ")
	id, proxy, ok = bindings.ResolveAsset("level-counting-house-gate", "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING")
	checkRoute(t, ok && !proxy && id == "prop-rook-hook", "post-fight hook has no separate resting-prop binding")
	hookID, _, hookOK := bindings.ResolveAsset("level-counting-house-gate", "ART-OBJECT-ROOK-HOOK-RESTING")
	checkRoute(t, hookOK && hookID == id, "post-fight hook presentation does not select the resting prop")
	_, _, ok = bindings.ResolveAsset("level-counting-house-hall", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED")
	checkRoute(t, !ok, "winded actor presentation escaped its authored level")
	_, _, ok = bindings.ResolveAsset("level-counting-house-hall", "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING")
	checkRoute(t, !ok, "resting hook presentation escaped its authored level")
}
