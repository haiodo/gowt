package look_test

import (
	"os"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/look"
	"github.com/haiodo/gowt/swt"
)

// The inspector content can join full-height central content at the client top. Its flag and a hidden
// native edge line survive toolbar rebuilds, visibility, resizing and a sash drag; off restores the strip.
func TestInspectorContentFullHeight(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("inspector full-height content")
			var content, inspector *gowt.Panel
			var field *gowt.LabelView
			w.Add(gowt.VBox(gowt.Ref(&content), gowt.Label("content")),
				gowt.VBox(gowt.Ref(&inspector)))
			look.SetContentFullHeight(w, true)
			look.SetInspectorContentFullHeight(w, true) // before SetInspector
			look.SetInspectorEdgeLineVisible(w, false)  // before SetInspector
			look.SetInspector(w, content, inspector, 260)
			info := look.ToolbarItem{Title: "Info", ID: "info", Symbol: "info.circle", Inspector: true, OnClick: func() {}}
			look.SetToolbar(w, info)
			w.SetSize(900, 600)
			w.Show()
			app.After(250*time.Millisecond, func() {
				top := look.TitleToolbarHeight(w)
				if top <= 0 {
					t.Errorf("native title/toolbar height %d, want a positive value", top)
					w.Close()
					return
				}
				inspector.Add(gowt.Spacer(gowt.Size(0, top)),
					gowt.Label("Inspector field", gowt.Ref(&field)))
				app.Flush()
				checkField := func(stage string) {
					current := look.TitleToolbarHeight(w)
					if got := int(field.Unwrap().GetBounds().Y); got < current {
						t.Errorf("%s: inspector field y %d, want at least title/toolbar height %d", stage, got, current)
					}
				}
				check := func(stage string, inspectorY int, edgeVisible bool) {
					cb, ib := content.Unwrap().GetBounds(), inspector.Unwrap().GetBounds()
					if cb.Y != 0 || int(ib.Y) != inspectorY {
						t.Errorf("%s: content y %d, inspector y %d, want 0 and %d", stage, cb.Y, ib.Y, inspectorY)
					}
					visible, ok := inspectorEdgeLineVisible(inspector)
					if !ok || visible != edgeVisible {
						t.Errorf("%s: native inspector edge line visible %v, exists %v, want visible %v", stage, visible, ok, edgeVisible)
					}
				}
				check("enabled before SetInspector", 0, false)
				checkField("enabled before SetInspector")
				look.SetInspectorContentFullHeight(w, false)
				check("disabled", top, false)
				look.SetInspectorContentFullHeight(w, true)
				check("re-enabled", 0, false)
				look.SetInspectorVisible(w, false)
				if look.InspectorVisible(w) {
					t.Error("inspector stayed visible")
				}
				look.SetInspectorVisible(w, true)
				check("show after hide", 0, false)
				look.SetInspectorWidth(w, 300)
				if got := look.InspectorWidth(w); got != 300 {
					t.Errorf("programmatic inspector width %d, want 300", got)
				}
				check("inspector width changed", 0, false)
				look.SetToolbar(w, info)
				app.Flush()
				check("toolbar rebuilt", 0, false)
				checkField("toolbar rebuilt")
				w.SetSize(1000, 650)
				app.Flush()
				check("window resized", 0, false)
				checkField("window resized")
				if look.TitleToolbarHeight(w) <= 0 {
					t.Error("title/toolbar height unavailable after resize")
				}
				sash := sidebarSash(w)
				if sash == nil {
					t.Error("no inspector sash")
					w.Close()
					return
				}
				b := sash.GetBounds()
				send := func(typ int32) {
					e := swt.NewEvent()
					e.X, e.Y, e.Button = b.X-40, b.Y, 1
					sash.NotifyListeners(typ, e)
				}
				send(swt.MouseDown)
				send(swt.Selection)
				send(swt.MouseUp)
				if got := look.InspectorWidth(w); got != 340 {
					t.Errorf("inspector width after drag %d, want 340", got)
				}
				check("sash dragged", 0, false)
				app.SetAppearance(gowt.AppearanceLight)
				app.Flush()
				check("light", 0, false)
				checkField("light")
				app.SetAppearance(gowt.AppearanceDark)
				app.Flush()
				check("dark", 0, false)
				checkField("dark")
				look.SetInspectorEdgeLineVisible(w, true)
				check("edge line re-enabled", 0, true)
				checkField("edge line re-enabled")
				look.SetInspectorEdgeLineVisible(w, false)
				check("edge line hidden again", 0, false)
				checkField("edge line hidden again")
				w.Close()
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
