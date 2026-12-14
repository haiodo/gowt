package gowt

import "testing"

// The Divider hairline must read on the window background of both themes: the light Layer is F3F3F3 and
// the dark one 202020 (internal/fluent), and on Windows the line takes its tint from the background.
func TestDividerColor(t *testing.T) {
	for _, c := range []struct {
		name string
		bg   RGB
		want RGB
		up   bool // the line is lighter than the background
	}{
		{"light", RGB{0xF3, 0xF3, 0xF3}, RGB{0xD6, 0xD6, 0xD6}, false},
		{"dark", RGB{0x20, 0x20, 0x20}, RGB{0x3B, 0x3B, 0x3B}, true},
	} {
		got := dividerColor(c.bg)
		if got != c.want {
			t.Errorf("%s: divider over %v is %v, want %v", c.name, c.bg, got, c.want)
		}
		levels := int(got.R) - int(c.bg.R)
		if (levels > 0) != c.up {
			t.Errorf("%s: the line %v is on the wrong side of the background %v", c.name, got, c.bg)
		}
		if levels < 20 && -levels < 20 {
			t.Errorf("%s: the line %v sits %d levels from the background %v, want 20 or more", c.name, got, levels, c.bg)
		}
	}
}
