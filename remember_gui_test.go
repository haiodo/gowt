package gowt

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

const rememberWindowKey = "test.remember.window"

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
				var doc struct {
					Stores     map[string]json.RawMessage `json:"stores"`
					Remembered map[string]json.RawMessage `json:"remembered"`
				}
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
	var err error
	onMain(func() {
		err = Run(func(app *App) {
			app.Window("one", Remember("test.remember.dup"), Remember("test.remember.dup"))
		})
	})
	if err == nil || !strings.Contains(err.Error(), `"test.remember.dup"`) || !strings.Contains(err.Error(), "already remembered") {
		t.Fatalf("two windows with one key: %v", err)
	}
}

// TestRememberEmptyKey checks that a widget must be given a key, as a store must be given a name.
func TestRememberEmptyKey(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Remember with an empty key did not panic")
		}
	}()
	Remember("").(hook)(nil)
}
