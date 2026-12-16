package gowt

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

const rememberWindowKey = "test.remember.window"

// rememberDoc is the parts of a snapshot a test reads.
type rememberDoc struct {
	Stores     map[string]json.RawMessage `json:"stores"`
	Remembered map[string]json.RawMessage `json:"remembered"`
}

// rememberJSON builds a snapshot document with one remembered state, as Snapshot writes it.
func rememberJSON(key string, v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	doc, err := json.Marshal(map[string]map[string]json.RawMessage{"remembered": {key: b}})
	if err != nil {
		panic(err)
	}
	return doc
}

// TestRememberWindow takes a snapshot of a window and its focus, builds another window with the same
// key, restores and checks the place, the size and the focus it came back to.
func TestRememberWindow(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	theme := declare(t, "test.remember.theme", "light")
	var (
		runErr   error
		snapData []byte
		want     windowState
		hasFocus bool
	)
	onMain(func() {
		runErr = Run(func(app *App) {
			theme.Set("dark")
			var editor *TextView
			w1 := app.Window("remember", Remember(rememberWindowKey))
			w1.Add(Text(ID("editor"), Focused(), Ref(&editor)))
			w1.Show()
			app.After(300*time.Millisecond, func() {
				w1.SetSize(620, 460)
				w1.Unwrap().SetLocation(120, 90)
				data, err := Snapshot()
				if err != nil {
					t.Errorf("Snapshot: %v", err)
					w1.Close()
					return
				}
				snapData = data
				var doc rememberDoc
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Errorf("snapshot is not a JSON object: %v in %q", err, data)
					w1.Close()
					return
				}
				if got := string(doc.Stores["test.remember.theme"]); got != `"dark"` {
					t.Errorf("theme in the snapshot: %q", got)
				}
				if err := json.Unmarshal(doc.Remembered[rememberWindowKey], &want); err != nil {
					t.Errorf("window in the snapshot: %v in %q", err, doc.Remembered[rememberWindowKey])
				}
				if want.Width != 620 || want.Height != 460 {
					t.Errorf("window size in the snapshot: %dx%d, want 620x460", want.Width, want.Height)
				}
				hasFocus = want.Focus == "editor"
				if !hasFocus {
					t.Logf("the window had no focus at snapshot time: %q", want.Focus)
				}

				w1.Close()
				var editor2 *TextView
				w2 := app.Window("remember again", Remember(rememberWindowKey))
				w2.Add(Text(ID("other")), Text(ID("editor"), Ref(&editor2)))
				w2.SetSize(320, 240)
				if err := Restore(snapData); err != nil {
					t.Errorf("Restore: %v", err)
				}
				w2.Show()
				app.After(300*time.Millisecond, func() {
					b := w2.Unwrap().GetBounds()
					if int(b.X) != want.X || int(b.Y) != want.Y || int(b.Width) != want.Width || int(b.Height) != want.Height {
						t.Errorf("restored bounds %d,%d %dx%d, want %d,%d %dx%d",
							b.X, b.Y, b.Width, b.Height, want.X, want.Y, want.Width, want.Height)
					}
					if hasFocus && app.display.GetActiveShell() == w2.Unwrap() {
						if got := app.display.GetFocusControl(); got != editor2.control() {
							t.Errorf("focus on %s after Restore, want the editor", nameOf(got))
						}
					}

					err := Restore([]byte(`{"remembered":{"test.remember.gone":{}}}`))
					if err == nil || !strings.Contains(err.Error(), "test.remember.gone") {
						t.Errorf("restoring a missing window key: %v", err)
					}

					ghost, _ := json.Marshal(windowState{X: want.X, Y: want.Y, Width: want.Width, Height: want.Height, Focus: "ghost"})
					err = Restore([]byte(`{"remembered":{"` + rememberWindowKey + `":` + string(ghost) + `}}`))
					if err == nil || !strings.Contains(err.Error(), `no control with ID "ghost"`) {
						t.Errorf("restoring a window whose focus control is gone: %v", err)
					}
					w2.Close()
				})
			})
		})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
}

// TestRememberDuplicateKey checks that two widgets cannot share one key, as two stores cannot share
// one name.
func TestRememberDuplicateKey(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var errs []error
	onMain(func() {
		if err := Run(func(app *App) {
			app.OnError(func(e error) { errs = append(errs, e) })
			app.Window("one", Remember("test.remember.dup"), Remember("test.remember.dup"))
			app.Quit()
		}); err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `"test.remember.dup"`) || !strings.Contains(errs[0].Error(), "already remembered") {
		t.Fatalf("two windows with one key: %v", errs)
	}
}

// TestRememberTabs takes a snapshot of a Tabs with the third tab selected, builds another folder
// with the same key, restores and checks the selection it came back to.
func TestRememberTabs(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	const key = "test.remember.tabs"
	var (
		runErr   error
		snapData []byte
		want     tabsState
	)
	onMain(func() {
		runErr = Run(func(app *App) {
			var tabs *TabsView
			w1 := app.Window("remember tabs")
			w1.SetSize(320, 240)
			w1.Add(Tabs(Remember(key), Ref(&tabs), Tab("one"), Tab("two"), Tab("three")))
			w1.Show()
			app.After(300*time.Millisecond, func() {
				tabs.Select(2)
				data, err := Snapshot()
				if err != nil {
					t.Errorf("Snapshot: %v", err)
					w1.Close()
					return
				}
				snapData = data
				var doc rememberDoc
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Errorf("snapshot is not a JSON object: %v in %q", err, data)
					w1.Close()
					return
				}
				if err := json.Unmarshal(doc.Remembered[key], &want); err != nil {
					t.Errorf("tabs in the snapshot: %v in %q", err, doc.Remembered[key])
				}
				if want.Index != 2 {
					t.Errorf("selected tab in the snapshot: %d, want 2", want.Index)
				}

				w1.Close()
				var tabs2 *TabsView
				w2 := app.Window("remember tabs again")
				w2.SetSize(320, 240)
				w2.Add(Tabs(Remember(key), Ref(&tabs2), Tab("one"), Tab("two"), Tab("three"), Tab("four")))
				if err := Restore(snapData); err != nil {
					t.Errorf("Restore: %v", err)
				}
				w2.Show()
				app.After(300*time.Millisecond, func() {
					if got := tabs2.Index(); got != want.Index {
						t.Errorf("selected tab after Restore: %d, want %d", got, want.Index)
					}

					err := Restore(rememberJSON(key, tabsState{Index: 7}))
					if err == nil || !strings.Contains(err.Error(), "no tab with index 7") {
						t.Errorf("restoring a tab index the folder does not have: %v", err)
					}
					if got := tabs2.Index(); got != want.Index {
						t.Errorf("selected tab after a failed Restore: %d, want %d", got, want.Index)
					}
					w2.Close()
				})
			})
		})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
}

// TestRememberTree takes a snapshot of a Tree with two nodes open, builds the same tree in another
// window with the same key, restores and checks the open nodes it came back to, then restores a path
// the tree does not have and checks that the other still opens.
func TestRememberTree(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	const key = "test.remember.tree"
	build := func(t *TreeView) {
		a := t.Node("a")
		a.Node("group").Node("leaf")
		a.Node("other")
		t.Node("b").Node("leaf")
	}
	var (
		runErr   error
		snapData []byte
		want     treeState
		tree2    *TreeView
	)
	onMain(func() {
		runErr = Run(func(app *App) {
			var tree *TreeView
			w1 := app.Window("remember tree")
			w1.SetSize(360, 320)
			w1.Add(Tree(Grow(), Remember(key), Ref(&tree), Init(build)))
			w1.Show()
			step := 300 * time.Millisecond
			app.After(step, func() {
				roots := tree.Roots()
				roots[0].SetExpanded(true)
				roots[0].Children()[0].SetExpanded(true)
				data, err := Snapshot()
				if err != nil {
					t.Errorf("Snapshot: %v", err)
					w1.Close()
					return
				}
				snapData = data
				var doc rememberDoc
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Errorf("snapshot is not a JSON object: %v in %q", err, data)
					w1.Close()
					return
				}
				if err := json.Unmarshal(doc.Remembered[key], &want); err != nil {
					t.Errorf("tree in the snapshot: %v in %q", err, doc.Remembered[key])
				}
				if len(want.Expanded) != 2 || strings.Join(want.Expanded[0], "/") != "a" || strings.Join(want.Expanded[1], "/") != "a/group" {
					t.Errorf("expanded nodes in the snapshot: %q, want [\"a\" \"a/group\"]", want.Expanded)
				}

				w1.Close()
				w2 := app.Window("remember tree again")
				w2.SetSize(360, 320)
				w2.Add(Tree(Grow(), Remember(key), Ref(&tree2), Init(build)))
				if err := Restore(snapData); err != nil {
					t.Errorf("Restore: %v", err)
				}
				w2.Show()
				app.After(step, func() {
					roots := tree2.Roots()
					if !roots[0].Expanded() {
						t.Errorf("node a is closed after Restore")
					}
					if !roots[0].Children()[0].Expanded() {
						t.Errorf("node a/group is closed after Restore")
					}
					if roots[1].Expanded() {
						t.Errorf("node b is open after Restore, it was closed in the snapshot")
					}

					err := Restore(rememberJSON(key, treeState{Expanded: [][]string{{"b"}, {"a", "ghost"}}}))
					if err == nil || !strings.Contains(err.Error(), `no node "a/ghost"`) {
						t.Errorf("restoring a path the tree does not have: %v", err)
					}
					app.After(step, func() {
						if !tree2.Roots()[1].Expanded() {
							t.Errorf("node b is closed after a Restore that reported another path")
						}
						w2.Close()
					})
				})
			})
		})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
}

// TestRememberScroll takes a snapshot of a Scroll scrolled 50 points down, builds the same content
// in another window with the same key, restores and checks the origin after the next turn.
func TestRememberScroll(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	const key = "test.remember.scroll"
	var (
		runErr   error
		snapData []byte
		want     scrollState
	)
	onMain(func() {
		runErr = Run(func(app *App) {
			var scroll *ScrollView
			w1 := app.Window("remember scroll")
			w1.SetSize(240, 160)
			w1.Add(Scroll(Grow(), Remember(key), Ref(&scroll), Label("tall", Size(600, 3000))))
			w1.Show()
			app.After(300*time.Millisecond, func() {
				scroll.SetOrigin(0, 50)
				data, err := Snapshot()
				if err != nil {
					t.Errorf("Snapshot: %v", err)
					w1.Close()
					return
				}
				snapData = data
				var doc rememberDoc
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Errorf("snapshot is not a JSON object: %v in %q", err, data)
					w1.Close()
					return
				}
				if err := json.Unmarshal(doc.Remembered[key], &want); err != nil {
					t.Errorf("scroll in the snapshot: %v in %q", err, doc.Remembered[key])
				}
				if want.Y != 50 {
					t.Errorf("scroll origin in the snapshot: %d,%d, want 0,50", want.X, want.Y)
				}

				w1.Close()
				var scroll2 *ScrollView
				w2 := app.Window("remember scroll again")
				w2.SetSize(240, 160)
				w2.Add(Scroll(Grow(), Remember(key), Ref(&scroll2), Label("tall", Size(600, 3000))))
				if err := Restore(snapData); err != nil {
					t.Errorf("Restore: %v", err)
				}
				w2.Show()
				app.After(300*time.Millisecond, func() {
					x, y := scroll2.Origin()
					if x != want.X || y != want.Y {
						t.Errorf("origin after Restore: %d,%d, want %d,%d", x, y, want.X, want.Y)
					}
					w2.Close()
				})
			})
		})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
}

// TestRememberEmptyKey checks that a widget must be given a key, as a store must be given a name.
func TestRememberEmptyKey(t *testing.T) {
	if err := Remember("").(hook)(nil); err == nil || !strings.Contains(err.Error(), "needs a key") {
		t.Errorf("Remember with an empty key: %v", err)
	}
}
