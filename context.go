package gowt

import (
	"reflect"

	"github.com/haiodo/gowt/swt"
)

// contextKey is the data key a widget keeps the values given to Provide under, one per type.
const contextKey = "gowt.context"

// Provide gives v to the widget being created and to its descendants, as Svelte's setContext:
// they read it with Context, and the Provide nearest to them wins. Give it as an option of the
// container whose subtree needs the value (a Window, Panel, Group, Scroll or Tab page); it is
// applied before the children are created, so they read it while they are built, and it stays on
// the container's control, so rebuilding the children keeps it as long as the container lives.
// A Boundary makes its children before its own options: there only widgets added later see v.
func Provide[T any](v T) Option {
	return apply(func(c *swt.Control) {
		values, _ := c.GetDataKey(contextKey).(map[reflect.Type]any)
		if values == nil {
			values = map[reflect.Type]any{}
			c.SetDataKeyValue(contextKey, values)
		}
		values[reflect.TypeFor[T]()] = v
	})
}

// Context returns the nearest value of type T given to Provide on w or on an ancestor of w, w
// itself included: Svelte's getContext. ok is false, and the value the zero value of T, when the
// tree above w has none, w has no parent, or w was disposed. The type is the key, so the caller
// names none; equal types at different levels of the tree are told apart by depth, the nearer
// value winning. Call it on the UI thread, as the widget methods.
func Context[T any](w Widget) (T, bool) {
	var zero T
	want := reflect.TypeFor[T]()
	for c := w.control(); c != nil && !c.IsDisposed(); {
		if values, ok := c.GetDataKey(contextKey).(map[reflect.Type]any); ok {
			if v, ok := values[want]; ok {
				if got, ok := v.(T); ok {
					return got, true
				}
			}
		}
		if p := c.GetParent(); p != nil {
			c = &p.Control
		} else {
			c = nil
		}
	}
	return zero, false
}
