// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"fmt"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestBossPresentationPublishesAuthoredWarningsRelaysAndThresholds(t *testing.T) {
	for _, test := range []struct {
		level      content.LocationID
		boss       content.EncounterID
		anchor     content.AnchorID
		relay      string
		maximum    int
		thresholds []int
	}{
		{level: content.LevelCountingHouseGate, boss: content.BossRook, anchor: "gate-arena-start", relay: "gate-relay", maximum: 120, thresholds: []int{80, 40}},
		{level: content.LevelClosingSeal, boss: content.BossInterlock, anchor: "seal-arena-start", relay: "seal-relay", maximum: 150, thresholds: []int{100, 50}},
	} {
		t.Run(string(test.boss), func(t *testing.T) {
			service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
				for i := range set.Bosses {
					if set.Bosses[i].ID == test.boss {
						set.Bosses[i].Phases[0].RequiredRelays = []content.ObjectID{content.ObjectID(test.relay)}
					}
				}
				for i := range set.Levels {
					for j := range set.Levels[i].Level.Objects {
						object := &set.Levels[i].Level.Objects[j]
						if string(object.ID) == test.relay {
							object.Position.X, object.Bounds.X = 100, 90
						}
					}
				}
			})
			snapshot := levelProgressBefore(t, service, set, test.level)
			snapshot, err := service.campaign.Checkpoint(t.Context(), snapshot, test.anchor)
			if err != nil {
				t.Fatal(err)
			}
			loadFixture(t, service, store, snapshot)
			seen := make(map[simulation.BossStage]bool)

			for range 400 {
				levelSessionTick(t, service, simulation.PlayerCommand{})
				boss := service.world.Boss(t.Context())
				view := evidenceView(t, service)
				if view.Boss.Telegraph != (boss.Stage == simulation.BossTelegraph) || view.Boss.ID != test.boss || view.Boss.MaximumHealth != test.maximum || !slices.Equal(view.Boss.Thresholds, test.thresholds) {
					t.Fatal("boss warning or authored health contract differs from the encounter")
				}
				if len(view.Boss.Relays) != 1 || view.Boss.Relays[0].ID != test.relay || !view.Boss.Relays[0].Required || view.Boss.Relays[0].Health != 20 {
					t.Fatalf("required relay was not published: %+v", view.Boss.Relays)
				}
				if !slices.ContainsFunc(view.World.Markers, func(marker WorldMarker) bool {
					return marker.Kind == "relay" && marker.ID == test.relay && marker.Key == content.StateProtected && marker.Bounds == (WorldRect{X: 90, Width: 20, Height: 40})
				}) {
					t.Fatal("live required relay lacks its protected marker")
				}
				if boss.Stage == simulation.BossTelegraph || boss.Stage == simulation.BossActive {
					seen[boss.Stage] = true
					if len(boss.Danger) == 0 {
						t.Fatal("fixture did not produce a warning envelope")
					}
					for i, danger := range boss.Danger {
						key := content.StateTelegraph
						if boss.Stage == simulation.BossActive {
							key = content.StateActive
						}
						if !slices.ContainsFunc(view.World.Markers, func(marker WorldMarker) bool {
							return marker.Kind == "danger" && marker.ID == fmt.Sprintf("%s:danger:%d", test.boss, i) && marker.Key == key && marker.Bounds == worldRect(danger)
						}) {
							t.Fatal("session did not publish the simulation's exact danger envelope and stage")
						}
					}
				}
				if boss.Stage == simulation.BossRecovery {
					seen[boss.Stage] = true
					if !view.Boss.Protected || view.Boss.Telegraph {
						t.Fatal("live relay did not protect recovery, or recovery published a warning")
					}
					break
				}
			}

			if !seen[simulation.BossTelegraph] || !seen[simulation.BossActive] || !seen[simulation.BossRecovery] {
				t.Fatal("fixture did not exercise telegraph, attack and recovery publication")
			}

			levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.Melee, Pressed: true}}})
			for range 25 {
				levelSessionTick(t, service, simulation.PlayerCommand{})
			}
			view, err := service.view(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			data := view.Data(t.Context())
			if data.Boss.Protected || data.Boss.Telegraph || data.Boss.Relays[0].Health != 0 || !slices.ContainsFunc(data.World.Markers, func(marker WorldMarker) bool {
				return marker.Kind == "relay" && marker.ID == test.relay && marker.Key == content.StateDefeated
			}) {
				t.Fatal("disabled relay did not publish defeat and expose recovery")
			}
			data.Boss.Thresholds[0], data.Boss.Relays[0].Health = -1, -1
			unchanged := view.Data(t.Context())
			if unchanged.Boss.Thresholds[0] != test.thresholds[0] || unchanged.Boss.Relays[0].Health != 0 || service.world.Boss(t.Context()).Relays[0].Health != 0 {
				t.Fatal("renderer or audio consumer can mutate published boss slices")
			}
		})
	}
}

func TestUncollectedMedicalPickupPublishesSemanticMarker(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		for i := range set.Levels {
			level := &set.Levels[i].Level
			if level.ID == content.LevelCountingHouseGate {
				level.Sections[0].Pickups = []content.PickupPlacement{{
					ID: "gate-medical", Kind: content.PickupMedical, Bounds: content.Rect{X: 450, Width: 24, Height: 32},
				}}
			}
		}
	})
	snapshot := levelProgressBefore(t, service, set, content.LevelCountingHouseGate)

	loadFixture(t, service, store, snapshot)
	view := evidenceView(t, service)

	if !slices.ContainsFunc(view.World.Markers, func(marker WorldMarker) bool {
		return marker.ID == "gate-medical" && marker.Kind == "pickup" && marker.Key == content.StateActive &&
			marker.Label != "" && marker.Bounds == (WorldRect{X: 450, Width: 24, Height: 32})
	}) {
		t.Fatal("uncollected medical supply has no valid world marker at its authored position")
	}
}

func TestPostFightActorPublishesItsAuthoredPresentationIdentity(t *testing.T) {
	service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
		for i := range set.Levels {
			level := &set.Levels[i].Level
			if level.ID != content.LevelCountingHouseGate {
				continue
			}
			level.Objects = append(level.Objects, content.LevelObject{ID: "gate-resting-witness", Section: "gate-exit", Role: content.RoleActor, Position: content.GeometryPoint{X: 220}, Bounds: content.Rect{X: 210, Width: 20, Height: 80}, Presentation: "TXT-FIXTURE-EVIDENCE"})
			level.Sections[1].Placements = append(level.Sections[1].Placements, content.ActorPlacement{Actor: "gate-resting-witness", Position: content.GeometryPoint{X: 220}, State: content.PlacementPlaced})
		}
	})
	snapshot := levelProgressBefore(t, service, set, content.LevelCountingHouseGate)
	snapshot, err := service.campaign.DefeatBoss(t.Context(), snapshot, content.BossRook)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.campaign.Checkpoint(t.Context(), snapshot, "gate-out")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.campaign.Observe(t.Context(), snapshot, campaign.ObservationCandidate{
		ID: content.ObservationCountingHouseGate, Evidence: []content.EvidenceID{content.Evidence09}, Scenes: []string{"o-counting-house-gate-evidence-inspection"},
	})
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, snapshot)

	view := evidenceView(t, service)

	if !slices.ContainsFunc(view.World.Markers, func(marker WorldMarker) bool {
		return marker.Kind == "actor" && marker.ID == "gate-resting-witness" && marker.TextID == "TXT-FIXTURE-EVIDENCE" && marker.Bounds.X == 220
	}) {
		t.Fatal("placed post-fight actor lost its explicit presentation binding")
	}
}

func TestRecoveryControlsAreContextualAndRespectProtectedEvidence(t *testing.T) {
	service, store, set := levelSessionFixture(t, nil)
	snapshot := levelProgressBefore(t, service, set, content.LevelBrassStairs)
	active, err := service.campaign.Accept(t.Context(), snapshot, content.TaskDepositStairs)
	if err != nil {
		t.Fatal(err)
	}
	loadFixture(t, service, store, active)
	levelSettle(t, service)
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb, Pressed: true}}})
	for range 41 {
		levelSessionTick(t, service, simulation.PlayerCommand{})
	}
	levelSessionTick(t, service, simulation.PlayerCommand{Edges: []simulation.PlayerEdge{{Action: settings.RemoveLimb}}})

	view := evidenceView(t, service)

	for _, action := range []MenuAction{RecoverLimbs, RecoveryReset} {
		if !slices.ContainsFunc(view.Menu, func(item MenuItem) bool {
			return item.Action == action && item.Target == "stairs-start" && item.ID != "" && item.Label != ""
		}) {
			t.Fatalf("eligible recovery control missing: %s", action)
		}
	}
	choose(t, service, RecoverLimbs, "stairs-start")
	levelWalk(t, service, 310)
	away := evidenceView(t, service)
	if slices.ContainsFunc(away.Menu, func(item MenuItem) bool { return item.Action == RecoverLimbs || item.Action == RecoveryReset }) {
		t.Fatal("recovery actions offered away from their reached safe anchor")
	}

	protected, protectedStore := depositSessionProof(t)
	choose(t, protected, "resume", "")
	for range 500 {
		_, state := protected.world.Snapshot(t.Context()).Data(t.Context())
		if state.Player.Bounds.X <= 40 {
			break
		}
		levelSessionTick(t, protected, simulation.PlayerCommand{Move: -1})
	}
	levelSettle(t, protected)

	choices := evidenceView(t, protected)

	if slices.ContainsFunc(choices.Menu, func(item MenuItem) bool { return item.Action == RecoverLimbs }) || !slices.ContainsFunc(choices.Menu, func(item MenuItem) bool { return item.Action == RecoveryReset && item.Target == "stairs-start" }) {
		t.Fatal("protected evidence permits retrieval or hides the safe reset control")
	}
	pending := choose(t, protected, RecoveryReset, "stairs-start")
	if pending.Save != SavePending || len(mustLevelView(t, protected).Evidence) != 1 {
		t.Fatal("contextual reset bypassed durable acknowledgment")
	}
	acknowledgeLevelSave(t, protected, protectedStore)
	if len(mustLevelView(t, protected).Evidence) != 0 {
		t.Fatal("saved contextual reset did not release discarded proof")
	}
}

func TestRecoveredInstalledCheckpointPublishesSemanticSavedNotice(t *testing.T) {
	service, store, _ := levelSessionFixture(t, compactFreight)
	loadFixture(t, service, store, campaign.Snapshot{})
	choose(t, service, SaveCheckpoint, "quay-start")
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Operation: request.Operation, Status: StorageFailed, Code: StorageDenied})
	frame(t, service, FrameInput{})
	choose(t, service, "reload_saved", "")
	choose(t, service, "confirm", "")

	view := acknowledgeLevelSave(t, service, store)

	if view.NoticeKey != NoticeEventAlreadySaved || view.NoticeKind != NoticeAlreadySaved || view.NoticeEvent != "quay-start" || view.Progress.Anchor != "quay-start" {
		t.Fatal("resolved installed checkpoint did not publish its typed outcome and event identity")
	}
}

func TestRollbackNoticeHasSemanticKeyIndependentOfWording(t *testing.T) {
	service, store, _ := levelSessionFixture(t, nil)
	loadFixture(t, service, store, campaign.Snapshot{})
	frame(t, service, FrameInput{Edges: []ActionEdge{{Action: settings.Pause, Kind: Pressed}}})
	choose(t, service, "quit_to_title", "")

	view := choose(t, service, "confirm", "")

	if view.State != StateTitle || view.NoticeKey != NoticeLiveWorkReset || view.Notice == "" {
		t.Fatal("rollback did not publish its semantic notice key")
	}
	service.notice = "Different localized wording"
	changed, err := service.view(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if changed.Data(t.Context()).NoticeKey != NoticeLiveWorkReset {
		t.Fatal("notice identity depends on the displayed text")
	}
	cleared := frame(t, service, FrameInput{})
	if cleared.NoticeKey != NoticeNoMessage {
		t.Fatal("a stale outcome key survived the next frame")
	}
}
