// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	_ StreamEncoder = (*FFmpeg)(nil)
	_ io.Writer     = (*boundedBuffer)(nil)
)

const (
	maxEncodedBytes = 16 << 20
	processTimeout  = 2 * time.Minute
	pcmBits         = 16
	wavHeaderBytes  = 44
	wavFormatSize   = 16
	wavPCMEncoding  = 1
	maxDiagnostic   = 64 << 10
)

// StreamEncoder encodes PCM as Ogg Vorbis; it must honor cancellation.
type StreamEncoder interface {
	Encode(ctx context.Context, wav []byte) ([]byte, error)
}

// FFmpeg invokes an explicitly selected external encoder, with no shell or fallback.
type FFmpeg struct {
	path string
}

// NewFFmpeg requires a nonempty executable path or command name.
func NewFFmpeg(path string) (*FFmpeg, error) {
	if path == "" {
		return nil, errors.New("generate requires -ffmpeg <path>, built with libvorbis")
	}
	return &FFmpeg{path: path}, nil
}

// Encode requests libvorbis explicitly; missing encoders fail rather than emit WAV.
func (encoder *FFmpeg) Encode(ctx context.Context, wav []byte) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	if encoder == nil || encoder.path == "" {
		return nil, errors.New("FFmpeg executable is required")
	}
	ctx, cancel := context.WithTimeout(ctx, processTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, encoder.path,
		"-hide_banner", "-loglevel", "error", "-nostdin", "-f", "wav", "-i", "pipe:0",
		"-map_metadata", "-1", "-vn", "-c:a", "libvorbis", "-q:a", "5",
		"-ar", "48000", "-ac", "1", "-fflags", "+bitexact", "-f", "ogg", "pipe:1")
	command.WaitDelay = time.Second
	command.Stdin = bytes.NewReader(wav)
	output := &boundedBuffer{limit: maxEncodedBytes}
	diagnostic := &boundedBuffer{limit: maxDiagnostic}
	command.Stdout, command.Stderr = output, diagnostic
	if err = command.Run(); err != nil {
		return nil, fmt.Errorf("FFmpeg libvorbis: %w; %s", errors.Join(ctx.Err(), err), diagnostic.String())
	}
	if !isVorbis(output.Bytes()) {
		return nil, errors.New("encoder did not produce Ogg Vorbis")
	}

	return output.Bytes(), nil
}

// boundedBuffer prevents a broken external process from allocating unbounded output.
type boundedBuffer struct {
	data  bytes.Buffer
	limit int
}

func (buffer *boundedBuffer) Write(data []byte) (int, error) {
	if len(data) > buffer.limit-buffer.data.Len() {
		return 0, errors.New("external encoder output exceeded limit")
	}
	return buffer.data.Write(data)
}

func (buffer *boundedBuffer) Bytes() []byte { return buffer.data.Bytes() }

func (buffer *boundedBuffer) String() string { return buffer.data.String() }

// WAVBytes encodes bounded normalized PCM as little-endian signed 16-bit WAV.
func WAVBytes(ctx context.Context, clip Clip) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	if _, err = Validate(ctx, clip); err != nil {
		return nil, err
	}
	dataSize := len(clip.Samples) * (pcmBits / 8)
	// Validate bounds the buffer to one minute of 48 kHz stereo, fitting uint32.
	data := make([]byte, wavHeaderBytes, wavHeaderBytes+dataSize)
	copy(data[0:4], "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(dataSize+wavHeaderBytes-8))
	copy(data[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:20], wavFormatSize)
	binary.LittleEndian.PutUint16(data[20:22], wavPCMEncoding)
	binary.LittleEndian.PutUint16(data[22:24], uint16(clip.Channels))
	binary.LittleEndian.PutUint32(data[24:28], uint32(clip.SampleRate))
	binary.LittleEndian.PutUint32(data[28:32], uint32(clip.SampleRate*clip.Channels*pcmBits/8))
	binary.LittleEndian.PutUint16(data[32:34], uint16(clip.Channels*pcmBits/8))
	binary.LittleEndian.PutUint16(data[34:36], pcmBits)
	copy(data[36:40], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(dataSize))
	for _, sample := range clip.Samples {
		value := int16(math.Round(sample * math.MaxInt16))
		// The unsigned conversion preserves the signed PCM two's-complement bits.
		data = binary.LittleEndian.AppendUint16(data, uint16(value))
	}

	return data, nil
}

// Decode uses the runtime's native in-memory decoder without opening any device.
// Only WAV PCM and Ogg Vorbis are accepted; dimensions are checked before copying.
func Decode(ctx context.Context, format Format, data []byte) (_ Clip, err error) {
	defer mon.Task()(&ctx)(&err)

	if len(data) == 0 || len(data) > maxEncodedBytes {
		return Clip{}, errors.New("invalid encoded audio size")
	}
	switch format {
	case WAV:
		if len(data) < wavHeaderBytes || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
			return Clip{}, errors.New("not a WAV container")
		}
	case Vorbis:
		if !isVorbis(data) {
			return Clip{}, errors.New("not Ogg Vorbis")
		}
	default:
		return Clip{}, errors.New("unsupported audio format")
	}
	wave := rl.LoadWaveFromMemory("."+string(format), data, int32(len(data)))
	if wave.Data != nil {
		defer rl.UnloadWave(wave)
	}
	if !rl.IsWaveValid(wave) || wave.SampleRate != SampleRate || (wave.Channels != 1 && wave.Channels != 2) || wave.FrameCount > SampleRate*uint32(maxDuration/time.Second) {
		return Clip{}, errors.New("invalid decoded audio dimensions")
	}
	source := rl.LoadWaveSamples(wave)
	if len(source) == 0 {
		return Clip{}, errors.New("decode produced no samples")
	}
	defer rl.UnloadWaveSamples(source)
	clip := Clip{Samples: make([]float64, len(source)), SampleRate: int(wave.SampleRate), Channels: int(wave.Channels)}
	for i, sample := range source {
		clip.Samples[i] = float64(sample)
	}

	return clip, ctx.Err()
}

func isVorbis(data []byte) bool {
	return len(data) >= 35 && string(data[:4]) == "OggS" && bytes.Contains(data[:min(len(data), 512)], []byte("\x01vorbis"))
}
