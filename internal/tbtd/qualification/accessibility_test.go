// Copyright (C) 2026 crawter
// All rights reserved.

package qualification

import (
	"errors"
	"testing"

	"too-broke-to-die/internal/tbtd/settings"
)

// This verifies the advertised boundary, not native glyph rendering or human
// readability. Renderer regressions exercise dialogue/card/marker layout there.
func TestMinimumMutedWindowContract(t *testing.T) {
	for _, test := range []struct {
		name   string
		width  int
		height int
		valid  bool
	}{
		{name: "minimum supported window", width: 1280, height: 720, valid: true},
		{name: "one pixel too narrow", width: 1279, height: 720},
		{name: "one pixel too short", width: 1280, height: 719},
	} {
		t.Run(test.name, func(t *testing.T) {
			values := settings.Defaults(t.Context())
			values.Display = settings.Display{Mode: settings.Windowed, Width: test.width, Height: test.height}
			values.Audio = settings.Audio{}

			err := values.Validate(t.Context())

			if test.valid {
				if err != nil {
					t.Fatal(err)
				}
				if !values.Interface.DialogueCaptions || !values.Interface.SoundCaptions {
					t.Fatal("muted minimum-window configuration lost default-on essential captions")
				}
			} else if !errors.Is(err, settings.ErrInvalid) {
				t.Fatalf("unsupported display accepted: %dx%d: %v", test.width, test.height, err)
			}
		})
	}
}
