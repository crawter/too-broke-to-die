// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"sort"
	"strings"
)

const (
	assetRegisterSchemaVersion   = 1
	visualInventorySchemaVersion = 2
	visualRegisterPath           = "content/catalogue/visuals.json"
	// AssetBackdrop and AssetTerrain name scene layers without encoding filenames.
	AssetBackdrop PresentationID = "ART-WORLD-BACKDROP"
	AssetTerrain  PresentationID = "ART-WORLD-TERRAIN"
	AssetSolCore  PresentationID = "ART-OBJECT-SOL-CORE"
)

// ErrFinalMediaMissing distinguishes an undelivered export from invalid content.
var ErrFinalMediaMissing = errors.New("required final visual media is missing")

// VisualTechnical describes production constraints, not measurements of an export.
// Zero dimensions and empty paths, pivot and socket coordinates mean unresolved.
type VisualTechnical struct {
	SourcePath               string `json:",omitempty"`
	ExportPath               string `json:",omitempty"`
	LogicalWidth             int    `json:",omitempty"`
	LogicalHeight            int    `json:",omitempty"`
	Pivot                    string `json:",omitempty"`
	SourceScale              int    `json:",omitempty"`
	ExportFormat             string `json:",omitempty"`
	ColorSpace               string `json:",omitempty"`
	AtlasMax                 int    `json:",omitempty"`
	Padding                  int    `json:",omitempty"`
	Extrusion                int    `json:",omitempty"`
	StructuralUnit           int    `json:",omitempty"`
	CollisionOverlayPreview  bool   `json:",omitempty"`
	EditableLayers           bool   `json:",omitempty"`
	SourceFormat             string `json:",omitempty"`
	ReferenceCharacterWidth  int    `json:",omitempty"`
	ReferenceCharacterHeight int    `json:",omitempty"`
}

// AnimationMarker names a semantic simulation event. Timing is "milliseconds",
// "ticks", or "event"; a known zero offset is distinct from an event boundary.
type AnimationMarker struct {
	Event        string
	Milliseconds int
	Tick         int
	Timing       string
}

// SocketPosition is a required socket position. Resolved is false until an
// artist supplies coordinates; a resolved origin is not treated as missing.
type SocketPosition struct {
	Socket   string
	X        float64
	Y        float64
	Resolved bool
}

// AnimationRequirement records the authored reference timing and interruption
// contract. Zero duration means the action or scene determines the duration.
type AnimationRequirement struct {
	Poses             int
	PoseCountStatus   string
	PoseRequirements  []string
	DurationMS        int
	DurationMode      string
	MinimumTicks      int
	TickRate          int
	DrawingsPerSecond int
	Markers           []AnimationMarker
	Sockets           []string
	SocketPositions   []SocketPosition
	Layers            []string
	Interruptions     []string
}

// EffectRequirement captures limits and essential-feedback exclusions. Counts
// apply to decorative effects only, never to evidence or aftermath.
type EffectRequirement struct {
	HitSprayMaxMS           int
	RemovalSprayMaxMS       int
	DecorativeStainLimit    int
	RoomParticleLimit       int
	FadeOldestFirst         bool
	ExcludeEssentialMarkers bool
	ReducedPreservesHarm    bool
}

// VisualRecord is a production requirement, not an installed media file. No
// path, dimension, digest, authorship or delivery is inferred from its ID.
type VisualRecord struct {
	ID                 string
	Kind               string
	Direction          string
	Bindings           []string
	Keys               []PresentationID  `json:",omitempty"`
	ScopedKeys         []visualScopedKey `json:",omitempty"`
	Status             AssetStatus       `json:",omitempty"`
	States             []string          `json:",omitempty"`
	Palette            []string          `json:",omitempty"`
	Technical          VisualTechnical
	Animation          *AnimationRequirement `json:"Animation,omitempty"`
	Effect             *EffectRequirement    `json:"Effect,omitempty"`
	FinalExportPresent bool                  `json:",omitempty"`
}

// VisualAssets owns a validated, sorted set of independent visual requirements.
type VisualAssets struct {
	records []VisualRecord
}

type visualRegister struct {
	SchemaVersion int            `json:"schema_version"`
	Records       []VisualRecord `json:"records"`
}

// LoadVisualAssets reads authored picture bindings. Inventory records without
// an explicit status require a processed delivery when generating a manifest;
// the requirements register permits undelivered art.
func LoadVisualAssets(ctx context.Context, filesystem fs.FS) (_ *VisualAssets, err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return nil, ErrInvalid.New("missing visual filesystem")
	}
	var register visualRegister
	if err = readLevelDocument(ctx, filesystem, visualRegisterPath, &register); err != nil {
		return nil, err
	}
	if (register.SchemaVersion != assetRegisterSchemaVersion && register.SchemaVersion != visualInventorySchemaVersion) || register.Records == nil {
		return nil, ErrInvalid.New("invalid visual register")
	}
	records := register.Records
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	for i := range records {
		if records[i].Status == "" {
			records[i].Status = AssetProxy
			if register.SchemaVersion == visualInventorySchemaVersion {
				records[i].Status = AssetAccepted
			}
		}
		if register.SchemaVersion == visualInventorySchemaVersion && records[i].Technical.ExportFormat == "" {
			records[i].Technical.ExportFormat = "RGBA PNG"
		}
		record := records[i]
		validIdentity := validPresentationID(record.ID) || (register.SchemaVersion == visualInventorySchemaVersion && ValidCampaignID(record.ID))
		if !validIdentity || record.Kind == "" || strings.TrimSpace(record.Direction) == "" || (i > 0 && records[i-1].ID == record.ID) {
			return nil, ErrInvalid.New("invalid or duplicate visual record %q", record.ID)
		}
		if record.FinalExportPresent || record.Technical.SourcePath != "" || record.Technical.ExportPath != "" {
			return nil, ErrInvalid.New("%s: unverified final media", record.ID)
		}
		if record.Kind == "environment" && !validVisualPalette(record.Palette) {
			return nil, ErrInvalid.New("%s: invalid environment palette", record.ID)
		}
		if record.Animation != nil {
			if err = validateVisualAnimation(record); err != nil {
				return nil, ErrInvalid.Wrap(err)
			}
		}
		if record.Kind == "effect" && !validEffectRequirement(record.Effect) {
			return nil, ErrInvalid.New("%s: invalid effect limits", record.ID)
		}
	}
	if register.SchemaVersion == visualInventorySchemaVersion {
		if err = validateVisualInventory(ctx, records); err != nil {
			return nil, err
		}
		if err = validateVisualCatalogue(ctx, filesystem, records); err != nil {
			return nil, err
		}
	}
	return &VisualAssets{records: records}, nil
}

func validVisualPalette(colors []string) bool {
	if len(colors) != 4 {
		return false
	}
	for _, color := range colors {
		if len(color) != 7 || color[0] != '#' || strings.Trim(color[1:], "0123456789ABCDEFabcdef") != "" {
			return false
		}
	}
	return true
}

func validEffectRequirement(effect *EffectRequirement) bool {
	return effect != nil && effect.HitSprayMaxMS > 0 && effect.HitSprayMaxMS <= 400 && effect.RemovalSprayMaxMS > 0 && effect.RemovalSprayMaxMS <= 600 && effect.DecorativeStainLimit > 0 && effect.DecorativeStainLimit <= 48 && effect.RoomParticleLimit > 0 && effect.RoomParticleLimit <= 512 && effect.FadeOldestFirst && effect.ExcludeEssentialMarkers && effect.ReducedPreservesHarm
}

func validateVisualAnimation(record VisualRecord) error {
	clip := record.Animation
	if clip == nil || clip.DrawingsPerSecond != 12 || len(clip.PoseRequirements) == 0 || !allText(clip.PoseRequirements...) || len(clip.Interruptions) == 0 || !allText(clip.Interruptions...) {
		return fmt.Errorf("%s: incomplete animation requirements", record.ID)
	}
	if (clip.PoseCountStatus == "specified" && clip.Poses <= 0) || (clip.PoseCountStatus == "unresolved" && clip.Poses != 0) || (clip.PoseCountStatus != "specified" && clip.PoseCountStatus != "unresolved") {
		return fmt.Errorf("%s: invalid pose count", record.ID)
	}
	switch clip.DurationMode {
	case "fixed", "minimum", "maximum", "reference":
		if clip.DurationMS <= 0 {
			return fmt.Errorf("%s: invalid duration", record.ID)
		}
	case "event":
		if clip.DurationMS != 0 {
			return fmt.Errorf("%s: event duration must be unresolved", record.ID)
		}
	case "simulation":
		if clip.DurationMS <= 0 || clip.MinimumTicks <= 0 || clip.TickRate != 120 {
			return fmt.Errorf("%s: invalid simulation duration", record.ID)
		}
	default:
		return fmt.Errorf("%s: unknown duration mode", record.ID)
	}
	if len(clip.Markers) == 0 {
		return fmt.Errorf("%s: missing markers", record.ID)
	}
	seen := make(map[string]bool)
	for _, marker := range clip.Markers {
		if marker.Event == "" || seen[marker.Event] || marker.Milliseconds < 0 || marker.Tick < 0 {
			return fmt.Errorf("%s: invalid marker %s", record.ID, marker.Event)
		}
		seen[marker.Event] = true
		switch marker.Timing {
		case "event":
			if marker.Tick != 0 || marker.Milliseconds != 0 {
				return fmt.Errorf("%s: event marker has a numeric offset", record.ID)
			}
		case "milliseconds":
			if marker.Tick != 0 {
				return fmt.Errorf("%s: mixed marker units", record.ID)
			}
		case "ticks":
			if clip.TickRate != 120 || marker.Milliseconds != 0 || marker.Tick >= clip.MinimumTicks {
				return fmt.Errorf("%s: invalid tick marker", record.ID)
			}
		default:
			return fmt.Errorf("%s: unknown marker timing", record.ID)
		}
	}
	if record.Kind == "player-animation" {
		if !slices.Equal(clip.Sockets, []string{"LIM-LA", "LIM-RA", "LIM-LL", "LIM-RL"}) || !slices.Equal(clip.Layers, []string{"torso", "head", "sockets", "limbs"}) || len(clip.SocketPositions) != len(clip.Sockets) {
			return fmt.Errorf("%s: incomplete modular body", record.ID)
		}
		for i, position := range clip.SocketPositions {
			if position.Socket != clip.Sockets[i] || math.IsNaN(position.X) || math.IsNaN(position.Y) || math.IsInf(position.X, 0) || math.IsInf(position.Y, 0) || (!position.Resolved && (position.X != 0 || position.Y != 0)) {
				return fmt.Errorf("%s: invalid socket position", record.ID)
			}
		}
	}
	return nil
}

func copyVisual(record VisualRecord) VisualRecord {
	record.Bindings = slices.Clone(record.Bindings)
	record.Keys = slices.Clone(record.Keys)
	record.ScopedKeys = slices.Clone(record.ScopedKeys)
	record.States = slices.Clone(record.States)
	record.Palette = slices.Clone(record.Palette)
	if record.Animation != nil {
		clip := *record.Animation
		clip.Markers = slices.Clone(clip.Markers)
		clip.Sockets = slices.Clone(clip.Sockets)
		clip.SocketPositions = slices.Clone(clip.SocketPositions)
		clip.PoseRequirements = slices.Clone(clip.PoseRequirements)
		clip.Layers = slices.Clone(clip.Layers)
		clip.Interruptions = slices.Clone(clip.Interruptions)
		record.Animation = &clip
	}
	if record.Effect != nil {
		effect := *record.Effect
		record.Effect = &effect
	}
	return record
}

// Records returns sorted, isolated copies, suitable for manifest generation.
func (assets *VisualAssets) Records(ctx context.Context) []VisualRecord {
	defer mon.Task()(&ctx)(nil)
	result := make([]VisualRecord, len(assets.records))
	for i, record := range assets.records {
		result[i] = copyVisual(record)
	}
	return result
}

// Record looks up one stable identity and returns an isolated copy.
func (assets *VisualAssets) Record(id string) (VisualRecord, bool) {
	i, found := slices.BinarySearchFunc(assets.records, id, func(record VisualRecord, id string) int {
		return strings.Compare(record.ID, id)
	})
	if !found {
		return VisualRecord{}, false
	}
	return copyVisual(assets.records[i]), true
}

// RequireFinalMedia reports the first absent export without treating the valid
// production requirement itself as malformed. It cannot establish rights or
// perceptual qualification, even after a future media handoff.
func (assets *VisualAssets) RequireFinalMedia(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)
	if len(assets.records) == 0 {
		return fmt.Errorf("empty visual inventory: %w", ErrFinalMediaMissing)
	}
	for _, record := range assets.records {
		if !record.Status.Runtime() {
			continue
		}
		if !record.FinalExportPresent {
			return fmt.Errorf("%s: %w", record.ID, ErrFinalMediaMissing)
		}
	}
	return nil
}

// AssetBindings is an immutable lookup over validated explicit scopes and keys.
// Its zero value and a nil receiver resolve no assets. It owns no media handles.
type AssetBindings struct {
	entries map[assetLookupKey]assetResolution
	parts   map[assetLookupKey][]PresentationID
	groups  map[string]bool
}

type visualScopedKey struct {
	Scope string         `json:"scope"`
	Key   PresentationID `json:"key"`
}

type assetLookupKey struct {
	group string
	key   PresentationID
}

type assetResolution struct {
	id    string
	proxy bool
}

// NewAssetBindings snapshots the manifest's visual scopes, keys and statuses.
// Shared bindings are fallbacks, not overrides; a level may not shadow them.
// The presentation composition table associates independently bound art keys in
// one scope, primary asset first. Every part must resolve independently.
// No filename, presentation identity or gameplay rule is inferred from text.
func NewAssetBindings(ctx context.Context, manifest *Manifest) (_ *AssetBindings, err error) {
	defer mon.Task()(&ctx)(&err)

	if manifest == nil {
		return nil, ErrInvalid.New("missing binding manifest")
	}
	groups := map[string]string{string(SharedLoadGroup): string(SharedLoadGroup)}
	for _, level := range CanonicalRegistry(ctx).Levels {
		groups[string(level.ID)] = string(level.LoadGroup)
	}
	table := &AssetBindings{
		entries: make(map[assetLookupKey]assetResolution),
		parts:   make(map[assetLookupKey][]PresentationID),
		groups:  make(map[string]bool),
	}
	for _, group := range groups {
		table.groups[group] = true
	}
	seen := make(map[string]bool)
	var lookups []assetLookupKey
	for _, record := range manifest.Records {
		if record.Visual == nil {
			continue
		}
		if record.ID != record.Visual.ID || seen[record.ID] {
			return nil, ErrInvalid.New("%s: inconsistent or duplicate visual identity", record.ID)
		}
		seen[record.ID] = true
		if err = record.ValidateStatus(VerifyDevelopmentProxy); err != nil {
			return nil, err
		}
		keys := record.Visual.Keys
		if record.Visual.Status == AssetReferenceOnly && record.Status.Runtime() {
			return nil, ErrInvalid.New("%s: reference image cannot become runtime media", record.ID)
		}
		if !record.Status.Runtime() {
			if len(keys) != 0 || len(record.Visual.ScopedKeys) != 0 {
				return nil, ErrInvalid.New("%s: non-runtime image has runtime keys", record.ID)
			}
			continue
		}
		if len(keys) == 0 && len(record.Visual.ScopedKeys) == 0 {
			if ValidCampaignID(record.ID) {
				return nil, ErrInvalid.New("%s: required runtime image is unbound", record.ID)
			}
			continue // Independent production requirements have no runtime bindings.
		}
		if len(record.Bindings) == 0 || record.LoadGroup != visualLoadGroup(ctx, record.Visual, record.Bindings) {
			return nil, ErrInvalid.New("%s: missing scopes or incorrect load group", record.ID)
		}
		scopes := make(map[string]bool, len(record.Bindings))
		for _, scope := range record.Bindings {
			group, exists := groups[scope]
			if !exists || scopes[scope] {
				return nil, ErrInvalid.New("%s: unknown or duplicate asset scope %q", record.ID, scope)
			}
			scopes[scope] = true
			for _, key := range keys {
				if uiPictureKey(key) {
					continue
				}
				if !validPresentationID(string(key)) {
					return nil, ErrInvalid.New("%s: invalid asset key %q", record.ID, key)
				}
				lookup := assetLookupKey{group: group, key: key}
				if _, exists := table.entries[lookup]; exists {
					return nil, ErrInvalid.New("%s: duplicate or ambiguous binding %s/%s", record.ID, group, key)
				}
				table.entries[lookup] = assetResolution{id: record.ID, proxy: record.Status == AssetProxy}
				lookups = append(lookups, lookup)
			}
		}
		for _, key := range keys {
			if !uiPictureKey(key) {
				continue
			}
			lookup := assetLookupKey{group: string(SharedLoadGroup), key: key}
			if _, exists := table.entries[lookup]; exists || !validPresentationID(string(key)) {
				return nil, ErrInvalid.New("%s: invalid or duplicate interface binding %s", record.ID, key)
			}
			table.entries[lookup] = assetResolution{id: record.ID, proxy: record.Status == AssetProxy}
		}
		for _, scoped := range record.Visual.ScopedKeys {
			group, exists := groups[scoped.Scope]
			if !exists || !slices.Contains(record.Bindings, scoped.Scope) || !validPresentationID(string(scoped.Key)) {
				return nil, ErrInvalid.New("%s: invalid scoped key %s/%s", record.ID, scoped.Scope, scoped.Key)
			}
			lookup := assetLookupKey{group: group, key: scoped.Key}
			if _, exists := table.entries[lookup]; exists {
				return nil, ErrInvalid.New("%s: duplicate or ambiguous scoped key", record.ID)
			}
			table.entries[lookup] = assetResolution{id: record.ID, proxy: record.Status == AssetProxy}
			lookups = append(lookups, lookup)
		}
	}
	for _, lookup := range lookups {
		if lookup.group != string(SharedLoadGroup) {
			if _, exists := table.entries[assetLookupKey{group: string(SharedLoadGroup), key: lookup.key}]; exists {
				return nil, ErrInvalid.New("ambiguous shared and level binding %s", lookup.key)
			}
		}
	}

	// Composition membership is an explicit presentation contract, independent
	// of the serialized visual schema and the separate objects' positioning.
	for _, composition := range []struct {
		lookup assetLookupKey
		parts  []PresentationID
	}{
		{
			lookup: assetLookupKey{group: "level-counting-house-gate", key: "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED"},
			parts:  []PresentationID{"ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING"},
		},
	} {
		lookup := composition.lookup
		if _, exists := table.entries[lookup]; !exists {
			continue
		}
		for i, part := range composition.parts {
			id, _, exists := table.ResolveAsset(lookup.group, part)
			if !exists {
				return nil, ErrInvalid.New("invalid visual composition %s/%s: %s", lookup.group, lookup.key, part)
			}
			if i == 0 && id != table.entries[lookup].id {
				return nil, ErrInvalid.New("visual composition %s/%s must begin with its primary asset", lookup.group, lookup.key)
			}
		}
		table.parts[lookup] = slices.Clone(composition.parts)
	}

	return table, nil
}

// ResolveAssetParts returns the explicit art identities associated with a scoped
// presentation, primary asset first. Parts describe membership, not positioning;
// separately authored objects retain their own bounds. Unknown compositions have
// no parts. The returned slice is independent of the binding table.
func (bindings *AssetBindings) ResolveAssetParts(group string, key PresentationID) []PresentationID {
	if bindings == nil || !bindings.groups[group] {
		return nil
	}
	parts, exists := bindings.parts[assetLookupKey{group: group, key: key}]
	if !exists {
		parts = bindings.parts[assetLookupKey{group: string(SharedLoadGroup), key: key}]
	}
	return slices.Clone(parts)
}

// ResolveAsset resolves a typed object or state key within an explicit group,
// then the shared scope. Unknown groups do not acquire shared assets implicitly.
func (bindings *AssetBindings) ResolveAsset(group string, key PresentationID) (assetID string, proxy bool, ok bool) {
	if bindings == nil || !bindings.groups[group] {
		return "", false, false
	}
	value, found := bindings.entries[assetLookupKey{group: group, key: key}]
	if !found {
		value, found = bindings.entries[assetLookupKey{group: string(SharedLoadGroup), key: key}]
	}
	if !found {
		return "", false, false
	}
	return value.id, value.proxy, true
}

func validateVisualInventory(ctx context.Context, records []VisualRecord) (err error) {
	defer mon.Task()(&ctx)(&err)

	manifest := &Manifest{}
	for _, record := range records {
		if (record.Kind == "reference") != (record.Status == AssetReferenceOnly) || (!record.Status.Runtime() && record.Status != AssetReferenceOnly) || record.Technical.ExportFormat != "RGBA PNG" {
			return ErrInvalid.New("%s: incorrect picture role or format", record.ID)
		}
		if record.Status == AssetReferenceOnly && len(record.Bindings) != 0 {
			return ErrInvalid.New("%s: reference image has runtime scopes", record.ID)
		}
		manifest.Records = append(manifest.Records, ManifestRecord{
			ID: record.ID, Status: record.Status, Final: record.Status == AssetAccepted,
			Bindings: record.Bindings, LoadGroup: visualLoadGroup(ctx, &record, record.Bindings), Visual: &record,
		})
	}
	table, err := NewAssetBindings(ctx, manifest)
	if err != nil {
		return err
	}
	return validateSceneBindings(ctx, table)
}

// Scene requirements are independent of the register under validation: a
// removed key must not remove its own requirement. Authored object aliases and
// renderer-selected art and poses are included; text and code-drawn markers
// such as the tutorial strap, delivery pads and refuge outlines need no art.
func validateSceneBindings(ctx context.Context, table *AssetBindings) (err error) {
	defer mon.Task()(&ctx)(&err)

	const (
		hallFloor PresentationID = "ART-WORLD-HALL-TERRAIN"
		grate     PresentationID = "ART-WORLD-DROPTHROUGH"
		counter   PresentationID = "ART-OBJECT-COUNTER"
		medical   PresentationID = "ART-OBJECT-MEDICAL"
		wren      PresentationID = "ART-OBJECT-WREN"
		clerk     PresentationID = "ART-OBJECT-CLERK"
		worker    PresentationID = "ART-OBJECT-WORKER"
		hale      PresentationID = "ART-OBJECT-HALE"
		thessaly  PresentationID = "ART-OBJECT-THESSALY"
	)
	common := []PresentationID{
		AssetBackdrop, AssetSolCore, "ART-OBJECT-SOL-ARM", "ART-OBJECT-SOL-LEG",
		"ART-OBJECT-SOL-ARM-REGROWN", "ART-OBJECT-SOL-LEG-REGROWN", "ART-OBJECT-SOL-ARM-LOOSE", "ART-OBJECT-SOL-LEG-LOOSE",
		"ART-OBJECT-TALLY-PROJECTILE",
	}
	rook := []PresentationID{"ART-OBJECT-ROOK-CORE", "ART-OBJECT-ROOK-ARM", "ART-OBJECT-ROOK-LEG-LEFT", "ART-OBJECT-ROOK-LEG-RIGHT", "ART-OBJECT-ROOK-HOOK"}
	bailiff := []PresentationID{"ART-OBJECT-BAILIFF-CORE", "ART-OBJECT-BAILIFF-ARM", "ART-OBJECT-BAILIFF-LEG"}
	ansel := []PresentationID{"ART-OBJECT-ANSEL-CORE", "ART-OBJECT-ANSEL-LEG"}
	console := []PresentationID{"ART-OBJECT-CONSOLE", "ART-OBJECT-CONSOLE-IDLE", "ART-OBJECT-CONSOLE-HOLD", "ART-OBJECT-CERTIFICATION-TERMINAL"}
	grille := []PresentationID{"ART-OBJECT-SERVICE-GATE-CLOSED", "ART-OBJECT-SERVICE-GATE-OPEN"}
	switchArt := []PresentationID{"ART-OBJECT-SWITCH", "ART-OBJECT-SWITCH-ON"}
	block := []PresentationID{"ART-OBJECT-BLOCK", "ART-OBJECT-BLOCK-SETTLED"}
	plate := []PresentationID{"ART-OBJECT-PLATE", "ART-OBJECT-PLATE-HELD"}
	chest := []PresentationID{"ART-OBJECT-TALLY-CHEST", "ART-OBJECT-TALLY-CHEST-REFILL"}
	target := []PresentationID{"ART-OBJECT-TARGET", "ART-OBJECT-TARGET-HIT"}
	relay := []PresentationID{"ART-OBJECT-RELAY", "ART-OBJECT-RELAY-DISABLED"}

	scenes := map[LocationID][]PresentationID{
		LevelLanternQuay: slices.Concat(rook, bailiff, console, []PresentationID{
			AssetTerrain, grate, worker, clerk, counter, "ART-OBJECT-CRATE", "ART-OBJECT-CRATE-DELIVERED", "ART-OBJECT-TOLL-CLOSED", "ART-OBJECT-TOLL-OPEN",
			"TXT-LANTERN-QUAY-WORKER", "TXT-LANTERN-QUAY-STEADY-CRATE", "TXT-LANTERN-QUAY-GUARD", "TXT-LANTERN-QUAY-CLERK",
			"TXT-LANTERN-QUAY-CRATE", "TXT-LANTERN-QUAY-TERMINAL", "TXT-LANTERN-QUAY-TOLL", "TXT-LANTERN-QUAY-ROOK",
		}),
		LevelBrassStairs: slices.Concat(rook, bailiff, console, grille, switchArt, []PresentationID{
			AssetTerrain, grate, "ART-WORLD-STAIRS", "ART-OBJECT-RECEIVER", "ART-OBJECT-RECEIVER-HELD", "ART-OBJECT-CART", "ART-OBJECT-CART-RELEASED",
			"TXT-BRASS-STAIRS-ROOK", "TXT-BRASS-STAIRS-BAILIFF", "TXT-BRASS-STAIRS-RECEIVER", "TXT-BRASS-STAIRS-SWITCH",
			"TXT-BRASS-STAIRS-TERMINAL", "TXT-BRASS-STAIRS-CART-RELEASE", "TXT-BRASS-STAIRS-CART",
		}),
		LevelTallyLoft: slices.Concat(bailiff, ansel, console, grille, switchArt, block, plate, chest, target, []PresentationID{
			AssetTerrain, wren, "TXT-TALLY-LOFT-REFILL", "TXT-TALLY-LOFT-GUARD", "TXT-TALLY-LOFT-WREN", "TXT-TALLY-LOFT-TERMINAL", "TXT-TALLY-LOFT-RECORDER",
			"TXT-TALLY-LOFT-TARGET", "TXT-TALLY-LOFT-ANSEL", "TXT-TALLY-LOFT-DOOR-GUARD", "TXT-TALLY-LOFT-BLOCK", "TXT-TALLY-LOFT-PLATE", "TXT-TALLY-LOFT-LATCH", "TXT-TALLY-LOFT-GRILLE",
		}),
		LevelPierNine: slices.Concat(ansel, console, grille, switchArt, plate, []PresentationID{
			AssetTerrain, "ART-OBJECT-HISTORICAL-GATE-CLOSED", "ART-OBJECT-LOG-PLATE", "ART-OBJECT-EMERGENCY-HOUSING-EMPTY", "ART-OBJECT-ANSEL-DOWN",
			"TXT-PIER-NINE-ANSEL", "TXT-PIER-NINE-BOARDED", "TXT-PIER-NINE-PLATE", "TXT-PIER-NINE-HOUSING", "TXT-PIER-NINE-WEIGHT-PLATE",
			"TXT-PIER-NINE-MAINTENANCE", "TXT-PIER-NINE-LATCH", "TXT-PIER-NINE-TERMINAL", PresentationID(StateFollowing),
		}),
		LevelCountingHouseGate: slices.Concat(rook, ansel, console, grille, switchArt, block, plate, chest, relay, []PresentationID{
			AssetTerrain, hallFloor, "ART-WORLD-STAIRS", clerk, counter, medical, wren, "ART-OBJECT-ANSEL-DOWN", "ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING",
			"TXT-COUNTING-HOUSE-GATE-CLERK", "TXT-COUNTING-HOUSE-GATE-REFILL", "TXT-COUNTING-HOUSE-GATE-ROOK", "TXT-COUNTING-HOUSE-GATE-RELAY",
			"TXT-COUNTING-HOUSE-GATE-ARENA-EXIT", "TXT-COUNTING-HOUSE-GATE-ROOK-WINDED", "TXT-COUNTING-HOUSE-GATE-HOOK-RESTING", "TXT-COUNTING-HOUSE-GATE-ANSEL",
			"TXT-COUNTING-HOUSE-GATE-WREN", "TXT-COUNTING-HOUSE-GATE-BLOCK", "TXT-COUNTING-HOUSE-GATE-PLATE", "TXT-COUNTING-HOUSE-GATE-GRILLE",
			"TXT-COUNTING-HOUSE-GATE-LATCH", "TXT-COUNTING-HOUSE-GATE-TERMINAL", "TXT-COUNTING-HOUSE-GATE-ACT-EXIT", PresentationID(StateFollowing),
		}),
		LevelSutureAnnex: slices.Concat(ansel, grille, switchArt, block, plate, []PresentationID{
			hallFloor, thessaly, counter, medical, "ART-OBJECT-NURSE", "TXT-SUTURE-ANNEX-ANSEL", "TXT-SUTURE-ANNEX-NURSE", "TXT-SUTURE-ANNEX-THESSALY",
			"TXT-SUTURE-ANNEX-WEIGHT", "TXT-SUTURE-ANNEX-PLATE", "TXT-SUTURE-ANNEX-LATCH", "TXT-SUTURE-ANNEX-GATE",
		}),
		LevelDrownedPumps: slices.Concat(ansel, console, grille, switchArt, block, []PresentationID{
			AssetTerrain, wren, worker, "TXT-DROWNED-PUMPS-ANSEL", "TXT-DROWNED-PUMPS-WREN", "TXT-DROWNED-PUMPS-OPERATOR",
			"TXT-DROWNED-PUMPS-WEIGHT", "TXT-DROWNED-PUMPS-TERMINAL", "TXT-DROWNED-PUMPS-GATE",
		}),
		LevelCountingHouseHall: slices.Concat(rook, bailiff, []PresentationID{
			hallFloor, grate, hale, clerk, worker, counter, "TXT-HALL-CLERK", "TXT-HALL-CUSTOMER", "TXT-HALL-COUNTER", "TXT-HALL-PATROL",
			"TXT-HALL-HALE", "TXT-HALL-SETTLEMENT", "TXT-HALL-ROOK", "TXT-HALL-GUARD", "TXT-HALL-PAPERS",
		}),
		LevelVault: slices.Concat(ansel, console, grille, block, plate, chest, target, []PresentationID{
			hallFloor, clerk, wren, thessaly, counter, "ART-OBJECT-ARCHIVE-READER", "TXT-VAULT-CLERK", "TXT-VAULT-BLOCK", "TXT-VAULT-PLATE", "TXT-VAULT-GRILLE",
			"TXT-VAULT-TERMINAL", "TXT-VAULT-RECORDER", "TXT-VAULT-TARGET", "TXT-VAULT-REFILL", "TXT-VAULT-COPY-DOOR", "TXT-VAULT-WREN", "TXT-VAULT-ANSEL",
			"TXT-VAULT-THESSALY", "TXT-VAULT-TRAY", "TXT-VAULT-ATTACH", "TXT-VAULT-CHECKPOINT-DESK", "TXT-VAULT-FINAL-DOOR",
		}),
		LevelClosingSeal: slices.Concat(rook, ansel, grille, chest, relay, []PresentationID{
			hallFloor, wren, hale, clerk, counter, medical, "ART-OBJECT-INTERLOCK-HOUSING", "ART-OBJECT-INTERLOCK-ARM", "ART-OBJECT-INTERLOCK-ARM-STOPPED",
			"ART-OBJECT-CERTIFICATION-TERMINAL", "TXT-CLOSING-SEAL-WREN", "TXT-CLOSING-SEAL-ANSEL", "TXT-CLOSING-SEAL-ROOK", "TXT-CLOSING-SEAL-SAFE-DOOR",
			"TXT-CLOSING-SEAL-REFILL", "TXT-CLOSING-SEAL-HOUSING", "TXT-CLOSING-SEAL-RELAY", "TXT-CLOSING-SEAL-LOCK", "TXT-CLOSING-SEAL-CLERK",
			"TXT-CLOSING-SEAL-HALE", "TXT-CLOSING-SEAL-TERMINAL",
		}),
	}

	for _, level := range CanonicalRegistry(ctx).Levels {
		keys, ok := scenes[level.ID]
		if !ok {
			return ErrInvalid.New("missing scene visual requirements for %s", level.ID)
		}
		for _, set := range [][]PresentationID{common, keys} {
			for _, key := range set {
				if _, _, ok := table.ResolveAsset(string(level.LoadGroup), key); !ok {
					return ErrInvalid.New("required visual binding is absent: %s/%s", level.ID, key)
				}
			}
		}
	}
	return nil
}

func uiPictureKey(key PresentationID) bool {
	return strings.HasPrefix(string(key), "ART-UI-")
}

// Interface pictures can be drawn without an active world load group.
func visualLoadGroup(ctx context.Context, visual *VisualRecord, scopes []string) string {
	defer mon.Task()(&ctx)(nil)

	if slices.ContainsFunc(visual.Keys, uiPictureKey) {
		return string(SharedLoadGroup)
	}
	return loadGroup(ctx, scopes)
}
