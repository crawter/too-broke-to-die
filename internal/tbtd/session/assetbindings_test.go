// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"os"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestLanternQuayPublishedObjectAssetBindings(t *testing.T) {
	bindings := sessionAssetBindings(t)
	for _, test := range []struct {
		name    string
		anchor  content.AnchorID
		receipt bool
		objects map[string]string
	}{
		{name: "dock", anchor: "quay-start", objects: map[string]string{
			"quay-worker": "char-quay-worker", "quay-steady-crate": "item-crate-sealed", "quay-freight-strap": "",
		}},
		{name: "freight", anchor: "quay-work", objects: map[string]string{
			"quay-guard": "char-bailiff-core", "quay-clerk": "char-hall-clerk", "quay-crate": "item-crate-sealed",
			"quay-pad": "", "quay-terminal": "item-terminal-seal", "quay-toll": "item-gate-toll",
		}},
		{name: "exit", anchor: "quay-out", receipt: true, objects: map[string]string{"quay-rook": "char-rook-core"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			filesystem := os.DirFS("../../..")
			set, err := content.LoadLevels(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			text, err := content.LoadEnglish(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := content.NewLevelCampaign(t.Context(), set)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := campaign.New(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			service, err := NewWithLevels(t.Context(), owner, manifest, &recordingStore{}, text)
			if err != nil {
				t.Fatal(err)
			}
			var snapshot campaign.Snapshot
			if test.receipt {
				snapshot = levelCertifyFixture(t, service, snapshot, set.Levels[0].Tasks[0])
			}
			snapshot, err = owner.Checkpoint(t.Context(), snapshot, test.anchor)
			if err != nil {
				t.Fatal(err)
			}
			service.committed = snapshot
			service.world, err = service.newWorld(t.Context(), snapshot)
			if err != nil {
				t.Fatal(err)
			}
			view := FrameViewData{State: StateActive}

			err = service.levelWorldView(t.Context(), &view)
			if err != nil {
				t.Fatal(err)
			}

			seen := make(map[string]bool)
			for _, marker := range view.World.Markers {
				if marker.Kind != "object" {
					continue
				}
				id, proxy, ok := bindings.ResolveAsset("level-lantern-quay", marker.TextID)
				if marker.ID == "quay-freight-strap:object" {
					if ok || proxy || id != "" || marker.Bounds.Height != 2 || marker.Bounds.Width <= marker.Bounds.Height {
						t.Errorf("tutorial strap must remain an unbound drawn line: %+v (%q, %v, %v)", marker, id, proxy, ok)
					}
				} else if marker.ID == "quay-pad:object" {
					if ok || proxy || id != "" {
						t.Errorf("delivery zone must remain drawn geometry: %s", id)
					}
				} else if !ok || proxy {
					t.Errorf("published object key %s has no delivered picture: (%q, %v, %v)", marker.TextID, id, proxy, ok)
				}
				for object, expected := range test.objects {
					if marker.ID == object+":object" {
						seen[object] = true
						if id != expected {
							t.Errorf("%s resolved to %s, want %s", marker.TextID, id, expected)
						}
					}
				}
			}
			if len(seen) != len(test.objects) {
				t.Fatalf("session published %d of %d expected objects", len(seen), len(test.objects))
			}
		})
	}
}

func TestPassagePublishedFollowingAssetBinding(t *testing.T) {
	bindings := sessionAssetBindings(t)
	for _, test := range []struct {
		level           content.LocationID
		task            content.DeedID
		plate           string
		actor           string
		group           string
		boss            bool
		inspection      content.ObservationID
		inspectionUnits int
	}{
		{level: content.LevelPierNine, task: content.TaskPassagePier, plate: "pier-plate", actor: "pier-adult", group: "level-pier-nine"},
		{level: content.LevelCountingHouseGate, task: content.TaskPassageGate, plate: "gate-plate", actor: "gate-adult", group: "level-counting-house-gate", boss: true, inspection: content.ObservationCountingHouseGate, inspectionUnits: 1},
	} {
		t.Run(string(test.level), func(t *testing.T) {
			service, store, set := levelSessionFixture(t, weightPassagePlates)
			snapshot := levelProgressBefore(t, service, set, test.level)
			if test.boss {
				var err error
				snapshot, err = service.campaign.DefeatBoss(t.Context(), snapshot, content.BossRook)
				if err != nil {
					t.Fatal(err)
				}
			}
			active, err := service.campaign.Accept(t.Context(), snapshot, test.task)
			if err != nil {
				t.Fatal(err)
			}
			if got := choose(t, service, "continue", ""); got.State != StateRestoring {
				t.Fatalf("continue: %+v", got)
			}
			request := store.last()
			store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: active})
			if got := frame(t, service, FrameInput{}); got.State != StatePause || got.Progress.Revision != 7 || got.Player.Health != 100 || got.Player.Feces != 5 {
				t.Fatalf("restoration: %+v", got)
			}
			restored := choose(t, service, "resume", "")
			for range test.inspectionUnits {
				if restored.State != StateScene || restored.Scene.Observation != test.inspection {
					t.Fatalf("Passage entry inspection: %+v", restored)
				}
				restored = choose(t, service, "scene_advance", "")
			}
			if restored.State != StateActive {
				t.Fatalf("Passage did not resume after inspection: %+v", restored)
			}
			levelSessionTick(t, service, simulation.PlayerCommand{})
			if err = service.world.LatchPlate(t.Context(), test.plate); err != nil {
				t.Fatal(err)
			}
			levelWalk(t, service, 186)
			levelTerminalHold(t, service)

			view := evidenceView(t, service)

			found := false
			for _, marker := range view.World.Markers {
				if marker.Kind != "actor" || marker.ID != test.actor {
					continue
				}
				found = true
				if marker.Key != content.StateFollowing {
					t.Fatalf("Passage did not publish its following actor: %+v", marker)
				}
				id, proxy, ok := bindings.ResolveAsset(test.group, content.PresentationID(marker.Key))
				if !ok || proxy || id != "char-ansel-core" {
					t.Errorf("following actor resolved to (%q, %v, %v), want Ansel", id, proxy, ok)
				}
			}
			if !found {
				t.Fatal("session did not publish the Passage actor")
			}
			if id, _, ok := bindings.ResolveAsset(test.group, "ART-OBJECT-SERVICE-GATE-OPEN"); !ok || id != "item-gate-service-pier" {
				t.Fatalf("actor binding displaced the separate grille: %s", id)
			}
		})
	}
	if id, proxy, ok := bindings.ResolveAsset("level-tally-loft", content.PresentationID(content.StateFollowing)); id != "" || proxy || ok {
		t.Fatal("following asset binding escaped the two Passage levels")
	}
}

func sessionAssetBindings(t *testing.T) *content.AssetBindings {
	t.Helper()
	manifest, err := content.GenerateManifest(t.Context(), os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	bindings, err := content.NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	return bindings
}

// weightPassagePlates supplies an ordinary bound block so these presentation
// tests can start following without exercising limb throws or flood timing.
func weightPassagePlates(set *content.LevelSet) {
	for i := range set.Levels {
		document := &set.Levels[i]
		for j := range document.Tasks {
			task := &document.Tasks[j]
			if task.Family != content.FamilyPassage {
				continue
			}
			for _, binding := range task.Bindings {
				if binding.Role != content.RolePlate {
					continue
				}
				for _, plate := range document.Level.Objects {
					if plate.ID != binding.Object {
						continue
					}
					id := content.ObjectID(string(task.ID) + "-weight")
					document.Level.Objects = append(document.Level.Objects, content.LevelObject{
						ID: id, Section: task.Section, Role: content.RoleCrate, Presentation: plate.Presentation,
						Position: content.GeometryPoint{X: plate.Position.X}, Bounds: content.Rect{X: plate.Position.X - 10, Width: 20, Height: 20},
					})
					task.Bindings = append(task.Bindings, content.RoleBinding{Role: content.RoleCrate, Object: id})
				}
			}
		}
	}
}
