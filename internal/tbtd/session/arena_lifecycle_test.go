// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

func TestArenaSectionTravelRetainsActiveEncounter(t *testing.T) {
	for _, test := range []struct {
		level  content.LocationID
		boss   content.EncounterID
		entry  content.EncounterID
		arena  content.EncounterID
		anchor content.AnchorID
	}{
		{level: content.LevelCountingHouseGate, boss: content.BossRook, entry: "gate-work", arena: "gate-arena", anchor: "gate-start"},
		{level: content.LevelClosingSeal, boss: content.BossInterlock, entry: "seal-work", arena: "seal-arena", anchor: "seal-start"},
	} {
		t.Run(string(test.boss), func(t *testing.T) {
			service, store, set := levelSessionFixture(t, func(set *content.LevelSet) {
				for i := range set.Levels {
					level := &set.Levels[i].Level
					if level.ID != test.level {
						continue
					}
					for j := range level.Links {
						if level.Links[j].From == test.entry && level.Links[j].To == test.arena {
							level.Links[j].Region = content.Rect{X: 0, Width: 150, Height: 120}
						}
					}
					level.Links = append(level.Links, content.SectionLink{From: test.arena, To: test.entry, Anchor: test.anchor, Region: content.Rect{X: 0, Width: 150, Height: 120}})
				}
			})
			snapshot := levelProgressBefore(t, service, set, test.level)
			loadFixture(t, service, store, snapshot)
			world := service.world
			entryGeneration := evidenceView(t, service).World.Generation

			entered := choose(t, service, EnterLevelSection, string(test.arena))

			if service.world != world || service.bossArena == nil || service.bossArena.View(t.Context()).Boss.Encounter != test.boss || entered.World.Generation <= entryGeneration {
				t.Fatal("retained world did not bind the destination boss executor")
			}

			for range 300 {
				if world.Boss(t.Context()).Stage == simulation.BossActive {
					break
				}
				levelSessionTick(t, service, simulation.PlayerCommand{})
			}

			before := world.Boss(t.Context())
			if before.Stage != simulation.BossActive {
				t.Fatal("encounter did not start its authored attack")
			}
			progress, requests := service.committed.Data(t.Context()), len(store.requests)

			retreated := choose(t, service, EnterLevelSection, string(test.entry))
			returned := choose(t, service, EnterLevelSection, string(test.arena))

			if service.world != world || retreated.World.Generation <= entered.World.Generation || returned.World.Generation <= retreated.World.Generation {
				t.Fatal("section changes failed to invalidate the retained-world presentation")
			}
			if !reflect.DeepEqual(before, world.Boss(t.Context())) || !reflect.DeepEqual(progress, service.committed.Data(t.Context())) || len(store.requests) != requests {
				t.Fatal("retreat or return reset combat or wrote campaign progress")
			}

			levelSessionTick(t, service, simulation.PlayerCommand{})

			if after := world.Boss(t.Context()); after.Stage != simulation.BossActive || after.Elapsed != before.Elapsed+1 || after.Health != before.Health || !reflect.DeepEqual(after.Relays, before.Relays) {
				t.Fatal("rebound executor did not resume the active encounter")
			}
		})
	}
}
