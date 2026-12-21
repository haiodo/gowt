package gowt

import (
	"github.com/haiodo/gowt/internal/win32"
	"github.com/haiodo/gowt/swt"
)

const emGetRect = 0xb2 // EM_GETRECT

// paintOver runs draw in the Paint event, which an edit control sends after its own WM_PAINT.
func paintOver(t *swt.Text, draw func(g *swt.GC)) {
	t.AddPaintListener(painter(func(e *swt.PaintEvent) {
		if t.GetStyle()&swt.MULTI == 0 && t.IsFocusControl() {
			return
		}
		draw(e.Gc)
	}))
}

// hintColor is COLOR_GRAYTEXT, the colour of a cue banner.
func hintColor(t *swt.Text) *swt.Color {
	bg := t.GetBackground().GetRGB()
	if t.GetDisplay().DarkContent() && !t.GetDisplay().GetHighContrast() && win32.PrefersLightText(uint8(bg.Red), uint8(bg.Green), uint8(bg.Blue)) {
		fg := t.GetForeground().GetRGB()
		color := mixRGB(RGB{uint8(bg.Red), uint8(bg.Green), uint8(bg.Blue)}, RGB{uint8(fg.Red), uint8(fg.Green), uint8(fg.Blue)}, 0.65)
		return swt.NewColorRedGreenBlue(int32(color.R), int32(color.G), int32(color.B))
	}
	return t.GetDisplay().GetSystemColor(swt.COLOR_WIDGET_DISABLED_FOREGROUND)
}

// hintOrigin is the top left of the edit's formatting rectangle. Text.GetCaretLocation is not used:
// on an empty edit it inserts and removes a character to measure.
func hintOrigin(t *swt.Text) (x, y int32) {
	r := win32.NewRECT()
	win32.OSSendMessageOverload13(t.Handle, emGetRect, 0, r)
	z := t.GetAutoscalingZoom()
	return swt.DPIUtilPixelToPoint(r.Left, z), swt.DPIUtilPixelToPoint(r.Top, z)
}

// Windows paints the native cue banner in system gray even on a dark edit background.
func platformSingleHint(t *swt.Text) {
	if t.GetMessage() == "" || t.GetStyle()&swt.MULTI != 0 || !t.GetDisplay().DarkContent() || t.GetDisplay().GetHighContrast() {
		return
	}
	win32.OSSendMessageOverload2(t.Handle, win32.OSEM_SETCUEBANNER, 0, []uint16{0})
	multiHint(t)
}
