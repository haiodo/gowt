package webview

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/haiodo/gowt/internal/jrt"
)

// bridgeScript adds the named calls and the events to window.gowt; the engine's own script has
// defined postMessage before it. A call carries its arguments as JSON text, so arguments that are
// not JSON still have an id to reject.
const bridgeScript = `(function () {
  var g = window.gowt = window.gowt || {};
  if (window.top !== window) return; // a reply evaluates in the main frame, where the id must be
  var seq = 0, pending = {}, subs = {};
  g.invoke = function (name, args) {
    return new Promise(function (resolve, reject) {
      var id = ++seq, text;
      try {
        text = JSON.stringify(args === undefined ? null : args);
      } catch (e) {
        reject({message: String(e)});
        return;
      }
      pending[id] = {resolve: resolve, reject: reject};
      try {
        g.postMessage(JSON.stringify({gowtInvoke: true, id: id, name: String(name), args: text, token: window.gowtToken || ""}));
      } catch (e) {
        delete pending[id];
        reject({message: String(e)});
      }
    });
  };
  g.on = function (name, cb) {
    name = String(name);
    var list = subs[name] || (subs[name] = []);
    list.push(cb);
    return function () {
      var i = list.indexOf(cb);
      if (i >= 0) list.splice(i, 1);
    };
  };
  g._reply = function (id, ok, data) {
    var p = pending[id];
    if (!p) return;
    delete pending[id];
    (ok ? p.resolve : p.reject)(data);
  };
  g._emit = function (name, data) {
    var list = subs[name];
    if (!list) return;
    list.slice().forEach(function (cb) {
      try { cb(data); } catch (e) {}
    });
  };
})();`

// call is one window.gowt.invoke request; args is nil when the page sent no valid JSON text.
type call struct {
	id    int64
	name  string
	args  json.RawMessage
	token string
}

// bridge is the Go half of the calls: Handle fills handlers before the first load, answer runs one.
type bridge struct {
	handlers map[string]func(args json.RawMessage) (any, error)
}

// envelope is the message the page bridge posts; gowtInvoke is what tells it from a page's own
// window.gowt.postMessage text, which must still reach OnMessage. token is the view's, which only the
// top frame was given.
type envelope struct {
	GowtInvoke bool    `json:"gowtInvoke"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Args       *string `json:"args"`
	Token      string  `json:"token"`
}

func parseCall(m string) (call, bool) {
	if !strings.HasPrefix(m, `{"gowtInvoke":`) {
		return call{}, false
	}
	var e envelope
	if json.Unmarshal([]byte(m), &e) != nil || !e.GowtInvoke {
		return call{}, false
	}
	c := call{id: e.ID, name: e.Name, token: e.Token}
	if e.Args != nil && json.Valid([]byte(*e.Args)) {
		c.args = json.RawMessage(*e.Args)
	}
	return c, true
}

// answer runs the handler and returns the script that settles the page's promise; a panic is a
// rejection so that it cannot reach the engine's callback.
func (b *bridge) answer(c call) string {
	fn := b.handlers[c.name]
	if fn == nil {
		return c.reply(false, errorJSON("no handler named "+c.name))
	}
	if c.args == nil {
		return c.reply(false, errorJSON("invalid JSON arguments"))
	}
	var (
		res any
		err error
	)
	func() {
		defer func() {
			if r := recover(); r != nil {
				err, res = fmt.Errorf("panic: %v", r), nil
			}
		}()
		res, err = fn(c.args)
	}()
	if err != nil {
		return c.reply(false, errorJSON(err.Error()))
	}
	data, err := json.Marshal(res)
	if err != nil {
		return c.reply(false, errorJSON(err.Error()))
	}
	return c.reply(true, data)
}

func (c call) reply(ok bool, data []byte) string {
	verb := "false"
	if ok {
		verb = "true"
	}
	return fmt.Sprintf("window.gowt&&window.gowt._reply(%d,%s,%s)", c.id, verb, data)
}

func errorJSON(msg string) []byte {
	b, _ := json.Marshal(struct {
		Message string `json:"message"`
	}{msg})
	return b
}

// Handle registers fn as window.gowt.invoke(name, args) in the page. It must run before the first
// load, like HandleScheme; the reply resolves with fn's result as JSON or rejects with its error. A
// call is served only from the page of an allowed origin, with the token of the top frame.
func (w *WebView) Handle(name string, fn func(args json.RawMessage) (any, error)) error {
	switch {
	case name == "":
		return errors.New("webview: an empty handler name")
	case fn == nil:
		return errors.New("webview: a nil handler")
	case w.e.pageStarted():
		return errors.New("webview: Handle after the first load")
	}
	if w.bridge.handlers == nil {
		w.bridge.handlers = map[string]func(json.RawMessage) (any, error){}
	}
	if _, ok := w.bridge.handlers[name]; ok {
		return fmt.Errorf("webview: handler %q is registered already", name)
	}
	w.bridge.handlers[name] = fn
	return nil
}

// Handle registers fn as a typed window.gowt.invoke(name, args): the page's arguments unmarshal
// into T and the result of R marshals into the reply. It registers through WebView.Handle, so the
// rules and the reply are the same; an argument that does not fit T rejects with the unmarshal
// error, which names the field. T = struct{} takes a call without arguments, and R = struct{}
// answers {}. The generator of the page's types reads these registrations.
func Handle[T, R any](w *WebView, name string, fn func(T) (R, error)) error {
	if fn == nil {
		return errors.New("webview: a nil handler")
	}
	return w.Handle(name, func(args json.RawMessage) (any, error) {
		var in T
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, fmt.Errorf("webview: %s: %w", name, err)
		}
		out, err := fn(in)
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

// Emit calls the page's window.gowt.on subscribers of name with data as JSON. Only the page on screen
// gets it: there is no queue, so a subscriber hears what was emitted after it subscribed.
func (w *WebView) Emit(name string, data any) {
	if w.disposed || w.e.control().IsDisposed() {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return // Emit has no error to report; a value that is not JSON cannot be sent
	}
	q, _ := json.Marshal(name)
	w.e.eval("window.gowt&&window.gowt._emit("+string(q)+","+string(b)+")", func(string, error) {})
}

// bridgeMessage handles a call from the page and reports whether the message was one, so that
// OnMessage sees only the page's own messages. origin is what the engine reports of the sender: its
// document URL or its origin, "" when the engine cannot tell. The handler runs on the UI thread, not
// in the engine's callback, and only for a call that carries the token and comes from an allowed origin.
func (w *WebView) bridgeMessage(m, rawOrigin string) bool {
	c, ok := parseCall(m)
	if !ok {
		return false
	}
	ctl := w.e.control()
	if w.disposed || ctl.IsDisposed() {
		return true
	}
	d := ctl.GetDisplay()
	if d == nil || d.IsDisposed() {
		return true
	}
	origin := originOf(rawOrigin)
	d.AsyncExec(jrt.NewRunnable(func() {
		if w.disposed || ctl.IsDisposed() {
			return
		}
		if why := w.denyCall(c, origin); why != "" {
			w.e.eval(c.reply(false, errorJSON(why)), func(string, error) {})
			return
		}
		w.e.eval(w.bridge.answer(c), func(string, error) {})
	}))
	return true
}
