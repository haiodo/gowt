package look

import (
	"fmt"

	"github.com/haiodo/gowt/internal/gtk"
	"github.com/haiodo/gowt/swt"
)

func setBackdrop(*swt.Shell, Backdrop) {}

func setRoundedCorners(*swt.Shell, bool) {}

// topInset is the fallback bar strip the pane cards run under; 0 without a bar.
func topInset(s *swt.Shell) int { return int(barHeight(s)) }

func setTitleVisible(*swt.Shell, bool) {}

func classic() {}

func setFullSizeContent(*swt.Shell, bool) {}

func panesOverlayLayer(*swt.Shell, bool) {}

func setDarkContent(*swt.Display, bool) {}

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

// sidebarPadding is the side margin of the sidebar children, in points; the rounded selection of a row
// then starts 8 from the pane edge.
func sidebarPadding() int32 { return 8 }

// setSidebarChrome tags the sidebar for the selection and cell rules of the gowt style (style_linux.go).
func setSidebarChrome(_ *swt.Shell, sb *swt.Composite, _ *swt.Control) {
	gtk.AddStyleClass(sb.Handle, "gowt-sidebar")
}

func syncSidebar(*swt.Shell, *swt.Composite, [4]int32, bool) {}

func inspectorInset() int32 { return paneCardInset }

// syncInspector gives the pane a background of its own: an alpha-0 StyledText over a pane that only
// inherits the shell's background drew the theme's white base instead.
func syncInspector(ib *swt.Composite, _ [4]int32, _ bool) {
	if on, explicit := ib.GetDataKey(materialOnKey).(bool); explicit && !on {
		return
	}
	if _, ok := ib.GetDataKey(materialKey).(*material); !ok {
		setMaterial(ib, true)
	}
}

// sidebarDivider leaves a gap for the sash: an SWT sash here paints its own background and would cover
// the content edge.
func sidebarDivider() int32 { return 4 }

// startUnfocused does nothing: SWT keeps its choice, the first control.
func startUnfocused(*swt.Shell) {}

// GTK has no glass: a capsule is a rounded surface drawn by GTK CSS. The entries inside are made
// transparent by a descendant rule, so children added later are covered too.
const glassCSS = `
.gowt-glass {
	background-color: @theme_base_color;
	background-image: none;
	border: 1px solid transparent;
	border-radius: 12px;
}
.gowt-glass.gowt-glass-border { border-color: @borders; }
.gowt-glass.gowt-glass-ring { border-color: @theme_selected_bg_color; box-shadow: inset 0 0 0 1px @theme_selected_bg_color; }
.gowt-glass entry, .gowt-glass entry:focus, .gowt-glass textview, .gowt-glass textview text,
.gowt-glass scrolledwindow, .gowt-glass spinbutton,
.gowt-glass-root entry, .gowt-glass-root entry:focus, .gowt-glass-root textview, .gowt-glass-root textview text,
.gowt-glass-root scrolledwindow, .gowt-glass-root spinbutton {
	background-color: transparent;
	background-image: none;
	border: none;
	border-image: none;
	box-shadow: none;
	outline: none;
}
.gowt-glass entry, .gowt-glass-root entry { padding-left: 10px; padding-right: 10px; }
.gowt-glass textview text, .gowt-glass-root textview text { padding: 0 10px; }
button.gowt-glass-button {
	background-image: none;
	background-color: alpha(currentColor, 0.06);
	border-radius: 9999px;
	box-shadow: none;
}
button.gowt-glass-button:hover { background-color: alpha(currentColor, 0.12); }
button.gowt-glass-button.gowt-glass-border { border: 1px solid @borders; }
`

var glassLoaded bool

func loadGlassCSS() {
	if !glassLoaded {
		glassLoaded = true
		gtk.AddGlobalCSS(glassCSS)
	}
}

const (
	glassFocusKey  = "gowt.glass.focus"
	glassRadiusKey = "gowt.glass.radius"
	glassFrameKey  = "gowt.glass.frame"
)

// cssFrame draws the CSS border, ring and rounded background of a widget: the SWT composite paints
// its own background square and ignores the CSS corners.
type cssFrame struct {
	c     *swt.Composite
	class string
}

func (f *cssFrame) HandleEvent(e *swt.Event) {
	if !gtk.HasStyleClass(f.c.Handle, f.class) {
		return
	}
	s := f.c.GetSize()
	gtk.RenderFrame(f.c.Handle, e.Gc.GetGCData().Cairo, float64(s.X), float64(s.Y))
}

func setGlass(c *swt.Composite, on bool) {
	class := "gowt-glass"
	if c.GetParent() == nil {
		class = "gowt-glass-root"
	}
	if on {
		loadGlassCSS()
		gtk.AddStyleClass(c.Handle, class)
		if class == "gowt-glass" && c.GetDataKey(glassFrameKey) == nil {
			f := &cssFrame{c: c, class: class}
			c.SetDataKeyValue(glassFrameKey, f)
			c.AddListener(swt.Paint, f)
		}
	} else {
		gtk.RemoveStyleClass(c.Handle, class)
	}
	c.Redraw()
}

// paneCardCSS is the card of a pane inset from the window edges: the surface the macOS glass gives,
// drawn in the theme colours instead, with no blur behind it.
var paneCardCSS = fmt.Sprintf(`
.gowt-pane-card {
	background-color: alpha(@theme_fg_color, 0.03);
	border: 1px solid alpha(@theme_fg_color, 0.12);
	border-radius: %dpx;
}
.gowt-pane-card.gowt-pane-header {
	background-color: transparent;
	border-color: transparent;
	border-bottom: 0;
	border-radius: %dpx %dpx 0 0;
}
`, paneCardRadius, paneCardRadius, paneCardRadius)

const paneCardKey = "gowt.pane.card"

const paneHeaderClass = "gowt-pane-header"

var paneCardLoaded bool

func loadPaneCardCSS() {
	if !paneCardLoaded {
		paneCardLoaded = true
		gtk.AddGlobalCSS(paneCardCSS)
	}
}

// setPaneCard gives c the card of a pane the layout insets from the window edges.
func setPaneCard(c *swt.Composite, on bool) {
	if !on {
		gtk.RemoveStyleClass(c.Handle, "gowt-pane-card")
		c.Redraw()
		return
	}
	loadPaneCardCSS()
	gtk.AddStyleClass(c.Handle, "gowt-pane-card")
	if c.GetDataKey(paneCardKey) == nil {
		f := &cssFrame{c: c, class: "gowt-pane-card"}
		c.SetDataKeyValue(paneCardKey, f)
		c.AddListener(swt.Paint, f)
	}
	c.Redraw()
}

const materialKey = "gowt.look.material"

// stylePaneHeader clips the fallback bar row over a pane card to the card's rounded top corners;
// its transparent background and border let the card's own fill and border show through.
func stylePaneHeader(c, _ *swt.Composite) {
	setPaneCard(c, true)
	gtk.AddStyleClass(c.Handle, paneHeaderClass)
	c.Redraw()
}

// SWT lowers new rows in a mapped parent. Before mapping, raising would change the child order
// that GTK uses to stack the windows on the first show.
func raisePaneHeader(c *swt.Composite) {
	if gtk.GTKGtk_widget_get_mapped(c.GetParent().ParentingHandle()) {
		c.MoveAbove(nil)
	}
}

// setMaterial gives c, as its own SWT background, the theme's window background that the sidebar and
// inspector panels show: a CSS class lost to the colour c inherits from a coloured parent.
func setMaterial(c *swt.Composite, on bool) {
	m, _ := c.GetDataKey(materialKey).(*material)
	switch {
	case on && m == nil:
		m = &material{c}
		c.SetDataKeyValue(materialKey, m)
		c.GetDisplay().AddListener(swt.Settings, m)
		c.AddListener(swt.Dispose, m)
	case !on && m != nil:
		m.detach()
		c.SetDataKeyValue(materialKey, nil)
		c.SetBackgroundWithColor(nil)
		c.SetBackgroundMode(swt.INHERIT_NONE)
	}
	if on {
		m.apply()
	}
}

// material follows a theme switch, which changes the window background.
type material struct{ c *swt.Composite }

func (m *material) HandleEvent(e *swt.Event) {
	if e.Type == swt.Dispose {
		m.detach()
		return
	}
	m.apply()
}

func (m *material) apply() {
	m.c.SetBackgroundWithColor(m.c.GetDisplay().GetSystemColor(swt.COLOR_WIDGET_BACKGROUND))
	m.c.SetBackgroundMode(swt.INHERIT_DEFAULT)
}

func (m *material) detach() {
	m.c.GetDisplay().RemoveListener(swt.Settings, m)
	m.c.RemoveListener(swt.Dispose, m)
}

// setGlassRadius: Capsule is a radius far above half the side, which CSS clamps to a half circle
// and keeps on resize.
func setGlassRadius(c *swt.Composite, r float64) {
	loadGlassCSS()
	px := 9999.0
	if r != Capsule {
		px = r
	}
	css := fmt.Sprintf(".gowt-glass { border-radius: %gpx; }", px)
	p, _ := c.GetDataKey(glassRadiusKey).(int64)
	c.SetDataKeyValue(glassRadiusKey, gtk.SetWidgetCSS(c.Handle, css, p))
}

func glassButton(c *swt.Control) {
	loadGlassCSS()
	gtk.AddStyleClass(c.Handle, "gowt-glass-button")
}

func setGlassBorder(c *swt.Control, on bool) {
	loadGlassCSS()
	if on {
		gtk.AddStyleClass(c.Handle, "gowt-glass-border")
	} else {
		gtk.RemoveStyleClass(c.Handle, "gowt-glass-border")
	}
}

// setGlassFocusRing follows the focus control through a display filter: a later child is covered.
func setGlassFocusRing(c *swt.Control, on bool) {
	f, _ := c.GetDataKey(glassFocusKey).(*focusRing)
	switch {
	case on && f == nil:
		loadGlassCSS()
		f = &focusRing{c: c}
		c.SetDataKeyValue(glassFocusKey, f)
		d := c.GetDisplay()
		d.AddFilter(swt.FocusIn, f)
		d.AddFilter(swt.FocusOut, f)
		c.AddListener(swt.Dispose, f)
	case !on && f != nil:
		f.detach()
		c.SetDataKeyValue(glassFocusKey, nil)
		gtk.RemoveStyleClass(c.Handle, "gowt-glass-ring")
	}
	if on {
		f.set(f.holdsFocus(c.GetDisplay().GetFocusControl()))
	}
}

type focusRing struct{ c *swt.Control }

func (f *focusRing) HandleEvent(e *swt.Event) {
	switch e.Type {
	case swt.Dispose:
		f.detach()
	case swt.FocusIn:
		f.set(f.holdsFocus(f.c.GetDisplay().GetFocusControl()))
	case swt.FocusOut:
		f.set(false)
	}
}

func (f *focusRing) detach() {
	d := f.c.GetDisplay()
	d.RemoveFilter(swt.FocusIn, f)
	d.RemoveFilter(swt.FocusOut, f)
	f.c.RemoveListener(swt.Dispose, f)
}

func (f *focusRing) set(focused bool) {
	if f.c.IsDisposed() {
		return
	}
	if focused {
		gtk.AddStyleClass(f.c.Handle, "gowt-glass-ring")
	} else {
		gtk.RemoveStyleClass(f.c.Handle, "gowt-glass-ring")
	}
}

// holdsFocus is true for the focus control that is c or lies inside it.
func (f *focusRing) holdsFocus(focus *swt.Control) bool {
	for focus != nil {
		if focus == f.c {
			return true
		}
		parent := focus.GetParent()
		if parent == nil {
			return false
		}
		focus = &parent.Control
	}
	return false
}

func sidebarFullHeightAvailable() bool { return false }

func inspectorFullHeightAvailable() bool { return false }

func bottomPanelFloatingAvailable() bool { return false }

func contentFullHeightAvailable() bool { return false }

func fullHeightSidebar(*swt.Shell, *swt.Composite, bool) {}

func fullHeightInspector(*swt.Shell, *swt.Composite, bool) {}

func syncSidebarScrollUnderToolbar(*swt.Composite, bool) {}
