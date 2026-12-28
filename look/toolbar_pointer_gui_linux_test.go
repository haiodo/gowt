package look_test

import (
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/qatree"
	"github.com/haiodo/gowt/internal/shot"
	"github.com/haiodo/gowt/look"
	"github.com/haiodo/gowt/swt"
)

func TestToolbarPointerOverPanes(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	if os.Getenv("DISPLAY") == "" {
		t.Skip("xdotool needs an X display")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is required")
	}
	screenshot := filepath.Join(t.TempDir(), "toolbar.png")
	onMain(func() {
		err := gowt.Run(func(app *gowt.App) {
			app.SetAppearance(gowt.AppearanceLight)
			w := app.Window("Toolbar pointer")
			var side, content, bottom, inspector *gowt.Panel
			w.Add(
				gowt.VBox(gowt.Ref(&side), gowt.List([]string{"Sidebar"}, gowt.Grow())),
				gowt.VBox(gowt.Ref(&content), gowt.Background(gowt.RGB{R: 32, G: 48, B: 64}),
					gowt.HBox(gowt.GrowX(), gowt.Label("Card header")), gowt.Canvas(nil, gowt.Grow())),
				gowt.VBox(gowt.Ref(&bottom), gowt.Label("Bottom panel")),
				gowt.VBox(gowt.Ref(&inspector), gowt.Text(gowt.GrowX())))
			look.SetTitleVisible(w, false)
			look.SetSidebar(w, side, content, 160)
			look.SetSidebarFullHeight(w, true)
			look.SetContentFullHeight(w, true)
			look.SetBottomPanel(w, content, bottom, 100)
			look.SetBottomPanelVisible(w, false)
			look.SetInspector(w, content, inspector, 160)
			look.SetInspectorContentFullHeight(w, true)
			clicks := map[string]int{}
			items := []look.ToolbarItem{
				{Title: "Sidebar", ID: "side", Sidebar: true, Symbol: "sidebar.left", OnClick: func() { clicks["side"]++ }},
				{Space: true},
				{Title: "Zoom out", ID: "zoom", Symbol: "minus", OnClick: func() { clicks["zoom"]++ }},
				{Title: "Inspector", ID: "inspector", Inspector: true, Symbol: "sidebar.right", OnClick: func() { clicks["inspector"]++ }},
			}
			look.SetToolbar(w, items...)
			w.SetSize(900, 600)
			w.Show()
			d := app.Unwrap()
			settle := func() {
				for range 5 {
					for d.ReadAndDispatch() {
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
			click := func(step, id string) {
				nodes, err := qatree.Find(d, qatree.Selector{ID: id})
				if err != nil || len(nodes) != 1 || !nodes[0].Visible || nodes[0].Bounds[2] <= 0 {
					t.Errorf("%s: %s: %v, %v", step, id, nodes, err)
					return
				}
				b := nodes[0].Bounds
				p := w.Unwrap().ToDisplay(int32(b[0]+b[2]/2), int32(b[1]+b[3]/2))
				want := clicks[id] + 1
				if !postMouse(app, swt.MouseMove, p.X, p.Y) || !postMouse(app, swt.MouseDown, p.X, p.Y) || !postMouse(app, swt.MouseUp, p.X, p.Y) {
					t.Errorf("%s: could not post pointer input for %s", step, id)
					return
				}
				settle()
				if got := clicks[id]; got != want {
					t.Errorf("%s: %s got %d clicks, want %d", step, id, got, want)
				}
			}
			app.After(300*time.Millisecond, func() {
				defer w.Close()
				defer app.SetAppearance(gowt.AppearanceSystem)
				checkToolbarPillBackground(t, w, screenshot)
				click("opened", "zoom")
				click("opened", "side")
				click("opened", "inspector")
				w.SetSize(1000, 650)
				look.SetSidebarVisible(w, false)
				look.SetInspectorVisible(w, false)
				settle()
				click("panes hidden", "zoom")
				click("panes hidden", "inspector")
				look.SetSidebarVisible(w, true)
				look.SetInspectorVisible(w, true)
				look.SetToolbar(w, items...)
				settle()
				click("rebuilt", "zoom")
				click("rebuilt", "side")
				click("rebuilt", "inspector")
				app.SetAppearance(gowt.AppearanceDark)
				settle()
				checkToolbarPillBackground(t, w, screenshot)
			})
		})
		if err != nil {
			t.Error(err)
		}
	})
}

func checkToolbarPillBackground(t *testing.T, w *gowt.Window, path string) {
	t.Helper()
	shell := w.Unwrap()
	nodes, err := qatree.Find(shell.GetDisplay(), qatree.Selector{ID: "side"})
	if err != nil || len(nodes) != 1 || !nodes[0].Visible {
		t.Errorf("find sidebar pill: %v, %v", nodes, err)
		return
	}
	b := nodes[0].Bounds
	frame, err := shot.Capture(shell.Handle, path)
	if err != nil {
		t.Error(err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		t.Error(err)
		return
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Error(err)
		return
	}
	scale := float64(img.Bounds().Dx()) / frame.W
	sample := func(x int) [4]uint32 {
		p := shell.ToDisplay(int32(x), int32(b[1]+3))
		r, g, blue, a := img.At(int((float64(p.X)-frame.X)*scale), int((float64(p.Y)-frame.Y)*scale)).RGBA()
		return [4]uint32{r, g, blue, a}
	}
	if button, row := sample(b[0]+3), sample(b[0]+b[2]+3); button != row || button[3] == 0 {
		t.Errorf("sidebar pill corner is %v, row background is %v", button, row)
	}
}
