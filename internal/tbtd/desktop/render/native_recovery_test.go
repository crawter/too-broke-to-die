// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

func TestNativeRecoveryDisarmsUnderlyingMenuAndNavigatesChoices(t *testing.T) {
	ui, _ := interfaceFixture(t)
	view := frameView(t, session.FrameViewData{State: session.StateTitle})
	measure := func(text string, size float64) float64 {
		return float64(utf8.RuneCountInString(ProxyText(text))) * size / 2
	}
	pressed, err := session.NewFrameCommand(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.MenuConfirm, Kind: session.Pressed}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ui.Navigate(t.Context(), view, pressed, input.Point{X: -1, Y: -1}, measure); err != nil {
		t.Fatal(err)
	}
	if err = ui.SetNativeRecovery(t.Context(), NativeRecovery{Kind: RecoveryAudio, Code: session.AudioUnavailable}); err != nil {
		t.Fatal(err)
	}
	released, err := session.NewFrameCommand(t.Context(), session.FrameInput{Edges: []session.ActionEdge{{Action: settings.MenuConfirm, Kind: session.Released}}})
	if err != nil {
		t.Fatal(err)
	}

	command, err := ui.Navigate(t.Context(), view, released, input.Point{X: -1, Y: -1}, measure)
	if err != nil {
		t.Fatal(err)
	}

	if len(command.Data(t.Context()).Selections) != 0 {
		t.Fatal("a confirmation armed under another screen activated native recovery")
	}
	if _, err = ui.Navigate(t.Context(), view, pressed, input.Point{X: -1, Y: -1}, measure); err != nil {
		t.Fatal(err)
	}
	command, err = ui.Navigate(t.Context(), view, released, input.Point{X: -1, Y: -1}, measure)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(command.Data(t.Context()).Selections, []session.MenuSelection{{Action: RetryAudio}}) {
		t.Fatal("an explicit native retry did not reach orchestration exactly once")
	}
}

func TestPendingNativeRecoveryReadableWithProxyFont(t *testing.T) {
	ui, _ := interfaceFixture(t)
	view := frameView(t, session.FrameViewData{State: session.StateTitle})
	if err := ui.SetNativeRecovery(t.Context(), NativeRecovery{Kind: RecoverySettings, Pending: true}); err != nil {
		t.Fatal(err)
	}

	screen, err := ui.Plan(t.Context(), view)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ui.MenuLayout(t.Context(), screen, func(text string, size float64) float64 {
		return float64(utf8.RuneCountInString(ProxyText(text))) * size / 2
	})
	if err != nil {
		t.Fatal(err)
	}

	var visible []string
	for _, row := range rows {
		text := ProxyText(row.Text)
		for _, glyph := range text {
			if glyph > 127 {
				t.Fatalf("native recovery needs a glyph absent from the proxy font: %U", glyph)
			}
		}
		visible = append(visible, text)
	}
	if !strings.Contains(strings.Join(visible, " "), "Saving") || len(screen.Items) != 1 || screen.Items[0].Action != ExitDesktop {
		t.Fatal("proxy fallback lost the operation or its responsive quit action")
	}
}
