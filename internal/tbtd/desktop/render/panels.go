// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"fmt"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

const maxFrameCaptions = 64

type panelKind string

const (
	panelCard     panelKind = "receipt-card"
	panelDialogue panelKind = "dialogue"
	panelEvidence panelKind = "evidence-list"
)

// SetSoundCaptions supplies meaningful cues for the next Advance on the UI
// owner thread, including silent playback. At most 64 cues may be supplied.
// It borrows no slice and never takes prose as an identity; the English
// catalogue supplies every visible string.
func (ui *Interface) SetSoundCaptions(ctx context.Context, captions []session.TextView) (err error) {
	defer mon.Task()(&ctx)(&err)

	if ui == nil || ui.texts == nil || len(captions) > maxFrameCaptions {
		return content.ErrInvalid.New("invalid sound caption input")
	}
	pending := make([]session.TextView, 0, len(captions))
	for _, caption := range captions {
		if caption.Kind != content.UnitCaption {
			return content.ErrInvalid.New("sound cue requires a caption key")
		}
		if _, exists := ui.texts.Entry(string(caption.ID)); !exists {
			return content.ErrMissingReference
		}
		switch caption.Direction {
		case "", "left", "right", "above", "near":
		default:
			return content.ErrInvalid.New("invalid sound caption direction")
		}
		caption.Text = ""
		pending = append(pending, caption)
	}
	ui.pendingCaptions = pending
	return nil
}

func characterName(id string) string {
	switch id {
	case "CHR-SOL":
		return "Sol"
	case "CHR-WREN":
		return "Wren"
	case "CHR-ROOK":
		return "Rook"
	case "CHR-HALE":
		return "Hale"
	case "CHR-THESSALY":
		return "Thessaly"
	case "CHR-ANSEL":
		return "Ansel"
	case "CHR-WORKER":
		return "Worker"
	case "CHR-OPERATOR":
		return "Operator"
	case "CHR-NURSE":
		return "Nurse"
	case "CHR-CLERK":
		return "Clerk"
	case "CHR-GUARD":
		return "Guard"
	default:
		return "Witness"
	}
}

func (ui *Interface) refusal(ctx context.Context, player session.PlayerView) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	key := content.PresentationID(player.RejectionKey)
	if key == "" {
		key = player.RejectionID
	}
	if key == "" {
		return "", nil
	}
	text, err := ui.text(ctx, string(key), nil)
	if err != nil {
		return "", err
	}
	return "[X] " + text, nil
}

// sceneScreen never invents a source for a subjective caption. Documents use
// the same paper panel as receipts, and only over a session-paused scene.
func (ui *Interface) sceneScreen(ctx context.Context, screen *Screen, data session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	if !data.Scene.Paused {
		return content.ErrInvalid.New("inspection requires a paused scene")
	}
	screen.panel = panelDialogue
	if data.Scene.Kind == content.UnitDocument || data.Scene.Kind == content.UnitEvidence {
		screen.panel = panelCard
	}
	for _, item := range data.Texts {
		text := item.Text
		if text == "" {
			text, err = ui.text(ctx, string(item.ID), nil)
			if err != nil {
				return err
			}
		}
		switch item.Kind {
		case content.UnitDialogue:
			text = characterName(item.Speaker) + ": " + text
		case content.UnitCaption:
			text = characterName(item.Perceiver) + " perceives: " + text
		case content.UnitEvidence:
			text = strings.ToUpper(string(item.Evidence)) + " — " + text
		case content.UnitDocument:
		}
		screen.Lines = append(screen.Lines, text)
	}
	continueItem, err := ui.item(ctx, "TXT-MENU-CONTINUE", "scene_advance", "")
	if err != nil {
		return err
	}
	screen.Items = append(screen.Items, continueItem)
	if data.Scene.CanSkip {
		screen.Items = append(screen.Items, Item{Label: "Skip scene", Action: session.SkipLevelScene})
	}
	return nil
}

// evidenceScreen lists acknowledged evidence by level in one compact index.
// Each entry names all its evidence identities and offers read-only rereading;
// the full document title and prose remain on the receipt-card panel.
func (ui *Interface) evidenceScreen(ctx context.Context, screen *Screen, data session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	screen.panel = panelEvidence
	screen.Lines = append(screen.Lines, "Recorded evidence")
	for _, document := range ui.levels.Levels {
		for _, observation := range document.Observations {
			for _, saved := range data.Progress.Observations {
				if saved.ID != observation.ID {
					continue
				}
				title, textErr := ui.text(ctx, string(document.Level.Name), nil)
				if textErr != nil {
					return textErr
				}
				ids := make([]string, 0, len(saved.Evidence))
				for _, id := range saved.Evidence {
					ids = append(ids, strings.ToUpper(string(id)))
				}
				screen.Items = append(screen.Items, Item{Label: strings.Join(ids, ", ") + " — " + title, Action: session.RereadObservation, Target: string(observation.ID)})
			}
		}
	}
	back, err := ui.item(ctx, "TXT-MENU-CANCEL", "ui_back", "")
	if err != nil {
		return err
	}
	screen.Items = append(screen.Items, back)
	return nil
}

// panelLayout uses final-font measurements, with manual pagination for prose.
// A dialogue page contains at most three lines at the bottom of the safe frame.
func (ui *Interface) panelLayout(ctx context.Context, screen Screen, measure func(string, float64) float64) (_ []LayoutRow, err error) {
	defer mon.Task()(&ctx)(&err)

	size := 24 * float64(ui.values.Interface.TextSize) / 100
	step := size * 1.25
	wrap := func(text string, width float64) ([]string, error) {
		return wrapText(text, width, func(value string) float64 { return measure(value, size) })
	}
	var pinned []LayoutRow
	headingY := 36.0
	if screen.Warning != "" {
		warning, wrapErr := wrap(screen.Warning, 1120)
		if wrapErr != nil {
			return nil, wrapErr
		}
		for _, line := range warning {
			pinned = append(pinned, LayoutRow{Text: line, X: 80, Y: headingY, Width: 1120, ItemIndex: -1})
			headingY += step
		}
		headingY += 8
	}
	if screen.panel == panelEvidence {
		rows := append(pinned, LayoutRow{Text: "Recorded evidence", X: 80, Y: headingY, Width: 1120, ItemIndex: -1})
		count := len(screen.Items)
		columnRows := max(1, (count+1)/2)
		startY := headingY + 52
		cellHeight := (688 - startY) / float64(columnRows)
		for i, item := range screen.Items {
			lines, wrapErr := wrap(item.Label, 520)
			if wrapErr != nil {
				return nil, wrapErr
			}
			if float64(len(lines))*step > cellHeight {
				return nil, content.ErrInvalid.New("evidence title exceeds one-screen list")
			}
			x := 80 + float64(i/columnRows)*580
			y := startY + float64(i%columnRows)*cellHeight
			for _, line := range lines {
				rows = append(rows, LayoutRow{Text: line, X: x, Y: y, Width: 520, ItemIndex: i, Focused: i == screen.Focus})
				y += step
			}
		}
		return rows, nil
	}
	x, y, width := 240.0, max(100, headingY+16), 800.0
	capacity := int((580 - y) / step)
	if screen.panel == panelDialogue {
		x, y, width, capacity = 200, 480, 880, 3
	}
	if capacity <= 0 {
		return nil, content.ErrInvalid.New("refusal leaves no room for document")
	}
	var lines []string
	for _, text := range screen.Lines {
		part, wrapErr := wrap(text, width)
		if wrapErr != nil {
			return nil, wrapErr
		}
		lines = append(lines, part...)
	}
	pages := max(1, (len(lines)+capacity-1)/capacity)
	page := min(ui.detailPage, pages-1)
	start := min(page*capacity, len(lines))
	rows := pinned
	for _, line := range lines[start:min(len(lines), start+capacity)] {
		rows = append(rows, LayoutRow{Text: line, X: x, Y: y, Width: width, ItemIndex: -1})
		y += step
	}
	if pages > 1 {
		rows = append(rows, LayoutRow{Text: fmt.Sprintf("Page %d/%d — next", page+1, pages), X: x, Y: 670, Width: width, ItemIndex: -2, LastPage: page == pages-1})
	}
	for i, item := range screen.Items {
		rows = append(rows, LayoutRow{Text: item.Label, X: x + float64(i)*400, Y: 624, Width: 380, ItemIndex: i, Focused: i == screen.Focus})
	}
	return rows, nil
}

// proxyFontText preserves English punctuation meaning in the window-owned
// development font. Accepted Noto faces retain the original Unicode text.
func proxyFontText(text string, proxy bool) string {
	if !proxy {
		return text
	}
	return strings.NewReplacer("—", "-", "–", "-", "…", "...", "‘", "'", "’", "'", "“", "\"", "”", "\"", "→", "->", "←", "<-").Replace(text)
}
