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
	layer      layer
	key        content.PresentationID
	art        resolvedArt
	bounds     session.WorldRect
	support    session.WorldRect // authored bounds used to align painted scenery
	role       content.ObjectRole
	actor      actorKind
	mask       [4]bool
	bright     [4]bool
	facing     int
	state      content.StateKey
	prop       propKind
	marker     drawItem
	pose       content.PresentationID
	attackPose content.StateKey
	attackKey  content.PresentationID
	angle      float32
	mirror     bool
	pin        picturePoint
	looseState session.LooseLimbState
	joints     *pictureJoints
	piece      bool
	writ       bool
	tint       rl.Color
	fit        pictureFit
}

type directedFrame struct {
	group    string
	items    []directedItem
	proxy    bool
	geometry content.SectionGeometry
	arena    bool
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
	frame := directedFrame{group: group, arena: data.World.BossLocked}
	for _, section := range document.Level.Sections {
		if section.ID == data.World.Encounter {
			frame.geometry = section.Geometry
			break
		}
	}
	frame.arena = frame.arena || slices.ContainsFunc(levels.Bosses, func(boss content.BossSpec) bool {
		return boss.Level == data.World.Location && boss.Section == data.World.Encounter
	})
	add := func(item directedItem) {
		item.art = resolveArt(resolver, group, item.key)
		frame.proxy = frame.proxy || item.art.proxy
		frame.items = append(frame.items, item)
	}
	backgroundKey := content.AssetBackdrop
	if resolveArt(resolver, group, backgroundKey).id == "" {
		backgroundKey = document.Level.Name
	}
	add(directedItem{layer: layerBackground, key: backgroundKey})
	terrainKey := data.World.Background
	if terrainKey == "" {
		for _, section := range document.Level.Sections {
			if section.ID == data.World.Encounter {
				terrainKey = section.Name
				break
			}
		}
	}
	solidKey := content.AssetTerrain
	switch data.World.Location {
	case content.LevelSutureAnnex, content.LevelCountingHouseHall, content.LevelVault, content.LevelClosingSeal:
		solidKey = hallTerrain
	case content.LevelCountingHouseGate:
		if data.World.Encounter == "gate-offer" {
			solidKey = hallTerrain
		}
	}
	for _, terrain := range data.World.Terrain {
		key := solidKey
		for _, section := range document.Level.Sections {
			if section.ID == data.World.Encounter && slices.Contains(section.Geometry.OneWay, content.Rect(terrain)) {
				key = grateTerrain
				break
			}
		}
		if key == content.AssetTerrain && (data.World.Location == content.LevelBrassStairs || data.World.Location == content.LevelCountingHouseGate) &&
			resolveArt(resolver, group, key).proxy && !resolveArt(resolver, group, "ART-WORLD-STAIRS").proxy {
			key = "ART-WORLD-STAIRS"
		}
		if key == content.AssetTerrain && resolveArt(resolver, group, key).id == "" && terrainKey != "" {
			key = terrainKey
		}
		fit := pictureTilesAcross
		if key != grateTerrain && content.Rect(terrain) == frame.geometry.Floor {
			fit = pictureFloor
		}
		add(directedItem{layer: layerTerrain, key: key, bounds: terrain, fit: fit})
	}
	var filingFloor float64
	if data.World.Encounter == closingCounter {
		filingFloor = sectionFloor(document.Level.Sections, closingCounter)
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
		key := object.Presentation
		for _, marker := range data.World.Markers {
			matchesObject := marker.ID == string(object.ID)+":object" || (marker.ID == "" && marker.TextID == object.Presentation)
			if marker.Kind == "object" && matchesObject {
				bounds, state = marker.Bounds, marker.Key
			}
			if marker.ID == string(object.ID) && (marker.Kind == "gate" || marker.Kind == "actor" || marker.Kind == "boss") {
				state = marker.Key
				if marker.Kind == "actor" {
					bounds.X, bounds.Y = marker.Bounds.X-bounds.Width/2, marker.Bounds.Y
					if marker.TextID != "" {
						key = marker.TextID
					}
				}
			}
		}
		for _, relay := range data.Boss.Relays {
			if relay.ID == string(object.ID) && relay.Health == 0 {
				state = content.StateDefeated
			}
		}
		facing := placedFacing(key)
		for _, entity := range data.Entities {
			if object.Role != content.RoleActor || entity.ID != string(object.ID) {
				continue
			}
			point := interpolate(entity, data.World.Fraction)
			bounds.X, bounds.Y = point.X-bounds.Width/2, point.Y
			if entity.Facing != 0 {
				facing = entity.Facing
			}
		}
		if data.World.Encounter == closingCounter && object.Role == content.RoleActor {
			bounds.Y = filingFloor
		}
		if key == "TXT-LANTERN-QUAY-PAD" || key == "TXT-DROWNED-PUMPS-PAD" {
			shape := shapeDotted
			if state == content.StateActive || state == content.StateSaved {
				shape = shapeSafe
			}
			frame.items = append(frame.items, directedItem{layer: layerEssential, marker: drawItem{shape: shape, bounds: bounds}})
			continue
		}
		if object.Role == content.RoleRefuge {
			frame.items = append(frame.items, directedItem{layer: layerEssential, marker: drawItem{shape: shapeDotted, bounds: bounds}})
			continue
		}
		if key == "TXT-LANTERN-QUAY-STRAP" {
			if data.World.TutorialStrapReleased {
				continue
			}
			strap, ok := tutorialStrap(data, document.Level.Objects)
			if !ok {
				return directedFrame{}, content.ErrInvalid.New("tutorial strap requires crate and player anchors")
			}
			frame.items = append(frame.items, directedItem{layer: layerEssential, marker: strap})
			continue
		}
		art := resolveArt(resolver, group, key)
		item := directedItem{layer: layerInteractive, key: key, bounds: bounds, role: object.Role, prop: propIdentity(key, art.id), state: state, facing: facing, mask: [4]bool{true, true, true, true}}
		switch object.Role {
		case content.RoleActor:
			item.layer = layerActor
			item.actor = actorIdentity(key, art.id)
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
					item.attackPose, item.attackKey = content.StateKey(marker.State), marker.TextID
				}
			}
		}
		if item.prop == propHistoricalGate || item.prop == propEmptyRelease {
			item.layer = layerStatic
		}
		add(item)
		if item.role == content.RoleTerminal && data.World.Location != content.LevelClosingSeal {
			console := bounds
			console.X -= 28
			add(directedItem{layer: layerInteractive, key: registryConsole, bounds: console, state: item.state})
		}
	}
	if counter, ok := sceneCounter(data.World.Encounter); ok {
		if data.World.Encounter == closingCounter {
			counter.bounds.Y = filingFloor
		}
		add(counter)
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
			add(directedItem{layer: layerActor, key: key, pose: playerClip(data.Player), actor: actorSol, mask: data.Player.Limbs, bright: bright, facing: data.Player.Facing, bounds: session.WorldRect{X: point.X - playerHalfWidth, Y: point.Y, Width: 2 * playerHalfWidth, Height: playerHeight}})
			for _, hazard := range frame.geometry.Hazards {
				if atWaitingArea(point, hazard.Waiting) {
					frame.items = append(frame.items, directedItem{layer: layerEssential, marker: drawItem{bounds: farLanding(frame.geometry, hazard), edgeCue: true}})
				}
			}
		case "limb", "projectile":
			add(loosePicture(entity, point, data.World.Tick))
		}
	}
	for _, marker := range data.World.Markers {
		switch marker.Kind {
		case "pickup":
			add(directedItem{layer: layerInteractive, key: medicalPicture, bounds: marker.Bounds})
			continue
		case "restraint":
			add(directedItem{layer: layerInteractive, key: "ART-OBJECT-SERVICE-GATE-CLOSED", role: content.RoleGate, state: marker.Key, bounds: marker.Bounds})
			continue
		}
		shape := markerFor(marker)
		if shape == "" {
			return directedFrame{}, content.ErrInvalid.New("unknown directed marker %s", marker.Kind)
		}
		if marker.Kind == "object" || marker.Kind == "actor" {
			continue
		}
		liveTarget := (marker.Kind == "relay" || marker.Kind == "boss") && marker.Key != content.StateDefeated
		edgeCue := liveTarget || shape == shapeSerrated || shape == shapeActive
		item := drawItem{shape: shape, bounds: marker.Bounds, label: marker.Label, edgeCue: edgeCue}
		if marker.Kind == "interact" || marker.Kind == "interaction" {
			item.progress = data.Player.ChannelProgress
		}
		frame.items = append(frame.items, directedItem{layer: layerEssential, state: marker.Key, marker: item})
	}
	for _, area := range data.World.Landings {
		frame.items = append(frame.items, directedItem{layer: layerEssential, marker: drawItem{shape: shapeSafe, bounds: area, point: session.Point{X: area.X, Y: area.Y}, edgeCue: true}})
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
	graphics := renderer.graphics
	resolver := renderer.resolver
	if data.World.Location == content.LevelClosingSeal && data.World.Encounter == closingCounter && resolver != nil {
		resolver = closingFrameBindings{base: resolver}
	}
	frame, err := directedPlan(ctx, data, renderer.interfaceUI.levels, resolver)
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
	if err = renderer.camera.frameSection(ctx, position, data, frame, elapsed, access); err != nil {
		return input.Viewport{}, err
	}
	renderer.effects.observeHealth(data.World.Tick, data.Player.Health)
	viewport := renderer.camera.Viewport(width, height)
	worldView := renderer.menuView(renderer.shakenViewport(viewport, data.World.Tick, access), data.State, position)
	font, err := renderer.cache.Font(ctx, "FONT-NOTO-REGULAR")
	if err != nil {
		return viewport, err
	}
	items := worldPictures(ctx, frame, resolver, data, access.ReducedMotion)
	textures := make(map[string]rl.Texture2D)
	for i := range items {
		item := &items[i]
		if item.layer >= layerEssential || item.art.proxy || item.writ {
			continue
		}
		if _, loaded := textures[item.art.id]; loaded {
			continue
		}
		status, statusErr := renderer.cache.Status(ctx, item.art.id)
		if statusErr != nil {
			return viewport, statusErr
		}
		if status != content.AssetAccepted {
			item.art.proxy = true
			continue
		}
		exports, textureErr := renderer.cache.Texture(ctx, item.art.id)
		if textureErr != nil {
			return viewport, textureErr
		}
		if len(exports) != 1 || exports[0].ID == 0 || exports[0].Width <= 0 || exports[0].Height <= 0 {
			return viewport, content.ErrInvalid.New("%s: expected one runtime image", item.art.id)
		}
		textures[item.art.id] = exports[0]
	}
	fitPictureRigs(ctx, items, textures)
	air := renderer.effects.atmosphere(ctx, data, worldView, access)
	floor := frame.geometry.Floor.Y + frame.geometry.Floor.Height
	drawPicture := func(item directedItem) {
		switch {
		case item.writ:
			drawProxyRect(graphics, worldView, item.bounds, paper)
		case item.art.proxy:
			drawDirectedProxy(graphics, worldView, item, data.World.Location)
		default:
			drawWorldPicture(graphics, worldView, textures[item.art.id], item)
		}
	}

	graphics.beginScissor(int32(viewport.X), int32(viewport.Y), int32(viewport.Width), int32(viewport.Height))
	for len(items) > 0 && items[0].layer == layerBackground {
		drawPicture(items[0])
		items = items[1:]
	}
	air.rear(ctx, graphics, floor)
	for len(items) > 0 && items[0].layer == layerTerrain {
		drawPicture(items[0])
		items = items[1:]
	}
	air.shadows(ctx, graphics, frame.items, data.World)
	for len(items) > 0 && items[0].layer < layerEssential {
		drawPicture(items[0])
		items = items[1:]
	}
	air.front(ctx, graphics, data.World, floor)
	var labels []markerLabel
	for _, item := range items {
		if item.layer != layerEssential {
			continue
		}
		item.marker.pulse = warningPulse(data.World.Tick, item.state, access)
		switch data.State {
		case session.StateActive, session.StateSaving:
			// Place labels once the HUD and any saving notice are laid out.
			if label := paintMarker(graphics, worldView, font, item.marker, access.HighContrast); label.text != "" {
				labels = append(labels, label)
			}
		case session.StateScene, session.StatePause:
			// The strap is part of the encounter. Aim, refuge outlines and
			// interaction hints only make sense while the player has control.
			if item.marker.shape == shapeLine && len(item.marker.path) == 2 {
				// The sprite has transparent margins inside its interaction bounds.
				crate, collar := item.marker.path[0], item.marker.path[1]
				sign := 1.0
				if crate.X < collar.X {
					sign = -1
				}
				crate.X += sign * 3
				crate.Y -= 14
				collar.X -= sign * 10
				collar.Y += 4
				a, b := screenPoint(worldView, crate), screenPoint(worldView, collar)
				scale := float32(viewport.Width / LogicalWidth)
				graphics.line(a, b, 5*scale, ink)
				graphics.line(a, b, 3*scale, brass)
			}
		}
	}
	graphics.endScissor()
	screen, err := renderer.interfaceUI.Plan(ctx, view)
	if err != nil {
		return worldView, err
	}
	if err = renderer.drawScreenWithLabels(ctx, viewport, screen, data, labels); err != nil {
		return worldView, err
	}
	// The reticle stays above the HUD, but must not paint into letterboxing.
	if point, visible := reticlePoint(worldView, data.Aim, position); visible && data.State == session.StateActive {
		graphics.beginScissor(int32(viewport.X), int32(viewport.Y), int32(viewport.Width), int32(viewport.Height))
		drawReticleOn(graphics, point, float32(viewport.Width/LogicalWidth))
		graphics.endScissor()
	}
	return worldView, nil
}

// tutorialStrap is per-object geometry measured by directedPlan. Both ends use
// the same live world coordinates as the crate and Sol's visible collar.
func tutorialStrap(data session.FrameViewData, objects []content.LevelObject) (drawItem, bool) {
	var crate session.WorldRect
	found := false
	for _, object := range objects {
		if object.Section != data.World.Encounter || object.Presentation != "TXT-LANTERN-QUAY-STEADY-CRATE" {
			continue
		}
		crate = session.WorldRect{X: object.Bounds.X, Y: object.Bounds.Y, Width: object.Bounds.Width, Height: object.Bounds.Height}
		for _, marker := range data.World.Markers {
			if marker.Kind == "object" && marker.TextID == object.Presentation {
				crate = marker.Bounds
			}
		}
		found = true
		break
	}
	if !found {
		return drawItem{}, false
	}
	for _, entity := range data.Entities {
		if entity.Kind != "player" {
			continue
		}
		point := interpolate(entity, data.World.Fraction)
		crateX, collarX := crate.X, point.X+14
		if point.X > crate.X+crate.Width/2 {
			crateX, collarX = crate.X+crate.Width, point.X-14
		}
		return drawItem{shape: shapeLine, path: []session.Point{{X: crateX, Y: crate.Y + crate.Height}, {X: collarX, Y: point.Y + 46}}}, true
	}
	return drawItem{}, false
}

// Drawing helpers are per-item hot-loop work measured by drawLevel.
func drawDirectedProxy(graphics graphicsAPI, view input.Viewport, item directedItem, level content.LocationID) {
	if item.layer == layerBackground {
		drawBackdrop(graphics, view, level)
		return
	}
	if item.piece {
		color := slate
		if item.tint != rl.White {
			color = item.tint
		}
		drawProxyRect(graphics, view, item.bounds, color)
		return
	}
	if drawDirectedProp(graphics, view, item) {
		return
	}
	if item.actor != "" {
		for _, part := range directedRigParts(item) {
			bounds := part.bounds
			bounds.X += item.bounds.X + item.bounds.Width/2
			bounds.Y += item.bounds.Y
			if part.slot == slotLens {
				center := screenPoint(view, session.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2})
				graphics.ring(center, float32(bounds.Width*worldScale(view)/2), part.color)
				continue
			}
			if part.slot == slotCuff {
				top := screenPoint(view, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
				scale := float32(worldScale(view))
				graphics.outline(rl.Rectangle{X: top.X, Y: top.Y, Width: float32(bounds.Width) * scale, Height: float32(bounds.Height) * scale}, scale, part.color)
				continue
			}
			drawProxyRect(graphics, view, bounds, part.color)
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
		drawProxyRect(graphics, view, session.WorldRect{X: item.bounds.X, Y: item.bounds.Y + item.bounds.Height, Width: 60, Height: 6}, brass)
		return
	}
	drawProxyRect(graphics, view, item.bounds, color)
	drawTerrainEdgeOn(graphics, view, item.bounds)
	switch item.role {
	case content.RoleCrate, content.RoleTrolley:
		drawMarkerOn(graphics, view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeCross}, false)
	case content.RoleGate:
		drawMarkerOn(graphics, view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeHatch}, false)
	case content.RoleRefuge:
		drawMarkerOn(graphics, view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeDotted}, false)
	case content.RoleRefill:
		for i := 0; i < 5; i++ {
			drawProxyRect(graphics, view, session.WorldRect{X: item.bounds.X + float64(i)*6, Y: item.bounds.Y + 8, Width: 4, Height: 4}, paper)
		}
	case content.RoleCamera:
		drawMarkerOn(graphics, view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeRing}, false)
	case content.RoleTerminal, content.RoleConsole, content.RoleRecorder:
		bounds := item.bounds
		bounds.Y += bounds.Height * .6
		bounds.Height *= .3
		drawProxyRect(graphics, view, bounds, paper)
	case content.RolePlate, content.RolePad:
		drawMarkerOn(graphics, view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeDormant}, false)
	case content.RolePaddle, content.RoleFuse:
		drawMarkerOn(graphics, view, rl.Font{}, drawItem{bounds: item.bounds, shape: shapeRelay}, false)
	}
}

func drawProxyRect(graphics graphicsAPI, view input.Viewport, bounds session.WorldRect, color rl.Color) {
	top := screenPoint(view, session.Point{X: bounds.X, Y: bounds.Y + bounds.Height})
	scale := float32(worldScale(view))
	graphics.rectangle(rl.Rectangle{X: top.X, Y: top.Y, Width: float32(bounds.Width) * scale, Height: float32(bounds.Height) * scale}, color)
}

func drawBackdrop(graphics graphicsAPI, view input.Viewport, level content.LocationID) {
	color := deepTeal
	if level == content.LevelSutureAnnex {
		color = paper
	}
	graphics.rectangle(rl.Rectangle{X: float32(view.X), Y: float32(view.Y), Width: float32(view.Width), Height: float32(view.Height)}, color)
	// The proxy skyline, like the painted backdrop, stays behind the play plane.
	view.Zoom = 1
	view.Offset = input.Point{X: LogicalWidth / 2, Y: LogicalHeight / 2}
	view.Target.Y = 160
	irregular := level == content.LevelLanternQuay || level == content.LevelTallyLoft || level == content.LevelPierNine || level == content.LevelDrownedPumps
	for i := 0; i < 9; i++ {
		height := 300.0
		if irregular {
			height += float64((i * 73) % 160)
		}
		x := view.Target.X - 680 + float64(i)*160
		drawProxyRect(graphics, view, session.WorldRect{X: x, Y: -80, Width: 120, Height: height}, slate)
		drawProxyRect(graphics, view, session.WorldRect{X: x + 50, Y: 160, Width: 8, Height: 12}, lamp)
	}
}
