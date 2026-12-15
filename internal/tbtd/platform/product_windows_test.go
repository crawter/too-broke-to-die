// Copyright (C) 2026 crawter
// All rights reserved.

//go:build windows

package platform

import (
	"errors"
	"testing"
)

func TestProductDataDirectoryWindows(t *testing.T) {
	failure := errors.New("known folder unavailable")
	cases := []struct {
		name    string
		base    string
		err     error
		want    string
		wantErr error
	}{
		{name: "local app data", base: `C:\Users\Player\AppData\Local`, want: `C:\Users\Player\AppData\Local\Hexforge\TheLastReceipt`},
		{name: "relative", base: "relative", wantErr: ErrInvalidPath},
		{name: "empty", wantErr: ErrInvalidPath},
		{name: "unavailable", err: failure, wantErr: failure},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			inputs := DirectoryInputs{LocalAppData: func() (string, error) { return test.base, test.err }}

			path, err := ProductDataDirectory(t.Context(), inputs)

			if path != test.want || !errors.Is(err, test.wantErr) {
				t.Fatalf("got %q, %v; want %q, %v", path, err, test.want, test.wantErr)
			}
		})
	}
}
