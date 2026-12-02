package look_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/qatree"
	"github.com/haiodo/gowt/look"
	"github.com/haiodo/gowt/swt"
)

// SidebarTrailing keeps its own group at the padded trailing edge inside the native sidebar.
func TestToolbarSidebarTrailing(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var errs []string
	fail := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	var skip string
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("sidebar trailing")
			var side, content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&side), gowt.Label("sidebar")), gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetSidebar(w, side, content, 360)
			nop := func() {}
			look.SetToolbar(w,
				look.ToolbarItem{Title: "Hide", ID: "trail-hide", Symbol: "sidebar.left", Sidebar: true, SidebarLead: true, OnClick: nop},
				look.ToolbarItem{Title: "Activity", ID: "trail-eye", Symbol: "eye", SidebarTrailing: true, OnClick: nop},
				look.ToolbarItem{Title: "Commands", ID: "trail-command", Symbol: "command", SidebarTrailing: true, OnClick: nop},
				look.ToolbarItem{Title: "New", ID: "trail-plus", Symbol: "plus", SidebarTrailing: true, OnClick: nop})
			w.SetSize(1000, 600)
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
			check := func(step string, visible []string) {
				edge := int(side.Unwrap().GetBounds().X + side.Unwrap().GetBounds().Width)
				hide := node(step, "trail-hide")
				if hide.Bounds[2] <= 0 || hide.Bounds[0] < 0 || hide.Bounds[0]+hide.Bounds[2] > edge {
					fail("%s: Hide is clipped at %v, sidebar edge %d", step, hide.Bounds, edge)
				}
				last := hide
				for _, id := range visible {
					n := node(step, id)
					b := n.Bounds
					if !n.Visible || b[2] <= 0 || b[3] <= 0 || b[0] < last.Bounds[0]+last.Bounds[2] || b[0]+b[2] > edge+2 {
						fail("%s: %s is clipped or out of order at %v after %v, sidebar edge %d", step, id, b, last.Bounds, edge)
					}
					last = n
				}
				if len(visible) > 0 && last.Bounds[2] > 0 {
					want := 4
					if gap := edge - (last.Bounds[0] + last.Bounds[2]); gap < want-1 || gap > want+1 {
						fail("%s: trailing padding %d, want %d; last bounds %v, edge %d\n%s", step, gap, want, last.Bounds, edge, toolbarDump(w))
					}
				}
			}
			capture := func(name string) {
				if _, width := capturePNG(t, w, name+".png"); width == 0 {
					fail("%s: empty screenshot", name)
				}
			}
			app.After(1500*time.Millisecond, func() {
				all := []string{"trail-eye", "trail-command", "trail-plus"}
				check("wide", all)
				capture("trailing-wide-light")
				hide := node("wide", "trail-hide").Bounds
				// AppKit keeps at least a 44-point item viewer around the adjustable spacer.
				narrowWidth := hide[0] + hide[2] + 44 + 4
				for _, id := range all {
					narrowWidth += node("wide", id).Bounds[2]
				}
				look.SetSidebarWidth(w, max(300, narrowWidth))
				app.After(700*time.Millisecond, func() {
					check("narrow", all)
					capture("trailing-narrow-light")
					look.SetSidebarWidth(w, 360)
					app.After(700*time.Millisecond, func() {
						check("wide again", all)
						if skip = postBlocked(app); skip == "" {
							sash := sashOf(w)
							b := sash.GetBounds()
							p := w.Unwrap().ToDisplay(b.X+b.Width/2, b.Y+b.Height/2)
							post := func(typ int32, x int32) bool {
								ok := postMouse(app, typ, x, p.Y)
								for range 5 {
									for d.ReadAndDispatch() {
									}
									time.Sleep(20 * time.Millisecond)
								}
								return ok
							}
							ok := post(swt.MouseMove, p.X) && post(swt.MouseDown, p.X)
							for i := int32(1); ok && i <= 6; i++ {
								ok = post(swt.MouseMove, p.X+10*i)
							}
							ok = ok && post(swt.MouseUp, p.X+60)
							if !ok {
								skip = "the mouse events could not be posted"
							} else {
								check("sash drag", all)
								capture("trailing-sash-light")
							}
						}
						look.SetSidebarVisible(w, false)
						app.After(700*time.Millisecond, func() {
							hide := node("hidden", "trail-hide")
							if !hide.Visible || hide.Bounds[0] < 0 || hide.Bounds[0] > 160 {
								fail("hidden: Hide is not at the leading edge: %v", hide.Bounds)
							}
							previous := hide
							for _, id := range all {
								n := node("hidden", id)
								if n.Visible && n.Bounds[0] < previous.Bounds[0]+previous.Bounds[2] {
									fail("hidden: %s at %v crosses the previous item %v", id, n.Bounds, previous.Bounds)
								}
								previous = n
							}
							capture("trailing-hidden-light")
							look.SetSidebarVisible(w, true)
							app.After(700*time.Millisecond, func() {
								check("shown", all)
								app.SetAppearance(gowt.AppearanceDark)
								app.After(500*time.Millisecond, func() {
									check("dark", all)
									capture("trailing-wide-dark")
									app.SetAppearance(gowt.AppearanceLight)
									app.After(500*time.Millisecond, func() {
										check("light", all)
										capture("trailing-wide-light-restored")
										app.SetAppearance(gowt.AppearanceSystem)
										w.Close()
									})
								})
							})
						})
					})
				})
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range errs {
		t.Error(e)
	}
	if skip != "" {
		t.Logf("real sash drag skipped: %s", skip)
	}
}
