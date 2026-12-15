// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var _ fontDecoder = nativeFontDecoder{}

const (
	fontRevision    = "ffebf8c1ee449e544955a7e813c54f9b73848eac"
	fontBaseURL     = "https://raw.githubusercontent.com/notofonts/noto-fonts/"
	fontLicense     = "OFL-1.1"
	fontHTTPTimeout = 30 * time.Second
	maxFontBytes    = 2 << 20
)

// ErrFontBundleAbsent means every generated bundle artifact is absent, not corrupt.
var ErrFontBundleAbsent = errors.New("noto sans bundle absent; run go run ./cmd/tbtdaudio fonts")

// HTTPDoer is the acquisition network boundary; the caller owns the client.
type HTTPDoer interface {
	Do(request *http.Request) (*http.Response, error)
}

// FontFile pins an upstream git blob and records a SHA-256 of the installed bytes.
type FontFile struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Blob   string `json:"git_blob"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

// FontProvenance binds both font faces and the unmodified notice to one revision.
type FontProvenance struct {
	Family   string     `json:"family"`
	Revision string     `json:"revision"`
	License  string     `json:"license"`
	Files    []FontFile `json:"files"`
}

// FontAcquirer downloads only the pinned Noto bundle, never audio or replacement fonts.
type FontAcquirer struct {
	client HTTPDoer
}

// NewFontAcquirer borrows a network client from the command composition boundary.
func NewFontAcquirer(client HTTPDoer) (*FontAcquirer, error) {
	if client == nil {
		return nil, errors.New("font download client is required")
	}
	return &FontAcquirer{client: client}, nil
}

// Acquire verifies all downloads before installing files; provenance is installed last.
func (acquirer *FontAcquirer) Acquire(ctx context.Context, directory string) (err error) {
	defer mon.Task()(&ctx)(&err)

	if acquirer == nil || acquirer.client == nil {
		return errors.New("font acquirer requires a network client")
	}
	sources, err := fontSources(ctx)
	if err != nil {
		return err
	}
	return acquirer.acquire(ctx, directory, sources, nativeFontDecoder{})
}

func (acquirer *FontAcquirer) acquire(ctx context.Context, directory string, sources []FontFile, decoder fontDecoder) (err error) {
	defer mon.Task()(&ctx)(&err)

	files := make(map[string][]byte, len(sources)+1)
	order := make([]string, 0, len(sources)+1)
	for i := range sources {
		data, downloadErr := acquirer.download(ctx, sources[i].URL)
		if downloadErr != nil {
			return downloadErr
		}
		if err = checkPinnedFile(ctx, sources[i], data); err != nil {
			return err
		}
		sources[i].SHA256 = digest(ctx, data)
		files[sources[i].Name] = data
		order = append(order, sources[i].Name)
	}
	if err = decodeFonts(ctx, files, decoder); err != nil {
		return err
	}
	provenance := FontProvenance{Family: "Noto Sans", Revision: fontRevision, License: fontLicense, Files: sources}
	data, err := json.MarshalIndent(provenance, "", "  ")
	if err != nil {
		return err
	}
	files["provenance.json"] = append(data, '\n')
	order = append(order, "provenance.json")

	return installFiles(ctx, directory, order, files)
}

func (acquirer *FontAcquirer) download(ctx context.Context, address string) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	ctx, cancel := context.WithTimeout(ctx, fontHTTPTimeout)
	defer cancel()
	parsed, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "https" || parsed.Host != "raw.githubusercontent.com" {
		return nil, errors.New("font source is not the pinned primary distribution")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := acquirer.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download Noto Sans: %w", err)
	}
	if response == nil || response.Body == nil {
		return nil, errors.New("font download has no body")
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("font download HTTP status %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxFontBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFontBytes {
		return nil, errors.New("font download exceeded limit")
	}

	return data, nil
}

// VerifyFonts is read-only and offline. It rejects partial bundles, changed upstream
// pins, notices, hashes or provenance and decodes both faces with the runtime decoder.
// filesystem must be rooted at the font directory, not the repository root.
func VerifyFonts(ctx context.Context, filesystem fs.FS) (err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return errors.New("font filesystem is required")
	}
	sources, err := fontSources(ctx)
	if err != nil {
		return err
	}
	return verifyFonts(ctx, filesystem, sources, nativeFontDecoder{})
}

func verifyFonts(ctx context.Context, filesystem fs.FS, sources []FontFile, rasterizer fontDecoder) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(sources) != 3 {
		return errors.New("font bundle requires two faces and a notice")
	}
	names := []string{sources[0].Name, sources[1].Name, sources[2].Name, "provenance.json"}
	files := make(map[string][]byte, len(names))
	missing := 0
	for _, name := range names {
		data, readErr := fs.ReadFile(filesystem, name)
		if errors.Is(readErr, fs.ErrNotExist) {
			missing++
			continue
		}
		if readErr != nil {
			return fmt.Errorf("read %s: %w", name, readErr)
		}
		files[name] = data
	}
	if missing == len(names) {
		return ErrFontBundleAbsent
	}
	if missing != 0 {
		return errors.New("incomplete Noto Sans bundle; fonts, OFL.txt and provenance.json are required")
	}
	for i := range sources {
		if err = checkPinnedFile(ctx, sources[i], files[sources[i].Name]); err != nil {
			return err
		}
		sources[i].SHA256 = digest(ctx, files[sources[i].Name])
	}
	var provenance FontProvenance
	decoder := json.NewDecoder(bytes.NewReader(files["provenance.json"]))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&provenance); err != nil {
		return fmt.Errorf("font provenance: %w", err)
	}
	var trailing json.RawMessage
	if err = decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("trailing font provenance data")
	}
	if provenance.Family != "Noto Sans" || provenance.Revision != fontRevision || provenance.License != fontLicense || !slices.Equal(provenance.Files, sources) {
		return errors.New("font provenance does not match pinned bundle")
	}

	return decodeFonts(ctx, files, rasterizer)
}

func fontSources(ctx context.Context) (_ []FontFile, err error) {
	defer mon.Task()(&ctx)(&err)

	base, err := url.Parse(fontBaseURL)
	if err != nil {
		return nil, err
	}
	return []FontFile{
		{Name: "NotoSans-Regular.ttf", URL: base.JoinPath(fontRevision, "hinted/ttf/NotoSans/NotoSans-Regular.ttf").String(), Blob: "d55220958aa51eeeb85048d746eabe43d2cd9f14", Size: 569208},
		{Name: "NotoSans-Bold.ttf", URL: base.JoinPath(fontRevision, "hinted/ttf/NotoSans/NotoSans-Bold.ttf").String(), Blob: "27131f8f479947ef1b6c1d0bc9ad5ab3d30bd831", Size: 575740},
		{Name: "OFL.txt", URL: base.JoinPath(fontRevision, "LICENSE").String(), Blob: "c82d72e422e2d08c5ab439b6bac7c2177ea0c565", Size: 4377},
	}, nil
}

func checkPinnedFile(ctx context.Context, source FontFile, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(data) != source.Size || gitBlob(ctx, data) != source.Blob {
		return fmt.Errorf("pinned Noto Sans file mismatch: %s", source.Name)
	}
	return nil
}

// gitBlob checks the distribution's git object identity, not a security signature.
// SHA-256 is additionally retained for export integrity; TLS authenticates acquisition.
func gitBlob(ctx context.Context, data []byte) string {
	defer mon.Task()(&ctx)(nil)

	input := append([]byte("blob "+strconv.Itoa(len(data))+"\x00"), data...)
	sum := sha1.Sum(input)
	return hex.EncodeToString(sum[:])
}

// fontDecoder is the native font rasterization boundary.
type fontDecoder interface {
	Decode(ctx context.Context, data []byte) error
}

type nativeFontDecoder struct{}

func (nativeFontDecoder) Decode(ctx context.Context, data []byte) error {
	return decodeFont(ctx, data)
}

func decodeFonts(ctx context.Context, files map[string][]byte, decoder fontDecoder) (err error) {
	defer mon.Task()(&ctx)(&err)

	for _, name := range []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf"} {
		if err = decoder.Decode(ctx, files[name]); err != nil {
			return fmt.Errorf("decode %s: %w", name, err)
		}
	}
	return nil
}

func decodeFont(ctx context.Context, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(data) < 12 || len(data) > maxFontBytes {
		return errors.New("invalid font size")
	}
	codepoints := []rune{'A', 'g', '0', '\u2014'}
	glyphs := rl.LoadFontData(data, 24, codepoints, int32(len(codepoints)), rl.FontDefault)
	if len(glyphs) != 0 {
		defer rl.UnloadFontData(glyphs)
	}
	if len(glyphs) != len(codepoints) {
		return errors.New("font decoder returned incomplete glyphs")
	}
	for i, glyph := range glyphs {
		if glyph.Value != int32(codepoints[i]) || glyph.Image.Data == nil || glyph.Image.Width <= 0 || glyph.Image.Height <= 0 {
			return errors.New("font decoder returned invalid glyph image")
		}
	}

	return ctx.Err()
}
