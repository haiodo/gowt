package look

import (
	"fmt"
	"slices"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/svg"
	"github.com/haiodo/gowt/swt"
)

// titleHookKey is the shell data key of the func(string) that gowt.Window.SetTitle calls;
// gowt has the same key.
const titleHookKey = "gowt.look.title"

// barSymbols are the SF Symbols the bar draws itself, as strokes in a 24-point box (fill="currentColor"
// where the symbol is solid); an item with another symbol shows its title as text.
var barSymbols = map[string]string{
	"chevron.backward":    `<path d="M15 6l-6 6 6 6"/>`,
	"chevron.forward":     `<path d="M9 6l6 6-6 6"/>`,
	"plus":                `<path d="M12 5v14M5 12h14"/>`,
	"square.and.arrow.up": `<path d="M12 3v12M8 7l4-4 4 4M6 11v8a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2v-8"/>`,

	"square.and.arrow.down":              `<path d="M12 3v12M8 11l4 4 4-4M5 15v4a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-4"/>`,
	"terminal":                           `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 10l3 2-3 2M12 15h5"/>`,
	"shippingbox":                        `<path d="M12 3l8 4v10l-8 4-8-4V7zM4 7l8 4 8-4M12 11v10"/>`,
	"folder":                             `<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
	"eye":                                `<path d="M2 12s4-6 10-6 10 6 10 6-4 6-10 6S2 12 2 12Z"/><circle cx="12" cy="12" r="2.5"/>`,
	"command":                            `<path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3"/>`,
	"doc":                                `<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5"/>`,
	"house":                              `<path d="M4 11l8-7 8 7M6 10v10h12V10M10 20v-6h4v6"/>`,
	"sidebar.left":                       `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>`,
	"sidebar.right":                      `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M15 4v16"/>`,
	"gearshape":                          `<circle cx="12" cy="12" r="3"/><circle cx="12" cy="12" r="6.5"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M18.7 5.3l-2.1 2.1M7.4 16.6l-2.1 2.1"/>`,
	"magnifyingglass":                    `<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5L21 21"/>`,
	"minus.magnifyingglass":              `<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5L21 21M7 10.5h7"/>`,
	"plus.magnifyingglass":               `<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5L21 21M7 10.5h7M10.5 7v7"/>`,
	"arrow.up.left.and.arrow.down.right": `<path d="M4 10V4h6M4 4l6 6M20 14v6h-6M20 20l-6-6"/>`,
	"text.bubble":                        `<path d="M20 15a3 3 0 0 1-3 3H9l-5 3v-6a3 3 0 0 1-1-2V6a3 3 0 0 1 3-3h11a3 3 0 0 1 3 3z"/><path d="M7 8h10M7 12h7"/>`,
	"rectangle.bottomthird.inset.filled": `<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 14h18v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" fill="currentColor"/>`,
	"ellipsis":                           `<path d="M5 12h.01M12 12h.01M19 12h.01"/>`,
	"trash":                              `<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>`,
	"arrow.clockwise":                    `<path d="M20 12a8 8 0 1 1-2.34-5.66M17.7 2.5v4.5h-4.5"/>`,
	"arrow.up":                           `<path d="M12 20V5M6 11l6-6 6 6"/>`,
	"arrow.down":                         `<path d="M12 4v15M6 13l6 6 6-6"/>`,
	"checkmark":                          `<path d="M5 12.5l4.5 4.5L19 7"/>`,
	"xmark":                              `<path d="M6 6l12 12M18 6L6 18"/>`,
	"minus":                              `<path d="M5 12h14"/>`,
	"play.fill":                          `<path d="M7 4.5v15l12-7.5z" fill="currentColor"/>`,
	"stop.fill":                          `<rect x="6" y="6" width="12" height="12" rx="2" fill="currentColor"/>`,
	"pause.fill":                         `<rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor"/><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor"/>`,
	"info.circle":                        `<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>`,
	"ellipsis.circle":                    `<circle cx="12" cy="12" r="9"/><path d="M8 12h.01M12 12h.01M16 12h.01"/>`,
	"line.3.horizontal.decrease":         `<path d="M4 7h16M7 12h10M10 17h4"/>`,
	"list.bullet":                        `<path d="M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01"/>`,
	"square.grid.2x2":                    `<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>`,
}

const barSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">%s</svg>`

// toolbarBar is the toolbar of a window that has no native one: a strip of gowt widgets at the top of
// the SetSidebar or SetInspector content column, in the content's colour.
type toolbarBar struct {
	w                                *gowt.Window
	items                            []ToolbarItem
	content                          *swt.Control // the SetSidebar or SetInspector content; nil leaves the bar unbuilt
	sidebar                          Container    // the SetSidebar sidebar, which gets the Sidebar items in a row of its own
	headers                          *toolbarHeaders
	sidebarVisible, inspectorVisible bool
	panel                            *gowt.Panel
	side                             *gowt.Panel // the row of Sidebar items at the top of the sidebar
	// lead holds copies of the Sidebar items at the start of the bar, shown while the sidebar is hidden
	lead  []gowt.Widget
	title *gowt.LabelView
	icons []func(on, off string) []*swt.Image // set the images of one tool item in the given colours
	// sideIcons are the icons of the side row, coloured for the sidebar background
	sideIcons []func(on, off string) []*swt.Image
	// strip is the row of Inspector items: over the inspector, or at the end of the bar while it is hidden
	strip      *gowt.Panel
	stripIcons []func(on, off string) []*swt.Image
	overflows  []*barOverflow
	images     []*swt.Image
	menuImages []*swt.Image
	bg         swt.RGB // content colour the bar was styled for
	sideBG     swt.RGB // sidebar colour the side row was styled for
	stripBG    swt.RGB // colour the strip was styled for: the inspector's, or the content's while it is hidden
	line       *swt.Color
	stripLine  *swt.Color
	search     *gowt.TextView // the search field of an OnSearch item
	searches   map[*ToolbarItem]barSearch
	tint       barTint
	tintImage  *swt.Image
	// trailingInset is the extra right padding of the content bar and the inspector strip, in points.
	trailingInset int
}

type barSearch struct {
	field     *gowt.TextView
	text      string
	selection *swt.Point
}

func titleText(s *swt.Shell) string {
	visible, ok := s.GetDataKey("look.titleVisible").(bool)
	return titleTextOf(s.GetText(), !ok || visible)
}

func titleTextOf(text string, visible bool) string {
	if !visible {
		return ""
	}
	return text
}

var bars = map[*swt.Shell]*toolbarBar{}

func barOf(w *gowt.Window) *toolbarBar {
	s := w.Unwrap()
	if b := bars[s]; b != nil {
		return b
	}
	b := &toolbarBar{w: w}
	bars[s] = b
	s.AddListener(swt.Dispose, b)
	s.GetDisplay().AddListener(swt.Settings, b)
	s.SetDataKeyValue(titleHookKey, func(string) {
		if b.contentBarNeeded() != (b.panel != nil) {
			b.build()
			return
		}
		if b.title != nil {
			b.title.SetText(titleText(s))
			b.panel.Unwrap().Layout()
		}
	})
	return b
}

func (b *toolbarBar) HandleEvent(e *swt.Event) {
	s := b.w.Unwrap()
	if e.Type == swt.Dispose {
		s.GetDisplay().RemoveListener(swt.Settings, b)
		disposeImages(b.images)
		disposeImages(b.menuImages)
		if b.tintImage != nil {
			b.tintImage.Dispose()
		}
		if b.headers != nil && b.headers.content != nil {
			b.headers.content.clearTint()
		}
		delete(bars, s)
		return
	}
	// The app recolours its content on this same event; take the new colour after it has.
	s.GetDisplay().AsyncExec(jrt.NewRunnable(func() {
		if !s.IsDisposed() {
			b.restyle(true)
			if l := layoutOf(b.w); l != nil && l.under[2] > 0 {
				s.Redraw() // paintUnder takes the content's new colour
			}
		}
	}))
}

// build makes the bar again from the items, or removes it when there are none or no content column.
func (b *toolbarBar) build() {
	for item, search := range b.searches {
		if search.field == nil {
			continue
		}
		if search.field.Unwrap().IsDisposed() {
			delete(b.searches, item)
			continue
		}
		b.searches[item] = barSearch{text: search.field.Text(), selection: search.field.Unwrap().GetSelection()}
	}
	b.search = nil
	for _, o := range b.overflows {
		if !o.panel.Unwrap().IsDisposed() {
			o.panel.Unwrap().RemoveControlListener(o.resized)
		}
	}
	b.overflows = nil
	disposeImages(b.menuImages)
	b.menuImages = nil
	if b.panel != nil {
		if b.tintImage != nil {
			if !b.panel.Unwrap().IsDisposed() {
				b.panel.Unwrap().SetBackgroundImage(nil)
			}
			b.tintImage.Dispose()
			b.tintImage = nil
		}
		b.disposeRow(b.panel)
		b.panel, b.title, b.icons, b.lead = nil, nil, nil, nil
		b.tint = barTint{}
	}
	if b.side != nil {
		b.side.Unwrap().Dispose()
		b.side, b.sideIcons = nil, nil
	}
	if b.strip != nil {
		b.disposeRow(b.strip)
		b.strip, b.stripIcons = nil, nil
	}
	disposeImages(b.images)
	b.images = nil
	b.headers = headersOf(b.w.Unwrap())
	if b.content != nil && len(b.items) > 0 {
		b.fill()
	} else if b.headers != nil && b.headers.content != nil {
		b.headers.content.clearTint()
	}
	for item, search := range b.searches {
		if search.field == nil {
			delete(b.searches, item)
		}
	}
	if b.sidebar != nil {
		b.sidebar.AsComposite().Layout()
	}
	b.w.Unwrap().Layout()
	for _, o := range b.overflows {
		if b.toolHeader(o.panel) != nil {
			o.fit()
			o.panel.Relayout()
		}
	}
}

func (b *toolbarBar) detachHeader(p *gowt.Panel) {
	if b.panel == p {
		b.panel, b.icons = nil, nil
	}
	if b.strip == p {
		b.strip, b.stripIcons = nil, nil
	}
	if b.search != nil && !b.search.Unwrap().IsDisposed() && b.search.Unwrap().GetParent() == p.Unwrap() {
		b.search = nil
	}
	b.overflows = slices.DeleteFunc(b.overflows, func(o *barOverflow) bool { return o.panel == p })
}

func (b *toolbarBar) disposeRow(p *gowt.Panel) {
	if h := b.toolHeader(p); h != nil {
		h.clear()
		syncRowColumns(p)
	} else {
		p.Unwrap().Dispose()
	}
}

// sideAdder is the sidebar as a gowt container the side row can be added to; nil if it is not one.
func (b *toolbarBar) sideAdder() interface{ Add(...gowt.Option) } {
	a, _ := b.sidebar.(interface{ Add(...gowt.Option) })
	return a
}

// inspectorPane is the SetInspector pane of the window, nil without one.
func (b *toolbarBar) inspectorPane() *pane { return inspectorOf(b.w) }

// barZones splits the items into the rows and zones of the bar: the sidebar row (over at the
// leading edge, SidebarTrailing and SidebarEnd items at its end), the bar itself (lead navigational
// items, then the centered ones, then the trailing ones), and the inspector strip. Without a sidebar or an inspector the
// respective items keep their places as ordinary trailing items.
func barZones(items []ToolbarItem, hasSidebar, hasInspector bool) (over, sideEnd, lead, centered, trail, insp []*ToolbarItem, spaced bool) {
	for i := range items {
		it := &items[i]
		switch {
		case it.SidebarTrailing && !it.Space && hasSidebar:
			sideEnd = append(sideEnd, it)
		case it.Sidebar && !it.Space && hasSidebar:
			over = append(over, it)
		case it.SidebarEnd && !it.Space && hasSidebar:
			sideEnd = append(sideEnd, it)
		case it.Inspector && hasInspector:
			insp = append(insp, it)
		case it.Nav:
			lead = append(lead, it)
		case it.Center && !it.Space:
			centered = append(centered, it)
		default:
			trail = append(trail, it)
			spaced = spaced || it.Space
		}
	}
	return over, sideEnd, lead, centered, trail, insp, spaced
}

// contentBarShown reports whether the content row has something to draw: the title, a content item,
// or the copy of a sidebar item shown while the sidebar is hidden.
func contentBarShown(title string, over, sideEnd, lead, centered, trail []*ToolbarItem, sidebarShown bool) bool {
	if title != "" || len(lead) > 0 || len(centered) > 0 || len(trail) > 0 {
		return true
	}
	return !sidebarShown && (len(over) > 0 || len(sideEnd) > 0)
}

// contentBarNeeded reports whether the fallback content bar of b has visible content now.
func (b *toolbarBar) contentBarNeeded() bool {
	if b.content == nil || len(b.items) == 0 {
		return false
	}
	if h := headersOf(b.w.Unwrap()); h != nil && h.content != nil {
		return true
	}
	side := b.sideAdder()
	over, sideEnd, lead, centered, trail, _, _ := barZones(b.items, side != nil, b.inspectorPane() != nil)
	shown := b.sidebar != nil && b.sidebar.AsComposite().GetVisible()
	return contentBarShown(titleText(b.w.Unwrap()), over, sideEnd, lead, centered, trail, shown)
}

// fill lays the items out as macOS does: Nav items, the window title, then the rest, and the Inspector
// items in a strip of their own. The title takes the free width unless a Space item does.
// SidebarTrailing and SidebarEnd items end the row at the top of the sidebar; Center items sit
// centered in the bar, which spans the content column. An empty content bar (no title, no content
// items and the sidebar shown) is not built.
func (b *toolbarBar) fill() {
	b.trailingInset = toolbarTrailingInset(b.w.Unwrap())
	side := b.sideAdder()
	over, sideEnd, lead, centered, trail, insp, spaced := barZones(b.items, side != nil, b.inspectorPane() != nil)
	shown := b.sidebar != nil && b.sidebar.AsComposite().GetVisible()
	title := titleText(b.w.Unwrap())
	h := b.headers
	b.sidebarVisible, b.inspectorVisible = shown, b.inspectorPane().visible()
	var cells []barCell
	if h != nil && h.inspector != nil && !b.inspectorPane().visible() {
		trail = append(trail, insp...)
		insp = nil
	}
	if h != nil && h.content != nil {
		b.fillContentHeader(h.content, shown, over, sideEnd, lead, centered, trail)
	} else if contentBarShown(title, over, sideEnd, lead, centered, trail, shown) {
		var p *gowt.Panel
		b.w.Add(gowt.Grid(len(over)+len(sideEnd)+len(lead)+len(centered)+len(trail)+4, gowt.Padding(gowt.Scaled(8)), gowt.Gap(gowt.Scaled(6)), gowt.Ref(&p)))
		raisePaneHeader(p.Unwrap())
		applyTrailingPadding(p, b.trailingInset)
		p.Unwrap().SetBackgroundMode(swt.INHERIT_DEFAULT)
		p.Unwrap().AddPaintListener(painter(func(e *swt.PaintEvent) {
			if hasPaneCards(b.w.Unwrap()) {
				return
			}
			r := p.Unwrap().GetClientArea()
			e.Gc.SetForeground(b.line)
			e.Gc.DrawLine(0, r.Height-1, r.Width, r.Height-1)
		}))
		b.panel = p
		for _, item := range over {
			it := *item
			it.ID = "" // the copy is hidden while the sidebar shows; the ID belongs to the item in the sidebar row
			c := b.item(p, &it, &b.icons)
			if c != nil {
				c.SetVisible(!shown)
				b.lead = append(b.lead, c)
			}
			cells = append(cells, barCell{item: it, widget: c, overflow: true, flex: it.Space})
		}
		for _, item := range sideEnd {
			it := *item
			// The copy stands at the leading edge while the sidebar is hidden, as on macOS.
			it.ID = ""
			c := b.item(p, &it, &b.icons)
			if c != nil {
				c.SetVisible(!shown)
				b.lead = append(b.lead, c)
			}
			cells = append(cells, barCell{item: it, widget: c, overflow: true, flex: it.Space})
		}
		for _, it := range lead {
			c := b.item(p, it, &b.icons)
			cells = append(cells, barCell{item: *it, widget: c, flex: it.Space})
		}
		growTitle := !spaced && len(centered) == 0
		p.Add(gowt.Label(title, gowt.Cell(gowt.GridCell{GrowX: growTitle, Align: gowt.AlignFill, VAlign: gowt.AlignCenter}), gowt.Ref(&b.title)))
		if gowt.ChosenDensity().Legacy() {
			size := 0
			if fd := b.title.Unwrap().GetFont().GetFontData(); len(fd) > 0 {
				size = int(fd[0].GetHeight()) + 2
			}
			b.title.SetFont(gowt.Font{Size: size, Weight: gowt.Semibold})
		} else {
			b.title.SetFont(gowt.Type.Subtitle)
		}
		cells = append(cells, barCell{widget: b.title, flex: growTitle})
		if len(centered) > 0 {
			// The bar spans the content column, so a flexible space on either side centers the items in
			// the column, as the macOS center spacer does.
			p.Add(gowt.Spacer())
			cells = append(cells, barCell{flex: true})
			for _, it := range centered {
				c := b.item(p, it, &b.icons)
				cells = append(cells, barCell{item: *it, widget: c, overflow: true, flex: it.Space})
			}
			p.Add(gowt.Spacer())
			cells = append(cells, barCell{flex: true})
		}
		for _, it := range trail {
			c := b.item(p, it, &b.icons)
			cells = append(cells, barCell{item: *it, widget: c, overflow: true, flex: it.Space})
		}
		b.newOverflow(p, cells, &b.icons)
		syncRowColumns(p)
	}
	if (len(over) > 0 || len(sideEnd) > 0) && (shown || h == nil || h.content == nil) {
		// The row is a window child that barTop places over the sidebar card: inside the sidebar
		// it would be the first child and push the outline down off the card header.
		n := len(over) + len(sideEnd) + 1
		b.w.Add(gowt.Grid(n, gowt.Padding(gowt.Scaled(8)), gowt.Gap(gowt.Scaled(6)), gowt.Ref(&b.side)))
		raisePaneHeader(b.side.Unwrap())
		stylePaneHeader(b.side.Unwrap(), b.sidebar.AsComposite())
		b.side.Unwrap().SetBackgroundMode(swt.INHERIT_DEFAULT)
		cells = nil
		for _, it := range over {
			c := b.item(b.side, it, &b.sideIcons)
			cells = append(cells, barCell{item: *it, widget: c, overflow: true, flex: it.Space})
		}
		if len(sideEnd) > 0 {
			b.side.Add(gowt.Spacer())
			cells = append(cells, barCell{flex: true})
			for _, it := range sideEnd {
				c := b.item(b.side, it, &b.sideIcons)
				cells = append(cells, barCell{item: *it, widget: c, overflow: true, flex: it.Space})
			}
		}
		b.newOverflow(b.side, cells, &b.sideIcons)
		syncRowColumns(b.side)
	}
	if len(insp) > 0 {
		var before []*swt.Control
		if h != nil && h.inspector != nil {
			b.strip = h.Inspector
			before = b.strip.Unwrap().GetChildren()
		} else {
			// The strip is a window child that barTop places, as the bar is: inside the inspector it would
			// take the inspector's padding and miss the bar's height.
			b.w.Add(gowt.Grid(len(insp)+1, gowt.Padding(gowt.Scaled(8)), gowt.Gap(gowt.Scaled(6)), gowt.Ref(&b.strip)))
			st := b.strip.Unwrap()
			raisePaneHeader(st)
			applyTrailingPadding(b.strip, b.trailingInset)
			stylePaneHeader(st, nil)
			st.SetBackgroundMode(swt.INHERIT_DEFAULT)
			st.AddPaintListener(painter(func(e *swt.PaintEvent) {
				if hasPaneCards(b.w.Unwrap()) {
					return
				}
				r := st.GetClientArea()
				e.Gc.SetForeground(b.stripLine)
				e.Gc.DrawLine(0, r.Height-1, r.Width, r.Height-1)
			}))
		}
		cells := append(headerCells(before), b.addItems(b.strip, insp, &b.stripIcons)...)
		if h != nil && h.inspector != nil {
			h.inspector.record(before)
		}
		b.newOverflow(b.strip, cells, &b.stripIcons)
		syncRowColumns(b.strip)
	}
	b.restyle(true)
}

func (b *toolbarBar) addItems(p *gowt.Panel, items []*ToolbarItem, icons *[]func(on, off string) []*swt.Image) []barCell {
	cells := make([]barCell, 0, len(items))
	for _, it := range items {
		cells = append(cells, barCell{item: *it, widget: b.item(p, it, icons), overflow: true, flex: it.Space})
	}
	return cells
}

func headerCells(children []*swt.Control) []barCell {
	cells := make([]barCell, 0, len(children))
	for _, child := range children {
		cells = append(cells, barCell{appControl: child})
	}
	return cells
}

func (b *toolbarBar) fillContentHeader(h *toolHeader, sidebarShown bool, over, sideEnd, lead, centered, trail []*ToolbarItem) {
	p := h.panel
	b.panel = p
	p.Unwrap().SetBackgroundMode(swt.INHERIT_DEFAULT)
	before := p.Unwrap().GetChildren()
	if !sidebarShown {
		lead = slices.Concat(over, sideEnd, lead)
	}
	cells := b.addItems(p, lead, &b.icons)
	if len(before) > 0 {
		for _, cell := range cells {
			if cell.widget != nil {
				barControl(cell.widget).MoveAbove(before[0])
			}
		}
	}
	cells = append(cells, headerCells(before)...)
	if len(centered) > 0 {
		p.Add(gowt.Spacer())
		cells = append(cells, barCell{flex: true})
		cells = append(cells, b.addItems(p, centered, &b.icons)...)
		trail = append([]*ToolbarItem{{Space: true}}, trail...)
	}
	cells = append(cells, b.addItems(p, trail, &b.icons)...)
	h.record(before)
	b.newOverflow(p, cells, &b.icons)
	syncRowColumns(p)
}

// item adds it to p and returns its widget, nil for a Space.
func (b *toolbarBar) item(p *gowt.Panel, item *ToolbarItem, icons *[]func(on, off string) []*swt.Image) gowt.Widget {
	it := *item
	switch {
	case it.Space:
		p.Add(gowt.Spacer())
		return nil
	case it.OnSearch != nil:
		var t *gowt.TextView
		// Small leaves the height hint DEFAULT so the native compact field height applies (24 dips on Windows).
		opts := []gowt.Option{gowt.Search(), gowt.Size(6*gowt.Spacing.ControlHeight, gowt.Spacing.ControlHeight), gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.Ref(&t)}
		if it.Small {
			opts = []gowt.Option{gowt.Search(), gowt.Size(6*gowt.Spacing.ControlHeight, int(swt.DEFAULT)), gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.Ref(&t)}
			opts = append(opts, gowt.Small(), gowt.Typeface(barSmallFont()))
		}
		if it.ID != "" {
			opts = append(opts, gowt.ID(it.ID))
		}
		p.Add(gowt.Text(opts...))
		t.SetHint(it.Title)
		if state := b.searches[item]; state.selection != nil {
			t.SetText(state.text)
			t.Unwrap().SetSelectionSelection(state.selection)
		}
		if b.searches == nil {
			b.searches = make(map[*ToolbarItem]barSearch)
		}
		b.searches[item] = barSearch{field: t}
		t.OnChange(it.OnSearch)
		t.Unwrap().AddSelectionListener(swt.SelectionListenerWidgetDefaultSelectedAdapter(func(*swt.SelectionEvent) { it.OnSearch(t.Text()) }))
		if b.search == nil {
			b.search = t
		}
		return t
	case it.Text != nil && len(it.Group) == 0:
		var bt *gowt.ButtonView
		opts := []gowt.Option{gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.Size(0, gowt.Spacing.ControlHeight), gowt.Tooltip(it.Title), gowt.Ref(&bt)}
		if it.OnClick != nil {
			opts = append(opts, gowt.OnClick(it.OnClick))
		}
		if it.ID != "" {
			opts = append(opts, gowt.ID(it.ID))
		}
		if it.Small {
			opts = append(opts, gowt.Typeface(barSmallFont()))
		}
		p.Add(gowt.Button(it.Text.Peek(), opts...))
		gowt.Watch(bt, it.Text, bt.SetText)
		if it.Enabled != nil {
			gowt.Watch(bt, it.Enabled, bt.SetEnabled)
		}
		return bt
	default:
		segs := it.Group
		if len(segs) == 0 {
			segs = []ToolbarItem{it}
		}
		size := 16
		if it.Small {
			size = 13
		}
		iconOnly := true
		for _, g := range segs {
			_, symbol := barSymbols[g.Symbol]
			iconOnly = iconOnly && (g.Icon != nil || len(g.IconSVG) > 0 || symbol)
		}
		// The pill is the house look of the bar: a native ToolBar cannot give the Harness fill
		// states and the hairline between the segments of a group. A segment without an icon or a
		// symbol keeps the ToolBar item, which shows its title.
		if iconOnly {
			return pillItem(p, it, size, icons)
		}
		var tb *gowt.ToolBarView
		p.Add(gowt.ToolBar(gowt.Flat(), gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.Size(0, gowt.Spacing.ControlHeight), gowt.Ref(&tb)))
		if it.Small {
			tb.SetFont(barSmallFont())
		}
		for _, g := range segs {
			toolItem(tb, g, size, icons)
		}
		return tb
	}
}

type barCell struct {
	item           ToolbarItem
	widget         gowt.Widget
	appControl     *swt.Control
	overflow, flex bool
}

type barOverflow struct {
	bar     *toolbarBar
	panel   *gowt.Panel
	cells   []barCell
	button  *gowt.ToolBarView
	menu    *gowt.Menu
	icons   *[]func(on, off string) []*swt.Image
	hidden  []int
	applied []int
	fitting bool
	resized swt.ControlListener
}

func (b *toolbarBar) newOverflow(p *gowt.Panel, cells []barCell, icons *[]func(on, off string) []*swt.Image) {
	o := &barOverflow{bar: b, panel: p, cells: cells}
	b.overflows = append(b.overflows, o)
	o.icons = icons
	o.resized = swt.ControlListenerControlResizedAdapter(func(*swt.ControlEvent) {
		o.fit()
		if p == b.panel && b.toolHeader(p) != nil {
			b.updateTint()
		}
	})
	p.Unwrap().AddControlListener(o.resized)
}

func (o *barOverflow) setButtonVisible(on bool) {
	if on && o.button == nil {
		var tb *gowt.ToolBarView
		o.panel.Add(gowt.ToolBar(gowt.Flat(), gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.Size(0, gowt.Spacing.ControlHeight), gowt.Ref(&tb)))
		o.button = tb
		if h := o.bar.toolHeader(o.panel); h != nil {
			h.controls = append(h.controls, &tb.Unwrap().Control)
		}
		toolItem(tb, ToolbarItem{Title: "More", Symbol: "ellipsis", OnClick: o.show}, 16, o.icons)
		o.bar.restyle(true)
	}
	if o.button != nil {
		o.button.SetVisible(on)
		syncRowColumns(o.panel)
	}
}

func (o *barOverflow) show() {
	if o.menu != nil {
		o.menu.Show()
	}
}

func (o *barOverflow) revealSearch() {
	for i, c := range o.cells {
		if c.item.OnSearch == nil {
			continue
		}
		c.overflow = false
		o.cells[i] = c
		if !hasIndex(o.hidden, i) {
			continue
		}
		o.fitting = true
		defer func() { o.fitting = false }()
		setBarIDs(c.widget, c.item, true)
		c.widget.SetVisible(true)
		o.hidden = withoutIndex(o.hidden, i)
		o.applied = withoutIndex(o.applied, i)
		o.setButtonVisible(len(o.hidden) > 0)
		o.bar.rebuildMenus()
	}
	syncRowColumns(o.panel)
}

func withoutIndex(indices []int, unwanted int) []int {
	out := make([]int, 0, len(indices))
	for _, i := range indices {
		if i != unwanted {
			out = append(out, i)
		}
	}
	return out
}

func (o *barOverflow) candidates() []int {
	var out []int
	for i, c := range o.cells {
		if c.overflow && !c.flex && !c.item.Nav && !c.item.Space {
			out = append(out, i)
		}
	}
	return out
}

func (o *barOverflow) fit() {
	if o.fitting || o.panel.Unwrap().IsDisposed() {
		return
	}
	// required counts the grid's own padding, so it compares against the outer width, not the
	// client area: a strip sized to its content would otherwise always overflow by the padding.
	width := o.panel.Unwrap().GetBounds().Width
	if width <= 0 {
		return
	}
	candidates := o.candidates()
	hidden := []int(nil)
	for n := 0; n <= len(candidates); n++ {
		hidden = candidates[len(candidates)-n:]
		if o.required(hidden) <= width {
			break
		}
	}
	if sameIndices(hidden, o.hidden) {
		return
	}
	o.fitting = true
	defer func() { o.fitting = false }()
	o.hidden = hidden
	for _, i := range candidates {
		o.apply(i, hasIndex(hidden, i))
	}
	o.applied = hidden
	o.setButtonVisible(len(hidden) > 0)
	syncRowColumns(o.panel)
	o.bar.rebuildMenus()
}

func (o *barOverflow) required(hidden []int) int32 {
	width := int32(gowt.Scaled(8) + gowt.Scaled(8+o.bar.trailingInset))
	gap := int32(gowt.Scaled(6))
	if o.bar.toolHeader(o.panel) != nil {
		l := o.panel.Unwrap().GetLayout().Impl().(swt.GridLayoutLike).AsGridLayout()
		width, gap = l.MarginLeft+l.MarginRight+2*l.MarginWidth, l.HorizontalSpacing
	}
	visible := 0
	for i, c := range o.cells {
		if hasIndex(hidden, i) || c.widget != nil && !c.widget.Visible() && !hasIndex(o.applied, i) {
			continue
		}
		ctl := c.appControl
		if ctl != nil && ctl.IsDisposed() {
			continue
		}
		if ctl == nil && c.widget != nil && !c.flex {
			ctl = barControl(c.widget)
		}
		if ctl == nil {
			visible++
			continue
		}
		// A hinted widget (the pill segments) measures at the SWT default 64 px without its hint;
		// the layout data carries the width the layout would give it.
		hint := swt.DEFAULT
		if gd, ok := ctl.GetLayoutData().(*swt.GridData); ok {
			if c.appControl != nil && gd.Exclude {
				continue
			}
			hint = gd.WidthHint
			width += gd.HorizontalIndent
			if gd.GrabExcessHorizontalSpace && gd.MinimumWidth != swt.DEFAULT {
				width += gd.MinimumWidth
				visible++
				continue
			}
		}
		width += ctl.ComputeSize(hint, swt.DEFAULT).X
		visible++
	}
	if len(hidden) > 0 {
		visible++
		if o.button == nil {
			width += int32(gowt.Scaled(32))
		} else {
			width += o.button.Unwrap().ComputeSize(swt.DEFAULT, swt.DEFAULT).X
		}
	}
	return width + int32(max(visible-1, 0))*gap
}

func (o *barOverflow) apply(i int, hide bool) {
	c := o.cells[i]
	if c.widget == nil {
		return
	}
	if hide && c.widget.Visible() {
		setBarIDs(c.widget, c.item, false)
		c.widget.SetVisible(false)
	}
	if !hide && hasIndex(o.applied, i) {
		setBarIDs(c.widget, c.item, true)
		c.widget.SetVisible(true)
	}
}

func (b *toolbarBar) rebuildMenus() {
	disposeImages(b.menuImages)
	b.menuImages = nil
	for _, o := range b.overflows {
		if o.menu != nil {
			o.button.Unwrap().SetMenu(nil)
			o.menu.Unwrap().Dispose()
			o.menu = nil
		}
		if len(o.hidden) > 0 {
			o.menu = gowt.PopupMenu(o.button)
			for _, i := range o.hidden {
				o.menuItem(o.cells[i].item)
			}
		}
	}
}

func (o *barOverflow) menuItem(it ToolbarItem) {
	if len(it.Group) > 0 {
		for _, g := range it.Group {
			o.menuItem(g)
		}
		return
	}
	click := it.OnClick
	if it.OnSearch != nil {
		click = func() { FocusSearch(o.bar.w) }
	}
	mi := o.menu.Item(it.Title, click)
	if it.ID != "" {
		mi.Unwrap().SetDataKeyValue("gowt.id", it.ID)
	}
	if img := o.menuImage(it); img != nil {
		mi.Unwrap().SetImage(img)
	}
	if it.Enabled != nil {
		mi.SetEnabled(it.Enabled.Peek())
		o.menu.OnShow(func() { mi.SetEnabled(it.Enabled.Peek()) })
	}
}

func (o *barOverflow) menuImage(it ToolbarItem) *swt.Image {
	if it.Icon != nil {
		return it.Icon.Unwrap()
	}
	shape, ok := barSymbols[it.Symbol]
	if len(it.IconSVG) == 0 && !ok {
		return nil
	}
	data := string(it.IconSVG)
	if len(it.IconSVG) == 0 {
		data = fmt.Sprintf(barSVG, shape)
	}
	system := o.bar.w.Unwrap().GetDisplay().GetSystemColor(swt.COLOR_WIDGET_FOREGROUND).GetRGB()
	fg := barForeground(*system, o.bar.bg)
	img := swt.NewImageDeviceImageDataProvider(o.bar.w.Unwrap().GetDisplay(), svg.NewImageDataProvider([]byte(data), 16, 16, hexRGB(fg)))
	o.bar.menuImages = append(o.bar.menuImages, img)
	return img
}

func setBarIDs(w gowt.Widget, it ToolbarItem, restore bool) {
	id := ""
	if restore {
		id = it.ID
	}
	switch v := w.(type) {
	case *gowt.ToolBarView:
		segs := it.Group
		if len(segs) == 0 {
			segs = []ToolbarItem{it}
		}
		for i, ti := range v.Unwrap().GetItems() {
			segmentID := ""
			if restore && i < len(segs) {
				segmentID = segs[i].ID
			}
			ti.SetDataKeyValue("gowt.id", segmentID)
		}
	case *gowt.ButtonView:
		if restore && len(it.Group) == 1 {
			id = it.Group[0].ID
		}
		v.Unwrap().SetDataKeyValue("gowt.id", id)
	case *gowt.TextView:
		v.Unwrap().SetDataKeyValue("gowt.id", id)
	case *gowt.CanvasView:
		if restore && len(it.Group) == 1 {
			id = it.Group[0].ID
		}
		v.Unwrap().SetDataKeyValue("gowt.id", id)
	case *gowt.Panel:
		for i, child := range v.Unwrap().GetChildren() {
			segmentID := ""
			if restore && i < len(it.Group) {
				segmentID = it.Group[i].ID
			}
			child.SetDataKeyValue("gowt.id", segmentID)
		}
	}
}

func barControl(w gowt.Widget) *swt.Control {
	switch v := w.(type) {
	case *gowt.ToolBarView:
		return &v.Unwrap().Control
	case *gowt.ButtonView:
		return &v.Unwrap().Control
	case *gowt.TextView:
		return &v.Unwrap().Control
	case *gowt.CanvasView:
		return &v.Unwrap().Control
	case *gowt.LabelView:
		return &v.Unwrap().Control
	case *gowt.Panel:
		return &v.Unwrap().Control
	}
	return nil
}

func hasIndex(indices []int, wanted int) bool {
	for _, i := range indices {
		if i == wanted {
			return true
		}
	}
	return false
}

func sameIndices(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// syncRowColumns sets the Grid columns of a toolbar row to its shown cells: hidden cells are excluded
// by SetVisible, so extra empty columns would add trailing gap between the last item and the padding.
func syncRowColumns(p *gowt.Panel) {
	if p == nil || p.Unwrap().IsDisposed() {
		return
	}
	g, ok := p.Unwrap().GetLayout().Impl().(swt.GridLayoutLike)
	if !ok {
		return
	}
	n := int32(0)
	for _, c := range p.Unwrap().GetChildren() {
		if d, ok := c.GetLayoutData().(*swt.GridData); ok && d.Exclude {
			continue
		}
		n++
	}
	g.AsGridLayout().NumColumns = max(n, 1)
}

// applyTrailingPadding gives the Grid row of p Padding(Scaled(8)) with the right side Scaled(8+points),
// keeping left, top and bottom at Scaled(8).
func applyTrailingPadding(p *gowt.Panel, points int) {
	if p == nil || p.Unwrap().GetLayout() == nil {
		return
	}
	g, ok := p.Unwrap().GetLayout().Impl().(swt.GridLayoutLike)
	if !ok {
		return
	}
	l := g.AsGridLayout()
	l.MarginWidth, l.MarginHeight = 0, 0
	l.MarginLeft, l.MarginTop, l.MarginBottom = int32(gowt.Scaled(8)), int32(gowt.Scaled(8)), int32(gowt.Scaled(8))
	l.MarginRight = int32(gowt.Scaled(8 + max(points, 0)))
}

// setTrailingInset keeps the fallback bar rows' new trailing inset and refits overflow.
func (b *toolbarBar) setTrailingInset(points int) {
	b.trailingInset = max(points, 0)
	if b.panel == nil {
		return
	}
	if b.toolHeader(b.panel) == nil {
		applyTrailingPadding(b.panel, b.trailingInset)
	}
	if b.strip != nil && b.toolHeader(b.strip) == nil {
		applyTrailingPadding(b.strip, b.trailingInset)
	}
	b.w.Unwrap().Layout()
	b.panel.Unwrap().Layout()
	if b.strip != nil {
		b.strip.Unwrap().Layout()
	}
	for _, o := range b.overflows {
		o.fit()
	}
	b.w.Unwrap().Layout()
}

func barSmallFont() gowt.Font {
	if gowt.ChosenDensity().Legacy() {
		return gowt.Font{Scale: 11.0 / 13}
	}
	return gowt.Type.Caption
}

// sidebarShown moves the Sidebar items to the start of the bar while the sidebar is hidden; the row in
// the sidebar hides with it.
func (b *toolbarBar) sidebarShown(on bool) {
	if b.headers != nil && b.headers.content != nil {
		if b.sidebarVisible != on {
			b.build()
		}
		return
	}
	if b.contentBarNeeded() != (b.panel != nil) {
		b.build()
		return
	}
	for _, c := range b.lead {
		c.SetVisible(!on)
	}
	syncRowColumns(b.panel)
}

// toolItem adds a flat button whose image, size points square, icons sets in the bar's text colour,
// dimmed while Enabled is false.
func toolItem(tb *gowt.ToolBarView, it ToolbarItem, size int, icons *[]func(on, off string) []*swt.Image) {
	shape, symbol := barSymbols[it.Symbol]
	text := ""
	if it.Icon == nil && len(it.IconSVG) == 0 && !symbol {
		text = it.Title
	}
	ti := tb.Item(text, it.OnClick)
	ti.SetTooltip(it.Title)
	if it.ID != "" {
		ti.Unwrap().SetDataKeyValue("gowt.id", it.ID) // qatree.IDKey
	}
	switch {
	case it.Icon != nil:
		ti.Unwrap().SetImage(it.Icon.Unwrap())
		ti.Unwrap().SetDisabledImage(it.Icon.Unwrap())
	case len(it.IconSVG) > 0 || symbol:
		data := string(it.IconSVG)
		if len(it.IconSVG) == 0 {
			data = fmt.Sprintf(barSVG, shape)
		}
		*icons = append(*icons, func(on, off string) []*swt.Image {
			d := tb.Unwrap().GetDisplay()
			img := swt.NewImageDeviceImageDataProvider(d, svg.NewImageDataProvider([]byte(data), size, size, on))
			dim := swt.NewImageDeviceImageDataProvider(d, svg.NewImageDataProvider([]byte(data), size, size, off))
			ti.Unwrap().SetDisabledImage(dim)
			ti.Unwrap().SetImage(img)
			return []*swt.Image{img, dim}
		})
	}
	if it.Enabled != nil {
		gowt.Watch(tb, it.Enabled, ti.SetEnabled)
	}
}

// restyle gives the bar the content's background and a text colour that reads on it; unless forced
// it does nothing while the content colour stays the same.
func (b *toolbarBar) restyle(force bool) {
	if b.panel == nil && b.side == nil && b.strip == nil {
		return
	}
	bg := b.content.GetBackground().GetRGB()
	if h := b.toolHeader(b.panel); h != nil {
		bg = h.panel.Unwrap().GetBackground().GetRGB()
	}
	sbg := *bg
	if p := b.inspectorPane(); b.strip != nil && p.visible() {
		sbg = *p.c.GetBackground().GetRGB()
	}
	if h := b.toolHeader(b.strip); h != nil {
		sbg = *h.panel.Unwrap().GetBackground().GetRGB()
	}
	sidebg := *bg
	if b.sidebar != nil {
		sidebg = *b.sidebar.AsComposite().GetBackground().GetRGB()
	}
	if !force && *bg == b.bg && sbg == b.stripBG && sidebg == b.sideBG {
		return
	}
	b.bg, b.stripBG, b.sideBG = *bg, sbg, sidebg
	fg := barForeground(*b.w.Unwrap().GetDisplay().GetSystemColor(swt.COLOR_WIDGET_FOREGROUND).GetRGB(), *bg)
	old := b.images
	b.images = nil
	if b.panel != nil {
		p := b.panel.Unwrap()
		if b.toolHeader(b.panel) == nil {
			p.SetBackgroundWithColor(swt.NewColorRgb(bg))
		}
		if b.title != nil {
			b.title.Unwrap().SetForeground(swt.NewColorRgb(&fg))
		}
		b.line = swt.NewColorRgb(blend(*bg, fg, 12))
		for _, set := range b.icons {
			b.images = append(b.images, set(hexRGB(fg), hexRGB(*blend(*bg, fg, 40)))...)
		}
		p.Redraw()
	}
	if b.side != nil {
		sfg := barForeground(*b.w.Unwrap().GetDisplay().GetSystemColor(swt.COLOR_WIDGET_FOREGROUND).GetRGB(), sidebg)
		b.side.Unwrap().SetBackgroundWithColor(swt.NewColorRgb(&sidebg))
		for _, set := range b.sideIcons {
			b.images = append(b.images, set(hexRGB(sfg), hexRGB(*blend(sidebg, sfg, 40)))...)
		}
		b.side.Unwrap().Redraw()
	}
	if b.strip != nil {
		tfg := barForeground(*b.w.Unwrap().GetDisplay().GetSystemColor(swt.COLOR_WIDGET_FOREGROUND).GetRGB(), sbg)
		if b.toolHeader(b.strip) == nil {
			b.strip.Unwrap().SetBackgroundWithColor(swt.NewColorRgb(&sbg))
		}
		b.stripLine = swt.NewColorRgb(blend(sbg, tfg, 12))
		for _, set := range b.stripIcons {
			b.images = append(b.images, set(hexRGB(tfg), hexRGB(*blend(sbg, tfg, 40)))...)
		}
		b.strip.Unwrap().Redraw()
	}
	disposeImages(old)
	b.rebuildMenus()
	b.updateTint()
}

type barTint struct {
	color  gowt.RGBA
	base   swt.RGB
	height int32
}

func (b *toolbarBar) updateTint() {
	if b.panel == nil || b.panel.Unwrap().IsDisposed() {
		return
	}
	p := b.panel.Unwrap()
	if h := b.toolHeader(b.panel); h != nil {
		h.updateTint()
		return
	}
	color, _ := b.content.GetDataKey(glassTintKey).(gowt.RGBA)
	tint := barTint{color: color, base: b.bg, height: p.GetSize().Y}
	if tint.color.A == 0 || tint.height == 0 {
		tint = barTint{}
	}
	if tint == b.tint {
		return
	}
	old := b.tintImage
	b.tint, b.tintImage = tint, nil
	if tint.height > 0 {
		b.tintImage = tint.image(p.GetDisplay(), 0, tint.height)
	}
	p.SetBackgroundImage(b.tintImage)
	if old != nil {
		old.Dispose()
	}
}

func (tint barTint) image(d *swt.Display, offset, height int32) *swt.Image {
	data := swt.NewImageData(1, height, 24, swt.NewPaletteDataRedMaskGreenMaskBlueMask(0xff0000, 0xff00, 0xff))
	for y := int32(0); y < height; y++ {
		t := float64(y+offset) / float64(max(tint.height-1, 1))
		alpha := float64(tint.color.A) / 255 * max(0, min(1-0.3*t, 1.7*(1-t)))
		r := int32(float64(tint.base.Red)*(1-alpha) + float64(tint.color.R)*alpha + 0.5)
		g := int32(float64(tint.base.Green)*(1-alpha) + float64(tint.color.G)*alpha + 0.5)
		b := int32(float64(tint.base.Blue)*(1-alpha) + float64(tint.color.B)*alpha + 0.5)
		data.SetPixel(0, y, r<<16|g<<8|b)
	}
	return swt.NewImageDeviceData(d, data)
}

// barForeground is the system text colour fg, or near black or near white where fg does not read on
// bg: the app may paint its content dark while the system content stays light (Windows).
func barForeground(fg, bg swt.RGB) swt.RGB {
	if (luma(fg) > 128) != (luma(bg) > 128) {
		return fg
	}
	if luma(bg) > 128 {
		return swt.RGB{Red: 28, Green: 28, Blue: 30}
	}
	return swt.RGB{Red: 236, Green: 236, Blue: 238}
}

type painter func(*swt.PaintEvent)

func (f painter) PaintControl(e *swt.PaintEvent) { f(e) }

func luma(c swt.RGB) int32 { return (299*c.Red + 587*c.Green + 114*c.Blue) / 1000 }

// blend moves pct percent of the way from a to b.
func blend(a, b swt.RGB, pct int32) *swt.RGB {
	m := func(x, y int32) int32 { return x + (y-x)*pct/100 }
	return &swt.RGB{Red: m(a.Red, b.Red), Green: m(a.Green, b.Green), Blue: m(a.Blue, b.Blue)}
}

func hexRGB(c swt.RGB) string { return fmt.Sprintf("#%02x%02x%02x", c.Red, c.Green, c.Blue) }

func disposeImages(imgs []*swt.Image) {
	for _, i := range imgs {
		i.Dispose()
	}
}

// barRowFrames places the bar in the content column, the sidebar row in the sidebar column and the
// strip in the inspector column at rowY, or the strip at the end of the bar when ib is 0 wide.
func barRowFrames(rowY int32, ct, sb, ib [4]int32, h, stripW int32) (bar, side, strip [4]int32) {
	h = min(h, ct[3])
	w := ct[2]
	if sb[2] > 0 {
		side = [4]int32{sb[0], rowY, sb[2], min(h, sb[3])}
	}
	if ib[2] > 0 {
		strip = [4]int32{ib[0], rowY, ib[2], min(h, ib[3])}
	} else if sw := min(stripW, w); sw > 0 {
		w -= sw
		strip = [4]int32{ct[0] + w, rowY, sw, h}
	}
	bar = [4]int32{ct[0], rowY, w, h}
	return
}

// barTop places the fallback bar rows in the top strip; the card frames stay as the layout set them.
func barTop(s *swt.Shell, rowY int32, sb, ct, ib [4]int32) {
	b := bars[s]
	if b == nil || b.panel == nil && b.side == nil && b.strip == nil {
		return
	}
	h := barHeight(s)
	if h <= 0 {
		b.restyle(false)
		b.updateTint()
		return
	}
	inlineStrip := b.toolHeader(b.strip) != nil
	stripW := int32(0)
	if st := b.strip; st != nil && !inlineStrip && ib[2] <= 0 {
		stripW = st.Unwrap().ComputeSize(swt.DEFAULT, h).X
		for _, o := range b.overflows {
			if o.panel == b.strip {
				stripW = max(stripW, o.required(nil))
			}
		}
	}
	bar, side, strip := barRowFrames(rowY, ct, sb, ib, h, stripW)
	if b.side != nil {
		p := b.side.Unwrap()
		p.SetVisible(side[2] > 0 && side[3] > 0)
		if side[2] > 0 && side[3] > 0 {
			p.SetBounds(side[0], side[1], side[2], side[3])
		}
	}
	if b.strip != nil && !inlineStrip {
		st := b.strip.Unwrap()
		st.SetVisible(strip[2] > 0 && strip[3] > 0)
		if strip[2] > 0 && strip[3] > 0 {
			st.SetBounds(strip[0], strip[1], strip[2], strip[3])
		}
	}
	if b.panel != nil && b.toolHeader(b.panel) == nil {
		b.panel.Unwrap().SetBounds(bar[0], bar[1], bar[2], bar[3])
	}
	b.restyle(false)
	b.updateTint()
}

// barRowHeights returns the height each fallback bar row takes: the tallest row height where the
// row exists, 0 where it is omitted (the content bar with no visible content).
func barRowHeights(s *swt.Shell) (content, side, strip int32) {
	b := bars[s]
	if b == nil {
		return
	}
	h := int32(0)
	if b.panel != nil && b.toolHeader(b.panel) == nil {
		h = max(h, b.panel.Unwrap().ComputeSize(swt.DEFAULT, swt.DEFAULT).Y)
	}
	if b.side != nil {
		h = max(h, b.side.Unwrap().ComputeSize(swt.DEFAULT, swt.DEFAULT).Y)
	}
	if b.strip != nil && b.toolHeader(b.strip) == nil {
		h = max(h, b.strip.Unwrap().ComputeSize(swt.DEFAULT, swt.DEFAULT).Y)
	}
	if b.panel != nil && b.toolHeader(b.panel) == nil {
		content = h
	}
	if b.side != nil {
		side = h
	}
	if b.strip != nil && b.toolHeader(b.strip) == nil {
		strip = h
	}
	return
}

// barHeight is the height of the tallest fallback bar row of s, 0 without one.
func barHeight(s *swt.Shell) int32 {
	content, side, strip := barRowHeights(s)
	return max(content, side, strip)
}

// itemWidth is the width of the bar widget for id, 0 while the bar does not show it.
func (b *toolbarBar) itemWidth(id string) int {
	if id == "" {
		return 0
	}
	for _, p := range []*gowt.Panel{b.panel, b.side, b.strip} {
		if p == nil || p.Unwrap().IsDisposed() {
			continue
		}
		for _, c := range p.Unwrap().GetChildren() {
			if c.GetDataKey("gowt.id") == id { // qatree.IDKey
				return int(c.ComputeSize(swt.DEFAULT, swt.DEFAULT).X)
			}
		}
	}
	return 0
}

// BarMetrics are the numbers BarRowsOf needs from the layout: the client area of the window, the top
// of the pane cards, the widths and insets of the two panes, and the heights of the rows.
type BarMetrics struct {
	// Client is the client area of the window: x, y, width, height.
	Client [4]int32
	// CardTop is the top of the pane cards relative to Client[1]: the card inset. The SetToolbar rows
	// start at the same y, in the cards' headers.
	CardTop int32
	// SideWidth and InspWidth are the widths of the panes, 0 for a hidden one.
	SideWidth, InspWidth int32
	// SideInset and InspInset are the gaps between the panes and the window edges.
	SideInset, InspInset int32
	// SideShown and InspShown say whether the window has the pane at all.
	SideShown, InspShown bool
	// BarHeight is the height of a row of the fallback bar, as the layout computes it from the items.
	BarHeight int32
	// StripWidth is the natural width of the Inspector row while the inspector is hidden and the row
	// rides at the end of the bar. 0 means the window has no Inspector items.
	StripWidth int32
}

// BarRows are the frames BarRowsOf reports, each x, y, width, height: the cards of the panes, the
// column of the content, and the rows the SetToolbar items take in the headers of those cards. A row
// never starts above the top of its card.
type BarRows struct {
	Sidebar, Inspector, Content, Bar, Side, Strip [4]int32
}

// BarRowsOf reports the frames the fallback bar lays out from the given numbers: the header row of the
// content column, and the header row of each pane inside the card of that pane. It takes the numbers
// the layout works from rather than a window, so a test reads the geometry without one; a window of
// that size gives the same frames. The rows of a pane are zero while the pane is not on the window; the
// Strip row is the header of the inspector card while the inspector is shown and the trailing end of
// the bar while it is hidden, so StripWidth 0 means no Inspector items.
func BarRowsOf(m BarMetrics) BarRows {
	r := m.Client
	ct := [4]int32{r[0], r[1] + m.CardTop, r[2], max(r[3]-m.CardTop, 0)}
	var out BarRows
	var sb, ib [4]int32
	if m.SideShown {
		var rest [4]int32
		_, sb, rest, _ = sidebarFrames(r[0], r[1], r[2], r[3], m.SideWidth, m.SideInset, m.CardTop, sidebarDivider())
		out.Sidebar = sb
		ct = rest
	}
	if m.InspShown {
		_, ib, ct, _ = inspectorFrames(ct[0], r[1], ct[2], r[3], m.InspWidth, m.InspInset, m.CardTop, sidebarDivider())
		out.Inspector = ib
	}
	out.Content = ct
	out.Bar, out.Side, out.Strip = barRowFrames(r[1]+m.CardTop, ct, sb, ib, m.BarHeight, m.StripWidth)
	return out
}
