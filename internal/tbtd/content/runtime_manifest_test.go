// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"io/fs"
	"testing"
)

var (
	_ fs.FS   = (*pictureReadMeter)(nil)
	_ fs.File = (*meteredPicture)(nil)
)

const runtimeFixturePicture = "content/fixture/image"

type pictureReadMeter struct {
	fs.FS
	bytesRead int
}

func (meter *pictureReadMeter) Open(name string) (fs.File, error) {
	file, err := meter.FS.Open(name)
	if err != nil || name != runtimeFixturePicture {
		return file, err
	}
	return &meteredPicture{File: file, meter: meter}, nil
}

type meteredPicture struct {
	fs.File
	meter *pictureReadMeter
}

func (picture *meteredPicture) Read(buffer []byte) (int, error) {
	n, err := picture.File.Read(buffer)
	picture.meter.bytesRead += n
	return n, err
}

func TestRuntimeManifestReusesOnlyDecodedPictureBytes(t *testing.T) {
	ctx := t.Context()
	files, generated := installedFixture(t)
	var encoded Manifest
	if err := json.Unmarshal(manifestBytesForTest(t, generated), &encoded); err != nil {
		t.Fatal(err)
	}
	fresh, reused := &pictureReadMeter{FS: files}, &pictureReadMeter{FS: files}

	if _, err := ValidateRuntimeManifest(ctx, fresh, &encoded, VerifyRelease); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateRuntimeManifest(ctx, reused, generated, VerifyRelease); err != nil {
		t.Fatal(err)
	}

	if reused.bytesRead == 0 || reused.bytesRead >= fresh.bytesRead {
		t.Fatalf("picture revalidation read %d bytes with a prior decode and %d without one", reused.bytesRead, fresh.bytesRead)
	}

	t.Run("changed bytes still require a full decode", func(t *testing.T) {
		// Preserve the header and length, but invalidate the final chunk CRC.
		pixels := bytes.Clone(files[runtimeFixturePicture].Data)
		pixels[len(pixels)-1] ^= 1
		files[runtimeFixturePicture].Data = pixels

		_, err := ValidateRuntimeManifest(t.Context(), files, generated, VerifyRelease)

		var formatErr png.FormatError
		if !ErrInvalid.Has(err) || !errors.As(err, &formatErr) {
			t.Fatalf("changed picture bytes were not decoded: %v", err)
		}
	})
}

func TestRuntimeManifestAllowsOnlyAbsentAudio(t *testing.T) {
	for _, test := range []struct {
		name    string
		remove  string
		corrupt string
		want    string
	}{
		{name: "mixed delivery", remove: "content/fixture/ogg", want: "MUS-FIXTURE"},
		{name: "missing picture", remove: "content/fixture/image"},
		{name: "missing font", remove: "content/fixture/font"},
		{name: "invalid present audio", remove: "content/fixture/ogg", corrupt: "content/fixture/one"},
	} {
		for _, installed := range []bool{false, true} {
			name := test.name + "/generated"
			if installed {
				name = test.name + "/installed"
			}
			t.Run(name, func(t *testing.T) {
				files, manifest := installedFixture(t)
				committed := manifestBytesForTest(t, manifest)
				delete(files, test.remove)
				if test.corrupt != "" {
					files[test.corrupt].Data = []byte("invalid present audio")
				}
				if installed {
					delete(files, "content/fixture/canvas")
				}

				var err error
				if installed {
					manifest, err = LoadInstalledRuntimeManifest(t.Context(), files, committed, VerifyRelease)
				} else {
					manifest, err = GenerateManifest(t.Context(), files)
				}
				var absent map[string]bool
				if err == nil {
					absent, err = ValidateRuntimeManifest(t.Context(), files, manifest, VerifyRelease)
				}

				if test.want == "" {
					if err == nil || (!ErrInvalid.Has(err) && !errors.Is(err, ErrFinalMediaMissing)) {
						t.Fatalf("runtime should reject this delivery: %v", err)
					}
					return
				}
				if err != nil || len(absent) != 1 || !absent[test.want] {
					t.Fatalf("runtime should silence only %s: %v, %v", test.want, absent, err)
				}
				if installed {
					if !bytes.Equal(committed, manifestBytesForTest(t, manifest)) {
						t.Fatal("startup changed installed compatibility bytes")
					}
					if _, err = LoadInstalledManifest(t.Context(), files, committed, VerifyRelease); err == nil {
						t.Fatal("strict installed validation tolerated absent audio")
					}
				} else if err = VerifyManifest(t.Context(), files, manifestBytesForTest(t, manifest), VerifyRelease); !errors.Is(err, ErrFinalMediaMissing) {
					t.Fatalf("release verification must still require audio: %v", err)
				}
			})
		}
	}
}
