// Package qatest drives a QA build of a gowt app (go build -tags gowtqa) from go test. It imports
// no toolkit package, so the test binary does not link AppKit, Win32 or GTK.
//
//	func TestMain(m *testing.M) { qatest.Main(m, "./bin/myapp") }
//
//	func TestSend(t *testing.T) {
//		app := qatest.App(t)
//		app.Find(qa.ID("composer")).Type("hi")
//		app.Find(qa.ID("send")).Click()
//	}
//
// One app process serves a whole test package, so the tests must not run in parallel. Every method
// fails the test with t.Fatalf; there are no error returns.
package qatest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
)

// RestartPerTest starts a fresh app for every App(t) instead of calling the app's "reset" handler.
// Set it in TestMain before Main.
var RestartPerTest bool

// StartFrom is a snapshot (gowt.Snapshot) every app process starts from instead of its "reset"
// handler: the app writes it to its private data directory and restores it once, after building the
// interface. Set it before App(t); changing it restarts the app, RestartPerTest or not.
var StartFrom []byte

var (
	binary string
	args   []string
	cur    *session
)

// Main runs the tests of the package with the app at binary (extra args are passed to it) started
// on first use with its own socket and data directory, and stops the app at the end. It exits.
func Main(m *testing.M, bin string, appArgs ...string) {
	binary, args = bin, appArgs
	code := m.Run()
	if cur != nil {
		cur.stop()
	}
	os.Exit(code)
}

// Client is the app as one test sees it.
type Client struct {
	t testing.TB
	s *session
	// profile is the file of the CPU profile that runs now, "" when none: StartProfile sets it and
	// the stop it returns, or the end of the test, clears it.
	profile string
}

// App returns the app of the package, started if this is the first call, after the app's "reset"
// handler (qa.Handle("reset", ...)) has run. Without such a handler the state carries over. With
// StartFrom set, a started process restores that snapshot instead and no handler runs, so the tests
// start from the saved state; a restart keeps it.
func App(t testing.TB) *Client {
	t.Helper()
	if binary == "" {
		t.Fatalf("qatest: App called without Main in TestMain")
	}
	if cur != nil && (RestartPerTest || cur.broken() != nil || !bytes.Equal(cur.snapshot, StartFrom)) {
		cur.stop()
		cur = nil
	}
	if cur == nil {
		s, err := launch(binary, args, StartFrom)
		if err != nil {
			t.Fatalf("qatest: %v", err)
		}
		cur = s
	}
	c := &Client{t: t, s: cur}
	os.Remove(filepath.Join(c.s.data, qa.ClipboardFile))
	if _, err := c.s.call("dialogs", map[string]bool{"clear": true}, 15*time.Second); err != nil {
		t.Fatalf("qatest: clear dialogs: %v", err)
	}
	if len(StartFrom) == 0 {
		if _, err := c.s.call("state", map[string]any{"name": "reset"}, 15*time.Second); err != nil && !strings.Contains(err.Error(), `no handler "reset"`) {
			t.Fatalf("qatest: reset: %v", err)
		}
	}
	t.Cleanup(c.saveOnFailure)
	return c
}

// Call sends a raw protocol command and returns its result, for what the fluent API does not cover.
func (c *Client) Call(cmd string, arg any) (json.RawMessage, error) {
	return c.s.call(cmd, arg, 15*time.Second)
}

func (c *Client) must(cmd string, arg any) json.RawMessage {
	c.t.Helper()
	r, err := c.Call(cmd, arg)
	if err != nil {
		c.t.Fatalf("qatest: %s: %v", cmd, err)
	}
	return r
}

// Settle waits until the app has nothing queued for the UI thread, no running Job, Track or short
// timer, and two dumps in a row are equal. Every action settles before it returns. On a timeout the
// error names what was still pending.
func (c *Client) Settle() {
	c.t.Helper()
	c.must("settle", nil)
}

// Eventually polls cond every 50 ms until it reports ok, for what Settle cannot see: a server
// push, a file written by another process. cond returns the value it looked at; the failure
// names the last one.
func (c *Client) Eventually(timeout time.Duration, cond func() (observed any, ok bool)) {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		v, ok := cond()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("qatest: condition not met in %v, last observed: %v", timeout, v)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Key sends a key or combination to the control that has the focus, or to the active window.
// Window.OnKey shortcuts and menu accelerators run; see Element.Key for the names.
func (c *Client) Key(keys string) {
	c.t.Helper()
	if _, err := c.Call("act", map[string]any{"selector": qa.Selector{}, "action": "key", "args": map[string]string{"keys": keys}}); err != nil {
		c.t.Fatalf("qatest: key %s: %v", keys, err)
	}
}

// Answer queues the reply to a dialog the app will open. The dialog does not appear: the app's
// call returns the reply. Answers of one kind are used in the order queued. A dialog with no
// answer fails the action that opened it and gets Cancel. Unused answers are dropped by the
// next App(t).
func (c *Client) Answer(d qa.Dialog) {
	c.t.Helper()
	c.must("answer", d)
}

// Dialogs returns the dialogs the app opened since App(t), with the reply each got.
func (c *Client) Dialogs() []qa.Dialog {
	c.t.Helper()
	var ds []qa.Dialog
	if err := json.Unmarshal(c.must("dialogs", nil), &ds); err != nil {
		c.t.Fatalf("qatest: dialogs: %v", err)
	}
	return ds
}

// Clipboard returns what the app's clipboard holds. A QA app never touches the system clipboard: its
// Clipboard (gowt and swt) reads and writes a file in the data directory, which App(t) empties.
func (c *Client) Clipboard() qa.Clipboard {
	c.t.Helper()
	var cb qa.Clipboard
	b, err := os.ReadFile(filepath.Join(c.s.data, qa.ClipboardFile))
	if err != nil && !os.IsNotExist(err) {
		c.t.Fatalf("qatest: clipboard: %v", err)
	}
	if err == nil {
		if err := json.Unmarshal(b, &cb); err != nil {
			c.t.Fatalf("qatest: clipboard: %v", err)
		}
	}
	return cb
}

// SetClipboard replaces what the app's clipboard holds, all formats at once. The zero Clipboard empties it.
func (c *Client) SetClipboard(cb qa.Clipboard) {
	c.t.Helper()
	b, err := json.Marshal(cb)
	path := filepath.Join(c.s.data, qa.ClipboardFile)
	if err == nil {
		err = os.WriteFile(path+".tmp", b, 0o600)
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		c.t.Fatalf("qatest: set clipboard: %v", err)
	}
}

// Jobs returns the Jobs and Tracks the app is running now, background ones included.
func (c *Client) Jobs() []qa.Job {
	c.t.Helper()
	var jobs []qa.Job
	if err := json.Unmarshal(c.must("jobs", nil), &jobs); err != nil {
		c.t.Fatalf("qatest: jobs: %v", err)
	}
	return jobs
}

// Dump returns the control tree of every window.
func (c *Client) Dump() []qa.Node {
	c.t.Helper()
	var nodes []qa.Node
	if err := json.Unmarshal(c.must("dump", nil), &nodes); err != nil {
		c.t.Fatalf("qatest: dump: %v", err)
	}
	return nodes
}

// State calls the app's handler name with key-value pairs: app.State("chat", "room", "general").
// It returns what the handler returned, JSON encoded.
func (c *Client) State(name string, kv ...any) json.RawMessage {
	c.t.Helper()
	if len(kv)%2 != 0 {
		c.t.Fatalf("qatest: State(%q): odd number of key-value arguments", name)
	}
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			c.t.Fatalf("qatest: State(%q): key %d is %T, not a string", name, i/2, kv[i])
		}
		m[k] = kv[i+1]
	}
	return c.must("state", map[string]any{"name": name, "args": m})
}

// Snapshot returns the app's state document: the stores and the remembered windows, tabs, trees and
// scroll positions. StartFrom set to it makes the next app process start from this state.
func (c *Client) Snapshot() []byte {
	c.t.Helper()
	return []byte(c.must("snapshot", nil))
}

// Shot saves a PNG of the first window as <name>.png in the artifact directory and returns its path.
func (c *Client) Shot(name string) string {
	c.t.Helper()
	path := filepath.Join(c.artifactDir(), name+".png")
	if err := c.shotTo(path); err != nil {
		c.t.Fatalf("qatest: shot: %v", err)
	}
	c.t.Logf("qatest: shot %s", path)
	return path
}

// ShotOf is Shot of the window that holds the control sel picks: a Preferences or a second document
// window. A control in a popover gives the window the popover belongs to.
func (c *Client) ShotOf(name string, sel qa.Selector) string {
	c.t.Helper()
	return c.shotWith(name, map[string]any{"selector": sel})
}

// ShotWindow is Shot of the window at index in the order of the dump, popovers not counted.
func (c *Client) ShotWindow(name string, index int) string {
	c.t.Helper()
	return c.shotWith(name, map[string]any{"window": index})
}

// ShotTitle is Shot of the first window with exactly this title.
func (c *Client) ShotTitle(name, title string) string {
	c.t.Helper()
	return c.shotWith(name, map[string]any{"title": title})
}

func (c *Client) shotWith(name string, args map[string]any) string {
	c.t.Helper()
	path := filepath.Join(c.artifactDir(), name+".png")
	if err := c.shotArgsTo(path, args); err != nil {
		c.t.Fatalf("qatest: shot: %v", err)
	}
	c.t.Logf("qatest: shot %s", path)
	return path
}

func (c *Client) shotTo(path string) error { return c.shotArgsTo(path, nil) }

func (c *Client) shotArgsTo(path string, args map[string]any) error {
	var arg any
	if args != nil {
		arg = args
	}
	r, err := c.Call("shot", arg)
	if err != nil {
		return err
	}
	b, err := client.ShotPNG(r)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// artifactDir is $GOWT_QA_ARTIFACTS/<test> or a temp directory (t.TempDir would vanish with the test).
func (c *Client) artifactDir() string {
	base := os.Getenv(qa.EnvArtifacts)
	dir := ""
	if base != "" {
		dir = filepath.Join(base, unsafeName.ReplaceAllString(c.t.Name(), "_"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			c.t.Fatalf("qatest: %v", err)
		}
	} else {
		d, err := os.MkdirTemp("", "gowtqa-artifacts-")
		if err != nil {
			c.t.Fatalf("qatest: %v", err)
		}
		dir = d
	}
	return dir
}

// saveOnFailure leaves a shot, the dump and the command log of a failed test, and the app's log.
func (c *Client) saveOnFailure() {
	if !c.t.Failed() {
		return
	}
	dir := c.artifactDir()
	var notes []string
	if c.s.broken() == nil {
		if err := c.shotTo(filepath.Join(dir, "failure.png")); err != nil {
			notes = append(notes, "shot: "+err.Error())
		}
		if r, err := c.Call("dump", nil); err != nil {
			notes = append(notes, "dump: "+err.Error())
		} else {
			os.WriteFile(filepath.Join(dir, "dump.json"), r, 0o644)
		}
	}
	os.WriteFile(filepath.Join(dir, "commands.log"), []byte(c.s.commandLog()), 0o644)
	// The whole log: a crash prints its cause first and every goroutine after it.
	if b, err := os.ReadFile(filepath.Join(c.s.dir, "app.log")); err == nil {
		os.WriteFile(filepath.Join(dir, "app.log"), b, 0o644)
	}
	c.t.Logf("qatest: artifacts of the failed test in %s %s", dir, strings.Join(notes, "; "))
}

// StartProfile starts a CPU profile of the app and returns the function that stops it: the profile
// covers what the test does between the two calls, an action and its settle included,
//
//	stop := app.StartProfile("send")
//	app.Find(qa.ID("send")).Click() // the click and the quiet after it
//	path := stop()                  // <artifact dir>/send.pprof, for: go tool pprof -top path
//
// The file goes to the artifact directory of the test, $GOWT_QA_ARTIFACTS/<test name>. A profile the
// test never stops is stopped when the test ends, so a failed test has it among its artifacts too.
func (c *Client) StartProfile(name string) func() string {
	c.t.Helper()
	path := filepath.Join(c.artifactDir(), name+".pprof")
	if _, err := c.Call("profile", map[string]any{"path": path}); err != nil {
		c.t.Fatalf("qatest: start the profile %s: %v", path, err)
	}
	c.profile = path
	c.t.Cleanup(func() {
		if c.profile == "" {
			return
		}
		c.stopProfile() // a profile the test left running ends with it, so the artifacts carry it
	})
	return c.stopProfile
}

// stopProfile ends the running CPU profile and returns the file the app wrote; "" when none runs.
func (c *Client) stopProfile() string {
	if c.profile == "" {
		return ""
	}
	path := c.profile
	c.profile = ""
	r, err := c.Call("profile", map[string]any{"stop": true})
	if err != nil {
		c.t.Fatalf("qatest: stop the profile %s: %v", path, err)
	}
	var res struct {
		Path string `json:"path"`
		MS   int64  `json:"ms"`
	}
	if err := json.Unmarshal(r, &res); err == nil && res.Path != "" {
		path = res.Path
	}
	c.t.Logf("qatest: profile %s: %dms", path, res.MS)
	return path
}

// Element is the control a selector picks, looked up again on every call.
type Element struct {
	c   *Client
	sel qa.Selector
}

// Find picks the control for sel. Nothing is looked up until the element is used.
func (c *Client) Find(sel qa.Selector) *Element { return &Element{c, sel} }

func (e *Element) act(action string, args any) {
	e.c.t.Helper()
	body := map[string]any{"selector": e.sel, "action": action}
	if args != nil {
		body["args"] = args
	}
	if _, err := e.c.Call("act", body); err != nil {
		e.c.t.Fatalf("qatest: %s %s: %v", action, e.describe(), err)
	}
}

// Click presses a button, toggles a check or radio, follows a link: the control's own selection event.
func (e *Element) Click() { e.c.t.Helper(); e.act("click", nil) }

// Type replaces the text of an input control.
func (e *Element) Type(text string) { e.c.t.Helper(); e.act("type", map[string]string{"text": text}) }

// Check sets a check box, radio or toggle.
func (e *Element) Check(on bool) { e.c.t.Helper(); e.act("check", map[string]bool{"on": on}) }

// Select selects the item at index in a list, combo, table or tab folder.
func (e *Element) Select(index int) { e.c.t.Helper(); e.act("select", map[string]int{"index": index}) }

// Activate does what a double click or Enter does on a row of a list, table or tree (the selected
// row of the control itself), in a single-line text field, on a push button, or on a window (its
// default button). A row is selected first.
func (e *Element) Activate() { e.c.t.Helper(); e.act("activate", nil) }

// Expand opens a tree row: the Expand event runs first, so the app can build the children.
func (e *Element) Expand() { e.c.t.Helper(); e.act("expand", nil) }

// Collapse closes a tree row.
func (e *Element) Collapse() { e.c.t.Helper(); e.act("collapse", nil) }

// Focus gives the control the keyboard focus. Its window must be the active one.
func (e *Element) Focus() { e.c.t.Helper(); e.act("focus", nil) }

// Close closes a window as its close button does: OnClose handlers can keep it open.
func (e *Element) Close() { e.c.t.Helper(); e.act("close", nil) }

// Key sends a key or combination to the control: "Enter", "Esc", "Shift+Tab", "Mod+K". Mod is Cmd
// on macOS and Ctrl elsewhere; Cmd works on macOS only.
func (e *Element) Key(keys string) {
	e.c.t.Helper()
	e.act("key", map[string]string{"keys": keys})
}

// ScrollTo scrolls a ScrollView so that the control target picks is shown.
func (e *Element) ScrollTo(target qa.Selector) {
	e.c.t.Helper()
	e.act("scroll", map[string]any{"to": target})
}

// ScrollBy moves the content of a ScrollView by dx, dy pixels; the origin stops at the content's edge.
func (e *Element) ScrollBy(dx, dy int) {
	e.c.t.Helper()
	e.act("scroll", map[string]int{"dx": dx, "dy": dy})
}

// ScrollIntoView scrolls the ScrollView that holds the control until the control is shown.
func (e *Element) ScrollIntoView() { e.c.t.Helper(); e.act("scroll", nil) }

// ScrollEvent delivers one scroll event with deltas and phases to a gfx view, through the router the
// native events use: the view pans, zooms with Mod held, or its OnScroll handler takes it. The
// camera has moved when the call returns. No OS event is sent and the window needs no focus.
func (e *Element) ScrollEvent(ev qa.ScrollEvent) { e.c.t.Helper(); e.act("scrollevent", ev) }

// Pinch delivers one pinch step to a gfx view, through the router the native events use.
func (e *Element) Pinch(ev qa.PinchEvent) { e.c.t.Helper(); e.act("pinch", ev) }

// Pointer delivers a mouse event at a point of the control, in its coordinates. A gfx view gets it
// through its router, as the native events arrive, so OnPointer, drags and inline editors see it; any
// other control gets the listener events MouseDown, MouseMove and MouseUp. Nothing goes through the
// operating system: the window needs no focus, and a press focuses the control. See qa.PointerEvent.
func (e *Element) Pointer(ev qa.PointerEvent) { e.c.t.Helper(); e.act("pointer", ev) }

// ClickAt presses and releases the left button at the point.
func (e *Element) ClickAt(x, y float64) {
	e.c.t.Helper()
	e.Pointer(qa.PointerEvent{Kind: "click", X: x, Y: y})
}

// DoubleClickAt clicks twice at the point; the second press has click count 2.
func (e *Element) DoubleClickAt(x, y float64) {
	e.c.t.Helper()
	e.Pointer(qa.PointerEvent{Kind: "doubleclick", X: x, Y: y})
}

// RightClickAt presses and releases the right button at the point.
func (e *Element) RightClickAt(x, y float64) {
	e.c.t.Helper()
	e.Pointer(qa.PointerEvent{Kind: "click", X: x, Y: y, Button: 3})
}

// DragTo presses the left button at (x, y), moves to (toX, toY) in four steps and releases it there.
func (e *Element) DragTo(x, y, toX, toY float64) {
	e.c.t.Helper()
	e.Pointer(qa.PointerEvent{Kind: "drag", X: x, Y: y, ToX: toX, ToY: toY})
}

// DragDropTo drags this control or row onto target (a control or a row): the events of a real drag in
// SWT's order, without an OS drag session. A row is selected first; a Tree or Table drags its
// selected row. The point is the middle of the row or control.
func (e *Element) DragDropTo(target *Element) {
	e.c.t.Helper()
	e.act("drag", map[string]any{"to": target.sel})
}

// DragDropToAt is DragDropTo with the drop point x, y in the target control's coordinates, for a canvas.
func (e *Element) DragDropToAt(target *Element, x, y int) {
	e.c.t.Helper()
	e.act("drag", map[string]any{"to": target.sel, "x": x, "y": y})
}

// SelectText selects the item with exactly this text in a list, combo, table, tree or tab folder.
func (e *Element) SelectText(text string) {
	e.c.t.Helper()
	e.act("select", map[string]string{"text": text})
}

// Nodes returns every control the selector matches now.
func (e *Element) Nodes() []qa.Node {
	e.c.t.Helper()
	var nodes []qa.Node
	if err := json.Unmarshal(e.c.must("find", e.sel), &nodes); err != nil {
		e.c.t.Fatalf("qatest: find %s: %v", e.describe(), err)
	}
	return nodes
}

// Exists reports whether the selector matches anything now.
func (e *Element) Exists() bool { e.c.t.Helper(); return len(e.Nodes()) > 0 }

// Node returns the one control the selector matches; none or several fail the test.
func (e *Element) Node() qa.Node {
	e.c.t.Helper()
	nodes := e.Nodes()
	if len(nodes) != 1 {
		e.c.t.Fatalf("qatest: %s matches %d controls, want 1", e.describe(), len(nodes))
	}
	return nodes[0]
}

func (e *Element) describe() string {
	b, _ := json.Marshal(e.sel)
	return string(b)
}

// Memory returns the memory of the app now: the Go heap, the goroutines and, where the platform
// reports them, phys_footprint and the number of open handles. The figures follow a collection, so
// what the app has not dropped yet is out of them.
func (c *Client) Memory() qa.Mem {
	c.t.Helper()
	var m qa.Mem
	if err := json.Unmarshal(c.must("memory", map[string]any{"gc": true}), &m); err != nil {
		c.t.Fatalf("qatest: memory: %v", err)
	}
	return m
}

// HeapProfile writes a heap profile of the app to <artifact dir>/<name>.heap.pprof and returns its
// path: go tool pprof -sample_index=inuse_space path shows what the heap holds, alloc_space what the
// test allocated in all. The app collects before it writes, so the profile is of what it keeps.
func (c *Client) HeapProfile(name string) string {
	c.t.Helper()
	path := filepath.Join(c.artifactDir(), name+".heap.pprof")
	if _, err := c.Call("memory", map[string]any{"heap": path}); err != nil {
		c.t.Fatalf("qatest: heap profile %s: %v", path, err)
	}
	c.t.Logf("qatest: heap profile %s", path)
	return path
}

// MemLimit is the growth CheckGrowth allows: bytes of the Go heap, goroutines, native handles. A zero
// field is not checked, and the limits belong to the test: a scenario that opens a window grows by more
// than one that types into a field.
type MemLimit struct {
	Alloc      int64 // bytes the heap holds
	HeapAlloc  int64 // bytes of the heap spans that objects use
	Goroutines int
	Handles    int
}

// Growth is what the app held after the runs of CheckGrowth more than before them; a negative field is
// memory the app gave back.
type Growth struct {
	Alloc      int64
	HeapAlloc  int64
	Goroutines int
	Handles    int // 0 where the platform does not count native handles
}

// CheckGrowth takes the memory of the app, runs scenario runs times, takes it again and fails the test
// when the app grew past limit on a field the limit names:
//
//	app.CheckGrowth("send", 20, qatest.MemLimit{Alloc: 4 << 20, Goroutines: 2}, func() {
//		app.Find(qa.ID("send")).Click()
//	})
//
// Both readings follow a collection and a settle, so the growth is what the scenario keeps rather than
// what it has not dropped yet. The growth is returned either way, for a test that only logs it.
func (c *Client) CheckGrowth(name string, runs int, limit MemLimit, scenario func()) Growth {
	c.t.Helper()
	if runs < 1 {
		c.t.Fatalf("qatest: CheckGrowth(%q): %d runs: the scenario must run at least once", name, runs)
	}
	c.Settle()
	before := c.Memory()
	for range runs {
		scenario()
	}
	c.Settle()
	g := growth(before, c.Memory())
	if over := g.over(limit); len(over) > 0 {
		c.t.Errorf("qatest: %s grew over %d runs: %s", name, runs, strings.Join(over, "; "))
	}
	return g
}

// growth is the difference of two readings; a figure the platform does not report grows by zero.
func growth(before, after qa.Mem) Growth {
	g := Growth{
		Alloc:      int64(after.Alloc) - int64(before.Alloc),
		HeapAlloc:  int64(after.HeapAlloc) - int64(before.HeapAlloc),
		Goroutines: after.Goroutines - before.Goroutines,
	}
	if before.Handles != nil && after.Handles != nil {
		g.Handles = *after.Handles - *before.Handles
	}
	return g
}

// over lists the fields of g past limit, each with the numbers that are: what the failure of
// CheckGrowth says.
func (g Growth) over(limit MemLimit) []string {
	var over []string
	add := func(field string, got, max int64) {
		if max != 0 && got > max {
			over = append(over, fmt.Sprintf("%s %+d (limit %d)", field, got, max))
		}
	}
	add("alloc bytes", g.Alloc, limit.Alloc)
	add("heap_alloc bytes", g.HeapAlloc, limit.HeapAlloc)
	add("goroutines", int64(g.Goroutines), int64(limit.Goroutines))
	add("handles", int64(g.Handles), int64(limit.Handles))
	return over
}
