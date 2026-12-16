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
