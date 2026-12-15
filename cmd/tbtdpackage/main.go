// Copyright (C) 2026 crawter
// All rights reserved.

// Command tbtdpackage builds an offline Linux distribution without uploading it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/packaging"
)

const buildBudget = 5 * time.Minute

var mon = monkit.Package()

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func run(ctx context.Context, args []string, diagnostics io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	parser := flag.NewFlagSet("package", flag.ContinueOnError)
	parser.SetOutput(diagnostics)
	defaultMode := os.Getenv("PACKAGE_MODE")
	if defaultMode == "" {
		defaultMode = string(content.VerifyRelease)
	}
	mode := parser.String("mode", defaultMode, "release or development-proxy")
	rootPath := parser.String("root", ".", "source checkout")
	output := parser.String("output", "dist", "output directory")
	if err = parser.Parse(args); err != nil {
		return err
	}
	if parser.NArg() != 0 {
		return errors.New("unexpected packaging arguments")
	}
	policy := content.VerifyMode(*mode)
	if err = policy.Validate(); err != nil {
		return err
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("packaging requires a Linux x86-64 native build host")
	}
	root, err := os.OpenRoot(*rootPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	// Fail on a stale artifact or unavailable release media before building.
	if err = verifySource(ctx, root.FS(), policy); err != nil {
		return err
	}
	if _, _, err = content.LoadCompleteCampaign(ctx, root.FS()); err != nil {
		return err
	}
	temporary, err := os.MkdirTemp("", "receipt-package-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(temporary)) }()
	ctx, cancel := context.WithTimeout(ctx, buildBudget)
	defer cancel()
	executable := filepath.Join(temporary, "the-last-receipt")
	command := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-buildid= -X main.version="+content.ProductContentVersion, "-o", executable, "./cmd/tbtd")
	command.Dir, command.Env = *rootPath, buildEnvironment(ctx)
	command.Stdout, command.Stderr = diagnostics, diagnostics
	if err = command.Run(); err != nil {
		return fmt.Errorf("build executable: %w", err)
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		return err
	}
	notices, err := dependencyNotices(ctx, *rootPath)
	if err != nil {
		return err
	}
	bundle, err := packaging.New(ctx, root.FS(), packaging.Options{Mode: policy, Executable: binary, Notices: notices})
	if err != nil {
		return err
	}
	if err = os.MkdirAll(*output, 0755); err != nil {
		return err
	}
	archive, err := os.CreateTemp(*output, ".receipt-*.tar.gz")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.Remove(archive.Name())) }()
	if err = archive.Chmod(0644); err != nil {
		return errors.Join(err, archive.Close())
	}
	if err = errors.Join(bundle.Write(ctx, archive), archive.Sync(), archive.Close()); err != nil {
		return err
	}
	archivePath := filepath.Join(*output, bundle.Name()+".tar.gz")
	// Linking the completed file publishes atomically and refuses replacement.
	return os.Link(archive.Name(), archivePath)
}

// verifySource checks the committed asset inventory before any build work. It
// deliberately has no installed-tree fallback for absent editable canvases.
func verifySource(ctx context.Context, filesystem fs.FS, policy content.VerifyMode) (err error) {
	defer mon.Task()(&ctx)(&err)

	committed, err := fs.ReadFile(filesystem, "content/manifest.json")
	if err != nil {
		return err
	}
	return content.VerifyManifest(ctx, filesystem, committed, policy)
}

func buildEnvironment(ctx context.Context) []string {
	defer mon.Task()(&ctx)(nil)

	return append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1", "CGO_ENABLED=1", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOFLAGS=", "CGO_CFLAGS=-O2 -g0", "CGO_LDFLAGS=-O2 -g0 -Wl,--build-id=none", "LC_ALL=C", "TZ=UTC")
}
