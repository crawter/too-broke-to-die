// Copyright (C) 2026 crawter
// All rights reserved.

package render

import (
	"context"
	"slices"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/input"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
)

// AssetResolver is the explicit, borrowed presentation binding boundary.
// Unknown keys return ("", false, false); lookup never derives an asset name.
type AssetResolver interface {
	ResolveAsset(group string, key content.PresentationID) (assetID string, proxy bool, ok bool)
}

// Option supplies optional presentation dependencies without selecting a mode.
type Option func(*Renderer)

// WithAssetResolver supplies the content-owned table. The renderer borrows it.
func WithAssetResolver(resolver AssetResolver) Option {
	return func(renderer *Renderer) { renderer.resolver = resolver }
}

type resolvedArt struct {
	id    string
	proxy bool
}

// resolveArt is a pure per-item lookup measured by directedPlan. Shared keys
// are tried only when the level has no binding; loaded proxies remain proxies.
func resolveArt(resolver AssetResolver, group string, key content.PresentationID) resolvedArt {
	if resolver == nil {
		return resolvedArt{proxy: true}
	}
	id, proxy, ok := resolver.ResolveAsset(group, key)
	if !ok && group != "shared" {
		id, proxy, ok = resolver.ResolveAsset("shared", key)
	}
	if !ok || id == "" {
		return resolvedArt{proxy: true}
	}
	return resolvedArt{id: id, proxy: proxy}
}

type directedItem struct {
	layer  layer
	key    content.PresentationID
	art    resolvedArt
	bounds session.WorldRect
	role   content.ObjectRole
	actor  actorKind
	mask   [4]bool
	bright [4]bool
	facing int
	state  content.StateKey
	prop   propKind
	marker drawItem
}

type directedFrame struct {
	items []directedItem
	proxy bool
}

// directedPlan consumes published state and authored placements only. It does
// not decide whether a gate opens, a hit lands, or evidence has been saved.
func directedPlan(ctx context.Context, data session.FrameViewData, levels *content.LevelSet, resolver AssetResolver) (_ directedFrame, err error) {
	defer mon.Task()(&ctx)(&err)

	if levels == nil {
		return directedFrame{}, content.ErrInvalid.New("missing level presentation")
	}
	var document *content.LevelDocument
	for i := range levels.Levels {
		if levels.Levels[i].Level.ID == data.World.Location {
			document = &levels.Levels[i]
			break
		}
	}
	if document == nil {
		return directedFrame{}, content.ErrInvalid.New("unknown presentation level %s", data.World.Location)
	}
	group := string(document.Level.LoadGroup)
	frame := directedFrame{}
	add := func(item directedItem) {
		item.art = resolveArt(resolver, group, item.key)
		frame.proxy = frame.proxy || item.art.proxy
		frame.items = append(frame.items, item)
	}
	add(directedItem{layer: layerBackground, key: document.Level.Name})
	terrainKey := data.World.Background
	if terrainKey == "" {
		for _, section := range document.Level.Sections {
			if section.ID == data.World.Encounter {
				terrainKey = section.Name
				break
			}
		}
	}
	for _, terrain := range data.World.Terrain {
		add(directedItem{layer: layerTerrain, key: content.PresentationID(terrainKey), bounds: terrain})
	}
	for _, object := range document.Level.Objects {
		present := object.Section == data.World.Encounter
		if object.Role == content.RoleActor {
			present = slices.ContainsFunc(data.Entities, func(entity session.EntityView) bool { return entity.ID == string(object.ID) }) ||
				slices.ContainsFunc(data.World.Markers, func(marker session.WorldMarker) bool {
					return marker.ID == string(object.ID) && marker.Kind == "actor"
				})
			for _, spec := range levels.Bosses {
				if spec.TargetObject == object.ID && object.Section == data.World.Encounter {
					present = true
				}
			}
		}
		if !present {
			continue
		}
		bounds := session.WorldRect{X: object.Bounds.X, Y: object.Bounds.Y, Width: object.Bounds.Width, Height: object.Bounds.Height}
		state := object.State
		for _, marker := range data.World.Markers {
			if marker.TextID == object.Presentation && marker.Kind == "object" {
				bounds, state = marker.Bounds, marker.Key
			}
			if marker.ID == string(object.ID) && (marker.Kind == "gate" || marker.Kind == "actor" || marker.Kind == "boss") {
				state = marker.Key
				if marker.Kind == "actor" {
					bounds.X, bounds.Y = marker.Bounds.X-bounds.Width/2, marker.Bounds.Y
				}
			}
		}
		facing := 1
		for _, entity := range data.Entities {
			if entity.ID != string(object.ID) {
				continue
			}
			point := interpolate(entity, data.World.Fraction)
			bounds.X, bounds.Y = point.X-bounds.Width/2, point.Y
			facing = entity.Facing
		}
		art := resolveArt(resolver, group, content.PresentationID(object.Presentation))
		item := directedItem{layer: layerInteractive, key: object.Presentation, bounds: bounds, role: object.Role, prop: propIdentity(object.Presentation, art.id), state: state, facing: facing, mask: [4]bool{true, true, true, true}}
		switch object.Role {
		case content.RoleActor:
			item.layer = layerActor
			item.actor = actorIdentity(object.Presentation, art.id)
			for _, entity := range data.Entities {
				if entity.ID == string(object.ID) {
					item.mask = publishedMask(entity.Parts)
				}
			}
		case content.RolePad:
			item.layer = layerStatic
		}
		for _, spec := range levels.Bosses {
			if spec.TargetObject != object.ID {
				continue
			}
			if spec.Body == content.BossBodyEquipment {
				item.actor, item.prop = "", propInterlock
			} else {
				item.layer, item.actor = layerActor, actorRook
			}
			for _, marker := range data.World.Markers {
				if marker.ID == string(spec.ID) && marker.Kind == "boss" {
					item.state = marker.Key
				}
			}
		}
		if item.prop == propHistoricalGate || item.prop == propEmptyRelease {
			item.layer = layerStatic
		}
		add(item)
	}
	for _, entity := range data.Entities {
		point := interpolate(entity, data.World.Fraction)
		switch entity.Kind {
		case "player":
			key := entity.Asset
			if key == "" {
				key = playerClip(data.Player)
			}
			bright := data.Player.RegrownLimbs
			add(directedItem{layer: layerActor, key: content.PresentationID(key), actor: actorSol, mask: data.Player.Limbs, bright: bright, facing: data.Player.Facing, bounds: session.WorldRect{X: point.X - 14, Y: point.Y, Width: 28, Height: 64}})
		case "limb", "projectile":
			add(directedItem{layer: layerLoose, key: entity.Asset, bounds: session.WorldRect{X: point.X - 4, Y: point.Y, Width: 8, Height: 8}})
		}
	}
	for _, marker := range data.World.Markers {
		shape := markerFor(marker)
		if shape == "" {
			return directedFrame{}, content.ErrInvalid.New("unknown directed marker %s", marker.Kind)
		}
		if marker.Kind == "object" || marker.Kind == "actor" {
			continue
		}
		item := drawItem{shape: shape, bounds: marker.Bounds, label: marker.Label}
		if marker.Kind == "interact" || marker.Kind == "interaction" {
			item.progress = data.Player.ChannelProgress
		}
		frame.items = append(frame.items, directedItem{layer: layerEssential, state: marker.Key, marker: item})
	}
	if data.Aim.Visible {
		frame.items = append(frame.items, directedItem{layer: layerEssential, marker: drawItem{path: slices.Clone(data.Aim.Trajectory)}})
		if data.Aim.HasImpact {
			shape := impactShape(data.Aim.ImpactKind)
			if shape == "" {
				return directedFrame{}, content.ErrInvalid.New("unknown directed impact %s", data.Aim.ImpactKind)
			}
			frame.items = append(frame.items, directedItem{layer: layerEssential, marker: drawItem{shape: shape, point: data.Aim.Impact}})
		}
	}
	for _, effect := range data.World.Effects {
		if effect.Kind == "blood" {
			frame.items = append(frame.items, directedItem{layer: layerEffects, art: resolvedArt{proxy: true}, bounds: session.WorldRect{X: effect.Position.X, Y: effect.Position.Y, Width: 4, Height: 3}})
		}
	}
	for _, item := range frame.items {
		if !validItem(drawItem{bounds: item.bounds}) || !validItem(item.marker) {
			return directedFrame{}, content.ErrInvalid.New("invalid directed geometry")
		}
	}
	frame.items = append(frame.items, directedItem{layer: layerUI})
	slices.SortStableFunc(frame.items, func(a, b directedItem) int { return int(a.layer) - int(b.layer) })
	return frame, nil
}

func (renderer *Renderer) drawLevel(ctx context.Context, view session.FrameView, width, height int, elapsed time.Duration, access settings.Accessibility) (_ input.Viewport, err error) {
	defer mon.Task()(&ctx)(&err)

	data := view.Data(ctx)
	frame, err := directedPlan(ctx, data, renderer.interfaceUI.levels, renderer.resolver)
	if err != nil {
		return input.Viewport{}, err
	}
	renderer.enterWorld(ctx, data.World)
	var player *session.EntityView
	for i := range data.Entities {
		if data.Entities[i].Kind == "player" {
			player = &data.Entities[i]
			break
		}
	}
	if player == nil {
		return input.Viewport{}, content.ErrInvalid.New("directed world has no player")
	}
	position := interpolate(*player, data.World.Fraction)
	if err = renderer.camera.followLevel(ctx, position, data.Player.Velocity.X, elapsed, access, data.World.Landings); err != nil {
		return input.Viewport{}, err
	}
	viewport := renderer.camera.Viewport(width, height)
	font, err := renderer.cache.Font(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		return viewport, err
	}
	textures := make(map[string]rl.Texture2D)
	for i := range frame.items {
		item := &frame.items[i]
		if item.layer >= layerEssential || item.art.proxy {
			continue
		}
		status, statusErr := renderer.cache.Status(ctx, item.art.id)
		if statusErr != nil {
			return viewport, statusErr
		}
		if status == content.AssetProxy {
			item.art.proxy, frame.proxy = true, true
			continue
		}
		exports, textureErr := renderer.cache.Texture(ctx, item.art.id)
		if textureErr != nil {
			return viewport, textureErr
		}
		if len(exports) != 1 || exports[0].ID == 0 {
			return viewport, content.ErrInvalid.New("%s: expected one runtime image", item.art.id)
		}
		textures[item.art.id] = exports[0]
	}
	rl.BeginScissorMode(int32(viewport.X), int32(viewport.Y), int32(viewport.Width), int32(viewport.Height))
	for _, item := range frame.items {
		switch {
		case item.layer == layerUI:
			if err = renderer.drawInterface(ctx, view, viewport); err != nil {
				rl.EndScissorMode()
				return viewport, err
			}
		case item.layer == layerEssential:
			item.marker.pulse = warningPulse(data.World.Tick, item.state, access)
			drawMarker(viewport, font, item.marker, access.HighContrast)
		case item.art.proxy:
			drawDirectedProxy(viewport, item, data.World.Location)
		default:
			texture := textures[item.art.id]
			bounds := item.bounds
			if item.layer == layerBackground {
				bounds = session.WorldRect{X: viewport.Target.X - 640, Y: viewport.Target.Y - 360, Width: LogicalWidth, Height: LogicalHeight}
			}
			top := screenPoint(viewport, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
			scale := float32(viewport.Width / LogicalWidth)
			rl.DrawTexturePro(texture, rl.Rectangle{Width: float32(texture.Width), Height: float32(texture.Height)}, rl.Rectangle{X: top.X, Y: top.Y, Width: float32(bounds.Width) * scale, Height: float32(bounds.Height) * scale}, rl.Vector2{}, 0, rl.White)
		}
	}
	rl.EndScissorMode()
	if frame.proxy {
		drawProxyLabel(viewport, font)
	}
	return viewport, nil
}

// Drawing helpers are per-item hot-loop work measured by drawLevel.
func drawDirectedProxy(view input.Viewport, item directedItem, level content.LocationID) {
	if item.layer == layerBackground {
		drawBackdrop(view, level)
		return
	}
	if drawDirectedProp(view, item) {
		return
	}
	if item.actor != "" {
		for _, part := range rigParts(item.actor, item.mask, item.bright, item.facing, item.state) {
			bounds := part.bounds
			bounds.X += item.bounds.X + item.bounds.Width/2
			bounds.Y += item.bounds.Y
			if part.slot == slotLens {
				center := screenPoint(view, session.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2})
				rl.DrawCircleLinesV(center, float32(bounds.Width*view.Width/LogicalWidth/2), part.color)
				continue
			}
			if part.slot == slotCuff {
				top := screenPoint(view, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
				scale := float32(view.Width / LogicalWidth)
				rl.DrawRectangleLinesEx(rl.Rectangle{X: top.X, Y: top.Y, Width: float32(bounds.Width) * scale, Height: float32(bounds.Height) * scale}, scale, part.color)
				continue
			}
			drawProxyRect(view, bounds, part.color)
		}
		return
	}
	color := slate
	switch item.layer {
	case layerEffects:
		color = rl.Color{R: 65, G: 32, B: 34, A: 255}
	case layerTerrain:
		color = ink
	case layerLoose:
		color = brass
	}
	if item.role == content.RoleGate && (item.state == content.StateSaved || item.state == content.StateExposed) {
		drawProxyRect(view, session.WorldRect{X: item.bounds.X, Y: item.bounds.Y + item.bounds.Height, Width: 60, Height: 6}, brass)
		return
	}
	drawProxyRect(view, item.bounds, color)
	drawTerrainEdge(view, item.bounds)
	switch item.role {
	case content.RoleCrate, content.RoleTrolley:
		drawMarker(view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeCross}, false)
	case content.RoleGate:
		drawMarker(view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeHatch}, false)
	case content.RoleRefuge:
		drawMarker(view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeDotted}, false)
	case content.RoleRefill:
		for i := 0; i < 5; i++ {
			drawProxyRect(view, session.WorldRect{X: item.bounds.X + float64(i)*6, Y: item.bounds.Y + 8, Width: 4, Height: 4}, paper)
		}
	case content.RoleCamera:
		drawMarker(view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeRing}, false)
	case content.RoleTerminal, content.RoleConsole, content.RoleRecorder:
		bounds := item.bounds
		bounds.Y += bounds.Height * .6
		bounds.Height *= .3
		drawProxyRect(view, bounds, paper)
	case content.RolePlate, content.RolePad:
		drawMarker(view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeDormant}, false)
	case content.RolePaddle, content.RoleFuse:
		drawMarker(view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeRelay}, false)
	}
}

func drawProxyRect(view input.Viewport, bounds session.WorldRect, color rl.Color) {
	top := screenPoint(view, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
	scale := float32(view.Width / LogicalWidth)
	rl.DrawRectangleRec(rl.Rectangle{X: top.X, Y: top.Y, Width: float32(bounds.Width) * scale, Height: float32(bounds.Height) * scale}, color)
}

func drawBackdrop(view input.Viewport, level content.LocationID) {
	color := deepTeal
	if level == content.LevelSutureAnnex {
		color = paper
	}
	rl.DrawRectangleRec(rl.Rectangle{X: float32(view.X), Y: float32(view.Y), Width: float32(view.Width), Height: float32(view.Height)}, color)
	irregular := level == content.LevelLanternQuay || level == content.LevelTallyLoft || level == content.LevelPierNine || level == content.LevelDrownedPumps
	for i := 0; i < 9; i++ {
		height := 300.0
		if irregular {
			height += float64((i * 73) % 160)
		}
		x := view.Target.X - 680 + float64(i)*160
		drawProxyRect(view, session.WorldRect{X: x, Y: -80, Width: 120, Height: height}, slate)
		drawProxyRect(view, session.WorldRect{X: x + 50, Y: 160, Width: 8, Height: 12}, lamp)
	}
}

func drawProxyLabel(view input.Viewport, font rl.Font) {
	scale := float32(view.Width / LogicalWidth)
	point := rl.Vector2{X: float32(view.X) + 1040*scale, Y: float32(view.Y) + 694*scale}
	rl.DrawRectangleRec(rl.Rectangle{X: point.X - 4*scale, Y: point.Y - 2*scale, Width: 216 * scale, Height: 26 * scale}, ink)
	rl.DrawTextEx(font, "DEV PROXY ART", point, 20*scale, scale, paper)
}
