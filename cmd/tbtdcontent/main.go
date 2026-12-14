// Copyright (C) 2026 crawter
// All rights reserved.

// Command tbtdcontent generates or verifies the content inventory without opening devices.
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

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, diagnostics io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(args) == 0 || (args[0] != "generate" && args[0] != "verify") {
		return errors.New("usage: tbtdcontent generate [-root directory] | verify -mode dev-proxy|release [-root directory]")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	rootPath := flags.String("root", ".", "repository or package root")
	var mode string
	if args[0] == "verify" {
		flags.StringVar(&mode, "mode", "", "required: dev-proxy or release")
	}
	if err = flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if args[0] == "verify" && mode != string(content.VerifyDevProxy) && mode != string(content.VerifyRelease) {
		return errors.New("verify requires -mode dev-proxy or -mode release")
	}

	root, err := os.OpenRoot(*rootPath)
	if err != nil {
		return fmt.Errorf("open content root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	if args[0] == "verify" {
		if err = content.VerifyManifest(ctx, root.FS(), content.VerificationMode(mode)); err != nil {
			return err
		}
		_, err = fmt.Fprintf(diagnostics, "manifest verified (%s); no files written; manual qualification not implied\n", mode)
		return err
	}

	manifest, err := content.GenerateManifest(ctx, root.FS())
	if err != nil {
		return err
	}
	if err = writeManifest(ctx, root, manifest); err != nil {
		return err
	}
	missing, notFinal, rightsOpen := 0, 0, 0
	for _, record := range manifest.Records {
		if record.File == nil {
			missing++
		}
		if !record.Final {
			notFinal++
		}
		if record.Provenance == nil || record.Provenance.ReviewStatus != "reviewed" || len(record.Provenance.Evidence) == 0 {
			rightsOpen++
		}
	}
	_, err = fmt.Fprintf(diagnostics, "manifest generated: %d records; %d exports missing, %d final statuses unresolved, %d rights reviews open; manual qualification not run\n", len(manifest.Records), missing, notFinal, rightsOpen)
	return err
}

func writeManifest(ctx context.Context, root *os.Root, manifest *content.Manifest) (err error) {
	defer mon.Task()(&ctx)(&err)

	data, err := content.ManifestBytes(ctx, manifest)
	if err != nil {
		return err
	}
	// Exclusive creation and os.Root keep both the temporary file and rename
	// inside the content root, including when a directory is a symlink.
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
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("write manifest: %w", errors.Join(writeErr, closeErr))
	}
	if err = root.Rename(name, "content/manifest.json"); err != nil {
		return fmt.Errorf("install manifest: %w", err)
	}
	return nil
}
