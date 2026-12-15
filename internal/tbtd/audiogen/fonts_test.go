// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var (
	_ HTTPDoer    = (*fontHTTP)(nil)
	_ HTTPDoer    = (*fixtureFontHTTP)(nil)
	_ fontDecoder = (*fixtureFontDecoder)(nil)
)

type fontHTTP struct {
	status   int
	body     string
	err      error
	requests []*http.Request
}

func (client *fontHTTP) Do(request *http.Request) (*http.Response, error) {
	client.requests = append(client.requests, request)
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	if client.err != nil {
		return nil, client.err
	}
	return &http.Response{StatusCode: client.status, Body: io.NopCloser(strings.NewReader(client.body))}, nil
}

// fixtureFontHTTP serves test-owned bytes; it never contacts the distribution.
type fixtureFontHTTP struct {
	files map[string][]byte
}

func (client *fixtureFontHTTP) Do(request *http.Request) (*http.Response, error) {
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	data, ok := client.files[request.URL.String()]
	if !ok {
		return nil, errors.New("unexpected fixture URL")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
}

// fixtureFontDecoder substitutes only native rasterization, not bundle validation.
// These bytes are deliberately not fonts and must never enter the real decoder.
type fixtureFontDecoder struct {
	faces   map[string][]byte
	decoded map[string]int
}

func (decoder *fixtureFontDecoder) Decode(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for name, face := range decoder.faces {
		if bytes.Equal(data, face) {
			decoder.decoded[name]++
			return nil
		}
	}
	return errors.New("unexpected font decoder input")
}

func TestFontAcquisitionAndVerificationWithControlledDecoder(t *testing.T) {
	sources, err := fontSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	fixtures := map[string][]byte{
		"NotoSans-Regular.ttf": []byte("test regular face; native decoder substituted"),
		"NotoSans-Bold.ttf":    []byte("test bold face; native decoder substituted"),
		"OFL.txt":              []byte("test distribution notice; not a font licence"),
	}
	client := &fixtureFontHTTP{files: make(map[string][]byte)}
	decoder := &fixtureFontDecoder{
		faces: map[string][]byte{
			"regular": fixtures["NotoSans-Regular.ttf"],
			"bold":    fixtures["NotoSans-Bold.ttf"],
		},
		decoded: make(map[string]int),
	}
	for i := range sources {
		data := fixtures[sources[i].Name]
		blob := sha1.Sum(append(fmt.Appendf(nil, "blob %d%c", len(data), 0), data...))
		sources[i].Size = len(data)
		sources[i].Blob = hex.EncodeToString(blob[:])
		client.files[sources[i].URL] = data
	}
	acquirer, err := NewFontAcquirer(client)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()

	err = acquirer.acquire(t.Context(), directory, slices.Clone(sources), decoder)
	if err != nil {
		t.Fatal(err)
	}

	installed := make(fstest.MapFS)
	for name, want := range fixtures {
		data, readErr := os.ReadFile(filepath.Join(directory, name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !bytes.Equal(data, want) {
			t.Fatalf("acquisition changed %s", name)
		}
		installed[name] = &fstest.MapFile{Data: data}
	}
	data, err := os.ReadFile(filepath.Join(directory, "provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	installed["provenance.json"] = &fstest.MapFile{Data: data}
	var provenance FontProvenance
	if err = json.Unmarshal(data, &provenance); err != nil {
		t.Fatal(err)
	}
	if provenance.Family != "Noto Sans" || provenance.Revision != "ffebf8c1ee449e544955a7e813c54f9b73848eac" || provenance.License != "OFL-1.1" || len(provenance.Files) != 3 {
		t.Fatalf("incorrect bundle provenance: %+v", provenance)
	}
	for _, file := range provenance.Files {
		sum := sha256.Sum256(fixtures[file.Name])
		if file.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("provenance does not bind installed %s", file.Name)
		}
	}

	t.Run("offline verification is read-only", func(t *testing.T) {
		before := copyFontFiles(installed)

		err := verifyFonts(t.Context(), installed, slices.Clone(sources), decoder)
		if err != nil {
			t.Fatal(err)
		}

		for name, file := range before {
			if !bytes.Equal(file.Data, installed[name].Data) {
				t.Fatalf("verification mutated %s", name)
			}
		}
		if len(installed) != 4 || decoder.decoded["regular"] != 2 || decoder.decoded["bold"] != 2 {
			t.Fatal("acquisition and verification must each decode both faces without writing files")
		}
	})
	for _, name := range []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "OFL.txt", "provenance.json"} {
		t.Run("reject corrupted "+name, func(t *testing.T) {
			corrupt := copyFontFiles(installed)
			corrupt[name].Data[len(corrupt[name].Data)/2] ^= 1

			err := verifyFonts(t.Context(), corrupt, slices.Clone(sources), decoder)

			if err == nil || errors.Is(err, ErrFontBundleAbsent) {
				t.Fatalf("corrupt bundle was accepted or skipped: %v", err)
			}
		})
	}
}

func TestVerifyFontAbsencePartialAndCorruption(t *testing.T) {
	cases := []struct {
		name  string
		files fstest.MapFS
		want  error
	}{
		{name: "absent", files: fstest.MapFS{}, want: ErrFontBundleAbsent},
		{name: "README only", files: fstest.MapFS{"README.md": &fstest.MapFile{Data: []byte("handoff")}}, want: ErrFontBundleAbsent},
		{name: "partial", files: fstest.MapFS{"NotoSans-Regular.ttf": &fstest.MapFile{Data: []byte("invalid")}}},
		{name: "corrupt", files: fstest.MapFS{
			"NotoSans-Regular.ttf": &fstest.MapFile{Data: []byte("invalid")},
			"NotoSans-Bold.ttf":    &fstest.MapFile{Data: []byte("invalid")},
			"OFL.txt":              &fstest.MapFile{Data: []byte("invalid")},
			"provenance.json":      &fstest.MapFile{Data: []byte("{}")},
		}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			before := copyFontFiles(test.files)

			err := VerifyFonts(t.Context(), test.files)

			if err == nil || (test.want != nil && !errors.Is(err, test.want)) || (test.want == nil && errors.Is(err, ErrFontBundleAbsent)) {
				t.Fatalf("incorrect font verification result: %v", err)
			}
			if len(test.files) != len(before) {
				t.Fatal("verification wrote a file")
			}
			for name, file := range before {
				if !bytes.Equal(file.Data, test.files[name].Data) {
					t.Fatalf("verification mutated %s", name)
				}
			}
		})
	}
}

func TestFontAcquisitionFailuresDoNotPublish(t *testing.T) {
	failure := errors.New("network unavailable")
	cases := []struct {
		name   string
		client *fontHTTP
		want   error
	}{
		{name: "network", client: &fontHTTP{err: failure}, want: failure},
		{name: "status", client: &fontHTTP{status: http.StatusNotFound, body: "not found"}},
		{name: "wrong blob", client: &fontHTTP{status: http.StatusOK, body: "not the pinned font"}},
		{name: "oversized", client: &fontHTTP{status: http.StatusOK, body: strings.Repeat("x", (2<<20)+1)}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			acquirer, err := NewFontAcquirer(test.client)
			if err != nil {
				t.Fatal(err)
			}

			err = acquirer.Acquire(t.Context(), directory)

			if err == nil || (test.want != nil && !errors.Is(err, test.want)) {
				t.Fatalf("incorrect acquisition result: %v", err)
			}
			entries, readErr := os.ReadDir(directory)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(entries) != 0 {
				t.Fatal("failed acquisition published bundle artifacts")
			}
			if len(test.client.requests) != 1 {
				t.Fatal("acquisition did not stop at first failed download")
			}
			request := test.client.requests[0]
			if request.URL.String() != "https://raw.githubusercontent.com/notofonts/noto-fonts/ffebf8c1ee449e544955a7e813c54f9b73848eac/hinted/ttf/NotoSans/NotoSans-Regular.ttf" {
				t.Fatalf("unversioned or unexpected font source: %s", request.URL)
			}
			if _, ok := request.Context().Deadline(); !ok {
				t.Fatal("font download has no deadline")
			}
		})
	}
}

func TestFontDownloadAndCancellation(t *testing.T) {
	client := &fontHTTP{status: http.StatusOK, body: "downloaded bytes"}
	acquirer, err := NewFontAcquirer(client)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	address := "https://raw.githubusercontent.com/notofonts/noto-fonts/pinned"

	data, err := acquirer.download(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	_, canceledErr := acquirer.download(ctx, address)

	if string(data) != "downloaded bytes" {
		t.Fatal("download bytes changed")
	}
	if !errors.Is(canceledErr, context.Canceled) {
		t.Fatalf("lost font cancellation: %v", canceledErr)
	}
}

func TestBundledNotoSans(t *testing.T) {
	root, err := os.OpenRoot(filepath.Join("..", "..", "..", "content", "fonts"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("Noto Sans bundle absent; manual handoff: go run ./cmd/tbtdaudio fonts; no font assets generated by tests")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	err = VerifyFonts(t.Context(), root.FS())
	if errors.Is(err, ErrFontBundleAbsent) {
		t.Skip("Noto Sans bundle absent; manual handoff: go run ./cmd/tbtdaudio fonts; no font assets generated by tests")
	}
	if err != nil {
		t.Fatal(err)
	}

	files := make(fstest.MapFS)
	for _, name := range []string{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "OFL.txt", "provenance.json"} {
		data, readErr := fs.ReadFile(root.FS(), name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	for name := range files {
		t.Run(name, func(t *testing.T) {
			corrupt := copyFontFiles(files)
			corrupt[name].Data[len(corrupt[name].Data)/2] ^= 1

			err := VerifyFonts(t.Context(), corrupt)

			if err == nil || errors.Is(err, ErrFontBundleAbsent) {
				t.Fatal("corrupted bundle was accepted or skipped")
			}
		})
	}
}

func copyFontFiles(files fstest.MapFS) fstest.MapFS {
	result := make(fstest.MapFS, len(files))
	for name, file := range files {
		result[name] = &fstest.MapFile{Data: bytes.Clone(file.Data), Mode: file.Mode}
	}
	return result
}
