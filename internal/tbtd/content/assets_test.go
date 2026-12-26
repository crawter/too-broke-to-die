// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var _ interface {
	ResolveAsset(string, PresentationID) (string, bool, bool)
} = (*AssetBindings)(nil)

func visualRequirement() VisualRecord {
	return VisualRecord{
		ID: "ART-FIXTURE", Kind: "prop", Direction: "Synthetic requirement, not production artwork.",
		Bindings: []string{}, States: []string{}, Palette: []string{},
		Technical: VisualTechnical{ExportFormat: "RGBA PNG"},
	}
}

func visualInputs(t *testing.T, records ...VisualRecord) fstest.MapFS {
	t.Helper()
	if records == nil {
		records = []VisualRecord{}
	}
	files := fstest.MapFS{}
	putJSON(t, files, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 1, Records: records})

	return files
}

func TestVisualRegisterEmpty(t *testing.T) {
	files := visualInputs(t)

	assets, err := LoadVisualAssets(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if len(assets.Records(t.Context())) != 0 {
		t.Fatal("empty register synthesized artwork")
	}
	if _, ok := assets.Record("ART-UNKNOWN"); ok {
		t.Fatal("empty inventory contains a record")
	}
	if !errors.Is(assets.RequireFinalMedia(t.Context()), ErrFinalMediaMissing) {
		t.Fatal("empty visual register was treated as delivered artwork")
	}
}

func TestVisualRegisterIsolation(t *testing.T) {
	record := visualRequirement()
	record.States = []string{"idle"}
	record.Animation = &AnimationRequirement{
		PoseCountStatus: "unresolved", PoseRequirements: []string{"fixture pose"}, DurationMode: "event",
		DrawingsPerSecond: 12, Markers: []AnimationMarker{{Event: "completion", Timing: "event"}},
		Sockets: []string{}, SocketPositions: []SocketPosition{}, Layers: []string{}, Interruptions: []string{"state_change"},
	}
	files := visualInputs(t, record)

	assets, err := LoadVisualAssets(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	original, ok := assets.Record("ART-FIXTURE")
	if !ok {
		t.Fatal("authored identity missing")
	}
	changed, ok := assets.Record("ART-FIXTURE")
	if !ok {
		t.Fatal("repeated lookup failed")
	}
	changed.States[0] = "changed"
	changed.Animation.Markers[0].Event = "changed"
	changed.Animation.PoseRequirements[0] = "changed"
	after, _ := assets.Record("ART-FIXTURE")
	if !reflect.DeepEqual(original, after) {
		t.Fatal("lookup aliases catalogue")
	}
	all := assets.Records(t.Context())
	all[0].ID = "changed"
	if assets.Records(t.Context())[0].ID != "ART-FIXTURE" {
		t.Fatal("inventory aliases catalogue")
	}
	if !errors.Is(assets.RequireFinalMedia(t.Context()), ErrFinalMediaMissing) {
		t.Fatal("requirements were treated as delivered media")
	}
}

func TestVisualRegisterInvalid(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*VisualRecord)
	}{
		{name: "identity", mutate: func(record *VisualRecord) { record.ID = "invalid" }},
		{name: "direction", mutate: func(record *VisualRecord) { record.Direction = "" }},
		{name: "export claim", mutate: func(record *VisualRecord) { record.FinalExportPresent = true }},
		{name: "source claim", mutate: func(record *VisualRecord) { record.Technical.SourcePath = "content/source" }},
		{name: "export path", mutate: func(record *VisualRecord) { record.Technical.ExportPath = "content/export" }},
		{name: "palette", mutate: func(record *VisualRecord) {
			record.Kind = "environment"
			record.Palette = []string{"#bad"}
		}},
		{name: "effect", mutate: func(record *VisualRecord) { record.Kind = "effect" }},
		{name: "animation", mutate: func(record *VisualRecord) { record.Animation = &AnimationRequirement{} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			record := visualRequirement()
			test.mutate(&record)
			files := visualInputs(t, record)

			_, err := LoadVisualAssets(t.Context(), files)

			if !ErrInvalid.Has(err) {
				t.Fatalf("invalid visual requirement accepted: %v", err)
			}
		})
	}
}

func TestVisualRegisterStrictDecoding(t *testing.T) {
	for _, data := range []string{
		`{"schema_version":0,"records":[]}`,
		`{"schema_version":1,"records":null}`,
		`{"schema_version":1}`,
		`{"schema_version":1,"records":[],"other":true}`,
		`{"schema_version":1,"schema_version":1,"records":[]}`,
	} {
		t.Run(data, func(t *testing.T) {
			files := fstest.MapFS{"content/catalogue/visuals.json": &fstest.MapFile{Data: []byte(data)}}

			_, err := LoadVisualAssets(t.Context(), files)

			if !ErrInvalid.Has(err) {
				t.Fatalf("malformed register accepted: %v", err)
			}
		})
	}
}

func TestVisualRegisterDuplicate(t *testing.T) {
	files := visualInputs(t, visualRequirement(), visualRequirement())

	_, err := LoadVisualAssets(t.Context(), files)

	if !ErrInvalid.Has(err) {
		t.Fatalf("duplicate identity accepted: %v", err)
	}
}

func TestVisualSocketValidation(t *testing.T) {
	record := visualRequirement()
	record.Animation = &AnimationRequirement{
		PoseCountStatus: "unresolved", PoseRequirements: []string{"fixture pose"}, DurationMode: "event",
		DrawingsPerSecond: 12, Markers: []AnimationMarker{{Event: "completion", Timing: "event"}},
		Sockets: []string{}, SocketPositions: []SocketPosition{}, Layers: []string{}, Interruptions: []string{"state_change"},
	}
	record.Animation.Markers[0].Timing = "ticks"
	record.Animation.TickRate = 120
	record.Animation.MinimumTicks = 1

	err := validateVisualAnimation(record)
	if err != nil {
		t.Fatal(err)
	}

	record.Animation.Markers[0].Tick = 1
	if err := validateVisualAnimation(record); err == nil {
		t.Fatal("marker outside simulation boundary accepted")
	}
}

func TestVisualHandoffGeometry(t *testing.T) {
	record := visualRequirement()
	handoff := ManifestRecord{ID: record.ID, Visual: &record, VisualHandoff: &VisualHandoff{LogicalWidth: 1, LogicalHeight: 1, Pivot: "fixture"}}

	err := validateVisualHandoff(handoff, true)
	if err != nil {
		t.Fatal(err)
	}

	record.Animation = &AnimationRequirement{Sockets: []string{"fixture"}}
	handoff.VisualHandoff.Sockets = []HandoffSocket{{Socket: "fixture", X: math.NaN(), Resolved: true}}
	if err := validateVisualHandoff(handoff, true); err == nil {
		t.Fatal("invalid socket geometry accepted")
	}
}

func putJSON(t *testing.T, files fstest.MapFS, name string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files[name] = &fstest.MapFile{Data: data}
}

func TestCampaignVisualInventory(t *testing.T) {
	inputs := os.DirFS("../../..")
	schedule, err := os.ReadFile("../../../docs/the-last-receipt/asset-schedule.md")
	if err != nil {
		t.Fatal(err)
	}
	type scheduledVisual struct {
		status AssetStatus
		path   string
		size   string
	}
	expected := make(map[string]scheduledVisual)
	for _, line := range strings.Split(string(schedule), "\n") {
		columns := strings.Split(line, "|")
		if len(columns) != 12 {
			continue
		}
		id := strings.TrimSpace(columns[1])
		picture := scheduledVisual{path: strings.TrimSpace(columns[2]), size: strings.TrimSpace(columns[3])}
		switch strings.TrimSpace(columns[6]) {
		case "runtime":
			picture.status = AssetAccepted
		case "reference-only":
			picture.status = AssetReferenceOnly
		default:
			continue
		}
		expected[id] = picture
		info, err := fs.Stat(inputs, picture.path)
		if err != nil {
			t.Errorf("%s: scheduled picture %s: %v", id, picture.path, err)
		} else if !info.Mode().IsRegular() || info.Size() == 0 {
			t.Errorf("%s: scheduled picture %s is not a nonempty regular file", id, picture.path)
		}
	}

	manifest := campaignManifestForTest(t)

	var visuals []ManifestRecord
	for _, record := range manifest.Records {
		if record.Visual != nil {
			visuals = append(visuals, record)
		}
	}
	for _, record := range visuals {
		want, exists := expected[record.ID]
		if !exists || record.Kind != "visual" || record.Status != want.status {
			t.Fatalf("incorrect or unscheduled picture %s (%s)", record.ID, record.Status)
		}
		delete(expected, record.ID)
		if want.status == AssetAccepted {
			if !record.Final || record.File == nil || record.ExportPath != want.path || record.Measurements == nil || len(visualKeys(*record.Visual)) == 0 || record.Inspection != nil {
				t.Errorf("incomplete delivery for %s", record.ID)
			}
			if handoff := record.VisualHandoff; handoff == nil || fmt.Sprintf("%d×%d", handoff.LogicalWidth, handoff.LogicalHeight) != want.size {
				t.Errorf("%s: delivered envelope does not match scheduled %s", record.ID, want.size)
			}
		} else if record.Final || record.File != nil || record.ExportPath != "" || record.Measurements != nil || record.Inspection != nil || len(record.Bindings) != 0 || len(visualKeys(*record.Visual)) != 0 {
			t.Errorf("reference image entered runtime inventory: %s", record.ID)
		}
	}
	if len(expected) != 0 {
		t.Errorf("scheduled pictures missing from manifest: %v", expected)
	}
	if err := ValidateManifest(t.Context(), inputs, manifest, VerifyDevelopmentProxy); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManifest(t.Context(), inputs, manifest, VerifyRelease); !errors.Is(err, ErrFinalMediaMissing) {
		t.Fatalf("proxy inventory must not qualify for release: %v", err)
	}
}

func TestCampaignSceneAssetResolution(t *testing.T) {
	manifest := campaignManifestForTest(t)
	table, err := NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		group      string
		backdrop   string
		terrain    string
		actorKey   PresentationID
		actorImage string
	}{
		{group: "level-lantern-quay", backdrop: "bg-quay-back", terrain: "terrain-quay", actorKey: "ART-OBJECT-WORKER", actorImage: "char-quay-worker"},
		{group: "level-brass-stairs", backdrop: "bg-stairs-back", terrain: "terrain-stairs", actorKey: "ART-OBJECT-ROOK-CORE", actorImage: "char-rook-core"},
		{group: "level-tally-loft", backdrop: "bg-loft-back", terrain: "terrain-loft", actorKey: "ART-OBJECT-WREN", actorImage: "char-wren-sheet"},
		{group: "level-pier-nine", backdrop: "bg-pier-back", terrain: "terrain-pier", actorKey: "ART-OBJECT-ANSEL-CORE", actorImage: "char-ansel-core"},
		{group: "level-counting-house-gate", backdrop: "bg-counting-house-gate-back", terrain: "terrain-stairs", actorKey: "ART-OBJECT-ANSEL-DOWN", actorImage: "char-ansel-down"},
		{group: "level-suture-annex", backdrop: "bg-annex-ward-back", terrain: "terrain-hall", actorKey: "ART-OBJECT-THESSALY", actorImage: "char-thessaly-sheet"},
		{group: "level-drowned-pumps", backdrop: "bg-pumps-back", terrain: "terrain-pier", actorKey: "ART-OBJECT-WREN", actorImage: "char-wren-sheet"},
		{group: "level-counting-house-hall", backdrop: "bg-hall-back", terrain: "terrain-hall", actorKey: "ART-OBJECT-HALE", actorImage: "char-hale-sheet"},
		{group: "level-vault", backdrop: "bg-vault-back", terrain: "terrain-hall", actorKey: "ART-OBJECT-CLERK", actorImage: "char-hall-clerk"},
		{group: "level-closing-seal", backdrop: "bg-closing-seal-back", terrain: "terrain-hall", actorKey: "ART-OBJECT-INTERLOCK-HOUSING", actorImage: "item-seal-panel"},
	} {
		t.Run(test.group, func(t *testing.T) {
			floor := AssetTerrain
			if test.terrain == "terrain-hall" {
				floor = "ART-WORLD-HALL-TERRAIN"
			}
			for _, binding := range []struct {
				key PresentationID
				id  string
			}{{key: "ART-WORLD-BACKDROP", id: test.backdrop}, {key: floor, id: test.terrain}, {key: test.actorKey, id: test.actorImage}, {key: "ART-OBJECT-SOL-CORE", id: "char-sol-core"}} {
				id, proxy, ok := table.ResolveAsset(test.group, binding.key)

				if !ok || proxy || id != binding.id {
					t.Errorf("%s resolved to (%q, %v, %v), want delivered %s", binding.key, id, proxy, ok, binding.id)
				}
			}
		})
	}
	for _, test := range []struct {
		id    string
		group string
	}{
		{id: "bg-quay-back", group: "shared"},
		{id: "item-offering-niche", group: "level-brass-stairs"},
		{id: "item-rail-cart", group: "level-brass-stairs"},
		{id: "bg-stairs-back", group: "level-brass-stairs"},
		{id: "bg-hall-back", group: "level-counting-house-hall"},
		{id: "terrain-hall", group: "shared"},
		{id: "char-sol-core", group: "shared"},
		{id: "prop-counter", group: "shared"},
	} {
		if record := manifestEntry(t, manifest, test.id); record.LoadGroup != test.group {
			t.Errorf("%s load group = %s, want %s", test.id, record.LoadGroup, test.group)
		}
	}
}

func TestMediaBindingLoadGroups(t *testing.T) {
	files := manifestFS()
	cue := AudioRequirement{EventOwner: "fixture", Direction: "fixture", Variations: 1, SourceFormat: "PCM WAV", RuntimeFormat: "PCM WAV", Channels: "mono", SampleRate: 48000, TargetLoudness: "fixture", Transition: "fixture", Tail: "fixture"}
	putJSON(t, files.files, "content/catalogue/audio.json", mediaRegister{SchemaVersion: 1, Records: []ManifestRecord{
		{ID: "SFX-LOCAL", Kind: "effect", Bindings: []string{"vault"}, LoadGroup: "shared", Format: "PCM WAV", Status: AssetProxy, Audio: &cue},
		{ID: "SFX-REUSED", Kind: "effect", Bindings: []string{"vault", "pier-nine"}, LoadGroup: "level-vault", Format: "PCM WAV", Status: AssetProxy, Audio: &cue},
		{ID: "SFX-GLOBAL", Kind: "effect", Bindings: []string{"shared", "vault"}, LoadGroup: "level-vault", Format: "PCM WAV", Status: AssetProxy, Audio: &cue},
	}})
	putJSON(t, files.files, "content/catalogue/fonts.json", mediaRegister{SchemaVersion: 1, Records: []ManifestRecord{
		{ID: "FONT-FIXTURE", Kind: "font", Bindings: []string{"vault"}, LoadGroup: "level-vault", Format: "sfnt", Status: AssetProxy, Font: &FontRequirement{Family: "fixture", Weight: "Regular", SizesPX: []int{24}}},
	}})

	manifest, err := GenerateManifest(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if record := manifestEntry(t, manifest, "SFX-LOCAL"); record.LoadGroup != "level-vault" {
		t.Fatalf("single-level cue did not derive its scope: %s", record.LoadGroup)
	}
	for _, id := range []string{"SFX-REUSED", "SFX-GLOBAL", "FONT-FIXTURE"} {
		if record := manifestEntry(t, manifest, id); record.LoadGroup != "shared" {
			t.Errorf("reused or global media %s is not shared: %s", id, record.LoadGroup)
		}
	}
}

func TestAssetTransformedStatesAndDisclosure(t *testing.T) {
	manifest := campaignManifestForTest(t)
	table, err := NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		group string
		keys  []PresentationID
		id    string
	}{
		{group: "shared", keys: []PresentationID{"ART-OBJECT-SOL-ARM", "ART-OBJECT-SOL-ARM-REGROWN", "ART-OBJECT-SOL-ARM-LOOSE"}, id: "char-sol-arm-tarnished"},
		{group: "shared", keys: []PresentationID{"ART-OBJECT-SOL-LEG", "ART-OBJECT-SOL-LEG-REGROWN", "ART-OBJECT-SOL-LEG-LOOSE"}, id: "char-sol-leg-tarnished"},
		{group: "level-lantern-quay", keys: []PresentationID{"ART-OBJECT-TOLL-CLOSED", "ART-OBJECT-TOLL-OPEN"}, id: "item-gate-toll"},
		{group: "level-brass-stairs", keys: []PresentationID{AssetBackdrop}, id: "bg-stairs-back"},
		{group: "level-counting-house-gate", keys: []PresentationID{AssetBackdrop}, id: "bg-counting-house-gate-back"},
		{group: "level-closing-seal", keys: []PresentationID{AssetBackdrop}, id: "bg-closing-seal-back"},
		{group: "level-brass-stairs", keys: []PresentationID{"ART-OBJECT-RECEIVER", "ART-OBJECT-RECEIVER-HELD"}, id: "item-offering-niche"},
		{group: "level-brass-stairs", keys: []PresentationID{"ART-OBJECT-CART", "ART-OBJECT-CART-RELEASED"}, id: "item-rail-cart"},
		{group: "level-pier-nine", keys: []PresentationID{"ART-OBJECT-SERVICE-GATE-CLOSED", "ART-OBJECT-SERVICE-GATE-OPEN"}, id: "item-gate-service-pier"},
		{group: "level-counting-house-gate", keys: []PresentationID{"ART-OBJECT-ROOK-CORE", "ART-OBJECT-ROOK-WINDED"}, id: "char-rook-core"},
		{group: "level-closing-seal", keys: []PresentationID{"ART-OBJECT-INTERLOCK-ARM", "ART-OBJECT-INTERLOCK-ARM-STOPPED"}, id: "item-interlock-arm"},
		{group: "level-lantern-quay", keys: []PresentationID{"ART-OBJECT-CONSOLE-IDLE", "ART-OBJECT-CONSOLE-HOLD"}, id: "item-console-registry"},
		{group: "level-closing-seal", keys: []PresentationID{"ART-OBJECT-CERTIFICATION-TERMINAL", "TXT-CLOSING-SEAL-TERMINAL"}, id: "item-terminal-seal"},
	} {
		for _, key := range test.keys {
			id, proxy, ok := table.ResolveAsset(test.group, key)

			if !ok || proxy || id != test.id {
				t.Errorf("%s/%s = (%q, %v, %v), want delivered %s", test.group, key, id, proxy, ok, test.id)
			}
		}
	}
	for _, test := range []struct {
		key PresentationID
		id  string
	}{
		{key: "ART-OBJECT-HISTORICAL-GATE-CLOSED", id: "item-gate-pier"},
		{key: "ART-OBJECT-LOG-PLATE", id: "clue-lock-plate-insert"},
		{key: "ART-OBJECT-EMERGENCY-HOUSING-EMPTY", id: "prop-emergency-release"},
	} {
		id, _, ok := table.ResolveAsset("level-pier-nine", test.key)
		if !ok || id != test.id {
			t.Errorf("historical evidence confused with the grille: %s = %s", test.key, id)
		}
	}
	for _, test := range []struct {
		group string
		key   PresentationID
	}{
		{group: "unknown", key: "ART-OBJECT-SOL-CORE"},
		{group: "", key: "ART-OBJECT-SOL-CORE"},
		{group: "level-vault", key: ""},
		{group: "level-vault", key: "char-sol-core"},
		{group: "level-pier-nine", key: "ART-OBJECT-HISTORICAL-GATE-OPEN"},
		{group: "level-pier-nine", key: "ART-OBJECT-KNOCK-SOURCE"},
		{group: "level-tally-loft", key: "TXT-STATE-FOLLOWING"},
		{group: "shared", key: "ART-WORLD-BACKDROP"},
		{group: "level-vault", key: "ART-DOCUMENT-DECLARATION"},
		{group: "level-lantern-quay", key: "TXT-LANTERN-QUAY-STRAP"},
		{group: "level-pier-nine", key: PresentationID(StateRefuge)},
		{group: "level-counting-house-gate", key: PresentationID(StateRefuge)},
	} {
		id, proxy, ok := table.ResolveAsset(test.group, test.key)
		if id != "" || proxy || ok {
			t.Errorf("unknown or prohibited binding resolved: %s/%s = (%q, %v, %v)", test.group, test.key, id, proxy, ok)
		}
	}
	for _, empty := range []*AssetBindings{nil, {}} {
		if id, proxy, ok := empty.ResolveAsset("shared", "ART-OBJECT-SOL-CORE"); id != "" || proxy || ok {
			t.Fatal("nil or zero resolver returned an asset")
		}
	}
}

func TestVisualInventoryRejectsMissingBindings(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func([]VisualRecord) []VisualRecord
	}{
		{name: "missing image", mutate: func(records []VisualRecord) []VisualRecord { return records[1:] }},
		{name: "duplicate image", mutate: func(records []VisualRecord) []VisualRecord { records[1] = records[0]; return records }},
		{name: "required key", mutate: func(records []VisualRecord) []VisualRecord {
			for i := range records {
				if records[i].ID == "char-sol-arm-tarnished" {
					records[i].Keys = []PresentationID{"ART-OBJECT-SOL-ARM-REGROWN"}
				}
			}
			return records
		}},
		{name: "empty keys", mutate: func(records []VisualRecord) []VisualRecord { records[0].Keys = nil; return records }},
		{name: "unknown state", mutate: func(records []VisualRecord) []VisualRecord {
			for i := range records {
				if records[i].Status == AssetProxy {
					records[i].Keys = append(records[i].Keys, "TXT-STATE-UNAUTHORED")
					break
				}
			}
			return records
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			inputs := isolatedManifestInputs(t)
			assets, err := LoadVisualAssets(t.Context(), inputs)
			if err != nil {
				t.Fatal(err)
			}
			records := test.mutate(assets.Records(t.Context()))
			putJSON(t, inputs, "content/catalogue/visuals.json", visualRegister{SchemaVersion: 2, Records: records})

			_, err = GenerateManifest(t.Context(), inputs)

			if !ErrInvalid.Has(err) {
				t.Fatalf("invalid inventory accepted: %v", err)
			}
		})
	}
}

func TestVisualInventoryRejectsMissingSceneKeys(t *testing.T) {
	const registerPath = "content/catalogue/visuals.json"
	inputs := isolatedManifestInputs(t)
	for _, test := range []struct {
		level LocationID
		image string
		key   PresentationID
	}{
		{level: LevelLanternQuay, image: "char-sol-arm-tarnished", key: "ART-OBJECT-SOL-ARM"},
		{level: LevelLanternQuay, image: "item-gate-toll", key: "ART-OBJECT-TOLL-OPEN"},
		{level: LevelBrassStairs, image: "item-offering-niche", key: "ART-OBJECT-RECEIVER"},
		{level: LevelBrassStairs, image: "item-offering-niche", key: "ART-OBJECT-RECEIVER-HELD"},
		{level: LevelTallyLoft, image: "item-target-marked", key: "TXT-TALLY-LOFT-TARGET"},
		{level: LevelPierNine, image: "item-gate-pier", key: "ART-OBJECT-HISTORICAL-GATE-CLOSED"},
		{level: LevelCountingHouseGate, image: "terrain-hall", key: "ART-WORLD-HALL-TERRAIN"},
		{level: LevelCountingHouseGate, image: "char-rook-core", key: "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"},
		{level: LevelSutureAnnex, image: "char-annex-nurse", key: "ART-OBJECT-NURSE"},
		{level: LevelDrownedPumps, image: "char-quay-worker", key: "TXT-DROWNED-PUMPS-OPERATOR"},
		{level: LevelCountingHouseHall, image: "char-hale-sheet", key: "TXT-HALL-HALE"},
		{level: LevelVault, image: "item-archive-reader", key: "ART-OBJECT-ARCHIVE-READER"},
		{level: LevelClosingSeal, image: "item-interlock-arm", key: "ART-OBJECT-INTERLOCK-ARM-STOPPED"},
	} {
		t.Run(string(test.level)+"/"+string(test.key), func(t *testing.T) {
			var register visualRegister
			if err := json.Unmarshal(inputs[registerPath].Data, &register); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(register.Records, func(record VisualRecord) bool { return record.ID == test.image })
			if i < 0 || !slices.Contains(visualKeys(register.Records[i]), test.key) {
				t.Fatalf("fixture does not bind %s on %s", test.key, test.image)
			}
			record := &register.Records[i]
			record.Keys = slices.DeleteFunc(record.Keys, func(key PresentationID) bool { return key == test.key })
			record.ScopedKeys = slices.DeleteFunc(record.ScopedKeys, func(key visualScopedKey) bool { return key.Key == test.key })
			files := overlayFS{base: inputs, files: fstest.MapFS{}}
			putJSON(t, files.files, registerPath, register)

			_, err := GenerateManifest(t.Context(), files)

			want := fmt.Sprintf("required visual binding is absent: %s/%s", test.level, test.key)
			if !ErrInvalid.Has(err) || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected missing scene binding %q, got %v", want, err)
			}
		})
	}
}

func TestAssetBindingsRejectAmbiguity(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Manifest)
	}{
		{name: "duplicate identity", mutate: func(manifest *Manifest) { manifest.Records = append(manifest.Records, manifest.Records[0]) }},
		{name: "unbound runtime", mutate: func(manifest *Manifest) { manifest.Records[0].Visual.Keys = nil }},
		{name: "duplicate scope", mutate: func(manifest *Manifest) {
			manifest.Records[0].Bindings = append(manifest.Records[0].Bindings, manifest.Records[0].Bindings[0])
		}},
		{name: "unknown scope", mutate: func(manifest *Manifest) { manifest.Records[0].Bindings = []string{"unregistered-level"} }},
		{name: "wrong group", mutate: func(manifest *Manifest) { manifest.Records[0].LoadGroup = "shared" }},
		{name: "duplicate key", mutate: func(manifest *Manifest) {
			manifest.Records[0].Visual.Keys = append(manifest.Records[0].Visual.Keys, manifest.Records[0].Visual.Keys[0])
		}},
		{name: "invalid key", mutate: func(manifest *Manifest) { manifest.Records[0].Visual.Keys = []PresentationID{"bg-quay-back"} }},
		{name: "two images for one key", mutate: func(manifest *Manifest) {
			record := manifest.Records[0]
			record.ID = "fixture-second-image"
			visual := copyVisual(*record.Visual)
			visual.ID = record.ID
			record.Visual = &visual
			manifest.Records = append(manifest.Records, record)
		}},
		{name: "shared fallback shadowed by scoped key", mutate: func(manifest *Manifest) {
			record := &manifest.Records[0]
			record.Visual.ScopedKeys = []visualScopedKey{{Scope: record.Bindings[0], Key: "ART-OBJECT-SOL-CORE"}}
		}},
		{name: "scoped key outside asset scopes", mutate: func(manifest *Manifest) {
			manifest.Records[0].Visual.ScopedKeys = []visualScopedKey{{Scope: "closing-seal", Key: "ART-OBJECT-FIXTURE"}}
		}},
		{name: "reference promoted", mutate: func(manifest *Manifest) {
			for i := range manifest.Records {
				if manifest.Records[i].ID == "char-sol-sheet" {
					manifest.Records[i].Status = AssetProxy
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			manifest := generated(t, isolatedManifestInputs(t))
			manifest.Records = slices.DeleteFunc(manifest.Records, func(record ManifestRecord) bool { return record.Visual == nil })
			test.mutate(manifest)

			_, err := NewAssetBindings(t.Context(), manifest)

			if !ErrInvalid.Has(err) {
				t.Fatalf("invalid binding table accepted: %v", err)
			}
		})
	}
}

func TestScopedOnlyAssetBinding(t *testing.T) {
	visual := VisualRecord{ID: "fixture-scoped-image", Status: AssetProxy, ScopedKeys: []visualScopedKey{{Scope: "vault", Key: "ART-OBJECT-FIXTURE"}}}
	manifest := &Manifest{Records: []ManifestRecord{{ID: visual.ID, Status: AssetProxy, Bindings: []string{"vault"}, LoadGroup: "level-vault", Visual: &visual}}}

	table, err := NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}

	if id, proxy, ok := table.ResolveAsset("level-vault", "ART-OBJECT-FIXTURE"); !ok || !proxy || id != "fixture-scoped-image" {
		t.Fatalf("scoped-only binding did not resolve: (%q, %v, %v)", id, proxy, ok)
	}
	if id, proxy, ok := table.ResolveAsset("level-pier-nine", "ART-OBJECT-FIXTURE"); ok || proxy || id != "" {
		t.Fatalf("scoped binding escaped its level: (%q, %v, %v)", id, proxy, ok)
	}
	manifest.Records[0].Bindings = []string{"vault", "vault"}
	if _, err := NewAssetBindings(t.Context(), manifest); !ErrInvalid.Has(err) {
		t.Fatalf("duplicate scope with only scoped keys accepted: %v", err)
	}
}

func TestAssetCompositionValidation(t *testing.T) {
	for _, test := range []struct {
		name      string
		rigKeys   []PresentationID
		hookKeys  []PresentationID
		hookScope string
		valid     bool
	}{
		{name: "both parts", rigKeys: []PresentationID{"ART-OBJECT-ROOK-WINDED"}, hookKeys: []PresentationID{"ART-OBJECT-ROOK-HOOK-RESTING"}, hookScope: "counting-house-gate", valid: true},
		{name: "missing rig", rigKeys: []PresentationID{"ART-OBJECT-OTHER"}, hookKeys: []PresentationID{"ART-OBJECT-ROOK-HOOK-RESTING"}, hookScope: "counting-house-gate", valid: false},
		{name: "missing hook", rigKeys: []PresentationID{"ART-OBJECT-ROOK-WINDED"}, hookKeys: []PresentationID{"ART-OBJECT-OTHER"}, hookScope: "counting-house-gate", valid: false},
		{name: "hook outside scope", rigKeys: []PresentationID{"ART-OBJECT-ROOK-WINDED"}, hookKeys: []PresentationID{"ART-OBJECT-ROOK-HOOK-RESTING"}, hookScope: "pier-nine", valid: false},
		{name: "wrong primary", rigKeys: []PresentationID{"ART-OBJECT-OTHER"}, hookKeys: []PresentationID{"ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING"}, hookScope: "counting-house-gate", valid: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			rig := VisualRecord{
				ID: "fixture-rig", Status: AssetProxy, Keys: test.rigKeys,
				ScopedKeys: []visualScopedKey{{Scope: "counting-house-gate", Key: "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"}},
			}
			hook := VisualRecord{ID: "fixture-hook", Status: AssetProxy, Keys: test.hookKeys}
			manifest := &Manifest{Records: []ManifestRecord{
				{ID: rig.ID, Status: AssetProxy, Bindings: []string{"counting-house-gate"}, LoadGroup: "level-counting-house-gate", Visual: &rig},
				{ID: hook.ID, Status: AssetProxy, Bindings: []string{test.hookScope}, LoadGroup: "level-" + test.hookScope, Visual: &hook},
			}}

			_, err := NewAssetBindings(t.Context(), manifest)

			if test.valid {
				if err != nil {
					t.Fatal(err)
				}
			} else if !ErrInvalid.Has(err) {
				t.Fatalf("invalid composition accepted: %v", err)
			}
		})
	}
}

func TestAssetCompositionIsolation(t *testing.T) {
	manifest := generated(t, isolatedManifestInputs(t))

	table, err := NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	parts := table.ResolveAssetParts("level-counting-house-gate", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED")

	if !slices.Equal(parts, []PresentationID{"ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING"}) {
		t.Fatalf("composition omitted its independently bound art: %v", parts)
	}
	parts[0] = "ART-OBJECT-RETURNED"
	if got := table.ResolveAssetParts("level-counting-house-gate", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"); !slices.Equal(got, []PresentationID{"ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING"}) {
		t.Fatalf("lookup exposed table storage: %v", got)
	}
	for _, bindings := range []*AssetBindings{nil, {}, table} {
		if got := bindings.ResolveAssetParts("unknown", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"); len(got) != 0 {
			t.Fatalf("unknown group acquired a composition: %v", got)
		}
		if got := bindings.ResolveAssetParts("level-pier-nine", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"); len(got) != 0 {
			t.Fatalf("scoped composition escaped its level: %v", got)
		}
	}
}

func TestVisualScopedKeyRejectsCompositionField(t *testing.T) {
	inputs := fstest.MapFS{
		"content/catalogue/visuals.json": {Data: []byte(`{"schema_version":1,"records":[{"ID":"ART-FIXTURE","Kind":"prop","Direction":"Synthetic visual.","ScopedKeys":[{"scope":"counting-house-gate","key":"TXT-COUNTING-HOUSE-GATE-ROOK-WINDED","parts":["ART-OBJECT-ROOK-WINDED","ART-OBJECT-ROOK-HOOK-RESTING"]}]}]}`)},
	}

	_, err := LoadVisualAssets(t.Context(), inputs)

	if !ErrInvalid.Has(err) {
		t.Fatalf("serialized composition changed the visual schema: %v", err)
	}
}

func TestAcceptedAssetLookupSnapshotsDelivery(t *testing.T) {
	_, manifest, _ := finalManifestFixture(t)
	for i := range manifest.Records {
		record := &manifest.Records[i]
		if record.ID == "ART-FIXTURE" {
			record.Bindings = []string{"vault"}
			record.LoadGroup = "level-vault"
			record.Visual.Bindings = []string{"vault"}
			record.Visual.Keys = []PresentationID{"ART-OBJECT-FIXTURE"}
		}
	}

	table, err := NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}

	for i := range manifest.Records {
		manifest.Records[i].Status = AssetRejected
		if manifest.Records[i].Visual != nil {
			manifest.Records[i].Visual.Keys[0] = "ART-OBJECT-MUTATED"
		}
	}
	for range 3 {
		id, proxy, ok := table.ResolveAsset("level-vault", "ART-OBJECT-FIXTURE")
		if !ok || proxy || id != "ART-FIXTURE" {
			t.Fatalf("accepted fixture lookup changed with caller metadata: (%q, %v, %v)", id, proxy, ok)
		}
	}
}

func TestAcceptedVisualDeliveryValidation(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*ManifestRecord, fstest.MapFS)
	}{
		{name: "missing dimensions", mutate: func(record *ManifestRecord, _ fstest.MapFS) { record.Measurements = nil }},
		{name: "forged dimensions", mutate: func(record *ManifestRecord, _ fstest.MapFS) { record.Measurements.Width++ }},
		{name: "missing export", mutate: func(record *ManifestRecord, files fstest.MapFS) { delete(files, record.ExportPath) }},
		{name: "invalid export", mutate: func(record *ManifestRecord, files fstest.MapFS) { files[record.ExportPath].Data = []byte("not a PNG") }},
		{name: "truncated PNG with matching metadata", mutate: func(record *ManifestRecord, files fstest.MapFS) {
			data := files[record.ExportPath].Data
			data = bytes.Clone(data[:len(data)-1])
			files[record.ExportPath].Data = data
			sum := sha256.Sum256(data)
			record.File = &FileMetadata{Path: record.ExportPath, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
		}},
		{name: "wrong digest", mutate: func(record *ManifestRecord, _ fstest.MapFS) { record.File.SHA256 = strings.Repeat("0", 64) }},
		{name: "wrong size", mutate: func(record *ManifestRecord, _ fstest.MapFS) { record.File.Size++ }},
		{name: "wrong path", mutate: func(record *ManifestRecord, _ fstest.MapFS) { record.File.Path = "content/fixture/other" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, manifest, _ := finalManifestFixture(t)
			for i := range manifest.Records {
				if manifest.Records[i].ID == "ART-FIXTURE" {
					test.mutate(&manifest.Records[i], files.files)
				}
			}

			err := validateManifest(t.Context(), files, manifest, false, nil)

			if err == nil {
				t.Fatal("accepted fixture bypassed technical validation")
			}
		})
	}
}

func TestVisualProxyCannotClaimDelivery(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*ManifestRecord)
	}{
		{name: "source", mutate: func(record *ManifestRecord) { record.SourcePath = "content/claim" }},
		{name: "measurements", mutate: func(record *ManifestRecord) { record.Measurements = &ImageMeasurements{Width: 1, Height: 1} }},
		{name: "geometry", mutate: func(record *ManifestRecord) { record.VisualHandoff = &VisualHandoff{LogicalWidth: 1} }},
		{name: "inspection", mutate: func(record *ManifestRecord) { record.Inspection = &VisualInspection{Result: InspectionPass} }},
		{name: "model", mutate: func(record *ManifestRecord) { record.Provenance = &Provenance{Model: "claim"} }},
		{name: "prompt", mutate: func(record *ManifestRecord) { record.Provenance = &Provenance{Prompt: "claim"} }},
		{name: "reference", mutate: func(record *ManifestRecord) {
			record.Provenance = &Provenance{ReferenceIDs: []string{"char-sol-sheet"}}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			record := ManifestRecord{ID: "fixture-proxy", Status: AssetProxy}
			test.mutate(&record)

			err := record.ValidateStatus(VerifyDevelopmentProxy)

			if !ErrInvalid.Has(err) {
				t.Fatalf("proxy claims accepted delivery: %v", err)
			}
		})
	}
}

func TestVisualProvenanceHandoff(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	fixtures, _, rights := finalManifestFixture(t)
	for name, file := range fixtures.files {
		if strings.HasPrefix(name, "content/fixture/") || name == "licenses/fixture.txt" {
			inputs[name] = file
		}
	}
	var handoff provenanceSource
	handoff.SchemaVersion = 1
	handoff.ReviewPolicy = "Synthetic acceptance fixture, not delivered artwork or human approval."
	for _, entry := range rights.Sources {
		if entry.AssetID == "ART-FIXTURE" {
			entry.AssetID = "char-sol-core"
			handoff.Sources = append(handoff.Sources, entry)
		}
	}
	for _, delivery := range rights.Deliveries {
		if delivery.AssetID == "ART-FIXTURE" {
			delivery.AssetID = "char-sol-core"
			handoff.Deliveries = append(handoff.Deliveries, delivery)
		}
	}
	putJSON(t, inputs, "content/catalogue/provenance.json", handoff)

	manifest, err := GenerateManifest(t.Context(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	table, err := NewAssetBindings(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}

	record := manifestEntry(t, manifest, "char-sol-core")
	if record.Status != AssetAccepted || !record.Final || record.File == nil || record.File.Size <= 0 || len(record.File.SHA256) != 64 || record.Measurements == nil || record.Measurements.Width != 1 || record.Measurements.Height != 1 || record.Inspection == nil || record.Inspection.Result != InspectionPass {
		t.Fatalf("handoff did not retain measured fixture acceptance: %+v", record)
	}
	if id, proxy, ok := table.ResolveAsset("level-lantern-quay", "ART-OBJECT-SOL-CORE"); !ok || proxy || id != "char-sol-core" {
		t.Fatalf("accepted handoff not published to lookup: (%q, %v, %v)", id, proxy, ok)
	}
	handoff.Deliveries[0].Inspection = append(handoff.Deliveries[0].Inspection, handoff.Deliveries[0].Inspection[0])
	putJSON(t, inputs, "content/catalogue/provenance.json", handoff)
	if _, err := GenerateManifest(t.Context(), inputs); !ErrInvalid.Has(err) {
		t.Fatalf("ambiguous inspection handoff accepted: %v", err)
	}
}

func TestVisualInventoryVerificationIsReadOnly(t *testing.T) {
	inputs := isolatedManifestInputs(t)
	manifest := generated(t, inputs)
	data, err := ManifestBytes(t.Context(), manifest)
	if err != nil {
		t.Fatal(err)
	}
	stale := append(bytes.Clone(data), '\n')
	inputs["content/manifest.json"] = &fstest.MapFile{Data: bytes.Clone(stale), Mode: 0444}
	before := make(map[string][]byte, len(inputs))
	for name, file := range inputs {
		before[name] = bytes.Clone(file.Data)
	}

	err = VerifyManifest(t.Context(), inputs, stale, VerifyDevelopmentProxy)

	if !ErrInvalid.Has(err) {
		t.Fatalf("stale visual manifest accepted: %v", err)
	}
	for name, data := range before {
		if !bytes.Equal(data, inputs[name].Data) {
			t.Errorf("verification rewrote %s", name)
		}
	}
}
