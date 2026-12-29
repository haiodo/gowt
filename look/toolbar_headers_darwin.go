package look

import (
	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/cocoa"
	"github.com/haiodo/gowt/swt"
)

func syncNativeToolbarHeaders(h *toolbarHeaders) {
	if h.content == nil || h.Content.Unwrap().IsDisposed() {
		return
	}
	c := h.Content.Unwrap()
	l := c.GetLayout().Impl().(swt.GridLayoutLike).AsGridLayout()
	left, right := cocoa.ToolbarHeaderInsets(h.shell.View, c.View, gowt.Scaled(8))
	// Native buttons reserve only the part of the row that the application's own padding doesn't.
	x := max(int32(left)-(l.MarginLeft-h.content.left+l.MarginWidth), 0)
	y := max(int32(right)-(l.MarginRight-h.content.right+l.MarginWidth), 0)
	if x != h.content.left || y != h.content.right {
		l.MarginLeft += x - h.content.left
		l.MarginRight += y - h.content.right
		h.content.left, h.content.right = x, y
		h.Content.Relayout()
	}
}

func installNativeToolbarTint(h *toolbarHeaders) {
	if h.content == nil || len(h.content.tint) != 0 {
		return
	}
	row := h.Content.Unwrap()
	card := h.content.layers[len(h.content.layers)-1].c
	for _, layer := range h.content.layers {
		c := layer.c
		listener := painter(func(e *swt.PaintEvent) {
			color, _ := row.GetDataKey(glassTintKey).(gowt.RGBA)
			if color.A == 0 {
				return
			}
			display := row.GetDisplay()
			height := display.MapFromToXY(row, card, 0, row.GetSize().Y).Y
			offset := display.MapFromToXY(c, card, 0, 0).Y
			if height < 2 || offset >= height {
				return
			}
			base := *card.GetBackground().GetRGB()
			top := toolbarTintColor(base, color, int32(color.A))
			middle := toolbarTintColor(base, color, int32(color.A)*85/100)
			bottom := swt.NewColorRgb(&base)
			defer top.Dispose()
			defer middle.Dispose()
			defer bottom.Dispose()
			width := c.GetSize().X
			e.Gc.SetForeground(top)
			e.Gc.SetBackground(middle)
			e.Gc.FillGradientRectangle(0, -offset, width, height/2, true)
			e.Gc.SetForeground(middle)
			e.Gc.SetBackground(bottom)
			e.Gc.FillGradientRectangle(0, height/2-offset, width, height-height/2, true)
		})
		c.AddPaintListener(&listener)
		h.content.tint = append(h.content.tint, headerPaint{c, &listener})
	}
	row.AddListener(swt.Dispose, h.content)
}

func (h *toolHeader) HandleEvent(*swt.Event) { removeNativeToolbarTint(h) }

func removeNativeToolbarTint(h *toolHeader) {
	for _, paint := range h.tint {
		if !paint.c.IsDisposed() {
			paint.c.RemovePaintListener(paint.listener)
			paint.c.Redraw()
		}
	}
	h.tint = nil
}

func restoreNativeToolbarHeader(h *toolbarHeaders) {
	if h.content == nil || h.Content.Unwrap().IsDisposed() {
		return
	}
	removeNativeToolbarTint(h.content)
	h.Content.Unwrap().RemoveListener(swt.Dispose, h.content)
	l := h.Content.Unwrap().GetLayout().Impl().(swt.GridLayoutLike).AsGridLayout()
	l.MarginLeft -= h.content.left
	l.MarginRight -= h.content.right
	h.content.left, h.content.right = 0, 0
	h.Content.Relayout()
}

func toolbarTintColor(base swt.RGB, tint gowt.RGBA, alpha int32) *swt.Color {
	mix := func(bg int32, tint uint8) int32 {
		return (bg*(255-alpha) + int32(tint)*alpha + 127) / 255
	}
	return swt.NewColorRedGreenBlue(mix(base.Red, tint.R), mix(base.Green, tint.G), mix(base.Blue, tint.B))
}
