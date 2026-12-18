// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"strings"
	"testing"

	"too-broke-to-die/internal/tbtd/session"
)

func TestTitleShowsInspectedSummaryAndLoading(t *testing.T) {
	ui, _ := interfaceFixture(t)
	ui.adultSeen = true

	loading, err := ui.Plan(t.Context(), frameView(t, session.FrameViewData{State: session.StateTitle, TitleLoading: true}))
	if err != nil {
		t.Fatal(err)
	}

	if loading.Items[0].DisabledReason == "" {
		t.Fatal("title permitted continuation before metadata inspection")
	}
	var screen Screen
	progress := session.ProgressView{Campaign: "00000000-0000-4000-8000-000000000001", Anchor: "quay-start", Level: "lantern-quay", Credits: 1}
	if err = ui.savedSummary(t.Context(), &screen, progress); err != nil {
		t.Fatal(err)
	}
	text := strings.Join(screen.Lines, " ")
	if !strings.Contains(text, "Lantern Quay") || !strings.Contains(text, "1/7") {
		t.Fatalf("saved summary: %q", text)
	}
}

func TestDiscardNeverUsesRawOperationDescriptions(t *testing.T) {
	ui, _ := interfaceFixture(t)
	data := session.FrameViewData{State: session.StateError, Confirmation: "reload_saved", Pending: session.PendingEvent{Label: "private/../../secret"}}

	screen, err := ui.Plan(t.Context(), frameView(t, data))
	if err != nil {
		t.Fatal(err)
	}

	text := strings.Join(screen.Lines, " ")
	if !strings.Contains(text, "Progress event") || strings.Contains(text, "private") || strings.Contains(text, "secret") {
		t.Fatalf("unsafe discard description: %q", text)
	}
}
