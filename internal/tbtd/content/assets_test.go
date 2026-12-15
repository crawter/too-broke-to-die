// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
	"testing/fstest"
)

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
