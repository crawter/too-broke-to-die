// Copyright (C) 2026 crawter
// All rights reserved.

//go:build linux

package platform

import (
	"errors"
	"testing"
)

func TestProductDataDirectoryLinux(t *testing.T) {
	failure := errors.New("home unavailable")
	cases := []struct {
		name    string
		xdg     string
		home    string
		homeErr error
		want    string
		wantErr error
	}{
		{name: "xdg", xdg: "/data", homeErr: failure, want: "/data/hexforge/the-last-receipt"},
		{name: "home", home: "/home/player", want: "/home/player/.local/share/hexforge/the-last-receipt"},
		{name: "relative xdg", xdg: "relative", wantErr: ErrInvalidPath},
		{name: "relative home", home: "relative", wantErr: ErrInvalidPath},
		{name: "empty home", wantErr: ErrInvalidPath},
		{name: "home failure", homeErr: failure, wantErr: failure},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			inputs := DirectoryInputs{
				Getenv: func(key string) string {
					if key != "XDG_DATA_HOME" {
						t.Errorf("unexpected environment key %q", key)
					}
					return test.xdg
				},
				HomeDir: func() (string, error) { return test.home, test.homeErr },
			}

			path, err := ProductDataDirectory(t.Context(), inputs)

			if path != test.want || !errors.Is(err, test.wantErr) {
				t.Fatalf("got %q, %v; want %q, %v", path, err, test.want, test.wantErr)
			}
		})
	}
}
