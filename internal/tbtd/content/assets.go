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

const assetRegisterSchemaVersion = 1

// ErrFinalMediaMissing distinguishes an undelivered export from invalid content.
var ErrFinalMediaMissing = errors.New("required final visual media is missing")

// VisualTechnical describes production constraints, not measurements of an export.
// Zero dimensions and empty paths, pivot and socket coordinates mean unresolved.
type VisualTechnical struct {
	SourcePath               string
	ExportPath               string
	LogicalWidth             int
	LogicalHeight            int
	Pivot                    string
	SourceScale              int
	ExportFormat             string
	ColorSpace               string
	AtlasMax                 int
	Padding                  int
	Extrusion                int
	StructuralUnit           int
	CollisionOverlayPreview  bool
	EditableLayers           bool
	SourceFormat             string
	ReferenceCharacterWidth  int
	ReferenceCharacterHeight int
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
	States             []string
	Palette            []string
	Technical          VisualTechnical
	Animation          *AnimationRequirement `json:"Animation,omitempty"`
	Effect             *EffectRequirement    `json:"Effect,omitempty"`
	FinalExportPresent bool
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
	if register.SchemaVersion != assetRegisterSchemaVersion || register.Records == nil {
		return nil, ErrInvalid.New("invalid visual register")
	}
	records := register.Records
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	for i, record := range records {
		if !validPresentationID(record.ID) || record.Kind == "" || strings.TrimSpace(record.Direction) == "" || (i > 0 && records[i-1].ID == record.ID) {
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
		if !record.FinalExportPresent {
			return fmt.Errorf("%s: %w", record.ID, ErrFinalMediaMissing)
		}
	}
	return nil
}
