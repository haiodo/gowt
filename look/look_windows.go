package look

import (
	"syscall"
	"unsafe"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/fluent"
	"github.com/haiodo/gowt/internal/win32"
	"github.com/haiodo/gowt/swt"
)

const (
	dwmaWindowCornerPreference         = 33
	dwmaSystemBackdropType             = 38
	dwmbbNone, dwmbbMica, dwmbbAcrylic = 1, 2, 3
	dwmcpDoNotRound, dwmcpRound        = 1, 2

	buildWin11      = 22000
	buildWin11_22H2 = 22621
)

var (
	dwmapi                    = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procDwmExtendFrame        = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procRtlGetVersion         = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
)

func windowsBuild() uint32 { return uint32(win32.OsVersionWIN32_BUILD) }

func dwmSet(h int64, attr, value int32) {
	procDwmSetWindowAttribute.Call(uintptr(h), uintptr(attr), uintptr(unsafe.Pointer(&value)), 4)
}

// backdropOnKey marks a shell whose background was set for the material.
const backdropOnKey = "gowt.look.backdropOn"

// setBackdrop needs Windows 11 22H2 (build 22621); older builds keep the opaque window.
// Translucent extends Acrylic through the client area. Glass keeps the client opaque and puts Mica only
// on the system frame and title bar: an extended client would make pure-black text transparent.
func setBackdrop(s *swt.Shell, b Backdrop) {
	if windowsBuild() < buildWin11_22H2 {
		return
	}
	h := s.Handle
	kind, margin := int32(dwmbbNone), int32(0)
	switch b {
	case BackdropTranslucent:
		kind, margin = dwmbbAcrylic, -1
	case BackdropGlass:
		kind = dwmbbMica
	}
	dwmSet(h, dwmaSystemBackdropType, kind)
	m := [4]int32{margin, margin, margin, margin}
	procDwmExtendFrame.Call(uintptr(h), uintptr(unsafe.Pointer(&m)))
	if margin == 0 {
		if on, _ := s.GetDataKey(backdropOnKey).(bool); on {
			s.SetDataKeyValue(backdropOnKey, false)
			fluent.Background(&s.Composite)
		}
		return
	}
	s.SetDataKeyValue(backdropOnKey, true)
	s.SetBackgroundWithColor(swt.NewColorRedGreenBlue(0, 0, 0))
	s.SetBackgroundMode(swt.INHERIT_DEFAULT)
}

// topInset is the fallback bar strip the pane cards run under; 0 without a bar.
func topInset(s *swt.Shell) int { return int(barHeight(s)) }

func setTitleVisible(*swt.Shell, bool) {}

func setRoundedCorners(s *swt.Shell, on bool) {
	if windowsBuild() < buildWin11 {
		return
	}
	pref := int32(dwmcpDoNotRound)
	if on {
		pref = dwmcpRound
	}
	dwmSet(s.Handle, dwmaWindowCornerPreference, pref)
}

func setDarkContent(d *swt.Display, on bool) {
	d.SetData("org.eclipse.swt.internal.win32.useDarkModeExplorerTheme", on)
}

func classic() {}

func setFullSizeContent(*swt.Shell, bool) {}

func panesOverlayLayer(*swt.Shell, bool) {}

func setGlass(c *swt.Composite, on bool) { fluent.Glass(c, on) }

func setGlassRadius(c *swt.Composite, r float64) { fluent.GlassRadius(c, r) }

// setMaterial gives c the window background the sidebar and inspector panels inherit from the shell
// (fluentShell), also where the app coloured the content around c.
func setMaterial(c *swt.Composite, on bool) {
	if on {
		fluent.Background(c)
		return
	}
	c.SetBackgroundWithColor(nil)
	c.SetBackgroundMode(swt.INHERIT_NONE)
}

func glassButton(c *swt.Control) {
	if b := fluent.ButtonOf(c); b != nil {
		fluent.Button(b, false, false, false)
	}
}

func setGlassBorder(c *swt.Control, on bool) { fluent.GlassBorder(c, on) }

func setGlassFocusRing(c *swt.Control, on bool) { fluent.GlassFocusRing(c, on) }

func setToolbar(*swt.Shell, []ToolbarItem) bool { return false }

func toolbarItemWidth(*swt.Shell, string) int { return 0 }

func setToolbarTrailingInset(*swt.Shell, int) {}

func setGlassGroup(*swt.Composite, float64) {}

// sidebarInset and inspectorInset inset the panes from the window edges by the 7 points of the macOS 26
// sidebar, so both read as cards on the window background.
func sidebarInset() int32 { return paneCardInset }

// cardTop is the card inset: the panes start below it as well, or their headers would run over the top
// edge of their own card.
func cardTop() int32 { return paneCardInset }

// paneHeaderRows is true: the fallback bar rows sit in the pane card headers.
func paneHeaderRows() bool { return true }

// panesOverlayAvailable is false: nothing here floats over a content that runs the whole client area.
func panesOverlayAvailable() bool { return false }

// setPaneCard gives c the card of a pane inset from the window edges: the fluent surface look.SetGlass
// draws, without a blur behind it, and with the hairline the card of the other ports has.
func setPaneCard(c *swt.Composite, on bool) {
	fluent.Glass(c, on)
	if on {
		fluent.GlassRadius(c, paneCardRadius)
		fluent.GlassBorder(&c.Control, true)
	}
}

func stylePaneHeader(c, sidebar *swt.Composite) {
	if sidebar != nil {
		fluent.PaneHeader(c, sidebar)
	}
}

// sidebarPadding is the side margin of the sidebar children, in points: the pill of a row starts 8 from
// the pane edge, as the item margin of a WinUI NavigationView does.
func sidebarPadding() int32 { return 8 }

// setSidebarChrome gives the Tables, Trees and Lists of the sidebar the pill and the insets of a sidebar
// row. A list added to the sidebar after SetSidebar keeps the look of a content list.
func setSidebarChrome(_ *swt.Shell, sb *swt.Composite, _ *swt.Control) {
	fluent.SidebarSurface(sb)
	if layout := sb.GetLayout(); layout != nil {
		if g, ok := layout.Impl().(interface{ Grid() *swt.GridLayout }); ok {
			// The List or Tree ends above the card's rounded bottom edge.
			g.Grid().MarginBottom += sidebarPadding()
		}
	}
	row := 0
	if !gowt.ChosenDensity().Legacy() {
		row = gowt.Spacing.SidebarRow
	}
	eachList(sb, func(c any) {
		switch v := c.(type) {
		case *swt.Table:
			fluent.SidebarTable(v, row)
		case *swt.Tree:
			fluent.SidebarTree(v, row)
		case *swt.List:
			fluent.SidebarList(v)
		}
	})
}

// raisePaneHeader puts a fallback bar row above the pane cards, which would cover it: on Windows a
// child created after them starts below its siblings.
func raisePaneHeader(c *swt.Composite) { c.MoveAbove(nil) }

func syncSidebar(*swt.Shell, *swt.Composite, [4]int32, bool) {}

func inspectorInset() int32 { return paneCardInset }

func syncInspector(*swt.Composite, [4]int32, bool) {}

// sidebarDivider leaves a gap for the sash: an SWT sash here paints its own background and would cover
// the content edge.
func sidebarDivider() int32 { return 4 }

// startUnfocused does nothing: SWT keeps its choice, the first control.
func startUnfocused(*swt.Shell) {}

func sidebarFullHeightAvailable() bool { return false }

func inspectorFullHeightAvailable() bool { return false }

func bottomPanelFloatingAvailable() bool { return false }

func contentFullHeightAvailable() bool { return false }

func fullHeightSidebar(*swt.Shell, *swt.Composite, bool) {}

func fullHeightInspector(*swt.Shell, *swt.Composite, bool) {}

func syncSidebarScrollUnderToolbar(*swt.Composite, bool) {}
