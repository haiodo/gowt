package gowt

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/swt"
)

// Remembered is a widget whose state a snapshot carries: SnapshotState returns the JSON stored for
// it under its Remember key, RestoreState applies one back after the interface is built. Window
// implements it; a Tree, Tabs or Scroll takes part by implementing it, so Remember and the document
// stay as they are.
type Remembered interface {
	Widget
	SnapshotState() (json.RawMessage, error)
	RestoreState(json.RawMessage) error
}

var _ Remembered = (*Window)(nil)

// Remember includes the widget in a snapshot under key: Snapshot writes its state, Restore applies
// it back. The key names what is remembered, as a Store name does, so it must be unique in the
// process; a second Remember with the same key panics, as a second NewStore with the same name, and
// an empty key too. The key is free again once the widget is disposed. Only a widget with a state
// (a Window now, later a Tree, Tabs or Scroll) takes it; another reports an error as Ref does.
func Remember(key string) Option {
	return hook(func(w Widget) error {
		if key == "" {
			panic("gowt: Remember: a widget needs a key")
		}
		r, ok := w.(Remembered)
		if !ok {
			return fmt.Errorf("gowt: Remember(%q) given to %s, which has no state in a snapshot", key, nameOf(w.control()))
		}
		e := &rememberEntry{widget: r}
		rememberMu.Lock()
		_, taken := remembered[key]
		if !taken {
			remembered[key] = e
		}
		rememberMu.Unlock()
		if taken {
			panic(fmt.Errorf("gowt: Remember(%q): a widget with that key is already remembered", key))
		}
		w.OnDispose(func() {
			rememberMu.Lock()
			if remembered[key] == e {
				delete(remembered, key)
			}
			rememberMu.Unlock()
		})
		return nil
	})
}

// rememberEntry is a remembered widget as the snapshot sees it: no type of its own, so one registry
// holds the windows and the controls.
type rememberEntry struct {
	widget Remembered
}

var (
	rememberMu sync.Mutex
	remembered = map[string]*rememberEntry{}
)

// snapshotRemembered reads the state of every remembered widget, key to JSON, for Snapshot. A widget
// whose state does not encode is left out and its error returned, with the errors of the others.
func snapshotRemembered() (map[string]json.RawMessage, error) {
	rememberMu.Lock()
	keys := make([]string, 0, len(remembered))
	entries := make(map[string]*rememberEntry, len(remembered))
	for key, e := range remembered {
		keys = append(keys, key)
		entries[key] = e
	}
	rememberMu.Unlock()
	slices.Sort(keys)
	values := make(map[string]json.RawMessage, len(keys))
	var errs []error
	for _, key := range keys {
		b, err := entries[key].widget.SnapshotState()
		if err == nil && !json.Valid(b) {
			err = errors.New("the widget did not return JSON")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("gowt: remembered %q: %w", key, err))
			continue
		}
		values[key] = b
	}
	return values, errors.Join(errs...)
}

// restoreRemembered applies the states of a snapshot to the remembered widgets it names. A key the
// interface does not declare, and a state the widget refuses, are returned while the others are
// still applied; the caller runs it in its batch.
func restoreRemembered(data json.RawMessage) []error {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return []error{fmt.Errorf("gowt: snapshot: remembered: %w", err)}
	}
	if values == nil {
		return []error{errors.New("gowt: snapshot: remembered: not a JSON object")}
	}
	rememberMu.Lock()
	entries := make(map[string]*rememberEntry, len(remembered))
	for key, e := range remembered {
		entries[key] = e
	}
	rememberMu.Unlock()
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var errs []error
	for _, key := range keys {
		e, ok := entries[key]
		if !ok {
			errs = append(errs, fmt.Errorf("gowt: snapshot names an undeclared remembered widget %q", key))
			continue
		}
		if err := e.widget.RestoreState(values[key]); err != nil {
			errs = append(errs, fmt.Errorf("gowt: remembered %q: %w", key, err))
		}
	}
	return errs
}

// windowState is what a snapshot keeps of a Window: its bounds in points and the ID of the control
// with the focus.
type windowState struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Focus  string `json:"focus,omitempty"`
}

// SnapshotState writes the bounds of the window and the ID of the focused control, if it has one.
func (w *Window) SnapshotState() (json.RawMessage, error) {
	if w.shell.IsDisposed() {
		return nil, errors.New("the window is closed")
	}
	b := w.shell.GetBounds()
	s := windowState{X: int(b.X), Y: int(b.Y), Width: int(b.Width), Height: int(b.Height)}
	if c := w.focusedControl(); c != nil {
		s.Focus, _ = c.GetDataKey(idKey).(string)
	}
	return json.Marshal(s)
}

// RestoreState puts the window back where the snapshot found it. The focus is given by the control
// with that ID; a window not shown yet keeps it for Show, an open window takes it on the next turn,
// as Focused does. A control with no such ID is reported, the bounds are still set.
func (w *Window) RestoreState(data json.RawMessage) error {
	if w.shell.IsDisposed() {
		return errors.New("the window is closed")
	}
	var s windowState
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.Width > 0 && s.Height > 0 {
		w.SetSize(s.Width, s.Height)
	}
	w.restoreBounds(s)
	if s.Focus == "" {
		return nil
	}
	c := findControlByID(w.shell, s.Focus)
	if c == nil {
		return fmt.Errorf("no control with ID %q", s.Focus)
	}
	w.focusRestored(c)
	return nil
}

// focusedControl returns the control of the window that has the keyboard focus, nil when the focus
// is elsewhere or the window is not the active one.
func (w *Window) focusedControl() *swt.Control {
	c := w.shell.GetDisplay().GetFocusControl()
	if c == nil || c.IsDisposed() || c.GetShell() != w.shell {
		return nil
	}
	return c
}

// restoreBounds puts the window back at the place and the frame size of the snapshot. A window not
// shown yet has no native window, so SetSize and SetLocation mean what the view says until Show
// opens it: it takes the place and the frame on the next turn, once shown.
func (w *Window) restoreBounds(s windowState) {
	w.shell.SetLocation(int32(s.X), int32(s.Y))
	if w.shell.GetVisible() {
		return
	}
	w.shell.GetDisplay().AsyncExec(jrt.NewRunnable(func() {
		if w.shell.IsDisposed() || !w.shell.GetVisible() {
			return
		}
		if s.Width > 0 && s.Height > 0 {
			w.SetSize(s.Width, s.Height)
		}
		w.shell.SetLocation(int32(s.X), int32(s.Y))
	}))
}

// focusRestored gives c the focus as Focused does: a window not shown yet saves it for Show, an open
// window takes it on the next turn, without bringing the window to the front.
func (w *Window) focusRestored(c *swt.Control) {
	s := w.shell
	if !s.GetVisible() {
		s.SetDataKeyValue(focusedKey, c)
		return
	}
	c.GetDisplay().AsyncExec(jrt.NewRunnable(func() {
		if c.IsDisposed() || s.IsDisposed() {
			return
		}
		if c.GetDisplay().GetActiveShell() == s {
			c.SetFocus()
			return
		}
		s.SetSavedFocus(c)
	}))
}

// idKey is the data key ID stores the id under; internal/qatree reads the same key.
const idKey = "gowt.id"

// childHolder is the swt part of a container that has children.
type childHolder interface {
	GetChildren() []*swt.Control
}

// findControlByID returns the first control under c named id by ID, in tree order.
func findControlByID(c childHolder, id string) *swt.Control {
	for _, ch := range c.GetChildren() {
		if ch.IsDisposed() {
			continue
		}
		if v, _ := ch.GetDataKey(idKey).(string); v == id {
			return ch
		}
		if comp, ok := ch.Impl().(childHolder); ok {
			if f := findControlByID(comp, id); f != nil {
				return f
			}
		}
	}
	return nil
}
