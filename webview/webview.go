// Package webview embeds the system web view (WKWebView on macOS, WebView2 on Windows, WebKitGTK 4.1 on Linux) in an SWT Composite and bridges
// it to Go: custom URL schemes served from Go, named calls and events, page-to-Go messages, async script evaluation.
// Everything must be called on the SWT UI thread; callbacks run there too.
package webview

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/haiodo/gowt/internal/shot"
	"github.com/haiodo/gowt/swt"
)

type Options struct {
	// Inspectable turns the developer tools on: ShowInspector opens them, and on macOS it also lets
	// Safari's Web Inspector attach (macOS 13.3+).
	Inspectable bool

	// ContentSecurityPolicy is the policy the answers of a SchemeHandler carry, unless the handler set
	// a Content-Security-Policy header itself. Empty means the default policy, "none" means no header.
	ContentSecurityPolicy string

	// host is set by NewOn: an engine that can use it as the hosting Composite does, the others put a child in it.
	host *swt.Composite
	// popup is set by NewWindow.NewOn: the engine makes the view for that request.
	popup *NewWindow
}

type Request struct{ URL, Method string }

type Response struct {
	Status   int // 0 means 200
	MimeType string
	Headers  map[string]string
	Body     []byte
}

// SchemeHandler answers requests to a custom scheme; a nil Response is a 404.
type SchemeHandler func(req Request) *Response

type WebView struct {
	// OnMessage gets what the page passes to window.gowt.postMessage (non-strings as JSON).
	OnMessage            func(msg string)
	OnNavigationStarted  func(url string)
	OnNavigationFinished func(url string)
	OnNavigationFailed   func(url string, err error)
	OnTitleChanged       func(title string)

	e engine

	bridge bridge

	// token is what every call from the page must carry; only the top frame is given it.
	token string
	// csp goes on the scheme answers, "" for none.
	csp string
	// inspectable is Options.Inspectable, which ShowInspector needs.
	inspectable bool
	// origins are the foreign origins AllowOrigin allowed; schemes are those HandleScheme serves.
	origins map[string]bool
	schemes map[string]bool

	disposed bool
}

type engine interface {
	control() *swt.Composite
	navigate(url string)
	setHTML(html, baseURL string)
	eval(js string, done func(result string, err error))
	addScript(js string)
	// addScriptTopFrame runs js at document start in the top frame only, so a frame of another origin
	// never sees it.
	addScriptTopFrame(js string)
	goBack()
	goForward()
	reload()
	// showInspector opens the page inspector, or says why it cannot.
	showInspector() error
	url() string
	handleScheme(scheme string, h SchemeHandler) error
	// pageStarted reports whether the native view exists, which ends Handle and HandleScheme.
	pageStarted() bool
	dispose()
}

// Container is where a web view goes: a gowt container (Panel, Window, Group, ...) or an swt.Composite.
type Container interface{ AsComposite() *swt.Composite }

// New adds a web view filling a new Composite inside parent; give parent a Fill layout, gowt.Fill(...),
// so that the view takes its whole area. The native view is created at the first load, so
// HandleScheme and AddScript must come before it.
func New(parent Container, opts Options) (*WebView, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("webview: no random token: %w", err)
	}
	w := &WebView{token: hex.EncodeToString(b), csp: cspFor(opts.ContentSecurityPolicy), inspectable: opts.Inspectable}
	e, err := newEngine(w, parent.AsComposite(), opts)
	if err != nil {
		return nil, err
	}
	if opts.host == nil {
		// The new host child gets its bounds only when the parent lays out: a window sized before Show may never resize again.
		parent.AsComposite().Layout()
	}
	w.e = e
	e.addScript(bridgeScript)
	e.addScriptTopFrame(tokenScript(w.token))
	shot.WebViewCreated()
	return w, nil
}

func (w *WebView) navStarted(url string) {
	shot.NavStarted()
	if w.OnNavigationStarted != nil {
		w.OnNavigationStarted(url)
	}
}

func (w *WebView) navFinished(url string) {
	shot.NavDone()
	if w.OnNavigationFinished != nil {
		w.OnNavigationFinished(url)
	}
}

func (w *WebView) navFailed(url string, err error) {
	shot.NavDone()
	if w.OnNavigationFailed != nil {
		w.OnNavigationFailed(url, err)
	}
}

// Control is the Composite hosting the view: set its layout data, size and visibility.
func (w *WebView) Control() *swt.Composite { return w.e.control() }

func (w *WebView) Navigate(url string)          { w.e.navigate(url) }
func (w *WebView) SetHTML(html, baseURL string) { w.e.setHTML(html, baseURL) }

// AddScript runs js at document start, before page scripts, in every page loaded afterwards.
func (w *WebView) AddScript(js string) { w.e.addScript(js) }

// HandleScheme serves scheme:// URLs from Go and allows the pages of scheme to call Go. Its answers
// carry Options.ContentSecurityPolicy. It fails once the page has been loaded.
func (w *WebView) HandleScheme(scheme string, h SchemeHandler) error {
	if err := w.e.handleScheme(scheme, h); err != nil {
		return err
	}
	if w.schemes == nil {
		w.schemes = map[string]bool{}
	}
	w.schemes[strings.ToLower(scheme)] = true
	return nil
}

// Eval runs js as a script and reports its completion value as JSON text ("" for undefined), or the
// script error, asynchronously. The script goes to the evaluate call of the engine, which the page's
// Content-Security-Policy does not restrict; Windows needs a single expression, its runtime reports the
// value of one.
func (w *WebView) Eval(js string, done func(result string, err error)) {
	w.e.eval(js, done)
}

func (w *WebView) GoBack()    { w.e.goBack() }
func (w *WebView) GoForward() { w.e.goForward() }
func (w *WebView) Reload()    { w.e.reload() }

// ShowInspector opens the developer tools of the page: the DevTools window of WebView2 and the inspector
// pane of WebKitGTK. macOS has no public call for it - Safari's Web Inspector attaches to a view made with
// Options.Inspectable - so it returns an error there, as it does without the option.
func (w *WebView) ShowInspector() error {
	switch {
	case w.disposed:
		return errors.New("webview: disposed")
	case !w.inspectable:
		return errors.New("webview: ShowInspector needs Options.Inspectable")
	}
	return w.e.showInspector()
}

// URL is the current page's URL ("" before the first load).
func (w *WebView) URL() string { return w.e.url() }

func (w *WebView) Dispose() {
	w.disposed = true
	w.e.dispose()
}

var errNotImplemented = errors.New("webview: not implemented on this OS")
