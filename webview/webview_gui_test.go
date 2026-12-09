//go:build linux || darwin || windows

package webview_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	g "github.com/haiodo/gowt"
	"github.com/haiodo/gowt/webview"
)

func init() { runtime.LockOSThread() }

var mainq = make(chan func())

// The toolkit needs the main thread: the tests run on their own goroutine and hand the UI work back.
func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-mainq:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMain(f func()) {
	ok := make(chan struct{})
	mainq <- func() { defer close(ok); f() }
	<-ok
}

// The pages these tests serve carry the default policy, which runs a script of the same scheme but not an
// inline one, so a page's own script is a file of the scheme.
const indexHTML = `<title>first</title><body><a id=l href="app://host/two.html">two</a>
<script src="/index.js"></script>`

const indexJS = `gowt.postMessage("hello"); gowt.postMessage({a:1})`

func TestWebView(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var started, finished, msgs, titles []string
	var failedURL string
	evals := map[string]string{}
	var cur string
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.New(host, webview.Options{Inspectable: true})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			wv.HandleScheme("app", func(r webview.Request) *webview.Response {
				switch {
				case strings.HasSuffix(r.URL, "/index.html"):
					return &webview.Response{MimeType: "text/html", Body: []byte(indexHTML)}
				case strings.HasSuffix(r.URL, "/index.js"):
					return &webview.Response{MimeType: "text/javascript", Body: []byte(indexJS)}
				case strings.HasSuffix(r.URL, "/two.html"):
					return &webview.Response{MimeType: "text/html", Body: []byte("<title>second</title>two")}
				}
				return nil
			})
			wv.AddScript("window.__s = 42")
			wv.OnNavigationStarted = func(u string) { started = append(started, u) }
			wv.OnNavigationFinished = func(u string) { finished = append(finished, u) }
			wv.OnNavigationFailed = func(u string, err error) {
				failedURL = u
				if u != "http://127.0.0.1:1/" { // the last step navigates nowhere on purpose
					t.Errorf("navigation to %s failed: %v", u, err)
				}
			}
			wv.OnMessage = func(m string) { msgs = append(msgs, m) }
			wv.OnTitleChanged = func(s string) { titles = append(titles, s) }
			w.SetSize(400, 300)
			w.Show()

			eval := func(js string) {
				wv.Eval(js, func(r string, e error) {
					if e != nil {
						r = "ERR:" + e.Error()
					}
					evals[js] = r
				})
			}
			steps := []struct {
				run  func()
				done func() bool
			}{
				{func() { wv.Navigate("app://host/index.html") }, func() bool { return len(finished) == 1 && len(msgs) == 2 }},
				{func() {
					eval("window.__s")
					eval("1+1")
					eval("undefined")
					eval(throwerScript)
					eval("document.title")
				}, func() bool { return len(evals) == 5 }},
				{func() { wv.Navigate("app://host/two.html") }, func() bool { return len(finished) == 2 }},
				{func() { wv.GoBack() }, func() bool { return len(finished) == 3 }},
				{func() { cur = wv.URL(); wv.GoForward() }, func() bool { return len(finished) == 4 }},
				{func() { wv.Reload() }, func() bool { return len(finished) == 5 }},
				{func() { wv.SetHTML("<title>inline</title>x", "") }, func() bool { return len(finished) == 6 }},
				{func() { wv.Navigate("http://127.0.0.1:1/") }, func() bool { return failedURL != "" }},
			}
			i, deadline := 0, time.Now().Add(30*time.Second)
			var tick func()
			tick = func() {
				if i < len(steps) && steps[i].run != nil {
					steps[i].run()
					steps[i].run = nil
				}
				if i < len(steps) && steps[i].done() {
					i++
					if i < len(steps) {
						steps[i].run()
						steps[i].run = nil
					}
				}
				if i == len(steps) || time.Now().After(deadline) {
					if i < len(steps) {
						t.Errorf("stuck at step %d: started=%v finished=%v msgs=%v", i, started, finished, msgs)
					}
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"window.__s": "42", "1+1": "2", "undefined": "", "document.title": `"first"`}
	for js, r := range want {
		if evals[js] != r {
			t.Errorf("eval %s = %q, want %q", js, evals[js], r)
		}
	}
	if !strings.HasPrefix(evals[throwerScript], "ERR:") {
		t.Errorf("script error not reported: %q", evals[throwerScript])
	}
	if len(msgs) < 2 || msgs[0] != "hello" || msgs[1] != `{"a":1}` {
		t.Errorf("messages %q", msgs)
	}
	if cur != "app://host/index.html" {
		t.Errorf("URL after GoBack = %q", cur)
	}
	if len(started) < 6 || !strings.Contains(strings.Join(titles, ","), "second") {
		t.Errorf("started=%v titles=%v", started, titles)
	}
}

// The macOS fact: WKWebView has no public call to open its inspector, so ShowInspector with Inspectable
// reports where Safari opens it and the page keeps working. On Windows and Linux the same call opens a
// pane this test does not watch; opening it by hand is what checks it.
func TestWebViewInspector(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	if runtime.GOOS != "darwin" {
		t.Skip("the macOS answer: elsewhere ShowInspector opens the pane")
	}
	var finished []string
	var inspErr error
	var sum string
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-inspector")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.New(host, webview.Options{Inspectable: true})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			wv.HandleScheme("app", func(r webview.Request) *webview.Response {
				return &webview.Response{MimeType: "text/html", Body: []byte("<title>inspector</title>page")}
			})
			wv.OnNavigationFinished = func(u string) { finished = append(finished, u) }
			w.SetSize(400, 300)
			w.Show()
			wv.Navigate("app://host/inspector.html")
			deadline := time.Now().Add(20 * time.Second)
			var tick func()
			tick = func() {
				if len(finished) == 0 {
					if time.Now().After(deadline) {
						t.Error("the page did not load")
						w.Close()
						return
					}
					app.After(20*time.Millisecond, tick)
					return
				}
				inspErr = wv.ShowInspector()
				wv.Eval("1+1", func(r string, e error) {
					sum = evalResultText(r, e)
					w.Close()
				})
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if inspErr == nil || !strings.Contains(inspErr.Error(), "Safari") {
		t.Errorf("ShowInspector with Inspectable = %v, want an error naming Safari", inspErr)
	}
	if sum != "2" {
		t.Errorf("Eval after ShowInspector = %q, want 2", sum)
	}
}

const optHTML = `<title>opt</title><body><script src="/opt.js"></script>
<iframe srcdoc="<script src='/opt-sub.js'></script>"></iframe>`

// optJS runs in the page and optSubJS in its srcdoc frame, which inherits the page's policy: both are
// files of the scheme, since an inline script would not run.
const optJS = `gowt.postMessage("call:" + gowt.call("ping") + "|" + gowt.call({a:1}));`

const optSubJS = `parent.gowt.postMessage("sub:" + typeof gowt.call);`

// The optional features, on a view adopted with NewOn.
func TestWebViewOptional(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var finished, msgs, asked []string
	type cg struct{ back, fwd bool }
	var first, second, afterBack cg
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-opt")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.NewOn(host, webview.Options{})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			if !wv.SetNavigationPolicy(func(u string, main bool) bool {
				asked = append(asked, u)
				return !strings.Contains(u, "blocked")
			}) || !wv.SetCallHandler(func(m string) string { return "re:" + m }) {
				t.Error("engine lacks policy or call handler")
			}
			wv.HandleScheme("app", func(r webview.Request) *webview.Response {
				switch {
				case strings.HasSuffix(r.URL, "/opt.js"):
					return &webview.Response{MimeType: "text/javascript", Body: []byte(optJS)}
				case strings.HasSuffix(r.URL, "/opt-sub.js"):
					return &webview.Response{MimeType: "text/javascript", Body: []byte(optSubJS)}
				case strings.HasSuffix(r.URL, "/opt.html"):
					return &webview.Response{MimeType: "text/html", Body: []byte(optHTML)}
				}
				return &webview.Response{MimeType: "text/html", Body: []byte("<title>x</title>x")}
			})
			wv.OnNavigationFinished = func(u string) { finished = append(finished, u) }
			wv.OnMessage = func(m string) { msgs = append(msgs, m) }
			w.SetSize(400, 300)
			w.Show()
			state := func() cg {
				b, _ := wv.CanGoBack()
				f, _ := wv.CanGoForward()
				return cg{b, f}
			}
			steps := []struct {
				run  func()
				done func() bool
			}{
				{func() { wv.Navigate("app://host/opt.html") }, func() bool { return len(finished) == 1 && len(msgs) == 2 }},
				{func() { first = state(); wv.Navigate("app://host/two.html") }, func() bool { return len(finished) == 2 }},
				{func() { second = state(); wv.Navigate("app://host/blocked.html") }, func() bool { return len(asked) == 4 }},
				{func() { wv.GoBack() }, func() bool { return len(finished) == 3 }},
				{func() { afterBack = state(); wv.Stop() }, func() bool { return true }},
			}
			i, deadline := 0, time.Now().Add(30*time.Second)
			var tick func()
			tick = func() {
				if i < len(steps) && steps[i].run != nil {
					steps[i].run()
					steps[i].run = nil
				}
				if i < len(steps) && steps[i].done() {
					i++
					if i < len(steps) {
						steps[i].run()
						steps[i].run = nil
					}
				}
				if i == len(steps) || time.Now().After(deadline) {
					if i < len(steps) {
						t.Errorf("stuck at step %d: finished=%v msgs=%v asked=%v", i, finished, msgs, asked)
					}
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) < 2 || msgs[0] != `call:re:ping|re:{"a":1}` || msgs[1] != "sub:undefined" {
		t.Errorf("messages %q", msgs)
	}
	if first != (cg{false, false}) || second != (cg{true, false}) || afterBack != (cg{false, true}) {
		t.Errorf("history first=%v second=%v afterBack=%v", first, second, afterBack)
	}
	if len(finished) != 3 {
		t.Errorf("blocked navigation finished: %v", finished)
	}
}

// The request, cookie, script switch and window features, against a local HTTP server.
func TestWebViewWindows(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "<title>echo</title><body>%s|%s|%s", r.Method, r.Header.Get("X-Test"), b)
	})
	mux.HandleFunc("/ran", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>off</title><script>document.title='on'</script>")
	})
	mux.HandleFunc("/open", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>open</title><script>window.open('/child','','width=300,height=200')</script>")
	})
	mux.HandleFunc("/child", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>child</title><script>setTimeout(function(){window.close()},300)</script>")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var finished int
	var title, titleOff, titleOn, text, cookieSet, cookieGot, cookieCleared, childURL, childTitle string
	var cookiesOK, closed, shown bool
	var features webview.WindowFeatures
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-windows")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.NewOn(host, webview.Options{})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			if !wv.SetNewWindowHandler(func(n *webview.NewWindow) *webview.WebView {
				childURL = n.URL
				var ph *g.Panel
				host.Add(g.Fill(g.Ref(&ph)))
				pv, e := n.NewOn(ph.Unwrap(), webview.Options{})
				if e != nil {
					t.Error(e)
					return nil
				}
				pv.OnTitleChanged = func(s string) { childTitle = s }
				pv.SetShowHandler(func(f webview.WindowFeatures) { shown, features = true, f })
				pv.SetCloseHandler(func() { closed = true })
				return pv
			}) {
				t.Error("engine lacks the new window handler")
			}
			wv.OnNavigationFinished = func(string) { finished++ }
			wv.OnNavigationFailed = func(u string, e error) { t.Errorf("navigation to %s failed: %v", u, e) }
			wv.OnTitleChanged = func(s string) { title = s }
			w.SetSize(500, 400)
			w.Show()
			evalText := func(js string, dst *string) {
				wv.Eval(js, func(r string, e error) { *dst = r })
			}
			wait := func(n int) func() bool { return func() bool { return finished >= n } }
			steps := []struct {
				run  func()
				done func() bool
			}{
				{func() {
					wv.Load(webview.LoadRequest{URL: srv.URL + "/echo", Headers: map[string]string{"X-Test": "a"}})
				}, wait(1)},
				{func() { evalText("document.body.innerText", &text) }, func() bool { return text != "" }},
				{func() {
					wv.Load(webview.LoadRequest{URL: srv.URL + "/echo", Method: "POST", Headers: map[string]string{"X-Test": "b", "Content-Type": "text/plain"}, Body: []byte("k=v")})
				}, wait(2)},
				{func() { text = ""; evalText("document.body.innerText", &text) }, func() bool { return text != "" && finished >= 2 }},
				{func() {
					webview.SetCookie(srv.URL+"/", "c1=v1", func(ok bool) { cookieSet = fmt.Sprint(ok) })
				}, func() bool { return cookieSet != "" }},
				{func() {
					webview.Cookies(srv.URL+"/", func(cs []webview.Cookie, ok bool) {
						cookiesOK = ok
						for _, c := range cs {
							cookieGot += c.Name + "=" + c.Value + ";"
						}
						cookieGot += "."
					})
				}, func() bool { return cookieGot != "" }},
				{func() {
					webview.ClearSessionCookies(func() {
						webview.Cookies(srv.URL+"/", func(cs []webview.Cookie, ok bool) { cookieCleared = fmt.Sprint(len(cs)) })
					})
				}, func() bool { return cookieCleared != "" }},
				{func() { wv.SetScriptEnabled(false); wv.Navigate(srv.URL + "/ran") }, wait(3)},
				{func() { titleOff = title; wv.SetScriptEnabled(true); wv.Navigate(srv.URL + "/ran") }, wait(4)},
				{func() { titleOn = title }, func() bool { return titleOn == "on" }},
				{func() { wv.Navigate(srv.URL + "/open") }, func() bool { return closed }},
			}
			i, deadline := 0, time.Now().Add(40*time.Second)
			var tick func()
			tick = func() {
				if i < len(steps) && steps[i].run != nil {
					steps[i].run()
					steps[i].run = nil
				}
				if i < len(steps) && steps[i].done() {
					i++
					if i < len(steps) {
						steps[i].run()
						steps[i].run = nil
					}
				}
				if i == len(steps) || time.Now().After(deadline) {
					if i < len(steps) {
						t.Errorf("stuck at step %d: finished=%d text=%q", i, finished, text)
					}
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "POST|b|k=v") {
		t.Errorf("POST answer %q", text)
	}
	if cookieSet != "true" || !cookiesOK || cookieGot != "c1=v1;." || cookieCleared != "0" {
		t.Errorf("cookies set=%s ok=%v got=%q cleared=%s", cookieSet, cookiesOK, cookieGot, cookieCleared)
	}
	if titleOff != "off" || titleOn != "on" {
		t.Errorf("script switch off=%q on=%q", titleOff, titleOn)
	}
	if !strings.HasSuffix(childURL, "/child") || !shown || childTitle != "child" || !closed {
		t.Errorf("window url=%q shown=%v title=%q closed=%v features=%+v", childURL, shown, childTitle, closed, features)
	}
}

const bridgeHTML = `<title>bridge</title><body><script src="/bridge.js"></script>`

const bridgeJS = `window.__r = [];
gowt.on("tick", function (d) { window.__r.push("ev:" + JSON.stringify(d)); });
var off = gowt.on("gone", function () { window.__r.push("gone"); });
off();
gowt.invoke("echo", {a: 1}).then(function (v) { window.__r.push("echo:" + v.args) },
  function (e) { window.__r.push("echo:" + e.message) });
gowt.invoke("fail", null).then(function () { window.__r.push("fail:ok") },
  function (e) { window.__r.push("fail:" + e.message) });
gowt.invoke("missing", null).then(function () { window.__r.push("missing:ok") },
  function (e) { window.__r.push("missing:" + e.message) });
gowt.invoke("panic", null).then(function () { window.__r.push("panic:ok") },
  function (e) { window.__r.push("panic:" + e.message) });
gowt.postMessage("plain");`

func TestWebViewBridge(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var joined string
	var msgs []string
	var finished int
	var lateErr, err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-bridge")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.New(host, webview.Options{})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			wv.HandleScheme("app", func(r webview.Request) *webview.Response {
				switch {
				case strings.HasSuffix(r.URL, "/index.html"):
					return &webview.Response{MimeType: "text/html", Body: []byte(bridgeHTML)}
				case strings.HasSuffix(r.URL, "/bridge.js"):
					return &webview.Response{MimeType: "text/javascript", Body: []byte(bridgeJS)}
				}
				return nil
			})
			echo := func(a json.RawMessage) (any, error) { return map[string]string{"args": string(a)}, nil }
			if e := wv.Handle("echo", echo); e != nil {
				t.Errorf("Handle: %v", e)
			}
			if e := wv.Handle("echo", echo); e == nil {
				t.Error("a duplicate name was accepted")
			}
			wv.Handle("fail", func(json.RawMessage) (any, error) { return nil, errors.New("boom") })
			wv.Handle("panic", func(json.RawMessage) (any, error) { panic("boom") })
			wv.OnMessage = func(m string) { msgs = append(msgs, m) }
			wv.OnNavigationFinished = func(string) { finished++ }
			w.SetSize(400, 300)
			w.Show()

			read := func() {
				wv.Eval(`window.__r.join("|")`, func(r string, e error) {
					var s string
					if e == nil && json.Unmarshal([]byte(r), &s) == nil {
						joined = s
					}
				})
			}
			settled := func(markers ...string) bool {
				for _, w := range markers {
					if !strings.Contains(joined, w) {
						return false
					}
				}
				return true
			}
			steps := []struct {
				run  func()
				done func() bool
			}{
				{func() { wv.Navigate("app://host/index.html") }, func() bool { return finished == 1 }},
				{func() {}, func() bool {
					read()
					return settled(`echo:{"a":1}`, "fail:boom", "missing:no handler named missing", "panic:panic: boom")
				}},
				{func() { wv.Emit("tick", map[string]int{"n": 1}) }, func() bool {
					read()
					return settled(`ev:{"n":1}`)
				}},
				{func() { lateErr = wv.Handle("late", echo) }, func() bool { return true }},
			}
			i, deadline := 0, time.Now().Add(30*time.Second)
			var tick func()
			tick = func() {
				if i < len(steps) && steps[i].run != nil {
					steps[i].run()
					steps[i].run = nil
				}
				if i < len(steps) && steps[i].done() {
					i++
					if i < len(steps) {
						steps[i].run()
						steps[i].run = nil
					}
				}
				if i == len(steps) || time.Now().After(deadline) {
					if i < len(steps) {
						t.Errorf("stuck at step %d: joined=%q", i, joined)
					}
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if lateErr == nil {
		t.Error("Handle after the first load was accepted")
	}
	if strings.Contains(joined, "gone") || !strings.Contains(joined, `ev:{"n":1}`) {
		t.Errorf("events: %q", joined)
	}
	if len(msgs) != 1 || msgs[0] != "plain" {
		t.Errorf("OnMessage saw %q, want only the page's own message", msgs)
	}
}

// typedHTML and typedJS call a command registered through the typed Handle: a struct argument,
// a field of the wrong type, a handler error and a command without arguments.
const typedHTML = `<title>typed</title><body><script src="/typed.js"></script>`

const typedJS = `window.__r = [];
gowt.invoke("add", {a: 2, b: 3}).then(function (v) { window.__r.push("add:" + v.total) },
  function (e) { window.__r.push("add:" + e.message) });
gowt.invoke("add", {a: "x", b: 3}).then(function () { window.__r.push("bad:ok") },
  function (e) { window.__r.push("bad:" + e.message) });
gowt.invoke("fail", {a: 1}).then(function () { window.__r.push("fail:ok") },
  function (e) { window.__r.push("fail:" + e.message) });
gowt.invoke("ping").then(function (v) { window.__r.push("ping:" + JSON.stringify(v)) },
  function (e) { window.__r.push("ping:" + e.message) });`

func TestWebViewTyped(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	type addArgs struct {
		A int `json:"a"`
		B int `json:"b"`
	}
	type addReply struct {
		Total int `json:"total"`
	}
	var joined string
	var finished int
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-typed")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.New(host, webview.Options{})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			wv.HandleScheme("app", func(r webview.Request) *webview.Response {
				switch {
				case strings.HasSuffix(r.URL, "/index.html"):
					return &webview.Response{MimeType: "text/html", Body: []byte(typedHTML)}
				case strings.HasSuffix(r.URL, "/typed.js"):
					return &webview.Response{MimeType: "text/javascript", Body: []byte(typedJS)}
				}
				return nil
			})
			add := func(a addArgs) (addReply, error) { return addReply{Total: a.A + a.B}, nil }
			if e := webview.Handle(wv, "add", add); e != nil {
				t.Errorf("Handle add: %v", e)
			}
			if e := webview.Handle(wv, "add", add); e == nil {
				t.Error("a duplicate name was accepted")
			}
			webview.Handle(wv, "fail", func(addArgs) (addReply, error) {
				return addReply{}, errors.New("boom")
			})
			webview.Handle(wv, "ping", func(struct{}) (struct{}, error) { return struct{}{}, nil })
			wv.OnNavigationFinished = func(string) { finished++ }
			w.SetSize(400, 300)
			w.Show()

			read := func() {
				wv.Eval(`window.__r.join("|")`, func(r string, e error) {
					var s string
					if e == nil && json.Unmarshal([]byte(r), &s) == nil {
						joined = s
					}
				})
			}
			settled := func() bool {
				for _, want := range []string{"add:5", "bad:webview: add: json: cannot unmarshal string into Go struct field addArgs.a of type int", "fail:boom", "ping:{}"} {
					if !strings.Contains(joined, want) {
						return false
					}
				}
				return true
			}
			wv.Navigate("app://host/index.html")
			deadline := time.Now().Add(30 * time.Second)
			var tick func()
			tick = func() {
				if finished > 0 {
					read()
				}
				if finished > 0 && settled() {
					w.Close()
					return
				}
				if time.Now().After(deadline) {
					t.Errorf("typed commands: finished=%d joined=%q", finished, joined)
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The app page may call Go and its scheme answers carry the default policy: an inline script is blocked,
// a script served by the same scheme runs, and the bridge script itself is not affected.
func TestWebViewSecurity(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var msgs, finished []string
	evals := map[string]string{}
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-security")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.NewOn(host, webview.Options{})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			if e := wv.Handle("echo", func(a json.RawMessage) (any, error) { return string(a), nil }); e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			wv.HandleScheme("app", func(r webview.Request) *webview.Response {
				if strings.HasSuffix(r.URL, "/app.js") {
					return &webview.Response{MimeType: "text/javascript", Body: []byte(appJS)}
				}
				return &webview.Response{MimeType: "text/html", Body: []byte(appHTML)}
			})
			wv.OnMessage = func(m string) { msgs = append(msgs, m) }
			wv.OnNavigationFinished = func(u string) {
				finished = append(finished, u)
				wv.Eval("typeof window.__inline", func(r string, err error) { evals["inline"] = evalResultText(r, err) })
				wv.Eval("typeof gowt.invoke", func(r string, err error) { evals["invoke"] = evalResultText(r, err) })
				// Eval goes through the engine's evaluate call, which the policy does not restrict, so a page
				// value still comes back without 'unsafe-eval'.
				wv.Eval("1+1", func(r string, err error) { evals["sum"] = evalResultText(r, err) })
			}
			w.SetSize(400, 300)
			w.Show()
			wv.Navigate("app://host/app.html")
			deadline := time.Now().Add(20 * time.Second)
			var tick func()
			tick = func() {
				if (len(msgs) == 1 && len(evals) == 3) || time.Now().After(deadline) {
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0] != "ok:1" {
		t.Errorf("messages %q, finished %q, evals %v", msgs, finished, evals)
	}
	if evals["inline"] != `"undefined"` {
		t.Errorf("an inline script ran under the policy: typeof window.__inline = %s", evals["inline"])
	}
	if evals["invoke"] != `"function"` {
		t.Errorf("the bridge script did not run: typeof gowt.invoke = %s", evals["invoke"])
	}
	if evals["sum"] != "2" {
		t.Errorf("Eval under the policy = %s, want 2", evals["sum"])
	}
}

// runForeignPage loads a page from a local HTTP server in a fresh view and reports the origin and the
// messages; allow lets that origin call Go, which a foreign page needs.
func runForeignPage(t *testing.T, allow bool) (origin string, msgs []string) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, foreignHTML)
	}))
	defer srv.Close()
	var finished []string
	var err error
	onMain(func() {
		err = g.Run(func(app *g.App) {
			w := app.Window("webview-foreign")
			var host *g.Panel
			w.Add(g.Fill(g.Grow(), g.Ref(&host)))
			wv, e := webview.NewOn(host, webview.Options{})
			if e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			if allow {
				if e := wv.AllowOrigin(srv.URL); e != nil {
					t.Error(e)
					app.Quit()
					return
				}
			}
			if e := wv.Handle("echo", func(a json.RawMessage) (any, error) { return string(a), nil }); e != nil {
				t.Error(e)
				app.Quit()
				return
			}
			wv.OnMessage = func(m string) { msgs = append(msgs, m) }
			wv.OnNavigationFinished = func(u string) { finished = append(finished, u) }
			w.SetSize(400, 300)
			w.Show()
			wv.Navigate(srv.URL + "/page.html")
			deadline := time.Now().Add(20 * time.Second)
			var tick func()
			tick = func() {
				if len(msgs) == 1 || time.Now().After(deadline) {
					w.Close()
					return
				}
				app.After(20*time.Millisecond, tick)
			}
			tick()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(finished) != 1 {
		t.Errorf("the foreign page did not load: %q", finished)
	}
	return srv.URL, msgs
}

// A page of a foreign origin cannot call Go; the reply names the origin that was refused.
func TestWebViewForeignOriginRefused(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	origin, msgs := runForeignPage(t, false)
	if want := "err:origin " + origin + " is not allowed to call Go"; len(msgs) != 1 || msgs[0] != want {
		t.Errorf("messages %q, want %q", msgs, want)
	}
}

// AllowOrigin lets that page call Go.
func TestWebViewForeignOriginAllowed(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	_, msgs := runForeignPage(t, true)
	if len(msgs) != 1 || msgs[0] != "ok:2" {
		t.Errorf("messages %q, want ok:2", msgs)
	}
}

// evalResultText is what an Eval callback made of the value: the JSON text, or the error that took its place.
func evalResultText(r string, err error) string {
	if err != nil {
		return "ERR:" + err.Error()
	}
	return r
}

// throwerScript is a runtime throw in one expression: every engine reports it as a script error, whatever
// it makes of a script with statements.
const throwerScript = "(function(){throw new Error('boom')})()"

const appHTML = `<title>app</title><body><script>window.__inline = 1</script>
<script src="/app.js"></script>`

const appJS = `gowt.invoke("echo", 1).then(function (v) { gowt.postMessage("ok:" + v) },
  function (e) { gowt.postMessage("err:" + (e && e.message)) });`

// foreignHTML calls Go from a page the app does not serve, so its origin is the server's.
const foreignHTML = `<title>foreign</title><body><script>
gowt.invoke("echo", 2).then(function (v) { gowt.postMessage("ok:" + v) },
  function (e) { gowt.postMessage("err:" + (e && e.message)) });
</script>`
