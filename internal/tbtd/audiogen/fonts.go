// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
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
	"os"
	"slices"
	"time"
)

var _ HTTPDoer = (*http.Client)(nil)

const (
	// NotoRevision pins an unmodified static TTF distribution, not a webfont or
	// an OS-dependent fallback. Noto's usage page links this primary repository.
	NotoRevision        = "ffebf8c1ee449e544955a7e813c54f9b73848eac"
	notoBase            = "https://raw.githubusercontent.com/notofonts/noto-fonts/" + NotoRevision
	fontDownloadTimeout = 30 * time.Second
	maxFontBytes        = 2 << 20
)

// HTTPDoer is the font-acquisition HTTP boundary. Production supplies its client
// at the command boundary; neither synthesis nor the game performs downloads.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// FontSource identifies bytes in Noto's primary distribution. GitBlob is the
// upstream Git blob object id, not a digital signature or a SHA-256 digest.
type FontSource struct {
	Name         string `json:"name"`
	UpstreamPath string `json:"upstream_path"`
	GitBlob      string `json:"git_blob"`
	Size         int    `json:"size"`
}

// FontSources returns the exact unmodified files needed by the English UI.
func FontSources() []FontSource {
	return []FontSource{
		{Name: "NotoSans-Regular.ttf", UpstreamPath: "hinted/ttf/NotoSans/NotoSans-Regular.ttf", GitBlob: "d55220958aa51eeeb85048d746eabe43d2cd9f14", Size: 569208},
		{Name: "NotoSans-Bold.ttf", UpstreamPath: "hinted/ttf/NotoSans/NotoSans-Bold.ttf", GitBlob: "27131f8f479947ef1b6c1d0bc9ad5ab3d30bd831", Size: 575740},
		{Name: "OFL.txt", UpstreamPath: "LICENSE", GitBlob: "c82d72e422e2d08c5ab439b6bac7c2177ea0c565", Size: 4377},
	}
}

// FontExport records the measured bytes of a bundled, unmodified upstream file.
type FontExport struct {
	Source FontSource `json:"source"`
	SHA256 string     `json:"sha256"`
}

// FontProvenance accompanies the font files and their full upstream notice.
type FontProvenance struct {
	Family              string       `json:"family"`
	Revision            string       `json:"revision"`
	PrimaryDistribution string       `json:"primary_distribution"`
	UsageSource         string       `json:"usage_source"`
	License             string       `json:"license"`
	Notice              string       `json:"notice"`
	Modified            bool         `json:"modified"`
	Files               []FontExport `json:"files"`
}

// BundleFonts downloads only the pinned primary distribution over HTTPS,
// verifies its Git object ids and sizes, and writes the font, notice and
// measured provenance. No partial download or fallback font is installed.
func BundleFonts(ctx context.Context, client HTTPDoer, output string) (_ FontProvenance, err error) {
	defer mon.Task()(&ctx)(&err)

	if client == nil {
		return FontProvenance{}, errors.New("font HTTP client is required")
	}
	provenance := fontProvenance()
	var files [][]byte
	for _, source := range FontSources() {
		data, downloadErr := downloadFont(ctx, client, source)
		if downloadErr != nil {
			return FontProvenance{}, downloadErr
		}
		files = append(files, data)
		provenance.Files = append(provenance.Files, FontExport{Source: source, SHA256: digest(ctx, data)})
	}
	root, err := openOutput(ctx, output)
	if err != nil {
		return FontProvenance{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	for i, source := range FontSources() {
		if err = root.WriteFile(source.Name, files[i], 0644); err != nil {
			return FontProvenance{}, fmt.Errorf("bundle %s: %w", source.Name, err)
		}
	}
	if err = writeJSON(ctx, root, "provenance.json", provenance); err != nil {
		return FontProvenance{}, err
	}
	return provenance, nil
}

// VerifyFontBundle fails closed on an absent, modified, or substitute font or
// missing notice; it never downloads or repairs the directory it checks.
func VerifyFontBundle(ctx context.Context, files fs.FS) (err error) {
	defer mon.Task()(&ctx)(&err)

	expected := fontProvenance()
	for _, source := range FontSources() {
		if err = ctx.Err(); err != nil {
			return err
		}
		data, readErr := fs.ReadFile(files, source.Name)
		if readErr != nil {
			return fmt.Errorf("read bundled %s: %w", source.Name, readErr)
		}
		if err = verifyFont(ctx, source, data); err != nil {
			return err
		}
		expected.Files = append(expected.Files, FontExport{Source: source, SHA256: digest(ctx, data)})
	}
	data, err := fs.ReadFile(files, "provenance.json")
	if err != nil {
		return fmt.Errorf("read font provenance: %w", err)
	}
	var provenance FontProvenance
	if err = json.Unmarshal(data, &provenance); err != nil {
		return fmt.Errorf("decode font provenance: %w", err)
	}
	if provenance.Family != expected.Family || provenance.Revision != expected.Revision || provenance.PrimaryDistribution != expected.PrimaryDistribution || provenance.UsageSource != expected.UsageSource || provenance.License != expected.License || provenance.Notice != expected.Notice || provenance.Modified || !slices.Equal(provenance.Files, expected.Files) {
		return errors.New("font provenance does not match the pinned distribution")
	}
	return nil
}

func fontProvenance() FontProvenance {
	return FontProvenance{
		Family:              "Noto Sans",
		Revision:            NotoRevision,
		PrimaryDistribution: notoBase,
		UsageSource:         "https://notofonts.github.io/noto-docs/website/use/",
		License:             "OFL-1.1",
		Notice:              "OFL.txt",
		Modified:            false,
	}
}

func downloadFont(ctx context.Context, client HTTPDoer, source FontSource) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	ctx, cancel := context.WithTimeout(ctx, fontDownloadTimeout)
	defer cancel()

	base, err := url.Parse(notoBase)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath(source.UpstreamPath).String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", source.Name, err)
	}
	if response == nil || response.Body == nil {
		return nil, errors.New("empty font HTTP response")
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", source.Name, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxFontBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", source.Name, err)
	}
	if err = verifyFont(ctx, source, data); err != nil {
		return nil, err
	}
	return data, nil
}

func verifyFont(ctx context.Context, source FontSource, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	if len(data) != source.Size || len(data) > maxFontBytes {
		return fmt.Errorf("%s: upstream size mismatch", source.Name)
	}
	// SHA-1 here reproduces Git's blob identity, not an authentication scheme.
	hash := sha1.New()
	_, err = fmt.Fprintf(hash, "blob %d\x00", len(data))
	if err != nil {
		return err
	}
	if _, err = hash.Write(data); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != source.GitBlob {
		return fmt.Errorf("%s: upstream Git blob mismatch", source.Name)
	}
	return nil
}

// OpenFontBundle opens a local distribution for read-only verification.
func OpenFontBundle(ctx context.Context, directory string) (err error) {
	defer mon.Task()(&ctx)(&err)

	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	return VerifyFontBundle(ctx, root.FS())
}
