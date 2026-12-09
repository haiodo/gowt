# gowt internals: repository map, translator, ports

<img src="img/art/internals.png" alt="Gopher mechanic with a wrench inside a machine" width="220" align="right">

How the repository is laid out and how the SWT port is built. To use gowt see [README.md](README.md). Platform status and test numbers: [platforms.md](platforms.md).

gowt is Eclipse SWT translated from Java to Go by a translator in this repository (`tooling/j2go`, built on Eclipse JDT), with hand-written code where translation does not apply. The generated Go is committed, so users need neither Java nor the SWT sources. Three platform ports exist: macOS (SWT's `cocoa`), Windows (`win32`) and Linux (`gtk`, GTK 3). Everything builds with `CGO_ENABLED=0` by default; the OS libraries are loaded at run time. On all three platforms, `CGO_ENABLED=1 -tags gowtcgo` selects direct cgo for the generated AppKit/Win32/GTK calls and the CoreGraphics/Direct2D/cairo renderer; callbacks and the remaining hand-written bindings keep their default backend. This opt-in mode needs a native C toolchain; the default mode keeps cross-compilation.

<br clear="right">

## Repository map

| Path | What |
|---|---|
| root (`gowt`) | The facade: `App`, `Window`, widgets, layouts, dialogs, menus, graphics, theme. Hand-written; design in [facade.md](facade.md) |
| `look/`, `icons/`, `svg/` | Hand-written packages of the facade: platform look, named icons, SVG rasterizer |
| `swt/` | The generated SWT API, one Go package (SWT's Java packages import each other in a cycle, which Go does not allow). Files with the suffix `_darwin.go`, `_windows.go` or `_linux.go` belong to one port, unsuffixed files are shared; `*_manual*.go` are hand-written |
| `internal/cocoa/` | AppKit bindings for darwin, translated from SWT's `Eclipse SWT PI/cocoa`; calls into the Objective-C runtime through purego |
| `internal/win32/` | Win32 bindings, translated from SWT's `Eclipse SWT PI/win32`; DLL calls through `syscall.SyscallN` by default, or direct cgo with `CGO_ENABLED=1 -tags gowtcgo` |
| `internal/gtk/` | GTK 3, GLib, Pango and cairo bindings for linux, loaded through purego by default, or direct cgo with `CGO_ENABLED=1 -tags gowtcgo`. Generated from the GIR files by `tooling/girgen` plus hand-written `glue_*.go` files. Clean room: nothing from SWT's `Eclipse SWT PI/gtk` (LGPL) is read or reused; `tooling/j2go/README.md` "Round 20" |
| `internal/webkit/` | WebKitGTK 4.1 bindings for linux, generated from the GIR files by `tooling/webkitgen` |
| `internal/jrt/` | The subset of the Java runtime the translated code uses |
| `internal/junit/` | JUnit 5 shim for the translated tests |
| `internal/shot/`, `internal/snapcmp/` | Window capture (macOS, Windows, Linux; the capture itself is behind the `gowtsnap` build tag and `GOWT_SNAP`); PNG comparison for snapshots |
| `webview/` | Hand-written system web view (WKWebView, WebKitGTK 4.1, WebView2) |
| `browser/` | SWT's `Browser`, translated, with `webview` as the engine (`webbrowser_manual.go`) |
| `jface/` | A slice of JFace (layout and widget factories), translated from `eclipse.platform.ui`; one source for every OS |
| `winmanifest/` | The Windows manifest as `.syso` objects; the `gowt` facade imports it on Windows, a program on `swt` alone imports it for visual styles and DPI awareness |
| `examples/<topic>/` | Small programs backing the documentation pages |
| `examples/controlexample/` | SWT's ControlExample, translated into its own package on top of `swt` |
| `cmd/` | Demos and tools. Demos written with the facade: `gowtdemo`, `hellogowt`, `icondemo`, `glassdemo`, `backdropdemo`, `finderdemo`, `themecheck`, `webviewdemo`, `minibrowser`, `form`, `paint`, `stack`, `tree`, `widgets2`. On `swt`: `hello`, `images`, `jfacedemo`, `controlexample`. Tools: `swttest` (runs the translated tests), `snapcheck` (compares snapshots), `winprobe` (Windows: checks that every DLL function the bindings call resolves, opens no window), `fieldcheck` (runs the suites on a real machine into one zip, [field-check.md](field-check.md); `tooling/fieldreport` compares those zips) |
| `tests/swttests/`, `tests/jfacetests/` | SWT's and JFace's JUnit tests, translated |
| `tests/expected*.txt`, `tests/snapshots*/` | The per-OS regression gates and snapshot references |
| `tooling/j2go/` | The Java-to-Go translator, with its notes in `tooling/j2go/README.md` |
| `tooling/port.sh` | Runs the translator over the SWT (and JFace) sources for one platform |
| `tooling/girgen/`, `tooling/webkitgen/` | GIR-to-Go generators for `internal/gtk` and `internal/webkit` |
| `tooling/apidump/` | Dumps exported API; the gates of `make api-check` |
| `tooling/mksyso/` | Writes the Windows `.syso` resource objects in pure Go |
| `tooling/darwin/mkapp.sh`, `tooling/linux/` | macOS `.app` bundles; the Linux Docker stand |

`ImageLoader` and `ImageData` are translated from SWT, but the PNG, GIF, BMP and JPEG codecs behind them are hand-written (`swt/graphics_imagecodec_manual.go`) over Go's standard `image` packages and `golang.org/x/image/bmp`.

## The generator flow

`make gen` runs `tooling/port.sh`. It builds the translator (`mvn`), then translates the Java sources of the chosen platform. It needs the SWT sources in `SWT_REPO` (default `~/Develop/repos/eclipse.platform.swt`) and, for JFace, `UI_REPO` (default `~/Develop/repos/eclipse.platform.ui`).

- `PLATFORM` is `cocoa`, `win32` or `gtk` (the Makefile defaults to `cocoa`, and to `gtk` on a Linux host). Files translated from a platform's sources get a `_darwin`, `_windows` or `_linux` suffix.
- The cocoa run owns the shared, unsuffixed files. A win32 or gtk run rewrites only its own platform's files and keeps the others.
- Files with the header `Code generated by j2go` are regenerated; do not edit them by hand. Hand-written code lives in `*_manual*.go`.
- For gtk the Java declarations that give the translator its type information come from `internal/gtk` itself (`girgen -jstubs`), not from SWT's gtk sources.
- `make gtk-gen` and `make webkit-gen` regenerate `internal/gtk` and `internal/webkit` from the GIR files inside the Linux stand. The generated function bindings pack into family-named part files (`gen_funcs_<family>.go`) by the shared planner in `tooling/genplan`; small outputs keep one file.

The translator's design and its numbered rounds are in `tooling/j2go/README.md`.

## Build and gates

```sh
make              # check (vet, test, xcheck, examples-check, api-check), then build every cmd/* into bin/
make check        # without the build
make test-swt     # translated SWT tests against tests/expected[_<os>].txt (SWTTEST_FLAGS="-run GC")
make test-jface   # the same for JFace, tests/expected_jface[_<os>].txt
make snap-check   # ControlExample tab snapshots against tests/snapshots[_<os>]
make check-gui    # GOWT_GUI_TEST=1 go test of every package with such tests (opens windows; CI runs it in the Linux stand)
make check-gui-toolbar   # full look and examples/rex GUI packages; repeat with make check-gui-toolbar GUI_COUNT=5
make api-check    # exported API of swt per OS, and the facade against tooling/apidump/facade-api.txt
make xcheck       # platform-neutral packages build for every OS and import no platform package
make examples-check   # go vet of examples/<topic> for darwin, windows and linux
make shot-check   # every windowed example, catalog sample and app has its three docs/img screenshots
make consumer-check   # a module outside the repository builds for the three OSes
make race         # go test -race of every package; needs cgo, which the Makefile otherwise exports as 0
make fuzz         # 20 s each on the qa argument and request decoders (qa/fuzz_test.go)
make vuln         # govulncheck of the module, run at @latest so it stays out of go.mod
make release      # stripped binaries into bin/release/ with a size per binary
make app          # macOS .app bundles of demos, ad-hoc signed
```

A CI run that ends red because a job never got a hosted runner is rerun once by `.github/workflows/rerun.yml`.

A new failing test fails `make test-swt`; the expected file records every non-pass test with a reason (`UNDESCRIBED` until one is written). `make test-swt-update` and `test-jface-update` rewrite it.

## QA driver

A build with `-tags gowtqa` and `GOWT_QA_SOCKET=<path>` makes `gowt.Run` listen on a unix socket (Windows without AF_UNIX: loopback TCP, `<path>.tcp` holds the address and a token). Package `gowt/qa` is the server and `qa.Handle(name, fn)` registers app state handlers; without the tag `Handle` does nothing and the binary has no server (`make qa-check` verifies it). Package `gowt/qa/qatest` drives the app from `go test`; it links no toolkit:

```go
func TestMain(m *testing.M) { qatest.Main(m, "./bin/myapp") }

func TestCount(t *testing.T) {
	app := qatest.App(t) // one app per test package, "reset" handler called first
	app.State("add", "n", 3)
	app.Settle()
}
```

Protocol: one JSON object per line, `{id, cmd, args}` answered by `{id, ok, result, error}`; commands `ping`, `windows`, `dump`, `find`, `act`, `settle`, `jobs`, `shot`, `state`, `quit`, each run on the UI thread with a timeout. `settle` flushes until nothing is pending and two dumps in a row are equal; pending is the rx queue and the layouts, the running `App.Job`s and `App.Track`s that are not `BackgroundJob`, and `After` timers under one second (`App.Pending()` counts the same). Every `act` settles, so a click that starts a job returns when the job and its `Then` callbacks are done. A timeout names what was still pending: `waiting: job "Download report" 4.2s, track "Send message" 1.0s, 1 timer`. `jobs` lists the running jobs including background ones (`qatest`: `app.Jobs()`). In a QA run macOS does not activate the app and windows open without becoming key (Windows: without activation).

## Windows stand

The Windows port is built on a Mac and run under Wine in a CrossOver bottle named `gowt`: `make win-build`, `win-probe`, `win-hello`, `win-swttest`, `win-snap-check`, `win-snap-update`. `win-probe` opens no window. The swttest gate also ran on a real Windows 11 arm64 virtual machine (see [platforms.md](platforms.md)); a `win-probe` run there is not recorded.

## Linux stand

A Docker image (Debian, Go from `go.mod`, GTK 3, WebKitGTK 4.1, GIR files, Xvfb, openbox, x11vnc, noVNC, scrot, weston) lets the GTK port run with no window on the host.

```sh
make linux-image                                      # build the image
make linux-vnc                                        # start the container, prints http://localhost:6080/vnc.html
make linux-run CMD="make test-swt"                    # run a command inside, DISPLAY=:99, repo at /src
make test-webview-linux                               # webview tests (GOWT_GUI_TEST=1) in the stand
make linux-run CMD="make check-gui"                    # GOWT_GUI_TEST=1 tests of every package that has them
make linux-shell
```

The Go caches live in the volumes `gowt-gocache` and `gowt-gomod`. The screen is one shared X screen, there is no GPU, and VNC has no password on localhost:6080. Snapshots taken there are compared with `tests/snapshots_linux`; `meta.txt` records the GTK version, scale and screen size, and a different environment skips the comparison.

License: EPL-2.0, see `LICENSE` and `NOTICE`.
