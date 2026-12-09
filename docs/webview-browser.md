# Web view and Browser

<img src="img/art/webview-browser.png" alt="Gopher in a porthole with web pages around" width="220" align="right">

Examples: [`examples/webview`](../examples/webview), [`examples/hybrid`](../examples/hybrid), [`examples/browser`](../examples/browser).

Two packages put a web page next to native widgets. Both use the system engine, so no browser is bundled.

| | `webview` | `browser` |
|---|---|---|
| What | small hand-written Go API | SWT's `Browser` widget, translated, with `webview` as its engine |
| Engine | WKWebView (macOS), WebKitGTK 4.1 (Linux), WebView2 (Windows, not checked on real Windows) | the same |
| Use it for | new code | porting SWT code, or SWT's listener model |

<br clear="right">

## webview

```go
var host *gowt.Panel
w.Add(gowt.Fill(gowt.Grow(), gowt.Ref(&host)))
wv, err := webview.New(host, webview.Options{})
if err != nil { /* engine missing */ }
wv.HandleScheme("app", func(r webview.Request) *webview.Response {
	return &webview.Response{MimeType: "text/html", Body: page}
})
wv.OnMessage = func(msg string) { /* page called window.gowt.postMessage(...) */ }
w.Show()
wv.Navigate("app://localhost/")
```

- The parent is a gowt container (`*gowt.Panel`, `*gowt.Window`, ...) or an `*swt.Composite`. Make it a `gowt.Fill(...)` so the view fills it.
- `SetCallHandler(f func(msg string) string) bool` sets a synchronous page-to-Go call (the page calls `window.gowt.call`); it is what `BrowserFunction` uses. `SetNavigationPolicy(f func(url string, mainFrame bool) bool) bool` lets Go cancel a navigation. Both return false if the engine lacks the feature.
- `SetNewWindowHandler(f func(n *NewWindow) *WebView) bool` decides what `window.open` and `target=_blank` get: `f` makes the view with `n.NewOn(host, opts)` and returns it, or returns nil to refuse. `SetShowHandler` fires when the new page wants its window shown (with the `window.open` features), `SetCloseHandler` on `window.close`, `SetStatusHandler` with the link under the pointer. The new view shares the session and the user scripts of its opener.
- `Load(LoadRequest)` navigates with a method (GET or POST), headers and a body. On Linux the POST goes through `net/http`, because WebKitGTK has no API for it: WebKit's cookie jar and proxy settings do not apply to that request.
- `SetScriptEnabled(on bool) bool` switches page scripts for the pages loaded afterwards.
- Package functions `Cookies(url, done)`, `SetCookie(url, header, done)` and `ClearSessionCookies(done)` reach the cookie store the views share (`WKHTTPCookieStore`, `WebKitCookieManager`, `ICoreWebView2CookieManager`). On Windows they need at least one live view.
- `HandleScheme(scheme, handler)` serves pages from Go (an `embed.FS` or a map), with no local server. `AddScript(js)` runs before the page's own scripts. The native view is created at the first load, so call both before `Navigate`/`SetHTML`.
- `Navigate(url)`, `SetHTML(html, baseURL)`, `Reload`, `Stop`, `GoBack`, `GoForward`, `URL()`.
- `Eval(js, func(resultJSON string, err error))` is asynchronous; the result is JSON text.
- Page to Go: the page calls `window.gowt.postMessage(x)`; Go sees it in `OnMessage` (non-strings arrive as JSON).
- Events are fields: `OnNavigationStarted`, `OnNavigationFinished`, `OnNavigationFailed`, `OnTitleChanged`.
- `New` returns an error when the engine is missing: the WebView2 Runtime on Windows (preinstalled on Windows 11), WebKitGTK on Linux. Show a message instead of failing.
- Everything runs on the UI thread, and callbacks run there too.
- `Options{Inspectable: true}` lets Safari's Web Inspector attach (macOS 13.3+).

### Named calls and events

```go
wv.Handle("save", func(args json.RawMessage) (any, error) {
	var doc struct{ Name string `json:"name"` }
	if err := json.Unmarshal(args, &doc); err != nil {
		return nil, err
	}
	return map[string]bool{"saved": true}, nil
})
wv.OnNavigationFinished = func(string) { wv.Emit("tick", map[string]int{"n": 1}) }
wv.Navigate("app://localhost/")
```

```js
const saved = await window.gowt.invoke("save", {name: "a.txt"}); // the handler's result
const off = window.gowt.on("tick", d => console.log(d.n));       // returns an unsubscribe function
```

- `Handle` registers before the first load, like `HandleScheme`; a repeated name or a late registration is an error. The handler runs on the UI thread, and its error, a panic, an unknown name or arguments that are not JSON reject the promise with `{message}`.
- `webview.Handle[T, R](wv, name, func(T) (R, error))` is the typed form, the one `examples/hybrid` uses: the page's arguments unmarshal into `T` and the result of `R` marshals back, so the handler reads as a plain function, and an argument that does not fit `T` rejects with the unmarshal error that names the field (`json: cannot unmarshal string into Go struct field saveRequest.id of type string`). `T = struct{}` takes a call without arguments (`gowt.invoke("recent")`) and `R = struct{}` answers `{}`. Registration, the reply envelope and the `{message}` reject are those of `Handle`, so the page cannot tell which form registered a name; the generator of the page's types reads these registrations.
- `Emit` reaches the subscribers of the page on screen. There is no queue, so a subscriber hears only what was emitted after it subscribed.
- `window.gowt.postMessage` and `OnMessage` keep working for plain page messages.

A larger program is `cmd/webviewdemo` (a Tree beside a view, pages from `embed.FS`) and `cmd/minibrowser` (tabs of views).

### Hybrid app

`examples/hybrid` is a hybrid application from end to end. The native SWT `Tree` on the left lists the documents, and picking a leaf sends the document to the page with `Emit("doc", ...)`. The page's Save button calls `Handle("save", ...)`, which retitles the window and rebuilds the Recent branch of the tree, and a second call, `Handle("recent", ...)`, returns that list to the page. The page comes from `embed.FS` over `app://` through `HandleScheme`; neither direction needs `Eval`.

### Page types

`tooling/gowttypes` writes the page's TypeScript declarations from the typed registrations of the app's package: one `interface` per type a `webview.Handle[T, R]` call uses, `GowtCommands`, an `invoke` overload per command, `window.gowt` and `declare global`. It is a module of its own, like `tooling/gowtdev`, so `go run` runs it from its own directory; `-dir` is the package and `-out` the file beside the page's script:

```sh
cd tooling/gowttypes
go run . -dir ../../examples/hybrid -out ../../examples/hybrid/page/gowt.d.ts
```

`examples/hybrid/page/gowt.d.ts` is that output, and `app.js` names it with `/// <reference path="./gowt.d.ts" />`, so an editor checks `window.gowt.invoke("save", {id})` against `saveRequest` and reads the reply as `saveReply`:

```ts
export interface Gowt {
  invoke(name: "recent"): Promise<Array<string>>;
  invoke(name: "save", args: SaveRequest): Promise<SaveReply>;
  invoke(name: string, args?: unknown): Promise<unknown>;
  on(name: string, handler: (data: unknown) => void): () => void;
  postMessage(text: string): void;
}
```

- The types map as `string`, `number` and `boolean`, a slice or an array as `Array<T>`, a map with a string key as `Record<string, T>`, a struct as an interface of its own name (the first letter uppercased), and a pointer as its value. `json.RawMessage` is `unknown`, `time.Time` is `string` and `time.Duration` is `number`. A command whose `T` is `struct{}` takes no arguments: the overload is `invoke(name: "recent")` and the map holds `undefined` for the arguments.
- A field's key is its name without a `json` tag, its tag name with one, `,omitempty` is not part of the name and `json:"-"` keeps the field out; an unexported field is not in the JSON at all.
- Anything else - an interface such as `any`, an anonymous struct with fields, a named type that is not a struct, a map with a key that is not a string, `[]byte` (which JSON writes as base64 text, not as a list of numbers), an embedded field - is `unknown`, and the generator names the type and the command on stderr. A command name that is not a string literal, which is what a helper that forwards its own name parameter looks like, is skipped with a warning.
- The interfaces and the commands are sorted by name, so a rerun writes the same file; a package without a typed registration is an error, and no file is written then.

The generator reads one package: a registration in an imported package of the app is not found. The declarations describe the JSON shape of the values only, so a custom marshaler, a `json` option such as `string`, and whether a field is a pointer or omits its empty value do not show; an integer above 2^53 loses precision in a `number`, as it does in the page. The file is for the editor and the page's author, not for the browser: `examples/hybrid` embeds only `page/index.html` and `page/app.js`, so `gowt.d.ts` is not served.

### Page security

- Only the page the app serves may call Go. The pages of the schemes `HandleScheme` serves are allowed; any other page needs `wv.AllowOrigin("https://example.com")`, which takes an origin (a URL with a path or a query is refused), must run before the first load, and keeps the answer of a refused call as a rejected promise whose message names the origin. An `app://` page and an `https://` page are therefore both one call away, and neither needs a policy of its own.
- Every call carries a random token, and only the top frame is given it (`AddScriptTopFrame`), so a frame of another origin cannot pose as the app page. The view checks the sender before it runs a `Handle` handler, so the handler needs no check of its own.
- The answers of a `SchemeHandler` carry `Content-Security-Policy`: `Options.ContentSecurityPolicy`, or the default `default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'` when the option is empty. Pass `"none"` for no header, or set the header on a single `Response` (its own header wins). Under the default a page runs a script served by its own scheme, so keep page code in a file of the scheme (`<script src="/app.js"></script>`): an inline script, an inline event handler (`onclick="..."`) and a script from another origin do not run.
- `Eval` goes to the evaluate call of the engine, not to an `eval` in the page, so a strict policy does not need `'unsafe-eval'` and the page's own policies do not restrict Go's scripts. The engine reports the value: on Windows and Linux the script must be a single expression.
- The engine reports the sender where it can: macOS reads the security origin of the frame, Windows the URL of the source document, Linux only the URL of the view's own document (WebKitGTK does not say which frame sent a message), which is the top document for a page the app loaded.

## Browser

```go
b := browser.NewBrowser(w.AsComposite(), swt.NONE)
b.SetUrl("https://example.com")
b.SetText("<h2>Hello</h2>")
b.AddLocationListener(browser.LocationListenerChangedAdapter(func(e *browser.LocationEvent) { ... }))
```

`Browser` takes an swt composite as parent; every gowt container offers `AsComposite()`. Methods follow SWT: `SetUrl`, `SetText`, `Evaluate`, `Execute`, `GetText`, `Back`, `Forward`, `Refresh`, `Stop`, and the listeners for location, progress and title. `Evaluate`, `Execute` and `GetText` are synchronous: they run the event loop until the page answers (5 s limit). `BrowserFunction` exposes a Go function to the page.

## Known gaps

- Browser does not support the `Authentication` event. An `OpenWindowListener` that leaves `event.browser` unset refuses the window; while it runs, `Evaluate` and `Execute` on the opener only queue the script (the opener's page is blocked in `window.open`).
- macOS reports `StatusText` through a script injected in every frame, so a page that swallows mouse events is silent. Windows needs a WebView2 Runtime with `ICoreWebView2_12` for it.
- Windows `SetCookie` passes `Expires` as a double argument of a COM call through Go's syscall stub; that path has never run.
- `Evaluate`, `Execute` and `GetText` called from inside a `BrowserFunction` throw at once.
- History queries, `Stop`, the navigation policy that lets `LocationListener.Changing` cancel, and the call handler behind `BrowserFunction` (`WebView.SetCallHandler`) are implemented for all three engines (`webview_darwin.go`, `webview_linux.go`, `webview_windows.go`).
- Browser tests (`tests/expected*.txt`): Linux 201 pass and 0 fail of 209 (8 skipped). macOS: the listed gaps are implemented but not yet run there.
- Linux: WebKitGTK does not report which frame navigates, so the navigation policy always gets `mainFrame=true`.
- Page dialogs (`alert`, `confirm`, `prompt`, `beforeunload`): Windows turns the WebView2 default dialogs off and shows its own message box or input box; macOS shows an `NSAlert` sheet on the view's window (title "The page at host says:"; `prompt` has a text field), answered once, and cancelled when the view is disposed while it is up; WKWebView has no `beforeunload` hook, so that dialog never appears; Linux shows the WebKitGTK default dialog. `SetPageDialog` in the export test files answers the dialogs without UI on Windows and macOS.
- Windows: the WebView2 code (COM callbacks written in Go, no `WebView2Loader.dll`) runs on a real Windows 11 arm64 VM with WebView2 Runtime 155: `TestWebView`, `TestWebViewWindows`, `TestWebViewOptional` and `TestWebViewScriptDialogs` pass when run one per process (run in one process, the later ones fail after the first `Run`, also before the dialog fix). x64 was not checked. Under CrossOver pages never finish loading (see [platforms.md](platforms.md)).
- The examples in this repository were type-checked for the three OSes but not run.
