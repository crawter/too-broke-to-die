// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	_ VorbisEncoder = (*FFmpeg)(nil)
	_ io.Writer     = (*limitedBuffer)(nil)
)

const (
	encoderTimeout   = 30 * time.Second
	encoderWaitDelay = time.Second
	maxEncodedBytes  = 8 << 20
	maxDiagnostic    = 64 << 10
	vorbisQuality    = 6
)

// VorbisEncoder is the external encoding boundary. The consumer independently
// decodes and measures returned bytes before allowing an export.
type VorbisEncoder interface {
	Encode(ctx context.Context, pcm PCM) (EncodedStream, error)
}

// Encoding records the actual tool build and arguments used for an export.
type Encoding struct {
	Tool    string   `json:"tool"`
	Version string   `json:"version"`
	Args    []string `json:"args"`
}

// EncodedStream is a candidate compressed stream, not a validated export.
type EncodedStream struct {
	Data     []byte
	Encoding Encoding
}

// FFmpeg calls an explicitly supplied, installed FFmpeg with libvorbis support.
// It does not install software, use a shell, or open audio devices.
type FFmpeg struct {
	executable string
	version    string
}

// NewFFmpeg resolves the executable and records its build identification.
// Codec availability is established by encoding, not by the version banner.
func NewFFmpeg(ctx context.Context, executable string) (_ *FFmpeg, err error) {
	defer mon.Task()(&ctx)(&err)

	if executable == "" {
		return nil, errors.New("FFmpeg executable is required")
	}
	resolved, err := exec.LookPath(executable)
	if err != nil {
		return nil, fmt.Errorf("resolve FFmpeg: %w", err)
	}
	version, err := runEncoder(ctx, resolved, []string{"-version"}, nil, maxDiagnostic)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(version, []byte("ffmpeg version ")) {
		return nil, errors.New("executable did not identify itself as FFmpeg")
	}
	return &FFmpeg{executable: resolved, version: strings.TrimSpace(string(version))}, nil
}

// Encode uses fixed-quality Vorbis, mono 48 kHz, deterministic muxing, and
// sample-index loop comments. The integration inventory also carries bounds;
// playback must not rely on a decoder honoring comments automatically.
func (encoder *FFmpeg) Encode(ctx context.Context, pcm PCM) (_ EncodedStream, err error) {
	defer mon.Task()(&ctx)(&err)

	if encoder == nil || encoder.executable == "" {
		return EncodedStream{}, ErrVorbisUnavailable
	}
	if pcm.LoopEnd == 0 {
		return EncodedStream{}, errors.New("vorbis bed requires loop boundaries")
	}
	wave, err := WAV(ctx, pcm)
	if err != nil {
		return EncodedStream{}, err
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "wav", "-i", "pipe:0", "-map", "0:a:0", "-map_metadata", "-1",
		"-c:a", "libvorbis", "-q:a", strconv.Itoa(vorbisQuality),
		"-ar", strconv.Itoa(SampleRate), "-ac", "1",
		"-flags:a", "+bitexact", "-fflags", "+bitexact",
		"-metadata", "LOOPSTART=" + strconv.Itoa(pcm.LoopStart),
		"-metadata", "LOOPEND=" + strconv.Itoa(pcm.LoopEnd),
		"-f", "ogg", "-serial_offset", "0", "pipe:1",
	}
	data, err := runEncoder(ctx, encoder.executable, args, wave, maxEncodedBytes)
	if err != nil {
		return EncodedStream{}, err
	}
	return EncodedStream{Data: data, Encoding: Encoding{Tool: "FFmpeg libvorbis", Version: encoder.version, Args: args}}, nil
}

// ValidateVorbis uses raylib's actual Ogg decoder without a window or playback
// device. Exact decoded duration and post-codec levels/seam must pass before
// source loop indices are safe for runtime use.
func ValidateVorbis(ctx context.Context, data []byte, source PCM) (_ Metrics, err error) {
	defer mon.Task()(&ctx)(&err)

	if _, err = Validate(ctx, source); err != nil {
		return Metrics{}, err
	}
	if source.LoopEnd == 0 || len(data) == 0 || len(data) > maxEncodedBytes || !bytes.HasPrefix(data, []byte("OggS")) {
		return Metrics{}, errors.New("invalid Ogg stream candidate")
	}
	// maxEncodedBytes is below int32's limit at the native decoder boundary.
	wave := rl.LoadWaveFromMemory(".ogg", data, int32(len(data)))
	if wave.Data != nil {
		defer rl.UnloadWave(wave)
	}
	if !rl.IsWaveValid(wave) || wave.SampleRate != SampleRate || wave.Channels != monoChannels || uint64(wave.FrameCount) != uint64(len(source.Samples)) {
		return Metrics{}, errors.New("ogg decoder rejected stream format or exact frame count")
	}
	samples := rl.LoadWaveSamples(wave)
	if len(samples) != len(source.Samples) {
		if len(samples) != 0 {
			rl.UnloadWaveSamples(samples)
		}
		return Metrics{}, errors.New("ogg decoder returned incomplete PCM")
	}
	defer rl.UnloadWaveSamples(samples)

	decoded := PCM{Samples: make([]float64, len(samples)), LoopStart: source.LoopStart, LoopEnd: source.LoopEnd}
	for i, sample := range samples {
		decoded.Samples[i] = float64(sample)
	}
	return Validate(ctx, decoded)
}

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	if len(data) > buffer.limit-buffer.buffer.Len() {
		return 0, errors.New("encoder output exceeded byte limit")
	}
	return buffer.buffer.Write(data)
}

func runEncoder(ctx context.Context, executable string, args []string, input []byte, limit int) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	ctx, cancel := context.WithTimeout(ctx, encoderTimeout)
	defer cancel()

	command := exec.CommandContext(ctx, executable, args...)
	command.WaitDelay = encoderWaitDelay
	command.Stdin = bytes.NewReader(input)
	output := &limitedBuffer{limit: limit}
	diagnostic := &limitedBuffer{limit: maxDiagnostic}
	command.Stdout, command.Stderr = output, diagnostic
	if err = command.Run(); err != nil {
		return nil, fmt.Errorf("FFmpeg: %w: %s", errors.Join(ctx.Err(), err), diagnostic.buffer.String())
	}
	return output.buffer.Bytes(), nil
}
