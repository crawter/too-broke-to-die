// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// ManifestSchemaVersion identifies the asset-status manifest format.
const ManifestSchemaVersion = 2

// VerifyMode selects the delivery requirements for manifest validation.
type VerifyMode string

const (
	// VerifyDevelopmentProxy permits unresolved final delivery and rights evidence.
	VerifyDevelopmentProxy VerifyMode = "development-proxy"
	// VerifyRelease requires final delivery and rights evidence.
	VerifyRelease VerifyMode = "release"
)

// Validate rejects unknown modes, including the zero value.
func (mode VerifyMode) Validate() error {
	if mode != VerifyDevelopmentProxy && mode != VerifyRelease {
		return ErrInvalid.New("invalid manifest verification mode %q", mode)
	}
	return nil
}

// AssetStatus distinguishes runtime media from production references.
type AssetStatus string

const (
	AssetProxy         AssetStatus = "proxy"
	AssetReferenceOnly AssetStatus = "reference-only"
	AssetRejected      AssetStatus = "rejected"
	AssetAccepted      AssetStatus = "accepted"
)

// Runtime reports whether this status may participate in runtime loading.
func (status AssetStatus) Runtime() bool {
	return status == AssetProxy || status == AssetAccepted
}

// FileMetadata is calculated from a delivered file, never from its name.
type FileMetadata struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// TransitionMarker locates a named cue event in decoded runtime samples.
// An unresolved marker has Resolved false and Sample zero.
type TransitionMarker struct {
	Name     string `json:"name"`
	Sample   int64  `json:"sample"`
	Resolved bool   `json:"resolved"`
}

// AudioRequirement specifies a production target rather than a measured mix.
// Nil loop points are unresolved sample boundaries, not zero-length loops.
type AudioRequirement struct {
	EventOwner      string             `json:"event_owner"`
	Caption         string             `json:"caption"`
	Direction       string             `json:"direction"`
	Variations      int                `json:"variations"`
	Takes           int                `json:"takes"`
	DurationSeconds int                `json:"duration_seconds"`
	SourceFormat    string             `json:"source_format"`
	RuntimeFormat   string             `json:"runtime_format"`
	Channels        string             `json:"channels"`
	SampleRate      int                `json:"sample_rate"`
	TargetLoudness  string             `json:"target_loudness"`
	LoopStartSample *int64             `json:"loop_start_sample,omitempty"`
	LoopEndSample   *int64             `json:"loop_end_sample,omitempty"`
	Markers         []TransitionMarker `json:"markers,omitempty"`
	Transition      string             `json:"transition"`
	Tail            string             `json:"tail"`
}

// FontRequirement describes the independently shipped font weight.
type FontRequirement struct {
	Family            string `json:"family"`
	Weight            string `json:"weight"`
	Glyphs            string `json:"glyphs"`
	SizesPX           []int  `json:"sizes_px"`
	IntendedLicense   string `json:"intended_license"`
	LicenseObligation string `json:"license_obligation"`
}

// HandoffSocket identifies a resolved visual attachment point.
type HandoffSocket struct {
	Socket   string  `json:"socket"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Resolved bool    `json:"resolved"`
}

// VisualHandoff records measured logical geometry supplied by the producer.
// Sockets are empty for non-modular artwork; they never affect collision.
type VisualHandoff struct {
	LogicalWidth  int             `json:"logical_width"`
	LogicalHeight int             `json:"logical_height"`
	Pivot         string          `json:"pivot"`
	Sockets       []HandoffSocket `json:"sockets"`
}

// ManifestRecord is an independent presentation identity with explicit delivery state.
type ManifestRecord struct {
	ID                string             `json:"id"`
	Kind              string             `json:"kind"`
	Bindings          []string           `json:"bindings"`
	LoadGroup         string             `json:"load_group"`
	Format            string             `json:"format"`
	SourcePath        string             `json:"source_path"`
	SourceFile        *FileMetadata      `json:"source_file,omitempty"`
	ExportPath        string             `json:"export_path"`
	File              *FileMetadata      `json:"file,omitempty"`
	AdditionalExports []string           `json:"additional_exports,omitempty"`
	AdditionalFiles   []*FileMetadata    `json:"additional_files,omitempty"`
	Status            AssetStatus        `json:"status"`
	Final             bool               `json:"final"`
	Provenance        *Provenance        `json:"provenance,omitempty"`
	Visual            *VisualRecord      `json:"visual,omitempty"`
	VisualHandoff     *VisualHandoff     `json:"visual_handoff,omitempty"`
	Measurements      *ImageMeasurements `json:"measurements,omitempty"`
	Inspection        *VisualInspection  `json:"inspection,omitempty"`
	Audio             *AudioRequirement  `json:"audio,omitempty"`
	Font              *FontRequirement   `json:"font,omitempty"`
}

// ValidateStatus checks delivery-state invariants without reading media. Release
// refuses runtime proxies; reference-only and rejected records have no exports.
func (record ManifestRecord) ValidateStatus(mode VerifyMode) error {
	if err := mode.Validate(); err != nil {
		return err
	}
	if record.Final != (record.Status == AssetAccepted) {
		return ErrInvalid.New("%s: final must equal accepted status", record.ID)
	}
	switch record.Status {
	case AssetAccepted:
		return nil
	case AssetProxy, AssetReferenceOnly, AssetRejected:
		if record.ExportPath != "" || record.File != nil || len(record.AdditionalExports) != 0 || len(record.AdditionalFiles) != 0 {
			return ErrInvalid.New("%s: non-accepted record has runtime exports", record.ID)
		}
	default:
		return ErrInvalid.New("%s: invalid asset status %q", record.ID, record.Status)
	}
	if record.Status == AssetProxy {
		p := record.Provenance
		if record.SourcePath != "" || record.SourceFile != nil || record.Measurements != nil || record.VisualHandoff != nil || record.Inspection != nil {
			return ErrInvalid.New("%s: proxy has delivery or inspection claims", record.ID)
		}
		if p != nil && (p.Model != "" || p.Prompt != "" || len(p.ReferenceIDs) != 0 || p.Authorship != "" || p.SourceMaterial != "" || p.Review != "" || p.License != "" || p.Permission != "" || p.PerformerConsent != "" || p.Attribution != "" || len(p.Evidence) != 0 || len(p.Notices) != 0 || len(p.NoticeFiles) != 0 || p.ReviewStatus == "reviewed") {
			return ErrInvalid.New("%s: proxy has accepted provenance", record.ID)
		}
		if mode == VerifyRelease {
			return fmt.Errorf("%s: proxy runtime asset: %w", record.ID, ErrFinalMediaMissing)
		}
	}
	return nil
}

// MixPolicy specifies accessible mixing targets, not a measured final mix.
type MixPolicy struct {
	Controls          []string `json:"controls"`
	DefaultsPercent   []int    `json:"defaults_percent"`
	Priority          []string `json:"priority"`
	WarningMusicDB    int      `json:"warning_music_db"`
	WarningAmbienceDB int      `json:"warning_ambience_db"`
	DuckAttackMS      int      `json:"duck_attack_ms"`
	DuckReleaseMS     int      `json:"duck_release_ms"`
	DialogueMusicDB   int      `json:"dialogue_music_db"`
	ReferenceLUFS     int      `json:"reference_lufs"`
	PeakCeilingDBTP   int      `json:"peak_ceiling_dbtp"`
	Policy            string   `json:"policy"`
}

// CampaignIdentity maps an existing domain ID to its owning sources and references.
// It does not create an additional gameplay identity or reward.
type CampaignIdentity struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Bindings    []string        `json:"bindings"`
	SourceFiles []*FileMetadata `json:"source_files"`
}

// Manifest is a deterministic inventory, not evidence of final acceptance.
type Manifest struct {
	SchemaVersion  int                   `json:"schema_version"`
	ContentVersion string                `json:"content_version"`
	Mix            MixPolicy             `json:"mix"`
	MusicPolicy    string                `json:"music_policy"`
	Campaign       []CampaignIdentity    `json:"campaign"`
	Components     []ComponentProvenance `json:"components"`
	Records        []ManifestRecord      `json:"records"`

	installed bool
	// decodedPictures is an immutable, in-memory proof keyed by the exact
	// file metadata. It is never included in an encoded manifest.
	decodedPictures map[FileMetadata]struct{}
}

type mediaRegister struct {
	SchemaVersion int              `json:"schema_version"`
	Records       []ManifestRecord `json:"records"`
}

// GenerateManifest reads explicit media and provenance registers. Campaign
// authoring and locale documents are validated by their owning loaders, not
// fingerprinted as asset inputs. filesystem must confine symlinks to its root.
func GenerateManifest(ctx context.Context, filesystem fs.FS) (_ *Manifest, err error) {
	defer mon.Task()(&ctx)(&err)

	return generateManifest(ctx, filesystem, nil)
}

func generateManifest(ctx context.Context, filesystem fs.FS, decodedPictures map[FileMetadata]struct{}) (_ *Manifest, err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return nil, ErrInvalid.New("missing manifest filesystem")
	}
	visual, err := LoadVisualAssets(ctx, filesystem)
	if err != nil {
		return nil, err
	}
	manifest := &Manifest{
		SchemaVersion:  ManifestSchemaVersion,
		ContentVersion: ProductContentVersion,
		Campaign:       []CampaignIdentity{},
		Records:        []ManifestRecord{},
	}
	for _, item := range visual.Records(ctx) {
		itemCopy := item
		manifest.Records = append(manifest.Records, ManifestRecord{ID: item.ID, Kind: "visual", Bindings: item.Bindings, LoadGroup: visualLoadGroup(ctx, &itemCopy, item.Bindings), Format: item.Technical.ExportFormat, Status: item.Status, Final: item.Status == AssetAccepted, Visual: &itemCopy})
	}
	for _, name := range []string{"audio", "fonts"} {
		var register mediaRegister
		if err = readLevelDocument(ctx, filesystem, "content/catalogue/"+name+".json", &register); err != nil {
			return nil, err
		}
		if register.SchemaVersion != assetRegisterSchemaVersion || register.Records == nil {
			return nil, ErrInvalid.New("invalid %s register", name)
		}
		for _, record := range register.Records {
			if record.Provenance != nil || record.File != nil || record.SourceFile != nil || len(record.AdditionalFiles) != 0 {
				return nil, ErrInvalid.New("%s: delivery metadata belongs in the provenance register", record.ID)
			}
			if (name == "fonts" && (record.Kind != "font" || record.Font == nil || record.Audio != nil)) || (name == "audio" && (record.Audio == nil || record.Font != nil || !audioKind(record.Kind))) || record.Visual != nil {
				return nil, ErrInvalid.New("%s: invalid %s record", record.ID, name)
			}
			record.LoadGroup = loadGroup(ctx, record.Bindings)
			if record.Font != nil {
				record.LoadGroup = string(SharedLoadGroup)
			}
			manifest.Records = append(manifest.Records, record)
		}
	}
	var rights provenanceSource
	if err = readCampaignDocument(ctx, filesystem, "content/catalogue/provenance.json", &rights); err != nil {
		return nil, err
	}
	if err = applyProvenance(ctx, filesystem, manifest, rights); err != nil {
		return nil, err
	}
	for i := range manifest.Records {
		record := &manifest.Records[i]
		if record.Visual != nil && record.Visual.Status == AssetAccepted {
			if err = registerScheduledPicture(ctx, filesystem, record); err != nil {
				return nil, err
			}
		}
	}
	if err = registerSoundDelivery(ctx, filesystem, manifest); err != nil {
		return nil, err
	}
	sort.Slice(manifest.Records, func(i, j int) bool { return manifest.Records[i].ID < manifest.Records[j].ID })
	manifest.decodedPictures = decodedPictures
	if err = validateManifest(ctx, filesystem, manifest, false, nil); err != nil {
		return nil, err
	}
	manifest.decodedPictures = make(map[FileMetadata]struct{})
	for _, record := range manifest.Records {
		if record.Kind != "visual" || !record.Status.Runtime() {
			continue
		}
		if record.File != nil {
			manifest.decodedPictures[*record.File] = struct{}{}
		}
		for _, file := range record.AdditionalFiles {
			if file != nil {
				manifest.decodedPictures[*file] = struct{}{}
			}
		}
	}

	return manifest, nil
}

func audioKind(kind string) bool {
	switch kind {
	case "music", "ambience", "effect", "stinger", "vocal", "audio-tail", "audio-mix":
		return true
	default:
		return false
	}
}

func loadGroup(ctx context.Context, bindings []string) string {
	defer mon.Task()(&ctx)(nil)

	if slices.Contains(bindings, string(SharedLoadGroup)) {
		return string(SharedLoadGroup)
	}
	group := string(SharedLoadGroup)
	for _, level := range CanonicalRegistry(ctx).Levels {
		for _, binding := range bindings {
			if binding != string(level.ID) {
				continue
			}
			if group != string(SharedLoadGroup) {
				return string(SharedLoadGroup)
			}
			group = string(level.LoadGroup)
			break
		}
	}

	return group
}

// ManifestBytes encodes a stable, human-readable manifest.
func ManifestBytes(ctx context.Context, manifest *Manifest) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, Error.Wrap(err)
	}
	return append(data, '\n'), nil
}

func safeContentPath(path string) bool {
	return fs.ValidPath(path) && path != "." && !strings.ContainsAny(path, "\\:\x00") && (strings.HasPrefix(path, "content/") || strings.HasPrefix(path, "licenses/"))
}

func fingerprint(ctx context.Context, filesystem fs.FS, path string) (_ *FileMetadata, err error) {
	defer mon.Task()(&ctx)(&err)
	if !safeContentPath(path) && path != "THIRD-PARTY-NOTICES.txt" {
		return nil, ErrInvalid.New("unsafe path %q", path)
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	file, err := filesystem.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, Error.Wrap(fmt.Errorf("open %s: %w", path, err))
	}
	info, statErr := file.Stat()
	if statErr != nil {
		return nil, Error.Wrap(errors.Join(statErr, file.Close()))
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, ErrInvalid.Wrap(errors.Join(fmt.Errorf("%s: not a nonempty regular file", path), file.Close()))
	}
	hash := sha256.New()
	count, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return nil, Error.Wrap(errors.Join(copyErr, closeErr))
	}
	if count != info.Size() {
		return nil, ErrInvalid.New("%s: file changed while hashing", path)
	}
	return &FileMetadata{Path: path, Size: count, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

// vorbisSamples verifies a single complete Ogg stream and returns its final
// decoded-sample granule. It checks framing, packet order and page checksums;
// perceptual and full codec decoding remain production review responsibilities.
func vorbisSamples(ctx context.Context, filesystem fs.FS, path string) (_ int64, err error) {
	defer mon.Task()(&ctx)(&err)
	file, err := filesystem.Open(path)
	if err != nil {
		return 0, Error.Wrap(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	var serial, sequence uint32
	var packet []byte
	packetCount := 0
	continuation, ended := false, false
	var samples, maxBlock int64
	for {
		if err = ctx.Err(); err != nil {
			return 0, err
		}
		header := make([]byte, 27)
		_, readErr := io.ReadFull(file, header)
		if errors.Is(readErr, io.EOF) && ended {
			break
		}
		if readErr != nil || ended || string(header[:4]) != "OggS" || header[4] != 0 || header[5]&^byte(7) != 0 {
			return 0, ErrInvalid.New("%s: truncated or invalid Ogg page", path)
		}
		if (header[5]&1 != 0) != continuation || (sequence == 0 && header[5]&2 == 0) || (sequence != 0 && header[5]&2 != 0) {
			return 0, ErrInvalid.New("%s: invalid Ogg stream flags", path)
		}
		if sequence == 0 {
			serial = binary.LittleEndian.Uint32(header[14:18])
		}
		if binary.LittleEndian.Uint32(header[14:18]) != serial || binary.LittleEndian.Uint32(header[18:22]) != sequence {
			return 0, ErrInvalid.New("%s: invalid Ogg page sequence", path)
		}
		sequence++
		lacing := make([]byte, int(header[26]))
		if _, readErr = io.ReadFull(file, lacing); readErr != nil || len(lacing) == 0 {
			return 0, ErrInvalid.New("%s: truncated Ogg segment table", path)
		}
		size := 0
		for _, segment := range lacing {
			size += int(segment)
		}
		body := make([]byte, size)
		if _, readErr = io.ReadFull(file, body); readErr != nil {
			return 0, ErrInvalid.New("%s: truncated Ogg packet", path)
		}
		checksum := binary.LittleEndian.Uint32(header[22:26])
		clear(header[22:26])
		var crc uint32
		for _, part := range [][]byte{header, lacing, body} {
			for _, value := range part {
				crc ^= uint32(value) << 24
				for bit := 0; bit < 8; bit++ {
					if crc&0x80000000 != 0 {
						crc = crc<<1 ^ 0x04c11db7
					} else {
						crc <<= 1
					}
				}
			}
		}
		if crc != checksum {
			return 0, ErrInvalid.New("%s: invalid Ogg checksum", path)
		}
		offset := 0
		for _, segment := range lacing {
			end := offset + int(segment)
			if packetCount < 3 {
				if len(packet)+int(segment) > 1<<20 {
					return 0, ErrInvalid.New("%s: oversized Vorbis header", path)
				}
				packet = append(packet, body[offset:end]...)
			} else if len(packet) == 0 && end > offset {
				packet = append(packet, body[offset])
			}
			offset = end
			continuation = segment == 255
			if continuation {
				continue
			}
			if err = checkVorbisPacket(packet, packetCount); err != nil {
				return 0, ErrInvalid.Wrap(fmt.Errorf("%s: %w", path, err))
			}
			if packetCount == 0 {
				maxBlock = int64(1) << (packet[28] >> 4)
			}
			packetCount++
			packet = nil
		}
		granule := binary.LittleEndian.Uint64(header[6:14])
		if granule != math.MaxUint64 {
			if granule > math.MaxInt64 || int64(granule) < samples {
				return 0, ErrInvalid.New("%s: invalid Ogg granule", path)
			}
			samples = int64(granule)
		}
		ended = header[5]&4 != 0
		if ended && (continuation || packetCount < 5 || samples <= 0 || granule == math.MaxUint64) {
			return 0, ErrInvalid.New("%s: incomplete Vorbis audio", path)
		}
		// Each pair of audio packets contributes at most half the largest
		// declared block. Reject a forged granule even if its page CRC is valid.
		if ended && (samples-1)/(maxBlock/2) >= int64(packetCount-4) {
			return 0, ErrInvalid.New("%s: Vorbis granule exceeds packet capacity", path)
		}
	}
	return samples, nil
}

// vorbisBits reads the little-endian bit fields used by the Vorbis setup header.
// It never reads beyond the bounded packet assembled by vorbisSamples.
type vorbisSetupBits struct {
	data []byte
	pos  uint64
	bad  bool
}

func (bits *vorbisSetupBits) take(count uint) uint64 {
	if bits.bad || count > 32 || bits.pos+uint64(count) > uint64(len(bits.data))*8 {
		bits.bad = true
		return 0
	}
	var value uint64
	for i := uint(0); i < count; i++ {
		value |= uint64((bits.data[bits.pos/8]>>(bits.pos%8))&1) << i
		bits.pos++
	}
	return value
}

func (bits *vorbisSetupBits) skip(count uint64) {
	if bits.bad || count > uint64(len(bits.data))*8-bits.pos {
		bits.bad = true
		return
	}
	bits.pos += count
}

func vorbisILog(value uint64) uint {
	var result uint
	for value > 0 {
		result++
		value >>= 1
	}
	return result
}

func vorbisLookupValues(entries, dimensions uint64) uint64 {
	low, high := uint64(1), entries
	for low < high {
		candidate := low + (high-low+1)/2
		product := uint64(1)
		for i := uint64(0); i < dimensions && product <= entries; i++ {
			if product > entries/candidate {
				product = entries + 1
				break
			}
			product *= candidate
		}
		if product <= entries {
			low = candidate
		} else {
			high = candidate - 1
		}
	}
	return low
}

// validateVorbisSetup checks the complete setup structure and its references.
// Decoding audio packets and perceptual quality still require production review.
func validateVorbisSetup(data []byte) error {
	bits := &vorbisSetupBits{data: data}
	books := bits.take(8) + 1
	for book := uint64(0); book < books && !bits.bad; book++ {
		if bits.take(24) != 0x564342 {
			return fmt.Errorf("invalid Vorbis codebook sync")
		}
		dimensions, entries := bits.take(16), bits.take(24)
		if bits.bad || dimensions == 0 || entries == 0 {
			return fmt.Errorf("invalid Vorbis codebook dimensions")
		}
		if bits.take(1) != 0 {
			length := bits.take(5) + 1
			for assigned := uint64(0); assigned < entries && !bits.bad; length++ {
				if length > 32 {
					return fmt.Errorf("invalid ordered codebook")
				}
				count := bits.take(vorbisILog(entries - assigned))
				if count > entries-assigned {
					return fmt.Errorf("invalid ordered codebook count")
				}
				assigned += count
			}
		} else {
			sparse := bits.take(1) != 0
			if !sparse {
				bits.skip(entries * 5)
			} else {
				for entry := uint64(0); entry < entries && !bits.bad; entry++ {
					if bits.take(1) != 0 {
						bits.take(5)
					}
				}
			}
		}
		lookup := bits.take(4)
		if lookup > 2 {
			return fmt.Errorf("invalid Vorbis lookup type")
		}
		if lookup != 0 {
			bits.take(32)
			bits.take(32)
			valueBits := bits.take(4) + 1
			bits.take(1)
			values := entries * dimensions
			if lookup == 1 {
				values = vorbisLookupValues(entries, dimensions)
			}
			bits.skip(values * valueBits)
		}
	}
	times := bits.take(6) + 1
	for i := uint64(0); i < times && !bits.bad; i++ {
		if bits.take(16) != 0 {
			return fmt.Errorf("invalid Vorbis time transform")
		}
	}
	floors := bits.take(6) + 1
	for floor := uint64(0); floor < floors && !bits.bad; floor++ {
		switch bits.take(16) {
		case 0:
			bits.skip(8 + 16 + 16 + 6 + 8)
			count := bits.take(4) + 1
			for i := uint64(0); i < count && !bits.bad; i++ {
				if bits.take(8) >= books {
					return fmt.Errorf("invalid Vorbis floor book")
				}
			}
		case 1:
			count := bits.take(5)
			partitions := make([]uint64, count)
			var classes uint64
			for i := range partitions {
				partitions[i] = bits.take(4)
				classes = max(classes, partitions[i]+1)
			}
			dimensions := make([]uint64, classes)
			for i := range dimensions {
				dimensions[i] = bits.take(3) + 1
				subclasses := bits.take(2)
				if subclasses > 0 && bits.take(8) >= books {
					return fmt.Errorf("invalid Vorbis floor masterbook")
				}
				for j := uint64(0); j < uint64(1)<<subclasses && !bits.bad; j++ {
					book := bits.take(8)
					if book > books {
						return fmt.Errorf("invalid Vorbis floor subclass book")
					}
				}
			}
			bits.take(2)
			rangeBits := bits.take(4)
			for _, class := range partitions {
				bits.skip(dimensions[class] * rangeBits)
			}
		default:
			return fmt.Errorf("invalid Vorbis floor type")
		}
	}
	residues := bits.take(6) + 1
	for residue := uint64(0); residue < residues && !bits.bad; residue++ {
		if bits.take(16) > 2 {
			return fmt.Errorf("invalid Vorbis residue type")
		}
		bits.skip(24 + 24 + 24)
		count := bits.take(6) + 1
		if bits.take(8) >= books {
			return fmt.Errorf("invalid Vorbis residue classbook")
		}
		cascades := make([]uint64, count)
		for i := range cascades {
			cascades[i] = bits.take(3)
			if bits.take(1) != 0 {
				cascades[i] |= bits.take(5) << 3
			}
		}
		for _, cascade := range cascades {
			for i := uint(0); i < 8; i++ {
				if cascade&(1<<i) != 0 && bits.take(8) >= books {
					return fmt.Errorf("invalid Vorbis residue book")
				}
			}
		}
	}
	mappings := bits.take(6) + 1
	for mapping := uint64(0); mapping < mappings && !bits.bad; mapping++ {
		if bits.take(16) != 0 {
			return fmt.Errorf("invalid Vorbis mapping type")
		}
		submaps := uint64(1)
		if bits.take(1) != 0 {
			submaps = bits.take(4) + 1
		}
		if bits.take(1) != 0 {
			steps := bits.take(8) + 1
			for i := uint64(0); i < steps && !bits.bad; i++ {
				// Stereo has one bit per channel index.
				magnitude, angle := bits.take(1), bits.take(1)
				if magnitude == angle {
					return fmt.Errorf("invalid Vorbis coupling")
				}
			}
		}
		if bits.take(2) != 0 {
			return fmt.Errorf("invalid Vorbis mapping reserved bits")
		}
		if submaps > 1 {
			for channel := 0; channel < 2; channel++ {
				if bits.take(4) >= submaps {
					return fmt.Errorf("invalid Vorbis channel mapping")
				}
			}
		}
		for i := uint64(0); i < submaps && !bits.bad; i++ {
			if bits.take(8) != 0 || bits.take(8) >= floors || bits.take(8) >= residues {
				return fmt.Errorf("invalid Vorbis submap")
			}
		}
	}
	modes := bits.take(6) + 1
	for mode := uint64(0); mode < modes && !bits.bad; mode++ {
		bits.take(1)
		windowType := bits.take(16)
		if windowType != 0 || bits.take(16) != 0 || bits.take(8) >= mappings {
			return fmt.Errorf("invalid Vorbis mode")
		}
	}
	if bits.take(1) != 1 || bits.bad {
		return fmt.Errorf("truncated Vorbis setup or missing framing bit")
	}
	return nil
}

func checkVorbisPacket(packet []byte, index int) error {
	if index >= 3 {
		if len(packet) == 0 || packet[0]&1 != 0 {
			return fmt.Errorf("invalid Vorbis audio packet")
		}
		return nil
	}
	if len(packet) < 7 || packet[0] != []byte{1, 3, 5}[index] || string(packet[1:7]) != "vorbis" {
		return fmt.Errorf("invalid Vorbis header packet")
	}
	if index == 0 {
		if len(packet) != 30 || binary.LittleEndian.Uint32(packet[7:11]) != 0 || packet[11] != 2 || binary.LittleEndian.Uint32(packet[12:16]) != 48000 || packet[28]&15 < 6 || packet[28]&15 > packet[28]>>4 || packet[28]>>4 > 13 || packet[29] != 1 {
			return fmt.Errorf("invalid Vorbis identification")
		}
	} else if index == 1 {
		if len(packet) < 16 {
			return fmt.Errorf("truncated Vorbis comments")
		}
		offset := uint64(11) + uint64(binary.LittleEndian.Uint32(packet[7:11]))
		if offset+4 > uint64(len(packet)) {
			return fmt.Errorf("truncated Vorbis vendor")
		}
		count := binary.LittleEndian.Uint32(packet[offset : offset+4])
		offset += 4
		for i := uint32(0); i < count; i++ {
			if offset+4 > uint64(len(packet)) {
				return fmt.Errorf("truncated Vorbis comments")
			}
			size := binary.LittleEndian.Uint32(packet[offset : offset+4])
			offset += 4 + uint64(size)
			if offset > uint64(len(packet)) {
				return fmt.Errorf("truncated Vorbis comment")
			}
		}
		if offset+1 != uint64(len(packet)) || packet[offset] != 1 {
			return fmt.Errorf("invalid Vorbis comment framing")
		}
	} else if err := validateVorbisSetup(packet[7:]); err != nil {
		return err
	}
	return nil
}

// validateFont checks the complete sfnt directory and essential table bounds.
// Glyph design and linguistic coverage still require production review.
func validateFont(data []byte) error {
	if len(data) < 12 || (string(data[:4]) != "\x00\x01\x00\x00" && string(data[:4]) != "OTTO" && string(data[:4]) != "true") {
		return fmt.Errorf("invalid font header")
	}
	count := int(binary.BigEndian.Uint16(data[4:6]))
	if count == 0 || count > 4096 || 12+16*count > len(data) {
		return fmt.Errorf("truncated font directory")
	}
	type table struct{ start, end int }
	tables := make(map[string]table, count)
	var ranges []table
	for i := 0; i < count; i++ {
		entry := data[12+i*16 : 28+i*16]
		tag := string(entry[:4])
		offset, length := uint64(binary.BigEndian.Uint32(entry[8:12])), uint64(binary.BigEndian.Uint32(entry[12:16]))
		if _, exists := tables[tag]; exists || length == 0 || offset%4 != 0 || offset < uint64(12+16*count) || offset+length > uint64(len(data)) {
			return fmt.Errorf("invalid font table %q", tag)
		}
		item := table{start: int(offset), end: int(offset + length)}
		tables[tag] = item
		ranges = append(ranges, item)
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].start < ranges[j].start })
	for i := 1; i < len(ranges); i++ {
		if ranges[i].start < ranges[i-1].end {
			return fmt.Errorf("overlapping font tables")
		}
	}
	for _, required := range []struct {
		tag     string
		minimum int
	}{{"cmap", 12}, {"head", 54}, {"hhea", 36}, {"hmtx", 4}, {"maxp", 6}, {"name", 6}} {
		item, ok := tables[required.tag]
		if !ok || item.end-item.start < required.minimum {
			return fmt.Errorf("missing or truncated font table %s", required.tag)
		}
	}
	head := tables["head"]
	if binary.BigEndian.Uint32(data[head.start+12:head.start+16]) != 0x5f0f3cf5 {
		return fmt.Errorf("invalid font head magic")
	}
	maxp := tables["maxp"]
	glyphs := int(binary.BigEndian.Uint16(data[maxp.start+4 : maxp.start+6]))
	hhea := tables["hhea"]
	metrics := int(binary.BigEndian.Uint16(data[hhea.start+34 : hhea.start+36]))
	hmtx := tables["hmtx"]
	if glyphs == 0 || metrics == 0 || metrics > glyphs || hmtx.end-hmtx.start < 4*metrics+2*(glyphs-metrics) {
		return fmt.Errorf("invalid font metrics")
	}
	cmap := tables["cmap"]
	cmapData := data[cmap.start:cmap.end]
	encodings := int(binary.BigEndian.Uint16(cmapData[2:4]))
	if binary.BigEndian.Uint16(cmapData[:2]) != 0 || encodings == 0 || 4+8*encodings > len(cmapData) {
		return fmt.Errorf("invalid font cmap")
	}
	for i := 0; i < encodings; i++ {
		offset := uint64(binary.BigEndian.Uint32(cmapData[8+i*8 : 12+i*8]))
		if offset < uint64(4+8*encodings) || offset+4 > uint64(len(cmapData)) {
			return fmt.Errorf("invalid font cmap subtable")
		}
		format := binary.BigEndian.Uint16(cmapData[offset : offset+2])
		var length uint64
		if format == 12 || format == 13 {
			if offset+8 > uint64(len(cmapData)) {
				return fmt.Errorf("truncated font cmap subtable")
			}
			length = uint64(binary.BigEndian.Uint32(cmapData[offset+4 : offset+8]))
		} else {
			length = uint64(binary.BigEndian.Uint16(cmapData[offset+2 : offset+4]))
		}
		if length < 4 || offset+length > uint64(len(cmapData)) {
			return fmt.Errorf("truncated font cmap subtable")
		}
	}
	if string(data[:4]) == "OTTO" {
		if _, cff := tables["CFF "]; !cff {
			if _, cff2 := tables["CFF2"]; !cff2 {
				return fmt.Errorf("missing font outlines")
			}
		}
	} else {
		loca, hasLoca := tables["loca"]
		glyf, hasGlyf := tables["glyf"]
		format := binary.BigEndian.Uint16(data[head.start+50 : head.start+52])
		if !hasLoca || !hasGlyf || format > 1 {
			return fmt.Errorf("missing font outlines")
		}
		width := 2
		if format == 1 {
			width = 4
		}
		if loca.end-loca.start < (glyphs+1)*width {
			return fmt.Errorf("truncated font loca")
		}
		var previous uint32
		for i := 0; i <= glyphs; i++ {
			pos := loca.start + i*width
			var offset uint32
			if width == 2 {
				offset = uint32(binary.BigEndian.Uint16(data[pos:pos+2])) * 2
			} else {
				offset = binary.BigEndian.Uint32(data[pos : pos+4])
			}
			if offset < previous || uint64(offset) > uint64(glyf.end-glyf.start) {
				return fmt.Errorf("invalid font glyph offset")
			}
			previous = offset
		}
	}
	return nil
}

// validateMediaHeader rejects obvious substitutions and technical mismatches.
// Listening, glyph coverage and full decoder validation remain manual handoff work.
func validateMediaHeader(ctx context.Context, filesystem fs.FS, path, kind string, source bool) (err error) {
	defer mon.Task()(&ctx)(&err)
	file, err := filesystem.Open(path)
	if err != nil {
		return Error.Wrap(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return Error.Wrap(err)
	}
	if kind == "font" && !source {
		if info.Size() > 32<<20 {
			return ErrInvalid.New("%s: font exceeds size limit", path)
		}
		data, readErr := io.ReadAll(file)
		if readErr != nil {
			return Error.Wrap(readErr)
		}
		if err = validateFont(data); err != nil {
			return ErrInvalid.Wrap(fmt.Errorf("%s: %w", path, err))
		}
		return nil
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 65536))
	if readErr != nil {
		return Error.Wrap(readErr)
	}
	if kind == "text" || kind == "audio-score" || (source && kind != "music" && kind != "ambience" && kind != "effect" && kind != "stinger" && kind != "vocal" && kind != "audio-tail" && kind != "audio-mix") {
		return nil
	}
	if !source && (kind == "music" || kind == "ambience") {
		if len(data) < 27 || string(data[:4]) != "OggS" || data[4] != 0 {
			return ErrInvalid.New("%s: invalid Ogg header", path)
		}
		start := 27 + int(data[26])
		if len(data) < start+30 || string(data[start:start+7]) != "\x01vorbis" || (data[start+11] != 1 && data[start+11] != 2) || binary.LittleEndian.Uint32(data[start+12:start+16]) != 48000 {
			return ErrInvalid.New("%s: expected 48 kHz mono or stereo Vorbis", path)
		}
		return nil
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" || int64(binary.LittleEndian.Uint32(data[4:8]))+8 != info.Size() {
		return ErrInvalid.New("%s: invalid WAV header", path)
	}
	bits := uint16(16)
	if source {
		bits = 24
	}
	foundFormat, foundData := false, false
	var blockAlign uint16
	var byteRate uint32
	for offset := 12; offset+8 <= len(data); {
		size := uint64(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		name := string(data[offset : offset+4])
		start := offset + 8
		if name == "data" {
			foundData = foundFormat && size > 0 && int64(start)+int64(size) <= info.Size() && size%uint64(blockAlign) == 0
			break
		}
		if size > uint64(len(data)-start) {
			break
		}
		if name == "fmt " {
			if size < 16 || binary.LittleEndian.Uint16(data[start:start+2]) != 1 || binary.LittleEndian.Uint32(data[start+4:start+8]) != 48000 || binary.LittleEndian.Uint16(data[start+14:start+16]) != bits {
				return ErrInvalid.New("%s: invalid PCM format", path)
			}
			channels := binary.LittleEndian.Uint16(data[start+2 : start+4])
			blockAlign = binary.LittleEndian.Uint16(data[start+12 : start+14])
			byteRate = binary.LittleEndian.Uint32(data[start+8 : start+12])
			if channels < 1 || channels > 2 || blockAlign != channels*(bits/8) || byteRate != 48000*uint32(blockAlign) {
				return ErrInvalid.New("%s: invalid PCM channels or rate", path)
			}
			foundFormat = true
		}
		offset = start + int(size) + int(size%2)
	}
	if !foundFormat || !foundData {
		return ErrInvalid.New("%s: missing PCM format or sample data", path)
	}
	return nil
}

func validateVisualHandoff(record ManifestRecord, strict bool) error {
	handoff := record.VisualHandoff
	if handoff == nil {
		if strict && record.Visual != nil {
			return fmt.Errorf("%s: unresolved visual geometry", record.ID)
		}
		return nil
	}
	if record.Visual == nil || handoff.LogicalWidth <= 0 || handoff.LogicalHeight <= 0 || handoff.LogicalWidth > 2048 || handoff.LogicalHeight > 2048 || !allText(handoff.Pivot) {
		return fmt.Errorf("%s: invalid visual geometry", record.ID)
	}
	var sockets []string
	if record.Visual.Animation != nil {
		sockets = record.Visual.Animation.Sockets
	}
	if len(handoff.Sockets) != len(sockets) {
		return fmt.Errorf("%s: incomplete socket geometry", record.ID)
	}
	for i, socket := range handoff.Sockets {
		if socket.Socket != sockets[i] || !socket.Resolved || math.IsNaN(socket.X) || math.IsNaN(socket.Y) || math.IsInf(socket.X, 0) || math.IsInf(socket.Y, 0) {
			return fmt.Errorf("%s: invalid socket geometry", record.ID)
		}
	}
	return nil
}

// VerifyManifest compares canonical bytes and validates delivery without writing.
// filesystem must confine symlinks to its root, as os.Root.FS does.
func VerifyManifest(ctx context.Context, filesystem fs.FS, committedBytes []byte, mode VerifyMode) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = mode.Validate(); err != nil {
		return err
	}
	if filesystem == nil {
		return ErrInvalid.New("missing filesystem")
	}
	manifest, err := GenerateManifest(ctx, filesystem)
	if err != nil {
		return err
	}
	canonical, err := ManifestBytes(ctx, manifest)
	if err != nil {
		return err
	}
	if !bytes.Equal(committedBytes, canonical) {
		return ErrInvalid.New("committed manifest differs from generated bytes; run tbtdcontent generate explicitly")
	}

	// Generation already validated the same manifest in development mode.
	if mode == VerifyDevelopmentProxy {
		return nil
	}
	return validateManifest(ctx, filesystem, manifest, true, manifest)
}

// ValidateManifest checks references, metadata and, in release mode, final
// delivery and rights evidence. Installed manifests treat visual canvases as
// provenance; all other manifests are compared with fresh source generation.
// Validation does not certify artistic or legal quality.
// filesystem must confine symlinks to its root, as os.Root.FS does.
func ValidateManifest(ctx context.Context, filesystem fs.FS, manifest *Manifest, mode VerifyMode) (err error) {
	defer mon.Task()(&ctx)(&err)
	if err = mode.Validate(); err != nil {
		return err
	}
	if filesystem == nil || manifest == nil {
		return ErrInvalid.New("missing manifest or filesystem")
	}
	if manifest.installed {
		return validateManifest(ctx, filesystem, manifest, mode == VerifyRelease, nil)
	}
	canonical, err := generateManifest(ctx, filesystem, manifest.decodedPictures)
	if err != nil {
		return err
	}
	return validateManifest(ctx, filesystem, manifest, mode == VerifyRelease, canonical)
}

func validateManifest(ctx context.Context, filesystem fs.FS, manifest *Manifest, strict bool, canonical *Manifest) (err error) {
	defer mon.Task()(&ctx)(&err)
	return validateDelivery(ctx, filesystem, manifest, strict, canonical, nil)
}

func validateDelivery(ctx context.Context, filesystem fs.FS, manifest *Manifest, strict bool, canonical *Manifest, absentAudio map[string]bool) (err error) {
	defer mon.Task()(&ctx)(&err)
	if filesystem == nil || manifest == nil || manifest.SchemaVersion != ManifestSchemaVersion || manifest.ContentVersion != ProductContentVersion {
		return ErrInvalid.New("invalid manifest header")
	}
	mode := VerifyDevelopmentProxy
	if strict {
		mode = VerifyRelease
	}
	runtimeRecords := 0
	for _, record := range manifest.Records {
		if record.Status.Runtime() {
			runtimeRecords++
		}
		statusErr := record.ValidateStatus(mode)
		if statusErr != nil && (!absentAudio[record.ID] || !errors.Is(statusErr, ErrFinalMediaMissing)) {
			return statusErr
		}
	}
	if strict && runtimeRecords == 0 {
		return fmt.Errorf("empty runtime inventory: %w", ErrFinalMediaMissing)
	}
	decodedPictures := manifest.decodedPictures
	var required map[string]ManifestRecord
	if canonical != nil {
		decodedPictures = canonical.decodedPictures
		if manifest.SchemaVersion != canonical.SchemaVersion || manifest.ContentVersion != canonical.ContentVersion || manifest.MusicPolicy != canonical.MusicPolicy || !reflect.DeepEqual(manifest.Mix, canonical.Mix) || !reflect.DeepEqual(manifest.Campaign, canonical.Campaign) || !reflect.DeepEqual(manifest.Components, canonical.Components) || len(manifest.Records) != len(canonical.Records) {
			return ErrInvalid.New("manifest header or inventory differs from authored registers")
		}
		required = make(map[string]ManifestRecord, len(canonical.Records))
		for _, record := range canonical.Records {
			required[record.ID] = record
		}
	}
	componentIDs := make(map[string]bool, len(manifest.Components))
	for _, component := range manifest.Components {
		if !validID(component.ID, "COMP") || componentIDs[component.ID] || !allText(component.Kind, component.Name) {
			return ErrInvalid.New("invalid or duplicate component %s", component.ID)
		}
		componentIDs[component.ID] = true
		// Dependency licensing gates distribution, not playback of installed media.
		strictComponent := strict && absentAudio == nil
		if err = validateProvenance(ctx, filesystem, component.Provenance, strictComponent); err != nil {
			return fmt.Errorf("%s: %w", component.ID, err)
		}
		if strictComponent && !hasLicenseNotice(component.Provenance) {
			return ErrInvalid.New("%s: missing required license notice", component.ID)
		}
	}
	campaignIDs := make(map[string]bool, len(manifest.Campaign))
	campaignFiles := make(map[string]*FileMetadata)
	for _, item := range manifest.Campaign {
		if item.ID == "" || campaignIDs[item.ID] || len(item.SourceFiles) == 0 {
			return ErrInvalid.New("invalid or duplicate campaign identity %s", item.ID)
		}
		campaignIDs[item.ID] = true
		for _, file := range item.SourceFiles {
			if file == nil {
				return ErrInvalid.New("%s: missing campaign source metadata", item.ID)
			}
			actual, ok := campaignFiles[file.Path]
			if !ok {
				var readErr error
				actual, readErr = fingerprint(ctx, filesystem, file.Path)
				if readErr != nil {
					return readErr
				}
				campaignFiles[file.Path] = actual
			}
			if actual == nil || *actual != *file {
				return ErrInvalid.New("%s: inconsistent campaign source metadata", item.ID)
			}
		}
	}
	seen := make(map[string]bool, len(manifest.Records))
	for _, record := range manifest.Records {
		if (!validPresentationID(record.ID) && !ValidCampaignID(record.ID)) || seen[record.ID] || !allText(record.Kind, record.LoadGroup, record.Format) {
			return ErrInvalid.New("invalid or duplicate manifest identity %s", record.ID)
		}
		seen[record.ID] = true
		picture := record.Kind == "visual"
		missingSource := record.SourcePath == "" || record.SourceFile == nil
		if manifest.installed && record.Status == AssetAccepted && (record.ExportPath == "" || record.File == nil || (!picture && missingSource)) {
			return fmt.Errorf("%s: incomplete installed delivery: %w", record.ID, ErrFinalMediaMissing)
		}
		if canonical != nil {
			expected, ok := required[record.ID]
			if !ok || !reflect.DeepEqual(record, expected) {
				return ErrInvalid.New("%s: manifest differs from authored registers or delivered files", record.ID)
			}
		}
		omittedCanvas := manifest.installed && record.Visual != nil
		if omittedCanvas && record.SourcePath != "" {
			if err = validateSourceMetadata(record); err != nil {
				return err
			}
		} else if record.SourcePath == "" {
			if record.SourceFile != nil {
				return ErrInvalid.New("%s: source metadata without source", record.ID)
			}
		} else {
			actual, readErr := fingerprint(ctx, filesystem, record.SourcePath)
			if readErr != nil {
				return readErr
			}
			if (actual == nil) != (record.SourceFile == nil) || (actual != nil && *actual != *record.SourceFile) {
				return ErrInvalid.New("%s: inconsistent source metadata", record.ID)
			}
		}
		if picture && (record.Status == AssetAccepted || record.Status == AssetReferenceOnly) {
			if err = validateDeclaredPictureRecords(ctx, filesystem, record); err != nil {
				return err
			}
		}
		if !record.Status.Runtime() {
			if !picture || record.Status != AssetReferenceOnly || record.Provenance != nil {
				if err = validateProvenance(ctx, filesystem, record.Provenance, false); err != nil {
					return fmt.Errorf("%s: %w", record.ID, err)
				}
			}
			continue
		}
		if record.ExportPath == "" {
			if record.File != nil {
				return ErrInvalid.New("%s: metadata without export", record.ID)
			}
		} else {
			actual, readErr := fingerprint(ctx, filesystem, record.ExportPath)
			if readErr != nil {
				return readErr
			}
			if absentAudio[record.ID] {
				if actual != nil || (manifest.installed && !validFileMetadata(record.File, record.ExportPath)) {
					return ErrInvalid.New("%s: inconsistent absent audio metadata", record.ID)
				}
			} else if (actual == nil) != (record.File == nil) || (actual != nil && *actual != *record.File) {
				return ErrInvalid.New("%s: inconsistent file metadata", record.ID)
			}
		}
		if len(record.AdditionalExports) != len(record.AdditionalFiles) {
			return ErrInvalid.New("%s: inconsistent additional exports", record.ID)
		}
		paths := map[string]bool{record.ExportPath: true}
		for i, path := range record.AdditionalExports {
			if paths[path] {
				return ErrInvalid.New("%s: duplicate additional export", record.ID)
			}
			paths[path] = true
			actual, readErr := fingerprint(ctx, filesystem, path)
			if readErr != nil {
				return readErr
			}
			if (actual == nil) != (record.AdditionalFiles[i] == nil) || (actual != nil && *actual != *record.AdditionalFiles[i]) || ((strict || (manifest.installed && record.Status == AssetAccepted)) && actual == nil) {
				return ErrInvalid.New("%s: inconsistent or missing additional file", record.ID)
			}
		}
		if err = validateImageDelivery(ctx, filesystem, record); err != nil {
			return err
		}
		if err = validateVisualHandoff(record, strict); err != nil {
			return ErrInvalid.Wrap(err)
		}
		if record.Audio != nil {
			a := record.Audio
			strictAudio := strict && (!absentAudio[record.ID] || record.Status != AssetProxy)
			if !allText(a.EventOwner, a.Direction, a.RuntimeFormat, a.SourceFormat, a.Channels, a.TargetLoudness, a.Transition, a.Tail) || a.SampleRate != 48000 || a.Variations < 1 || a.Takes < 0 || a.DurationSeconds < 0 || (a.LoopStartSample == nil) != (a.LoopEndSample == nil) || (a.LoopStartSample != nil && (*a.LoopStartSample < 0 || *a.LoopEndSample <= *a.LoopStartSample)) {
				return ErrInvalid.New("%s: invalid audio metadata", record.ID)
			}
			if strictAudio && (record.Kind == "ambience" || record.Kind == "music") && a.LoopStartSample == nil {
				return ErrInvalid.New("%s: unresolved loop boundaries", record.ID)
			}
			if strictAudio && len(record.AdditionalExports)+1 < max(a.Variations, a.Takes) {
				return ErrInvalid.New("%s: missing required variations or takes", record.ID)
			}
			var samples int64
			if record.File != nil && !absentAudio[record.ID] && (record.Kind == "music" || record.Kind == "ambience") {
				if synthesizedRecord(record) {
					// The production handoff was fully decoded by soundRecord.
					samples = int64(a.DurationSeconds) * int64(a.SampleRate)
				} else {
					samples, err = vorbisSamples(ctx, filesystem, record.ExportPath)
					if err != nil {
						return fmt.Errorf("%s: %w", record.ID, err)
					}
				}
				if a.LoopEndSample != nil && *a.LoopEndSample > samples {
					return ErrInvalid.New("%s: loop exceeds delivered samples", record.ID)
				}
				if strictAudio && a.DurationSeconds > 0 {
					want := int64(a.DurationSeconds) * int64(a.SampleRate)
					if samples != want {
						return ErrInvalid.New("%s: delivered cue duration differs from %d samples", record.ID, want)
					}
					if a.LoopStartSample != nil && *a.LoopEndSample-*a.LoopStartSample != want {
						return ErrInvalid.New("%s: loop duration differs from %d samples", record.ID, want)
					}
				}
			}
			for _, marker := range a.Markers {
				if !allText(marker.Name) || marker.Sample < 0 || (!marker.Resolved && marker.Sample != 0) || (marker.Resolved && samples > 0 && marker.Sample >= samples) {
					return ErrInvalid.New("%s: invalid transition marker %s", record.ID, marker.Name)
				}
				if strictAudio && !marker.Resolved {
					return ErrInvalid.New("%s: unresolved transition marker %s", record.ID, marker.Name)
				}
			}
		}
		missingCue := absentAudio[record.ID] && record.Status == AssetProxy
		if !picture || record.Provenance != nil {
			if err = validateProvenance(ctx, filesystem, record.Provenance, strict && !picture && !missingCue); err != nil {
				return fmt.Errorf("%s: %w", record.ID, err)
			}
		}
		if strict && record.Kind == "font" && !hasLicenseNotice(record.Provenance) {
			return ErrInvalid.New("%s: missing required font license notice", record.ID)
		}
		if strict && !missingCue && (!record.Final || (record.File == nil && !absentAudio[record.ID]) || (!picture && missingSource)) {
			return fmt.Errorf("%s: %w", record.ID, ErrFinalMediaMissing)
		}
		if record.SourceFile != nil && !omittedCanvas && !synthesizedRecord(record) {
			if err = validateMediaHeader(ctx, filesystem, record.SourcePath, record.Kind, true); err != nil {
				return fmt.Errorf("%s source: %w", record.ID, err)
			}
		}
		if record.File != nil && !absentAudio[record.ID] {
			if err = validateExport(ctx, filesystem, record.Kind, record.File, decodedPictures); err != nil {
				return fmt.Errorf("%s export: %w", record.ID, err)
			}
		}
		for i, path := range record.AdditionalExports {
			if record.Kind == "font" && (path == fontNotice || path == fontParameters) {
				continue // Notice and provenance are verified by the pinned bundle verifier.
			}
			if record.AdditionalFiles[i] != nil {
				if err = validateExport(ctx, filesystem, record.Kind, record.AdditionalFiles[i], decodedPictures); err != nil {
					return fmt.Errorf("%s export: %w", record.ID, err)
				}
			}
		}
	}
	bindings, err := NewAssetBindings(ctx, manifest)
	if err != nil {
		return err
	}
	if manifest.installed {
		var register visualRegister
		if err = readLevelDocument(ctx, filesystem, visualRegisterPath, &register); err != nil {
			return err
		}
		switch register.SchemaVersion {
		case assetRegisterSchemaVersion:
			// Requirements-only registers do not declare a complete scene inventory.
		case visualInventorySchemaVersion:
			if err = validateSceneBindings(ctx, bindings); err != nil {
				return err
			}
		default:
			return ErrInvalid.New("unsupported installed visual register schema: %d", register.SchemaVersion)
		}
	}
	var visuals []VisualRecord
	for _, record := range manifest.Records {
		if record.Visual != nil {
			visuals = append(visuals, *record.Visual)
		}
	}
	if len(visuals) > 0 {
		if err = validateVisualCatalogue(ctx, filesystem, visuals); err != nil {
			return err
		}
	}
	for _, item := range manifest.Campaign {
		for _, binding := range item.Bindings {
			if !seen[binding] && !campaignIDs[binding] {
				return ErrInvalid.New("%s: dangling campaign reference %s", item.ID, binding)
			}
		}
	}
	return validateManifestCatalogue(ctx, filesystem, manifest.Records, seen)
}
