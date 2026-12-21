package gowt

import (
	"github.com/haiodo/gowt/internal/fluent"
	"github.com/haiodo/gowt/internal/win32"
	"github.com/haiodo/gowt/swt"
)

func tabTextColors(f *swt.CTabFolder, fg, dim, base, strip RGB) (RGB, RGB) {
	d := f.GetDisplay()
	if !d.DarkContent() || d.GetHighContrast() || f.HasCustomForeground() || f.HasCustomBackground() {
		return fg, dim
	}
	if !win32.PrefersLightText(base.R, base.G, base.B) {
		return fg, dim
	}
	t := fluent.Current(d).Text
	fg = RGB{t.R, t.G, t.B}
	return fg, mixRGB(strip, fg, 0.75)
}

// tabSeparator is the WinUI divider: the text colour at 15% over the background.
func tabSeparator(_ *swt.Display, bg, fg RGB, _ bool) RGB { return mixRGB(bg, fg, 0.15) }

// dividerSeparator is the WinUI separator over bg, the stroke the card and field edges of the palette
// use; the system text colour tabSeparator mixes in stays black in the dark theme.
func dividerSeparator(_ *swt.Display, bg, _ RGB, _ bool) RGB { return dividerColor(bg) }

// glassSeparator is tabSeparator as a colour and alpha, for drawing over a background not known here.
func glassSeparator(fg RGB, _ bool) (RGB, int32) { return fg, 38 }

func tabAccent(d *swt.Display, _ bool) RGB {
	a := fluent.Current(d).Accent
	return RGB{a.R, a.G, a.B}
}

// tabRadius is the corner radius of the selected tab, tabDividers whether unselected neighbours have a divider.
const (
	tabRadius   = 8
	tabDividers = true
)
