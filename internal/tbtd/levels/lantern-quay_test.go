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
	filesystem := os.DirFS("../../..")

	RunLanternQuay(t.Context(), t, filesystem)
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
