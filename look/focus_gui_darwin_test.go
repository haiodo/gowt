package look_test

import (
	"fmt"

	"github.com/haiodo/gowt/internal/cocoa"
	"github.com/haiodo/gowt/swt"
)

func nativeFocusReady(w *swt.Shell) (bool, string) {
	active := cocoa.NSApplicationSharedApplication().IsActive()
	key := w.View.Window().IsKeyWindow()
	return active && key, fmt.Sprintf("active=%v key=%v", active, key)
}
