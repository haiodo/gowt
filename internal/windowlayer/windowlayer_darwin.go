package windowlayer

import (
	"github.com/haiodo/gowt/internal/cocoa"
	"github.com/haiodo/gowt/swt"
)

const key = "gowt.windowLayer"

type state struct {
	canvases int
	overlay  bool
}

func Init(shell *swt.Shell) {
	shell.SetDataKeyValue(key, &state{})
	cocoa.LayerBacked(shell.View.Id)
}

// A shared layer tree keeps gfx CALayers in NSView order beneath floating panes.
func update(shell *swt.Shell, s *state) {
	cocoa.SetLayerBacked(shell.View.Id, s.overlay || s.canvases == 0)
}

func AddCanvas(shell *swt.Shell) func() {
	s, ok := shell.GetDataKey(key).(*state)
	if !ok {
		return func() {}
	}
	s.canvases++
	update(shell, s)
	return func() {
		s.canvases--
		if !shell.IsDisposed() {
			update(shell, s)
		}
	}
}

func SetOverlay(shell *swt.Shell, on bool) {
	s, ok := shell.GetDataKey(key).(*state)
	if !ok {
		return
	}
	s.overlay = on
	update(shell, s)
}
