// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

const (
	maxFrameCaptions        = 64
	comparisonDocumentCount = 3
)

type panelKind string

const (
	panelCard       panelKind = "receipt-card"
	panelDialogue   panelKind = "dialogue"
	panelEvidence   panelKind = "evidence-list"
	panelComparison panelKind = "document-comparison"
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

func perceivedText(id, text string) string {
	name := characterName(id)
	if strings.HasPrefix(text, name+" ") {
		return text
	}
	return name + " — " + text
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
			text = perceivedText(item.Perceiver, text)
		case content.UnitEvidence:
			text = strings.ToUpper(string(item.Evidence)) + " — " + text
		case content.UnitDocument:
			if item.ID == "TXT-VAULT-THREE-DOCUMENTS" {
				// The folio's blank lines delimit its heading, three documents and closing note.
				parts := strings.Split(text, "\n\n")
				if len(parts) != comparisonDocumentCount+2 {
					return content.ErrInvalid.New("Vault folio requires a heading, three documents and a closing note")
				}
				screen.panel = panelComparison
				screen.Lines = append(screen.Lines, parts...)
				continue
			}
		}
		screen.Lines = append(screen.Lines, text)
	}
	continueItem, err := ui.item(ctx, "TXT-MENU-CONTINUE", "scene_advance", "")
	if err != nil {
		return err
	}
	screen.Items = append(screen.Items, continueItem)
	if data.Scene.CanSkip {
		skip, textErr := ui.item(ctx, "TXT-MENU-SKIP-SCENE", session.SkipLevelScene, "")
		if textErr != nil {
			return textErr
		}
		screen.Items = append(screen.Items, skip)
	}
	return nil
}

// evidenceScreen lists acknowledged evidence by level in one compact index.
// Each entry names all its evidence identities and offers read-only rereading;
// the full document title and prose remain on the receipt-card panel.
func (ui *Interface) evidenceScreen(ctx context.Context, screen *Screen, data session.FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	screen.panel = panelEvidence
	heading, err := ui.text(ctx, "TXT-MENU-EVIDENCE", nil)
	if err != nil {
		return err
	}
	screen.Lines = append(screen.Lines, heading)
	for _, document := range ui.levels.Levels {
		for _, observation := range document.Observations {
			var published *session.MenuItem
			for i := range data.Menu {
				if data.Menu[i].Action == session.RereadObservation && data.Menu[i].Target == string(observation.ID) {
					published = &data.Menu[i]
					break
				}
			}
			if published == nil {
				continue
			}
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
				screen.Items = append(screen.Items, Item{Label: strings.Join(ids, ", ") + " — " + title, Action: published.Action, Target: published.Target, DisabledReason: published.DisabledReason})
			}
		}
	}
	if len(screen.Items) <= 3 {
		screen.panel = ""
		if len(screen.Items) == 0 {
			screen.Lines = append(screen.Lines, "No recorded evidence")
		}
	}
	screen.Items = append(screen.Items, backItem())
	return nil
}

// captionLines admits only complete cue pages into a bounded screen region.
// Hidden cues retain their reading time until a layout can display them.
func (ui *Interface) captionLines(ctx context.Context, screen Screen, width float64, capacity int, measure func(string, float64) float64) (_ []string, err error) {
	defer mon.Task()(&ctx)(&err)

	if capacity <= 0 || screen.CaptionPriority < 0 || screen.CaptionPriority > len(screen.Captions) {
		return nil, content.ErrInvalid.New("invalid caption layout")
	}
	size := 24 * float64(ui.values.Interface.TextSize) / 100
	wrap := func(text string) ([]string, error) {
		return wrapText(text, width, func(value string) float64 { return measure(value, size) })
	}
	if len(screen.captionKeys) == len(screen.Captions) {
		for i := range ui.captions {
			ui.captions[i].visible = false
		}
	}
	// Standalone callers have no admission queue, so their overflowing
	// warnings rotate with the presentation page instead of being truncated.
	indices := make([]int, 0, len(screen.Captions))
	startWarning := 0
	if len(screen.captionKeys) != len(screen.Captions) && screen.CaptionPriority > 0 {
		warningCount := 0
		for _, text := range screen.Captions[:screen.CaptionPriority] {
			lines, wrapErr := wrap(text)
			if wrapErr != nil {
				return nil, wrapErr
			}
			warningCount += len(lines)
		}
		if warningCount > capacity {
			startWarning = ui.activePage % screen.CaptionPriority
		}
	}
	for i := 0; i < screen.CaptionPriority; i++ {
		indices = append(indices, (startWarning+i)%screen.CaptionPriority)
	}
	for i := screen.CaptionPriority; i < len(screen.Captions); i++ {
		indices = append(indices, i)
	}
	var result []string
	for _, index := range indices {
		lines, wrapErr := wrap(screen.Captions[index])
		if wrapErr != nil {
			return nil, wrapErr
		}
		var queued *queuedCaption
		if len(screen.captionKeys) == len(screen.Captions) {
			for i := range ui.captions {
				if ui.captions[i].key == screen.captionKeys[index] {
					queued = &ui.captions[i]
					break
				}
			}
		}
		pages := max(1, (len(lines)+capacity-1)/capacity)
		page := ui.activePage % pages
		if queued != nil {
			if queued.size != ui.values.Interface.TextSize || queued.pages != pages {
				queued.page, queued.remaining = 0, 6*time.Second
				queued.size, queued.pages = ui.values.Interface.TextSize, pages
			}
			page = queued.page
		}
		start := page * capacity
		part := lines[start:min(len(lines), start+capacity)]
		if len(part) > capacity-len(result) {
			break
		}
		result = append(result, part...)
		if queued != nil {
			queued.visible = true
		}
	}
	return result, nil
}

// menuCaptionRows reserves a separate top band so sound feedback cannot
// displace dialogue, document controls or the focused recovery choice.
func (ui *Interface) menuCaptionRows(ctx context.Context, screen Screen, measure func(string, float64) float64) (_ []LayoutRow, _ float64, err error) {
	defer mon.Task()(&ctx)(&err)

	const captionRows = 3
	lines, err := ui.captionLines(ctx, screen, 1120, captionRows, measure)
	if err != nil {
		return nil, 0, err
	}
	step := 30 * float64(ui.values.Interface.TextSize) / 100
	y := 24.0
	rows := make([]LayoutRow, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, LayoutRow{Text: line, X: 80, Y: y, Width: 1120, ItemIndex: -1, style: rowCaption})
		y += step
	}
	if len(lines) > 0 {
		y += 16
	}
	return rows, y, nil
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
	pinned, captionEnd, err := ui.menuCaptionRows(ctx, screen, measure)
	if err != nil {
		return nil, err
	}
	headingY := max(36, captionEnd)
	if screen.Warning != "" {
		warning, wrapErr := wrap(screen.Warning, 1120)
		if wrapErr != nil {
			return nil, wrapErr
		}
		for _, line := range warning {
			pinned = append(pinned, LayoutRow{Text: line, X: 80, Y: headingY, Width: 1120, ItemIndex: -1, style: rowWarning})
			headingY += step
		}
		headingY += 8
	}
	if screen.panel == panelEvidence {
		if len(screen.Lines) == 0 {
			return nil, content.ErrInvalid.New("evidence panel has no heading")
		}
		rows := append(pinned, LayoutRow{Text: screen.Lines[0], X: 80, Y: headingY, Width: 1120, ItemIndex: -1, style: rowHeading})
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
	x, y, width := 240.0, max(100, headingY+16), 768.0
	capacity := int((580 - y) / step)
	const actionY, pageY = 608, 654
	if screen.panel == panelDialogue {
		x, y, width = 200, 480, 896
		capacity = min(3, int((actionY-y)/step))
	}
	if capacity <= 0 {
		return nil, content.ErrInvalid.New("refusal leaves no room for document")
	}
	var documents [][]string
	for _, text := range screen.Lines {
		part, wrapErr := wrap(text, width)
		if wrapErr != nil {
			return nil, wrapErr
		}
		documents = append(documents, part)
	}
	rows := pinned
	var page, pages int
	if screen.panel == panelComparison {
		column := comparisonPages(ctx, documents, x, y, width, step, capacity)
		pages = len(column)
		page = min(ui.detailPage, pages-1)
		pageRows := column[page]
		selected := slices.IndexFunc(pageRows, func(row LayoutRow) bool {
			return row.paperCard != 0 && row.paperCard == ui.readingCard
		})
		if selected < 0 {
			selected = slices.IndexFunc(pageRows, func(row LayoutRow) bool { return row.paperCard != 0 })
		}
		if selected >= 0 {
			pageRows[selected].Focused = true
		}
		rows = append(rows, pageRows...)
	} else {
		var lines []string
		for _, document := range documents {
			lines = append(lines, document...)
		}
		pages = max(1, (len(lines)+capacity-1)/capacity)
		page = min(ui.detailPage, pages-1)
		start := min(page*capacity, len(lines))
		style := rowPlain
		if screen.panel == panelCard {
			style = rowPaper
		}
		visible := lines[start:min(len(lines), start+capacity)]
		if screen.panel == panelDialogue {
			y = max(480, actionY-16-step*float64(len(visible)))
		}
		for _, line := range visible {
			rows = append(rows, LayoutRow{Text: line, X: x, Y: y, Width: width, ItemIndex: -1, style: style})
			y += step
		}
	}
	if pages > 1 {
		rows = append(rows, LayoutRow{Text: fmt.Sprintf("Page %d/%d — next", page+1, pages), X: x, Y: pageY, Width: width, ItemIndex: -2, LastPage: page == pages-1})
	}
	for i, item := range screen.Items {
		rows = append(rows, LayoutRow{Text: item.Label, X: x + float64(i)*400, Y: actionY, Width: 380, ItemIndex: i, Focused: i == screen.Focus})
	}
	return rows, nil
}

// comparisonPages fills one column in reading order. A card moves to the
// next page whole unless it is taller than the available reading area.
func comparisonPages(ctx context.Context, documents [][]string, x, top, width, step float64, capacity int) [][]LayoutRow {
	defer mon.Task()(&ctx)(nil)

	const cardGap = 30
	pages := [][]LayoutRow{nil}
	y := top
	for i, document := range documents {
		style := rowPlain
		var card int
		if i == 0 {
			style = rowHeading
		} else if i <= comparisonDocumentCount {
			style, card = rowPaper, i
		}
		for len(document) > 0 {
			page := len(pages) - 1
			count := min(capacity, len(document))
			if y-top+float64(count)*step > float64(capacity)*step {
				pages = append(pages, nil)
				page++
				y = top
			}
			for _, line := range document[:count] {
				pages[page] = append(pages[page], LayoutRow{
					Text: line, X: x, Y: y, Width: width, ItemIndex: -1,
					style: style, paperCard: card,
				})
				y += step
			}
			document = document[count:]
		}
		y += cardGap
	}
	return pages
}

// proxyFontText preserves English punctuation meaning in the window-owned
// development font. Accepted Noto faces retain the original Unicode text.
func proxyFontText(text string, proxy bool) string {
	if !proxy {
		return text
	}
	return ProxyText(text)
}

// Keep ticket selection independent of the page of the focused receipt.
func (ui *Interface) ledgerRows(screen Screen, rows []LayoutRow, top, step float64, wrap func(string, float64) ([]string, error)) ([]LayoutRow, error) {
	const left, right, width = 80, 680, 520
	const footer = 620
	n := len(screen.tickets)
	if screen.Focus < 0 || screen.Focus > n || len(screen.Items) != n+1 {
		return nil, content.ErrInvalid.New("invalid ticket selection")
	}
	capacity := int((footer - top) / step)
	if capacity < 2 {
		return nil, content.ErrInvalid.New("insufficient room for tickets")
	}
	labels := make([][]string, n)
	total := 0
	for i := range labels {
		lines, err := wrap(screen.Items[i].Label, width)
		if err != nil {
			return nil, err
		}
		labels[i] = lines
		total += len(lines)
	}
	focus := min(screen.Focus, n-1)
	first := 0
	if total > capacity {
		capacity--
		first = min(ui.menuStart, focus)
		used := 0
		for i := first; i <= focus; i++ {
			used += len(labels[i])
		}
		for used > capacity && first < focus {
			used -= len(labels[first])
			first++
		}
		if used > capacity {
			return nil, content.ErrInvalid.New("ticket exceeds column")
		}
		rows = append(rows, LayoutRow{Text: "Previous", ItemIndex: -3, X: left, Y: footer - step, Width: 240},
			LayoutRow{Text: "Next", ItemIndex: -4, X: left + 270, Y: footer - step, Width: 240})
	}
	ui.menuStart = first
	gap := min(step/2, max(0, (footer-top-step*float64(total))/float64(n)))
	y := top
	for i := first; i < n && len(labels[i]) <= capacity; i++ {
		for _, line := range labels[i] {
			rows = append(rows, LayoutRow{Text: line, X: left, Y: y, Width: width, ItemIndex: i, Focused: i == screen.Focus})
			y += step
		}
		y += gap
		capacity -= len(labels[i])
	}
	rows = append(rows, LayoutRow{Text: screen.Items[n].Label, X: left, Y: footer, Width: width, ItemIndex: n, Focused: screen.Focus == n})
	if screen.Focus == n {
		return rows, nil
	}

	ticket := screen.tickets[focus]
	var details []LayoutRow
	for i, text := range []string{ticket.place, ticket.objective, ticket.receipt} {
		if text == "" {
			continue
		}
		lines, err := wrap(text, width)
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			row := LayoutRow{Text: line, X: right, Width: width, ItemIndex: -1}
			if i == 2 {
				row.style, row.paperCard = rowPaper, 1
			}
			details = append(details, row)
		}
	}
	capacity = int((footer - top) / step)
	pages := (len(details) + capacity - 1) / capacity
	page := min(ui.detailPage, max(0, pages-1))
	start := page * capacity
	y = top
	for _, line := range details[start:min(start+capacity, len(details))] {
		line.Y = y
		rows = append(rows, line)
		y += step
	}
	if pages > 1 {
		rows = append(rows, LayoutRow{Text: fmt.Sprintf("Page %d/%d — next", page+1, pages), ItemIndex: -2, LastPage: page == pages-1, X: right, Y: footer, Width: width})
	}
	return rows, nil
}
