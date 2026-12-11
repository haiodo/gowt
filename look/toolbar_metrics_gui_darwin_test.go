package look_test

import (
	"os"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/look"
)

// ToolbarItemWidth reads live AppKit frames by ID: unavailable items are zero, a shown item is
// measurable after layout, and rebuilding the toolbar replaces the measurement instead of caching it.
func TestToolbarItemWidth(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("toolbar metrics")
			var sidebar, content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&sidebar), gowt.Label("side")),
				gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetSidebar(w, sidebar, content, 220)
			if got := look.ToolbarItemWidth(w, "metrics"); got != 0 {
				t.Errorf("width before the item exists %d, want 0", got)
			}
			item := look.ToolbarItem{Title: "Measure", ID: "metrics", Symbol: "eye", Sidebar: true, OnClick: func() {}}
			if look.SetToolbar(w, item) != look.ToolbarNative {
				t.Error("no native toolbar")
				w.Close()
				return
			}
			w.Show()
			app.After(250*time.Millisecond, func() {
				if got := look.ToolbarItemWidth(w, "metrics"); got <= 0 {
					t.Errorf("metrics width after native layout %d, want positive", got)
				}
				if got := look.ToolbarItemWidth(w, "missing"); got != 0 {
					t.Errorf("missing item width %d, want 0", got)
				}
				w.SetSize(800, 500)
				app.Flush()
				if got := look.ToolbarItemWidth(w, "metrics"); got <= 0 {
					t.Errorf("metrics width after resize %d, want positive", got)
				}
				replacement := look.ToolbarItem{Title: "Replacement", ID: "replacement", Symbol: "plus", Sidebar: true, OnClick: func() {}}
				look.SetToolbar(w, replacement)
				app.After(100*time.Millisecond, func() {
					if got := look.ToolbarItemWidth(w, "metrics"); got != 0 {
						t.Errorf("removed item width %d, want 0", got)
					}
					if got := look.ToolbarItemWidth(w, "replacement"); got <= 0 {
						t.Errorf("replacement width %d, want positive", got)
					}
					app.SetAppearance(gowt.AppearanceLight)
					if got := look.ToolbarItemWidth(w, "replacement"); got <= 0 {
						t.Errorf("replacement width after theme change %d, want positive", got)
					}
					w.Close()
				})
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
