// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"testing"
	"testing/fstest"
)

func TestStrictDocumentNestedShapes(t *testing.T) {
	type document struct {
		Region     *Rect       `json:"region"`
		Thresholds [2]int      `json:"thresholds"`
		Hazards    []BayHazard `json:"hazards"`
	}
	const valid = `{"region":{"x":1,"y":2,"width":3,"height":4},"thresholds":[80,40],"hazards":[{"Bounds":{"x":10,"y":0,"width":20,"height":30},"Waiting":{"x":0,"y":0,"width":5,"height":30},"WarningMS":700,"ActiveMS":500,"InactiveMS":1500,"OffsetMS":0,"Lethal":true}]}`
	cases := []struct {
		name string
		data string
		pass bool
	}{
		{name: "pointer array and untagged hazard", data: valid, pass: true},
		{name: "unknown pointer field", data: `{"region":{"x":1,"depth":2}}`},
		{name: "pointer scalar", data: `{"region":1}`},
		{name: "null pointer", data: `{"region":null}`},
		{name: "unknown hazard field", data: `{"hazards":[{"Bounds":{"depth":1}}]}`},
		{name: "incorrect hazard case", data: `{"hazards":[{"warningMS":700}]}`},
		{name: "short fixed array", data: `{"thresholds":[80]}`},
		{name: "long fixed array", data: `{"thresholds":[80,40,10]}`},
		{name: "duplicate nested field", data: `{"region":{"x":1,"x":2}}`},
		{name: "duplicate top field", data: `{"hazards":[],"hazards":[]}`},
		{name: "malformed JSON", data: `{"hazards":[}`},
		{name: "trailing JSON", data: valid + `{}`},
		{name: "trailing garbage", data: valid + `!`},
		{name: "unpaired surrogate", data: `{"\ud800":1}`},
		{name: "invalid UTF8", data: "{\"\xff\":1}"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := fstest.MapFS{"content/shape.json": &fstest.MapFile{Data: []byte(test.data)}}
			var decoded document

			err := readCampaignDocument(t.Context(), files, "content/shape.json", &decoded)
			if test.pass && err != nil {
				t.Fatal(err)
			}

			if !test.pass {
				if !ErrInvalid.Has(err) {
					t.Errorf("invalid nested shape accepted: %v", err)
				}
				return
			}
			if decoded.Region == nil || len(decoded.Hazards) != 1 {
				t.Fatal("nested records were not decoded")
			}
			if *decoded.Region != (Rect{X: 1, Y: 2, Width: 3, Height: 4}) {
				t.Errorf("pointer geometry: %+v", decoded.Region)
			}
			if decoded.Thresholds != [2]int{80, 40} {
				t.Errorf("fixed array: %v", decoded.Thresholds)
			}
			if decoded.Hazards[0].WarningMS != 700 || !decoded.Hazards[0].Lethal {
				t.Errorf("untagged hazard: %+v", decoded.Hazards[0])
			}
		})
	}
}
