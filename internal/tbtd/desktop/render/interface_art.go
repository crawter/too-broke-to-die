// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	_ "embed"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
)

// The title is a single screen-space illustration, independent of the level
// streaming groups. Only its wordmark is painted. All actions are live text.
//
//go:embed title.png
var titlePNG []byte

func loadTitleTexture() rl.Texture2D {
	image := rl.LoadImageFromMemory(".png", titlePNG, int32(len(titlePNG)))
	if image == nil {
		return rl.Texture2D{}
	}
	defer rl.UnloadImage(image)
	texture := rl.LoadTextureFromImage(image)
	if texture.ID != 0 {
		rl.SetTextureFilter(texture, rl.FilterBilinear)
	}
	return texture
}

var _ AssetResolver = closingFrameBindings{}

const (
	uiQuayBackdrop content.PresentationID = "ART-UI-QUAY-BACKDROP"
	uiTitleDeck    content.PresentationID = "ART-UI-TITLE-DECK"
	uiTitleCrate   content.PresentationID = "ART-UI-TITLE-CRATE"
	uiTitleConsole content.PresentationID = "ART-UI-TITLE-CONSOLE"
	uiCardPaper    content.PresentationID = "ART-UI-CARD-PAPER"
	uiSolCore      content.PresentationID = "ART-UI-SOL-CORE"
	uiSolArm       content.PresentationID = "ART-UI-SOL-ARM"
	uiSolLeg       content.PresentationID = "ART-UI-SOL-LEG"
	uiTallyPip     content.PresentationID = "ART-UI-TALLY-PIP"
)

// closingFrameBindings selects the ending aliases on the same composed world
// frame in both scene and end-menu states. Rig pieces without aliases retain
// their world keys, so the menu never builds a second tableau.
type closingFrameBindings struct {
	base AssetResolver
}

// ResolveAsset prefers accepted closing-screen bindings over world aliases.
func (bindings closingFrameBindings) ResolveAsset(group string, key content.PresentationID) (string, bool, bool) {
	var alias content.PresentationID
	switch key {
	case content.AssetBackdrop:
		alias = "ART-UI-ENDING-BACKDROP"
	case hallTerrain:
		alias = "ART-UI-ENDING-FLOOR"
	case content.AssetSolCore:
		alias = uiSolCore
	case "ART-OBJECT-SOL-ARM":
		alias = uiSolArm
	case "ART-OBJECT-SOL-LEG":
		alias = uiSolLeg
	case "ART-OBJECT-ROOK-CORE", "ART-OBJECT-ROOK-WINDED":
		alias = "ART-UI-ENDING-ROOK"
	case "ART-OBJECT-ANSEL-CORE":
		alias = "ART-UI-ENDING-ANSEL"
	case "ART-OBJECT-WREN":
		alias = "ART-UI-ENDING-WREN"
	case "ART-OBJECT-HALE":
		alias = "ART-UI-ENDING-HALE"
	case "ART-OBJECT-CLERK":
		alias = "ART-UI-ENDING-CLERK"
	case counterPicture:
		alias = "ART-UI-ENDING-COUNTER"
	case "ART-OBJECT-CERTIFICATION-TERMINAL":
		alias = "ART-UI-ENDING-TERMINAL"
	}
	if alias != "" {
		if id, proxy, ok := bindings.base.ResolveAsset("shared", alias); ok && !proxy && id != "" {
			return id, false, true
		}
	}
	return bindings.base.ResolveAsset(group, key)
}

type rowStyle uint8

const (
	rowPlain rowStyle = iota
	rowChoice
	rowBody
	rowWarning
	rowCaption
	rowHeading
	rowPaper
	rowSaving
	rowHUD
	rowBossBar
)

type interfaceRow struct {
	text              string
	x, y, width, size float32
	style             rowStyle
	paperCard         int
	focused, inactive bool
}

func (row interfaceRow) backgroundBounds(scale float32) rl.Rectangle {
	return rl.Rectangle{X: row.x - 4*scale, Y: row.y, Width: row.width + 8*scale, Height: row.size * 1.2}
}

func (screen Screen) titleMenu() bool {
	return screen.state == session.StateTitle && screen.section == "" && !screen.confirmation && !screen.contentOnly
}

func (screen Screen) menuColumn() rl.Rectangle {
	switch {
	case screen.confirmation:
		return rl.Rectangle{X: 320, Y: 84, Width: 640, Height: 612}
	case screen.contentOnly:
		return rl.Rectangle{X: 240, Y: 84, Width: 800, Height: 612}
	case screen.categories:
		return rl.Rectangle{X: 352, Y: 66, Width: 576, Height: 612}
	case len(screen.tickets) > 0:
		return rl.Rectangle{X: 48, Y: 40, Width: 1184, Height: 640}
	case screen.section == "settings" || screen.section == "journal":
		return rl.Rectangle{X: 160, Y: 40, Width: 960, Height: 640}
	case screen.titleMenu():
		return rl.Rectangle{X: 80, Y: 84, Width: 480, Height: 612}
	case screen.pauseMenu() && screen.pauseRight:
		return rl.Rectangle{X: 696, Y: 84, Width: 560, Height: 612}
	case screen.pauseMenu():
		return rl.Rectangle{X: 24, Y: 84, Width: 560, Height: 612}
	case screen.state == session.StateEnd:
		return rl.Rectangle{X: 240, Y: 42, Width: 800, Height: 392}
	default:
		return rl.Rectangle{X: 256, Y: 84, Width: 768, Height: 612}
	}
}

func interfaceRect(view input.Viewport, rect rl.Rectangle) rl.Rectangle {
	scale := float32(view.Width / LogicalWidth)
	return rl.Rectangle{X: float32(view.X) + rect.X*scale, Y: float32(view.Y) + rect.Y*scale, Width: rect.Width * scale, Height: rect.Height * scale}
}

// interfacePicture resolves shared UI bindings. Missing or unaccepted pictures
// leave the drawn fallback in place; an invalid accepted export is an error.
func (renderer *Renderer) interfacePicture(ctx context.Context, key content.PresentationID) (_ rl.Texture2D, err error) {
	defer mon.Task()(&ctx)(&err)

	art := resolveArt(renderer.resolver, "shared", key)
	if art.proxy {
		return rl.Texture2D{}, nil
	}
	status, err := renderer.cache.Status(ctx, art.id)
	if err != nil {
		return rl.Texture2D{}, err
	}
	if status != content.AssetAccepted {
		return rl.Texture2D{}, nil
	}
	textures, err := renderer.cache.Texture(ctx, art.id)
	if err != nil {
		return rl.Texture2D{}, err
	}
	if len(textures) != 1 || textures[0].ID == 0 || textures[0].Width <= 0 || textures[0].Height <= 0 {
		return rl.Texture2D{}, content.ErrInvalid.New("%s: expected one interface picture", art.id)
	}
	return textures[0], nil
}

func (renderer *Renderer) drawTitleScene(ctx context.Context, view input.Viewport, notice bool, tick uint64) (err error) {
	defer mon.Task()(&ctx)(&err)

	graphics := renderer.graphics
	frame := interfaceRect(view, rl.Rectangle{Width: LogicalWidth, Height: LogicalHeight})
	backdrop, err := renderer.interfacePicture(ctx, uiQuayBackdrop)
	if err != nil {
		return err
	}
	if backdrop.ID != 0 {
		dusk := rl.Color{R: 163, G: 190, B: 193, A: 255}
		drawPicture(graphics, view, backdrop, frame, pictureCover, false, 0, dusk)
	} else {
		graphics.rectangle(frame, deepTeal)
	}
	if notice {
		return nil
	}

	const deckY = 3 * LogicalHeight / 4
	for _, prop := range []struct {
		key    content.PresentationID
		rect   rl.Rectangle
		fit    pictureFit
		backup rl.Color
	}{
		{key: uiTitleDeck, rect: rl.Rectangle{Y: deckY, Width: LogicalWidth, Height: LogicalHeight - deckY}, fit: pictureFloor, backup: ink},
		{key: uiTitleCrate, rect: rl.Rectangle{X: 884, Y: deckY - 90, Width: 90, Height: 90}, fit: pictureContain, backup: slate},
		{key: uiTitleConsole, rect: rl.Rectangle{X: 1032, Y: deckY - 90, Width: 57, Height: 90}, fit: pictureContain, backup: deepTeal},
	} {
		texture, loadErr := renderer.interfacePicture(ctx, prop.key)
		if loadErr != nil {
			return loadErr
		}
		bounds := interfaceRect(view, prop.rect)
		if texture.ID == 0 {
			graphics.rectangle(bounds, prop.backup)
		} else {
			drawPicture(graphics, view, texture, bounds, prop.fit, false, 0, rl.White)
		}
	}
	light := interfaceRect(view, rl.Rectangle{X: 884, Y: deckY - 55, Width: 118})
	for i := range 6 {
		graphics.circle(rl.Vector2{X: light.X, Y: light.Y}, light.Width-float32(i)*light.Width/9, rl.Color{R: 219, G: 164, B: 82, A: 10})
	}
	const titleSolScale = 2.25
	player := session.PlayerView{Limbs: [4]bool{true, true, true, true}}
	if err = renderer.drawInterfaceSol(ctx, view, 774, deckY-64*titleSolScale, titleSolScale, player, false); err != nil {
		return err
	}
	if renderer.interfaceUI.values.Accessibility.ReducedMotion {
		tick = 0
	}
	for i := range 48 {
		x := float32(8 + (i*193)%1252)
		y := float32(1 + (uint64(i*53)+tick%630*3)%630)
		streak := interfaceRect(view, rl.Rectangle{X: x, Y: y, Width: 3, Height: 12})
		graphics.line(rl.Vector2{X: streak.X, Y: streak.Y}, rl.Vector2{X: streak.X - streak.Width, Y: streak.Y + streak.Height}, frame.Width/LogicalWidth, rl.Color{R: 139, G: 183, B: 187, A: 50})
	}
	return nil
}

func (renderer *Renderer) drawMenuSurfaces(ctx context.Context, view input.Viewport, screen Screen, rows []interfaceRow, tick uint64) (err error) {
	defer mon.Task()(&ctx)(&err)

	graphics := renderer.graphics
	if screen.titleMenu() && graphics.loadTitle != nil {
		if renderer.title.ID == 0 {
			renderer.title = graphics.loadTitle()
			if renderer.title.ID == 0 {
				return content.ErrInvalid.New("cannot load title illustration")
			}
		}
		frame := interfaceRect(view, rl.Rectangle{Width: LogicalWidth, Height: LogicalHeight})
		drawPicture(graphics, view, renderer.title, frame, pictureCover, false, 0, rl.White)
		return nil
	}
	if screen.state == session.StateTitle {
		if err = renderer.drawTitleScene(ctx, view, screen.contentOnly, tick); err != nil {
			return err
		}
	}
	shade := ink
	shade.A = 152
	if screen.titleMenu() {
		shade.A = 24
	} else if screen.contentOnly {
		shade.A = 195
	}
	graphics.rectangle(interfaceRect(view, rl.Rectangle{Width: LogicalWidth, Height: LogicalHeight}), shade)

	column := screen.menuColumn()
	switch screen.panel {
	case panelEvidence:
		column = rl.Rectangle{X: 56, Y: 24, Width: 1168, Height: 672}
	case panelCard, panelComparison:
		column = rl.Rectangle{X: 216, Y: 84, Width: 848, Height: 612}
	case panelDialogue:
		column = rl.Rectangle{X: 160, Y: 464, Width: 960, Height: 232}
	}
	scale := float32(view.Width / LogicalWidth)
	bounds := interfaceRect(view, column)
	if screen.rootMenu() {
		panel := interfaceRect(view, rl.Rectangle{X: column.X - 24, Width: column.Width + 48, Height: LogicalHeight})
		graphics.rectangle(panel, rl.Color{R: 17, G: 17, B: 16, A: 242})
		edge := panel.X + panel.Width - scale
		if screen.pauseRight {
			edge = panel.X
		}
		graphics.rectangle(rl.Rectangle{X: edge, Y: panel.Y, Width: scale, Height: panel.Height}, brass)
		return nil
	}
	// Fit the folio to its contents. Captions and the save indicator have
	// independent screen anchors and must never stretch the folio.
	if screen.panel == "" || screen.panel == panelDialogue {
		top, bottom := bounds.Y+bounds.Height, bounds.Y
		for _, row := range rows {
			if row.style == rowSaving || row.style == rowWarning || row.style == rowCaption || row.y < bounds.Y {
				continue
			}
			top = min(top, row.y)
			bottom = max(bottom, row.y+row.size*1.25)
		}
		if bottom > top {
			if screen.panel == panelDialogue {
				bounds.Y = top - 20*scale
			} else if !screen.recoveryMark {
				bounds.Y = top - 16*scale
			}
			bounds.Height = min(float32(view.Y+view.Height)-bounds.Y, bottom-bounds.Y+22*scale)
		}
	}
	graphics.rectangle(bounds, rl.Color{R: 19, G: 19, B: 18, A: 247})
	graphics.rectangle(rl.Rectangle{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: scale}, brass)
	graphics.rectangle(rl.Rectangle{X: bounds.X, Y: bounds.Y, Width: 52 * scale, Height: 3 * scale}, lamp)
	graphics.rectangle(rl.Rectangle{X: bounds.X, Y: bounds.Y + bounds.Height - scale, Width: bounds.Width, Height: scale}, brass)
	if screen.recoveryMark {
		corner := rl.Vector2{X: bounds.X + 8*scale, Y: bounds.Y + 8*scale}
		far := rl.Vector2{X: corner.X + 8*scale, Y: corner.Y + 8*scale}
		graphics.line(corner, far, 2*scale, lamp)
		graphics.line(rl.Vector2{X: corner.X, Y: far.Y}, rl.Vector2{X: far.X, Y: corner.Y}, 2*scale, lamp)
	}

	// One continuous crop per visible document or receipt, not per text row.
	var texture rl.Texture2D
	loaded := false
	for i := 0; i < len(rows); {
		first := rows[i]
		i++
		if first.style != rowPaper {
			continue
		}
		if !loaded {
			texture, err = renderer.interfacePicture(ctx, uiCardPaper)
			if err != nil {
				return err
			}
			loaded = true
		}
		last := first
		for i < len(rows) && rows[i].style == rowPaper && rows[i].paperCard == first.paperCard {
			last = rows[i]
			i++
		}
		card := rl.Rectangle{X: first.x - 10*scale, Y: first.y, Width: first.width + 20*scale, Height: last.y - first.y + last.size*1.25}
		switch screen.panel {
		case panelCard:
			card.X, card.Y, card.Width = first.x-16*scale, first.y-12*scale, 800*scale
			card.Height = float32(view.Y) + 608*scale - card.Y
		case panelComparison:
			card.X, card.Y, card.Width = first.x-16*scale, first.y-12*scale, 800*scale
			card.Height += 20 * scale
		}
		if texture.ID == 0 {
			graphics.rectangle(card, paper)
		} else {
			drawPicture(graphics, view, texture, card, pictureCover, false, 0, rl.White)
		}
		graphics.outline(card, scale, brass)
	}
	return nil
}

// Rows and their game-drawn marks share the layout's text and hit anchors.
func drawInterfaceRows(ctx context.Context, graphics graphicsAPI, rows []interfaceRow, font rl.Font, scale float32, captionOpacity int, highContrast bool) {
	defer mon.Task()(&ctx)(nil)

	for _, row := range rows {
		if strings.TrimSpace(row.text) == "" {
			continue
		}
		foreground, background := paper, ink
		bounds := row.backgroundBounds(scale)
		switch row.style {
		case rowPaper:
			foreground = rl.Color{R: 54, G: 36, B: 25, A: 255}
			background.A = 0
		case rowCaption:
			background.A = uint8(255 * min(100, max(0, captionOpacity)) / 100)
		case rowHeading, rowChoice, rowBody:
			background.A = 0
			if !highContrast {
				switch {
				case row.style == rowHeading || row.focused:
					foreground = rl.Color{R: 255, G: 224, B: 166, A: 255}
				case row.style == rowChoice:
					foreground = rl.Color{R: 231, G: 225, B: 210, A: 255}
				case row.style == rowBody:
					foreground = rl.Color{R: 202, G: 198, B: 186, A: 255}
				}
			}
		case rowPlain, rowWarning, rowSaving, rowHUD, rowBossBar:
		}
		if row.focused && row.style != rowPaper && row.style != rowChoice {
			background = deepTeal
		}
		if row.inactive {
			foreground = rl.Color{R: 174, G: 185, B: 182, A: 255}
		}
		if background.A != 0 {
			graphics.rectangle(bounds, background)
		}
		if row.focused {
			accent, stroke := lamp, 2*scale
			if row.style == rowPaper {
				accent = deepTeal
			}
			if highContrast {
				stroke = 3 * scale
				accent = paper
				if row.style == rowPaper {
					accent = ink
				}
			}
			if row.style == rowChoice && !highContrast {
				length := graphics.measure(font, row.text, row.size, scale).X
				graphics.rectangle(rl.Rectangle{X: row.x, Y: bounds.Y + bounds.Height, Width: length, Height: stroke}, accent)
			} else {
				graphics.outline(bounds, stroke, accent)
			}
			mid := row.y + row.size*.6
			left, right := row.x-17*scale, row.x-9*scale
			if row.style == rowChoice {
				graphics.line(rl.Vector2{X: left, Y: mid - 5*scale}, rl.Vector2{X: left - 8*scale, Y: mid}, stroke, accent)
				graphics.line(rl.Vector2{X: left - 8*scale, Y: mid}, rl.Vector2{X: left, Y: mid + 5*scale}, stroke, accent)
			}
			graphics.line(rl.Vector2{X: left, Y: mid - 5*scale}, rl.Vector2{X: right, Y: mid}, stroke, accent)
			graphics.line(rl.Vector2{X: right, Y: mid}, rl.Vector2{X: left, Y: mid + 5*scale}, stroke, accent)
		}
		switch row.style {
		case rowHeading:
			graphics.rectangle(rl.Rectangle{X: row.x, Y: row.y + row.size*1.18, Width: row.width, Height: scale}, brass)
		case rowSaving:
			graphics.ring(rl.Vector2{X: row.x - 13*scale, Y: row.y + 9*scale}, 4*scale, lamp)
		}
		graphics.text(font, row.text, rl.Vector2{X: row.x, Y: row.y}, row.size, scale, foreground)
	}
}
