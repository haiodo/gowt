package look_test

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/shot"
	"github.com/haiodo/gowt/internal/win32"
	"github.com/haiodo/gowt/look"
)

func TestWindowsSidebarCardFrame(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	t.Run("light", func(t *testing.T) { checkWindowsSidebarCardFrame(t, gowt.AppearanceLight) })
	t.Run("dark", func(t *testing.T) { checkWindowsSidebarCardFrame(t, gowt.AppearanceDark) })
}

func checkWindowsSidebarCardFrame(t *testing.T, mode gowt.Appearance) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sidebar.png")
	var frame shot.Frame
	var origin win32.POINT
	var left, top, width, height, header, listBottom int
	actions := []struct {
		id   string
		rect image.Rectangle
	}{{id: "activity"}, {id: "commands"}}
	var runErr, shotErr error
	onMain(func() {
		runErr = gowt.Run(func(app *gowt.App) {
			app.SetAppearance(mode)
			w := app.Window("Sidebar card")
			w.SetSize(720, 480)
			w.Unwrap().SetLocation(100, 80)
			var sidebar, content *gowt.Panel
			var list *gowt.ListView
			w.Add(
				gowt.VBox(gowt.Ref(&sidebar), gowt.Padding(0),
					gowt.Split(gowt.Vertical(), gowt.Divider(), gowt.Grow(),
						gowt.List([]string{"Overview"}, gowt.Ref(&list), gowt.NoBorder()),
						gowt.Tree(gowt.NoBorder()))),
				gowt.VBox(gowt.Ref(&content), gowt.Label("Content")))
			look.SetSidebar(w, sidebar, content, 300)
			look.SetToolbar(w,
				look.ToolbarItem{Title: "Sidebar", Symbol: "sidebar.left", Sidebar: true, OnClick: func() {}},
				look.ToolbarItem{Title: "Show Activity", ID: "activity", Symbol: "eye", SidebarTrailing: true, Small: true},
				look.ToolbarItem{Title: "Commands", ID: "commands", Symbol: "command", SidebarTrailing: true, Small: true})
			w.Show()
			app.After(350*time.Millisecond, func() {
				defer w.Close()
				sb := sidebar.Unwrap().GetBoundsInPixels()
				left, top, width, height = int(sb.X), int(sb.Y), int(sb.Width), int(sb.Height)
				listPos := win32.POINT{}
				win32.OSClientToScreen(w.Unwrap().Handle, &origin)
				win32.OSClientToScreen(list.Unwrap().Handle, &listPos)
				header = int(listPos.Y-origin.Y) - top
				listBottom = header + int(list.Unwrap().GetBoundsInPixels().Height)
				for i := range actions {
					if c := fallbackControl(w, actions[i].id); c != nil && c.IsVisible() {
						var p win32.POINT
						win32.OSClientToScreen(c.Handle, &p)
						size := c.GetBoundsInPixels()
						actions[i].rect = image.Rect(int(p.X), int(p.Y), int(p.X+size.Width), int(p.Y+size.Height))
					}
				}
				frame, shotErr = shot.Capture(w.Unwrap().Handle, path)
			})
		})
	})
	if runErr != nil || shotErr != nil {
		t.Fatalf("run: %v, capture: %v", runErr, shotErr)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	left += int(origin.X) - int(frame.X)
	top += int(origin.Y) - int(frame.Y)
	at := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(left+x, top+y)).(color.NRGBA)
	}
	fill := at(width/2, listBottom-24)
	for _, sample := range []struct {
		name string
		x, y int
	}{
		{"top stroke", width / 2, 0}, {"header left stroke", 0, header * 3 / 4},
		{"header right stroke", width - 1, header * 3 / 4}, {"bottom stroke", width / 2, height - 1},
	} {
		got := at(sample.x, sample.y)
		if delta := int(fill.R) - int(got.R); delta > -12 && delta < 12 {
			t.Errorf("%s at %d,%d = %v, want a border against %v", sample.name, sample.x, sample.y, got, fill)
		}
	}
	if gutter := at(4, listBottom-24); gutter != fill {
		t.Errorf("sidebar gutter = %v, list interior = %v", gutter, fill)
	}
	if corner, arc := at(1, 1), at(8, 3); corner == arc {
		t.Errorf("top corner and its arc are both %v", corner)
	}
	if mode != gowt.AppearanceDark {
		return
	}
	for _, action := range actions {
		r := action.rect.Sub(image.Pt(int(frame.X), int(frame.Y))).Intersect(img.Bounds())
		bright := 0
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				if min(p.R, p.G, p.B) >= 160 {
					bright++
				}
			}
		}
		if fill.R > 64 || bright < 6 {
			t.Errorf("%s has %d bright pixels on sidebar fill %v", action.id, bright, fill)
		}
	}
}
