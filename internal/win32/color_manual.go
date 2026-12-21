//go:build windows

package win32

import "math"

// PrefersLightText reports whether white has more contrast than black against the background.
func PrefersLightText(r, g, b uint8) bool {
	linear := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r)+0.7152*linear(g)+0.0722*linear(b) < 0.1791287847
}
