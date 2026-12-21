//go:build windows

package fluent

import (
	"unsafe"

	"github.com/haiodo/gowt/internal/win32"
	"github.com/haiodo/gowt/swt"
)

const (
	wmPrintClient = 0x318
)

// Windows paints TABP_BODY light even for dark content, so draw the tab surface ourselves.
func Tabs(f *swt.TabFolder) {
	d := f.GetDisplay()
	if !d.DarkContent() || d.GetHighContrast() {
		return
	}
	pal := Current(d)
	bg := pal.Layer()
	f.SetBackgroundWithColor(swt.NewColorRedGreenBlue(int32(bg.R), int32(bg.G), int32(bg.B)))
	f.SetBackgroundMode(swt.INHERIT_DEFAULT)
	hwnd := uintptr(f.Handle)
	draw := func(hdc uintptr, w, h int32) {
		p := newPainter(d, hdc)
		defer p.done()
		background := f.GetBackground().GetRGB()
		base := RGB{uint8(background.Red), uint8(background.Green), uint8(background.Blue)}
		p.fillRect(base, 0, 0, w, h)
		fg := pal.Text
		if !win32.PrefersLightText(base.R, base.G, base.B) {
			fg = RGB{}
		}
		if f.HasCustomForeground() {
			c := f.GetForeground().GetRGB()
			fg = RGB{uint8(c.Red), uint8(c.Green), uint8(c.Blue)}
		}
		if !f.IsEnabled() {
			fg = pal.Disabled
		}
		p.gc.SetForeground(p.color(fg))
		dpi := dpiOf(hwnd)
		selection := f.GetSelectionIndex()
		for i, item := range f.GetItems() {
			b := item.GetBoundsInPixels()
			selected := int32(i) == selection
			if selected {
				p.fillRect(pal.Black.over(0.06, base), b.X, b.Y, b.Width, b.Height)
				lineY := b.Y + b.Height - px(2, dpi)
				if f.GetStyle()&swt.BOTTOM != 0 {
					lineY = b.Y
				}
				p.fillRect(pal.Accent, b.X+px(4, dpi), lineY, b.Width-px(8, dpi), px(2, dpi))
			}
			text := item.GetText()
			ext := p.gc.TextExtentInPixels(text, swt.DRAW_MNEMONIC)
			image := item.GetImage()
			var iw, ih, gap int32
			if image != nil {
				bounds := image.GetBoundsInPixels()
				iw, ih = bounds.Width, bounds.Height
				if text != "" {
					gap = px(4, dpi)
				}
			}
			x := b.X + (b.Width-iw-gap-ext.X)/2
			if image != nil {
				z := p.gc.GetZoom()
				p.gc.DrawImage(image, swt.DPIUtilPixelToPoint(x, z), swt.DPIUtilPixelToPoint(b.Y+(b.Height-ih)/2, z))
				x += iw + gap
			}
			p.gc.DrawTextInPixels(text, x, b.Y+(b.Height-ext.Y)/2, swt.DRAW_TRANSPARENT|swt.DRAW_MNEMONIC)
			if selected && focused(hwnd) && call(pSendMessage, hwnd, wmQueryUIState, 0, 0)&uisfHideFocus == 0 {
				p.gc.DrawFocusInPixels(b.X+2, b.Y+2, b.Width-4, b.Height-4)
			}
		}
	}
	chain(hwnd, func(hwnd, msg, wp, lp uintptr, def func() uintptr) (uintptr, bool) {
		switch msg {
		case wmEraseBkgnd:
			return 1, true
		case wmPaint:
			bufferedPaint(hwnd, draw)
		case wmPrintClient:
			var r rect
			call(pGetClientRect, hwnd, uintptr(unsafe.Pointer(&r)))
			old := call(pSelectObject, wp, call(pSendMessage, hwnd, wmGetFont, 0, 0))
			draw(wp, r.right, r.bottom)
			call(pSelectObject, wp, old)
		default:
			return 0, false
		}
		return 0, true
	})
}
