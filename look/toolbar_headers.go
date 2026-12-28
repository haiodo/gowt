package look

import (
	"slices"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/swt"
)

// ToolbarHeaders are the application-owned HBox rows for the content and inspector
// of a window with SetSidebar or SetInspector. Keep the document title in Content.
// ContentCard, if set, must be an ancestor of Content and extends the tint to its rounded top edge.
type ToolbarHeaders struct {
	Content, Inspector *gowt.Panel
	ContentCard        *gowt.SectionView
}

const toolbarHeadersKey = "gowt.look.toolbarHeaders"

// SetToolbarHeaders directs SetToolbar to the given pane headers. Call it after creating
// the rows and before SetToolbar. On macOS the native toolbar stays aligned above them.
// SetGlassTint on Content tints the whole header. The rows and their children stay owned by
// the application. On Windows and Linux, the application sets the rows' padding with gowt.Padding.
// SetToolbarTrailingInset applies to generated rows there. A nil Inspector retains the default
// inspector placement. UI thread only.
func SetToolbarHeaders(w *gowt.Window, headers ToolbarHeaders) {
	s := w.Unwrap()
	old := headersOf(s)
	h := &toolbarHeaders{ToolbarHeaders: headers, shell: s}
	if h.Content != nil {
		h.content = &toolHeader{panel: h.Content}
		h.content.layers = []headerTintLayer{{c: h.Content.Unwrap()}}
	}
	if h.ContentCard != nil {
		if h.content == nil {
			panic("look.SetToolbarHeaders: ContentCard requires Content")
		}
		card := h.ContentCard.Unwrap()
		for p := h.Content.Unwrap().GetParent(); p != card; p = p.GetParent() {
			if p == nil {
				panic("look.SetToolbarHeaders: ContentCard must contain Content")
			}
			h.content.layers = append(h.content.layers, headerTintLayer{c: p})
		}
		h.content.layers = append(h.content.layers, headerTintLayer{c: card})
	}
	if h.Inspector != nil {
		h.inspector = &toolHeader{panel: h.Inspector}
	}
	if old != nil {
		restoreNativeToolbarHeader(old)
		if old.content != nil {
			old.content.clearTint()
		}
		for _, row := range []*toolHeader{old.content, old.inspector} {
			if row != nil && !row.panel.Unwrap().IsDisposed() {
				row.panel.Unwrap().RemoveListener(swt.Dispose, toolbarHeaderDisposal{w, old, row})
			}
		}
		h.native = old.native
	}
	s.SetDataKeyValue(toolbarHeadersKey, h)
	for _, row := range []*toolHeader{h.content, h.inspector} {
		if row != nil {
			row.panel.Unwrap().AddListener(swt.Dispose, toolbarHeaderDisposal{w, h, row})
		}
	}
	h.apply(w)
}

func (h *toolbarHeaders) apply(w *gowt.Window) {
	if p := inspectorOf(w); p != nil {
		setPaneCard(p.c, h.inspector == nil)
	}
	if h.native {
		installNativeToolbarTint(h)
		h.scheduleNativeLayout()
	}
	if b := bars[h.shell]; b != nil {
		b.build()
	}
}

type toolbarHeaders struct {
	ToolbarHeaders
	shell              *swt.Shell
	content, inspector *toolHeader
	native, pending    bool
}

type toolbarHeaderDisposal struct {
	w       *gowt.Window
	headers *toolbarHeaders
	row     *toolHeader
}

func (d toolbarHeaderDisposal) HandleEvent(*swt.Event) {
	h, row := d.headers, d.row
	if headersOf(h.shell) != h {
		return
	}
	if row == h.content {
		h.Content, h.ContentCard, h.content = nil, nil, nil
	} else {
		h.Inspector, h.inspector = nil, nil
	}
	if b := bars[h.shell]; b != nil {
		b.detachHeader(row.panel)
	}
	row.clearTint()
	// SWT sends Dispose before releasing the children. Rebuild once the row is gone.
	h.shell.GetDisplay().AsyncExec(jrt.NewRunnable(func() {
		if !h.shell.IsDisposed() && headersOf(h.shell) == h {
			h.apply(d.w)
		}
	}))
}

func headersOf(s *swt.Shell) *toolbarHeaders {
	h, _ := s.GetDataKey(toolbarHeadersKey).(*toolbarHeaders)
	return h
}

type toolHeader struct {
	panel       *gowt.Panel
	controls    []*swt.Control
	left, right int32
	tint        []headerPaint
	layers      []headerTintLayer
}

type headerPaint struct {
	c        *swt.Composite
	listener swt.PaintListener
}

type headerTintLayer struct {
	c               *swt.Composite
	image, previous *swt.Image
	style           barTint
	offset, height  int32
}

func (h *toolHeader) clearTint() {
	for i := range h.layers {
		h.layers[i].restore()
	}
}

func (l *headerTintLayer) restore() {
	if l.image != nil {
		if !l.c.IsDisposed() {
			l.c.SetBackgroundImage(l.previous)
		}
		l.image.Dispose()
		l.image = nil
	}
}

func (h *toolHeader) updateTint() {
	row := h.panel.Unwrap()
	color, _ := row.GetDataKey(glassTintKey).(gowt.RGBA)
	card := h.layers[len(h.layers)-1].c
	display := row.GetDisplay()
	bottom := display.MapFromToXY(row, card, 0, row.GetSize().Y).Y
	if color.A == 0 || bottom <= 0 {
		h.clearTint()
		return
	}
	style := barTint{color: color, base: *card.GetBackground().GetRGB(), height: bottom}
	for i := range h.layers {
		l := &h.layers[i]
		origin := display.MapFromToXY(l.c, card, 0, 0).Y
		height := l.c.GetSize().Y
		if height <= 0 || l.image != nil && style == l.style && height == l.height && origin == l.offset {
			continue
		}
		l.style, l.height, l.offset = style, height, origin
		old := l.image
		if old == nil {
			l.previous = l.c.GetBackgroundImage()
		}
		l.image = style.image(display, origin, height)
		l.c.SetBackgroundImage(l.image)
		if old != nil {
			old.Dispose()
		}
	}
}

func (h *toolHeader) has(p *gowt.Panel) bool { return h != nil && h.panel == p }

func (b *toolbarBar) toolHeader(p *gowt.Panel) *toolHeader {
	if p != nil {
		if h := b.headers; h != nil {
			if h.content.has(p) {
				return h.content
			}
			if h.inspector.has(p) {
				return h.inspector
			}
		}
	}
	return nil
}

func (h *toolHeader) clear() {
	for _, c := range h.controls {
		if !c.IsDisposed() {
			c.Dispose()
		}
	}
	h.controls = nil
}

func (h *toolHeader) record(before []*swt.Control) {
	for _, c := range h.panel.Unwrap().GetChildren() {
		if !slices.Contains(before, c) {
			h.controls = append(h.controls, c)
		}
	}
}

func (h *toolbarHeaders) scheduleNativeLayout() {
	if !h.native || h.pending {
		return
	}
	h.pending = true
	h.shell.GetDisplay().AsyncExec(jrt.NewRunnable(func() {
		h.pending = false
		if !h.shell.IsDisposed() && headersOf(h.shell) == h {
			syncNativeToolbarHeaders(h)
		}
	}))
}
