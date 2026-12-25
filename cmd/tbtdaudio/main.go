// Copyright (C) 2026 crawter
// All rights reserved.

// Command tbtdaudio produces original audio or acquires and verifies pinned Noto Sans.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	monkit "github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/audiogen"
)

const (
	usage             = "usage: tbtdaudio generate -ffmpeg <path> [-out content/audio] | fonts [-out content/fonts] | verify-fonts [-out content/fonts]"
	httpClientTimeout = 30 * time.Second
)

var mon = monkit.Package()

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		err = writeHelp(ctx, os.Stdout)
	}
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeHelp(ctx context.Context, output io.Writer) (err error) {
	defer mon.Task()(&ctx)(&err)

	const description = "generate writes audio with FFmpeg. fonts downloads pinned Noto Sans. verify-fonts checks the local bundle without downloading it."
	_, err = io.WriteString(output, usage+"\n"+description+"\n")
	return err
}

func run(ctx context.Context, args []string) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(args) == 0 {
		return errors.New(usage)
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		return flag.ErrHelp
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var output, ffmpeg string
	switch args[0] {
	case "generate":
		flags.StringVar(&output, "out", "content/audio", "output directory")
		flags.StringVar(&ffmpeg, "ffmpeg", "", "FFmpeg executable built with libvorbis")
	case "fonts", "verify-fonts":
		flags.StringVar(&output, "out", "content/fonts", "font bundle directory")
	default:
		return errors.New(usage)
	}
	if err = flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("%s: %w", usage, err)
	}
	if flags.NArg() != 0 || output == "" {
		return errors.New(usage)
	}

	switch args[0] {
	case "generate":
		encoder, encoderErr := audiogen.NewFFmpeg(ffmpeg)
		if encoderErr != nil {
			return encoderErr
		}
		generator, constructorErr := audiogen.New(encoder)
		if constructorErr != nil {
			return constructorErr
		}
		return generator.Generate(ctx, output)
	case "fonts":
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			return errors.New("default HTTP transport is not configurable")
		}
		transport := base.Clone()
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, Timeout: httpClientTimeout, CheckRedirect: refuseRedirect}
		acquirer, constructorErr := audiogen.NewFontAcquirer(client)
		if constructorErr != nil {
			return constructorErr
		}
		return acquirer.Acquire(ctx, output)
	case "verify-fonts":
		root, openErr := os.OpenRoot(output)
		if errors.Is(openErr, os.ErrNotExist) {
			return audiogen.ErrFontBundleAbsent
		}
		if openErr != nil {
			return openErr
		}
		defer func() { err = errors.Join(err, root.Close()) }()
		return audiogen.VerifyFonts(ctx, root.FS())
	default:
		return errors.New(usage)
	}
}

func refuseRedirect(_ *http.Request, _ []*http.Request) error {
	return errors.New("noto sans pinned downloads must not redirect")
}
