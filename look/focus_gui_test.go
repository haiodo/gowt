package look_test

import (
	"testing"
	"time"

	"github.com/haiodo/gowt"
)

func waitForRealFocus(t *testing.T, app *gowt.App, w *gowt.Window, control interface{ IsFocusControl() bool }, focus func() bool, then func()) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var check func()
	check = func() {
		ready, state := nativeFocusReady(w.Unwrap())
		if ready && control.IsFocusControl() {
			then()
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("keyboard focus not established: %s focus=%v", state, control.IsFocusControl())
			w.Close()
			return
		}
		w.Unwrap().ForceActive()
		focus()
		app.After(20*time.Millisecond, check)
	}
	check()
}
