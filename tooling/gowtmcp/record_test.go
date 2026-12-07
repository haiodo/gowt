package main

import (
	"encoding/json"
	"go/format"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/haiodo/gowt/qa"
)

// checked is the state of a check box the sample trees use.
func checkState(on bool) *bool { return &on }

// recordTree is a window with a control that has a gowt.ID and controls that have none.
func recordTree() []qa.Node {
	return []qa.Node{{
		Class: "Shell", ID: "main", Text: "QA sample", Enabled: true, Visible: true,
		Children: []qa.Node{
			{Class: "Text", ID: "name", Value: "Ada", Enabled: true, Visible: true},
			{Class: "Button", Text: "Greet", Enabled: true, Visible: true},
			{Class: "Button", ID: "ok", Text: "OK", Enabled: true, Visible: true, Checked: checkState(false)},
			{Class: "Label", Text: "Hello, Ada", Enabled: true, Visible: true},
		},
	}}
}

func TestRecordTargetUsesTheIDOfTheDump(t *testing.T) {
	got := recordTarget(recordTree(), qa.Selector{Class: "Button", Text: "OK"})
	if want := (target{sel: qa.ID("ok")}); got != want {
		t.Errorf("recordTarget = %+v, want %v", got, want)
	}
}

func TestRecordTargetFallsBackToClassAndText(t *testing.T) {
	got := recordTarget(recordTree(), qa.Selector{Text: "Greet"})
	want := qa.Selector{Class: "Button", Text: "Greet", Within: &qa.Selector{ID: "main"}}
	if got.sel.ID != want.ID || got.sel.Class != want.Class || got.sel.Text != want.Text {
		t.Errorf("recordTarget selector = %+v, want %+v", got.sel, want)
	}
	if got.sel.Within == nil || *got.sel.Within != *want.Within {
		t.Errorf("recordTarget within = %+v, want %+v", got.sel.Within, want.Within)
	}
	if want := `// TODO: gowt.ID("greet") on this control in Button`; got.todo != want {
		t.Errorf("recordTarget todo = %q, want %q", got.todo, want)
	}
}

func TestRecordTargetWithoutAnAncestorID(t *testing.T) {
	nodes := []qa.Node{{Class: "Label", Text: "Hello, Ada", Enabled: true, Visible: true}}
	got := recordTarget(nodes, qa.Selector{Class: "Label", Text: "Hello, Ada"})
	want := target{
		sel:  qa.Selector{Class: "Label", Text: "Hello, Ada"},
		todo: `// TODO: gowt.ID("hello-ada") on this control in Label`,
	}
	if got != want {
		t.Errorf("recordTarget = %+v, want %+v", got, want)
	}
}

func TestRecordTargetPrefersAnExactValue(t *testing.T) {
	nodes := []qa.Node{
		{Class: "Text", Text: "~part", Value: "Ada", Enabled: true, Visible: true},
		{Class: "Text", Text: "~part", Enabled: true, Visible: true},
	}
	if got := recordTarget(nodes[:1], qa.Selector{Class: "Text"}); got.sel != (qa.Selector{Class: "Text", Text: "Ada"}) {
		t.Errorf("recordTarget of a value = %+v", got.sel)
	}
	// A text that starts with "~" matches a part, so the class alone names the control.
	if got := recordTarget(nodes[1:], qa.Selector{Class: "Text"}); got.sel != (qa.Selector{Class: "Text"}) {
		t.Errorf("recordTarget of a partial text = %+v", got.sel)
	}
}

func TestRecordTargetKeepsAnAmbiguousSelector(t *testing.T) {
	nodes := []qa.Node{
		{Class: "Button", Text: "OK", Enabled: true, Visible: true},
		{Class: "Button", Text: "OK", Enabled: true, Visible: true},
	}
	sel := qa.Selector{Text: "~O"}
	if got := recordTarget(nodes, sel); got != (target{sel: sel}) {
		t.Errorf("recordTarget of two controls = %+v, want the selector as it came", got)
	}
}

func TestRecordTargetOfNothing(t *testing.T) {
	sel := qa.ID("gone")
	if got := recordTarget(recordTree(), sel); got != (target{sel: sel}) {
		t.Errorf("recordTarget of no control = %+v, want the selector as it came", got)
	}
}

// parseTest parses the generated file and fails the test on a syntax error.
func parseTest(t *testing.T, src string) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), "recorded_test.go", src, parser.AllErrors); err != nil {
		t.Fatalf("the generated source does not parse: %v\n%s", err, src)
	}
}

func TestRecordedSource(t *testing.T) {
	r := &recorder{origin: "./bin/qaapp", binary: "/tmp/qaapp"}
	r.act("type", json.RawMessage(`{"text":"Ada"}`), recordTarget(recordTree(), qa.Selector{ID: "name"}), false)
	r.act("click", nil, recordTarget(recordTree(), qa.Selector{Text: "Greet"}), false)
	r.expect("expect_text", recordTarget(recordTree(), qa.Selector{ID: "greeting"}), "Hello, Ada", true)
	r.state("chat", json.RawMessage(`{"room":"general"}`))
	r.settle()

	src, err := r.source()
	if err != nil {
		t.Fatal(err)
	}
	parseTest(t, src)
	want := `// Recorded by gowt-mcp in the QA session with ./bin/qaapp: 5 steps (act type, act click, expect_text, state, settle).
// The package needs a TestMain: qatest.Main(m, "/tmp/qaapp").

package qa_test

import (
	"testing"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/qatest"
)

// TestRecorded replays the scenario the MCP session ran. A TODO marks a control that has no
// gowt.ID: give it one in the app, then replace the class-and-text selector with qa.ID.
func TestRecorded(t *testing.T) {
	app := qatest.App(t)
	app.Find(qa.ID("name")).Type("Ada")
	// TODO: gowt.ID("greet") on this control in Button
	app.Find(qa.Selector{Class: "Button", Text: "Greet"}.In(qa.ID("main"))).Click()
	if n := app.Find(qa.ID("greeting")).Node(); n.Text != "Hello, Ada" && n.Value != "Hello, Ada" {
		t.Errorf("%s: text %q value %q, want %q", n.Class, n.Text, n.Value, "Hello, Ada")
	}
	app.State("chat", "room", "general")
	app.Settle()
}
`
	if src != want {
		t.Errorf("source:\n%s\nwant:\n%s", src, want)
	}
}

// rendered is one recorded step and the lines the generated test must contain.
func TestRecordedSourceOfEveryCheck(t *testing.T) {
	id := qa.ID("ok")
	r := &recorder{origin: "/tmp/q1/s"}
	r.act("check", json.RawMessage(`{"on":true}`), target{sel: id}, false)
	r.act("select", json.RawMessage(`{"index":2}`), target{sel: id}, false)
	r.act("select", json.RawMessage(`{"text":"a row"}`), target{sel: id}, false)
	r.act("key", json.RawMessage(`{"keys":"Mod+S"}`), target{sel: id}, false)
	r.act("key", json.RawMessage(`{"keys":"Enter"}`), target{}, false)
	r.act("scroll", json.RawMessage(`{"to":{"text":"row"}}`), target{sel: id}, false)
	r.act("scroll", json.RawMessage(`{"dx":0,"dy":3}`), target{sel: id}, false)
	r.act("scroll", nil, target{sel: id}, false)
	r.act("activate", nil, target{sel: id}, false)
	r.act("pointer", json.RawMessage(`{"kind":"click","x":1,"y":2}`), target{sel: id}, false)
	r.act("type", json.RawMessage(`{"text":"hi"}`), target{sel: id}, true)
	r.expect("expect_visible", target{sel: id}, "", false)
	r.expect("expect_checked", target{sel: id}, "", true)
	r.state("reset", nil)

	src, err := r.source()
	if err != nil {
		t.Fatal(err)
	}
	parseTest(t, src)
	if again, err := format.Source([]byte(src)); err != nil || string(again) != src {
		t.Errorf("the source is not what gofmt prints: %v\n%s", err, again)
	}
	for _, want := range []string{
		`app.Find(qa.ID("ok")).Check(true)`,
		`app.Find(qa.ID("ok")).Select(2)`,
		`app.Find(qa.ID("ok")).SelectText("a row")`,
		`app.Find(qa.ID("ok")).Key("Mod+S")`,
		`app.Key("Enter")`,
		`app.Find(qa.ID("ok")).ScrollTo(qa.Text("row"))`,
		`app.Find(qa.ID("ok")).ScrollBy(0, 3)`,
		`app.Find(qa.ID("ok")).ScrollIntoView()`,
		`app.Find(qa.ID("ok")).Activate()`,
		`if _, err := app.Call("act", map[string]any{"selector": qa.ID("ok"), "action": "pointer", "args": map[string]any{"kind": "click", "x": 1, "y": 2}}); err != nil {`,
		`t.Fatalf("act pointer: %v", err)`,
		`if _, err := app.Call("act", map[string]any{"selector": qa.ID("ok"), "action": "type", "args": map[string]any{"text": "hi"}, "settle": false}); err != nil {`,
		`if n := app.Find(qa.ID("ok")).Node(); n.Visible != false {`,
		`if n := app.Find(qa.ID("ok")).Node(); n.Checked == nil || *n.Checked != true {`,
		`app.State("reset")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the source has no %q:\n%s", want, src)
		}
	}
}

func TestRecordedSourceNeedsNoQAPackageForKeys(t *testing.T) {
	r := &recorder{origin: "/tmp/q1/s"}
	r.act("key", json.RawMessage(`{"keys":"Enter"}`), target{}, false)
	src, err := r.source()
	if err != nil {
		t.Fatal(err)
	}
	parseTest(t, src)
	if strings.Contains(src, `"github.com/haiodo/gowt/qa"`) {
		t.Errorf("a key alone needs no qa import:\n%s", src)
	}
	if !strings.Contains(src, "qatest.Main(m, <the QA build of the app>)") {
		t.Errorf("a session attached to a socket names no binary:\n%s", src)
	}
}

func TestRecordedSourceEmpty(t *testing.T) {
	if _, err := (&recorder{origin: "/tmp/q1/s"}).source(); err == nil {
		t.Fatal("an empty scenario renders a file")
	} else if !strings.Contains(err.Error(), "nothing recorded") {
		t.Errorf("error %q, want one about an empty scenario", err)
	}
}

func TestRecordedSourceClears(t *testing.T) {
	r := &recorder{origin: "/tmp/q1/s"}
	r.settle()
	r.clear()
	if _, err := r.source(); err == nil {
		t.Error("a cleared scenario still renders a file")
	}
}
