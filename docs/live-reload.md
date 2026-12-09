# Live reload: edit an app while it runs

`tooling/gowtdev` runs a gowt app while it is written: on a change of its sources it rebuilds the app, asks the running one for a snapshot, stops it and starts the new build with that snapshot. The window comes back where it was, with the same tab open, the same tree nodes expanded and the same values in the stores, so an edit shows up in the screen you were looking at instead of in a screen you set up again by hand.

The program of this page is [`examples/livereload`](../examples/livereload): a counter and a note in stores, and a window, a tab folder and a tree remembered.

## Run it

The tool is its own Go module (`tooling/gowtdev/go.mod`), so `go run ./tooling/gowtdev` from the repository root fails with `main module (github.com/haiodo/gowt) does not contain package ...`; `go run` runs it from its own directory. The app directory, `.` by default, is read from there:

```sh
cd tooling/gowtdev
go run . ../../examples/livereload
```

The first build and start print one line:

```
first start: window ready 983 ms (build 572 ms)
```

Every change after that prints one line too: the time from the walk that noticed the change to the new window answering, the share the compiler took and the rest, which is the snapshot, the quit, the start and the ping of the new build.

```
change -> window ready 498 ms (build 160 ms, stop and start 337 ms)
```

The numbers are measured on macOS arm64 in this repository, with a warm build cache; the first build of a checkout is around a second and a half. The change is counted from the walk that finds it, so a save costs up to one `-interval` more before the line starts.

Ctrl+C stops the app and removes the private directory of the run: the data directory the app used, its log and the snapshot.

| Flag | Effect |
|---|---|
| `-bin <path>` | where the binary goes, `<app dir>/gowt-dev-app` by default; that file is not in `.gitignore`, so `-bin ../../bin/livereload` keeps a checkout clean (`bin/` is ignored) |
| `-tags a,b` | extra build tags after `gowtqa`, for an app's own tag such as `debugctx` |
| `-interval <dur>` | how often the sources are walked for a change, `300ms` by default |

## What the app needs

| In the app | Why |
|---|---|
| `gowt.Remember("window")` on the window | its bounds and size and the `gowt.ID` of the control with the focus; without it the snapshot holds no window state, and the tool prints `the snapshot holds no window state; a gowt.Remember on the window is what brings it back in place` once |
| `gowt.Remember` on a `Tabs`, `Tree` or `Scroll` | the selected tab, the expanded node paths, the scroll origin |
| `gowt.NewStore(name, v)` for the app's own values | a store is written into the snapshot by name, and set back on the next start |
| `gowt.ID` on the controls | the focus comes back to the field that had it |

```go
count := gowt.NewStore("livereload.count", 0)     // declared once, at startup
note := gowt.NewStore("livereload.note", "")

err := gowt.Run(func(app *gowt.App) {
	w := app.Window("Live reload",
		gowt.Remember("window"),
		gowt.Label("", gowt.ID("count"), gowt.BindText(rx.Compute(func() string {
			return fmt.Sprintf("Count: %d", count.Get())
		}))),
		gowt.Button("Count", gowt.ID("count-button"), gowt.OnClick(func() { count.Set(count.Peek() + 1) })),
		gowt.Tabs(gowt.Remember("tabs"), gowt.Grow(),
			gowt.Tab("Note", gowt.Text(gowt.ID("note"), gowt.BindText(note.State),
				gowt.OnChange(func(s string) { note.Set(s) }))),
			gowt.Tab("Tree", gowt.Tree(gowt.Remember("tree"), gowt.Init(func(t *gowt.TreeView) {
				src := t.Node("src")
				src.Node("main.go")
				src.SetExpanded(true)
			})))),
	)
	w.SetSize(420, 300)
	w.Show()
})
```

Nothing else is needed in the app: the snapshot is served by the QA build itself (package `gowt` wires it in `qa_on.go`), and the document is written and applied by the tool. What `Remember` and `NewStore` carry, and the errors a document may report, are in [agents.md](agents.md#store-and-snapshot); the protocol commands are in [qa.md](qa.md#snapshot-and-restore).

What is *not* carried is everything else: the text of a field that is not bound to a store, a table's rows, the children a tree builds in `OnExpand` (the restore expands the nodes it finds and fires no `OnExpand`). A widget with state of its own joins by implementing `gowt.Remembered` - `SnapshotState` and `RestoreState`.

## What the process expects

- The app is built with `-tags gowtqa`, because the snapshot lives in the QA build: without the tag the program has no server, and `GOWT_QA_SNAPSHOT` does nothing. The tool passes three variables to the app and drops any `GOWT_QA_*` it inherited: `GOWT_QA_SOCKET` (its socket), `GOWT_QA_DATA` (a private data directory, so a run of an app that writes files does not touch the user's own) and, from the second start on, `GOWT_QA_SNAPSHOT` (the document). An app that writes files should use `qa.EnvData` when it is set.
- One cycle is: build, then snapshot the running app, then quit it, then start the new build with the snapshot. The build comes first, so a build that fails prints the compiler's output and leaves the running app alone; the next change tries again. A change that only touches an app's dependency outside its directory is not seen: the tool walks the app directory.
- The watcher polls: every interval it walks the app directory for `.go` files, `go.mod` and `go.sum`, and skips `vendor`, `testdata` and the directories whose name starts with `.` or `_`.
- A snapshot is applied after the setup function has built the window and before the event loop runs. The QA build opens its windows without taking the focus on macOS and Windows, so a restart does not pull the user out of another window; on Linux the windows open normally.

## A page from a dev server

`tooling/gowtdev` reloads the app; the page of a web view can instead come from a dev server and reload itself. [Vite](https://vite.dev) serves `http://localhost:5173` while its client swaps modules inside the page (HMR), so an edit of the page's sources reaches the view without a rebuild or a restart of the app:

```go
wv, err := webview.New(host, webview.Options{Inspectable: true})
if err != nil {
	return err
}
if err := wv.AllowOrigin("http://localhost:5173"); err != nil { // the origin, before the first load
	return err
}
if err := wv.Handle("save", func(a json.RawMessage) (any, error) { return save(a) }); err != nil {
	return err
}
wv.Navigate("http://localhost:5173")
```

`AllowOrigin` takes an origin and refuses a path or a query; it must run before the first load, and a page of an origin the app does not serve cannot call Go: its `window.gowt.invoke` rejects with an error that names the origin. `Options.ContentSecurityPolicy` is not in play for that page either: it goes on the answers of `HandleScheme`, and this page carries the dev server's own headers, so its scripts and Vite's client run as they do in a browser. An edit of the app's Go sources still restarts the app through `gowtdev`, and the view then loads the page from the dev server again.

`WebView.Reload()` reloads the page by hand, for a page whose own state HMR kept, and `WebView.Navigate` with the same address starts it over.

### Opening the inspector

| OS | How |
|---|---|
| Windows | `WebView.ShowInspector()` opens the DevTools window of WebView2. |
| Linux | `WebView.ShowInspector()` opens the inspector pane of WebKitGTK. |
| macOS | No public call: `WebView.ShowInspector()` returns an error, and the page appears in Safari's Develop menu (`Develop > <this Mac> > <page>`), where the Web Inspector attaches to the view. |

`ShowInspector` and Safari's menu both need `webview.Options.Inspectable`, which turns the developer tools on: a view made without it returns an error that names the option instead of doing nothing.

## Limits

- **Checked on one example only.** `examples/livereload` was run on macOS. The pilot application this feature was meant for (`fusion-desktop`) was not available, so the mode has not been tried on a real app, with a large interface, native toolbars or a web view.
- **Linux and Windows were not run.** Neither the loop nor a restart was tried on those stands.
- **Windows does not rebuild a running app.** Windows refuses to replace a running executable, so a build while the app runs fails, the app keeps running and the change never reaches the screen; the tool reports the build failure and waits for the next change. The first build and start are unaffected.
- **Linux takes the focus.** Its windows open normally, so each restart brings the window to the front.
- **The state outside `Remember` and `NewStore` is lost** with every restart, including what the widgets hold themselves.
