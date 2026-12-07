package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"

	"github.com/haiodo/gowt/qa"
)

// recorder keeps the scenario of a session in memory: the tool calls that acted on the app or
// checked it, in the order they ran. test_source renders it as a qatest _test.go. Nothing is
// written to a file; clear drops the scenario.
type recorder struct {
	origin string // how the session names the app: the --app path, or the --attach socket
	binary string // the binary of an app this server started; "" when attached
	steps  []step
}

// step is one recorded tool call. The fields a step uses depend on its kind.
type step struct {
	kind     string          // act, settle, state, expect_text, expect_visible or expect_checked
	action   string          // kind act: the action, as the act tool names it
	args     json.RawMessage // kind act and state: the arguments of the call
	name     string          // kind state: the handler
	sel      target          // kind act and the expect kinds: the control
	text     string          // kind expect_text: the wanted text
	on       bool            // kind expect_visible and expect_checked: the wanted state
	noSettle bool            // kind act: the session asked for no settle after the action
}

// target is a control a recorded step acts on: the selector the generated test picks it with, and
// the TODO line of a control that has no gowt.ID in the dump.
type target struct {
	sel  qa.Selector
	todo string
}

// act records one act call on the control t; noSettle marks an action the session ran without
// waiting for the app to settle.
func (r *recorder) act(action string, args json.RawMessage, t target, noSettle bool) {
	r.steps = append(r.steps, step{kind: "act", action: action, args: args, sel: t, noSettle: noSettle})
}

// settle records one settle call.
func (r *recorder) settle() {
	r.steps = append(r.steps, step{kind: "settle"})
}

// state records one state call of the handler name.
func (r *recorder) state(name string, args json.RawMessage) {
	r.steps = append(r.steps, step{kind: "state", name: name, args: args})
}

// expect records one passed check of the control t.
func (r *recorder) expect(kind string, t target, text string, on bool) {
	r.steps = append(r.steps, step{kind: kind, sel: t, text: text, on: on})
}

// clear drops the scenario.
func (r *recorder) clear() { r.steps = nil }

// source renders the recorded scenario as a qatest test file: package, imports and TestRecorded with
// one call per step, under a header that names the session and the steps.
func (r *recorder) source() (string, error) {
	if len(r.steps) == 0 {
		return "", errors.New("test_source: nothing recorded; act, settle, state and expect_* record the scenario")
	}
	var body gen
	for _, st := range r.steps {
		if err := body.step(st); err != nil {
			return "", fmt.Errorf("test_source: %w", err)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// Recorded by gowt-mcp in the QA session with %s: %s.\n", r.origin, summarize(r.steps))
	if r.binary != "" {
		fmt.Fprintf(&b, "// The package needs a TestMain: qatest.Main(m, %q).\n", r.binary)
	} else {
		b.WriteString("// The package needs a TestMain: qatest.Main(m, <the QA build of the app>).\n")
	}
	b.WriteString(`
package qa_test

import (
	"testing"

`)
	if body.qa {
		b.WriteString("\t\"github.com/haiodo/gowt/qa\"\n")
	}
	b.WriteString("\t\"github.com/haiodo/gowt/qa/qatest\"\n)\n\n")
	b.WriteString(`// TestRecorded replays the scenario the MCP session ran. A TODO marks a control that has no
// gowt.ID: give it one in the app, then replace the class-and-text selector with qa.ID.
func TestRecorded(t *testing.T) {
	app := qatest.App(t)
`)
	b.WriteString(body.b.String())
	b.WriteString("}\n")
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("test_source: %w", err)
	}
	return string(src), nil
}

// summarize names the steps of the header comment: each kind with its action, counted once.
func summarize(steps []step) string {
	var order []string
	count := map[string]int{}
	for _, st := range steps {
		k := st.kind
		if st.kind == "act" {
			k = "act " + st.action
		}
		if count[k] == 0 {
			order = append(order, k)
		}
		count[k]++
	}
	parts := make([]string, len(order))
	for i, k := range order {
		parts[i] = k
		if n := count[k]; n > 1 {
			parts[i] = fmt.Sprintf("%s ×%d", k, n)
		}
	}
	return fmt.Sprintf("%d steps (%s)", len(steps), strings.Join(parts, ", "))
}

// gen builds the body of TestRecorded and remembers whether it uses the qa package.
type gen struct {
	b  strings.Builder
	qa bool
}

func (g *gen) line(format string, a ...any) {
	fmt.Fprintf(&g.b, format+"\n", a...)
}

// step renders one recorded call.
func (g *gen) step(st step) error {
	switch st.kind {
	case "act":
		return g.act(st)
	case "settle":
		g.line("\tapp.Settle()")
		return nil
	case "state":
		return g.state(st)
	}
	return g.expect(st)
}

// actMethods maps an action to the qatest method of the same name.
var actMethods = map[string]string{
	"click":    "Click",
	"activate": "Activate",
	"expand":   "Expand",
	"collapse": "Collapse",
	"focus":    "Focus",
	"close":    "Close",
}

// act renders one action: the fluent method of qatest where it has one, the raw act command where it
// has not, so the test keeps the arguments the bridge sent.
func (g *gen) act(st step) error {
	// The fluent methods settle, so an action the session ran without settling goes out as the act
	// command it was, and a key without a selector goes to the focused control.
	if st.noSettle {
		return g.rawAct(st)
	}
	if st.action == "key" {
		if keys, ok := argString(st.args, "keys"); ok && st.sel.sel == (qa.Selector{}) {
			g.line("\tapp.Key(%q)", keys)
			return nil
		}
	}
	sel := g.selector(st.sel.sel)
	if method, ok := actMethods[st.action]; ok {
		g.todo(st.sel)
		g.line("\tapp.Find(%s).%s()", sel, method)
		return nil
	}
	switch st.action {
	case "type":
		text, ok := argString(st.args, "text")
		if !ok {
			return g.rawAct(st)
		}
		g.todo(st.sel)
		g.line("\tapp.Find(%s).Type(%q)", sel, text)
	case "check":
		on := true
		if v, ok := argBool(st.args, "on"); ok {
			on = v
		}
		g.todo(st.sel)
		g.line("\tapp.Find(%s).Check(%v)", sel, on)
	case "select":
		if text, ok := argString(st.args, "text"); ok {
			g.todo(st.sel)
			g.line("\tapp.Find(%s).SelectText(%q)", sel, text)
			return nil
		}
		if n, ok := argInt(st.args, "index"); ok {
			g.todo(st.sel)
			g.line("\tapp.Find(%s).Select(%d)", sel, n)
			return nil
		}
		return g.rawAct(st)
	case "key":
		keys, ok := argString(st.args, "keys")
		if !ok {
			return g.rawAct(st)
		}
		g.todo(st.sel)
		g.line("\tapp.Find(%s).Key(%q)", sel, keys)
	case "scroll":
		return g.scroll(st)
	default:
		return g.rawAct(st)
	}
	return nil
}

// scroll renders a scroll action: to a target, by a delta, or the control into view.
func (g *gen) scroll(st step) error {
	var a struct {
		To *qa.Selector `json:"to"`
		DX int          `json:"dx"`
		DY int          `json:"dy"`
		X  *int         `json:"x"`
		Y  *int         `json:"y"`
	}
	if len(st.args) > 0 && string(st.args) != "null" {
		if err := json.Unmarshal(st.args, &a); err != nil {
			return g.rawAct(st)
		}
	}
	g.todo(st.sel)
	sel := g.selector(st.sel.sel)
	switch {
	case a.To != nil && a.X == nil && a.Y == nil:
		g.line("\tapp.Find(%s).ScrollTo(%s)", sel, g.selector(*a.To))
	case a.To == nil && a.X == nil && a.Y == nil && (a.DX != 0 || a.DY != 0):
		g.line("\tapp.Find(%s).ScrollBy(%d, %d)", sel, a.DX, a.DY)
	case a.To == nil && a.X == nil && a.Y == nil:
		g.line("\tapp.Find(%s).ScrollIntoView()", sel)
	default:
		return g.rawAct(st)
	}
	return nil
}

// rawAct renders the act command as qatest sends it, for the actions without a fluent method:
// drag, pointer, pinch and scrollevent, and for every action the session ran without settling.
func (g *gen) rawAct(st step) error {
	sel := g.selector(st.sel.sel)
	args, err := argsLiteral(st.args)
	if err != nil {
		return err
	}
	g.todo(st.sel)
	more := ""
	if st.noSettle {
		more = `, "settle": false`
	}
	if args == "" {
		g.line("\tif _, err := app.Call(\"act\", map[string]any{\"selector\": %s, \"action\": %q%s}); err != nil {", sel, st.action, more)
	} else {
		g.line("\tif _, err := app.Call(\"act\", map[string]any{\"selector\": %s, \"action\": %q, \"args\": %s%s}); err != nil {", sel, st.action, args, more)
	}
	g.line("\t\tt.Fatalf(\"act %s: %%v\", err)", st.action)
	g.line("\t}")
	return nil
}

// state renders a handler call with its arguments as key-value pairs.
func (g *gen) state(st step) error {
	args, err := argsLiteral(st.args)
	if err != nil {
		return fmt.Errorf("state %s: %w", st.name, err)
	}
	if args == "" || args == "map[string]any{}" {
		g.line("\tapp.State(%q)", st.name)
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(st.args, &m); err != nil {
		return fmt.Errorf("state %s: %w", st.name, err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := []string{strconv.Quote(st.name)}
	for _, k := range keys {
		v, err := goLiteral(m[k])
		if err != nil {
			return fmt.Errorf("state %s: %w", st.name, err)
		}
		parts = append(parts, strconv.Quote(k), v)
	}
	g.line("\tapp.State(%s)", strings.Join(parts, ", "))
	return nil
}

// expect renders one check: it reads the control again and fails the test with what it found.
func (g *gen) expect(st step) error {
	g.todo(st.sel)
	sel := g.selector(st.sel.sel)
	switch st.kind {
	case "expect_text":
		g.line("\tif n := app.Find(%s).Node(); n.Text != %q && n.Value != %q {", sel, st.text, st.text)
		g.line("\t\tt.Errorf(\"%%s: text %%q value %%q, want %%q\", n.Class, n.Text, n.Value, %q)", st.text)
	case "expect_visible":
		g.line("\tif n := app.Find(%s).Node(); n.Visible != %v {", sel, st.on)
		g.line("\t\tt.Errorf(\"%%s: visible %%v, want %%v\", n.Class, n.Visible, %v)", st.on)
	case "expect_checked":
		g.line("\tif n := app.Find(%s).Node(); n.Checked == nil || *n.Checked != %v {", sel, st.on)
		g.line("\t\tt.Errorf(\"%%s: checked %%v, want %%v\", n.Class, n.Checked != nil && *n.Checked, %v)", st.on)
	default:
		return fmt.Errorf("unknown step %q", st.kind)
	}
	g.line("\t}")
	return nil
}

// todo renders the hint of a control the dump has no gowt.ID for.
func (g *gen) todo(t target) {
	if t.todo != "" {
		g.line("\t" + t.todo)
	}
}

// selector renders a selector as the qatest code that picks it. Class and text go together because
// qatree matches both, and In narrows the search to a subtree it cannot express on one control.
func (g *gen) selector(sel qa.Selector) string {
	g.qa = true
	var expr string
	switch {
	case sel.ID != "":
		expr = "qa.ID(" + strconv.Quote(sel.ID) + ")"
	case sel.Class != "" && sel.Text != "":
		expr = "qa.Selector{Class: " + strconv.Quote(sel.Class) + ", Text: " + strconv.Quote(sel.Text) + "}"
	case sel.Class != "":
		expr = "qa.Class(" + strconv.Quote(sel.Class) + ")"
	case sel.Text != "":
		expr = "qa.Text(" + strconv.Quote(sel.Text) + ")"
	default:
		return "qa.Selector{}"
	}
	if sel.Within != nil {
		expr += ".In(" + g.selector(*sel.Within) + ")"
	}
	return expr
}

// recordTarget picks the selector the generated test uses for the control sel picks in the dump: the
// gowt.ID the dump shows, or the class and text with the nearest ancestor ID, plus the TODO line for
// the missing ID. A selector that picks no control or several is recorded as it came.
func recordTarget(nodes []qa.Node, sel qa.Selector) target {
	ms := resolveNodes(nodes, sel)
	if len(ms) != 1 {
		return target{sel: sel}
	}
	m := ms[0]
	if m.node.ID != "" {
		return target{sel: qa.ID(m.node.ID)}
	}
	t := target{
		sel:  classAndText(m.node),
		todo: fmt.Sprintf("// TODO: gowt.ID(%q) on this control in %s", idHint(m.node), m.node.Class),
	}
	if m.parent != "" {
		parent := qa.ID(m.parent)
		t.sel.Within = &parent
	}
	return t
}

// classAndText is the selector of a control without a gowt.ID: its class and its text, or its value
// when the text is empty. A text that starts with "~" matches a part, so it cannot name the control
// and the class alone is left.
func classAndText(n qa.Node) qa.Selector {
	s := qa.Selector{Class: n.Class}
	switch {
	case n.Text != "" && !strings.HasPrefix(n.Text, "~"):
		s.Text = n.Text
	case n.Value != "" && !strings.HasPrefix(n.Value, "~"):
		s.Text = n.Value
	}
	return s
}

// idHint suggests the gowt.ID of a control: the words of its text, else its class, lower case and
// joined by dashes.
func idHint(n qa.Node) string {
	text := n.Text
	if text == "" || strings.HasPrefix(text, "~") {
		text = n.Value
	}
	if text == "" || strings.HasPrefix(text, "~") {
		text = n.Class
	}
	var words []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			word.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	if len(words) == 0 {
		return "id"
	}
	return strings.Join(words, "-")
}

// nodeMatch is one control a selector picks, with the ID of its nearest ancestor that has one.
type nodeMatch struct {
	node   qa.Node
	parent string
}

// resolveNodes finds the controls sel picks in a dump, with the rules of internal/qatree: every field
// given must match, Text compares with the text and the value of a control, a leading "~" matches a
// part, and Within narrows the search to the descendants of the one control it picks.
func resolveNodes(nodes []qa.Node, sel qa.Selector) []nodeMatch {
	var out []nodeMatch
	if sel.Within != nil {
		in := resolveNodes(nodes, *sel.Within)
		if len(in) != 1 {
			return nil
		}
		parent := in[0].node.ID
		if parent == "" {
			parent = in[0].parent
		}
		for _, c := range in[0].node.Children {
			collectNodes(c, sel, parent, &out)
		}
		return out
	}
	for _, n := range nodes {
		collectNodes(n, sel, "", &out)
	}
	return out
}

// collectNodes appends the nodes of the tree that match sel; parent is the ID of the nearest
// ancestor that has one.
func collectNodes(n qa.Node, sel qa.Selector, parent string, out *[]nodeMatch) {
	if matchNode(n, sel) {
		*out = append(*out, nodeMatch{node: n, parent: parent})
	}
	if n.ID != "" {
		parent = n.ID
	}
	for _, c := range n.Children {
		collectNodes(c, sel, parent, out)
	}
}

// matchNode reports whether n is a control sel picks.
func matchNode(n qa.Node, sel qa.Selector) bool {
	if sel.ID != "" && sel.ID != n.ID || sel.Class != "" && sel.Class != n.Class {
		return false
	}
	switch {
	case sel.Text == "":
		return true
	case strings.HasPrefix(sel.Text, "~"):
		part := sel.Text[1:]
		return strings.Contains(n.Text, part) || strings.Contains(n.Value, part)
	}
	return sel.Text == n.Text || sel.Text == n.Value
}

// argsLiteral renders the arguments of a call as a Go literal of type any, or "" when there are
// none.
func argsLiteral(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	return goLiteral(raw)
}

// goLiteral renders a JSON value as a Go literal of type any. Object keys are sorted, so the same
// arguments always render the same source.
func goLiteral(raw json.RawMessage) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", fmt.Errorf("args: %w", err)
	}
	return literal(v)
}

func literal(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "nil", nil
	case bool:
		return strconv.FormatBool(x), nil
	case string:
		return strconv.Quote(x), nil
	case json.Number:
		return x.String(), nil
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			s, err := literal(e)
			if err != nil {
				return "", err
			}
			parts[i] = s
		}
		return "[]any{" + strings.Join(parts, ", ") + "}", nil
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			s, err := literal(x[k])
			if err != nil {
				return "", err
			}
			parts[i] = strconv.Quote(k) + ": " + s
		}
		return "map[string]any{" + strings.Join(parts, ", ") + "}", nil
	}
	return "", fmt.Errorf("args: %T is not a JSON value", v)
}

// argString reads a string argument of an action.
func argString(raw json.RawMessage, key string) (string, bool) {
	v, ok := argField(raw, key)
	if !ok {
		return "", false
	}
	var s string
	if json.Unmarshal(v, &s) != nil {
		return "", false
	}
	return s, true
}

// argBool reads a bool argument of an action.
func argBool(raw json.RawMessage, key string) (bool, bool) {
	v, ok := argField(raw, key)
	if !ok {
		return false, false
	}
	var b bool
	if json.Unmarshal(v, &b) != nil {
		return false, false
	}
	return b, true
}

// argInt reads an integer argument of an action.
func argInt(raw json.RawMessage, key string) (int, bool) {
	v, ok := argField(raw, key)
	if !ok {
		return 0, false
	}
	var n int
	if json.Unmarshal(v, &n) != nil {
		return 0, false
	}
	return n, true
}

// argField is one field of the arguments object.
func argField(raw json.RawMessage, key string) (json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return nil, false
	}
	v, ok := m[key]
	return v, ok
}
