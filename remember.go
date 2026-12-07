package gowt

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/swt"
)

// Remembered is a widget whose state a snapshot carries: SnapshotState returns the JSON stored for
// it under its Remember key, RestoreState applies one back after the interface is built. A Window, a
// Tabs, a Tree and a Scroll implement it; another widget takes part by implementing it, so Remember
// and the document stay as they are.
type Remembered interface {
	Widget
	SnapshotState() (json.RawMessage, error)
	RestoreState(json.RawMessage) error
}

var (
	_ Remembered = (*Window)(nil)
	_ Remembered = (*TabsView)(nil)
	_ Remembered = (*TreeView)(nil)
	_ Remembered = (*ScrollView)(nil)
)

// Remember includes the widget in a snapshot under key: Snapshot writes its state, Restore applies
// it back. The key names what is remembered, as a Store name does, so it must be unique in the
// process; a second Remember with the same key panics, as a second NewStore with the same name, and
// an empty key too. The key is free again once the widget is disposed. Only a widget with a state in
// a snapshot (a Window, a Tabs, a Tree or a Scroll) takes it; another reports an error as Ref does.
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

// tabsState is what a snapshot keeps of a Tabs: the selected tab, -1 when none is selected.
type tabsState struct {
	Index int `json:"index"`
}

// SnapshotState writes the selected tab.
func (t *TabsView) SnapshotState() (json.RawMessage, error) {
	if t.f.IsDisposed() {
		return nil, errors.New("the tabs are disposed")
	}
	return json.Marshal(tabsState{Index: t.Index()})
}

// RestoreState selects the tab the snapshot found. A snapshot with no selected tab leaves the
// folder as it is, since a tab folder cannot be left without one; an index the folder does not
// have is reported.
func (t *TabsView) RestoreState(data json.RawMessage) error {
	if t.f.IsDisposed() {
		return errors.New("the tabs are disposed")
	}
	var s tabsState
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.Index < 0 {
		return nil
	}
	if s.Index >= len(t.f.GetItems()) {
		return fmt.Errorf("no tab with index %d", s.Index)
	}
	t.Select(s.Index)
	return nil
}

// treeState is what a snapshot keeps of a Tree: the path of every expanded node, the text of the
// first column from the root down. A repeated text among siblings cannot be told apart: the first
// node with it is taken.
type treeState struct {
	Expanded [][]string `json:"expanded"`
}

// SnapshotState writes the path of every expanded node, in tree order, so a parent comes before the
// children it shows.
func (t *TreeView) SnapshotState() (json.RawMessage, error) {
	if t.t.IsDisposed() {
		return nil, errors.New("the tree is disposed")
	}
	paths := [][]string{}
	var walk func(n *Node, path []string)
	walk = func(n *Node, path []string) {
		path = append(path, n.Text())
		if n.Expanded() {
			paths = append(paths, slices.Clone(path))
		}
		for _, c := range n.Children() {
			walk(c, path)
		}
	}
	for _, r := range t.Roots() {
		walk(r, nil)
	}
	return json.Marshal(treeState{Expanded: paths})
}

// RestoreState expands the nodes the snapshot found: a path names the node by its text at each level
// from the root. A path the tree does not have is reported and the others are still expanded. The
// expansion runs on the next turn, once the interface is laid out, as the focus of a window is set;
// the paths are looked up again then, so a tree built or rebuilt by Show is the one that opens, and a
// node gone by then is left out. A tree that loads its nodes lazily cannot be expanded by this:
// SetExpanded fires no OnExpand, so the children of a path that is deeper than the built tree are
// not loaded, as a click would load them.
func (t *TreeView) RestoreState(data json.RawMessage) error {
	if t.t.IsDisposed() {
		return errors.New("the tree is disposed")
	}
	var s treeState
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	paths := make([][]string, 0, len(s.Expanded))
	var errs []error
	for _, path := range s.Expanded {
		if t.findNode(path) == nil {
			errs = append(errs, fmt.Errorf("no node %q", strings.Join(path, "/")))
			continue
		}
		paths = append(paths, path)
	}
	if len(paths) > 0 {
		d := t.t.GetDisplay()
		d.AsyncExec(jrt.NewRunnable(func() {
			if t.t.IsDisposed() {
				return
			}
			for _, path := range paths {
				n := t.findNode(path)
				if n == nil || n.it.IsDisposed() {
					continue
				}
				n.SetExpanded(true)
			}
		}))
	}
	return errors.Join(errs...)
}

// findNode returns the node named by path, text by text from the roots down, nil if one is missing.
func (t *TreeView) findNode(path []string) *Node {
	if len(path) == 0 {
		return nil
	}
	nodes := t.Roots()
	var n *Node
	for _, text := range path {
		n = nil
		for _, c := range nodes {
			if c.Text() == text {
				n = c
				break
			}
		}
		if n == nil {
			return nil
		}
		nodes = n.Children()
	}
	return n
}

// scrollState is what a snapshot keeps of a Scroll: the point of the content at the top left corner.
type scrollState struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// SnapshotState writes the origin of the scroll, 0, 0 before the content is laid out.
func (s *ScrollView) SnapshotState() (json.RawMessage, error) {
	if s.s.IsDisposed() {
		return nil, errors.New("the scroll view is disposed")
	}
	x, y := s.Origin()
	return json.Marshal(scrollState{X: x, Y: y})
}

// RestoreState scrolls to the origin the snapshot found on the next turn, once the content is laid
// out: before that the scroll bars are empty and SetOrigin clamps to 0, 0.
func (s *ScrollView) RestoreState(data json.RawMessage) error {
	if s.s.IsDisposed() {
		return errors.New("the scroll view is disposed")
	}
	var st scrollState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	d := s.s.GetDisplay()
	d.AsyncExec(jrt.NewRunnable(func() {
		if s.s.IsDisposed() {
			return
		}
		s.SetOrigin(st.X, st.Y)
	}))
	return nil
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
