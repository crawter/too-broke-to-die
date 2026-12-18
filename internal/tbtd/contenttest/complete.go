// Copyright (C) 2026 crawter
// All rights reserved.

package contenttest

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
)

// Complete builds a fresh synthetic ten-level inventory from the embedded
// family examples. It is validation/test support, not an authored campaign.
func Complete(ctx context.Context) (_ *content.LevelSet, err error) {
	defer mon.Task()(&ctx)(&err)

	set, err := content.LoadLevels(ctx, FS())
	if err != nil {
		return nil, err
	}
	templates := make(map[content.LocationID]content.LevelDocument)
	for _, document := range set.Levels {
		templates[document.Level.ID] = document
	}
	additions := []struct {
		source      content.LocationID
		id          content.LocationID
		order       int
		oldPrefix   string
		newPrefix   string
		task        content.DeedID
		checkpoint  content.CheckpointID
		next        content.LocationID
		nextAnchor  content.AnchorID
		observation content.ObservationID
		evidence    []content.EvidenceID
	}{
		{source: content.LevelPierNine, id: content.LevelCountingHouseGate, order: 5, oldPrefix: "pier-", newPrefix: "gate-", task: content.TaskPassageGate, checkpoint: content.CheckpointCountingHouseGate, next: content.LevelSutureAnnex, nextAnchor: "annex-start", observation: content.ObservationCountingHouseGate, evidence: []content.EvidenceID{content.Evidence09}},
		{source: content.LevelLanternQuay, id: content.LevelSutureAnnex, order: 6, oldPrefix: "quay-", newPrefix: "annex-", checkpoint: content.CheckpointSutureAnnex, next: content.LevelDrownedPumps, nextAnchor: "pumps-start", observation: content.ObservationSutureAnnex, evidence: []content.EvidenceID{content.Evidence10, content.Evidence11}},
		{source: content.LevelLanternQuay, id: content.LevelDrownedPumps, order: 7, oldPrefix: "quay-", newPrefix: "pumps-", task: content.TaskFreightPumps, checkpoint: content.CheckpointDrownedPumps, next: content.LevelCountingHouseHall, nextAnchor: "hall-start", observation: content.ObservationDrownedPumps, evidence: []content.EvidenceID{content.Evidence12, content.Evidence13}},
		{source: content.LevelLanternQuay, id: content.LevelCountingHouseHall, order: 8, oldPrefix: "quay-", newPrefix: "hall-", checkpoint: content.CheckpointCountingHouseHall, next: content.LevelVault, nextAnchor: "vault-start", observation: content.ObservationCountingHouseHall, evidence: []content.EvidenceID{content.Evidence14}},
		{source: content.LevelTallyLoft, id: content.LevelVault, order: 9, oldPrefix: "loft-", newPrefix: "vault-", task: content.TaskWitnessVault, checkpoint: content.CheckpointVault, next: content.LevelClosingSeal, nextAnchor: "seal-start", observation: content.ObservationVaultDocuments, evidence: []content.EvidenceID{content.Evidence15, content.Evidence16}},
	}
	for _, addition := range additions {
		document, cloneErr := cloneFixtureLevel(ctx, templates[addition.source], addition.oldPrefix, addition.newPrefix)
		if cloneErr != nil {
			return nil, cloneErr
		}
		level := &document.Level
		level.ID, level.Order = addition.id, addition.order
		level.LoadGroup = content.LoadGroupID("level-" + string(addition.id))
		level.Prerequisites = []content.Prerequisite{}
		level.Exit.NextLevel, level.Exit.NextAnchor, level.Exit.Checkpoint = addition.next, addition.nextAnchor, addition.checkpoint
		level.Exit.Prerequisites = []content.Prerequisite{}
		for i := range level.Sections {
			level.Sections[i].Gates = []content.RouteGate{}
		}
		if addition.task == "" {
			document.Tasks = []content.TaskSpec{}
			level.TaskIDs = []content.DeedID{}
		} else {
			document.Tasks[0].ID, document.Tasks[0].ReceiptKey = addition.task, addition.task
			document.Tasks[0].Prerequisites = []content.Prerequisite{}
			level.TaskIDs = []content.DeedID{addition.task}
			level.Exit.Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteReceipt, ID: content.PrerequisiteID(addition.task)}}
		}
		setFixtureObservation(ctx, &document, addition.observation, addition.evidence)
		if addition.id == content.LevelCountingHouseGate {
			addFixtureArena(ctx, &document)
			document.Tasks[0].Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteBoss, ID: "b-rook"}}
		}
		if addition.id == content.LevelVault {
			addFixtureDeclaration(ctx, &document)
		}
		set.Levels = append(set.Levels, document)
	}
	sort.Slice(set.Levels, func(i, j int) bool { return set.Levels[i].Level.Order < set.Levels[j].Level.Order })

	return set, nil
}

func cloneFixtureLevel(ctx context.Context, source content.LevelDocument, oldPrefix, newPrefix string) (_ content.LevelDocument, err error) {
	defer mon.Task()(&ctx)(&err)

	data, err := json.Marshal(source)
	if err != nil {
		return content.LevelDocument{}, err
	}
	var document content.LevelDocument
	if err = json.Unmarshal([]byte(strings.ReplaceAll(string(data), oldPrefix, newPrefix)), &document); err != nil {
		return content.LevelDocument{}, err
	}
	return document, nil
}

func setFixtureObservation(ctx context.Context, document *content.LevelDocument, id content.ObservationID, evidence []content.EvidenceID) {
	defer mon.Task()(&ctx)(nil)

	section := document.Level.Exit.Section
	sceneID := string(id) + "-inspection"
	units := make([]content.LevelSceneUnit, 0, len(evidence))
	for _, clue := range evidence {
		units = append(units, content.LevelSceneUnit{ID: string(clue) + "-card", Kind: content.UnitEvidence, Text: "TXT-FIXTURE-EVIDENCE", Evidence: clue})
	}
	document.Scenes = []content.LevelScene{{ID: sceneID, Trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: section}, Observation: id, Units: units}}
	document.Observations = []content.ObservationSpec{{ID: id, Key: id, Section: section, Title: "TXT-FIXTURE-TITLE", Evidence: evidence, Scenes: []string{sceneID}, Prerequisites: []content.Prerequisite{}}}
	document.Level.Exit.Observations = []content.ObservationID{id}
}

func addFixtureArena(ctx context.Context, document *content.LevelDocument) {
	defer mon.Task()(&ctx)(nil)

	level := &document.Level
	arena := level.Sections[1]
	arena.ID = "gate-arena"
	arena.Gates = []content.RouteGate{}
	level.Sections = append(level.Sections, arena)

	// The escort waits beyond the arena and starts only after saved victory.
	level.Sections[1].Placements = level.Sections[0].Placements
	level.Sections[0].Placements = []content.ActorPlacement{}
	for i := range level.Objects {
		level.Objects[i].Section = level.Sections[1].ID
	}
	document.Tasks[0].Section = level.Sections[1].ID
	document.Tasks[0].Anchor = "gate-out"
	level.Links[0].To, level.Links[0].Anchor = arena.ID, "gate-arena-start"
	level.Links = append(level.Links, content.SectionLink{
		From: arena.ID, To: level.Sections[1].ID, Region: level.Exit.Region, Anchor: "gate-out",
		Prerequisites: []content.Prerequisite{{Kind: content.PrerequisiteBoss, ID: content.PrerequisiteID(content.BossRook)}},
	})
	level.SafeAnchors = append(level.SafeAnchors, content.Anchor{ID: "gate-arena-start", Encounter: arena.ID, X: 40, Y: 0})
	level.Boss = content.BossRook
	level.Objects = append(level.Objects,
		content.LevelObject{ID: "gate-boss", Section: arena.ID, Role: content.RoleActor, Position: content.GeometryPoint{X: 800}, Bounds: content.Rect{X: 780, Width: 40, Height: 80}, Presentation: "TXT-FIXTURE-OBJECT"},
		content.LevelObject{ID: "gate-relay", Section: arena.ID, Role: content.RolePaddle, Position: content.GeometryPoint{X: 500}, Bounds: content.Rect{X: 490, Width: 20, Height: 40}, Presentation: "TXT-FIXTURE-OBJECT"},
	)
}

func addFixtureDeclaration(ctx context.Context, document *content.LevelDocument) {
	defer mon.Task()(&ctx)(nil)

	id := content.ObservationVaultDeclaration
	sceneID := "vault-declaration"
	section := document.Level.Exit.Section
	document.Scenes = append(document.Scenes, content.LevelScene{ID: sceneID, Trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: section}, Observation: id, Units: []content.LevelSceneUnit{{ID: "declaration-card", Kind: content.UnitEvidence, Text: "TXT-FIXTURE-EVIDENCE", Evidence: content.Evidence17}}})
	document.Observations = append(document.Observations, content.ObservationSpec{ID: id, Key: id, Section: section, Title: "TXT-FIXTURE-TITLE", Evidence: []content.EvidenceID{content.Evidence17}, Scenes: []string{sceneID}, Prerequisites: []content.Prerequisite{}})
	document.Level.Exit.Observations = append(document.Level.Exit.Observations, id)
}
