// WebView2 backend without cgo and without WebView2Loader.dll: the installed Evergreen runtime is found through
// the registry (wv2_util.go) and its EmbeddedBrowserWebView.dll creates the environment; the COM callbacks are
// Go objects with shared vtables (wv2_com_windows.go).

package webview

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/swt"
)

// creationTimeout is in milliseconds and only guards against creation callbacks that never arrive at all:
// a cold WebView2 start on a CI runner has been measured at 16 s, so a 20 s budget sat inside the normal spread.
const creationTimeout = 60000

type disposeFunc func()

func (f disposeFunc) WidgetDisposed(*swt.DisposeEvent) { f() }

// op is work waiting for the controller; abort runs instead when creation fails.
type op struct {
	run   func()
	abort func(error)
}

type wv2Engine struct {
	w       *WebView
	host    *swt.Composite
	opts    Options
	dll     string
	schemes map[string]SchemeHandler
	scripts []string

	started, disposed, isReady bool
	err                        error
	pending                    []op

	env, ctl, view uintptr
	lastURL        string

	policy    func(url string, mainFrame bool) bool
	call      func(msg string) string
	cancelled bool
	loads     int // Navigate/NavigateToString/NavigateWithWebResourceRequest calls not yet completed

	// popup is the request a view made by NewWindow.NewOn answers; it is completed once the view is ready.
	popup  *NewWindow
	newWin func(n *NewWindow) *WebView
	show   func(WindowFeatures)
	closeH func()
	status func(text string)
	script *bool

	deferred    func()
	deferredURL string
}

func newEngine(w *WebView, parent *swt.Composite, opts Options) (engine, error) {
	dll, err := findRuntimeDLL(realRuntimeEnv(), runtimeArch())
	if err != nil {
		return nil, err
	}
	host := opts.host
	if host == nil {
		host = swt.NewCompositeParentStyle(parent, swt.NONE)
	}
	e := &wv2Engine{w: w, host: host, opts: opts, dll: dll,
		schemes: map[string]SchemeHandler{}, scripts: []string{wv2Bridge}, popup: opts.popup}
	e.host.AddControlListener(swt.ControlListenerControlResizedAdapter(func(*swt.ControlEvent) { e.resize() }))
	e.host.AddFocusListener(swt.FocusListenerFocusGainedAdapter(func(*swt.FocusEvent) {
		if e.ctl != 0 {
			vcall(e.ctl, 12, 2) // MoveFocus(PROGRAMMATIC)
		}
	}))
	if sh := e.host.GetShell(); sh != nil {
		sh.AddControlListener(swt.ControlListenerControlMovedAdapter(func(*swt.ControlEvent) {
			if e.ctl != 0 {
				vcall(e.ctl, 23) // NotifyParentWindowPositionChanged
			}
		}))
	}
	e.host.AddDisposeListener(disposeFunc(e.release))
	if e.popup != nil {
		// The event waits for this view: its creation starts now, not at the first load.
		e.start()
	}
	return e, nil
}

// start creates the environment and the controller; the scheme list is frozen from here on. Everything that
// needs the view waits in pending until the completion handlers have run.
func (e *wv2Engine) start() {
	if e.started {
		return
	}
	e.started = true
	// A broken runtime or a session without a desktop can leave the creation callbacks unanswered; without
	// this the pending loads would wait for ever and OnNavigationFailed would never fire.
	e.host.GetDisplay().TimerExec(creationTimeout, jrt.NewRunnable(func() {
		if !e.isReady && !e.disposed {
			e.fail(errors.New("webview: the WebView2 view was not created in time (runtime broken, or no desktop session)"))
		}
	}))
	if e.popup != nil {
		// A window of the page lives in the environment of its opener.
		op, ok := e.popup.opener.(*wv2Engine)
		if !ok || op.env == 0 {
			e.fail(errors.New("webview: the opener of the new window is gone"))
			return
		}
		e.envReady(sOK, op.env)
		return
	}
	var names []string
	for s := range e.schemes {
		names = append(names, s)
	}
	opts := newOptions(names)
	h := newHandler(func(hr, env uintptr) uintptr {
		e.envReady(hr, env)
		return sOK
	})
	exe, _ := os.Executable()
	err := createEnvironment(e.dll, userDataDir(os.Getenv("LOCALAPPDATA"), exe, names), opts.ptr(), h.ptr())
	release(h.ptr())
	release(opts.ptr())
	if err != nil {
		e.fail(err)
	}
}

func (e *wv2Engine) envReady(hr, env uintptr) {
	if failed(hr) || env == 0 {
		e.fail(hrErr("creating the WebView2 environment", hr))
		return
	}
	vcall(env, 1)
	e.env = env
	if e.disposed {
		return
	}
	h := newHandler(func(hr, ctl uintptr) uintptr {
		e.controllerReady(hr, ctl)
		return sOK
	})
	hr = vcall(env, 3, uintptr(e.host.Handle), h.ptr()) // CreateCoreWebView2Controller
	release(h.ptr())
	if failed(hr) {
		e.fail(hrErr("CreateCoreWebView2Controller", hr))
	}
}

func (e *wv2Engine) controllerReady(hr, ctl uintptr) {
	if failed(hr) || ctl == 0 {
		e.fail(hrErr("creating the WebView2 controller", hr))
		return
	}
	vcall(ctl, 1)
	e.ctl = ctl
	if e.disposed {
		e.closeController()
		return
	}
	out := heap[uintptr]()
	if hr := vcall(ctl, 25, addr(out)); failed(hr) { // get_CoreWebView2
		e.fail(hrErr("get_CoreWebView2", hr))
		return
	}
	e.view = *out
	if vcall(e.view, 3, addr(out)) == sOK { // get_Settings
		vcall(*out, 8, 0)                        // put_AreDefaultScriptDialogsEnabled: ScriptDialogOpening fires only without them
		vcall(*out, 12, b2u(e.opts.Inspectable)) // put_AreDevToolsEnabled
		release(*out)
	}
	vcall(ctl, 4, 1) // put_IsVisible
	e.applyScript()
	liveEngines = append(liveEngines, e)
	e.resize()
	e.hookEvents()
	for s := range e.schemes {
		u := utf16Z(s + "://*")
		vcall(e.view, 57, addr(&u[0]), 0) // AddWebResourceRequestedFilter(uri, ALL)
	}
	e.addScripts(0)
}

func b2u(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// addScripts registers the document-start scripts one after another: a navigation must not begin before all
// of them are in.
func (e *wv2Engine) addScripts(i int) {
	if i >= len(e.scripts) {
		e.ready()
		return
	}
	u := utf16Z(e.scripts[i])
	h := newHandler(func(hr, id uintptr) uintptr {
		e.addScripts(i + 1)
		return sOK
	})
	hr := vcall(e.view, 27, addr(&u[0]), h.ptr())
	release(h.ptr())
	if failed(hr) {
		e.fail(hrErr("AddScriptToExecuteOnDocumentCreated", hr))
	}
}

func (e *wv2Engine) ready() {
	if e.disposed {
		return
	}
	e.isReady = true
	e.completePopup()
	p := e.pending
	e.pending = nil
	for _, o := range p {
		o.run()
	}
}

func (e *wv2Engine) fail(err error) {
	if e.err != nil {
		return
	}
	e.err = err
	e.refusePopup()
	p := e.pending
	e.pending = nil
	for _, o := range p {
		o.abort(err)
	}
}

// do runs f now if the view exists, else when it does; abort gets the creation error.
func (e *wv2Engine) do(f func(), abort func(error)) {
	switch {
	case e.disposed:
		abort(errors.New("webview: disposed"))
	case e.err != nil:
		abort(e.err)
	case e.isReady:
		f()
	default:
		e.pending = append(e.pending, op{f, abort})
		e.start()
	}
}

func (e *wv2Engine) resize() {
	if e.ctl == 0 || e.host.IsDisposed() {
		return
	}
	a := e.host.GetClientAreaInPixels()
	r := heap[[4]int32]()
	*r = [4]int32{0, 0, a.Width, a.Height}
	if isARM64 {
		// Windows ARM64 passes a 16-byte struct in two registers, x64 by reference.
		w := (*[2]uintptr)(unsafe.Pointer(r))
		vcall(e.ctl, 6, w[0], w[1])
		return
	}
	vcall(e.ctl, 6, addr(r)) // put_Bounds
}

func (e *wv2Engine) hookEvents() {
	w := e.w
	add := func(slot int, target uintptr, fn func(a, b uintptr)) {
		h := newHandler(func(a, b uintptr) uintptr {
			if !e.disposed {
				fn(a, b)
			}
			return sOK
		})
		tok := heap[int64]()
		vcall(target, slot, h.ptr(), addr(tok))
		release(h.ptr())
	}
	str := func(obj uintptr, slot int) string {
		out := heap[uintptr]()
		if vcall(obj, slot, addr(out)) != sOK {
			return ""
		}
		return takeString(*out)
	}
	add(7, e.view, func(_, args uintptr) { // NavigationStarting
		e.cancelled = false
		e.lastURL = str(args, 3)
		if e.policy != nil && !e.policy(e.lastURL, true) {
			e.cancelled = true
			vcall(args, 8, 1) // put_Cancel
			return
		}
		w.navStarted(e.lastURL)
	})
	add(17, e.view, func(_, args uintptr) { // FrameNavigationStarting
		if e.policy != nil && !e.policy(str(args, 3), false) {
			vcall(args, 8, 1) // put_Cancel
		}
	})
	add(21, e.view, func(_, args uintptr) { e.scriptDialog(args) }) // ScriptDialogOpening
	add(15, e.view, func(_, args uintptr) {                         // NavigationCompleted
		ok := heap[int32]()
		status := heap[int32]()
		vcall(args, 3, addr(ok))
		vcall(args, 4, addr(status))
		// A load replaced by a newer one completes as CONNECTION_ABORTED, reported with the old document's
		// URL; only the last load's result counts.
		superseded := e.loads > 1 && *ok == 0 && *status == wv2ConnectionAborted
		if e.loads > 0 {
			e.loads--
		}
		if superseded {
			return
		}
		if e.cancelled && *ok == 0 && *status == wv2OperationCanceled {
			e.cancelled = false
			return
		}
		u := e.url()
		if *ok != 0 {
			e.host.GetDisplay().AsyncExec(jrt.NewRunnable(func() { w.navFinished(u) }))
		} else {
			w.navFailed(u, fmt.Errorf("webview: navigation failed (COREWEBVIEW2_WEB_ERROR_STATUS %d)", *status))
		}
	})
	add(46, e.view, func(_, _ uintptr) { // DocumentTitleChanged
		if w.OnTitleChanged != nil {
			w.OnTitleChanged(str(e.view, 48))
		}
	})
	add(25, e.view, func(_, args uintptr) { // ProcessFailed
		kind := heap[int32]()
		if vcall(args, 3, addr(kind)) == sOK {
			e.processFailed(*kind)
		}
	})
	add(34, e.view, func(_, args uintptr) { // WebMessageReceived
		m := messageText(str(args, 4))
		if w.bridgeMessage(m, str(args, 3)) { // Source: the URL of the document that sent it
			return
		}
		if w.OnMessage != nil {
			w.OnMessage(m)
		}
	})
	add(55, e.view, func(_, args uintptr) { e.serve(args) }) // WebResourceRequested
	e.hookWindowEvents(add)
	add(13, e.ctl, func(_, args uintptr) { // MoveFocusRequested
		reason := heap[int32]()
		vcall(args, 3, addr(reason))
		switch *reason {
		case 0:
			e.host.TraverseTraversal(swt.TRAVERSE_TAB_NEXT)
		case 1:
			e.host.TraverseTraversal(swt.TRAVERSE_TAB_PREVIOUS)
		default:
			return
		}
		vcall(args, 5, 1) // put_Handled
	})
}

// processFailed handles COREWEBVIEW2_PROCESS_FAILED. The browser process exiting (kind 0) kills
// the engine, like a broken runtime at creation (see start): every later call would fail at the
// COM level anyway. A render or frame render exit (kind 1, 3) is recovered by the runtime with the
// next navigation, so only the loads in flight abort and the engine stays usable. The remaining
// kinds (GPU, utility, unresponsive, ...) leave the page alive and are not failures here.
func (e *wv2Engine) processFailed(kind int32) {
	if kind != 0 && kind != 1 && kind != 3 {
		return
	}
	err := fmt.Errorf("webview: WebView2 process failed (kind %d)", kind)
	if kind == 0 {
		e.fail(err)
		return
	}
	// The loads in flight died with the process and never complete: resetting the count keeps a
	// late CONNECTION_ABORTED of the dead load from classifying the next one as superseded.
	e.loads = 0
	e.cancelled = false
	p := e.pending
	e.pending = nil
	for _, o := range p {
		o.abort(err)
	}
	if e.lastURL != "" {
		e.w.navFailed(e.lastURL, err)
	}
}

// scriptDialog gets every page dialog, as the default ones are off. window.gowt.call's prompt goes to
// the handler; the rest get gowt's boxes. An event left unaccepted counts as cancelled.
func (e *wv2Engine) scriptDialog(args uintptr) {
	kind := heap[int32]()
	if vcall(args, 4, addr(kind)) != sOK { // get_Kind
		return
	}
	if *kind != wv2DialogPrompt || e.call == nil || !e.answerCall(args) {
		e.pageDialog(args, *kind)
	}
}

// answerCall reports whether args was the call marker's prompt, answered or refused.
func (e *wv2Engine) answerCall(args uintptr) bool {
	def := heap[uintptr]()
	if vcall(args, 7, addr(def)) != sOK || takeString(*def) != wv2CallMark { // get_DefaultText
		return false
	}
	from := heap[uintptr]()
	if vcall(args, 3, addr(from)) != sOK || !isMainDocument(takeString(*from), e.url(), e.lastURL) { // get_Uri
		// A subframe asked: answer empty so the marker prompt does not reach the user, and never call f.
		empty := utf16Z("")
		vcall(args, 9, addr(&empty[0]))
		vcall(args, 6)
		return true
	}
	msg := heap[uintptr]()
	if vcall(args, 5, addr(msg)) != sOK { // get_Message
		return true
	}
	reply := utf16Z(e.call(takeString(*msg)))
	vcall(args, 9, addr(&reply[0])) // put_ResultText
	vcall(args, 6)                  // Accept
	return true
}

// pageDialog shows the page's own dialog after the event handler returned, as a modal loop inside the
// handler would block WebView2's callback; the deferral holds the page until it is answered.
func (e *wv2Engine) pageDialog(args uintptr, kind int32) {
	str := func(slot int) string {
		out := heap[uintptr]()
		if vcall(args, slot, addr(out)) != sOK {
			return ""
		}
		return takeString(*out)
	}
	msg, def := str(5), str(7)
	d := heap[uintptr]()
	if vcall(args, 10, addr(d)) != sOK { // GetDeferral
		return
	}
	deferral := *d
	vcall(args, 1) // AddRef: args outlives the handler
	e.host.GetDisplay().AsyncExec(jrt.NewRunnable(func() {
		defer func() { vcall(deferral, 3); release(deferral); release(args) }() // Complete
		if e.disposed {
			return
		}
		ok, text := pageDialog(e.host.GetShell(), kind, msg, def)
		if !ok {
			return
		}
		if kind == wv2DialogPrompt {
			r := utf16Z(text)
			vcall(args, 9, addr(&r[0])) // put_ResultText
		}
		vcall(args, 6) // Accept
	}))
}

func (e *wv2Engine) serve(args uintptr) {
	req := heap[uintptr]()
	if vcall(args, 3, addr(req)) != sOK { // get_Request
		return
	}
	defer release(*req)
	str := func(slot int) string {
		out := heap[uintptr]()
		if vcall(*req, slot, addr(out)) != sOK {
			return ""
		}
		return takeString(*out)
	}
	url, method := str(3), str(5)
	var r *Response
	if h := e.schemes[schemeOf(url)]; h != nil {
		r = e.w.withPolicy(h(Request{URL: url, Method: method}))
	}
	if r == nil {
		r = &Response{Status: 404}
	} else if r.Status == 0 {
		cp := *r
		cp.Status = 200
		r = &cp
	}
	var body unsafe.Pointer
	if len(r.Body) > 0 {
		body = unsafe.Pointer(&r.Body[0])
	}
	stream, _, _ := procMemStream.Call(uintptr(body), uintptr(len(r.Body)))
	if stream == 0 {
		return
	}
	defer release(stream)
	reason, headers := utf16Z(statusText(r.Status)), utf16Z(responseHeaders(r))
	resp := heap[uintptr]()
	if failed(vcall(e.env, 4, stream, uintptr(r.Status), addr(&reason[0]), addr(&headers[0]), addr(resp))) {
		return
	}
	vcall(args, 5, *resp) // put_Response
	release(*resp)
}

func (e *wv2Engine) control() *swt.Composite { return e.host }

func (e *wv2Engine) navigationFailed(url string) func(error) {
	return func(err error) {
		e.w.navFailed(url, err)
	}
}

// load defers the navigation to the end of the UI turn, where a newer load replaces it: a page that sets its
// content in a loop gets one navigation. Whatever else talks to the view flushes it first.
func (e *wv2Engine) load(slot int, content, url string) {
	if e.deferred == nil {
		e.host.GetDisplay().AsyncExec(jrt.NewRunnable(e.flush))
	} else if e.policy != nil {
		// The replaced load never starts; its listeners still see it, as SWT's Edge reports each one.
		e.policy(e.deferredURL, true)
	}
	e.deferredURL = url
	if url == "" {
		e.deferredURL = "about:blank" // content loaded with setHTML
	}
	e.deferred = func() { e.loadNow(slot, content, url) }
}

func (e *wv2Engine) flush() {
	if f := e.deferred; f != nil {
		e.deferred = nil
		f()
	}
}

func (e *wv2Engine) loadNow(slot int, content, url string) {
	e.do(func() {
		e.loads++
		u := utf16Z(content)
		if hr := vcall(e.view, slot, addr(&u[0])); failed(hr) {
			e.loads--
			e.navigationFailed(url)(hrErr("Navigate", hr))
		}
	}, e.navigationFailed(url))
}

func (e *wv2Engine) navigate(url string) { e.load(5, url, url) }

// baseURL is ignored: NavigateToString has no base, and its content is limited to 2 MB.
func (e *wv2Engine) setHTML(html, baseURL string) { e.load(6, html, "") }

func (e *wv2Engine) eval(js string, done func(string, error)) {
	e.flush()
	e.do(func() {
		u := utf16Z(evalWrapper(js))
		h := newHandler(func(hr, res uintptr) uintptr {
			if failed(hr) {
				done("", hrErr("ExecuteScript", hr))
				return sOK
			}
			s, err := evalResult(goString(res))
			done(s, err)
			return sOK
		})
		hr := vcall(e.view, 29, addr(&u[0]), h.ptr())
		release(h.ptr())
		if failed(hr) {
			done("", hrErr("ExecuteScript", hr))
		}
	}, func(err error) { done("", err) })
}

func (e *wv2Engine) addScript(js string) {
	if !e.isReady {
		e.scripts = append(e.scripts, js)
		return
	}
	u := utf16Z(js)
	h := newHandler(func(hr, id uintptr) uintptr { return sOK })
	vcall(e.view, 27, addr(&u[0]), h.ptr())
	release(h.ptr())
}

// addScriptTopFrame runs js in the top frame only; WebView2 has no main-frame-only injection, so the
// script guards itself, and the origin of the sender, which bridgeMessage checks, stays authoritative.
func (e *wv2Engine) addScriptTopFrame(js string) {
	e.addScript("if(window.top===window){" + js + "}")
}

func (e *wv2Engine) handleScheme(scheme string, h SchemeHandler) error {
	if e.started {
		return errors.New("webview: HandleScheme after the first load")
	}
	e.schemes[strings.ToLower(scheme)] = h
	return nil
}

func (e *wv2Engine) pageStarted() bool { return e.view != 0 }

func (e *wv2Engine) goBack()    { e.nav(40) }
func (e *wv2Engine) goForward() { e.nav(41) }
func (e *wv2Engine) reload()    { e.nav(31) }

// showInspector opens the DevTools window of the page. Before the view exists the call waits with the
// other operations, as a load does, and a failure then has no caller to report to.
func (e *wv2Engine) showInspector() error {
	if e.err != nil {
		return e.err
	}
	if e.view != 0 {
		if hr := vcall(e.view, 51); failed(hr) { // OpenDevToolsWindow
			return hrErr("OpenDevToolsWindow", hr)
		}
		return nil
	}
	e.do(func() { vcall(e.view, 51) }, func(error) {}) // OpenDevToolsWindow
	return nil
}

func (e *wv2Engine) canGoBack() bool    { return e.flag(38) }
func (e *wv2Engine) canGoForward() bool { return e.flag(39) }

func (e *wv2Engine) flag(slot int) bool {
	if e.view == 0 || e.disposed {
		return false
	}
	out := heap[int32]()
	return vcall(e.view, slot, addr(out)) == sOK && *out != 0
}

func (e *wv2Engine) stop() { e.nav(43) }

// Set before the first load, so the events are hooked after it.
func (e *wv2Engine) setNavigationPolicy(f func(url string, mainFrame bool) bool) { e.policy = f }

// window.gowt.call exists only with a handler, as without one its marker prompt would reach the user.
func (e *wv2Engine) setCallHandler(f func(msg string) string) {
	if e.call == nil {
		e.addScript(wv2CallBridge)
	}
	e.call = f
}

func (e *wv2Engine) nav(slot int) {
	e.flush()
	if e.view != 0 && !e.disposed {
		vcall(e.view, slot)
	}
}

func (e *wv2Engine) url() string {
	if e.view == 0 || e.disposed {
		return ""
	}
	out := heap[uintptr]()
	if vcall(e.view, 4, addr(out)) != sOK { // get_Source
		return e.lastURL
	}
	return takeString(*out)
}

func (e *wv2Engine) closeController() {
	if e.ctl != 0 {
		vcall(e.ctl, 24) // Close
	}
}

func (e *wv2Engine) release() {
	if e.disposed {
		return
	}
	e.disposed = true
	e.refusePopup()
	for i, l := range liveEngines {
		if l == e {
			liveEngines = append(liveEngines[:i], liveEngines[i+1:]...)
			break
		}
	}
	e.closeController()
	release(e.view)
	release(e.ctl)
	release(e.env)
	e.view, e.ctl, e.env = 0, 0, 0
	e.fail(errors.New("webview: disposed"))
}

func (e *wv2Engine) dispose() { e.host.Dispose() }
