package look_test

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/icons"
	"github.com/haiodo/gowt/internal/qatree"
	"github.com/haiodo/gowt/look"
	"github.com/haiodo/gowt/swt"
)

func init() { runtime.LockOSThread() }

var mainq = make(chan func())

// The toolkit needs the main thread: the tests run on their own goroutine and hand the UI work back.
func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-mainq:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMain(f func()) {
	ok := make(chan struct{})
	mainq <- func() { defer close(ok); f() }
	<-ok
}

// A list selected before SetSidebar reported its row as a new selection on macOS.
func TestSidebarKeepsSelectionQuiet(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var events []string
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("sidebar")
			var sidebar, content *gowt.Panel
			var table *gowt.TableView
			var list *gowt.ListView
			var tree *gowt.TreeView
			w.Add(
				gowt.VBox(gowt.Ref(&sidebar),
					gowt.Table(gowt.Ref(&table), gowt.Init(func(t *gowt.TableView) { t.Row("a"); t.Row("b") })),
					gowt.List([]string{"a", "b"}, gowt.Ref(&list)),
					gowt.Tree(gowt.Ref(&tree), gowt.Init(func(t *gowt.TreeView) { t.Node("a"); t.Node("b") }))),
				gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			table.Select(1)
			list.Select(1)
			tree.Select(tree.Roots()[1])
			table.OnSelect(func(i int) { events = append(events, fmt.Sprint("table ", i)) })
			list.OnSelect(func(i int) { events = append(events, fmt.Sprint("list ", i)) })
			tree.OnSelect(func(n *gowt.Node) { events = append(events, "tree "+n.Text()) })
			look.SetSidebar(w, sidebar, content, 200)
			w.Show()
			app.After(300*time.Millisecond, w.Close)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) > 0 {
		t.Errorf("SetSidebar sent Selection events: %v", events)
	}
}

// Where the toolbar is a bar of gowt widgets, a Sidebar item goes into a row over the top of the
// sidebar as one pill segment, not into the bar above the content.
func TestSidebarItemRow(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var native bool
	var items int
	var rowY, rowX, rowW, rowH, listY, listH, contentY, itemX, cardY, cardX, cardW, stripH int32
	onMain(func() {
		err := gowt.Run(func(app *gowt.App) {
			w := app.Window("sidebar")
			var sidebar, content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&sidebar), gowt.List([]string{"a"}, gowt.Grow())), gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetSidebar(w, sidebar, content, 200)
			native = look.SetToolbar(w, look.ToolbarItem{Title: "New", Symbol: "plus", Sidebar: true},
				look.ToolbarItem{Title: "Share", Symbol: "square.and.arrow.up"}) == look.ToolbarNative
			w.Show()
			stripH = int32(look.TitleToolbarHeight(w))
			sb := sidebar.Unwrap().GetBounds()
			cardX, cardY, cardW = sb.X, sb.Y, sb.Width
			items0 := sidebar.Unwrap().GetChildren()[0].GetBounds()
			listY, listH = items0.Y, items0.Height
			contentY = content.Unwrap().GetChildren()[0].GetBounds().Y
			for _, c := range w.Unwrap().GetChildren() {
				p, ok := c.Impl().(*swt.Composite)
				if !ok || p == sidebar.Unwrap() || p == content.Unwrap() || len(p.GetChildren()) == 0 {
					continue
				}
				b := p.GetBounds()
				if b.X != sb.X || b.Width != sb.Width {
					continue
				}
				rowX, rowY, rowW, rowH = b.X, b.Y, b.Width, b.Height
				for _, ch := range p.GetChildren() {
					if _, ok := ch.Impl().(*swt.Canvas); ok {
						items++
						itemX = ch.GetBounds().X
					}
				}
			}
			app.After(300*time.Millisecond, w.Close)
		})
		if err != nil {
			t.Error(err)
		}
	})
	if native {
		t.Skip("native toolbar")
	}
	if items != 1 {
		t.Errorf("sidebar row has %d pill segments, want 1", items)
	}
	// Leading alignment: the first command sits at the row grid's own left padding, wherever the
	// sidebar margin places the row.
	if want := int32(gowt.Scaled(8)); itemX != want {
		t.Errorf("sidebar command starts at x %d, want the leading padding at %d", itemX, want)
	}
	if rowX != cardX || rowY != cardY || rowW != cardW {
		t.Errorf("sidebar row %d,%d %d wide, want it over the card top at %d,%d %d wide", rowX, rowY, rowW, cardX, cardY, cardW)
	}
	if listY != rowH {
		t.Errorf("sidebar list starts at y %d, want below the %d-high header row", listY, rowH)
	}
	if listH <= 0 {
		t.Errorf("sidebar outline is %d high, want a visible list", listH)
	}
	if contentY != rowH {
		t.Errorf("content starts at y %d, want below the %d-high header row", contentY, rowH)
	}
	if stripH != cardY+rowH {
		t.Errorf("TitleToolbarHeight %d, want the card top %d plus the row height %d", stripH, cardY, rowH)
	}
}

// The content bar row is omitted when it has no content: the title is hidden and all toolbar items
// belong to the sidebar row. The sidebar row keeps its header inset; a visible title or a content
// item brings the content row back.
func TestFallbackContentBarOmitted(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var native bool
	onMain(func() {
		err := gowt.Run(func(app *gowt.App) {
			w := app.Window("sidebar")
			var sidebar, content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&sidebar), gowt.List([]string{"a"}, gowt.Grow())),
				gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetSidebar(w, sidebar, content, 200)
			look.SetTitleVisible(w, false)
			nop := func() {}
			hide := look.ToolbarItem{Title: "Hide Sidebar", Symbol: "sidebar.left", Sidebar: true, OnClick: nop}
			more := look.ToolbarItem{Title: "More", Symbol: "ellipsis", SidebarTrailing: true, OnClick: nop}
			native = look.SetToolbar(w, hide, more) == look.ToolbarNative
			w.SetSize(900, 600)
			w.Show()
			app.After(300*time.Millisecond, func() {
				defer w.Close()
				if native {
					return
				}
				inspect := func(step string, wantBar bool) {
					sb, cb := sidebar.Unwrap().GetBounds(), content.Unwrap().GetBounds()
					var sideRow, contentRow *swt.Composite
					for _, c := range w.Unwrap().GetChildren() {
						p, ok := c.Impl().(*swt.Composite)
						if !ok || p == sidebar.Unwrap() || p == content.Unwrap() || len(p.GetChildren()) == 0 {
							continue
						}
						b := p.GetBounds()
						if !p.GetVisible() || b.Width <= 0 || b.Height <= 0 {
							continue
						}
						if b.X == sb.X && b.Width == sb.Width {
							sideRow = p
						}
						if b.X == cb.X && b.Width == cb.Width {
							contentRow = p
						}
					}
					if sideRow == nil {
						t.Errorf("%s: no sidebar header row", step)
						return
					}
					if (contentRow != nil) != wantBar {
						t.Errorf("%s: content bar present %v, want %v", step, contentRow != nil, wantBar)
						return
					}
					rowH := sideRow.GetBounds().Height
					if got := sidebar.Unwrap().GetChildren()[0].GetBounds().Y; got != rowH {
						t.Errorf("%s: sidebar list starts at y %d, want below the %d-high row", step, got, rowH)
					}
					wantY := int32(0)
					barH := rowH
					if contentRow != nil {
						wantY = contentRow.GetBounds().Height
						barH = max(barH, wantY)
					}
					if got := content.Unwrap().GetChildren()[0].GetBounds().Y; got != wantY {
						t.Errorf("%s: content starts at y %d, want %d", step, got, wantY)
					}
					if got, want := int32(look.TitleToolbarHeight(w)), sb.Y+barH; got != want {
						t.Errorf("%s: TitleToolbarHeight %d, want card top %d plus row height %d", step, got, sb.Y, barH)
					}
				}
				inspect("sidebar items only", false)
				look.SetTitleVisible(w, true)
				app.Flush()
				inspect("title shown", true)
				look.SetTitleVisible(w, false)
				app.Flush()
				inspect("title hidden again", false)
				look.SetToolbar(w, hide, look.ToolbarItem{Title: "Share", Symbol: "square.and.arrow.up", OnClick: nop})
				app.Flush()
				inspect("content item", true)
			})
		})
		if err != nil {
			t.Error(err)
		}
	})
	if native {
		t.Skip("native toolbar")
	}
}

func name(s string) gowt.Option {
	return gowt.Custom(func(c *swt.Control) { c.SetDataKeyValue("name", s) })
}

func focusName(app *gowt.App) string {
	c := app.Unwrap().GetFocusControl()
	if c == nil {
		return "nothing"
	}
	if s, ok := c.GetDataKey("name").(string); ok {
		return s
	}
	return c.GetName()
}

// A Table without columns, header and grid lines is the row-with-icon list of a sidebar (a List row has
// no image). Its rows must not be lower than a List's, show the image before the text, and take the arrow keys.
func TestSidebarIconTable(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var listH, tableH, rowH, imgX, textX, textW int32
	var imgW int32
	var sel []int
	var blocked string
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("sidebar")
			var sidebar, content *gowt.Panel
			var list *gowt.ListView
			var table *gowt.TableView
			w.Add(
				gowt.VBox(gowt.Ref(&sidebar), gowt.Padding(0), gowt.Gap(0),
					gowt.List([]string{"a", "b", "c"}, gowt.NoBorder(), gowt.Size(0, 100), gowt.Ref(&list)),
					gowt.Table(gowt.NoBorder(), gowt.Grow(), gowt.Ref(&table), gowt.Init(func(tv *gowt.TableView) {
						tv.ShowHeader(false)
						tv.ShowLines(false)
						for _, s := range []string{"a", "b", "c"} {
							tv.Row(s).SetImageAt(0, icons.Get(app, "file"))
						}
					}))),
				gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetSidebar(w, sidebar, content, 240)
			w.Show()
			table.OnSelect(func(i int) { sel = append(sel, i) })
			table.Select(0)
			tbl := table.Unwrap()
			tbl.SetFocus()
			app.After(200*time.Millisecond, func() {
				// GTK sizes the table's column on the allocation after Show; the minimum window size that
				// SetSidebar sets defers that allocation to the event loop.
				listH = list.Unwrap().GetItemHeight()
				tableH = table.Unwrap().GetItemHeight()
				item := table.Unwrap().GetItem(1)
				rowH = item.GetBounds().Height
				imgX, imgW = item.GetImageBounds(0).X, item.GetImageBounds(0).Width
				textX, textW = item.GetTextBounds(0).X, item.GetTextBounds(0).Width
				if blocked = postBlocked(app); blocked != "" {
					w.Close()
					return
				}
				keys := []int32{swt.ARROW_DOWN, swt.ARROW_DOWN, swt.ARROW_UP}
				var postArrow func(int)
				postArrow = func(i int) {
					if i == len(keys) {
						app.After(500*time.Millisecond, func() {
							sel = append(sel, table.Index())
							w.Close()
						})
						return
					}
					ev := swt.NewEvent()
					ev.Type, ev.KeyCode = swt.KeyDown, keys[i]
					if !app.Unwrap().Post(ev) {
						t.Errorf("post key down %d failed", keys[i])
					}
					ev.Type = swt.KeyUp
					if !app.Unwrap().Post(ev) {
						t.Errorf("post key up %d failed", keys[i])
					}
					app.After(100*time.Millisecond, func() { postArrow(i + 1) })
				}
				postArrow(0)
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("item height list %d table %d, row bounds height %d, image x %d w %d, text x %d w %d, selection %v",
		listH, tableH, rowH, imgX, imgW, textX, textW, sel)
	// An icon can make a row taller than a text-only one (Windows: 19 against 15), never shorter.
	if tableH < listH {
		t.Errorf("table row height %d, list row height %d", tableH, listH)
	}
	if imgW > 0 && textX < imgX+imgW {
		t.Errorf("text at x %d overlaps the image at x %d, width %d", textX, imgX, imgW)
	}
	if textW <= 0 {
		t.Errorf("text bounds width %d", textW)
	}
	if blocked != "" {
		t.Log("arrow keys not checked: " + blocked)
	} else if len(sel) == 0 || sel[len(sel)-1] != 1 {
		t.Errorf("down, down, up from row 0: selection %v, want it to end at 1", sel)
	}
}

// sidebarWindow opens a sidebar window of 900 by 600 points with a toolbar of items, or by default
// one whose first item is over the sidebar, and runs check once it is on screen.
func sidebarWindow(t *testing.T, items []look.ToolbarItem, width int, check func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool)) {
	t.Helper()
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("sidebar")
			var sidebar, content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&sidebar), gowt.List([]string{"a", "b"}, gowt.Grow())),
				gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetSidebar(w, sidebar, content, width)
			if items == nil {
				items = []look.ToolbarItem{{Title: "Sidebar", Symbol: "sidebar.left", Sidebar: true},
					{Title: "Share", Symbol: "square.and.arrow.up"}}
			}
			native := look.SetToolbar(w, items...) == look.ToolbarNative
			w.SetSize(900, 600)
			w.Show()
			app.After(300*time.Millisecond, func() {
				defer w.Close()
				check(app, w, sidebar, content, native)
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// barLead is the first control of the toolbar bar above the content, nil with a native toolbar.
func barLead(w *gowt.Window, sidebar, content *gowt.Panel) *swt.Control {
	bar := barPanel(w, sidebar, content)
	if bar == nil {
		return nil
	}
	return bar.GetChildren()[0]
}

// barPanel is the content column bar: the widest window child that is not a pane.
func barPanel(w *gowt.Window, sidebar, content *gowt.Panel) *swt.Composite {
	var bar *swt.Composite
	for _, c := range w.Unwrap().GetChildren() {
		p, ok := c.Impl().(*swt.Composite)
		if !ok || p == sidebar.Unwrap() || p == content.Unwrap() || len(p.GetChildren()) == 0 {
			continue
		}
		if bar == nil || p.GetBounds().Width > bar.GetBounds().Width {
			bar = p
		}
	}
	return bar
}

// TitleToolbarHeight follows the fallback bar through a resize, a pane hide and show and a toolbar
// rebuild: it stays the height the layout takes off the top of the window.
func TestTitleToolbarHeightFallback(t *testing.T) {
	nativeToolbar := false
	sidebarWindow(t, nil, 220, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		nativeToolbar = native
		if native {
			return
		}
		match := func(stage string) {
			t.Helper()
			bar := barPanel(w, sidebar, content)
			if bar == nil {
				t.Errorf("%s: no bar", stage)
				return
			}
			if got, want := int32(look.TitleToolbarHeight(w)), bar.GetBounds().Y+bar.GetBounds().Height; got != want {
				t.Errorf("%s: TitleToolbarHeight %d, strip bottom %d", stage, got, want)
			}
		}
		match("start")
		h := look.TitleToolbarHeight(w)
		if h <= 0 {
			t.Errorf("TitleToolbarHeight %d, want the strip height", h)
			return
		}
		w.SetSize(1000, 700)
		app.Flush()
		match("resize")
		look.SetSidebarVisible(w, false)
		app.Flush()
		match("hidden sidebar")
		look.SetSidebarVisible(w, true)
		app.Flush()
		match("shown sidebar")
		if look.SetToolbar(w) == look.ToolbarNative {
			t.Error("empty toolbar became native")
			return
		}
		app.Flush()
		if got := look.TitleToolbarHeight(w); got >= h || got <= 0 {
			t.Errorf("empty toolbar: %d, want below %d and above 0", got, h)
		}
		look.SetToolbar(w, look.ToolbarItem{Title: "Sidebar", Symbol: "sidebar.left", Sidebar: true})
		app.Flush()
		match("rebuilt toolbar")
	})
	if nativeToolbar {
		t.Skip("native toolbar")
	}
}

func TestSidebarHide(t *testing.T) {
	sidebarWindow(t, nil, 220, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		var changes []string
		look.OnSidebarChange(w, func(visible bool, width int) { changes = append(changes, fmt.Sprint(visible, width)) })
		r := w.Unwrap().GetClientArea()
		shownX := content.Unwrap().GetBounds().X
		if !look.SidebarVisible(w) || look.SidebarWidth(w) != 220 || shownX < 220 {
			t.Errorf("start: visible %v, width %d, content x %d", look.SidebarVisible(w), look.SidebarWidth(w), shownX)
		}
		lead := barLead(w, sidebar, content)
		if !native && (lead == nil || lead.GetVisible()) {
			t.Errorf("bar starts with a visible Sidebar item copy: %v", lead)
		}

		look.SetSidebarVisible(w, false)
		app.Flush()
		b := content.Unwrap().GetBounds()
		if look.SidebarVisible(w) || sidebar.Unwrap().GetVisible() || b.X != r.X || b.Width != r.Width {
			t.Errorf("hidden: visible %v, sidebar shown %v, content %v in client area %v",
				look.SidebarVisible(w), sidebar.Unwrap().GetVisible(), b, r)
		}
		if !native && (lead == nil || !lead.GetVisible()) {
			t.Error("hidden: the Sidebar item did not move to the bar")
		}
		look.SetSidebarVisible(w, false) // no change, no callback

		look.SetSidebarVisible(w, true)
		look.SetSidebarWidth(w, 50)
		app.Flush()
		// The narrowest sidebar is 88 points; the Sidebar toolbar items overflow instead of holding it.
		least := int32(look.SidebarWidth(w))
		t.Logf("narrowest sidebar with one Sidebar item: %d", least)
		if least != int32(gowt.Scaled(88)) || content.Unwrap().GetBounds().X != shownX-(220-least) {
			t.Errorf("width 50: got %d, content x %d, want 88 and x %d", least, content.Unwrap().GetBounds().X, shownX-(220-least))
		}
		if want := fmt.Sprintf("[false 220 true 220 true %d]", least); fmt.Sprint(changes) != want {
			t.Errorf("changes %v, want %s", changes, want)
		}
	})
}

func sashOf(w *gowt.Window) *swt.Sash {
	for _, c := range w.Unwrap().GetChildren() {
		if s, ok := c.Impl().(*swt.Sash); ok {
			return s
		}
	}
	return nil
}

// A drag delivered as the events a Sash sends: Selection with the new sash x between the mouse
// down and up. The pointer does not move; TestSidebarPostedDrag moves it.
func TestSidebarDragEvents(t *testing.T) {
	sidebarWindow(t, nil, 220, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		var changes []string
		look.OnSidebarChange(w, func(visible bool, width int) { changes = append(changes, fmt.Sprint(visible, width)) })
		sash := sashOf(w)
		if sash == nil {
			t.Error("no sash")
			return
		}
		x0 := sash.GetBounds().X
		send := func(typ int32, x int32) int32 {
			e := swt.NewEvent()
			e.X, e.Y, e.Button = x, sash.GetBounds().Y, 1
			sash.NotifyListeners(typ, e)
			return e.X
		}
		send(swt.MouseDown, 0)
		if got := send(swt.Selection, x0+80); got != x0+80 || look.SidebarWidth(w) != 300 {
			t.Errorf("drag by 80: sash at %d, width %d", got, look.SidebarWidth(w))
		}
		if len(changes) != 0 {
			t.Errorf("changes during the drag: %v", changes)
		}
		send(swt.Selection, 20)
		least := look.SidebarWidth(w)
		if !look.SidebarVisible(w) || least != int(gowt.Scaled(88)) {
			t.Errorf("dragged to 20: visible %v, width %d; want the drag to stop at the narrowest width", look.SidebarVisible(w), least)
		}
		send(swt.MouseUp, 0)
		app.Flush()
		if want := fmt.Sprintf("[true %d]", least); fmt.Sprint(changes) != want {
			t.Errorf("changes %v, want %s", changes, want)
		}
		r := w.Unwrap().GetClientArea()
		send(swt.MouseDown, 0)
		send(swt.Selection, r.Width)
		send(swt.MouseUp, 0)
		if !look.SidebarVisible(w) || look.SidebarWidth(w) > int(r.Width)-200 {
			t.Errorf("dragged to the right edge: visible %v, width %d of %d", look.SidebarVisible(w), look.SidebarWidth(w), r.Width)
		}
		look.SetSidebarVisible(w, false)
		if sash.GetVisible() {
			t.Error("a hidden sidebar keeps its sash")
		}
	})
}

// A real drag of the sidebar edge by 60 points, through the system's input (postMouse).
func TestSidebarPostedDrag(t *testing.T) {
	skip := ""
	sidebarWindow(t, nil, 220, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		if skip = postBlocked(app); skip != "" {
			return
		}
		sash := sashOf(w)
		b := sash.GetBounds()
		p := w.Unwrap().ToDisplay(b.X+b.Width/2, b.Y+b.Height/2)
		d := app.Unwrap()
		post := func(typ int32, x int32) bool {
			ok := postMouse(app, typ, x, p.Y)
			for range 5 {
				for d.ReadAndDispatch() {
				}
				time.Sleep(20 * time.Millisecond)
			}
			return ok
		}
		var changes []string
		look.OnSidebarChange(w, func(visible bool, width int) { changes = append(changes, fmt.Sprint(visible, width)) })
		ok := post(swt.MouseMove, p.X) && post(swt.MouseDown, p.X)
		for i := int32(1); ok && i <= 6; i++ {
			ok = post(swt.MouseMove, p.X+10*i)
		}
		ok = ok && post(swt.MouseUp, p.X+60)
		if !ok {
			skip = "the mouse events could not be posted"
			return
		}
		if got := look.SidebarWidth(w); got != 280 {
			t.Errorf("drag by 60: width %d, want 280", got)
		}
		if want := "[true 280]"; fmt.Sprint(changes) != want {
			t.Errorf("changes %v, want %s", changes, want)
		}
	})
	if skip != "" {
		t.Skip(skip)
	}
}

// A narrower sidebar moves trailing items into its overflow menu instead of clipping them.
func TestSidebarItemsOverflow(t *testing.T) {
	var items []look.ToolbarItem
	for _, s := range []string{"Scan Node.js", "Scan Docker", "Open Profile..."} {
		items = append(items, look.ToolbarItem{Title: s, Sidebar: true})
	}
	nativeToolbar := false
	sidebarWindow(t, items, 220, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		nativeToolbar = native
		if native {
			return
		}
		look.SetSidebarWidth(w, 500)
		app.Flush()
		look.SetSidebarWidth(w, 150)
		least := look.SidebarWidth(w)
		sash := sashOf(w)
		send := func(typ int32, x int32) int32 {
			e := swt.NewEvent()
			e.X, e.Y, e.Button = x, sash.GetBounds().Y, 1
			sash.NotifyListeners(typ, e)
			return e.X
		}
		x0 := sash.GetBounds().X
		send(swt.MouseDown, 0)
		got := send(swt.Selection, x0-60)
		send(swt.MouseUp, 0)
		app.Flush()
		if !look.SidebarVisible(w) || look.SidebarWidth(w) != least-60 || got != x0-60 {
			t.Errorf("dragged 60 points: visible %v, width %d, sash at %d, want %d and %d",
				look.SidebarVisible(w), look.SidebarWidth(w), got, least-60, x0-60)
		}
		more, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "ToolItem", Text: "More"})
		if len(more) != 1 || !more[0].Visible {
			t.Errorf("overflow button is %+v, want one visible More", more)
		}
		last, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "MenuItem", Text: "Open Profile..."})
		if len(last) != 1 {
			t.Errorf("last item is %+v, want one in the overflow menu", last)
		}
	})
	if nativeToolbar {
		// The callback runs on the UI thread: t.Skip there would Goexit the TestMain loop.
		// Skip from the test goroutine instead.
		t.Skip("NSToolbar has its own overflow")
	}
}

// The sidebar narrows to 88 points even where its Sidebar toolbar items need more room: the items
// overflow into the row's More menu instead of holding the pane wide (the case that kept it at
// ~310: a group of several Sidebar items).
func TestSidebarItemsMinWidth(t *testing.T) {
	items := []look.ToolbarItem{
		{Sidebar: true, Group: []look.ToolbarItem{
			{Title: "Element", ID: "element", Symbol: "square.grid.2x2", OnClick: func() {}},
			{Title: "Items", ID: "items", Symbol: "list.bullet", OnClick: func() {}},
		}},
		{Title: "Hide Sidebar", ID: "hide", Symbol: "sidebar.left", Sidebar: true, OnClick: func() {}},
	}
	nativeToolbar := false
	sidebarWindow(t, items, 320, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		nativeToolbar = native
		least := int32(gowt.Scaled(88))
		look.SetSidebarWidth(w, 50)
		app.Flush()
		if got := look.SidebarWidth(w); got != int(least) {
			t.Errorf("SetSidebarWidth 50: got %d, want the %d minimum", got, least)
		}
		if got := sidebar.Unwrap().GetBounds().Width; got != least {
			t.Errorf("sidebar laid out %d wide, want %d", got, least)
		}
		// A drag past the minimum stops at it too.
		sash := sashOf(w)
		send := func(typ int32, x int32) int32 {
			e := swt.NewEvent()
			e.X, e.Y, e.Button = x, sash.GetBounds().Y, 1
			sash.NotifyListeners(typ, e)
			return e.X
		}
		x0 := sash.GetBounds().X
		send(swt.MouseDown, 0)
		send(swt.Selection, x0-200)
		send(swt.MouseUp, 0)
		app.Flush()
		if got := look.SidebarWidth(w); got != int(least) {
			t.Errorf("dragged 200 below the minimum: width %d, want %d", got, least)
		}
		if native {
			return
		}
		// The toolbar group no longer holds the pane: its items overflow into the row's More menu.
		more, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "ToolItem", Text: "More"})
		if len(more) != 1 || !more[0].Visible {
			t.Errorf("overflow button is %+v, want one visible More", more)
		}
		last, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "MenuItem", Text: "Hide Sidebar"})
		if len(last) != 1 {
			t.Errorf("Hide Sidebar is %+v, want one item in the overflow menu", last)
		}
	})
	if nativeToolbar {
		// The callback runs on the UI thread: t.Skip there would Goexit the TestMain loop.
		// Skip from the test goroutine instead.
		t.Skip("NSToolbar has its own overflow")
	}
}

// A width below the narrowest, given to SetSidebar, is laid out at the narrowest, so the first drag
// moves the divider by no more than the pointer moved.
func TestSidebarNarrowStart(t *testing.T) {
	var items []look.ToolbarItem
	for _, s := range []string{"Scan Node.js", "Scan Docker", "Open Profile..."} {
		items = append(items, look.ToolbarItem{Title: s, Sidebar: true})
	}
	sidebarWindow(t, items, 60, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		least := look.SidebarWidth(w)
		if least <= 60 || sidebar.Unwrap().GetBounds().Width != int32(least) {
			t.Errorf("SetSidebar width 60: SidebarWidth %d, sidebar laid out %d wide", least, sidebar.Unwrap().GetBounds().Width)
		}
		sash := sashOf(w)
		send := func(typ int32, x int32) int32 {
			e := swt.NewEvent()
			e.X, e.Y, e.Button = x, sash.GetBounds().Y, 1
			sash.NotifyListeners(typ, e)
			return e.X
		}
		x0 := sash.GetBounds().X
		send(swt.MouseDown, 0)
		got := send(swt.Selection, x0+1)
		send(swt.MouseUp, 0)
		if got != x0+1 || look.SidebarWidth(w) != least+1 {
			t.Errorf("drag by 1 from x %d: sash at %d, width %d, want %d", x0, got, look.SidebarWidth(w), least+1)
		}
	})
}

// The window cannot get narrower than the sidebar and 200 points of content, or the content alone
// while the sidebar is hidden; a larger minimum the app set stays.
func TestSidebarMinSize(t *testing.T) {
	sidebarWindow(t, nil, 220, func(app *gowt.App, w *gowt.Window, sidebar, content *gowt.Panel, native bool) {
		s := w.Unwrap()
		trim := s.GetSize().X - s.GetClientArea().Width
		shown := content.Unwrap().GetBounds().X - s.GetClientArea().X + 200 + trim
		if got := s.GetMinimumSize().X; got != shown {
			t.Errorf("shown: minimum width %d, want %d", got, shown)
		}
		look.SetSidebarVisible(w, false)
		if got := s.GetMinimumSize().X; got != 200+trim {
			t.Errorf("hidden: minimum width %d, want %d", got, 200+trim)
		}
		w.SetMinSize(int(shown)+50, 300)
		// macOS 26 reads the minimum height back 20 points taller than it was set; it must not grow.
		h := s.GetMinimumSize().Y
		if got := s.GetMinimumSize(); got.X != shown+50 || h < 300 {
			t.Errorf("app minimum %d x 300 with the sidebar hidden: %d x %d", shown+50, got.X, got.Y)
		}
		look.SetSidebarVisible(w, true)
		if got := s.GetMinimumSize(); got.X != shown+50 || got.Y != h {
			t.Errorf("app minimum %d x 300 under a sidebar: %d x %d, height was %d", shown+50, got.X, got.Y, h)
		}
		look.SetSidebarWidth(w, 600)
		for range 3 {
			s.Layout()
		}
		if got := s.GetMinimumSize(); got.X != shown+380 || got.Y != h {
			t.Errorf("sidebar 600 over the app minimum: %d x %d, want %d x %d", got.X, got.Y, shown+380, h)
		}
		look.SetSidebarVisible(w, false)
		if got := s.GetMinimumSize(); got.X != shown+50 || got.Y != h {
			t.Errorf("hidden again: %d x %d, want the app minimum %d x %d", got.X, got.Y, shown+50, h)
		}
	})
}
