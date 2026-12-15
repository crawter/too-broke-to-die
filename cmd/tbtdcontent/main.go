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
	"os"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
)

var mon = monkit.Package()

const usage = "usage: tbtdcontent generate | tbtdcontent verify [-mode development-proxy|release]"

func main() {
	if err := run(context.Background(), os.Args[1:], ".", os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, directory string, output io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(args) == 0 || (args[0] != "generate" && args[0] != "verify") {
		return errors.New(usage)
	}
	parser := flag.NewFlagSet("tbtdcontent "+args[0], flag.ContinueOnError)
	parser.SetOutput(output)
	modeName := string(content.VerifyRelease)
	if args[0] == "verify" {
		parser.StringVar(&modeName, "mode", modeName, "verification mode: development-proxy or release")
	}
	if err = parser.Parse(args[1:]); err != nil {
		return err
	}
	if parser.NArg() != 0 {
		return errors.New(usage)
	}
	mode := content.VerifyMode(modeName)
	if err = mode.Validate(); err != nil {
		return err
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		return fmt.Errorf("open repository root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if args[0] == "verify" {
		data, readErr := root.ReadFile("content/manifest.json")
		if readErr != nil {
			return fmt.Errorf("read committed manifest: %w", readErr)
		}
		return content.VerifyManifest(ctx, root.FS(), data, mode)
	}

	manifest, err := content.GenerateManifest(ctx, root.FS())
	if err != nil {
		return err
	}
	data, err := content.ManifestBytes(ctx, manifest)
	if err != nil {
		return err
	}
	return writeManifest(ctx, root, data)
}

func writeManifest(ctx context.Context, root *os.Root, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	name := "content/.manifest-" + rand.Text() + ".tmp"
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return fmt.Errorf("create manifest: %w", err)
	}
	defer func() {
		if removeErr := root.Remove(name); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return fmt.Errorf("write manifest: %w", errors.Join(writeErr, syncErr, closeErr))
	}
	if err = root.Rename(name, "content/manifest.json"); err != nil {
		return fmt.Errorf("install manifest: %w", err)
	}
	return nil
}
