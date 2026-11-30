//go:build darwin

// Hand-written: Liquid Glass (macOS 26), NSVisualEffectView backdrops, window chrome and the
// compatibility opt-out. Every AppKit class and selector newer than the deployment target
// (13.0) is looked up at run time and skipped when absent.
package cocoa

import (
	"fmt"
	"math"

	"github.com/ebitengine/purego"
)

const (
	BackdropNone        = 0
	BackdropTranslucent = 1
	BackdropGlass       = 2
)

const (
	viewWidthHeightSizable = 2 | 16
	styleMaskFullSize      = 1 << 15
	bezelStyleGlass        = 16
	materialUnderWindowBG  = 21
	// materialUnderPageBackground is denser than UnderWindowBackground: the fallback when a tint
	// is set on a system without NSGlassEffectView.
	materialUnderPageBackground = 22
)

// NSWindowBelow is -1 as an NSInteger word.
var windowBelowArg = ^uintptr(0)

var msgF64 func(self, sel uintptr, v float64)

var (
	setAssociated func(obj, key, value uintptr, policy uint)
	getAssociated func(obj, key uintptr) uintptr
)

// backdropKey is the associated-object key under which a host view retains its backdrop; it
// goes away with the host, and a second install finds and replaces the first.
func backdropKey() uintptr { return sel("gowtBackdrop") }

// tintKey is the associated-object key under which a host view retains its glass tint (an
// NSColor); it survives a backdrop reinstall, which reads it again.
func tintKey() uintptr { return sel("gowtTint") }

func initAssociated() {
	objcInit()
	if setAssociated == nil {
		purego.RegisterLibFunc(&setAssociated, purego.RTLD_DEFAULT, "objc_setAssociatedObject")
		purego.RegisterLibFunc(&getAssociated, purego.RTLD_DEFAULT, "objc_getAssociatedObject")
	}
}

func respondsTo(obj uintptr, selector string) bool {
	return obj != 0 && msg(obj, "respondsToSelector:", sel(selector)) != 0
}

// GlassAvailable reports whether NSGlassEffectView exists (macOS 26 or newer).
func GlassAvailable() bool { return class("NSGlassEffectView") != 0 }

// reduceTransparency reports the Reduce transparency accessibility setting; tests replace it.
var reduceTransparency = func() bool {
	return msg(msg(class("NSWorkspace"), "sharedWorkspace"), "accessibilityDisplayShouldReduceTransparency")&0xff != 0
}

// ReduceTransparency reports the setting that makes a Glass backdrop the NSVisualEffectView material
// instead. The GUI tests read it where they check for glass: there is none under the setting.
func ReduceTransparency() bool { return reduceTransparency() }

// InstallBackdrop puts a material view directly behind view and returns whether it replaced or
// removed an earlier one. kind is BackdropNone, BackdropTranslucent or BackdropGlass; Glass falls
// back to Translucent before macOS 26 and under Reduce transparency.
//
// The material is a sibling of view, not a child: SWT inserts every new child at the bottom of its
// parent (Control.setZOrder_ with NSWindowBelow), which would bury a child backdrop under the
// widgets. With window set, view is the shell's content view: the material goes into the window's
// frame view, follows the window size by autoresizing, and the NSWindow is non-opaque while it
// shows and gets the default background back only when a material was removed. Otherwise the
// caller keeps the frame in step with SyncBackdrop.
func InstallBackdrop(view *NSView, kind int, window bool) (had bool) {
	return installBackdrop(view, kind, window, false)
}

// installBackdrop is InstallBackdrop; child puts a glass backdrop inside view instead (see InstallPanelBackdrop).
func installBackdrop(view *NSView, kind int, window, child bool) (had bool) {
	initAssociated()
	v := uintptr(view.Id)
	if old := getAssociated(v, backdropKey()); old != 0 {
		if line := getAssociated(v, sel("gowtEdgeLine")); line != 0 {
			msg(line, "removeFromSuperview")
			setAssociated(v, sel("gowtEdgeLine"), 0, 1)
		}
		msg(old, "removeFromSuperview")
		setAssociated(v, backdropKey(), 0, 1)
		had = true
		if !window {
			boxChrome(v, true)
		}
	}
	host := msg(v, "superview")
	if w := msg(v, "window"); window && w != 0 && (kind != BackdropNone || had) {
		setWindowOpaque(w, kind == BackdropNone)
	}
	if kind == BackdropNone || host == 0 {
		return had
	}
	// Under Reduce transparency the macOS 26 runner drew NSGlassEffectView in Aqua's white
	// windowBackgroundColor in Dark Aqua. Read once per install: a toggle while running needs a reinstall.
	if kind == BackdropGlass && reduceTransparency() {
		kind = BackdropTranslucent
	}
	inside := child && kind == BackdropGlass && GlassAvailable() && glassGroupContent(host, kind, window) == 0
	tint := getAssociated(v, tintKey())
	var bd uintptr
	if inside {
		bd = msg(msg(panelGlassClass(), "alloc"), "init")
	} else if kind == BackdropGlass && GlassAvailable() {
		bd = msg(msg(class("NSGlassEffectView"), "alloc"), "init")
	} else {
		bd = msg(msg(class("NSVisualEffectView"), "alloc"), "init")
		// The tint cannot reach a glass view on this system; a denser material is the fallback.
		// Under Reduce transparency macOS 26 keeps the previous material, as without a tint.
		material := uintptr(materialUnderWindowBG)
		if tint != 0 && !GlassAvailable() {
			material = materialUnderPageBackground
		}
		msg(bd, "setMaterial:", material)
		msg(bd, "setBlendingMode:", 0)
		msg(bd, "setState:", 1)
	}
	if tint != 0 && respondsTo(bd, "setTintColor:") {
		msg(bd, "setTintColor:", tint)
	}
	if window {
		msg(bd, "setAutoresizingMask:", viewWidthHeightSizable)
		msgRectOnly(bd, sel("setFrame:"), NewNSViewOverload1(int64(host)).Bounds())
	} else if !inside {
		msgRectOnly(bd, sel("setFrame:"), view.Frame())
	}
	if inside {
		placePanelGlass(v, bd)
	} else if group := glassGroupContent(host, kind, window); group != 0 {
		msg(group, "addSubview:", bd)
	} else {
		msg(host, "addSubview:positioned:relativeTo:", bd, windowBelowArg, v)
	}
	setAssociated(v, backdropKey(), bd, 1)
	msg(bd, "release")
	if !window {
		boxChrome(v, false)
	}
	return had
}

// boxChrome hides the own fill and border of an NSBox (a Group) while a backdrop is behind it, so one
// glass shape shows instead of the box drawn over it; the box type stays, so its title is still drawn.
// shown puts the system look back (NSGrooveBorder is the NSBox default).
func boxChrome(v uintptr, shown bool) {
	if c := class("NSBox"); c == 0 || msg(v, "isKindOfClass:", c) == 0 {
		return
	}
	if shown {
		msg(v, "setBorderType:", 3)
		return
	}
	msg(v, "setBorderType:", 0)
}

// SyncBackdrop moves the material added by InstallBackdrop to the frame of view.
func SyncBackdrop(view *NSView) {
	initAssociated()
	if bd := getAssociated(uintptr(view.Id), backdropKey()); bd != 0 {
		if panelGlassInside(uintptr(view.Id), bd) {
			syncPanelGlass(uintptr(view.Id), bd)
		} else {
			msgRectOnly(bd, sel("setFrame:"), view.Frame())
		}
	}
	syncGlassGroup(uintptr(view.Id))
}

// DumpViews describes the view tree of the window of view, from its frame view down, depth levels
// (children listed bottom to top, as AppKit paints them).
func DumpViews(view *NSView, depth int) string {
	root := uintptr(view.Id)
	for s := msg(root, "superview"); s != 0; s = msg(root, "superview") {
		root = s
	}
	var out string
	var walk func(v uintptr, level int)
	walk = func(v uintptr, level int) {
		f := NewNSViewOverload1(int64(v)).Frame()
		mark := ""
		if v == uintptr(view.Id) {
			mark = "  <- content view"
		}
		out += fmt.Sprintf("%*s%s (%.0f,%.0f %.0fx%.0f)%s\n", level*2, "", goString(msg(v, "className")), f.X, f.Y, f.Width, f.Height, mark)
		if level == depth {
			return
		}
		subs := msg(v, "subviews")
		for i, n := uintptr(0), msg(subs, "count"); i < n; i++ {
			walk(msg(subs, "objectAtIndex:", i), level+1)
		}
	}
	walk(root, 0)
	return out
}

func setWindowOpaque(w uintptr, opaque bool) {
	if opaque {
		msg(w, "setOpaque:", 1)
		msg(w, "setBackgroundColor:", msg(class("NSColor"), "windowBackgroundColor"))
		return
	}
	msg(w, "setOpaque:", 0)
	msg(w, "setBackgroundColor:", msg(class("NSColor"), "clearColor"))
}

// SetFullSizeContent lets the content run under the title bar and makes the bar transparent.
func SetFullSizeContent(view *NSView, on bool) {
	w := msg(uintptr(view.Id), "window")
	if w == 0 {
		return
	}
	mask := msg(w, "styleMask")
	if on {
		mask |= styleMaskFullSize
	} else {
		mask &^= styleMaskFullSize
	}
	msg(w, "setStyleMask:", mask)
	b := uintptr(0)
	if on {
		b = 1
	}
	msg(w, "setTitlebarAppearsTransparent:", b)
}

// ContentTopInset is the height of the window strip (title bar, toolbar) that the content view runs
// under: the content view height minus the top edge of contentLayoutRect. Zero without full-size content.
func ContentTopInset(view *NSView) int {
	w := msg(uintptr(view.Id), "window")
	if w == 0 || msg(w, "styleMask")&styleMaskFullSize == 0 {
		return 0
	}
	var r NSRect
	OSObjc_msgSend_stretOverload9(&r, int64(w), int64(sel("contentLayoutRect")))
	cv := NewNSViewOverload1(int64(msg(w, "contentView"))).Frame()
	return max(0, int(math.Ceil(cv.Height-(r.Y+r.Height))))
}

// SetBackdropClipped confines the backdrop to its frame; disabling restores its shadow.
func SetBackdropClipped(view *NSView, on bool) {
	initAssociated()
	bd := getAssociated(uintptr(view.Id), backdropKey())
	if bd == 0 {
		return
	}
	wrapped := className(bd) == "NSView" && msg(msg(bd, "subviews"), "count") == 1
	if !wrapped {
		if on {
			ClipBackdrop(view)
		}
		return
	}
	msg(msg(bd, "layer"), "setMasksToBounds:", boolArg(on))
}

// SetBackdropTint keeps tint (sRGB, 0-1) as the glass tint of view and applies it to the backdrop
// already installed: tintColor on NSGlassEffectView, the denser material on the NSVisualEffectView
// fallback of a system without glass. off removes the tint. A backdrop installed later reads the
// stored tint, so a reinstall keeps it.
func SetBackdropTint(view *NSView, on bool, r, g, b, a float64) {
	initAssociated()
	if msg4F64 == nil {
		purego.RegisterFunc(&msg4F64, objcMsgSend)
	}
	v := uintptr(view.Id)
	tint := uintptr(0)
	if on {
		tint = msg4F64(class("NSColor"), sel("colorWithSRGBRed:green:blue:alpha:"), r, g, b, a)
	}
	setAssociated(v, tintKey(), tint, 1)
	bd := backdropOf(v)
	if bd == 0 {
		return
	}
	if respondsTo(bd, "setTintColor:") {
		msg(bd, "setTintColor:", tint)
	}
	if c := class("NSVisualEffectView"); c != 0 && msg(bd, "isKindOfClass:", c) != 0 && !GlassAvailable() {
		material := uintptr(materialUnderWindowBG)
		if on {
			material = materialUnderPageBackground
		}
		msg(bd, "setMaterial:", material)
	}
}

// backdropOf is the material view behind v, unwrapping the container ClipBackdrop added.
func backdropOf(v uintptr) uintptr {
	bd := getAssociated(v, backdropKey())
	if className(bd) == "NSView" && msg(msg(bd, "subviews"), "count") == 1 {
		bd = msg(msg(bd, "subviews"), "objectAtIndex:", 0)
	}
	return bd
}

// BackdropTint reports the tint SetBackdropTint stored for view and, when the backdrop answers
// tintColor, its components as sRGB; ok is false without a stored tint.
func BackdropTint(view *NSView) (rgba [4]float64, ok bool) {
	initAssociated()
	tint := getAssociated(uintptr(view.Id), tintKey())
	if tint == 0 {
		return rgba, false
	}
	bd := backdropOf(uintptr(view.Id))
	if bd != 0 && respondsTo(bd, "tintColor") {
		if c := msg(bd, "tintColor"); c != 0 {
			return cgColorRGBA(msg(c, "CGColor")), true
		}
	}
	return rgba, true
}

// SetGlassCornerRadius rounds the glass view InstallBackdrop added for view; no-op without one.
func SetGlassCornerRadius(view *NSView, r float64) {
	initAssociated()
	if msgF64 == nil {
		purego.RegisterFunc(&msgF64, objcMsgSend)
	}
	bd := getAssociated(uintptr(view.Id), backdropKey())
	if className(bd) == "NSView" && msg(msg(bd, "subviews"), "count") == 1 {
		bd = msg(msg(bd, "subviews"), "objectAtIndex:", 0)
	}
	if respondsTo(bd, "setCornerRadius:") {
		msgF64(bd, sel("setCornerRadius:"), r)
		if panelGlassInside(uintptr(view.Id), bd) {
			clipPanelGlass(bd, r)
			RefreshGlassBorder(view)
		}
	}
}

// clipPanelGlass clips the glass of a SetGlass panel to its rounded corners. On macOS 26.5 the view
// that hosts the glass fills the whole frame, a light square behind the capsule that shows on a
// white content panel; same as ClipGlassCircle for a button.
func clipPanelGlass(bd uintptr, r float64) {
	msg(bd, "setWantsLayer:", 1)
	if l := msg(bd, "layer"); respondsTo(l, "setCornerRadius:") {
		msgF64(l, sel("setCornerRadius:"), r)
		msg(l, "setMasksToBounds:", 1)
	}
}

// RequireCompatibleLook asks AppKit to keep the pre-26 look (UIDesignRequiresCompatibility).
// Call before NSApplication starts. The key is an Info.plist key; the NSUserDefaults
// registration and the main bundle's info dictionary are the two places a bundle-less binary can set it.
func RequireCompatibleLook() {
	const key = "UIDesignRequiresCompatibility"
	yes := msg(class("NSNumber"), "numberWithBool:", 1)
	dict := msg(class("NSDictionary"), "dictionaryWithObject:forKey:", yes, nsString(key))
	msg(msg(class("NSUserDefaults"), "standardUserDefaults"), "registerDefaults:", dict)
	info := msg(msg(class("NSBundle"), "mainBundle"), "infoDictionary")
	if respondsTo(info, "setObject:forKey:") {
		msg(info, "setObject:forKey:", yes, nsString(key))
	}
}

// CompatibleLookKey reads the key back from the main bundle (for tests and the demo).
func CompatibleLookKey() bool {
	v := msg(msg(class("NSBundle"), "mainBundle"), "objectForInfoDictionaryKey:", nsString("UIDesignRequiresCompatibility"))
	return v != 0 && msg(v, "boolValue")&0xff != 0
}
