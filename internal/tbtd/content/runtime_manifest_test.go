// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"errors"
	"testing"
)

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
