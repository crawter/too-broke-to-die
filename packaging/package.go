// Copyright (C) 2026 crawter
// All rights reserved.

// Package packaging assembles verified offline Linux distributions.
package packaging

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
)

var mon = monkit.Package()

// Options supplies the already built executable and acquired dependency notices.
// Filesystem inputs must be confined, for example by os.Root.FS.
type Options struct {
	Mode       content.VerifyMode
	Executable []byte
	Notices    map[string][]byte
}

type entry struct {
	data []byte
	mode fs.FileMode
}

// Bundle is an immutable verified file selection. It owns copies of all bytes.
type Bundle struct {
	name  string
	files map[string]entry
}

// New verifies the committed manifest read-only and the complete campaign before
// selecting runtime exports. Neither this function nor Write generates content.
func New(ctx context.Context, filesystem fs.FS, options Options) (_ *Bundle, err error) {
	defer mon.Task()(&ctx)(&err)

	if err = options.Mode.Validate(); err != nil {
		return nil, err
	}
	if filesystem == nil || len(options.Notices) == 0 {
		return nil, errors.New("content and dependency licences are required")
	}
	if err = validateExecutable(ctx, options.Executable); err != nil {
		return nil, err
	}
	committed, err := fs.ReadFile(filesystem, "content/manifest.json")
	if err != nil {
		return nil, err
	}
	if err = content.VerifyManifest(ctx, filesystem, committed, options.Mode); err != nil {
		return nil, err
	}
	if _, _, err = content.LoadCompleteCampaign(ctx, filesystem); err != nil {
		return nil, err
	}
	manifest, err := content.GenerateManifest(ctx, filesystem)
	if err != nil {
		return nil, err
	}
	bundle := &Bundle{name: "the-last-receipt-linux-x86_64", files: make(map[string]entry)}
	if options.Mode == content.VerifyDevelopmentProxy {
		bundle.name += "-proxy"
	}
	if err = bundle.selectContent(ctx, filesystem, manifest); err != nil {
		return nil, err
	}
	// Ship the verified snapshot, not a later read of a mutable source file.
	bundle.files["content/manifest.json"] = entry{data: bytes.Clone(committed), mode: 0644}
	for _, name := range []string{"README.md", "docs/release.md", "docs/steam.md", "packaging/steam/app_build.vdf.in", "packaging/steam/depot_build.vdf.in", "packaging/licenses/product.txt"} {
		target := name
		if name == "packaging/licenses/product.txt" {
			target = "licenses/product.txt"
		}
		if err = bundle.read(ctx, filesystem, name, target); err != nil {
			return nil, err
		}
	}
	names := make([]string, 0, len(options.Notices))
	for name := range options.Notices {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\n\r\x00") || !strings.HasPrefix(name, "licenses/") || len(options.Notices[name]) == 0 {
			return nil, fmt.Errorf("invalid dependency notice %q", name)
		}
		if _, exists := bundle.files[name]; exists {
			return nil, fmt.Errorf("duplicate dependency notice %q", name)
		}
		bundle.files[name] = entry{data: bytes.Clone(options.Notices[name]), mode: 0644}
	}
	bundle.files["the-last-receipt"] = entry{data: bytes.Clone(options.Executable), mode: 0755}
	bundle.files["launch.sh"] = entry{data: launcher(options.Mode), mode: 0755}
	if err = bundle.scan(ctx); err != nil {
		return nil, err
	}
	// Runtime files must come from the selected installation. Editable visual
	// sources remain in the source tree and are fingerprinted through the overlay.
	installed := &bundleFS{files: bundle.files}
	verification := &sourceCanvasFS{installed: installed, source: filesystem, canvases: omittedVisualSources(ctx, manifest)}
	if err = content.VerifyManifest(ctx, verification, committed, options.Mode); err != nil {
		return nil, fmt.Errorf("selected installation: %w", err)
	}
	if _, _, err = content.LoadCompleteCampaign(ctx, installed); err != nil {
		return nil, err
	}
	return bundle, nil
}

// Name returns the archive basename, including its explicit proxy suffix.
func (bundle *Bundle) Name() string { return bundle.name }

// Write emits stable gzip and tar headers, sorted names, normalized permissions,
// and a SHA-256 inventory. Reproducibility assumes identical executable bytes.
func (bundle *Bundle) Write(ctx context.Context, output io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if bundle == nil || bundle.name == "" || len(bundle.files) == 0 || output == nil {
		return errors.New("missing verified bundle or archive writer")
	}
	zipper := gzip.NewWriter(output)
	zipper.OS = 255
	defer func() { err = errors.Join(err, zipper.Close()) }()
	archive := tar.NewWriter(zipper)
	defer func() { err = errors.Join(err, archive.Close()) }()
	var inventory strings.Builder
	names := make([]string, 0, len(bundle.files))
	for name := range bundle.files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err = ctx.Err(); err != nil {
			return err
		}
		file := bundle.files[name]
		sum := sha256.Sum256(file.data)
		inventory.WriteString(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	}
	names = append(names, "SHA256SUMS")
	sort.Strings(names)
	for _, name := range names {
		if err = ctx.Err(); err != nil {
			return err
		}
		file := bundle.files[name]
		if name == "SHA256SUMS" {
			file = entry{data: []byte(inventory.String()), mode: 0644}
		}
		if err = writeEntry(ctx, archive, path.Join(bundle.name, name), file); err != nil {
			return err
		}
	}
	return nil
}

func writeEntry(ctx context.Context, archive *tar.Writer, name string, file entry) (err error) {
	defer mon.Task()(&ctx)(&err)

	header := &tar.Header{Name: name, Mode: int64(file.mode.Perm()), Size: int64(len(file.data)), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}
	if err = archive.WriteHeader(header); err != nil {
		return err
	}
	_, err = archive.Write(file.data)
	return err
}

func validateExecutable(ctx context.Context, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	binary, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("linux executable: %w", err)
	}
	defer func() { err = errors.Join(err, binary.Close()) }()
	if binary.Class != elf.ELFCLASS64 || binary.Machine != elf.EM_X86_64 || binary.Data != elf.ELFDATA2LSB || (binary.OSABI != elf.ELFOSABI_NONE && binary.OSABI != elf.ELFOSABI_LINUX) || (binary.Type != elf.ET_EXEC && binary.Type != elf.ET_DYN) {
		return errors.New("executable must be Linux x86-64 ELF")
	}
	return nil
}

func launcher(mode content.VerifyMode) []byte {
	return []byte("#!/bin/sh\nset -eu\nfor argument do\n    case \"$argument\" in\n        -asset-mode*|--asset-mode*) echo 'Asset policy is fixed by this package.' >&2; exit 2 ;;\n    esac\ndone\ncd -P -- \"$(dirname -- \"$0\")\"\nexec ./the-last-receipt -asset-mode=" + string(mode) + " \"$@\"\n")
}
