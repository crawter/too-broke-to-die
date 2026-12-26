// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/assets"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

var _ AssetResolver = bindingFixture{}

func TestContentBindingTableReachesDirectedRenderer(t *testing.T) {
	for _, test := range []struct {
		name   string
		status content.AssetStatus
		bound  bool
		proxy  bool
	}{
		{name: "accepted", status: content.AssetAccepted, bound: true},
		{name: "proxy", status: content.AssetProxy, bound: true, proxy: true},
		{name: "unbound", status: content.AssetAccepted, proxy: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, levels := directedFixture()
			manifest := &content.Manifest{}
			if test.bound {
				for _, binding := range []struct {
					id  string
					key content.PresentationID
				}{
					{id: "bg-quay-back", key: "TXT-SCENE"},
					{id: "terrain-quay", key: "TXT-PROXY-TERRAIN"},
					{id: "char-sol-core", key: "TXT-PROXY-SOL"},
				} {
					manifest.Records = append(manifest.Records, content.ManifestRecord{
						ID: binding.id, Status: test.status, Final: test.status == content.AssetAccepted,
						Bindings: []string{"lantern-quay"}, LoadGroup: "level-lantern-quay",
						Visual: &content.VisualRecord{ID: binding.id, Keys: []content.PresentationID{binding.key}},
					})
				}
			}
			table, err := content.NewAssetBindings(t.Context(), manifest)
			if err != nil {
				t.Fatal(err)
			}
			renderer, err := New(t.Context(), &assets.Cache{}, func() uint64 { return 1 }, englishInterface(t), WithAssetResolver(table))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := renderer.Close(t.Context()); err != nil {
					t.Error(err)
				}
			})

			frame, err := directedPlan(t.Context(), data, levels, renderer.resolver)
			if err != nil {
				t.Fatal(err)
			}

			if renderer.resolver != table || frame.proxy != test.proxy {
				t.Fatal("content table was not passed unchanged to proxy-aware presentation")
			}
			if test.bound && frame.items[0].art.id != "bg-quay-back" {
				t.Fatal("renderer did not retain the explicitly bound ID")
			}
			if unknown := resolveArt(renderer.resolver, "level-lantern-quay", "TXT-UNBOUND"); !unknown.proxy || unknown.id != "" {
				t.Fatal("unknown content binding did not draw a code proxy")
			}
		})
	}
}

type bindingLookup struct {
	group string
	key   content.PresentationID
}

type bindingFixture map[bindingLookup]resolvedArt

func (bindings bindingFixture) ResolveAsset(group string, key content.PresentationID) (string, bool, bool) {
	art, ok := bindings[bindingLookup{group: group, key: key}]
	return art.id, art.proxy, ok
}

func directedFixture() (session.FrameViewData, *content.LevelSet) {
	data := session.FrameViewData{
		State:    session.StateActive,
		World:    session.WorldView{Location: content.LevelLanternQuay, Encounter: "quay-dock", Background: "TXT-PROXY-TERRAIN", Fraction: 1, Terrain: []session.WorldRect{{X: 0, Y: -20, Width: 800, Height: 20}}},
		Player:   session.PlayerView{Health: 100, Limbs: [4]bool{true, true, true, true}, LimbGeneration: 1, Facing: 1},
		Entities: []session.EntityView{{ID: "player", Kind: "player", Asset: "TXT-PROXY-SOL", X: 80}},
	}
	levels := &content.LevelSet{Levels: []content.LevelDocument{{Level: content.Level{ID: content.LevelLanternQuay, Name: "TXT-SCENE", LoadGroup: "level-lantern-quay"}}}}
	return data, levels
}

func TestDirectedResolverModesAndConstruction(t *testing.T) {
	for _, test := range []struct {
		name     string
		resolver AssetResolver
		proxy    bool
	}{
		{name: "nil", proxy: true},
		{name: "unbound", resolver: bindingFixture{}, proxy: true},
		{name: "proxy", resolver: bindingFixture{
			{group: "level-lantern-quay", key: "TXT-SCENE"}:         {id: "bg-quay-back", proxy: true},
			{group: "level-lantern-quay", key: "TXT-PROXY-TERRAIN"}: {id: "terrain-quay", proxy: true},
			{group: "level-lantern-quay", key: "TXT-PROXY-SOL"}:     {id: "char-sol-core", proxy: true},
		}, proxy: true},
		{name: "accepted", resolver: bindingFixture{
			{group: "level-lantern-quay", key: "TXT-SCENE"}:         {id: "bg-quay-back"},
			{group: "level-lantern-quay", key: "TXT-PROXY-TERRAIN"}: {id: "terrain-quay"},
			{group: "level-lantern-quay", key: "TXT-PROXY-SOL"}:     {id: "char-sol-core"},
		}, proxy: false},
		{name: "shared", resolver: bindingFixture{
			{group: "level-lantern-quay", key: "TXT-SCENE"}:         {id: "bg-quay-back"},
			{group: "level-lantern-quay", key: "TXT-PROXY-TERRAIN"}: {id: "terrain-quay"},
			{group: "shared", key: "TXT-PROXY-SOL"}:                 {id: "char-sol-core"},
		}, proxy: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, levels := directedFixture()
			ui := englishInterface(t)
			renderer, err := New(t.Context(), &assets.Cache{}, func() uint64 { return 1 }, ui, WithAssetResolver(test.resolver))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if closeErr := renderer.Close(t.Context()); closeErr != nil {
					t.Error(closeErr)
				}
			})

			frame, err := directedPlan(t.Context(), data, levels, renderer.resolver)
			if err != nil {
				t.Fatal(err)
			}

			if frame.proxy != test.proxy || len(frame.items) != 4 || frame.items[2].actor != actorSol {
				t.Fatalf("resolver presentation: %+v", frame)
			}
			if !test.proxy && frame.items[0].art.id != "bg-quay-back" {
				t.Fatal("accepted asset ID was derived instead of borrowed")
			}
			unknown := resolveArt(test.resolver, "shared", "UNKNOWN")
			if !unknown.proxy || unknown.id != "" {
				t.Fatal("unknown key did not use a code fallback")
			}
		})
	}
}

func TestDirectedWorldOrderAndPublishedStates(t *testing.T) {
	data, levels := directedFixture()
	levels.Levels[0].Level.Objects = []content.LevelObject{
		{ID: "pad", Section: "quay-dock", Role: content.RolePad, Presentation: "TXT-PROXY-PAD", Bounds: content.Rect{Width: 40, Height: 10}},
		{ID: "crate", Section: "quay-dock", Role: content.RoleCrate, Presentation: "TXT-PROXY-CRATE", Bounds: content.Rect{Width: 40, Height: 40}},
		{ID: "guard", Section: "quay-dock", Role: content.RoleActor, Presentation: "TXT-LANTERN-QUAY-GUARD", Bounds: content.Rect{Width: 28, Height: 64}},
	}
	data.Entities = append(data.Entities, session.EntityView{ID: "loose", Kind: "limb", X: 200, Y: 20})
	data.World.Markers = []session.WorldMarker{{Kind: "hazard", Key: content.StateTelegraph, Bounds: session.WorldRect{Width: 100, Height: 80}}, {Kind: "interact", Key: content.StateActive, Bounds: session.WorldRect{Width: 24, Height: 24}}}
	data.Player.ChannelProgress = .5
	data.World.Effects = []session.EffectEvent{{Kind: "blood", Position: session.Point{X: 80}}}
	data.Aim = session.AimView{Visible: true, Trajectory: []session.Point{{X: 20}, {X: 100}}, HasImpact: true, Impact: session.Point{X: 100}, ImpactKind: "receptor"}

	frame, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}

	var layers []layer
	for _, item := range frame.items {
		if len(layers) == 0 || layers[len(layers)-1] != item.layer {
			layers = append(layers, item.layer)
		}
		if item.marker.shape == shapeHold && item.marker.bounds.Width == 24 && item.marker.progress != .5 {
			t.Fatal("hold progress lost")
		}
	}
	if !slices.Equal(layers, []layer{layerBackground, layerTerrain, layerStatic, layerInteractive, layerActor, layerLoose, layerEffects, layerEssential, layerUI}) {
		t.Fatalf("draw order: %v", layers)
	}
	data.Aim.Trajectory[0].X = 999
	if frame.items[len(frame.items)-3].marker.path[0].X != 20 {
		t.Fatal("drawing plan borrows the trajectory")
	}
	data.World.Markers = []session.WorldMarker{{Kind: "unknown"}}
	if _, err = directedPlan(t.Context(), data, levels, nil); err == nil {
		t.Fatal("unknown warning was silently omitted")
	}
}

func TestUnboundDirectedCharactersAndPierConstruction(t *testing.T) {
	for _, resolver := range []AssetResolver{nil, bindingFixture{}} {
		data, levels := directedFixture()
		actors := []struct {
			id    content.ObjectID
			key   content.PresentationID
			actor actorKind
			slot  rigSlot
		}{
			{id: "wren", key: "TXT-TALLY-LOFT-WREN", actor: actorWren, slot: slotPin},
			{id: "ansel", key: "TXT-TALLY-LOFT-ANSEL", actor: actorAnsel, slot: slotHorn},
			{id: "rook", key: "TXT-BRASS-STAIRS-ROOK", actor: actorRook, slot: slotHook},
			{id: "hale", key: "TXT-COUNTING-HOUSE-HALL-HALE", actor: actorHale, slot: slotRing},
			{id: "thessaly", key: "TXT-SUTURE-ANNEX-THESSALY", actor: actorThessaly, slot: slotApron},
			{id: "guard", key: "TXT-TALLY-LOFT-GUARD", actor: actorGuard, slot: slotCuff},
		}
		for _, actor := range actors {
			levels.Levels[0].Level.Objects = append(levels.Levels[0].Level.Objects, content.LevelObject{ID: actor.id, Section: "quay-dock", Role: content.RoleActor, Presentation: actor.key, Bounds: content.Rect{Width: 28, Height: 64}})
			data.Entities = append(data.Entities, session.EntityView{ID: string(actor.id), Kind: "actor", X: 200})
		}
		levels.Levels[0].Level.Objects = append(levels.Levels[0].Level.Objects,
			content.LevelObject{ID: "old-gate", Section: "quay-dock", Role: content.RoleGate, Presentation: "TXT-PIER-NINE-OLD-GATE", Bounds: content.Rect{Width: 100, Height: 180}},
			content.LevelObject{ID: "housing", Section: "quay-dock", Role: content.RolePad, Presentation: "TXT-PIER-NINE-EMERGENCY-RELEASE", Bounds: content.Rect{X: 120, Width: 30, Height: 40}},
			content.LevelObject{ID: "grille", Section: "quay-dock", Role: content.RoleGate, Presentation: "TXT-PIER-NINE-GRILLE", Bounds: content.Rect{X: 200, Width: 60, Height: 100}},
		)

		frame, err := directedPlan(t.Context(), data, levels, resolver)
		if err != nil {
			t.Fatal(err)
		}

		if !frame.proxy {
			t.Fatal("unbound art lost its code fallback")
		}
		for _, actor := range actors {
			index := slices.IndexFunc(frame.items, func(item directedItem) bool { return item.key == actor.key })
			if index < 0 || frame.items[index].actor != actor.actor || !frame.items[index].art.proxy {
				t.Fatalf("unbound character lost its identity: %s", actor.key)
			}
			item := frame.items[index]
			parts := rigParts(item.actor, item.mask, item.bright, -1, item.state)
			if !slices.ContainsFunc(parts, func(part rigPart) bool { return part.slot == actor.slot }) {
				t.Fatalf("unbound character lost its visual anchor: %s", actor.key)
			}
		}
		for _, prop := range []propKind{propHistoricalGate, propEmptyRelease, propGrille} {
			index := slices.IndexFunc(frame.items, func(item directedItem) bool { return item.prop == prop })
			if index < 0 || len(propParts(frame.items[index])) == 0 {
				t.Fatalf("unbound pier construction became a generic box: %s", prop)
			}
		}
	}
}

func TestDirectedActorPublishedDeparturePresence(t *testing.T) {
	data, levels := directedFixture()
	levels.Levels[0].Level.Objects = []content.LevelObject{{ID: "ansel", Section: "loft-cellar", Role: content.RoleActor, Presentation: "TXT-TALLY-LOFT-ANSEL", Bounds: content.Rect{Width: 28, Height: 64}}}
	for _, placement := range []struct {
		name    string
		section content.EncounterID
		marker  []session.WorldMarker
		present bool
		x       float64
	}{
		{name: "waiting to depart", section: "loft-cellar", marker: []session.WorldMarker{{ID: "ansel", Kind: "actor", Key: content.StateDeparting, Bounds: session.WorldRect{X: 180}}}, present: true, x: 166},
		{name: "off screen", section: "loft-cellar"},
		{name: "safe destination", section: "loft-exit", marker: []session.WorldMarker{{ID: "ansel", Kind: "actor", Key: content.StateWaiting, Bounds: session.WorldRect{X: 480, Y: 30}}}, present: true, x: 466},
	} {
		t.Run(placement.name, func(t *testing.T) {
			data.World.Encounter, data.World.Markers = placement.section, placement.marker

			frame, err := directedPlan(t.Context(), data, levels, nil)
			if err != nil {
				t.Fatal(err)
			}

			index := slices.IndexFunc(frame.items, func(item directedItem) bool { return item.actor == actorAnsel })
			if (index >= 0) != placement.present {
				t.Fatalf("actor presence disagrees with published placement: %+v", frame.items)
			}
			if index >= 0 && (frame.items[index].bounds.X != placement.x || frame.items[index].state != placement.marker[0].Key || frame.items[index].bounds.Y != placement.marker[0].Bounds.Y) {
				t.Fatal("actor did not use its published safe placement")
			}
		})
	}
}

func TestDirectedRegrownSocketTint(t *testing.T) {
	data, levels := directedFixture()
	data.Player.LimbGeneration = 2
	data.Player.RegrownLimbs = [4]bool{false, false, true, false}

	frame, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(frame.items, func(item directedItem) bool { return item.actor == actorSol })
	if index < 0 {
		t.Fatal("Sol rig missing")
	}
	item := frame.items[index]
	parts := rigParts(item.actor, item.mask, item.bright, -1, item.state)
	for _, part := range parts {
		switch part.slot {
		case slotLL:
			if part.color != lamp {
				t.Fatal("regrown left leg did not use brighter brass")
			}
		case slotLA, slotRA, slotRL:
			if part.color != brass {
				t.Fatal("older limb brightened when another socket regenerated")
			}
		case slotCuff:
			want := brass
			if part.bounds.X == -10 {
				want = lamp
			}
			if part.color != want {
				t.Fatal("collar tint did not follow its anatomical socket")
			}
		}
	}
}

func TestRigSocketMasksAndAnatomicalAsymmetries(t *testing.T) {
	for _, actor := range []actorKind{actorSol, actorRook, actorGuard} {
		for mask := 0; mask < 16; mask++ {
			t.Run(string(actor)+"/"+strconv.Itoa(mask), func(t *testing.T) {
				var sockets [4]bool
				for i := range sockets {
					sockets[i] = mask&(1<<i) != 0
				}

				forward := rigParts(actor, sockets, [4]bool{}, 1, content.StateWaiting)
				backward := rigParts(actor, sockets, [4]bool{}, -1, content.StateWaiting)

				for i, slot := range []rigSlot{slotLA, slotRA, slotLL, slotRL} {
					left := slices.IndexFunc(forward, func(part rigPart) bool { return part.slot == slot })
					right := slices.IndexFunc(backward, func(part rigPart) bool { return part.slot == slot })
					if (left >= 0) != sockets[i] || (right >= 0) != sockets[i] {
						t.Fatalf("socket %s does not follow mask %04b", slot, mask)
					}
					if left >= 0 && forward[left] != backward[right] {
						t.Fatal("turning swapped anatomical sockets")
					}
				}
				if count := len(slices.DeleteFunc(slices.Clone(forward), func(part rigPart) bool { return part.slot != slotCuff })); count != 4 {
					t.Fatalf("open collars: %d", count)
				}
			})
		}
	}
	wren := rigParts(actorWren, [4]bool{}, [4]bool{}, 1, content.StateWaiting)
	turned := rigParts(actorWren, [4]bool{}, [4]bool{}, -1, content.StateWaiting)

	if !slices.Equal(wren, turned) || slices.ContainsFunc(wren, func(part rigPart) bool { return part.slot == slotLA }) || !slices.ContainsFunc(wren, func(part rigPart) bool { return part.slot == slotPin }) {
		t.Fatal("Wren was mirrored or given a left arm")
	}
	rook := rigParts(actorRook, [4]bool{true, true, true, true}, [4]bool{}, 1, content.StateDefeated)
	if !slices.ContainsFunc(rook, func(part rigPart) bool { return part.slot == slotWrit }) || !slices.ContainsFunc(rook, func(part rigPart) bool { return part.slot == slotLL && part.color == paper }) || !slices.ContainsFunc(rook, func(part rigPart) bool { return part.slot == slotRL && part.color == ink }) || !slices.ContainsFunc(rook, func(part rigPart) bool { return part.slot == slotHook && part.bounds.X > 48 }) {
		t.Fatal("Rook's legs or winded hook placement lost")
	}
	ansel := rigParts(actorAnsel, [4]bool{}, [4]bool{}, 1, content.StateWaiting)
	down := rigParts(actorAnsel, [4]bool{}, [4]bool{}, 1, content.StateFailed)
	if slices.Equal(ansel, down) || slices.ContainsFunc(ansel, func(part rigPart) bool { return part.slot == slotLA || part.slot == slotRA }) || !slices.ContainsFunc(ansel, func(part rigPart) bool { return part.slot == slotHorn }) {
		t.Fatal("Ansel's two-leg rig or incapacitation lost")
	}
	hale := rigParts(actorHale, [4]bool{}, [4]bool{}, 1, content.StateWaiting)
	if !slices.ContainsFunc(hale, func(part rigPart) bool { return part.slot == slotRing }) || slices.ContainsFunc(hale, func(part rigPart) bool { return part.slot == slotHook }) {
		t.Fatal("Hale is not an ordinary notary")
	}
	thessaly := rigParts(actorThessaly, [4]bool{}, [4]bool{}, 1, content.StateWaiting)
	if !slices.ContainsFunc(thessaly, func(part rigPart) bool { return part.slot == slotApron }) || !slices.ContainsFunc(thessaly, func(part rigPart) bool { return part.slot == slotLens }) {
		t.Fatal("surgeon anchors missing")
	}
}

func TestDirectedActorConsumesPublishedSocketParts(t *testing.T) {
	data, levels := directedFixture()
	levels.Levels[0].Level.Objects = []content.LevelObject{{ID: "guard", Section: "quay-dock", Role: content.RoleActor, Presentation: "TXT-LANTERN-QUAY-GUARD", Bounds: content.Rect{Width: 28, Height: 64}}}
	data.Entities = append(data.Entities, session.EntityView{ID: "guard", Kind: "enemy", X: 200, Parts: []session.VisualPart{{Slot: "core"}, {Slot: "left-arm"}, {Slot: "right-leg"}}})

	frame, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.actor == actorGuard && item.mask == [4]bool{true, false, false, true} && item.bounds.X == 186
	}) {
		t.Fatal("guard ignored the published rig or live placement")
	}
}

func TestDirectedDisclosureAndSeparateGates(t *testing.T) {
	gate := directedItem{prop: propHistoricalGate, bounds: session.WorldRect{X: 50, Width: 100, Height: 180}}
	closed := propParts(gate)
	gate.state = content.StateSaved

	saved := propParts(gate)

	if !slices.Equal(closed, saved) || len(saved) != 4 || saved[0].bounds.Y != 0 {
		t.Fatal("historical gate acquired an open representation")
	}
	grille := propParts(directedItem{prop: propGrille, state: content.StateSaved, bounds: session.WorldRect{Width: 60, Height: 100}})
	if len(grille) != 1 || grille[0].bounds.Y != 100 {
		t.Fatal("maintenance grille is not visibly separate")
	}
	housing := propParts(directedItem{prop: propEmptyRelease, bounds: session.WorldRect{Width: 30, Height: 40}})
	if len(housing) != 2 || housing[1].color != ink || housing[1].bounds.Width != 22 {
		t.Fatal("emergency housing is not empty")
	}
	data, levels := directedFixture()
	before, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}
	data.Texts = []session.TextView{{Kind: content.UnitCaption, Perceiver: "CHR-SOL", Text: "One knock, a pause, two knocks."}}
	after, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.items) != len(after.items) {
		t.Fatal("knock created a visible source")
	}
	levels.Bosses = []content.BossSpec{{ID: content.BossInterlock, TargetObject: "housing", Body: content.BossBodyEquipment}}
	levels.Levels[0].Level.Objects = []content.LevelObject{{ID: "housing", Section: "quay-dock", Role: content.RoleActor, Presentation: "TXT-PROXY-EQUIPMENT", Bounds: content.Rect{Width: 80, Height: 120}}}
	frame, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool { return item.prop == propInterlock && item.actor == "" }) {
		t.Fatal("interlock rendered as a person")
	}
}

func TestRefusalSaveAndMutedCaptionReadability(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	renderer, surface, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	viewport := Camera{}.Viewport(1280, 720)
	data := session.FrameViewData{State: session.StateActive, Player: session.PlayerView{RejectionID: "TXT-REASON-REGEN-EVIDENCE", RejectionCode: "regen_evidence_unsaved", Health: 100, Feces: 3, SelectedSocket: "LIM-LA"}}

	refusal, err := ui.refusal(t.Context(), data.Player)
	if err != nil {
		t.Fatal(err)
	}

	if refusal != "[X] Save the proof before regenerating." {
		t.Fatalf("RF-12: %q", refusal)
	}
	ui.values.Interface.TextSize = 150
	paperRows, paperErr := ui.MenuLayout(t.Context(), Screen{panel: panelCard, Warning: refusal, Lines: []string{"The proof is still unsaved."}}, measuredEnglish)
	if paperErr != nil {
		t.Fatal(paperErr)
	}
	assertReadableRows(t, paperRows, 36)
	if paperRows[0].Text != refusal {
		t.Fatal("safe inspection hid the unsaved-evidence refusal")
	}
	withReason, err := ui.Plan(t.Context(), frameView(t, data))
	if err != nil {
		t.Fatal(err)
	}
	acknowledged := data
	acknowledged.Player.RejectionID, acknowledged.Player.RejectionKey, acknowledged.Player.RejectionCode = "", "", ""
	withoutReason, err := ui.Plan(t.Context(), frameView(t, acknowledged))
	if err != nil {
		t.Fatal(err)
	}
	if withReason.Warning != refusal || withoutReason.Warning != "" {
		t.Fatal("renderer cached refusal after the session cleared protection")
	}
	data.Texts = []session.TextView{{Kind: content.UnitCaption, ID: "CAP-LANTERN-QUAY-STRAP", Perceiver: "CHR-SOL"}}
	_, captions, err := ui.hudExtras(t.Context(), data)
	if err != nil || len(captions) != 1 || !strings.HasPrefix(captions[0], "Sol perceives: ") {
		t.Fatalf("muted perceiver caption: %v %v", captions, err)
	}
	for _, test := range []struct {
		save session.SaveIndicator
		icon string
	}{
		{save: session.SavePending, icon: "[||] "},
		{save: session.SaveError, icon: "[X] "},
		{save: session.SaveConfirmed, icon: "[v] "},
	} {
		data.Save = test.save
		left, right, textErr := ui.hudText(t.Context(), data)
		if textErr != nil {
			t.Fatal(textErr)
		}
		if !slices.ContainsFunc(right, func(text string) bool { return strings.HasPrefix(text, test.icon) }) {
			t.Fatalf("static save status missing: %v", right)
		}
		for _, size := range []int{100, 125, 150} {
			ui.values.Interface.TextSize = size
			rows, layoutErr := ui.ActiveLayout(t.Context(), Screen{Warning: refusal, Captions: captions}, left, right, measuredEnglish)
			if layoutErr != nil {
				t.Fatal(layoutErr)
			}
			assertReadableRows(t, rows, float64(size)*24/100)
			clear(draws)
			surface.paints = nil
			if drawErr := renderer.drawInterface(t.Context(), frameView(t, data), viewport); drawErr != nil {
				t.Fatal(drawErr)
			}

			filled := draws[resources.pictures["item-tally-projectile"].ID]
			if len(filled) != 3 {
				t.Fatalf("text size %d: expected three filled pips, drew %d", size, len(filled))
			}
			for i, x := range []float32{93, 119, 145} {
				if center := filled[i].X + filled[i].Width/2; center < x-.01 || center > x+.01 {
					t.Errorf("text size %d: filled pip %d centered at %v, want %v", size, i+1, center, x)
				}
			}
			centerY := float64(filled[0].Y + filled[0].Height/2)
			for _, x := range []float64{171, 197} {
				if surface.colorAt(x, centerY-8.5) != brass || surface.colorAt(x, centerY) != ink {
					t.Errorf("text size %d: expected empty pip outline centered at %v", size, x)
				}
			}
		}
	}
}

func measuredEnglish(text string, size float64) float64 {
	return float64(utf8.RuneCountInString(text)) * size * .6
}

func assertReadableRows(t *testing.T, rows []LayoutRow, size float64) {
	t.Helper()
	for _, row := range rows {
		if row.X < 0 || row.Y < 0 || row.X+row.Width > 1280 || row.Y+size*1.25 > 720 || measuredEnglish(row.Text, size) > row.Width {
			t.Fatalf("text outside 1280x720 safe area: %+v", row)
		}
	}
}

func TestExternalSoundCaptionsUseCatalogueWhenMuted(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Audio.Master = 0
	captions := []session.TextView{{Kind: content.UnitCaption, ID: "CAP-LANTERN-QUAY-STRAP", Perceiver: "CHR-SOL", Text: "Untrusted alternative wording"}}
	view := frameView(t, session.FrameViewData{State: session.StateActive})

	err := ui.SetSoundCaptions(t.Context(), captions)
	if err != nil {
		t.Fatal(err)
	}

	captions[0].ID = "UNKNOWN"
	if err = ui.Advance(t.Context(), view, 0); err != nil {
		t.Fatal(err)
	}
	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	if len(screen.Captions) != 1 || !strings.HasPrefix(screen.Captions[0], "Sol perceives: ") || strings.Contains(screen.Captions[0], "Untrusted") {
		t.Fatalf("caption handoff lost identity, ownership or silence support: %v", screen.Captions)
	}
	if err = ui.SetSoundCaptions(t.Context(), captions); err == nil {
		t.Fatal("missing caption key accepted")
	}
	if err = ui.SetSoundCaptions(t.Context(), []session.TextView{{ID: "CAP-HIT", Kind: content.UnitDialogue}}); err == nil {
		t.Fatal("dialogue accepted as an external sound caption")
	}
	if err = ui.SetSoundCaptions(t.Context(), []session.TextView{{ID: "CAP-HIT", Kind: content.UnitCaption, Direction: "unknown"}}); err == nil {
		t.Fatal("unsupported direction accepted")
	}
	limit := make([]session.TextView, 64)
	for i := range limit {
		limit[i] = session.TextView{Kind: content.UnitCaption, ID: "CAP-HIT"}
	}
	if err = ui.SetSoundCaptions(t.Context(), limit); err != nil {
		t.Fatal(err)
	}
	if err = ui.SetSoundCaptions(t.Context(), append(limit, limit[0])); err == nil {
		t.Fatal("unbounded frame caption input accepted")
	}
}

func TestPausedSceneCardsDialogueAndEvidenceList(t *testing.T) {
	ui := englishInterface(t)
	data := session.FrameViewData{State: session.StateScene, Scene: session.SceneView{ID: "gate-perception", Unit: "knock", Kind: content.UnitCaption, Paused: true}, Texts: []session.TextView{{Kind: content.UnitCaption, Perceiver: "CHR-SOL", Text: "One knock. A pause. Two knocks."}}}
	var screen Screen

	err := ui.sceneScreen(t.Context(), &screen, data)
	if err != nil {
		t.Fatal(err)
	}

	if screen.panel != panelDialogue || screen.Lines[0] != "Sol perceives: One knock. A pause. Two knocks." || len(screen.Items) != 1 {
		t.Fatalf("subjective scene: %+v", screen)
	}
	for _, size := range []int{100, 125, 150} {
		ui.values.Interface.TextSize = size
		rows, layoutErr := ui.MenuLayout(t.Context(), screen, measuredEnglish)
		if layoutErr != nil {
			t.Fatal(layoutErr)
		}
		assertReadableRows(t, rows, float64(size)*24/100)
		body := slices.DeleteFunc(slices.Clone(rows), func(row LayoutRow) bool { return row.ItemIndex != -1 })
		if len(body) > 3 || body[0].Y < 480 {
			t.Fatal("dialogue is not a bottom three-line panel")
		}
	}
	data.Scene.Kind = content.UnitDocument
	data.Texts = []session.TextView{{Kind: content.UnitDocument, Text: "CLEARANCE FILED 02:13 — VARGA\nEMERGENCY OPEN 02:24 — VARGA"}}
	screen = Screen{}
	if err = ui.sceneScreen(t.Context(), &screen, data); err != nil || screen.panel != panelCard {
		t.Fatalf("runtime document card: %+v %v", screen, err)
	}
	data.Scene.Paused = false
	if err = ui.sceneScreen(t.Context(), &screen, data); err == nil {
		t.Fatal("document was drawn over running hazard timing")
	}
	progress := session.FrameViewData{
		Menu:     []session.MenuItem{{Action: session.RereadObservation, Target: "o-lantern-quay-evidence"}},
		Progress: session.ProgressView{Observations: []campaign.ObservationRecord{{ID: "o-lantern-quay-evidence", Evidence: []content.EvidenceID{"k01", "k02"}}}},
	}
	screen = Screen{}
	if err = ui.evidenceScreen(t.Context(), &screen, progress); err != nil {
		t.Fatal(err)
	}
	if len(screen.Items) != 2 || screen.Items[0].Action != session.RereadObservation || !strings.Contains(screen.Items[0].Label, "K01, K02") {
		t.Fatalf("recorded evidence list: %+v", screen)
	}
	records := []campaign.ObservationRecord{
		{ID: "o-lantern-quay-evidence", Evidence: []content.EvidenceID{"k01", "k02"}},
		{ID: "o-brass-stairs-evidence", Evidence: []content.EvidenceID{"k03", "k04"}},
		{ID: "o-tally-loft-evidence", Evidence: []content.EvidenceID{"k05", "k06"}},
		{ID: "o-pier-nine-evidence", Evidence: []content.EvidenceID{"k07", "k08"}},
		{ID: "o-counting-house-gate-evidence", Evidence: []content.EvidenceID{"k09"}},
		{ID: "o-suture-annex-evidence", Evidence: []content.EvidenceID{"k10", "k11"}},
		{ID: "o-drowned-pumps-evidence", Evidence: []content.EvidenceID{"k12", "k13"}},
		{ID: "o-counting-house-hall-evidence", Evidence: []content.EvidenceID{"k14"}},
		{ID: "o-vault-documents", Evidence: []content.EvidenceID{"k15", "k16"}},
		{ID: "o-vault-declaration", Evidence: []content.EvidenceID{"k17"}},
	}
	document := ui.levels.Levels[0]
	document.Observations = nil
	for _, record := range records {
		document.Observations = append(document.Observations, content.ObservationSpec{ID: record.ID})
	}
	ui.levels = &content.LevelSet{Levels: []content.LevelDocument{document}}
	progress.Progress.Observations = records
	progress.Menu = nil
	for _, record := range records {
		progress.Menu = append(progress.Menu, session.MenuItem{Action: session.RereadObservation, Target: string(record.ID)})
	}
	screen = Screen{}
	if err = ui.evidenceScreen(t.Context(), &screen, progress); err != nil {
		t.Fatal(err)
	}
	if len(screen.Items) != 11 || !strings.HasPrefix(screen.Items[9].Label, "K17") {
		t.Fatal("complete evidence index lost the declaration or a recorded observation")
	}
	screen.Items[4].Label = "K09 — Counting House Gate"
	for _, size := range []int{100, 125, 150} {
		ui.values.Interface.TextSize = size
		rows, layoutErr := ui.MenuLayout(t.Context(), screen, measuredEnglish)
		if layoutErr != nil {
			t.Fatal(layoutErr)
		}
		assertReadableRows(t, rows, float64(size)*24/100)
		seen := make(map[int]bool)
		for _, row := range rows {
			if row.ItemIndex >= 0 {
				seen[row.ItemIndex] = true
			}
		}
		if len(seen) != 11 {
			t.Fatal("evidence entries require a second screen")
		}
	}
}

func TestPausedEvidenceSelectionAndReturn(t *testing.T) {
	ui := englishInterface(t)
	owner, err := campaign.New(t.Context(), ui.campaign)
	if err != nil {
		t.Fatal(err)
	}
	active, err := owner.Accept(t.Context(), campaign.Snapshot{}, "t-freight-quay")
	if err != nil {
		t.Fatal(err)
	}
	receipted, _, err := owner.Apply(t.Context(), active, campaign.Certification{
		Deed: "t-freight-quay", Attempt: 1, Evidence: "delivery",
		EvidenceObjects: []content.ObjectID{"quay-crate", "quay-pad"},
		Trigger:         "TXT-LANTERN-QUAY-RECEIPT", Terminal: "quay-terminal", HoldMilliseconds: 300,
	})
	if err != nil {
		t.Fatal(err)
	}
	acknowledged, err := owner.Observe(t.Context(), receipted, campaign.ObservationCandidate{
		ID: content.ObservationLanternQuay, Evidence: []content.EvidenceID{"k01", "k02"}, Scenes: []string{"quay-proof"},
	})
	if err != nil {
		t.Fatal(err)
	}
	viewFor := func(data session.FrameViewData) session.FrameView {
		t.Helper()
		view, viewErr := session.NewFrameView(t.Context(), data, acknowledged, "00000000-0000-4000-8000-000000000001", 3)
		if viewErr != nil {
			t.Fatal(viewErr)
		}
		return view
	}
	data := session.FrameViewData{
		State: session.StatePause,
		Menu:  []session.MenuItem{{Action: session.RereadObservation, Target: "o-lantern-quay-evidence", Label: "Quay papers"}},
	}
	ui.section = "evidence"

	for range 2 {
		screen, err := ui.Plan(t.Context(), viewFor(data))
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(screen.Items, func(item Item) bool { return item.Action == session.RereadObservation })
		if !ui.SetFocus(screen, index) {
			t.Fatal("recorded evidence cannot be selected")
		}
		selection, ok := ui.Activate(screen)
		if !ok || selection.Action != session.RereadObservation || selection.Target != "o-lantern-quay-evidence" {
			t.Fatalf("evidence selection: %+v", selection)
		}
		reading := data
		reading.State = session.StateScene
		reading.Scene = session.SceneView{ID: "quay-proof", Unit: "quay-clearance-reference", Kind: content.UnitEvidence, Paused: true, CanSkip: true}
		reading.Texts = []session.TextView{{Kind: content.UnitEvidence, Evidence: "k01", Text: "Cross-reference: Pier Nine clearance."}}
		screen, err = ui.Plan(t.Context(), viewFor(reading))
		if err != nil {
			t.Fatal(err)
		}
		if screen.panel != panelCard || ui.section != "" || !strings.Contains(strings.Join(screen.Lines, " "), "Pier Nine clearance") {
			t.Fatal("evidence overlay hid the reread")
		}
		screen, err = ui.Plan(t.Context(), viewFor(data))
		if err != nil {
			t.Fatal(err)
		}
		if screen.panel == panelEvidence || !slices.ContainsFunc(screen.Items, func(item Item) bool { return item.Action == "resume" }) {
			t.Fatal("reread did not return to a usable pause menu")
		}
		openJournal(t, ui, viewFor(data))
		screen, err = ui.Plan(t.Context(), viewFor(data))
		if err != nil {
			t.Fatal(err)
		}
		index = slices.IndexFunc(screen.Items, func(item Item) bool { return item.Action == "ui_evidence" })
		if !ui.SetFocus(screen, index) {
			t.Fatal("evidence list cannot be reopened")
		}
		ui.Activate(screen)
	}
}

func TestOrdinaryLedgerExcludesClosingCertification(t *testing.T) {
	ui := englishInterface(t)
	document := ui.levels.Levels[0]
	document.Tasks = nil
	for _, id := range []content.DeedID{"t-freight-quay", "t-deposit-stairs", "t-witness-loft", "t-passage-pier", "t-passage-gate", "t-freight-pumps", "t-witness-vault"} {
		document.Tasks = append(document.Tasks, content.TaskSpec{ID: id, Kind: content.TaskOrdinary, Title: "TXT-LANTERN-QUAY-TICKET"})
	}
	document.Tasks = append(document.Tasks, content.TaskSpec{ID: content.TaskClosingSeal, Kind: content.TaskClosing, Title: "UNRESOLVED-CLOSING-TITLE"})
	ui.levels = &content.LevelSet{Levels: []content.LevelDocument{document}}
	var screen Screen

	err := ui.ledger(t.Context(), &screen, session.FrameViewData{})
	if err != nil {
		t.Fatal(err)
	}

	if len(screen.Items) != 8 || screen.Items[7].Action != "close_ledger" {
		t.Fatalf("ordinary ledger is not seven tickets plus Back: %+v", screen.Items)
	}
}

func TestScenePaginationAndSemanticUnitChange(t *testing.T) {
	ui := englishInterface(t)
	ui.values.Interface.TextSize = 150
	data := session.FrameViewData{State: session.StateScene, Scene: session.SceneView{ID: "declaration", Unit: "admission", Kind: content.UnitDialogue, Paused: true}, Texts: []session.TextView{{Kind: content.UnitDialogue, Speaker: "CHR-SOL", Text: strings.Repeat("I kept waiting for the office. ", 12)}}}
	view := frameView(t, data)

	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}

	rows, err := ui.MenuLayout(t.Context(), screen, measuredEnglish)
	if err != nil {
		t.Fatal(err)
	}
	assertReadableRows(t, rows, 36)
	if !slices.ContainsFunc(rows, func(row LayoutRow) bool { return row.ItemIndex == -2 }) {
		t.Fatal("long dialogue cannot be reread across pages")
	}
	ui.ScrollDetails(1)
	data.Scene.Unit = "question"
	data.Texts[0].Text = "Where do I sign?"
	screen, err = ui.Plan(t.Context(), frameView(t, data))
	if err != nil {
		t.Fatal(err)
	}
	if ui.detailPage != 0 || len(screen.Items) == 0 || screen.Items[0].Action != "scene_advance" {
		t.Fatal("semantic scene change did not reset reading navigation")
	}
}

func TestReducedMotionKeepsWarningsAndProxyFontMeaning(t *testing.T) {
	full := settings.Accessibility{}
	reduced := settings.Accessibility{ReducedMotion: true, Shake: settings.ShakeOff}
	data, levels := directedFixture()
	data.Player.LimbGeneration = 2
	data.Player.RegrownLimbs = [4]bool{true, true, true, true}
	data.World.Markers = []session.WorldMarker{{Kind: "hazard", Key: content.StateTelegraph}}

	frame, err := directedPlan(t.Context(), data, levels, nil)
	if err != nil {
		t.Fatal(err)
	}

	var camera Camera
	if err = camera.followLevel(t.Context(), session.Point{X: 80}, 320, time.Second, full, nil); err != nil {
		t.Fatal(err)
	}
	if camera.X != 200 {
		t.Fatal("side-view camera has no forward lead")
	}
	if err = camera.followLevel(t.Context(), session.Point{X: 80}, 320, time.Second/60, reduced, nil); err != nil {
		t.Fatal(err)
	}
	if camera.X != 80 || camera.look != 0 {
		t.Fatal("reduced-motion selection retained decorative camera drift")
	}
	if !warningPulse(0, content.StateTelegraph, full) || warningPulse(30, content.StateTelegraph, full) || warningPulse(0, content.StateTelegraph, reduced) || cameraLead(320, reduced) != 0 {
		t.Fatal("reduced motion retains decorative pulse or lead")
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool { return item.marker.shape == shapeSerrated }) {
		t.Fatal("reduced motion removed the geometric warning")
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.actor == actorSol && item.bright == [4]bool{true, true, true, true}
	}) {
		t.Fatal("regenerated brass tint lost")
	}
	text := "02:13 — 02:24… Sol’s record"
	if proxyFontText(text, false) != text || proxyFontText(text, true) != "02:13 - 02:24... Sol's record" {
		t.Fatal("development font lost timestamp or punctuation meaning")
	}
}

func TestRendererDoesNotSelectRulesByDisplayedProse(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()

	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(set, name, nil, 0)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch statement := node.(type) {
			case *ast.SwitchStmt:
				if field, ok := statement.Tag.(*ast.SelectorExpr); ok && (field.Sel.Name == "Text" || field.Sel.Name == "Label" || field.Sel.Name == "Notice") {
					t.Errorf("%s: prose switch", set.Position(statement.Pos()))
				}
			case *ast.BinaryExpr:
				if statement.Op != token.EQL && statement.Op != token.NEQ {
					break
				}
				for _, pair := range [][2]ast.Expr{{statement.X, statement.Y}, {statement.Y, statement.X}} {
					field, fieldOK := pair[0].(*ast.SelectorExpr)
					literal, literalOK := pair[1].(*ast.BasicLit)
					if fieldOK && literalOK && literal.Kind == token.STRING && literal.Value != `""` && (field.Sel.Name == "Text" || field.Sel.Name == "Label" || field.Sel.Name == "Notice") {
						t.Errorf("%s: displayed prose compared to a literal", set.Position(statement.Pos()))
					}
				}
			}
			return true
		})
	}
}

func quayFirstFrame(t *testing.T, ui *Interface) session.FrameViewData {
	t.Helper()
	for _, document := range ui.levels.Levels {
		if document.Level.ID != content.LevelLanternQuay {
			continue
		}
		section := document.Level.Sections[0]
		floor := section.Geometry.Floor
		terrain := []session.WorldRect{{X: floor.X, Y: floor.Y, Width: floor.Width, Height: floor.Height}}
		for _, solid := range section.Geometry.Solids {
			terrain = append(terrain, session.WorldRect{X: solid.X, Y: solid.Y, Width: solid.Width, Height: solid.Height})
		}
		for _, platform := range section.Geometry.OneWay {
			terrain = append(terrain, session.WorldRect{X: platform.X, Y: platform.Y, Width: platform.Width, Height: platform.Height})
		}
		entities := []session.EntityView{{ID: "player", Kind: "player", PreviousX: 80, X: 80}}
		for _, placement := range section.Placements {
			entities = append(entities, session.EntityView{ID: string(placement.Actor), Kind: "actor", X: placement.Position.X, Y: placement.Position.Y, PreviousX: placement.Position.X, PreviousY: placement.Position.Y})
		}

		return session.FrameViewData{
			State:    session.StateActive,
			World:    session.WorldView{Location: document.Level.ID, Encounter: section.ID, Fraction: 1, Terrain: terrain},
			Player:   session.PlayerView{Health: 100, Limbs: [4]bool{true, true, true, true}, LimbGeneration: 1, Feces: 5, SelectedSocket: "LIM-LA", Facing: 1},
			Entities: entities,

			ObjectiveKey: document.Level.Goal,
		}
	}
	t.Fatal("Lantern Quay unavailable")
	return session.FrameViewData{}
}

func TestCloseCameraAcrossAuthoredLevels(t *testing.T) {
	ui := englishInterface(t)
	bindings, resources := scheduledPictures(t, ui.levels)
	core := resources.pictures["char-sol-core"]
	core.Width, core.Height = 68, 92
	resources.pictures["char-sol-core"] = core
	leg := resources.pictures["char-sol-leg-tarnished"]
	leg.Width, leg.Height = 25, 58
	resources.pictures["char-sol-leg-tarnished"] = leg
	if len(ui.levels.Levels) != 10 {
		t.Fatal("expected the ten campaign levels")
	}
	for _, doc := range ui.levels.Levels {
		t.Run(string(doc.Level.ID), func(t *testing.T) {
			surface := &worldSurface{}
			graphics := surface.api()
			var coreDraw rl.Rectangle
			var feet, hudSize float32
			graphics.texture = func(texture rl.Texture2D, _, dest rl.Rectangle, origin rl.Vector2, angle float32, _ rl.Color) {
				switch texture.ID {
				case core.ID:
					coreDraw = dest
				case leg.ID:
					bounds := layoutRotatedBounds(dest, origin, angle)
					feet = max(feet, bounds.Y+bounds.Height)
				}
			}
			graphics.text = func(_ rl.Font, _ string, _ rl.Vector2, size, _ float32, _ rl.Color) {
				hudSize = max(hudSize, size)
			}
			renderer, err := newRenderer(t.Context(), resources, graphics, func() uint64 { return 1 }, ui, WithAssetResolver(bindings))
			if err != nil {
				t.Fatal(err)
			}
			for _, section := range doc.Level.Sections {
				data := sectionPictureView(doc, section)
				player := session.Point{X: data.Entities[0].X, Y: data.Entities[0].Y}
				data.Aim = session.AimView{Visible: true, Direction: session.Point{X: 1}}
				feet, hudSize, coreDraw = 0, 0, rl.Rectangle{}
				surface.paints = nil

				viewport, drawErr := renderer.Draw(t.Context(), frameView(t, data), 1600, 1200, 0, settings.Accessibility{ReducedMotion: true})
				if drawErr != nil {
					t.Fatalf("%s: %v", section.ID, drawErr)
				}

				if math.Abs(float64(feet-coreDraw.Y)-180) > 1 || !nearPicturePixel(coreDraw.Width, 85) || !nearPicturePixel(coreDraw.Height, 115) || coreDraw.Y < 150 || feet > 1050 {
					t.Errorf("%s: Sol's standing rig should span about 180 px with undistorted core: %+v feet %g", section.ID, coreDraw, feet)
				}
				if hudSize != 30 {
					t.Errorf("%s: HUD font scaled with the world: %g", section.ID, hudSize)
				}
				aimPoint := session.Point{X: player.X + 96, Y: player.Y + 29}
				pixel := screenPoint(viewport, aimPoint)
				world, ok := viewport.WorldPoint(t.Context(), input.Point{X: float64(pixel.X), Y: float64(pixel.Y)})
				if !ok || math.Abs(world.X-aimPoint.X) > .001 || math.Abs(world.Y-aimPoint.Y) > .001 || surface.colorAt(float64(pixel.X), float64(pixel.Y)) != rl.White {
					t.Errorf("%s: controller reticle and pointer inverse disagree at %+v: %+v", section.ID, pixel, world)
				}
			}
		})
	}
}

func TestArenaWarningsStayReadableAtCloseScale(t *testing.T) {
	ui := englishInterface(t)
	if len(ui.levels.Bosses) != 2 {
		t.Fatal("expected both authored boss arenas")
	}
	for _, boss := range ui.levels.Bosses {
		t.Run(string(boss.ID), func(t *testing.T) {
			renderer, ui, surface := worldDrawingFixture(t, nil)
			level := slices.IndexFunc(ui.levels.Levels, func(document content.LevelDocument) bool { return document.Level.ID == boss.Level })
			if level < 0 || len(boss.Attacks) == 0 || len(boss.Relays) == 0 {
				t.Fatal("missing authored boss presentation")
			}
			doc := ui.levels.Levels[level]
			index := slices.IndexFunc(doc.Level.Sections, func(section content.LevelSection) bool { return section.ID == boss.Section })
			relay := slices.IndexFunc(doc.Level.Objects, func(object content.LevelObject) bool { return object.ID == boss.Relays[0].Object })
			if index < 0 || relay < 0 {
				t.Fatal("missing authored arena or relay")
			}
			section := doc.Level.Sections[index]
			warning := session.WorldRect(boss.Attacks[0].Bounds)
			relayBounds := session.WorldRect(doc.Level.Objects[relay].Bounds)
			data := sectionPictureView(doc, section)
			data.World.Markers = append(data.World.Markers,
				session.WorldMarker{Kind: "danger", Key: content.StateTelegraph, Bounds: warning},
				session.WorldMarker{Kind: "relay", Key: content.StateProtected, Bounds: relayBounds},
			)

			entry, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, time.Second, settings.Accessibility{ReducedMotion: true})
			if err != nil {
				t.Fatal(err)
			}

			left, ok := entry.WorldPoint(t.Context(), input.Point{X: 0, Y: 360})
			if !ok || math.Abs(left.X-section.Geometry.Bounds.X) > .001 {
				t.Fatalf("camera looked outside arena entry: %+v", left)
			}
			x := 1256.0
			relayCenter := screenPoint(entry, session.Point{X: relayBounds.X + relayBounds.Width/2, Y: relayBounds.Y + relayBounds.Height/2})
			if relayCenter.X < 1280 || surface.colorAt(x, float64(relayCenter.Y)) != paper {
				t.Fatal("off-screen required relay has no visible edge cue")
			}
			data.Entities[0].X = warning.X + warning.Width/2
			data.World.Markers[len(data.World.Markers)-2].Key = content.StateActive
			surface.paints = nil

			inside, err := renderer.Draw(t.Context(), frameView(t, data), 1280, 720, time.Second, settings.Accessibility{ReducedMotion: true})
			if err != nil {
				t.Fatal(err)
			}

			top := screenPoint(inside, session.Point{X: data.Entities[0].X, Y: warning.Y + warning.Height})
			if inside.Target.X <= entry.Target.X || surface.colorAt(float64(top.X), float64(top.Y+1)) != danger {
				t.Fatalf("camera did not follow inside the arena or lost the active danger outline at %+v", top)
			}
		})
	}
}

func TestControllerReticleStaysOnAimRayAtArenaEntries(t *testing.T) {
	ui := englishInterface(t)
	if len(ui.levels.Bosses) != 2 {
		t.Fatal("expected both authored boss arenas")
	}
	for _, boss := range ui.levels.Bosses {
		t.Run(string(boss.ID), func(t *testing.T) {
			renderer, _, _ := worldDrawingFixture(t, nil)
			level := slices.IndexFunc(ui.levels.Levels, func(doc content.LevelDocument) bool { return doc.Level.ID == boss.Level })
			if level < 0 {
				t.Fatal("missing boss level")
			}
			doc := ui.levels.Levels[level]
			section := slices.IndexFunc(doc.Level.Sections, func(section content.LevelSection) bool { return section.ID == boss.Section })
			entry := slices.IndexFunc(doc.Level.SafeAnchors, func(anchor content.Anchor) bool { return anchor.ID == boss.Anchor })
			if section < 0 || entry < 0 {
				t.Fatal("missing authored arena entry")
			}
			anchor := doc.Level.SafeAnchors[entry]
			data := sectionPictureView(doc, doc.Level.Sections[section])
			data.Entities[0].X, data.Entities[0].Y = anchor.X, anchor.Y
			launch := session.Point{X: anchor.X, Y: anchor.Y + 29}
			data.Aim = session.AimView{Visible: true, Trajectory: []session.Point{launch}}
			access := settings.Accessibility{Shake: settings.ShakeFull}
			var center rl.Vector2
			renderer.graphics.ring = func(point rl.Vector2, radius float32, color rl.Color) {
				if color == rl.White && radius == 8.75 {
					center = point
				}
			}
			var plainOffset input.Point
			for _, test := range []struct {
				tick   uint64
				health int
				rise   float64
				shaken bool
			}{
				{tick: 10, health: 100},
				{tick: 11, health: 99, rise: .5, shaken: true},
			} {
				data.World.Tick, data.Player.Health = test.tick, test.health
				data.Aim.Direction = session.Point{X: -1, Y: test.rise}
				center = rl.Vector2{}

				view, err := renderer.Draw(t.Context(), frameView(t, data), 1600, 1200, 0, access)
				if err != nil {
					t.Fatal(err)
				}

				if !test.shaken {
					plainOffset = view.Offset
				} else if plainOffset == view.Offset {
					t.Fatal("expected damage to shake the world")
				}
				from := screenPoint(view, launch)
				const edge = 17.5 // Room for a complete reticle at 1.25× display scale.
				x := view.X + edge
				y := float64(from.Y) - (float64(from.X)-x)*test.rise
				if !nearPicturePixel(center.X, float32(x)) || !nearPicturePixel(center.Y, float32(y)) {
					t.Errorf("controller reticle at %+v, want (%g, %g) on the displayed aim ray", center, x, y)
				}
			}
		})
	}
}

func TestQuayFirstFrameRigScaleAndInterface(t *testing.T) {
	ui := englishInterface(t)
	data := quayFirstFrame(t, ui)

	frame, err := directedPlan(t.Context(), data, ui.levels, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !frame.proxy || !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.actor == actorSol && item.bounds.Height == 64 && item.bounds.Width == 28
	}) {
		t.Fatal("first frame has no correctly scaled fallback Sol rig")
	}
	if !slices.ContainsFunc(frame.items, func(item directedItem) bool {
		return item.key == "TXT-LANTERN-QUAY-WORKER" && item.actor == actorAdult && item.bounds.Height == 64
	}) {
		t.Fatal("first frame lost the published crate worker")
	}
	left, right, err := ui.hudText(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ui.ActiveLayout(t.Context(), Screen{}, left, right, measuredEnglish)
	if err != nil {
		t.Fatal(err)
	}
	assertReadableRows(t, rows, 24)
	if !strings.Contains(strings.Join(left, " "), "100") {
		t.Fatal("first-frame health missing")
	}
	_, bindings, resources := scheduledPictureFixtures(t, ui.levels)
	renderer, _, draws := interfaceDrawingFixture(t, ui, bindings, resources)
	if err = renderer.drawInterface(t.Context(), frameView(t, data), Camera{}.Viewport(1280, 720)); err != nil {
		t.Fatal(err)
	}
	if count := len(draws[resources.pictures["item-tally-projectile"].ID]); count != 5 {
		t.Fatalf("first-frame HUD drew %d of five filled tally pips", count)
	}
	if !strings.Contains(strings.Join(right, " "), "Hold the terminal to certify Freight") {
		t.Fatal("unaccepted ticket hid the published practical goal")
	}
}
