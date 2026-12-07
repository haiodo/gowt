package gowt

import "testing"

// TestContextNearestAncestor reads values given at three levels of one tree: every widget sees the
// Provide nearest to it, a container sees its own value, and the value stays on the container when
// its children are cleared and built again.
func TestContextNearestAncestor(t *testing.T) {
	type settings struct{ name string }
	outer, middle, inner := &settings{"outer"}, &settings{"middle"}, &settings{"inner"}
	guiRun(t, func(app *App, w *Window) {
		var outerPanel *Panel
		var fromMiddle, fromInner *LabelView
		w.Add(VBox(Ref(&outerPanel), Provide(outer),
			VBox(Provide(middle),
				HBox(Label("middle", Ref(&fromMiddle))),
				VBox(Provide(inner), Label("inner", Ref(&fromInner))),
			),
		))
		if s, ok := Context[*settings](outerPanel); !ok || s != outer {
			t.Errorf("Context from the provided container = %v, %v; want %v, true", s, ok, outer)
		}
		if s, ok := Context[*settings](fromMiddle); !ok || s != middle {
			t.Errorf("Context below two Provides = %v, %v; want %v, true", s, ok, middle)
		}
		if s, ok := Context[*settings](fromInner); !ok || s != inner {
			t.Errorf("Context below three Provides = %v, %v; want %v, true", s, ok, inner)
		}
		if s, ok := Context[*settings](w); ok {
			t.Errorf("Context of the window above every Provide = %v, true; want no value", s)
		}
		outerPanel.Clear()
		var rebuilt *LabelView
		outerPanel.Add(Label("rebuilt", Ref(&rebuilt)))
		if s, ok := Context[*settings](rebuilt); !ok || s != outer {
			t.Errorf("Context after Clear and Add = %v, %v; want %v, true", s, ok, outer)
		}
	})
}

// TestContextNotFound reads a type no Provide gives and reads from a window that has no parent.
func TestContextNotFound(t *testing.T) {
	type settings struct{ name string }
	guiRun(t, func(app *App, w *Window) {
		var label *LabelView
		w.Add(VBox(Label("plain", Ref(&label))))
		if s, ok := Context[*settings](label); ok || s != nil {
			t.Errorf("Context without a Provide = %v, %v; want nil, false", s, ok)
		}
		if s, ok := Context[settings](w); ok || s != (settings{}) {
			t.Errorf("Context of a parentless window = %v, %v; want zero, false", s, ok)
		}
	})
}
