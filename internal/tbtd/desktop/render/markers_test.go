// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestMarkerDecisionsIgnoreDisplayedText(t *testing.T) {
	for _, test := range []struct {
		kind string
		key  content.StateKey
		want markerShape
	}{
		{kind: "boss", key: content.StateProtected, want: shapeBracket},
		{kind: "boss", key: content.StateExposed, want: shapeBroken},
		{kind: "evidence", key: content.StateProtected, want: shapeBracket},
		{kind: "hazard", key: content.StateTelegraph, want: shapeSerrated},
		{kind: "hazard", key: content.StateActive, want: shapeActive},
		{kind: "recovery", key: content.StateRefuge, want: shapeDotted},
	} {
		t.Run(test.kind+"/"+string(test.key), func(t *testing.T) {
			marker := session.WorldMarker{Kind: test.kind, Key: test.key, Label: "Exposed", State: "arbitrary displayed text"}

			got := markerFor(marker)
			marker.Label, marker.State = "Protected", "changed"
			changed := markerFor(marker)

			if got != test.want || changed != test.want {
				t.Fatalf("text changed semantic marker: %q -> %q, want %q", got, changed, test.want)
			}
		})
	}
}
