package look_test

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/qatree"
	"github.com/haiodo/gowt/look"
	"github.com/haiodo/gowt/swt"
)

func fallbackControl(w *gowt.Window, id string) *swt.Control {
	var find func(c *swt.Control) *swt.Control
	find = func(c *swt.Control) *swt.Control {
		if c.GetDataKey(qatree.IDKey) == id {
			return c
		}
		if comp, ok := c.Impl().(interface{ AsComposite() *swt.Composite }); ok {
			for _, ch := range comp.AsComposite().GetChildren() {
				if got := find(ch); got != nil {
					return got
				}
			}
		}
		return nil
	}
	for _, ch := range w.Unwrap().GetChildren() {
		if got := find(ch); got != nil {
			return got
		}
	}
	return nil
}

func TestToolbarContentTint(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("native toolbar")
	}
	items := []look.ToolbarItem{
		{Title: "Sidebar", ID: "side", Symbol: "sidebar.left", Sidebar: true},
		{Title: "Content", ID: "content", Symbol: "plus"},
	}
	sidebarWindow(t, items, 220, func(_ *gowt.App, w *gowt.Window, _, content *gowt.Panel, _ bool) {
		check := func(wantTint bool) {
			central, side := fallbackControl(w, "content"), fallbackControl(w, "side")
			if central == nil || side == nil {
				t.Error("toolbar controls are missing")
				return
			}
			if side.GetParent().GetBackgroundImage() != nil {
				t.Error("sidebar inherited the content tint")
			}
			row := central.GetParent()
			image := row.GetBackgroundImage()
			if (image != nil) != wantTint {
				t.Errorf("content tint present: %t, want %t", image != nil, wantTint)
				return
			}
			if image == nil {
				return
			}
			data := image.GetImageData()
			top := data.Palette.GetRGB(data.GetPixel(0, 0))
			bottom := data.Palette.GetRGB(data.GetPixel(0, data.Height-1))
			if *top == *bottom || *bottom != *row.GetBackground().GetRGB() {
				t.Errorf("tint should fade into the row background, got top %v and bottom %v", top, bottom)
			}
		}
		check(false)
		look.SetGlassTint(content, gowt.RGB{R: 116, G: 133, B: 153}.Alpha(51))
		check(true)
		look.SetToolbar(w, items...)
		check(true)
		look.SetGlassTint(content, gowt.RGBA{})
		check(false)
	})
}

func TestToolbarHeaderReplacement(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("checks widget ownership")
	}
	items := []look.ToolbarItem{
		{Title: "Sidebar", ID: "side", Symbol: "sidebar.left", Sidebar: true},
		{Title: "Content", ID: "action", Symbol: "plus"},
	}
	sidebarWindow(t, items, 220, func(_ *gowt.App, w *gowt.Window, _, content *gowt.Panel, _ bool) {
		var first, second *gowt.Panel
		var card *gowt.SectionView
		var title *gowt.LabelView
		content.Add(
			gowt.HBox(gowt.GrowX(), gowt.Ref(&first), gowt.Label("Document", gowt.Ref(&title))),
			gowt.Section(gowt.GrowX(), gowt.Ref(&card),
				gowt.HBox(gowt.GrowX(), gowt.Ref(&second), gowt.Label("Second"))))
		look.SetToolbarHeaders(w, look.ToolbarHeaders{Content: first})
		checkParent := func(id string, want *gowt.Panel) {
			got := fallbackControl(w, id)
			if got == nil || got.GetParent() != want.Unwrap() {
				t.Errorf("%s is not in the expected header", id)
			}
		}
		checkParent("action", first)
		look.SetSidebarVisible(w, false)
		checkParent("side", first)
		look.SetToolbarHeaders(w, look.ToolbarHeaders{Content: second, ContentCard: card})
		checkParent("action", second)
		checkParent("side", second)
		if first.Unwrap().IsDisposed() || title.Unwrap().IsDisposed() || len(first.Unwrap().GetChildren()) != 1 {
			t.Error("replacing the toolbar header changed the old header's title")
		}
		look.SetGlassTint(second, gowt.RGB{R: 116, G: 133, B: 153}.Alpha(51))
		if second.Unwrap().GetBackgroundImage() == nil || card.Unwrap().GetBackgroundImage() == nil {
			t.Error("toolbar tint was not applied to both the header and its card")
		}
		look.SetToolbar(w)
		if second.Unwrap().GetBackgroundImage() != nil || card.Unwrap().GetBackgroundImage() != nil {
			t.Error("removing the toolbar left the tint on the header or its card")
		}
		if second.Unwrap().IsDisposed() || len(second.Unwrap().GetChildren()) != 1 {
			t.Error("removing the toolbar changed the new header's title")
		}
	})
}

func TestToolbarHeaderDisposal(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	if runtime.GOOS == "darwin" {
		t.Skip("widget toolbar")
	}
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("Toolbar")
			var content, inspector, contentHeader, inspectorHeader *gowt.Panel
			var card *gowt.SectionView
			w.Add(
				gowt.VBox(gowt.Ref(&content), gowt.Section(gowt.Grow(), gowt.Ref(&card),
					gowt.HBox(gowt.GrowX(), gowt.Ref(&contentHeader), gowt.Label("Document")))),
				gowt.VBox(gowt.Ref(&inspector), gowt.HBox(gowt.GrowX(), gowt.Ref(&inspectorHeader))))
			look.SetInspector(w, content, inspector, 300)
			look.SetToolbarHeaders(w, look.ToolbarHeaders{Content: contentHeader, ContentCard: card, Inspector: inspectorHeader})
			look.SetGlassTint(contentHeader, gowt.RGBA{R: 116, G: 133, B: 153, A: 51})
			look.SetToolbar(w, look.ToolbarItem{Title: "Action", ID: "action", Symbol: "plus"},
				look.ToolbarItem{Title: "Inspector", ID: "inspector", Symbol: "sidebar.right", Inspector: true})
			w.SetSize(900, 600)
			w.Show()
			app.After(300*time.Millisecond, func() {
				if card.Unwrap().GetBackgroundImage() == nil {
					t.Error("content card lacks its header tint")
				}
				app.SetAppearance(gowt.AppearanceDark)
				contentHeader.Dispose()
				inspectorHeader.Dispose()
				w.SetSize(850, 600)
				app.Async(func() {
					defer w.Close()
					if card.Unwrap().GetBackgroundImage() != nil {
						t.Error("disposing the header kept its tint on the card")
					}
					for _, id := range []string{"action", "inspector"} {
						c := fallbackControl(w, id)
						if c == nil || c.GetParent().GetParent() != &w.Unwrap().Composite {
							t.Errorf("%s did not return to the window toolbar", id)
						}
					}
				})
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestToolbarSearchSurvivesPaneVisibility(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("widget toolbar")
	}
	calls := 0
	search := func(string) { calls++ }
	items := []look.ToolbarItem{
		{Title: "Sidebar", ID: "sidebar", Symbol: "sidebar.left", Sidebar: true},
		{Title: "Search", ID: "document-search", OnSearch: search},
		{Title: "Search", ID: "inspector-search", Inspector: true, OnSearch: search},
	}
	sidebarWindow(t, items, 220, func(_ *gowt.App, w *gowt.Window, _, content *gowt.Panel, _ bool) {
		var contentHeader, inspector, inspectorHeader *gowt.Panel
		content.Add(gowt.HBox(gowt.GrowX(), gowt.Ref(&contentHeader)))
		w.Add(gowt.VBox(gowt.Ref(&inspector), gowt.HBox(gowt.GrowX(), gowt.Ref(&inspectorHeader))))
		look.SetInspector(w, content, inspector, 300)
		look.SetToolbarHeaders(w, look.ToolbarHeaders{Content: contentHeader, Inspector: inspectorHeader})
		w.SetSize(1200, 600)
		find := func(id string) *swt.Text {
			t.Helper()
			if c := fallbackControl(w, id); c != nil {
				return c.Impl().(*swt.Text)
			}
			t.Fatalf("missing %s", id)
			return nil
		}
		for _, id := range []string{"document-search", "inspector-search"} {
			field := find(id)
			field.SetText(id)
		}
		find("document-search").SetSelection(2)
		find("inspector-search").SetSelectionStartEnd(1, 3)
		before := calls
		for _, setVisible := range []func(*gowt.Window, bool){look.SetSidebarVisible, look.SetInspectorVisible} {
			for _, show := range []bool{false, true} {
				setVisible(w, show)
				for _, id := range []string{"document-search", "inspector-search"} {
					field := find(id)
					want := swt.Point{X: 1, Y: 3}
					if id == "document-search" {
						want = swt.Point{X: 2, Y: 2}
					}
					if got, sel := field.GetText(), field.GetSelection(); got != id || sel.X != want.X || sel.Y != want.Y {
						t.Errorf("%s has text %q and selection %v", id, got, sel)
					}
				}
			}
		}
		if calls != before {
			t.Errorf("moving toolbar fields invoked OnSearch %d times", calls-before)
		}
		look.SetToolbar(w, items...)
		if field := find("document-search"); field.GetText() != "" {
			t.Error("new toolbar kept the previous search text")
		}
	})
}

func TestToolbarHeaderOverflowReservesApplicationChildren(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("checks widget overflow")
	}
	items := []look.ToolbarItem{
		{Title: "First", ID: "first-action", Symbol: "plus", Small: true},
		{Title: "Second", ID: "second-action", Symbol: "minus", Small: true},
		{Title: "Third", ID: "third-action", Symbol: "checkmark", Small: true},
	}
	sidebarWindow(t, items, 220, func(_ *gowt.App, w *gowt.Window, _, content *gowt.Panel, _ bool) {
		for _, tc := range []struct {
			name                   string
			width, indent, minimum int
		}{
			{name: "width hint", width: 100},
			{name: "horizontal indent", width: 60, indent: 40},
			{name: "growing minimum", minimum: 100},
		} {
			var header *gowt.Panel
			var title *gowt.LabelView
			opts := []gowt.Option{gowt.Ref(&title), gowt.Size(tc.width, 0), gowt.Indent(tc.indent, 0)}
			if tc.minimum > 0 {
				opts = append(opts, gowt.GrowX())
			}
			content.Add(gowt.HBox(gowt.Ref(&header), gowt.Size(175, 34), gowt.Gap(0), gowt.Padding(0),
				gowt.Label("Title", opts...)))
			title.Unwrap().GetLayoutData().(*swt.GridData).MinimumWidth = int32(tc.minimum)
			look.SetToolbarHeaders(w, look.ToolbarHeaders{Content: header})

			if fallbackControl(w, "first-action") == nil || fallbackControl(w, "third-action") != nil {
				t.Errorf("%s: expected one visible action and the trailing actions in overflow", tc.name)
			}
			hasOverflow := false
			for _, child := range header.Unwrap().GetChildren() {
				if button, ok := child.Impl().(*swt.ToolBar); ok && button.GetVisible() {
					hasOverflow = true
				}
			}
			if !hasOverflow {
				t.Errorf("%s: overflow button is missing", tc.name)
			}
		}
	})
}

// TestToolbarTrailingInsetFallback checks the fallback bar rows: the content row and inspector strip
// keep Scaled(8+inset) right padding through a resize, an inset change and inspector and sidebar
// changes, while the sidebar row keeps Scaled(8).
func TestToolbarTrailingInsetFallback(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	if runtime.GOOS == "darwin" {
		t.Skip("native toolbar")
	}
	var errs []string
	fail := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("bar")
			var side, content, insp *gowt.Panel
			w.Add(
				gowt.VBox(gowt.ID("sidebar-pane"), gowt.Ref(&side), gowt.Label("side")),
				gowt.VBox(gowt.ID("content-pane"), gowt.Ref(&content), gowt.Label("content")),
				gowt.VBox(gowt.ID("inspector-pane"), gowt.Ref(&insp), gowt.Label("inspector")),
			)
			look.SetSidebar(w, side, content, 220)
			look.SetInspector(w, content, insp, 260)
			w.SetSize(1000, 700)
			nop := func() {}
			// Before SetToolbar must mean the same as after it.
			look.SetToolbarTrailingInset(w, 4)
			look.SetToolbar(w,
				look.ToolbarItem{Title: "Sidebar", ID: "side-lead", Symbol: "sidebar.left", Sidebar: true, SidebarLead: true, OnClick: nop},
				look.ToolbarItem{Title: "New", ID: "side-new", Symbol: "plus", SidebarTrailing: true, OnClick: nop},
				look.ToolbarItem{Space: true},
				look.ToolbarItem{Title: "Zoom Out", ID: "zoom-out", Symbol: "minus.magnifyingglass", OnClick: nop},
				look.ToolbarItem{Title: "Zoom In", ID: "zoom-in", Symbol: "plus.magnifyingglass", OnClick: nop},
				look.ToolbarItem{Title: "Fit", ID: "fit", Symbol: "arrow.up.left.and.arrow.down.right", OnClick: nop},
				look.ToolbarItem{Title: "Comment", ID: "comment", Symbol: "text.bubble", OnClick: nop},
				look.ToolbarItem{Space: true, Inspector: true},
				look.ToolbarItem{Title: "Goto", ID: "goto", Symbol: "magnifyingglass", Inspector: true, OnClick: nop},
				look.ToolbarItem{Title: "Hide Code", ID: "hide-code", Symbol: "rectangle.bottomthird.inset.filled", Inspector: true, OnClick: nop},
				look.ToolbarItem{Title: "Hide Inspector", ID: "hide-inspector", Symbol: "sidebar.right", Inspector: true, OnClick: nop},
			)
			w.Show()
			d := app.Unwrap()
			node := func(step, id string) qatree.Node {
				ns, ferr := qatree.Find(d, qatree.Selector{ID: id})
				if ferr != nil || len(ns) != 1 {
					fail("%s: find %s: %v, %d nodes", step, id, ferr, len(ns))
					return qatree.Node{}
				}
				return ns[0]
			}
			gap := func(step, id string) (int, int, int) {
				c := fallbackControl(w, id)
				if c == nil {
					fail("%s: no control %s", step, id)
					return 0, 0, 0
				}
				row := c.GetParent()
				if row == nil {
					fail("%s: no row for %s", step, id)
					return 0, 0, 0
				}
				ib, rb := c.GetBounds(), row.GetBounds()
				return int(rb.Width - (ib.X + ib.Width)), int(ib.X + ib.Width), int(rb.Width)
			}
			// On Windows SWT lists children top of the z-order first; a row created after the cards starts
			// below them unless it was raised.
			above := func(step string, row, card *swt.Composite) {
				if runtime.GOOS != "windows" {
					return
				}
				ri, ci := -1, -1
				for i, c := range w.Unwrap().GetChildren() {
					if c == &row.Control {
						ri = i
					}
					if c == &card.Control {
						ci = i
					}
				}
				if ri < 0 || ci < 0 || ri > ci {
					fail("%s: fallback row at z-order %d, card at %d, want the row above the card", step, ri, ci)
				}
			}
			rowOf := func(id string) *swt.Composite {
				c := fallbackControl(w, id)
				if c == nil {
					return nil
				}
				return c.GetParent()
			}
			visible := func(step string, ids []string) {
				for _, id := range ids {
					n := node(step, id)
					if !n.Visible || n.Bounds[2] <= 0 || n.Bounds[3] <= 0 {
						fail("%s: %s is clipped or hidden at %v", step, id, n.Bounds)
					}
				}
			}
			check := func(step string, inset, sidebarInset int, contentIDs, inspIDList []string) {
				want := gowt.Scaled(8 + inset)
				sideWant := gowt.Scaled(8 + sidebarInset)
				for _, id := range []string{contentIDs[len(contentIDs)-1]} {
					if got, _, _ := gap(step, id); got != want {
						fail("%s: %s right padding %d, want %d", step, id, got, want)
					}
				}
				for _, id := range []string{inspIDList[len(inspIDList)-1]} {
					if got, _, _ := gap(step, id); got != want {
						fail("%s: %s right padding %d, want %d", step, id, got, want)
					}
				}
				if n := node(step, "side-new"); n.Visible {
					if got, _, _ := gap(step, "side-new"); got != sideWant {
						fail("%s: sidebar row right padding %d, want %d", step, got, sideWant)
					}
				}
			}
			contentIDs := []string{"zoom-out", "zoom-in", "fit", "comment"}
			inspIDList := []string{"goto", "hide-code", "hide-inspector"}
			all := append(append([]string{"side-new"}, contentIDs...), inspIDList...)
			var sideBefore [4]int
			steps := []struct {
				wait time.Duration
				f    func()
			}{
				{600 * time.Millisecond, func() {
					above("start", rowOf("side-new"), side.Unwrap())
					above("start", rowOf("zoom-out"), content.Unwrap())
					above("start", rowOf("goto"), insp.Unwrap())
					visible("start", append(append([]string{"side-lead"}, contentIDs...), inspIDList...))
					check("start", 4, 0, contentIDs, inspIDList)
					sideBefore = node("start", "side-new").Bounds
					look.SetToolbarTrailingInset(w, 0)
				}},
				{400 * time.Millisecond, func() {
					visible("zero", all)
					check("zero", 0, 0, contentIDs, inspIDList)
					look.SetToolbarTrailingInset(w, 4)
					w.SetSize(1200, 700)
				}},
				{600 * time.Millisecond, func() {
					visible("wide", all)
					check("wide", 4, 0, contentIDs, inspIDList)
					if got := node("wide", "side-new").Bounds; got != sideBefore {
						fail("wide: sidebar trailing item moved from %v to %v", sideBefore, got)
					}
					w.SetSize(840, 700)
				}},
				{600 * time.Millisecond, func() {
					visible("narrow", all)
					check("narrow", 4, 0, contentIDs, inspIDList)
					look.SetInspectorVisible(w, false)
				}},
				{600 * time.Millisecond, func() {
					visible("hidden inspector", all)
					check("hidden inspector", 4, 0, contentIDs, inspIDList)
					look.SetInspectorVisible(w, true)
					look.SetSidebarVisible(w, false)
				}},
				{600 * time.Millisecond, func() {
					visible("hidden sidebar", append(append([]string{}, contentIDs...), inspIDList...))
					check("hidden sidebar", 4, 0, contentIDs, inspIDList)
					look.SetSidebarVisible(w, true)
					app.SetAppearance(gowt.AppearanceDark)
				}},
				{600 * time.Millisecond, func() {
					visible("dark", all)
					check("dark", 4, 0, contentIDs, inspIDList)
					app.SetAppearance(gowt.AppearanceLight)
					look.SetToolbarTrailingInset(w, -3)
				}},
				{600 * time.Millisecond, func() {
					visible("negative", all)
					check("negative", 0, 0, contentIDs, inspIDList)
					app.SetAppearance(gowt.AppearanceSystem)
					w.Close()
				}},
			}
			var next func(int)
			next = func(i int) {
				if i >= len(steps) {
					return
				}
				app.After(steps[i].wait, func() {
					steps[i].f()
					next(i + 1)
				})
			}
			next(0)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range errs {
		t.Error(e)
	}
}
