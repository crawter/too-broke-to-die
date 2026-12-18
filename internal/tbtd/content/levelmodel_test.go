// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const levelModelJSON = `{
  "schema_version":1,
  "level":{
    "id":"pier-nine","order":4,"name":"TXT-PIER-NINE-NAME",
    "goal":"TXT-OBJECTIVE-GUIDE-PASSAGE","load_group":"level-pier-nine",
    "prerequisites":[{"kind":"checkpoint","id":"cp-tally-loft-exit"}],
    "sections":[{
      "id":"pier-nine-grille","name":"TXT-PIER-NINE-GRILLE","risk":"TXT-PIER-NINE-TIDE",
      "geometry":{
        "bounds":{"x":0,"y":0,"width":900,"height":600},
        "floor":{"x":0,"y":-20,"width":900,"height":20},
        "solids":[{"x":50,"y":0,"width":20,"height":40}],
        "one_way":[{"x":100,"y":80,"width":80,"height":10}],
        "lethal":[{"x":200,"y":-100,"width":80,"height":50}],
        "hazards":[{
          "Bounds":{"x":200,"y":0,"width":80,"height":100},
          "Waiting":{"x":150,"y":0,"width":40,"height":100},
          "WarningMS":700,"ActiveMS":800,"InactiveMS":1600,"OffsetMS":100,"Lethal":true
        }],
        "features":[{"id":"plate-gap","x":300,"y":40,"width":80,"height":20}],
        "colliders":[{"id":"grille","kind":"gate","bounds":{"x":400,"y":0,"width":20,"height":100}}],
        "routes":[{"feature":"plate-gap","action":"throw","recovery":"pier-nine-safe"}]
      },
      "placements":[{"actor":"ansel","position":{"x":100,"y":0},"state":"waiting"}],
      "gates":[{"object":"toll","bounds":{"x":800,"y":0,"width":20,"height":100},"prerequisites":[{"kind":"receipt","id":"t-passage-pier"}]}],
      "recovery":[{"anchor":"pier-nine-safe","bounds":{"x":0,"y":0,"width":100,"height":100},"methods":["retrieve","regenerate","reset"]}]
    }],
    "objects":[{"id":"plate","section":"pier-nine-grille","role":"PLATE","position":{"x":300,"y":40},"bounds":{"x":300,"y":40,"width":80,"height":20},"presentation":"TXT-PIER-NINE-PLATE","state":"TXT-STATE-PROTECTED"}],
    "safe_anchors":[{"id":"pier-nine-safe","encounter":"pier-nine-grille","x":20,"y":0}],
    "links":[{"from":"pier-nine-gate","to":"pier-nine-grille","region":{"x":850,"y":0,"width":40,"height":80},"anchor":"pier-nine-safe","prerequisites":[]}],
    "task_ids":["t-passage-pier"],
    "exit":{"section":"pier-nine-grille","region":{"x":850,"y":0,"width":40,"height":80},"interaction":"exit-sign","next_level":"counting-house-gate","next_anchor":"counting-house-gate-entry","checkpoint":"cp-pier-nine-exit","prerequisites":[{"kind":"receipt","id":"t-passage-pier"}],"observations":["o-pier-nine-evidence"]}
  },
  "tasks":[{
    "id":"t-passage-pier","kind":"ordinary","family":"RES","section":"pier-nine-grille","anchor":"pier-nine-safe",
    "title":"TXT-PIER-NINE-PASSAGE","objective":"TXT-OBJECTIVE-GUIDE-PASSAGE",
    "bindings":[{"role":"PLATE","object":"plate"},{"role":"ACTOR","object":"ansel"},{"role":"GATE","object":"grille"},{"role":"LATCH","object":"latch"},{"role":"REFUGE","object":"refuge"}],
    "prerequisites":[],"evidence":"passage","receipt_key":"t-passage-pier","receipt_text":"TXT-PIER-NINE-RECEIPT",
    "following":{"actor":"ansel","gate":"grille","latch":"latch","refuge":"refuge"}
  }],
  "observations":[{"id":"o-pier-nine-evidence","key":"o-pier-nine-evidence","section":"pier-nine-gate","title":"TXT-PIER-NINE-EVIDENCE","evidence":["k07","k08"],"scenes":["pier-nine-log"],"prerequisites":[]}],
  "scenes":[{
    "id":"pier-nine-log","trigger":{"kind":"interaction-completed","section":"pier-nine-gate","object":"log-plate"},"observation":"o-pier-nine-evidence",
    "units":[
      {"id":"ansel-line","kind":"dialogue","text":"DLG-PIER-NINE-ANSEL-01","speaker":"CHR-ANSEL"},
      {"id":"release-log","kind":"document","text":"TXT-PIER-NINE-LOG"},
      {"id":"knock","kind":"caption","text":"CAP-PIER-NINE-KNOCK","perceiver":"CHR-SOL"},
      {"id":"perceived-knock","kind":"evidence","text":"TXT-PIER-NINE-K07","evidence":"k07"},
      {"id":"log-times","kind":"evidence","text":"TXT-PIER-NINE-K08","evidence":"k08"}
    ]
  }]
}`

func TestLevelModelJSONContract(t *testing.T) {
	source := levelModelJSON

	document := roundTripAuthoredJSON[LevelDocument](t, source)

	if document.Level.ID != "pier-nine" || document.Level.LoadGroup != "level-pier-nine" || document.Tasks[0].ReceiptKey != document.Tasks[0].ID {
		t.Fatal("level or receipt identities changed")
	}
	section := document.Level.Sections[0]
	if section.Geometry.Hazards[0].WarningMS != 700 || section.Geometry.Hazards[0].OffsetMS != 100 || section.Geometry.Routes[0].Recovery != "pier-nine-safe" {
		t.Fatal("timed hazard or recovery data lost")
	}
	if document.Tasks[0].Following.Actor != "ansel" || document.Tasks[0].Following.Gate != "grille" || section.Placements[0].State != PlacementWaiting {
		t.Fatal("placement and attempt-following bindings must remain separate")
	}
	units := document.Scenes[0].Units
	if len(units) != 5 || units[2].Perceiver != "CHR-SOL" || units[3].Evidence != "k07" || units[4].Evidence != "k08" {
		t.Fatal("subjective caption or ordered evidence lost")
	}
	if document.Level.Exit.Checkpoint != "cp-pier-nine-exit" || document.Level.Exit.Observations[0] != "o-pier-nine-evidence" {
		t.Fatal("atomic exit evidence lost")
	}
}

func TestLevelSetJSONContract(t *testing.T) {
	source := `{"content_version":"the-last-receipt-1","levels":[` + levelModelJSON + `],"bosses":[` + rookSpecJSON + `]}`

	set := roundTripAuthoredJSON[LevelSet](t, source)

	if set.ContentVersion != "the-last-receipt-1" || len(set.Levels) != 1 || set.Levels[0].Level.ID != "pier-nine" || len(set.Bosses) != 1 || set.Bosses[0].ID != "b-rook" {
		t.Fatal("level-set container lost authored documents")
	}
}

func TestTimedTaskAndClosingJSON(t *testing.T) {
	source := `{"id":"t-witness-vault","kind":"ordinary","family":"PRV","section":"vault-records","anchor":"vault-safe","title":"TXT-VAULT-CLOCK","objective":"TXT-OBJECTIVE-WITNESS-ACT","bindings":[{"role":"RECORDER","object":"clock"},{"role":"CAMERA","object":"clock-target"}],"prerequisites":[],"evidence":"timed-act","receipt_key":"t-witness-vault","receipt_text":"TXT-VAULT-RECEIPT","timed":{"stamped_ticks":240,"tolerance_ticks":12}}`
	endingSource := `{"id":"ending-dispute-registered","closing":"t-closing-seal","text":"TXT-CLOSING-SEAL-RECEIPT","scene":"closing-seal-ending"}`

	task := roundTripAuthoredJSON[TaskSpec](t, source)
	ending := roundTripAuthoredJSON[LevelEnding](t, endingSource)

	if task.Timed.StampedTicks != 240 || task.Timed.ToleranceTicks != 12 || task.Family != FamilyWitnessedAct || task.Following != nil {
		t.Fatal("timed task data lost or following invented")
	}
	if ending.Closing != "t-closing-seal" || ending.ID != "ending-dispute-registered" {
		t.Fatal("closing and ending identities lost")
	}
}

func TestSceneTriggerJSONContract(t *testing.T) {
	cases := []struct {
		name string
		json string
		want SceneTrigger
	}{
		{name: "section", json: `{"kind":"section-entered","section":"quay-dock"}`, want: SceneTrigger{Kind: TriggerSectionEntered, Section: "quay-dock"}},
		{name: "region", json: `{"kind":"region-entered","section":"quay-dock","region":{"x":1,"y":2,"width":30,"height":40}}`, want: SceneTrigger{Kind: TriggerRegionEntered, Section: "quay-dock", Region: &Rect{X: 1, Y: 2, Width: 30, Height: 40}}},
		{name: "interaction", json: `{"kind":"interaction-completed","section":"quay-dock","object":"terminal"}`, want: SceneTrigger{Kind: TriggerInteractionCompleted, Section: "quay-dock", Object: "terminal"}},
		{name: "removed", json: `{"kind":"limb-removed","section":"quay-dock"}`, want: SceneTrigger{Kind: TriggerLimbRemoved, Section: "quay-dock"}},
		{name: "replaced", json: `{"kind":"limb-replaced","section":"quay-dock"}`, want: SceneTrigger{Kind: TriggerLimbReplaced, Section: "quay-dock"}},
		{name: "receipt", json: `{"kind":"receipt-committed","section":"quay-freight","receipt":"t-freight-quay"}`, want: SceneTrigger{Kind: TriggerReceiptCommitted, Section: "quay-freight", Receipt: "t-freight-quay"}},
		{name: "observation", json: `{"kind":"observation-recorded","section":"vault-declaration","observation":"o-vault-declaration"}`, want: SceneTrigger{Kind: TriggerObservationRecorded, Section: "vault-declaration", Observation: "o-vault-declaration"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			source := test.json

			trigger := roundTripAuthoredJSON[SceneTrigger](t, source)

			if !reflect.DeepEqual(test.want, trigger) {
				t.Errorf("trigger fields changed: %+v", trigger)
			}
		})
	}
}

func TestActorPlacementsJSONContract(t *testing.T) {
	source := `[{"actor":"worker","position":{"x":20,"y":0},"state":"placed"},{"actor":"ansel","position":{"x":40,"y":0},"state":"waiting"},{"actor":"ansel","position":{"x":60,"y":0},"state":"departing","destination":"loft-safe-exit"}]`

	placements := roundTripAuthoredJSON[[]ActorPlacement](t, source)

	if len(placements) != 3 || placements[0].State != PlacementPlaced || placements[1].State != PlacementWaiting || placements[2].State != PlacementDeparting || placements[2].Destination != "loft-safe-exit" {
		t.Fatal("authored placement data changed")
	}
}

func TestEnemyAndMedicalPlacementsJSONContract(t *testing.T) {
	source := strings.Replace(levelModelJSON,
		`"placements":[{"actor":"ansel","position":{"x":100,"y":0},"state":"waiting"}],`,
		`"placements":[{"actor":"ansel","position":{"x":100,"y":0},"state":"waiting"},{"actor":"rook","position":{"x":600,"y":160},"state":"placed"}],
        "enemies":[{"actor":"dock-guard","kind":"melee","bounds":{"x":400,"y":0,"width":28,"height":58}},{"actor":"landing-guard","kind":"ranged","bounds":{"x":700,"y":80,"width":28,"height":58}}],
        "pickups":[{"id":"approach-medical","kind":"medical","bounds":{"x":320,"y":0,"width":24,"height":24}}],`, 1)
	wantEnemies := []EnemyPlacement{
		{Actor: "dock-guard", Kind: EnemyMelee, Bounds: Rect{X: 400, Y: 0, Width: 28, Height: 58}},
		{Actor: "landing-guard", Kind: EnemyRanged, Bounds: Rect{X: 700, Y: 80, Width: 28, Height: 58}},
	}
	wantPickups := []PickupPlacement{
		{ID: "approach-medical", Kind: PickupMedical, Bounds: Rect{X: 320, Y: 0, Width: 24, Height: 24}},
	}

	document := roundTripAuthoredJSON[LevelDocument](t, source)

	section := document.Level.Sections[0]
	if !reflect.DeepEqual(wantEnemies, section.Enemies) {
		t.Errorf("ordinary enemy kind, identity or bounds lost: %+v", section.Enemies)
	}
	if !reflect.DeepEqual(wantPickups, section.Pickups) {
		t.Errorf("medical pickup kind, identity or bounds lost: %+v", section.Pickups)
	}
	if len(section.Placements) != 2 || section.Placements[1].Actor != "rook" || section.Placements[1].State != PlacementPlaced {
		t.Fatal("nonattacking Rook must remain a placement, separate from ordinary enemies")
	}
}

func TestSplitPrerequisiteIdentities(t *testing.T) {
	input := []Prerequisite{
		{Kind: PrerequisiteReceipt, ID: "t-freight-quay"},
		{Kind: PrerequisiteBoss, ID: "b-rook"},
		{Kind: PrerequisiteObservation, ID: "o-vault-documents"},
		{Kind: PrerequisiteCheckpoint, ID: "cp-vault-exit"},
		{Kind: PrerequisiteReceipt, ID: "t-deposit-stairs"},
	}
	want := PrerequisiteSet{Prerequisites: []DeedID{"t-freight-quay", "t-deposit-stairs"}, Defeated: []EncounterID{"b-rook"}, Observations: []ObservationID{"o-vault-documents"}, Checkpoints: []CheckpointID{"cp-vault-exit"}}

	got, err := SplitPrerequisites(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(want, got) {
		t.Errorf("identities or order changed: %+v", got)
	}
}

func TestSplitPrerequisitesRejectsMalformedInput(t *testing.T) {
	cases := []Prerequisite{
		{Kind: "unknown", ID: "t-freight-quay"},
		{Kind: PrerequisiteReceipt, ID: "b-rook"},
		{Kind: PrerequisiteBoss, ID: "t-freight-quay"},
		{Kind: PrerequisiteObservation, ID: "cp-vault-exit"},
		{Kind: PrerequisiteCheckpoint, ID: "o-vault-documents"},
		{Kind: PrerequisiteReceipt, ID: "t-"},
		{Kind: PrerequisiteReceipt, ID: "t-bad--id"},
		{Kind: PrerequisiteBoss, ID: ""},
		{Kind: PrerequisiteBoss, ID: PrerequisiteID("b-" + strings.Repeat("x", 159))},
	}
	for _, invalid := range cases {
		t.Run(string(invalid.Kind)+"/"+string(invalid.ID), func(t *testing.T) {
			input := []Prerequisite{{Kind: PrerequisiteReceipt, ID: "t-freight-quay"}, invalid}

			got, err := SplitPrerequisites(t.Context(), input)
			if !ErrInvalid.Has(err) {
				t.Fatalf("expected invalid input, got %v", err)
			}

			if !reflect.DeepEqual(PrerequisiteSet{}, got) {
				t.Errorf("partial conversion escaped: %+v", got)
			}
		})
	}
}

func TestSplitEmptyPrerequisites(t *testing.T) {
	got, err := SplitPrerequisites(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(PrerequisiteSet{}, got) {
		t.Errorf("empty prerequisites: %+v", got)
	}
}

// roundTripAuthoredJSON checks field spelling as well as type preservation.
// Explicit fixtures specify every required field; optional zero fields are absent.
func roundTripAuthoredJSON[T any](t *testing.T, source string) T {
	t.Helper()
	var value T
	decoder := json.NewDecoder(strings.NewReader(source))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var restored T
	if err = json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(value, restored) {
		t.Fatalf("typed round trip changed data: %s", encoded)
	}
	var originalJSON, encodedJSON any
	if err = json.Unmarshal([]byte(source), &originalJSON); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(encoded, &encodedJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(originalJSON, encodedJSON) {
		t.Fatalf("JSON contract changed:\nsource: %s\nencoded: %s", source, encoded)
	}
	return restored
}
