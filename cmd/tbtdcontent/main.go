// Copyright (C) 2026 crawter
// All rights reserved.

// Command tbtdcontent generates or verifies the inventory without opening devices.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
)

var mon = monkit.Package()

const usage = "usage: tbtdcontent generate | verify [-mode development-proxy|release]"

func main() {
	if err := run(context.Background(), os.Args[1:], ".", os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, directory string, output io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") ||
		len(args) == 2 && args[0] == "generate" && (args[1] == "-h" || args[1] == "--help") {
		_, err = fmt.Fprintln(output, usage+"\ngenerate processes changed pictures and writes the manifest. verify is read-only and defaults to release.")
		return err
	}
	if len(args) == 0 || (args[0] != "generate" && args[0] != "verify") {
		_, err = fmt.Fprintln(output, usage)
		return errors.Join(errors.New("manifest subcommand required: generate or verify"), err)
	}
	mode := content.VerifyRelease
	if args[0] == "generate" {
		if len(args) != 1 {
			return errors.New("generate accepts no arguments")
		}
	} else {
		parser := flag.NewFlagSet("verify", flag.ContinueOnError)
		parser.SetOutput(output)
		value := parser.String("mode", string(content.VerifyRelease), "manifest delivery requirements")
		if err = parser.Parse(args[1:]); err != nil {
			return err
		}
		if parser.NArg() != 0 {
			return errors.New("verify accepts no positional arguments")
		}
		mode = content.VerifyMode(*value)
		if err = mode.Validate(); err != nil {
			return err
		}
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		return fmt.Errorf("open repository root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if args[0] == "verify" {
		data, readErr := fs.ReadFile(root.FS(), "content/manifest.json")
		if readErr != nil {
			return fmt.Errorf("read committed manifest: %w", readErr)
		}
		return content.VerifyManifest(ctx, root.FS(), data, mode)
	}

	return generate(ctx, root)
}

func generate(ctx context.Context, root *os.Root) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = content.ProcessPictures(ctx, root); err != nil {
		return err
	}

	manifest, err := content.GenerateManifest(ctx, root.FS())
	if err != nil {
		return err
	}
	data, err := content.ManifestBytes(ctx, manifest)
	if err != nil {
		return err
	}
	// Unique, exclusive staging leaves abandoned and active writers' files alone.
	name := filepath.Join("content", ".manifest-"+rand.Text()+".tmp")
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("create manifest: %w", err)
	}
	defer func() {
		if err == nil {
			return // A successful rename already consumed this staging file.
		}
		if removeErr := root.Remove(name); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("write manifest: %w", errors.Join(writeErr, closeErr))
	}
	if err = root.Rename(name, filepath.Join("content", "manifest.json")); err != nil {
		return fmt.Errorf("install manifest: %w", err)
	}
	return nil
}
