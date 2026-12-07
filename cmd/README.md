# cmd

`examples/` holds the programs written for a user to read and copy (the documented examples and
the eight apps in [`examples/apps`](../examples/apps), [apps.md](../docs/apps.md)); `cmd/` mixes
the programs this repository shows with the ones it builds, captures and checks itself with, so
the directory alone does not say which is which. `make <name>` builds one into `bin/<name>`,
`make run-<name>` builds and runs it (`Makefile`, targets `$(CMDS)` and `run-%`).

## The three to show

A showcase opens one window that demonstrates a capability end to end, and `README.md` or a
`docs/` page presents it as the demo or the screenshot of that capability, not as a small example:

| Command | Shows | Named in |
|---|---|---|
| `gowtdemo` | the facade widgets in five tabs (Basics, Lists, Containers, Graphics, Dialogs): the one-window overview of `gowt` | [README.md](../README.md) (the facade screenshots are taken from it), [facade.md](../docs/facade.md) |
| `glassdemo` | the macOS 26 look: window backdrop, glass panel and buttons, full-size content, the native toolbar with `GOWT_TOOLBAR=1` | [README.md](../README.md) (the glass screenshot), [theme-look.md](../docs/theme-look.md) |
| `finderdemo` | the macOS 26 Finder and System Settings look: floating glass sidebar, edge-to-edge inspector, toolbar over both | [theme-look.md](../docs/theme-look.md) |

The rest are not showcases. The demos below show one API path or one widget each (or, in `hello`,
`images`, `jfacedemo` and `controlexample`, the translated `swt`/`jface` level rather than the
facade), and the five tools exist for the checks and the captures: `swttest` (`make test-swt`,
`make test-jface`, CI), `snapcheck` (`make snap-check`), `fieldcheck` (one zip from a real
machine), `winprobe` (`make win-probe`, `make win-testkit`) and `themecheck` (the field check's
snapshot of a theme switch). A user who wants to see what gowt looks like should start from
[apps.md](../docs/apps.md), not from here.

## The 22 commands

`cmd/` is grouped by API layer in [internals.md](../docs/internals.md) ("Repository map"); the
column below is the purpose instead.

| Command | What it is | What it shows or is for | Docs |
|---|---|---|---|
| [`backdropdemo`](backdropdemo) | library demo | The window material (none / translucent = Acrylic / glass = Mica) and the rounded corners: Windows 11 22H2+ shows it, elsewhere the calls are no-ops. `GOWT_DARK_CONTENT=1` adds the dark content theme, `GOWT_BACKDROP_SECS=n` exits after n seconds. One of the three `-tags gowtsnap` windows the field check captures. | [theme-look.md](../docs/theme-look.md) |
| [`controlexample`](controlexample) | library demo | SWT's own ControlExample (the widget zoo), translated by j2go, on the tabs ported so far. `-snap <dir>` writes a PNG per tab and is what `make snap-check` reads. | [internals.md](../docs/internals.md) |
| [`fieldcheck`](fieldcheck) | dev tool | Runs the suites (SWT, JFace, GUI, QA, web view, window snapshots) on a real machine and writes one zip with the environment, the verdicts, the logs and the PNGs; `-only env` opens no window. | [field-check.md](../docs/field-check.md) |
| [`finderdemo`](finderdemo) | showcase | The macOS 26 Finder / System Settings look on a facade window; `GOWT_FINDERDEMO_*` start it narrow, with the sidebar or the inspector hidden, or without a sidebar; `GOWT_FINDERDEMO_SECS=n` exits. | [theme-look.md](../docs/theme-look.md) |
| [`form`](form) | library demo | A two-column `Grid` form (Name/Email + OK) with a File > Quit menu bar. | [widgets.md](../docs/widgets.md) |
| [`glassdemo`](glassdemo) | showcase | The macOS 26 look options: window backdrop, `SetGlass` panel and buttons, full-size content, optional native unified toolbar and glass group (`GOWT_TOOLBAR=1`), pre-26 look (`GOWT_CLASSIC=1`). | [theme-look.md](../docs/theme-look.md) |
| [`gowtdemo`](gowtdemo) | showcase | The facade widgets, one tab per widget family, with a menu bar: the widest single window over `gowt`. | [facade.md](../docs/facade.md) |
| [`hello`](hello) | library demo | `Display` + `Shell` + `Button` end to end at the `swt` level: what `gowt.Run` and `app.Window` wrap. | - |
| [`hellogowt`](hellogowt) | library demo | The smallest facade program: a window with a field, a button and a label. | [facade.md](../docs/facade.md) |
| [`icondemo`](icondemo) | library demo | Every named icon as a button, rebuilt when the system theme changes: the OS set (SF Symbols, Segoe Fluent Icons, freedesktop) and the Lucide fallback side by side. | [icons.md](../docs/icons.md) |
| [`images`](images) | library demo | Three ControlExample images loaded through `getResourceAsStream` -> `ImageData(InputStream)` -> `Image(Display, ImageData)` and drawn on a Canvas with `gc.DrawImage`. | - |
| [`jfacedemo`](jfacedemo) | library demo | A whole form from JFace's fluent widget and layout factories only (labels, texts, a group, a Table under `TableColumnLayout`, a row of buttons); a file argument writes a PNG of the window. | [jface.md](../docs/jface.md) |
| [`minibrowser`](minibrowser) | library demo | A tabbed browser: a `SashForm` with the list of open pages on the left and one `WebView` per page, stacked, on the right. | [webview-browser.md](../docs/webview-browser.md) |
| [`paint`](paint) | library demo | A Canvas drawn from its paint callback: the `drawRect:` -> paint event -> GC path. | [graphics.md](../docs/graphics.md) |
| [`snapcheck`](snapcheck) | dev tool | Compares the PNGs of `controlexample -snap` with `tests/snapshots*` (per-pixel threshold plus an allowed fraction of differing pixels); non-GUI; `-update` rewrites the references. | [internals.md](../docs/internals.md) |
| [`stack`](stack) | library demo | A `Split` with buttons on the left and `Pages` of `Group`s on the right; a click switches the visible panel. | - |
| [`swttest`](swttest) | dev tool | Runs the translated SWT JUnit tests on the main thread against an expected file, and with `-tags jface` the JFace ones: `make test-swt`, `make test-jface`, the Linux CI stand and the Windows test kit. | [field-check.md](../docs/field-check.md) |
| [`themecheck`](themecheck) | dev tool | A window that logs the system theme and every change: switch light/dark while it runs and the label and stdout must follow. The field check captures it as a PNG. | [field-check.md](../docs/field-check.md) |
| [`tree`](tree) | library demo | A `Tree` (NSOutlineView) with three root items and their children. | [widgets.md](../docs/widgets.md) |
| [`webviewdemo`](webviewdemo) | library demo | A Tree beside a system web view: the pages come from an `embed.FS` over the `app://` scheme, a button evaluates JS in the page, page messages land in a Label. | [webview-browser.md](../docs/webview-browser.md) |
| [`widgets2`](widgets2) | library demo | A `Tabs` holding a Combo pair, a Table and a Scroll. | - |
| [`winprobe`](winprobe) | dev tool | A Windows console check with no window: every DLL function the Win32 bindings call must resolve, on the real system or under Wine (`make win-probe`); other systems print how to build it. | [internals.md](../docs/internals.md) |
