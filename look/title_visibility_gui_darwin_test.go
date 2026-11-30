package look_test

import (
	"os"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/cocoa"
	"github.com/haiodo/gowt/look"
)

// SetTitleVisible changes only NSWindow.titleVisibility. The native and SWT title strings survive live
// dirty-like updates, full-size content, a toolbar, window dragging and pane visibility changes.
func TestTitleVisible(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("Document")
			var sidebar, content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&sidebar), gowt.Label("side")),
				gowt.VBox(gowt.Ref(&content), gowt.Label("content")))
			look.SetFullSizeContent(w, true)
			look.SetSidebar(w, sidebar, content, 220)
			info := look.ToolbarItem{Title: "Info", Symbol: "info.circle", OnClick: func() {}}
			look.SetToolbar(w, info)
			look.DragsWindow(content)
			look.SetTitleVisible(w, false)
			w.Show()
			app.After(250*time.Millisecond, func() {
				native := cocoa.Msg(w.Unwrap().View.Id, "window")
				visibility := func() int { return int(cocoa.Msg(native, "titleVisibility")) }
				checkTitle := func(want string) {
					if got := w.Unwrap().GetText(); got != want {
						t.Errorf("SWT title %q, want %q", got, want)
					}
					ns := cocoa.NewNSStringOverload1(int64(cocoa.Msg(native, "title")))
					if got := ns.GetString(); got != want {
						t.Errorf("native title %q, want %q", got, want)
					}
				}
				checkNative := func(stage, title string, hidden bool) {
					found, actual := nativeTitleHidden(w, title)
					if !found || actual != hidden {
						t.Errorf("%s: native title hidden %v, found %v; want hidden %v", stage, actual, found, hidden)
					}
				}
				if got := visibility(); got != 1 {
					t.Errorf("titleVisibility %d, want hidden", got)
				}
				checkTitle("Document")
				checkNative("initial", "Document", true)
				w.SetTitle("Document *")
				app.Flush()
				if got := visibility(); got != 1 {
					t.Errorf("dirty title update changed titleVisibility: %d", got)
				}
				checkTitle("Document *")
				checkNative("dirty update", "Document *", true)
				look.SetToolbar(w, info)
				app.Flush()
				checkNative("toolbar rebuilt", "Document *", true)
				look.SetSidebarVisible(w, false)
				look.SetSidebarVisible(w, true)
				w.SetSize(900, 600)
				app.Flush()
				if got := visibility(); got != 1 {
					t.Errorf("pane visibility/resize changed titleVisibility: %d", got)
				}
				app.SetAppearance(gowt.AppearanceLight)
				app.Flush()
				if got := visibility(); got != 1 {
					t.Errorf("light appearance changed titleVisibility: %d", got)
				}
				app.SetAppearance(gowt.AppearanceDark)
				app.Flush()
				if got := visibility(); got != 1 {
					t.Errorf("dark appearance changed titleVisibility: %d", got)
				}
				checkNative("dark", "Document *", true)
				look.SetTitleVisible(w, true)
				w.Unwrap().Layout()
				app.Flush()
				if got := visibility(); got != 0 {
					t.Errorf("titleVisibility %d, want visible", got)
				}
				checkTitle("Document *")
				checkNative("restored", "Document *", false)
				w.Close()
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func nativeTitleHidden(w *gowt.Window, title string) (found, hidden bool) {
	win := cocoa.Msg(w.Unwrap().View.Id, "window")
	root := cocoa.Msg(cocoa.Msg(win, "contentView"), "superview")
	var walk func(int64)
	walk = func(v int64) {
		if found {
			return
		}
		if cocoa.Msg(v, "respondsToSelector:", cocoa.OSSel_stringValue) != 0 {
			text := cocoa.NewNSStringOverload1(int64(cocoa.Msg(v, "stringValue")))
			if text.GetString() == title {
				found = true
				hidden = cocoa.NewNSViewOverload1(v).IsHiddenOrHasHiddenAncestor()
				return
			}
		}
		views := cocoa.NewNSViewOverload1(v).Subviews()
		for i := int64(0); i < views.Count(); i++ {
			walk(views.ObjectAtIndex(i).Id)
		}
	}
	walk(root)
	return found, hidden
}
