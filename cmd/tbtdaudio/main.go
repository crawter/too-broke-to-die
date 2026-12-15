// Copyright (C) 2026 crawter
// All rights reserved.

// Command tbtdaudio produces The Last Receipt's original audio and acquires its
// pinned Noto Sans distribution. It does not open audio or graphics devices.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spacemonkeygo/monkit/v3"

	"too-broke-to-die/internal/tbtd/audiogen"
)

const downloadTimeout = 30 * time.Second

var mon = monkit.Package()

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	client := &http.Client{Timeout: downloadTimeout}
	err := run(ctx, os.Args[1:], os.Stdout, client)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, output io.Writer, client audiogen.HTTPDoer) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(args) == 0 {
		return errors.New("usage: tbtdaudio generate [-out directory] [-ffmpeg executable] | fonts|verify-fonts [-out directory]")
	}
	var defaultDirectory string
	switch args[0] {
	case "generate":
		defaultDirectory = "content/audio"
	case "fonts", "verify-fonts":
		defaultDirectory = "content/fonts"
	default:
		return fmt.Errorf("unknown audio command %q", args[0])
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("out", defaultDirectory, "output directory (verify-fonts is read-only)")
	var encoderPath string
	if args[0] == "generate" {
		flags.StringVar(&encoderPath, "ffmpeg", "", "installed FFmpeg executable with libvorbis support")
	}
	if err = flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *directory == "" {
		return errors.New("unexpected positional arguments or empty output directory")
	}

	switch args[0] {
	case "generate":
		var encoder audiogen.VorbisEncoder
		if encoderPath != "" {
			ffmpeg, encoderErr := audiogen.NewFFmpeg(ctx, encoderPath)
			if encoderErr != nil {
				return encoderErr
			}
			encoder = ffmpeg
		}
		inventory, generateErr := audiogen.GenerateWithEncoder(ctx, *directory, encoder)
		return errors.Join(generateErr, json.NewEncoder(output).Encode(inventory))
	case "fonts":
		provenance, bundleErr := audiogen.BundleFonts(ctx, client, *directory)
		if bundleErr != nil {
			return bundleErr
		}
		return json.NewEncoder(output).Encode(provenance)
	case "verify-fonts":
		return audiogen.OpenFontBundle(ctx, *directory)
	default:
		return errors.New("unreachable audio command")
	}
}
