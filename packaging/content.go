// Copyright (C) 2026 crawter
// All rights reserved.

package packaging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode"

	"too-broke-to-die/internal/tbtd/content"
)

var _ fs.FS = (*sourceCanvasFS)(nil)

var previousIdentity = regexp.MustCompile(`(?i:\b(too[ -]broke[ -]to[ -]die|morrow[m]olt|iven|tern|vaska|marl intake|hem house|counterweight orchard|unfolding engine)\b)|\b(?:HO[S]|CH[U]|MI[N]|IN[S]|NAR|END)-[A-Z0-9]`)

func (bundle *Bundle) selectContent(ctx context.Context, filesystem fs.FS, manifest *content.Manifest) (err error) {
	defer mon.Task()(&ctx)(&err)

	canvases := omittedVisualSources(ctx, manifest)
	for _, directory := range []string{"content/data", "content/catalogue"} {
		if err = fs.WalkDir(filesystem, directory, func(name string, item fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if item.IsDir() {
				return nil
			}
			if path.Ext(name) != ".json" || canvases[name] {
				return nil
			}
			return bundle.read(ctx, filesystem, name, name)
		}); err != nil {
			return err
		}
	}
	// The allowlist comes from accepted exports, never a recursive media copy.
	exports := make(map[string]bool)
	for _, record := range manifest.Records {
		if record.Status != content.AssetAccepted {
			continue
		}
		exports[record.ExportPath] = true
		for _, name := range record.AdditionalExports {
			exports[name] = true
		}
	}
	for _, record := range manifest.Records {
		if record.Status != content.AssetAccepted {
			continue
		}
		for _, name := range append([]string{record.ExportPath}, record.AdditionalExports...) {
			if err = bundle.read(ctx, filesystem, name, name); err != nil {
				return err
			}
		}
		if record.SourcePath != "" && !exports[record.SourcePath] && !canvases[record.SourcePath] {
			// Audio masters and non-image handoffs remain decoder inputs.
			if record.Audio != nil && path.Ext(record.SourcePath) == ".wav" {
				err = bundle.read(ctx, filesystem, record.SourcePath, record.SourcePath)
			} else {
				err = bundle.readEvidence(ctx, filesystem, record.SourcePath)
			}
			if err != nil {
				return err
			}
		}
		if err = bundle.readProvenance(ctx, filesystem, record.Provenance, exports, canvases); err != nil {
			return err
		}
	}
	for _, component := range manifest.Components {
		if err = bundle.readProvenance(ctx, filesystem, component.Provenance, exports, canvases); err != nil {
			return err
		}
	}
	return nil
}

func (bundle *Bundle) readProvenance(ctx context.Context, filesystem fs.FS, provenance *content.Provenance, exports, canvases map[string]bool) (err error) {
	defer mon.Task()(&ctx)(&err)

	if provenance == nil {
		return errors.New("missing provenance")
	}
	for _, name := range provenance.Notices {
		if canvases[name] {
			return fmt.Errorf("%s: editable canvas cannot serve as a runtime licence notice", name)
		}
		if err = bundle.read(ctx, filesystem, name, name); err != nil {
			return err
		}
	}
	for _, name := range provenance.Evidence {
		if canvases[name] {
			return fmt.Errorf("%s: editable canvas cannot serve as runtime rights evidence; supply a distributable receipt", name)
		}
		if exports[name] {
			continue
		}
		if err = bundle.readEvidence(ctx, filesystem, name); err != nil {
			return err
		}
	}
	return nil
}

// sourceCanvasFS is a verification-only overlay. Only omitted visual sources
// and picture sidecars may be borrowed; exports, registers, and notices must be
// read from the selected installation, including their read and decode errors.
type sourceCanvasFS struct {
	installed fs.FS
	source    fs.FS
	canvases  map[string]bool
}

func (filesystem *sourceCanvasFS) Open(name string) (fs.File, error) {
	file, err := filesystem.installed.Open(name)
	if errors.Is(err, fs.ErrNotExist) && filesystem.canvases[name] {
		return filesystem.source.Open(name)
	}
	return file, err
}

func omittedVisualSources(ctx context.Context, manifest *content.Manifest) map[string]bool {
	defer mon.Task()(&ctx)(nil)

	runtimePaths := make(map[string]bool)
	canvases := make(map[string]bool)
	for _, record := range manifest.Records {
		if record.Status != content.AssetAccepted {
			continue
		}
		runtimePaths[record.ExportPath] = true
		for _, name := range record.AdditionalExports {
			runtimePaths[name] = true
		}
		if sidecar := record.PictureSidecarPath(); sidecar != "" {
			canvases[sidecar] = true
		}
		if record.Visual != nil && record.SourcePath != "" {
			canvases[record.SourcePath] = true
		} else {
			runtimePaths[record.SourcePath] = true
		}
	}
	// A path used as any accepted export or non-visual source is never a
	// fallback candidate, even if another record also calls it a visual source.
	for name := range runtimePaths {
		delete(canvases, name)
	}
	return canvases
}

func (bundle *Bundle) readEvidence(ctx context.Context, filesystem fs.FS, name string) (err error) {
	defer mon.Task()(&ctx)(&err)

	if path.Ext(name) != ".json" && path.Ext(name) != ".txt" {
		return fmt.Errorf("%s: runtime provenance must use a JSON/text handoff or an accepted export; source canvases and reference images cannot ship", name)
	}
	return bundle.read(ctx, filesystem, name, name)
}

func (bundle *Bundle) read(ctx context.Context, filesystem fs.FS, source, target string) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return err
	}
	if !fs.ValidPath(source) || !fs.ValidPath(target) || strings.ContainsAny(source+target, "\\:\n\r\x00") {
		return fmt.Errorf("invalid distribution path %q", source)
	}
	info, err := fs.Stat(filesystem, source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return fmt.Errorf("%s: expected nonempty regular file", source)
	}
	data, err := fs.ReadFile(filesystem, source)
	if err != nil {
		return err
	}
	bundle.files[target] = entry{data: data, mode: 0644}
	return nil
}

func (bundle *Bundle) scan(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	for name, file := range bundle.files {
		if name == "the-last-receipt" || name == "content/fonts/OFL.txt" || strings.HasPrefix(name, "licenses/") {
			continue // Internal binary symbols and verbatim legal attribution are not creative identity.
		}
		if previousIdentity.MatchString(name) || strings.Contains(name, "/ru-") || strings.Contains(name, "/ru/") {
			return fmt.Errorf("incompatible player-facing path %q", name)
		}
		if path.Ext(name) != ".json" && path.Ext(name) != ".md" && path.Ext(name) != ".txt" && path.Ext(name) != ".sh" && path.Ext(name) != ".in" {
			continue
		}
		if err = scanText(name, string(file.data)); err != nil {
			return err
		}
		if path.Ext(name) == ".json" {
			decoder := json.NewDecoder(bytes.NewReader(file.data))
			for {
				token, decodeErr := decoder.Token()
				if errors.Is(decodeErr, io.EOF) {
					break
				}
				if decodeErr != nil {
					return fmt.Errorf("scan %s: %w", name, decodeErr)
				}
				if text, ok := token.(string); ok {
					if err = scanText(name, text); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// scanText validates a single string within the enclosing inventory scan.
func scanText(name, text string) error {
	if previousIdentity.MatchString(text) {
		return fmt.Errorf("incompatible player-facing identity in %s", name)
	}
	// Notices and provenance can reproduce proper names in their original script.
	if strings.HasPrefix(name, "content/catalogue/en/") || strings.HasPrefix(name, "content/data/levels/") {
		for _, character := range text {
			if unicode.Is(unicode.Cyrillic, character) {
				return fmt.Errorf("non-English campaign text in %s", name)
			}
		}
	}
	return nil
}
