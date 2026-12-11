package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// server is the tools of one MCP session over the app.
type server struct {
	app *app
	rec *recorder // the scenario the tools record for test_source
}

const instructions = `Drives a gowt app through its QA protocol.

snapshot prints the widget tree as text: one line per control, indented by depth, with its swt class,
#id, text, value and state flags. Selectors name those controls by id, class or text.

settle waits until the app is quiet: no pending layout, timers or tracked jobs, and two dumps in a row
equal. Call it after an action that starts something and before a snapshot you expect to have changed.

act runs one semantic action on a control: click, type, check, select, activate, expand, collapse,
focus, close, scroll, scrollevent, pinch, pointer, drag, key. It settles by default and answers with a
fresh snapshot.

dialogs lists the dialogs the app asked for. A dialog the app opens without a scripted answer is
cancelled, and the action that opened it fails saying so; queue an answer first with the answer field
of dialogs.

screenshot returns a PNG of one window. jobs lists the jobs and tracks the app runs. state calls a
handler the app registered with qa.Handle.

The bridge records the scenario as it runs: every act, settle and state call and every passed
check stays in memory, and test_source prints the lot as a qatest _test.go. A recorded control gets
the gowt.ID the dump shows; a control without one is picked by class and text with a TODO line
naming the gowt.ID to add. test_source with clear starts a new scenario.`

// The selector object of a tool schema: the fields of qa.Selector.
const selectorSchema = `{
  "type": "object",
  "description": "picks controls; every field given must match, an absent field matches anything",
  "properties": {
    "id": {"type": "string", "description": "the gowt.ID of the control, as #id in a snapshot"},
    "class": {"type": "string", "description": "an swt class from a snapshot: Button, Text, TableItem, ..."},
    "text": {"type": "string", "description": "the text or value of the control; a leading ~ matches a part"},
    "within": {"type": "object", "description": "narrow the search to the subtree of the one control this selector picks; same fields"}
  }
}`

// The actions internal/qatree.Act takes, with the args each reads.
const actionNames = `"click", "type", "check", "select", "activate", "expand", "collapse", "focus", "close", "scroll", "scrollevent", "pinch", "pointer", "drag", "key"`

const actArgsDoc = `args of the action, an object; the fields each action reads:
click, activate, expand, collapse, focus, close, scroll and key of a cell need {} (key needs {"keys": "Mod+S"}).
type: {"text": "hi"}; check: {"on": true} (default true); select: {"index": 2} or {"text": "a row"}.
scroll: {"to": selector} or {"dx": 0, "dy": 3} and optionally {"x", "y"}.
scrollevent: {"x", "y", "dx", "dy", "precise", "phase", "momentum", "mods"}.
pinch: {"x", "y", "magnification", "phase", "mods"}.
pointer: {"kind": "down|move|up|enter|exit|hover|click", "x", "y", "button", "count", "mods", "tox", "toy", "steps"}.
drag: {"to": selector} and optionally {"x", "y"} in the source`

// newServer registers the tools over the app.
func newServer(a *app) *mcp.Server {
	s := &server{app: a, rec: &recorder{origin: a.origin, binary: a.binary}}
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "gowt-mcp",
		Title:   "gowt QA driver",
		Version: version,
	}, &mcp.ServerOptions{Instructions: instructions})
	srv.AddTool(&mcp.Tool{
		Name:        "snapshot",
		Description: "Dump the widget tree of every window as text: class, #id, text, value and state flags, one node per line, indented by depth.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "max_nodes": {"type": "integer", "minimum": 1, "description": "cap on the nodes of the dump, default ` + fmt.Sprint(defaultMaxNodes) + `; the last line counts what was left out"}
  }
}`),
	}, s.snapshot)
	srv.AddTool(&mcp.Tool{
		Name:        "act",
		Description: "Run one semantic action on the control a selector picks, settle, and answer with a fresh snapshot.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "selector": ` + selectorSchema + `,
    "action": {"type": "string", "enum": [` + actionNames + `], "description": "the action to run"},
    "args": {"type": "object", "description": ` + jsonString(actArgsDoc) + `},
    "settle": {"type": "boolean", "description": "wait until the app is quiet before the snapshot; default true"},
    "timeout_ms": {"type": "integer", "description": "how long settle may wait, default 5000"}
  },
  "required": ["selector", "action"]
}`),
	}, s.act)
	srv.AddTool(&mcp.Tool{
		Name:        "settle",
		Description: "Wait until the app is quiet: nothing pending and two dumps in a row equal. Answers with a fresh snapshot.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "timeout_ms": {"type": "integer", "description": "how long to wait for quiet, default 5000"}
  }
}`),
	}, s.settle)
	srv.AddTool(&mcp.Tool{
		Name:        "dialogs",
		Description: "List the dialogs the app asked for since the last clear, queue the answer to the next one of a kind, or clear the record. With answer or clear also answers with a fresh snapshot.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "clear": {"type": "boolean", "description": "drop the record, the queued answers and the dialog failures"},
    "answer": {"type": "object", "description": "queue the answer for the next dialog of this kind, which is the dialog the action about to run will open",
      "properties": {
        "kind": {"type": "string", "enum": ["message", "confirm", "prompt", "file", "dir", "color", "font", "print"], "description": "the dialog kind"},
        "cancel": {"type": "boolean", "description": "answer as the user who dismissed the dialog"},
        "reply": {"description": "the reply: a button name for message, a bool for confirm, the text of the field for prompt, a path (or a list of paths for multi) for file, a path for dir, \"#rrggbb\" for color, a font object for font, a PDF path for print"}
      },
      "required": ["kind"]}
  }
}`),
	}, s.dialogs)
	srv.AddTool(&mcp.Tool{
		Name:        "jobs",
		Description: "List the jobs and tracks the app runs: name, progress, elapsed time and text.",
		InputSchema: json.RawMessage(`{"type": "object", "properties": {}}`),
	}, s.jobs)
	srv.AddTool(&mcp.Tool{
		Name:        "screenshot",
		Description: "Take a PNG of one window: the one a selector picks, the one with this title, or the one at this index.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "window": {"type": "integer", "description": "the index of the window, default 0"},
    "title": {"type": "string", "description": "the title of the window"},
    "selector": ` + selectorSchema + `
  }
}`),
	}, s.screenshot)
	srv.AddTool(&mcp.Tool{
		Name:        "state",
		Description: "Call the handler the app registered with qa.Handle under this name and answer with its value and a fresh snapshot.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "name": {"type": "string", "description": "the handler name, as qa.Handle registered it"},
    "args": {"type": "object", "description": "the arguments the handler reads"}
  },
  "required": ["name"]
}`),
	}, s.state)
	srv.AddTool(&mcp.Tool{
		Name:        "expect_text",
		Description: "Check that the control a selector picks shows this text in its text or its value, and record the check for test_source.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "selector": ` + selectorSchema + `,
    "text": {"type": "string", "description": "the text or value the control must show"}
  },
  "required": ["selector", "text"]
}`),
	}, s.expectText)
	srv.AddTool(&mcp.Tool{
		Name:        "expect_visible",
		Description: "Check that the control a selector picks is visible, or hidden with visible false, and record the check for test_source.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "selector": ` + selectorSchema + `,
    "visible": {"type": "boolean", "description": "the state the control must be in, default true"}
  },
  "required": ["selector"]
}`),
	}, s.expectVisible)
	srv.AddTool(&mcp.Tool{
		Name:        "expect_checked",
		Description: "Check that the control a selector picks is checked, or unchecked with checked false, and record the check for test_source.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "selector": ` + selectorSchema + `,
    "checked": {"type": "boolean", "description": "the state the control must be in, default true"}
  },
  "required": ["selector"]
}`),
	}, s.expectChecked)
	srv.AddTool(&mcp.Tool{
		Name:        "test_source",
		Description: "Print the recorded scenario as a qatest _test.go: package, imports and TestRecorded with one call per recorded action and check.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "clear": {"type": "boolean", "description": "drop the recorded steps after printing them, to start a new scenario; default false"}
  }
}`),
	}, s.testSource)
	return srv
}

// jsonString encodes s as a JSON string literal for the schema texts.
func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err) // a Go string always marshals
	}
	return string(b)
}

// args decodes the arguments of a call into v; absent arguments leave v alone.
func args(req *mcp.CallToolRequest, v any) error {
	raw := json.RawMessage(nil)
	if req.Params != nil {
		raw = req.Params.Arguments
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("arguments: %w", err)
	}
	return nil
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func errorResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// dumpText asks for the tree of every window and renders it.
func (s *server) dumpText(maxNodes int) (string, error) {
	nodes, err := s.tree()
	if err != nil {
		return "", err
	}
	return renderDump(nodes, maxNodes), nil
}

// tree asks the app for the tree of every window. The tools that record a selector read the control
// they picked from this dump, so the gowt.ID in the generated test is the one the app shows.
func (s *server) tree() ([]qa.Node, error) {
	raw, err := s.app.call("dump", nil, callTimeout)
	if err != nil {
		return nil, fmt.Errorf("dump: %w", err)
	}
	var nodes []qa.Node
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, fmt.Errorf("dump: %w", err)
	}
	return nodes, nil
}

// appended is a tool answer: its own text, then the snapshot the app is in after it.
func (s *server) appended(text string) *mcp.CallToolResult {
	dump, err := s.dumpText(defaultMaxNodes)
	if err != nil {
		return errorResult(err)
	}
	return textResult(text + dump)
}

func (s *server) snapshot(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		MaxNodes int `json:"max_nodes"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	dump, err := s.dumpText(in.MaxNodes)
	if err != nil {
		return errorResult(err), nil
	}
	return textResult(dump), nil
}

func (s *server) act(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Selector  qa.Selector     `json:"selector"`
		Action    string          `json:"action"`
		Args      json.RawMessage `json:"args"`
		Settle    *bool           `json:"settle"`
		TimeoutMS int             `json:"timeout_ms"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	if in.Action == "" {
		return errorResult(fmt.Errorf("act: no action")), nil
	}
	// The selector and the action args go to the app as they came: it owns their format.
	if _, err := s.app.call("act", in, callTimeout); err != nil {
		return errorResult(err), nil
	}
	nodes, err := s.tree()
	if err != nil {
		return errorResult(err), nil
	}
	s.rec.act(in.Action, in.Args, recordTarget(nodes, in.Selector), in.Settle != nil && !*in.Settle)
	return textResult(renderDump(nodes, defaultMaxNodes)), nil
}

func (s *server) settle(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		TimeoutMS int `json:"timeout_ms"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	if _, err := s.app.call("settle", in, callTimeout); err != nil {
		return errorResult(err), nil
	}
	s.rec.settle()
	return s.appended(""), nil
}

// dialogsArgs is the argument of the "dialogs" command.
type dialogsArgs struct {
	Clear bool `json:"clear"`
}

func (s *server) dialogs(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Clear  bool `json:"clear"`
		Answer *struct {
			Kind   string          `json:"kind"`
			Reply  json.RawMessage `json:"reply"`
			Cancel bool            `json:"cancel"`
		} `json:"answer"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	// Clear first: the dialogs command drops the queued answers too, and the answer queued below
	// must survive it.
	if in.Clear {
		if _, err := s.app.call("dialogs", dialogsArgs{Clear: true}, callTimeout); err != nil {
			return errorResult(err), nil
		}
	}
	if in.Answer != nil {
		if _, err := s.app.call("answer", in.Answer, callTimeout); err != nil {
			return errorResult(err), nil
		}
	}
	raw, err := s.app.call("dialogs", dialogsArgs{}, callTimeout)
	if err != nil {
		return errorResult(err), nil
	}
	var ds []qa.Dialog
	if err := json.Unmarshal(raw, &ds); err != nil {
		return errorResult(fmt.Errorf("dialogs: %w", err)), nil
	}
	return s.appended(renderDialogs(ds)), nil
}

func (s *server) jobs(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	raw, err := s.app.call("jobs", nil, callTimeout)
	if err != nil {
		return errorResult(err), nil
	}
	var js []qa.Job
	if err := json.Unmarshal(raw, &js); err != nil {
		return errorResult(fmt.Errorf("jobs: %w", err)), nil
	}
	return textResult(renderJobs(js)), nil
}

func (s *server) screenshot(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Window   int          `json:"window"`
		Title    string       `json:"title"`
		Selector *qa.Selector `json:"selector"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	raw, err := s.app.call("shot", in, callTimeout)
	if err != nil {
		return errorResult(err), nil
	}
	png, err := client.ShotPNG(raw)
	if err != nil {
		return errorResult(fmt.Errorf("shot: %w", err)), nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: png, MIMEType: "image/png"}}}, nil
}

func (s *server) state(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	if in.Name == "" {
		return errorResult(fmt.Errorf("state: no handler name")), nil
	}
	raw, err := s.app.call("state", in, callTimeout)
	if err != nil {
		return errorResult(err), nil
	}
	s.rec.state(in.Name, in.Args)
	return s.appended("state " + in.Name + ": " + compactJSON(raw) + "\n"), nil
}

// expectText checks the text of the control a selector picks and records the check.
func (s *server) expectText(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Selector qa.Selector `json:"selector"`
		Text     string      `json:"text"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	nodes, n, err := s.oneControl(in.Selector, "expect_text")
	if err != nil {
		return errorResult(err), nil
	}
	if n.Text != in.Text && n.Value != in.Text {
		return errorResult(fmt.Errorf("expect_text: %s: text %q value %q, want %q", controlName(n), n.Text, n.Value, in.Text)), nil
	}
	s.rec.expect("expect_text", recordTarget(nodes, in.Selector), in.Text, true)
	return textResult(fmt.Sprintf("%s: text %q\n", controlName(n), in.Text)), nil
}

// expectVisible checks the visible flag of the control a selector picks and records the check.
func (s *server) expectVisible(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Selector qa.Selector `json:"selector"`
		Visible  *bool       `json:"visible"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	want := in.Visible == nil || *in.Visible
	nodes, n, err := s.oneControl(in.Selector, "expect_visible")
	if err != nil {
		return errorResult(err), nil
	}
	if n.Visible != want {
		return errorResult(fmt.Errorf("expect_visible: %s: visible %v, want %v", controlName(n), n.Visible, want)), nil
	}
	s.rec.expect("expect_visible", recordTarget(nodes, in.Selector), "", want)
	return textResult(fmt.Sprintf("%s: visible %v\n", controlName(n), want)), nil
}

// expectChecked checks the checked flag of the control a selector picks and records the check.
func (s *server) expectChecked(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Selector qa.Selector `json:"selector"`
		Checked  *bool       `json:"checked"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	want := in.Checked == nil || *in.Checked
	nodes, n, err := s.oneControl(in.Selector, "expect_checked")
	if err != nil {
		return errorResult(err), nil
	}
	if n.Checked == nil {
		return errorResult(fmt.Errorf("expect_checked: %s: not a check control", controlName(n))), nil
	}
	if *n.Checked != want {
		return errorResult(fmt.Errorf("expect_checked: %s: checked %v, want %v", controlName(n), *n.Checked, want)), nil
	}
	s.rec.expect("expect_checked", recordTarget(nodes, in.Selector), "", want)
	return textResult(fmt.Sprintf("%s: checked %v\n", controlName(n), want)), nil
}

// testSource prints the recorded scenario as a qatest test file, and clears it on request.
func (s *server) testSource(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Clear bool `json:"clear"`
	}
	if err := args(req, &in); err != nil {
		return errorResult(err), nil
	}
	src, err := s.rec.source()
	if err != nil {
		return errorResult(err), nil
	}
	if in.Clear {
		s.rec.clear()
	}
	return textResult(src), nil
}

// controlName names a control in a tool result: class and its text or value.
func controlName(n qa.Node) string {
	switch {
	case n.Text != "":
		return n.Class + " " + strconv.Quote(n.Text)
	case n.Value != "":
		return n.Class + " value " + strconv.Quote(n.Value)
	case n.ID != "":
		return n.Class + "#" + n.ID
	}
	return n.Class
}

// oneControl reads the tree and answers the one control a selector picks, with that tree: the
// recorded selector comes from it, not from the fields of the selector the client sent.
func (s *server) oneControl(sel qa.Selector, tool string) ([]qa.Node, qa.Node, error) {
	nodes, err := s.tree()
	if err != nil {
		return nil, qa.Node{}, err
	}
	ms := resolveNodes(nodes, sel)
	if len(ms) != 1 {
		return nil, qa.Node{}, fmt.Errorf("%s: %s matches %d controls, want 1", tool, compactJSON(marshal(sel)), len(ms))
	}
	return nodes, ms[0].node, nil
}

// compactJSON renders a handler's answer on one line for the text of a tool result.
func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "null"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(raw)
	}
	return string(b)
}

// renderJobs renders the jobs of the app, one line each.
func renderJobs(jobs []qa.Job) string {
	if len(jobs) == 0 {
		return "no jobs running or tracked\n"
	}
	var b strings.Builder
	for _, j := range jobs {
		b.WriteString(j.Name)
		if j.Background {
			b.WriteString(" background")
		}
		if j.Track {
			b.WriteString(" track")
		}
		if j.Total > 0 {
			fmt.Fprintf(&b, " %d/%d", j.Done, j.Total)
		}
		if j.ElapsedMS > 0 {
			fmt.Fprintf(&b, " %dms", j.ElapsedMS)
		}
		if j.Text != "" {
			fmt.Fprintf(&b, " %q", clip(j.Text, valueLimit))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// renderDialogs renders the dialogs the app asked for, one line each.
func renderDialogs(ds []qa.Dialog) string {
	if len(ds) == 0 {
		return "no dialogs\n"
	}
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.Kind)
		if d.Title != "" {
			fmt.Fprintf(&b, " %q", clip(d.Title, valueLimit))
		}
		if d.Message != "" {
			fmt.Fprintf(&b, " message=%q", clip(d.Message, valueLimit))
		}
		if len(d.Buttons) > 0 {
			fmt.Fprintf(&b, " buttons=%s", strings.Join(d.Buttons, ","))
		}
		if d.Save {
			b.WriteString(" save")
		}
		if d.Multi {
			b.WriteString(" multi")
		}
		if d.Dir != "" {
			fmt.Fprintf(&b, " dir=%q", d.Dir)
		}
		if d.Name != "" {
			fmt.Fprintf(&b, " name=%q", d.Name)
		}
		switch {
		case d.Unanswered:
			b.WriteString(" unanswered (the app got Cancel)")
		case d.Cancel:
			b.WriteString(" cancelled")
		case d.Reply != nil:
			fmt.Fprintf(&b, " reply=%s", compactJSON(marshal(d.Reply)))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// marshal encodes a reply the app records as any.
func marshal(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(fmt.Sprintf("%q", fmt.Sprint(v)))
	}
	return b
}
