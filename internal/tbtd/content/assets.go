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
	// AssetBackdrop and AssetTerrain name scene layers without encoding filenames.
	AssetBackdrop PresentationID = "ART-WORLD-BACKDROP"
	AssetTerrain  PresentationID = "ART-WORLD-TERRAIN"
	AssetSolCore  PresentationID = "ART-OBJECT-SOL-CORE"
)

const runtimeVisualInventory = `
bg-quay-back bg-stairs-back bg-loft-back bg-pier-back bg-annex-ward-back bg-pumps-back bg-hall-back bg-vault-back
terrain-quay terrain-stairs terrain-loft terrain-pier terrain-hall terrain-dropthrough
char-sol-core char-sol-arm-tarnished char-sol-leg-tarnished char-rook-core char-rook-arm char-rook-leg-pale char-rook-leg-dark prop-rook-hook
char-bailiff-core char-bailiff-arm char-bailiff-leg char-ansel-core char-ansel-leg char-ansel-down char-wren-sheet char-hale-sheet char-thessaly-sheet char-quay-worker char-hall-clerk
item-console-registry item-terminal-seal item-crate-sealed item-weight-block item-weight-plate item-offering-niche item-switch item-tally-chest item-tally-projectile item-target-marked
item-gate-toll item-gate-service-pier item-gate-pier clue-lock-plate-insert prop-emergency-release item-relay item-pickup-medical item-rail-cart prop-counter item-seal-panel item-interlock-arm`

const referenceVisualInventory = `concept-quay-l1 char-sol-sheet char-rook-sheet char-bailiff-set char-ansel-sheet`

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

// LoadVisualAssets reads independent authored visual requirements. An empty
// register is valid production input, not evidence of delivered artwork.
func LoadVisualAssets(ctx context.Context, filesystem fs.FS) (_ *VisualAssets, err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return nil, ErrInvalid.New("missing visual filesystem")
	}
	var register visualRegister
	if err = readLevelDocument(ctx, filesystem, "content/catalogue/visuals.json", &register); err != nil {
		return nil, err
	}
	if (register.SchemaVersion != assetRegisterSchemaVersion && register.SchemaVersion != visualInventorySchemaVersion) || register.Records == nil {
		return nil, ErrInvalid.New("invalid visual register")
	}
	records := register.Records
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	for i := range records {
		if records[i].Status == "" && register.SchemaVersion == assetRegisterSchemaVersion {
			records[i].Status = AssetProxy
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
		if len(record.Bindings) == 0 || record.LoadGroup != loadGroup(ctx, record.Bindings) {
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

	expected := make(map[string]AssetStatus)
	for _, id := range strings.Fields(runtimeVisualInventory) {
		expected[id] = AssetProxy
	}
	for _, id := range strings.Fields(referenceVisualInventory) {
		expected[id] = AssetReferenceOnly
	}
	if len(records) != len(expected) {
		return ErrInvalid.New("visual inventory must contain all %d canonical identities", len(expected))
	}
	manifest := &Manifest{}
	for _, record := range records {
		status, exists := expected[record.ID]
		if !exists || record.Status != status || record.Technical.ExportFormat != "RGBA PNG" {
			return ErrInvalid.New("%s: incorrect inventory identity, status or format", record.ID)
		}
		if status == AssetProxy && ((len(record.Keys) == 0 && len(record.ScopedKeys) == 0) || len(record.Bindings) == 0) {
			return ErrInvalid.New("%s: required image is unbound", record.ID)
		}
		if status == AssetReferenceOnly && (len(record.Keys) != 0 || len(record.ScopedKeys) != 0 || len(record.Bindings) != 0) {
			return ErrInvalid.New("%s: reference image has runtime bindings", record.ID)
		}
		manifest.Records = append(manifest.Records, ManifestRecord{ID: record.ID, Status: status, Bindings: record.Bindings, LoadGroup: loadGroup(ctx, record.Bindings), Visual: &record})
	}
	table, err := NewAssetBindings(ctx, manifest)
	if err != nil {
		return err
	}
	for _, level := range CanonicalRegistry(ctx).Levels {
		for _, key := range []PresentationID{
			AssetBackdrop, AssetTerrain, AssetSolCore,
			"ART-OBJECT-SOL-ARM", "ART-OBJECT-SOL-LEG", "ART-OBJECT-CONSOLE",
			PresentationID(StatePending), PresentationID(StateFailed), PresentationID(StateSaved), PresentationID(StateEvidenceReady),
			PresentationID(RejectionPrerequisite), PresentationID(RejectionActiveTicket),
		} {
			if _, _, ok := table.ResolveAsset(string(level.LoadGroup), key); !ok {
				return ErrInvalid.New("required visual binding is absent: %s/%s", level.ID, key)
			}
		}
	}
	// These are required compositions, not extra image jobs. Marker and document
	// text is drawn at runtime over the bound actor or prop. The tutorial strap
	// and dotted refuge boundaries are code-drawn geometry, not image bindings.
	for _, scene := range []struct {
		group string
		keys  []PresentationID
	}{
		{group: "level-lantern-quay", keys: []PresentationID{
			"ART-WORLD-DROPTHROUGH", "ART-OBJECT-WORKER", "ART-OBJECT-CLERK", "ART-OBJECT-BAILIFF-CORE", "ART-OBJECT-ROOK-CORE", "ART-OBJECT-CRATE", "ART-OBJECT-TOLL-OPEN",
			"TXT-LANTERN-QUAY-WORKER", "TXT-LANTERN-QUAY-STEADY-CRATE", "TXT-LANTERN-QUAY-GUARD", "TXT-LANTERN-QUAY-CLERK",
			"TXT-LANTERN-QUAY-CRATE", "TXT-LANTERN-QUAY-PAD", "TXT-LANTERN-QUAY-TERMINAL", "TXT-LANTERN-QUAY-TOLL", "TXT-LANTERN-QUAY-ROOK",
			PresentationID(StateTelegraph), PresentationID(StateActive),
		}},
		{group: "level-brass-stairs", keys: []PresentationID{"ART-WORLD-HALL-BACKDROP", "ART-WORLD-HALL-TERRAIN", "ART-OBJECT-ROOK-CORE", "ART-OBJECT-BAILIFF-CORE", "ART-OBJECT-RECEIVER", "ART-OBJECT-SWITCH", "ART-OBJECT-CART-RELEASED", PresentationID(RejectionRegenEvidence)}},
		{group: "level-tally-loft", keys: []PresentationID{"ART-OBJECT-WREN", "ART-OBJECT-ANSEL-CORE", "ART-OBJECT-TALLY-CHEST", "ART-OBJECT-TARGET", "ART-OBJECT-BLOCK", "ART-OBJECT-PLATE", PresentationID(StateDeparting)}},
		{group: "level-pier-nine", keys: []PresentationID{"ART-OBJECT-HISTORICAL-GATE-CLOSED", "ART-OBJECT-LOG-PLATE", "ART-OBJECT-EMERGENCY-HOUSING-EMPTY", "ART-OBJECT-SERVICE-GATE-OPEN", "ART-OBJECT-PLATE-HELD", "ART-OBJECT-ANSEL-DOWN", "TXT-PIER-NINE-ANSEL", PresentationID(StateFollowing), PresentationID(RejectionRegenEvidence)}},
		{group: "level-counting-house-gate", keys: []PresentationID{"ART-WORLD-HALL-BACKDROP", "ART-WORLD-HALL-TERRAIN", "ART-OBJECT-ROOK-WINDED", "ART-OBJECT-ROOK-HOOK-RESTING", "ART-OBJECT-RELAY", "ART-OBJECT-MEDICAL", "ART-OBJECT-TALLY-CHEST", "ART-OBJECT-SERVICE-GATE-OPEN", PresentationID(StateProtected), PresentationID(StateExposed), PresentationID(StateRecovery), PresentationID(StateDefeated), PresentationID(StateFollowing)}},
		{group: "level-suture-annex", keys: []PresentationID{"ART-OBJECT-THESSALY", "ART-OBJECT-BLOCK", "ART-OBJECT-PLATE", "ART-OBJECT-MEDICAL", "ART-OBJECT-COUNTER"}},
		{group: "level-drowned-pumps", keys: []PresentationID{"ART-OBJECT-WREN", "ART-OBJECT-ANSEL-CORE", "ART-OBJECT-BLOCK", "ART-OBJECT-SWITCH"}},
		{group: "level-counting-house-hall", keys: []PresentationID{"ART-OBJECT-HALE", "ART-OBJECT-ROOK-CORE", "ART-OBJECT-BAILIFF-CORE", "ART-OBJECT-CLERK", "ART-OBJECT-COUNTER"}},
		{group: "level-vault", keys: []PresentationID{"ART-OBJECT-CLERK", "ART-OBJECT-WREN", "ART-OBJECT-ANSEL-CORE", "ART-OBJECT-THESSALY", "ART-OBJECT-BLOCK", "ART-OBJECT-PLATE", "ART-OBJECT-TARGET", "ART-OBJECT-COUNTER"}},
		{group: "level-closing-seal", keys: []PresentationID{"ART-WORLD-HALL-BACKDROP", "ART-WORLD-HALL-TERRAIN", "ART-OBJECT-WREN", "ART-OBJECT-ANSEL-CORE", "ART-OBJECT-ROOK-CORE", "ART-OBJECT-HALE", "ART-OBJECT-CLERK", "ART-OBJECT-INTERLOCK-HOUSING", "ART-OBJECT-INTERLOCK-ARM", "ART-OBJECT-RELAY", "ART-OBJECT-MEDICAL", "ART-OBJECT-TALLY-CHEST", PresentationID(StateProtected), PresentationID(StateExposed), PresentationID(StateTelegraph), PresentationID(StateActive), PresentationID(StateSealed), PresentationID(RejectionSealed)}},
	} {
		for _, key := range scene.keys {
			if _, _, ok := table.ResolveAsset(scene.group, key); !ok {
				return ErrInvalid.New("required scene binding is absent: %s/%s", scene.group, key)
			}
		}
	}

	return nil
}
