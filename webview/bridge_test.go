package webview

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fakeEngine gives the few engine methods Handle, HandleScheme and AllowOrigin read; the embedded nil
// interface supplies the rest.
type fakeEngine struct {
	engine
	started bool
}

func (f fakeEngine) pageStarted() bool { return f.started }

func (f fakeEngine) handleScheme(string, SchemeHandler) error { return nil }

func TestBridgeParse(t *testing.T) {
	cases := []struct {
		msg   string
		ok    bool
		id    int64
		name  string
		args  string
		token string
	}{
		{`{"gowtInvoke":true,"id":7,"name":"echo","args":"{\"a\":1}","token":"t0"}`, true, 7, "echo", `{"a":1}`, "t0"},
		{`{"gowtInvoke":true,"id":8,"name":"noargs"}`, true, 8, "noargs", "", ""},
		{`{"gowtInvoke":true,"id":9,"name":"bad","args":"{oops","token":"t1"}`, true, 9, "bad", "", "t1"},
		{`{"gowtInvoke":false,"id":9,"name":"x","args":"null"}`, false, 0, "", "", ""},
		{`{"a":1}`, false, 0, "", "", ""},
		{`hello`, false, 0, "", "", ""},
		{`{"gowtInvoke":`, false, 0, "", "", ""},
	}
	for _, c := range cases {
		got, ok := parseCall(c.msg)
		if ok != c.ok {
			t.Fatalf("parseCall(%s) ok = %v, want %v", c.msg, ok, c.ok)
		}
		if !ok {
			continue
		}
		if got.id != c.id || got.name != c.name || string(got.args) != c.args || got.token != c.token {
			t.Errorf("parseCall(%s) = %+v, want id=%d name=%q args=%q token=%q", c.msg, got, c.id, c.name, c.args, c.token)
		}
	}
}

func TestBridgeAnswer(t *testing.T) {
	b := bridge{handlers: map[string]func(json.RawMessage) (any, error){
		"echo":  func(a json.RawMessage) (any, error) { return map[string]string{"args": string(a)}, nil },
		"fail":  func(json.RawMessage) (any, error) { return nil, errors.New("boom") },
		"panic": func(json.RawMessage) (any, error) { panic("boom") },
		"bad":   func(json.RawMessage) (any, error) { return func() {}, nil },
	}}
	const prefix = "window.gowt&&window.gowt._reply(7,"
	cases := []struct {
		name string
		call call
		ok   bool
		want string
	}{
		{"success", call{id: 7, name: "echo", args: json.RawMessage(`{"a":1}`)}, true, `"args":"{\"a\":1}"`},
		{"unknown", call{id: 7, name: "nope", args: json.RawMessage("null")}, false, "no handler named nope"},
		{"invalid args", call{id: 7, name: "echo"}, false, "invalid JSON arguments"},
		{"handler error", call{id: 7, name: "fail", args: json.RawMessage("null")}, false, "boom"},
		{"panic", call{id: 7, name: "panic", args: json.RawMessage("null")}, false, "panic: boom"},
		{"bad result", call{id: 7, name: "bad", args: json.RawMessage("null")}, false, "unsupported type"},
	}
	for _, c := range cases {
		got := b.answer(c.call)
		if !strings.HasPrefix(got, prefix) {
			t.Errorf("%s: answer = %q, want prefix %q", c.name, got, prefix)
		}
		wantOK := "false"
		if c.ok {
			wantOK = "true"
		}
		if !strings.HasPrefix(got, prefix+wantOK+",") {
			t.Errorf("%s: answer = %q, want ok=%s", c.name, got, wantOK)
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: answer = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBridgeHandle(t *testing.T) {
	fn := func(json.RawMessage) (any, error) { return nil, nil }
	w := &WebView{e: fakeEngine{}}
	if err := w.Handle("echo", fn); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if err := w.Handle("echo", fn); err == nil {
		t.Error("a duplicate name was accepted")
	}
	if err := w.Handle("", fn); err == nil {
		t.Error("an empty name was accepted")
	}
	if err := w.Handle("nil", nil); err == nil {
		t.Error("a nil handler was accepted")
	}
	w.e = fakeEngine{started: true}
	if err := w.Handle("late", fn); err == nil {
		t.Error("Handle after the first load was accepted")
	}
}

// The typed form registers the same untyped handler, so the reply envelope and the reject of a
// handler error are the ones the page already knows; only the argument unmarshal is added.
func TestBridgeHandleTyped(t *testing.T) {
	type addArgs struct {
		A int `json:"a"`
		B int `json:"b"`
	}
	type addReply struct {
		Total int `json:"total"`
	}
	w := &WebView{e: fakeEngine{}}
	add := func(a addArgs) (addReply, error) { return addReply{Total: a.A + a.B}, nil }
	if err := Handle(w, "add", add); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if err := Handle(w, "add", add); err == nil {
		t.Error("a duplicate name was accepted")
	}
	if err := Handle[struct{}, struct{}](w, "nil", nil); err == nil {
		t.Error("a nil handler was accepted")
	}
	Handle(w, "fail", func(addArgs) (addReply, error) { return addReply{}, errors.New("boom") })
	Handle(w, "panic", func(addArgs) (addReply, error) { panic("boom") })
	Handle(w, "ping", func(struct{}) (struct{}, error) { return struct{}{}, nil })

	const prefix = "window.gowt&&window.gowt._reply(9,"
	cases := []struct {
		name string
		call call
		ok   bool
		want string
	}{
		{"result", call{id: 9, name: "add", args: json.RawMessage(`{"a":2,"b":3}`)}, true, `{"total":5}`},
		{"no arguments", call{id: 9, name: "ping", args: json.RawMessage("null")}, true, "{}"},
		{"broken JSON", call{id: 9, name: "add", args: json.RawMessage(`{"a":`)}, false, "unexpected end of JSON input"},
		{"wrong type", call{id: 9, name: "add", args: json.RawMessage(`{"a":"x","b":3}`)}, false, "cannot unmarshal string into Go struct field addArgs.a of type int"},
		{"handler error", call{id: 9, name: "fail", args: json.RawMessage(`{"a":1}`)}, false, `"message":"boom"`},
		{"panic", call{id: 9, name: "panic", args: json.RawMessage(`{"a":1}`)}, false, "panic: boom"},
	}
	for _, c := range cases {
		got := w.bridge.answer(c.call)
		if !strings.HasPrefix(got, prefix) {
			t.Errorf("%s: answer = %q, want prefix %q", c.name, got, prefix)
		}
		wantOK := "false"
		if c.ok {
			wantOK = "true"
		}
		if !strings.HasPrefix(got, prefix+wantOK+",") {
			t.Errorf("%s: answer = %q, want ok=%s", c.name, got, wantOK)
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: answer = %q, want %q", c.name, got, c.want)
		}
	}
}
