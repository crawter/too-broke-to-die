// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"slices"
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestPublishedObservationRereadsRenderDuringPlayAndPause(t *testing.T) {
	for _, test := range []struct {
		name  string
		id    content.ObservationID
		title content.PresentationID
		label string
	}{
		{name: "stairs papers", id: content.ObservationBrassStairs, title: "TXT-BRASS-STAIRS-EVIDENCE", label: "Stairs papers"},
		{name: "loft papers", id: content.ObservationTallyLoft, title: "TXT-TALLY-LOFT-PAPERS", label: "Loft papers"},
		{name: "pier plate", id: content.ObservationPierNine, title: "TXT-PIER-NINE-PROOF", label: "Pier plate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui := englishInterface(t)
			data := session.FrameViewData{
				State: session.StateActive,
				Menu: []session.MenuItem{{
					ID: test.title, Label: test.label,
					Action: session.RereadObservation, Target: string(test.id),
				}},
			}
			active := frameView(t, data)

			_, err := ui.Plan(t.Context(), active)
			if err != nil {
				t.Fatal(err)
			}
			_, right, err := ui.hudText(t.Context(), active.Data(t.Context()))
			if err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(strings.Join(right, " "), "Reread recorded evidence — "+test.label) {
				t.Fatalf("active HUD lost the published reread hint: %v", right)
			}

			data.State = session.StatePause
			paused := frameView(t, data)

			openJournal(t, ui, paused)
			screen, err := ui.Plan(t.Context(), paused)
			if err != nil {
				t.Fatal(err)
			}

			index := slices.IndexFunc(screen.Items, func(item Item) bool {
				return item.Action == session.RereadObservation && item.Target == string(test.id)
			})
			if index < 0 {
				t.Fatalf("pause lost the published reread: %+v", screen.Items)
			}
			if screen.Items[index].Label != "Reread recorded evidence — "+test.label {
				t.Fatalf("pause lost the evidence title: %q", screen.Items[index].Label)
			}
			if !ui.SetFocus(screen, index) {
				t.Fatal("published reread cannot receive focus")
			}

			selection, ok := ui.Activate(screen)

			if !ok || selection.Action != session.RereadObservation || selection.Target != string(test.id) {
				t.Fatalf("pause did not forward the published reread: %+v", selection)
			}
		})
	}
}
