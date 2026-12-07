package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeApp is the QA server of an app that is not running: a unix socket that speaks the qa
// protocol, answers what a test sets, and records every command and its arguments.
type fakeApp struct {
	t   *testing.T
	ln  net.Listener
	dir string
	src string // the socket the tests dial

	mu      sync.Mutex
	cmds    []recorded
	nodes   []qa.Node
	jobs    []qa.Job
	dialogs []qa.Dialog
	shot    []byte
	fail    map[string]string // command -> the error the app answers with
}

// recorded is one command a tool sent to the app.
type recorded struct {
	cmd  string
	args json.RawMessage
}

// newFakeApp listens on a private socket and answers the protocol until the test ends.
func newFakeApp(t *testing.T) *fakeApp {
	t.Helper()
	dir, err := shortDir()
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeApp{t: t, dir: dir, src: filepath.Join(dir, "s"), fail: map[string]string{}}
	f.ln, err = net.Listen("unix", f.src)
	if err != nil {
		os.RemoveAll(dir)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		f.ln.Close()
		os.RemoveAll(dir)
	})
	go func() {
		for {
			c, err := f.ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

// serve answers one connection: one JSON request per line, one answer.
func (f *fakeApp) serve(c net.Conn) {
	defer c.Close()
	dec, enc := json.NewDecoder(c), json.NewEncoder(c)
	for {
		var req client.Request
		if err := dec.Decode(&req); err != nil {
			return
		}
		f.mu.Lock()
		f.cmds = append(f.cmds, recorded{cmd: req.Cmd, args: append(json.RawMessage(nil), req.Args...)})
		msg, bad := f.fail[req.Cmd]
		v, err := f.result(req.Cmd, req.Args)
		f.mu.Unlock()
		res := client.Response{ID: req.ID, OK: true}
		switch {
		case bad:
			res.OK, res.Error = false, msg
		case err != nil:
			res.OK, res.Error = false, err.Error()
		case v != nil:
			b, err := json.Marshal(v)
			if err != nil {
				res.OK, res.Error = false, err.Error()
			} else {
				res.Result = b
			}
		}
		if err := enc.Encode(res); err != nil {
			return
		}
	}
}

// result is the answer of one command; it holds the mutex of the fake.
func (f *fakeApp) result(cmd string, args json.RawMessage) (any, error) {
	switch cmd {
	case "ping":
		return map[string]any{"pid": os.Getpid(), "goos": "fake"}, nil
	case "dump":
		return f.nodes, nil
	case "jobs":
		return f.jobs, nil
	case "dialogs":
		return f.dialogs, nil
	case "shot":
		return map[string]string{"png": base64.StdEncoding.EncodeToString(f.shot)}, nil
	case "state":
		var a struct{ Name string }
		json.Unmarshal(args, &a)
		if a.Name != "who" {
			return nil, errors.New("state: no handler " + `"` + a.Name + `"`)
		}
		return map[string]any{"name": "Ada"}, nil
	case "act", "settle", "answer", "quit":
		return nil, nil // these answer with no result
	}
	return nil, errors.New("unknown command " + `"` + cmd + `"`)
}

// connect attaches the app of the bridge to the fake, as --attach does.
func (f *fakeApp) connect(t *testing.T) *app {
	t.Helper()
	a, err := attach(f.src)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.stop)
	f.take() // the ping of attach is no business of the test
	return a
}

// take returns and forgets the commands recorded so far.
func (f *fakeApp) take() []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.cmds
	f.cmds = nil
	return out
}

// session serves the tools of a over an in-memory MCP connection and returns the client side.
func session(t *testing.T, a *app) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	srv := newServer(a)
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := c.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// callTool calls one tool and fails the test when the protocol itself fails.
func callTool(t *testing.T, cs *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// texts joins the text content of a tool result.
func texts(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	var out string
	for _, c := range res.Content {
		tc, ok := c.(*mcp.TextContent)
		if !ok {
			t.Fatalf("content %T is not text", c)
		}
		out += tc.Text
	}
	return out
}

// sampleTree is the dump the fake app answers with in the tool tests.
func sampleTree() []qa.Node {
	unchecked := false
	return []qa.Node{{
		Class: "Shell", ID: "main", Text: "QA sample", Enabled: true, Visible: true,
		Children: []qa.Node{
			{Class: "Text", ID: "name", Value: "Ada", Enabled: true, Visible: true, Focused: true},
			{Class: "Button", ID: "ok", Text: "OK", Enabled: false, Visible: true, Checked: &unchecked},
		},
	}}
}

const sampleText = `Shell#main "QA sample"
  Text#name value="Ada" [focused]
  Button#ok "OK" [disabled unchecked]
`

func TestToolSnapshot(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "snapshot", map[string]any{})
	if got := texts(t, res); got != sampleText {
		t.Errorf("snapshot text:\n%s\nwant:\n%s", got, sampleText)
	}
	if res.IsError {
		t.Errorf("snapshot is an error: %v", res)
	}
	if got := f.take(); len(got) != 1 || got[0].cmd != "dump" {
		t.Errorf("commands %v, want one dump", got)
	}
}

func TestToolActSendsSelectorAndAnswersWithSnapshot(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "act", map[string]any{
		"selector": map[string]any{"id": "ok"},
		"action":   "click",
		"args":     map[string]any{},
	})
	if res.IsError {
		t.Fatalf("act is an error: %s", texts(t, res))
	}
	if got := texts(t, res); got != sampleText {
		t.Errorf("act text:\n%s\nwant the snapshot:\n%s", got, sampleText)
	}
	cmds := f.take()
	if len(cmds) != 2 || cmds[0].cmd != "act" || cmds[1].cmd != "dump" {
		t.Fatalf("commands %v, want act then dump", cmds)
	}
	var sent struct {
		Selector  qa.Selector     `json:"selector"`
		Action    string          `json:"action"`
		Args      json.RawMessage `json:"args"`
		Settle    *bool           `json:"settle"`
		TimeoutMS int             `json:"timeout_ms"`
	}
	if err := json.Unmarshal(cmds[0].args, &sent); err != nil {
		t.Fatalf("act arguments %s: %v", cmds[0].args, err)
	}
	if sent.Selector.ID != "ok" || sent.Action != "click" {
		t.Errorf("act sent selector %q, action %q", sent.Selector.ID, sent.Action)
	}
	if sent.Settle != nil || sent.TimeoutMS != 0 {
		t.Errorf("act sent settle %v, timeout %d; the app defaults are wanted", sent.Settle, sent.TimeoutMS)
	}
}

func TestToolActError(t *testing.T) {
	f := newFakeApp(t)
	f.fail["act"] = "qatree: Button 0.1: not visible"
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "act", map[string]any{"selector": map[string]any{"id": "ok"}, "action": "click"})
	if !res.IsError {
		t.Fatalf("act is not an error: %v", res)
	}
	if got := texts(t, res); got != "qatree: Button 0.1: not visible" {
		t.Errorf("act error %q", got)
	}
	if cmds := f.take(); len(cmds) != 1 || cmds[0].cmd != "act" {
		t.Errorf("commands %v, want the act alone: no snapshot after a failed action", cmds)
	}
}

func TestToolSettle(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "settle", map[string]any{"timeout_ms": 250})
	if got := texts(t, res); got != sampleText {
		t.Errorf("settle text:\n%s\nwant the snapshot:\n%s", got, sampleText)
	}
	cmds := f.take()
	if len(cmds) != 2 || cmds[0].cmd != "settle" {
		t.Fatalf("commands %v, want settle then dump", cmds)
	}
	if string(cmds[0].args) != `{"timeout_ms":250}` {
		t.Errorf("settle arguments %s", cmds[0].args)
	}
}

func TestToolJobs(t *testing.T) {
	f := newFakeApp(t)
	f.jobs = []qa.Job{{Name: "index", Done: 1, Total: 3, ElapsedMS: 120, Text: "docs"}}
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "jobs", map[string]any{})
	if got, want := texts(t, res), "index 1/3 120ms \"docs\"\n"; got != want {
		t.Errorf("jobs text %q, want %q", got, want)
	}
}

func TestToolJobsEmpty(t *testing.T) {
	f := newFakeApp(t)
	cs := session(t, f.connect(t))

	if got, want := texts(t, callTool(t, cs, "jobs", nil)), "no jobs running or tracked\n"; got != want {
		t.Errorf("jobs text %q, want %q", got, want)
	}
}

func TestToolDialogsQueuesAnswer(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	f.dialogs = []qa.Dialog{{Kind: "confirm", Title: "Delete?", Reply: true}}
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "dialogs", map[string]any{
		"answer": map[string]any{"kind": "confirm", "reply": true},
	})
	if res.IsError {
		t.Fatalf("dialogs is an error: %s", texts(t, res))
	}
	if got, want := texts(t, res), "confirm \"Delete?\" reply=true\n"+sampleText; got != want {
		t.Errorf("dialogs text %q, want %q", got, want)
	}
	cmds := f.take()
	if len(cmds) != 3 || cmds[0].cmd != "answer" || cmds[1].cmd != "dialogs" || cmds[2].cmd != "dump" {
		t.Fatalf("commands %v, want answer, dialogs, dump", cmds)
	}
	if string(cmds[0].args) != `{"kind":"confirm","reply":true,"cancel":false}` {
		t.Errorf("answer arguments %s", cmds[0].args)
	}
	if string(cmds[1].args) != `{"clear":false}` {
		t.Errorf("dialogs arguments %s", cmds[1].args)
	}
}

func TestToolState(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "state", map[string]any{"name": "who"})
	if res.IsError {
		t.Fatalf("state is an error: %s", texts(t, res))
	}
	if got, want := texts(t, res), "state who: {\"name\":\"Ada\"}\n"+sampleText; got != want {
		t.Errorf("state text %q, want %q", got, want)
	}
	cmds := f.take()
	if len(cmds) != 2 || cmds[0].cmd != "state" {
		t.Fatalf("commands %v, want state then dump", cmds)
	}
	if string(cmds[0].args) != `{"name":"who","args":null}` {
		t.Errorf("state arguments %s", cmds[0].args)
	}
}

func TestToolStateUnknownHandler(t *testing.T) {
	f := newFakeApp(t)
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "state", map[string]any{"name": "nope"})
	if !res.IsError {
		t.Fatalf("state of an unknown handler is not an error: %v", res)
	}
	if got, want := texts(t, res), `state: no handler "nope"`; got != want {
		t.Errorf("state error %q, want %q", got, want)
	}
}

func TestToolScreenshot(t *testing.T) {
	f := newFakeApp(t)
	f.shot = []byte{0x89, 'P', 'N', 'G', '\r', '\n'}
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "screenshot", map[string]any{})
	if res.IsError {
		t.Fatalf("screenshot is an error: %s", texts(t, res))
	}
	if len(res.Content) != 1 {
		t.Fatalf("screenshot content %v, want one image", res.Content)
	}
	img, ok := res.Content[0].(*mcp.ImageContent)
	if !ok {
		t.Fatalf("screenshot content is %T, want an image", res.Content[0])
	}
	if img.MIMEType != "image/png" {
		t.Errorf("screenshot type %q", img.MIMEType)
	}
	if string(img.Data) != string(f.shot) {
		t.Errorf("screenshot data %x, want %x", img.Data, f.shot)
	}
	cmds := f.take()
	if len(cmds) != 1 || cmds[0].cmd != "shot" {
		t.Fatalf("commands %v, want one shot", cmds)
	}
	if got, want := string(cmds[0].args), `{"window":0,"title":"","selector":null}`; got != want {
		t.Errorf("shot arguments %s, want %s", got, want)
	}
}

func TestToolList(t *testing.T) {
	f := newFakeApp(t)
	cs := session(t, f.connect(t))

	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"act", "dialogs", "expect_checked", "expect_text", "expect_visible", "jobs", "screenshot", "settle", "snapshot", "state", "test_source"}
	var got []string
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
		var schema struct {
			Type       string                     `json:"type"`
			Properties map[string]json.RawMessage `json:"properties"`
		}
		b, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("%s schema: %v", tool.Name, err)
		}
		if err := json.Unmarshal(b, &schema); err != nil {
			t.Fatalf("%s schema %s: %v", tool.Name, b, err)
		}
		if schema.Type != "object" || schema.Properties == nil {
			t.Errorf("%s schema %s, want an object with properties", tool.Name, b)
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("tools %q, want %q", got, want)
	}
}

func TestToolExpectText(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	res := callTool(t, cs, "expect_text", map[string]any{
		"selector": map[string]any{"id": "name"},
		"text":     "Ada",
	})
	if res.IsError {
		t.Fatalf("expect_text is an error: %s", texts(t, res))
	}
	if got, want := texts(t, res), "Text value \"Ada\": text \"Ada\"\n"; got != want {
		t.Errorf("expect_text text %q, want %q", got, want)
	}
	if got := f.take(); len(got) != 1 || got[0].cmd != "dump" {
		t.Errorf("commands %v, want one dump", got)
	}

	res = callTool(t, cs, "expect_text", map[string]any{
		"selector": map[string]any{"id": "name"},
		"text":     "Bob",
	})
	if !res.IsError {
		t.Errorf("expect_text of the wrong text is not an error: %s", texts(t, res))
	}
}

func TestToolExpectVisible(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	if res := callTool(t, cs, "expect_visible", map[string]any{"selector": map[string]any{"id": "ok"}}); res.IsError {
		t.Fatalf("expect_visible of a visible control is an error: %s", texts(t, res))
	}
	if res := callTool(t, cs, "expect_visible", map[string]any{
		"selector": map[string]any{"id": "ok"},
		"visible":  false,
	}); !res.IsError {
		t.Errorf("expect_visible of the wrong flag is not an error: %s", texts(t, res))
	}
}

func TestToolExpectChecked(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	if res := callTool(t, cs, "expect_checked", map[string]any{
		"selector": map[string]any{"id": "ok"},
		"checked":  false,
	}); res.IsError {
		t.Fatalf("expect_checked of an unchecked control is an error: %s", texts(t, res))
	}
	res := callTool(t, cs, "expect_checked", map[string]any{
		"selector": map[string]any{"id": "ok"},
		"checked":  true,
	})
	if !res.IsError {
		t.Errorf("expect_checked of the wrong flag is not an error: %s", texts(t, res))
	}
	res = callTool(t, cs, "expect_checked", map[string]any{"selector": map[string]any{"id": "name"}})
	if want := "not a check control"; !res.IsError || !strings.Contains(texts(t, res), want) {
		t.Errorf("expect_checked of a text field: %s, want an error with %q", texts(t, res), want)
	}
}

// toolRecordTree is the tree of the recording tool test: a control with a gowt.ID, and one without.
func toolRecordTree() []qa.Node {
	return []qa.Node{{
		Class: "Shell", ID: "main", Text: "Record", Enabled: true, Visible: true,
		Children: []qa.Node{
			{Class: "Text", ID: "name", Value: "Ada", Enabled: true, Visible: true},
			{Class: "Button", Text: "Greet", Enabled: true, Visible: true},
		},
	}}
}

func TestToolRecording(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = toolRecordTree()
	cs := session(t, f.connect(t))

	// The client names the text field by its class and text: the dump holds its gowt.ID.
	if res := callTool(t, cs, "act", map[string]any{
		"selector": map[string]any{"class": "Text", "text": "Ada"},
		"action":   "type",
		"args":     map[string]any{"text": "Ada"},
	}); res.IsError {
		t.Fatalf("act type is an error: %s", texts(t, res))
	}
	if res := callTool(t, cs, "act", map[string]any{
		"selector": map[string]any{"text": "Greet"},
		"action":   "click",
	}); res.IsError {
		t.Fatalf("act click is an error: %s", texts(t, res))
	}
	if res := callTool(t, cs, "expect_visible", map[string]any{"selector": map[string]any{"id": "name"}}); res.IsError {
		t.Fatalf("expect_visible is an error: %s", texts(t, res))
	}

	res := callTool(t, cs, "test_source", map[string]any{})
	if res.IsError {
		t.Fatalf("test_source is an error: %s", texts(t, res))
	}
	src := texts(t, res)
	if _, err := parser.ParseFile(token.NewFileSet(), "recorded_test.go", src, parser.AllErrors); err != nil {
		t.Fatalf("the generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		"package qa_test",
		`"github.com/haiodo/gowt/qa/qatest"`,
		"func TestRecorded(t *testing.T) {",
		"app := qatest.App(t)",
		`// Recorded by gowt-mcp in the QA session with ` + f.src + ": 3 steps",
		`app.Find(qa.ID("name")).Type("Ada")`,
		`// TODO: gowt.ID("greet") on this control in Button`,
		`app.Find(qa.Selector{Class: "Button", Text: "Greet"}.In(qa.ID("main"))).Click()`,
		`if n := app.Find(qa.ID("name")).Node(); n.Visible != true {`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the generated source has no %q:\n%s", want, src)
		}
	}
}

func TestToolTestSourceClears(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	if res := callTool(t, cs, "test_source", map[string]any{}); !res.IsError {
		t.Errorf("test_source of an empty scenario is not an error: %s", texts(t, res))
	}
	callTool(t, cs, "settle", map[string]any{})
	if res := callTool(t, cs, "test_source", map[string]any{}); res.IsError {
		t.Fatalf("test_source is an error: %s", texts(t, res))
	}
	if res := callTool(t, cs, "test_source", map[string]any{"clear": true}); res.IsError {
		t.Fatalf("test_source with clear is an error: %s", texts(t, res))
	}
	if res := callTool(t, cs, "test_source", map[string]any{}); !res.IsError {
		t.Errorf("the scenario was not cleared: %s", texts(t, res))
	}
}

func TestToolDialogsClearsBeforeAnswering(t *testing.T) {
	f := newFakeApp(t)
	f.nodes = sampleTree()
	cs := session(t, f.connect(t))

	callTool(t, cs, "dialogs", map[string]any{
		"clear":  true,
		"answer": map[string]any{"kind": "message", "reply": "OK"},
	})
	cmds := f.take()
	if len(cmds) != 4 || cmds[0].cmd != "dialogs" || cmds[1].cmd != "answer" || cmds[2].cmd != "dialogs" {
		t.Fatalf("commands %v, want dialogs(clear), answer, dialogs, dump", cmds)
	}
	if string(cmds[0].args) != `{"clear":true}` {
		t.Errorf("clear arguments %s", cmds[0].args)
	}
	if string(cmds[2].args) != `{"clear":false}` {
		t.Errorf("listing arguments %s", cmds[2].args)
	}
}

func TestAttachWithoutApp(t *testing.T) {
	dir, err := shortDir()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if _, err := attach(filepath.Join(dir, "none")); err == nil {
		t.Fatal("attach to a socket without an app succeeded")
	} else if !strings.Contains(err.Error(), "-tags gowtqa") {
		t.Errorf("attach error %q, want a hint about the QA build", err)
	}
}
