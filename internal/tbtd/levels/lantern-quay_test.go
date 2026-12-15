// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"errors"
	"os"
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ content.TextResolver = omittedQuayText{}

func TestLanternQuayRoute(t *testing.T) {
	const (
		interactionReach = 48
		playerWidth      = 28
	)
	ctx := t.Context()
	filesystem := os.DirFS("../../..")
	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(set.Levels, func(document content.LevelDocument) bool { return document.Level.ID == content.LevelLanternQuay })
	checkRoute(t, index >= 0, "Lantern Quay is missing")
	objects := set.Levels[index].Level.Objects
	clerkIndex := slices.IndexFunc(objects, func(object content.LevelObject) bool { return object.ID == "quay-clerk" })
	terminalIndex := slices.IndexFunc(objects, func(object content.LevelObject) bool { return object.ID == "quay-terminal" })
	checkRoute(t, clerkIndex >= 0 && terminalIndex >= 0, "Freight clerk or terminal is missing")

	RunLanternQuay(ctx, t, filesystem)

	// Disjoint target ranges keep the NPC priority from masking a terminal hold,
	// including when a returning body coasts before settling.
	clerk, terminal := objects[clerkIndex], objects[terminalIndex]
	gap := terminal.Bounds.X - clerk.Bounds.X - clerk.Bounds.Width
	checkRoute(t, gap > 2*interactionReach+playerWidth, "clerk and terminal can both be in reach of the grounded player")
}

func TestLanternQuayAuthoredData(t *testing.T) {
	ctx := t.Context()
	filesystem := os.DirFS("../../..")
	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(set.Levels, func(document content.LevelDocument) bool { return document.Level.ID == content.LevelLanternQuay })
	if index < 0 {
		t.Fatal("Lantern Quay is not directory-discovered")
	}
	quay := set.Levels[index]
	set.Levels, set.Bosses = []content.LevelDocument{quay}, nil

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		t.Fatal(err)
	}

	if len(quay.Level.Sections) != 3 || quay.Level.LoadGroup != "level-lantern-quay" || len(quay.Tasks) != 1 || quay.Tasks[0].Family != content.FamilyFreight || quay.Tasks[0].ReceiptKey != content.TaskFreightQuay {
		t.Fatal("Lantern Quay is not the three-section Freight route")
	}
	if len(quay.Level.Sections[0].Enemies) != 0 || len(quay.Level.Sections[2].Enemies) != 0 || len(quay.Level.Sections[1].Enemies) != 1 {
		t.Fatal("ordinary combat is not isolated from the safe opening and inspection")
	}
	freight := quay.Level.Sections[1]
	clerkIndex := slices.IndexFunc(quay.Level.Objects, func(object content.LevelObject) bool { return object.ID == "quay-clerk" })
	checkRoute(t, clerkIndex >= 0, "Freight clerk object is missing")
	clerk := quay.Level.Objects[clerkIndex]
	placementIndex := slices.IndexFunc(freight.Placements, func(placement content.ActorPlacement) bool { return placement.Actor == clerk.ID })
	checkRoute(t, placementIndex >= 0, "Freight clerk placement is missing")
	placement := freight.Placements[placementIndex]
	checkRoute(t, clerk.Section == freight.ID && clerk.Position == placement.Position && clerk.Bounds.Y == clerk.Position.Y, "Freight clerk geometry and placement disagree")
	checkRoute(t, clerk.Bounds.Y == freight.Geometry.Floor.Y+freight.Geometry.Floor.Height && clerk.Bounds.X >= freight.Geometry.Floor.X && clerk.Bounds.X+clerk.Bounds.Width <= freight.Geometry.Floor.X+freight.Geometry.Floor.Width, "Freight clerk does not stand on the visible deck")
	if err = set.Validate(content.Complete, text); err == nil {
		t.Fatal("one authored level was accepted as a complete campaign")
	}
}

func TestLanternQuayMissingTextRefusesValidation(t *testing.T) {
	ctx := t.Context()
	filesystem := os.DirFS("../../..")
	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	resolver := omittedQuayText{source: text, omitted: "TXT-LANTERN-QUAY-K01"}

	err = set.Validate(content.Incremental, resolver)

	if !errors.Is(err, content.ErrMissingReference) {
		t.Fatalf("missing evidence text did not fail validation: %v", err)
	}
}

func TestLanternQuayUnknownReferenceRefusesValidation(t *testing.T) {
	ctx := t.Context()
	filesystem := os.DirFS("../../..")
	set, err := content.LoadLevels(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(ctx, filesystem)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(set.Levels, func(document content.LevelDocument) bool { return document.Level.ID == content.LevelLanternQuay })
	if index < 0 {
		t.Fatal("Lantern Quay missing")
	}
	set.Levels[index].Level.Exit.Prerequisites = append(set.Levels[index].Level.Exit.Prerequisites, content.Prerequisite{Kind: content.PrerequisiteReceipt, ID: "t-unregistered-freight"})

	err = set.Validate(content.Incremental, text)

	if !errors.Is(err, content.ErrMissingReference) {
		t.Fatalf("unknown receipt did not fail validation: %v", err)
	}
}

func TestLanternQuaySafeRegeneration(t *testing.T) {
	ctx := t.Context()
	route := NewHarness(ctx, t, os.DirFS("../../.."), NewMemoryStore(ctx))
	route.Start(ctx)
	route.ReadScenes(ctx)
	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	route.ReadScenes(ctx)
	requests := route.store.Requests()

	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)

	if route.view.Player.Limbs != [4]bool{true, true, true, true} || route.view.Player.Health != 92 || route.store.Requests() != requests {
		t.Fatal("safe reduced-limb recovery retuned health or invented campaign progress")
	}
}

type omittedQuayText struct {
	source  content.TextResolver
	omitted string
}

func (resolver omittedQuayText) Entry(id string) (content.TextEntry, bool) {
	if id == resolver.omitted {
		return content.TextEntry{}, false
	}
	return resolver.source.Entry(id)
}
