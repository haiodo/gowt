//go:build darwin

package cocoa

import (
	"math"

	"github.com/ebitengine/purego"
)

var msg4F64 func(id, sel uintptr, a, b, c, d float64) uintptr

func fieldStyleHost(v uintptr) uintptr {
	if msg(v, "isKindOfClass:", class("NSTextView")) != 0 {
		return msg(v, "enclosingScrollView")
	}
	return v
}

// SetFieldFill gives a single-line field a rounded fill behind its text: the bezel and the field's
// own background go, a layer takes the background colour already set on the field and the radius.
func SetFieldFill(view *NSView, radius float64) {
	v := uintptr(view.Id)
	target := fieldStyleHost(v)
	if target != v {
		msg(target, "setBorderType:", 0)
		ClearTextViewBackground(view)
	} else {
		msg(v, "setBezeled:", 0)
		msg(v, "setBordered:", 0)
		msg(v, "setDrawsBackground:", 0)
		if e := msg(v, "currentEditor"); e != 0 {
			msg(e, "setDrawsBackground:", 0)
		}
	}
	msg(target, "setWantsLayer:", 1)
	l := msg(target, "layer")
	if l == 0 {
		return
	}
	if c := msg(v, "backgroundColor"); c != 0 {
		msg(l, "setBackgroundColor:", msg(c, "CGColor"))
	}
	if msgF64 == nil {
		purego.RegisterFunc(&msgF64, objcMsgSend)
	}
	msgF64(l, sel("setCornerRadius:"), radius)
	msg(l, "setMasksToBounds:", 1)
	msg(v, "setNeedsDisplay:", 1)
}

// SetFieldStroke draws a border of the RGBA colour around the field's fill, width in points.
func SetFieldStroke(view *NSView, red, green, blue, alpha, width float64) {
	v := uintptr(view.Id)
	if host := fieldStyleHost(v); host != v {
		v = host
		msg(v, "setBorderType:", 0)
	}
	msg(v, "setWantsLayer:", 1)
	l := msg(v, "layer")
	if l == 0 {
		return
	}
	if msgF64 == nil {
		purego.RegisterFunc(&msgF64, objcMsgSend)
	}
	if msg4F64 == nil {
		purego.RegisterFunc(&msg4F64, objcMsgSend)
	}
	c := msg4F64(class("NSColor"), sel("colorWithSRGBRed:green:blue:alpha:"), red, green, blue, alpha)
	msg(l, "setBorderColor:", msg(c, "CGColor"))
	msgF64(l, sel("setBorderWidth:"), width)
	msg(v, "setNeedsDisplay:", 1)
}

// SetFieldInset puts inset points between the edge of a single-line field and its text, left and right.
func SetFieldInset(view *NSView, inset float64) {
	affixInit()
	v := uintptr(view.Id)
	st := affixStateOf(v)
	st.Inset = inset
	msg(v, "invalidateIntrinsicContentSize")
	msg(v, "setNeedsDisplay:", 1)
}

// FieldFillRadius is the corner radius of the layer SetFieldFill added, 0 without one.
func FieldFillRadius(view *NSView) float64 {
	v := fieldStyleHost(uintptr(view.Id))
	l := msg(v, "layer")
	if l == 0 || !respondsTo(l, "cornerRadius") {
		return 0
	}
	if msgToF64 == nil {
		purego.RegisterFunc(&msgToF64, objcMsgSend)
	}
	return msgToF64(l, sel("cornerRadius"))
}

// FieldFillRGBA is the fill of SetFieldFill as sRGB; ok is false without a layer background.
func FieldFillRGBA(view *NSView) ([4]float64, bool) {
	v := fieldStyleHost(uintptr(view.Id))
	l := msg(v, "layer")
	if l == 0 {
		return [4]float64{}, false
	}
	c := msg(l, "backgroundColor")
	if c == 0 {
		return [4]float64{}, false
	}
	return cgColorRGBA(c), true
}

// FieldInset is the inset SetFieldInset gave the field, 0 without one.
func FieldInset(view *NSView) float64 {
	if st := affixes[uintptr(view.Id)]; st != nil {
		return st.Inset
	}
	return 0
}

// fieldOrigSet holds each field view class's original setClipsToBounds:; UI thread only.
var fieldOrigSet = map[uintptr]func(self, cmd, on uintptr){}

var canvasSet func(self, cmd, on uintptr)

func roundedKey() uintptr { return sel("gowtRoundedCard") }

func unclipKey() uintptr { return sel("gowtFieldOverflow") }

func PreserveCanvasClip(view uintptr) {
	initAssociated()
	setAssociated(view, sel("gowtPreserveCanvasClip"), msg(class("NSNumber"), "numberWithBool:", 1), 1)
}

// AllowFieldOverflow keeps a field view and the SWT composites around it from clipping the AppKit
// bezel, which macOS 27 draws a little outside the field bounds. Rounded cards stay clipped.
func AllowFieldOverflow(view *NSView) {
	v := uintptr(view.Id)
	cls := msg(v, "class")
	setSel := sel("setClipsToBounds:")
	orig, ok := fieldOrigSet[cls]
	if !ok {
		purego.RegisterFunc(&orig, uintptr(OSClass_getMethodImplementation(int64(cls), int64(setSel))))
		fieldOrigSet[cls] = orig
		addMethod(cls, setSel, purego.NewCallback(func(self, cmd, on uintptr) {}), "v@:B")
	}
	orig(v, setSel, 0)
	swizzleCanvasClips()
	canvasClass := class("SWTCanvasView")
	for cur := msg(v, "superview"); cur != 0; cur = msg(cur, "superview") {
		if msg(cur, "class") != canvasClass || getAssociated(cur, roundedKey()) != 0 || getAssociated(cur, sel("gowtPreserveCanvasClip")) != 0 {
			continue
		}
		setAssociated(cur, unclipKey(), msg(class("NSNumber"), "numberWithBool:", 1), 1)
		msg(cur, "setClipsToBounds:", 0)
	}
}

// swizzleCanvasClips unclips the SWTCanvasView composites marked for a field so the bezel can
// overflow a tight layout row; their drawRect stays clipped to their bounds.
func swizzleCanvasClips() {
	if canvasSet != nil {
		return
	}
	cls := class("SWTCanvasView")
	if cls == 0 {
		return
	}
	initAssociated()
	setSel := sel("setClipsToBounds:")
	purego.RegisterFunc(&canvasSet, uintptr(OSClass_getMethodImplementation(int64(cls), int64(setSel))))
	addMethod(cls, setSel, purego.NewCallback(func(self, cmd, on uintptr) {
		if getAssociated(self, unclipKey()) != 0 {
			canvasSet(self, cmd, 0)
			return
		}
		canvasSet(self, cmd, on)
	}), "v@:B")
	drawSel := sel("drawRect:")
	if method := OSClass_getInstanceMethod(int64(cls), int64(drawSel)); method != 0 {
		var origDraw func(self, cmd uintptr, r NSRect)
		draw := purego.NewCallback(func(self, cmd uintptr, r NSRect) {
			origDraw(self, cmd, clipRect(r, NewNSViewOverload1(int64(self)).Bounds()))
		})
		imp := OSMethod_setImplementation(method, int64(draw))
		purego.RegisterFunc(&origDraw, uintptr(imp))
	}
}

func clipRect(r, b NSRect) NSRect {
	x0, y0 := math.Max(r.X, b.X), math.Max(r.Y, b.Y)
	x1, y1 := math.Min(r.X+r.Width, b.X+b.Width), math.Min(r.Y+r.Height, b.Y+b.Height)
	if x1 <= x0 || y1 <= y0 {
		return NSRect{}
	}
	return NSRect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}
