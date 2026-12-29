package look_test

import (
	"fmt"
	"image"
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

// toolbarGlyphRight finds the right edge in window points of the ink drawn inside the toolbar
// item viewer whose frame is b, scanning left of cardRight so the card edge and the page beside
// it are not taken for ink. ok is false when the viewer shows no ink at all.
func toolbarGlyphRight(img image.Image, b [4]int, cardRight, scale float64) (float64, bool) {
	tb := img.Bounds()
	px := func(v float64) int { return int(v * scale) }
	x0 := px(float64(b[0]) + float64(b[2])*0.06)
	x1 := min(px(float64(b[0]+b[2])-4), px(cardRight-4))
	y0 := px(float64(b[1]) + float64(b[3])*0.25)
	y1 := px(float64(b[1]) + float64(b[3])*0.75)
	right := -1
	for y := y0; y < y1; y++ {
		if y < tb.Min.Y || y >= tb.Max.Y {
			continue
		}
		rr, rg, rb, _ := img.At(x0, y).RGBA()
		for x := x0 + 1; x <= x1; x++ {
			if x < tb.Min.X || x >= tb.Max.X {
				continue
			}
			r, g, bl, _ := img.At(x, y).RGBA()
			d := absInt(int(r>>8)-int(rr>>8)) + absInt(int(g>>8)-int(rg>>8)) + absInt(int(bl>>8)-int(rb>>8))
			if d > 60 && x > right {
				right = x
			}
		}
	}
	if right < 0 {
		return 0, false
	}
	return float64(right+1) / scale, true
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestToolbarTrailingInset checks the native content and inspector zones with the cards of the
// app: the last icons move by the requested points from their native baseline, and the sidebar
// trailing item stays put. The zero value keeps the platform inset and negative values act as zero.
func TestToolbarTrailingInset(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var errs []string
	fail := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("Inset", gowt.Padding(0), gowt.Gap(0))
			var side, content, insp *gowt.Panel
			cardBG := gowt.Adaptive{Light: gowt.RGB{R: 246, G: 248, B: 250}, Dark: gowt.RGB{R: 23, G: 26, B: 32}}
			card := func(id string) gowt.Option {
				return gowt.HBox(gowt.Grow(), gowt.Padding(0), gowt.Gap(0),
					gowt.VBox(gowt.Size(gowt.Scaled(8), 0)),
					gowt.VBox(gowt.Grow(), gowt.ID(id), gowt.Background(cardBG)),
					gowt.VBox(gowt.Size(gowt.Scaled(8), 0)))
			}
			w.Add(
				gowt.VBox(gowt.ID("sidebar-pane"), gowt.Ref(&side), gowt.Background(cardBG), gowt.Padding(0), gowt.Gap(0)),
				gowt.VBox(gowt.ID("content-pane"), gowt.Ref(&content), gowt.Background(cardBG), gowt.Padding(0), gowt.Gap(0),
					gowt.VBox(gowt.Size(0, 4)), card("content-card"), gowt.VBox(gowt.Size(0, 8))),
				gowt.VBox(gowt.ID("inspector-pane"), gowt.Ref(&insp), gowt.Background(cardBG), gowt.Padding(0), gowt.Gap(0),
					gowt.VBox(gowt.Size(0, 4)), card("inspector-card"), gowt.VBox(gowt.Size(0, 8))),
			)
			look.SetSidebar(w, side, content, gowt.Scaled(240))
			look.SetSidebarFullHeight(w, true)
			look.SetContentFullHeight(w, true)
			look.SetInspector(w, content, insp, 260)
			look.SetInspectorContentFullHeight(w, true)
			clicks := map[string]int{}
			nop := func(id string) func() { return func() { clicks[id]++ } }
			items := []look.ToolbarItem{
				{Title: "Hide Sidebar", ID: "hide-sidebar", Symbol: "sidebar.left", Sidebar: true, SidebarLead: true, Small: true, OnClick: nop("hide-sidebar")},
				{Title: "New", ID: "new", Symbol: "plus", SidebarTrailing: true, Plain: true, Small: true, OnClick: nop("new")},
				{Space: true},
				{Title: "Zoom Out", ID: "zoom-out", Symbol: "minus.magnifyingglass", Small: true, OnClick: nop("zoom-out")},
				{Title: "Zoom In", ID: "zoom-in", Symbol: "plus.magnifyingglass", Small: true, OnClick: nop("zoom-in")},
				{Title: "Fit to Window", ID: "fit", Symbol: "arrow.up.left.and.arrow.down.right", Small: true, OnClick: nop("fit")},
				{Title: "Reset Zoom", ID: "reset", Symbol: "arrow.clockwise", Small: true, OnClick: nop("reset")},
				{Title: "Comment Mode", ID: "comment", Symbol: "text.bubble", Small: true, OnClick: nop("comment")},
				{Space: true, Inspector: true},
				{Title: "Goto Item", ID: "goto", Symbol: "magnifyingglass", Inspector: true, Small: true, OnClick: nop("goto")},
				{Title: "Hide Code", ID: "hide-code", Symbol: "rectangle.bottomthird.inset.filled", Inspector: true, Small: true, OnClick: nop("hide-code")},
				{Title: "Hide Inspector", ID: "hide-inspector", Symbol: "sidebar.right", Inspector: true, Small: true, OnClick: nop("hide-inspector")},
			}
			look.SetToolbar(w, items...)
			w.SetSize(1100, 700)
			w.Show()
			d := app.Unwrap()
			contentIDs := []string{"zoom-out", "zoom-in", "fit", "reset", "comment"}
			inspIDList := []string{"goto", "hide-code", "hide-inspector"}
			all := append(append([]string{"new"}, contentIDs...), inspIDList...)
			node := func(step, id string) qatree.Node {
				ns, ferr := qatree.Find(d, qatree.Selector{ID: id})
				if ferr != nil || len(ns) != 1 {
					fail("%s: find %s: %v, %d nodes", step, id, ferr, len(ns))
					return qatree.Node{}
				}
				return ns[0]
			}
			frames := func(step string, ids []string) map[string][4]int {
				out := map[string][4]int{}
				for _, id := range ids {
					out[id] = node(step, id).Bounds
				}
				return out
			}
			order := func(step string, ids []string) {
				previous := [4]int{}
				for i, id := range ids {
					n := node(step, id)
					b := n.Bounds
					if !n.Visible || b[2] <= 0 || b[3] <= 0 {
						fail("%s: %s is clipped or hidden at %v", step, id, b)
					}
					if i > 0 && b[0] < previous[0]+previous[2] {
						fail("%s: %s at %v overlaps the previous item %v", step, id, b, previous)
					}
					previous = b
				}
			}
			visible := func(step string, ids []string) {
				for _, id := range ids {
					if n := node(step, id); !n.Visible || n.Bounds[2] <= 0 || n.Bounds[3] <= 0 {
						fail("%s: %s is clipped or hidden at %v", step, id, n.Bounds)
					}
				}
			}
			baselineGaps := map[string]float64{}
			checkGap := func(step, cardID, lastID string, shift float64, shot string) {
				card := node(step, cardID)
				last := node(step, lastID)
				if !card.Visible || !last.Visible || last.Bounds[2] <= 0 {
					fail("%s: card %v or icon %s %v not visible", step, card.Bounds, lastID, last.Bounds)
					return
				}
				img, _ := capturePNG(t, w, shot)
				scale := float64(img.Bounds().Dx()) / float64(w.Unwrap().GetBounds().Width)
				right, ok := toolbarGlyphRight(img, last.Bounds, float64(card.Bounds[0]+card.Bounds[2]), scale)
				if !ok {
					fail("%s: no icon ink in %s bounds %v\n%s", step, lastID, last.Bounds, toolbarDump(w))
					return
				}
				gap := float64(card.Bounds[0]+card.Bounds[2]) - right
				if step == "default" {
					baselineGaps[lastID] = gap
				}
				want := baselineGaps[lastID] + shift
				if gap < want-1 || gap > want+1 {
					fail("%s: %s ends %.1f pt left of %s, want %.0f±1; icon %v card %v\n%s", step, lastID, gap, cardID, want, last.Bounds, card.Bounds, toolbarDump(w))
				}
			}
			edge := func(step string) {
				cp, cc := node(step, "content-pane"), node(step, "content-card")
				if got := (cp.Bounds[0] + cp.Bounds[2]) - (cc.Bounds[0] + cc.Bounds[2]); got != gowt.Scaled(8) {
					fail("%s: content card trailing margin %d, want %d", step, got, gowt.Scaled(8))
				}
				ip, ic := node(step, "inspector-pane"), node(step, "inspector-card")
				if ip.Visible && ip.Bounds[2] > 0 {
					if got := (ip.Bounds[0] + ip.Bounds[2]) - (ic.Bounds[0] + ic.Bounds[2]); got != gowt.Scaled(8) {
						fail("%s: inspector card trailing margin %d, want %d", step, got, gowt.Scaled(8))
					}
				}
			}
			shifted := func(step string, before map[string][4]int, shift int) {
				for _, id := range append(append([]string{}, contentIDs...), inspIDList...) {
					now := node(step, id).Bounds
					want := before[id]
					want[0] -= shift
					if absInt(now[0]-want[0]) > 1 {
						fail("%s: %s x %d, want %d (shift %d from %d)", step, id, now[0], want[0], shift, before[id][0])
					}
				}
				if now := node(step, "new").Bounds; now != before["new"] {
					fail("%s: sidebar trailing item moved from %v to %v", step, before["new"], now)
				}
			}
			var baseline map[string][4]int
			var initialWidth int32
			steps := []struct {
				wait time.Duration
				f    func()
			}{
				{900 * time.Millisecond, func() {
					initialWidth = w.Unwrap().GetBounds().Width
					order("default", append([]string{"hide-sidebar", "new"}, append(contentIDs, inspIDList...)...))
					edge("default")
					baseline = frames("default", all)
					checkGap("default", "content-card", "comment", 0, "trailing-inset-default-content.png")
					checkGap("default", "inspector-card", "hide-inspector", 0, "trailing-inset-default-inspector.png")
					look.SetToolbarTrailingInset(w, -5)
				}},
				{400 * time.Millisecond, func() {
					order("negative", append([]string{"new"}, contentIDs...))
					visible("negative", inspIDList)
					if got := frames("negative", all); !sameFrames(got, baseline) {
						fail("negative inset changed frames: got %v, default %v", got, baseline)
					}
					look.SetToolbarTrailingInset(w, 4)
				}},
				{700 * time.Millisecond, func() {
					order("wide", append([]string{"new"}, contentIDs...))
					order("wide inspector", inspIDList)
					edge("wide")
					shifted("wide", baseline, 4)
					checkGap("wide", "content-card", "comment", 4, "trailing-inset-wide-light.png")
					checkGap("wide", "inspector-card", "hide-inspector", 4, "trailing-inset-wide-inspector-light.png")
					for _, id := range []string{"comment", "hide-inspector"} {
						if e := qatree.Act(d, qatree.Selector{ID: id}, "click", nil); e != nil {
							fail("wide: click %s: %v", id, e)
						}
					}
					if clicks["comment"] != 1 || clicks["hide-inspector"] != 1 {
						fail("wide: clicks %v, want one comment and one hide-inspector", clicks)
					}
					// AppKit reserves title space at narrow widths, independently of the inset.
					look.SetTitleVisible(w, false)
					w.SetSize(900, 700)
				}},
				{700 * time.Millisecond, func() {
					order("narrow", append([]string{"new"}, contentIDs...))
					order("narrow inspector", inspIDList)
					visible("narrow", all)
					edge("narrow")
					comment := node("narrow", "comment").Bounds
					inspector := node("narrow", "inspector-pane").Bounds
					if comment[0]+comment[2] > inspector[0] {
						fail("narrow: comment %v crosses inspector %v\n%s", comment, inspector, toolbarDump(w))
					}
					checkGap("narrow", "content-card", "comment", 4, "trailing-inset-narrow-light.png")
					checkGap("narrow", "inspector-card", "hide-inspector", 4, "trailing-inset-narrow-inspector-light.png")
					w.SetSize(int(initialWidth), 700)
					look.SetTitleVisible(w, true)
					look.SetToolbar(w, items...)
				}},
				{700 * time.Millisecond, func() {
					order("rebuilt", append([]string{"new"}, contentIDs...))
					order("rebuilt inspector", inspIDList)
					visible("rebuilt", all)
					checkGap("rebuilt", "content-card", "comment", 4, "trailing-inset-rebuilt-light.png")
					checkGap("rebuilt", "inspector-card", "hide-inspector", 4, "trailing-inset-rebuilt-inspector-light.png")
					look.SetInspectorVisible(w, false)
				}},
				{700 * time.Millisecond, func() {
					order("hidden inspector content", append([]string{"new"}, append(contentIDs, inspIDList...)...))
					visible("hidden inspector", all)
					edge("hidden inspector")
					checkGap("hidden inspector", "content-card", "hide-inspector", 4, "trailing-inset-hidden-light.png")
					look.SetInspectorVisible(w, true)
				}},
				{700 * time.Millisecond, func() {
					order("shown inspector", append([]string{"new"}, contentIDs...))
					order("shown inspector zone", inspIDList)
					visible("shown inspector", all)
					checkGap("shown inspector", "content-card", "comment", 4, "trailing-inset-shown-content.png")
					checkGap("shown inspector", "inspector-card", "hide-inspector", 4, "trailing-inset-shown-inspector.png")
					look.SetSidebarVisible(w, false)
				}},
				{700 * time.Millisecond, func() {
					order("hidden sidebar content", contentIDs)
					order("hidden sidebar inspector", inspIDList)
					visible("hidden sidebar", append(append([]string{"new"}, contentIDs...), inspIDList...))
					checkGap("hidden sidebar", "content-card", "comment", 4, "trailing-inset-hidden-sidebar-content.png")
					checkGap("hidden sidebar", "inspector-card", "hide-inspector", 4, "trailing-inset-hidden-sidebar-inspector.png")
					look.SetSidebarVisible(w, true)
					app.SetAppearance(gowt.AppearanceDark)
				}},
				{800 * time.Millisecond, func() {
					order("dark", append([]string{"new"}, contentIDs...))
					order("dark inspector", inspIDList)
					visible("dark", all)
					checkGap("dark", "content-card", "comment", 4, "trailing-inset-wide-dark.png")
					checkGap("dark", "inspector-card", "hide-inspector", 4, "trailing-inset-wide-inspector-dark.png")
					app.SetAppearance(gowt.AppearanceLight)
				}},
				{600 * time.Millisecond, func() {
					checkGap("light restored", "content-card", "comment", 4, "trailing-inset-light-restored.png")
					checkGap("light restored", "inspector-card", "hide-inspector", 4, "trailing-inset-inspector-light-restored.png")
					look.SetToolbarTrailingInset(w, 0)
				}},
				{600 * time.Millisecond, func() {
					order("reset", append([]string{"new"}, contentIDs...))
					order("reset inspector", inspIDList)
					if got := frames("reset", all); !sameFrames(got, baseline) {
						fail("reset inset changed frames: got %v, default %v", got, baseline)
					}
					checkGap("reset", "content-card", "comment", 0, "trailing-inset-reset-content.png")
					checkGap("reset", "inspector-card", "hide-inspector", 0, "trailing-inset-reset-inspector.png")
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

func sameFrames(a, b map[string][4]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestNativeToolbarHeaderTintLifecycle(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("Toolbar tint lifecycle")
			var content, middle, header *gowt.Panel
			var card *gowt.SectionView
			w.Add(gowt.VBox(gowt.Grow(), gowt.Ref(&content), gowt.Section(gowt.Grow(), gowt.Ref(&card),
				gowt.VBox(gowt.Grow(), gowt.Ref(&middle),
					gowt.HBox(gowt.GrowX(), gowt.Ref(&header), gowt.Label("Document"))))))
			look.SetGlassTint(header, gowt.RGBA{R: 116, G: 133, B: 153, A: 51})
			layers := []*swt.Composite{header.Unwrap(), middle.Unwrap(), card.Unwrap()}
			baseline := make([]int, len(layers))
			for i, layer := range layers {
				baseline[i] = len(layer.GetListeners(swt.Paint))
			}
			headers := look.ToolbarHeaders{Content: header, ContentCard: card}
			look.SetToolbarHeaders(w, headers)
			look.SetToolbar(w, look.ToolbarItem{Title: "Action", Symbol: "plus"})
			w.SetSize(600, 400)
			w.Show()
			app.After(300*time.Millisecond, func() {
				check := func(extra int) {
					for i, layer := range layers {
						if got := len(layer.GetListeners(swt.Paint)); got != baseline[i]+extra {
							t.Errorf("layer %d: %d paint listeners, want %d", i, got, baseline[i]+extra)
						}
					}
				}
				check(1)
				look.SetToolbarHeaders(w, headers)
				check(1)
				before := header.Unwrap().GetSize().X
				w.SetSize(700, 500)
				if after := header.Unwrap().GetSize().X; after <= before {
					t.Errorf("header width after resize = %d, before = %d", after, before)
				}
				check(1)
				look.SetToolbarHeaders(w, look.ToolbarHeaders{})
				check(0)
				look.SetToolbarHeaders(w, headers)
				check(1)
				w.Close()
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
