# Testing an app with the QA driver

<img src="img/art/qa.png" alt="Gopher detective with a magnifying glass and a robot helper" width="220" align="right">

The QA driver lets a `go test` process use your app like a user: type into fields, press buttons, select rows, wait until the app is quiet, read what is on screen. The checks are ordinary Go tests.

<br clear="right">

## How it works

- You build the app a second time with `-tags gowtqa`. That build contains a small server. `gowt.Run` starts it when the environment variable `GOWT_QA_SOCKET` is set.
- The test process (package `qa/qatest`) starts the QA build, connects to its socket and sends JSON commands: dump, find, act, settle, shot, profile, memory, state, jobs. On Windows, where a unix socket may not be available, the app listens on `127.0.0.1` with a random token and writes the address next to the socket path.
- The protocol itself is spoken by package [`qa/client`](../qa/client): it dials the socket, sends one command and returns its raw answer, with no `testing` and no toolkit. `qatest` is the testing layer on top of it - assertions, artifacts and the app process - so a program that is not a test, an MCP bridge for the app for example, drives the same app with `qa/client`.
- Input is semantic, not synthetic. `Click` runs the control's own selection event, `Type` sends key events and sets the text one character at a time. No mouse or keyboard event goes through the operating system, so the test does not move your cursor and does not need the app to have the focus.
- On macOS and Windows the QA build opens windows without activating them, so a test run does not steal the focus from what you are doing. On Linux windows open normally.
- The build without the tag has no server and no network code. `qa.Handle` is an empty function there. `make qa-check` ([tooling/qa-check.sh](../tooling/qa-check.sh)) builds a fixture both ways and fails if the server's symbols appear in the plain build, or if `qa/qatest` links a toolkit package.
- `qatest` imports no toolkit, so the test binary does not link AppKit, Win32 or GTK. The app process opens the windows.

## Quick start

The program is [`examples/qa`](../examples/qa).

**1. Name the controls** the test needs with `gowt.ID`. It has no effect on the control and is the same in every build.

```go
gowt.Text(gowt.ID("name"), gowt.OnChange(func(s string) { name.Set(s) })),
gowt.Button("Greet", gowt.ID("greet"), gowt.OnClick(func() { greeting.Set("Hello, " + name.Get()) })),
gowt.Label("", gowt.ID("greeting"), gowt.BindText(greeting)),
```

**2. Register state handlers** with package `qa`. A handler runs on the UI thread. The handler named `"reset"` is called before every test; make it return the app to its start state.

```go
qa.Handle("reset", func(qa.Args) error { greeting.Set(""); return nil })
qa.HandleValue("greeting", func(qa.Args) (any, error) { return greeting.Get(), nil })
```

Handlers read their arguments from `qa.Args`: `Has`, `String`, `Int`, `Bool` (zero value when the key is absent or of another type) and `Decode(key, &v)`.

**3. Write `TestMain` and a test.** `qatest.Main` starts the app on first use and stops it after the last test.

```go
func TestMain(m *testing.M) {
	// build the app with -tags gowtqa into bin, see examples/qa/qa_test.go
	qatest.Main(m, bin)
}

func TestGreet(t *testing.T) {
	app := qatest.App(t) // runs the "reset" handler first

	app.Find(qa.ID("name")).Type("Ada")
	app.Find(qa.ID("greet")).Click() // actions settle before they return

	if got := app.Find(qa.ID("greeting")).Node().Text; got != "Hello, Ada" {
		t.Fatalf("greeting is %q", got)
	}
}
```

Every `qatest` method fails the test with `t.Fatalf`; none returns an error. `Main` takes the binary path and extra arguments for the app.

**4. Build and run.** The example builds the app in `TestMain` with `go build -tags gowtqa`, and opens windows only when `GOWT_GUI_TEST` is set; its tests skip otherwise.

```sh
GOWT_GUI_TEST=1 go test ./examples/qa
```

`GOWT_GUI_TEST` is a convention of the example and of gowt's own tests, not something `qatest` reads. If your `TestMain` builds nothing and the binary comes from elsewhere, pass its path to `qatest.Main` as is.

### Environment

| Variable | Set by | Meaning |
|---|---|---|
| `GOWT_QA_SOCKET` | `qatest` | Socket path. The QA build listens only when it is set; without it the build behaves like a normal one. |
| `GOWT_QA_DATA` | `qatest` | A private empty directory for the app's files. The toolkit does not read it; your app must, via `os.Getenv(qa.EnvData)`, to keep tests away from the user's data. |
| `GOWT_QA_SNAPSHOT` | `qatest` | File the app restores once at startup, after building the interface; see [Snapshot and restore](#snapshot-and-restore). A missing or broken file is a warning in `app.log`, not a failure. |
| `GOWT_QA_ARTIFACTS` | you | Directory for screenshots and failure files. Without it a temp directory is made per call. |
| `GOWT_QA_KEEP` | you | Any value keeps the temp directory of the run (socket, data, `app.log`) after the app stops. |
| `GOWT_QA_APP` | you | Not read by `qatest`. [qa/qatest/e2e_gui_test.go](../qa/qatest/e2e_gui_test.go) uses it to take a prebuilt binary instead of building one; do the same in your `TestMain` if you need it. |

## Selectors

A `qa.Selector` says which control. An empty field matches anything; all given fields must match.

| Constructor | Matches |
|---|---|
| `qa.ID("send")` | the control created with `gowt.ID("send")` |
| `qa.Class("Button")` | the swt class name from the dump: `Button`, `Text`, `Table`, `TableItem`, ... |
| `qa.Text("Save")` | text equal to the node's `Text` or `Value` |
| `qa.Text("~Sav")` | a text that starts with `~` matches a part of `Text` or `Value`. A literal text cannot start with `~`. |
| `sel.In(parent)` | narrows `sel` to the descendants of the one control `parent` picks |

```go
qa.Class("TableItem").In(qa.ID("contacts"))        // rows of one table
qa.Text("~Ada").In(qa.ID("contacts"))              // the row with "Ada" in its first cell or in the other cells
qa.ID("ok").In(qa.ID("settings"))                  // a control inside the one named "settings"
```

Matching is strict:

- An action needs exactly one match. Zero or several fail with the count and the path, class and text of each match: `qatree: click on {class=Button}: 2 controls match: 0/Composite.0/Button.0 (Button "Save"), ...`.
- `In` needs its parent to match exactly one control, otherwise the error says `within ... matches N controls`. The parent itself is not a candidate.
- `Element.Nodes()` returns an empty list for no match, `Exists()` reports it, and `Node()` fails unless there is exactly one.
- A selector is looked up again on every call, so an `Element` kept in a variable never goes stale.

### Reading the dump

`app.Dump()` returns one tree per open window; windows that are hidden or closed are not in it. When a selector does not match, print the dump (a failed test saves it as `dump.json`) and copy what you see.

| Field | Meaning |
|---|---|
| `ID` | the `gowt.ID`, also set on items that are widgets: table, tree and tab items, tool items, menu items |
| `Class` | swt class: `Shell`, `Button`, `Label`, `Text`, `Table`, `Tree`, ... |
| `Text` | the label or title; for a `Text` field its hint (the message), not its content |
| `Value` | the content of `Text`, `StyledText` and `Combo`; the number of `Scale`, `Slider`, `Spinner`, `ProgressBar`; the selected item of a `List`; the other cells of a table row, tab separated |
| `Enabled`, `Visible` | already combined with the parents, so false means the user cannot reach it. Controls on a TabFolder page that is not selected, and children of a collapsed tree item, are not visible. |
| `Focused` | this control has the focus |
| `Bounds` | `[x y w h]` in the coordinates of its window |
| `Checked` | set for check, radio and toggle buttons, check items of a table, tree, tool bar and menu |
| `Selected` | selected indices in a `List`, `Combo`, `Table`, `Tree` (position among all items in pre-order, collapsed ones too), `TabFolder` |
| `Path` | position in the tree such as `0/Composite.1/Button.0`; stable within one dump |

Items have their own classes:

| Class | Where | `Text` |
|---|---|---|
| `TableItem` | `Table` | first cell; the rest are in `Value` |
| `TreeItem` | `Tree`, nested | first cell |
| `ListItem`, `ComboItem` | `List`, `Combo`; swt has no item objects, so these have no `ID` | the entry |
| `TabItem`, `CTabItem` | `TabFolder`, `CTabFolder` | tab title |
| `ToolItem` | `ToolBar` | item text |
| `MenuItem` | the window's menu bar, nested for submenus | the title without the mnemonic `&`; an accelerator that swt keeps in the text after a tab (`Run\tCtrl+R`) is in `Value` |

## Actions

```go
app.Find(qa.ID("composer")).Type("hi")   // replaces the text of a Text, StyledText or editable Combo; sets the number of a Spinner
app.Find(qa.ID("send")).Click()          // button, check, radio, link, tool item, menu item, row, tab
app.Find(qa.ID("remember")).Check(true)  // check box, radio, toggle, check item of a table or tree row
app.Find(qa.ID("rooms")).Select(2)       // item by index in a list, combo, table, tree or tab folder
```

| Action | Notes |
|---|---|
| `Click` | A button gets its selection event. Check and radio buttons toggle (a radio button is selected). A link reports its `href`. A `TableItem`, `TreeItem`, `TabItem`, `CTabItem`, `ListItem` or `ComboItem` is selected. Click on a menu item that opens a submenu fails. |
| `Type(text)` | Gives the field the focus unless it has it already, clears the field, then for each character sends `KeyDown` (a listener may veto it), sets the text with the character added, sends `KeyUp`. So `OnChange` runs once per character. A read-only field fails. In a Spinner the text is a number (`"42"`, `"1.5"` for a spinner with one digit, `"-3"` when the minimum is below 0); the value follows each character, is clamped to the range, and any other text fails. |
| `Check(on)` | Does nothing when the state already is `on`. A radio button cannot be cleared; select another one. A control without a checked state fails. |
| `Select(index)` | The index counts the items in the dump's order; for a tree, in pre-order. |

The `act` command also accepts per-call `settle` and `timeout_ms`; `qatest` has no method for them, use `app.Call("act", ...)`.

Before an action runs the driver checks that the user could do it. It refuses, with the reason in the error, when the control or an ancestor is not visible or is disabled, when its window is closed, or when an application-modal or system-modal window is open above it.

Every action settles before it returns (see Waiting), so the next line of the test sees the result.

More actions:

| Call | Does |
|---|---|
| `SelectText("b")` | Selects the item with this text in a list, combo, table, tree or tab folder. |
| `Activate()` | Double click or Enter: a List, Table or Tree row (selected first), the selected row of the control, a single-line Text, a push Button, a window (its default button). `OnActivate` runs once. |
| `Expand()`, `Collapse()` | A Tree row. The Expand event runs first, so a lazy tree builds its children; a lazy node needs a placeholder child. |
| `Focus()` | Gives the control focus (`OnFocus`); nothing happens when it has it. On macOS the app stays inactive and no window is brought to the front. |
| `Close()` | Closes a window like its close button; `OnClose` may veto. |
| `Key("Mod+K")`, `app.Key(...)` | A key or combo: `Enter`, `Esc`, `Shift+Tab`, `F5`, `Mod+K`. `Mod` is Cmd on macOS, Ctrl elsewhere. `app.Key` goes to the focus control. |
| `ScrollTo(sel)`, `ScrollBy(dx, dy)`, `ScrollIntoView()` | Scroll a ScrollView to a control, by pixels, or the ScrollView holding this control. `OnScroll` runs. |
| `ScrollEvent(qa.ScrollEvent{...})`, `Pinch(qa.PinchEvent{...})` | Scroll and pinch events for a gfx view (`gfx/view`), see Scroll and pinch. |
| `ClickAt(x, y)`, `DoubleClickAt(x, y)`, `RightClickAt(x, y)`, `DragTo(x, y, toX, toY)`, `Pointer(qa.PointerEvent{...})` | Mouse events at a point of a gfx view or of any control, see Mouse. |

| `DragDropTo(target)`, `DragDropToAt(target, x, y)` | A drag and drop to a control or row, see Drag and drop. |

`Key("Tab")` and `Key("Shift+Tab")` send the `Traverse` event (`TRAVERSE_TAB_NEXT`, `TRAVERSE_TAB_PREVIOUS`) to the control first, and do the default traversal unless a listener clears `Doit`; then the key is used up. A tree that takes Tab itself sees the event and keeps the focus. `Esc` and `Enter` send `Traverse` (`TRAVERSE_ESCAPE`, `TRAVERSE_RETURN`) to the listeners, then go on as before.

`Key`: a menu item with that accelerator runs and the control sees nothing, as with macOS key equivalents. Otherwise `Window.OnKey` filters and the control's key listeners get KeyDown, then KeyUp; Enter that was not vetoed also activates. A key does not type text; use `Type`. `Type` and `Key` on a control that already has the focus do not ask for it again, so an inline editor (`view.Edit`), which commits when its field loses the focus, stays open; to a control that has not the focus, they move it first, as a click would. In a Spinner, Up and Down step by the increment, PageUp and PageDown by the page increment (clamped, or wrapped with `WRAP`), and Modify and Selection run.

`app.Eventually(timeout, func() (observed any, ok bool))` polls for what settle cannot see (a server push, a file); the error shows the last observed value.

## Scroll and pinch

`Element.ScrollEvent` and `Element.Pinch` hand one scroll or pinch step to a `gfx/view` view, through the router its native events use, so `View.OnScroll` and `View.OnMagnify` run and, when they do not take the event, the camera pans or zooms. No OS event is sent, the window needs no focus, and the camera has moved when the call returns (the scroll smoothing is skipped: the whole delta is applied at once). Any other control fails with `takes no scroll or pinch events`.

```go
v := app.Find(qa.ID("canvas"))
v.ScrollEvent(qa.ScrollEvent{DX: -30, DY: 20, Precise: true, Phase: "changed"}) // trackpad: points
v.ScrollEvent(qa.ScrollEvent{DY: 1})                                          // wheel: one line
v.ScrollEvent(qa.ScrollEvent{DY: 40, Precise: true, Mods: "Mod"})             // Cmd or Ctrl and scroll zooms
v.Pinch(qa.PinchEvent{X: 100, Y: 100, Magnification: 0.5, Phase: "changed"})  // 50 percent more, about (100, 100)
```

`X`, `Y` are in the control's coordinates (the default 0, 0 is its top left corner). `Phase` and `Momentum` are `""` (a wheel), `"mayBegin"`, `"began"`, `"changed"`, `"ended"` or `"cancelled"`. `Mods` is `Shift`, `Alt`, `Ctrl`, `Cmd` (macOS) or `Mod`, joined by `+`. Without `Precise` the deltas are wheel lines (16 points each), with it points. Read the result from the camera, for example through a `qa.HandleValue` that returns `v.Compositor().Camera()`.

## Mouse

`Element.ClickAt`, `DoubleClickAt`, `RightClickAt` and `DragTo` send a press, moves and a release at a point, `Pointer` one `qa.PointerEvent` (`Kind` `"down"`, `"move"`, `"up"`, `"click"`, `"doubleclick"` or `"drag"`; `Button` 1 left, 2 middle, 3 right; `Count`; `Mods`). The point is in the control's coordinates.

- A `gfx/view` view gets them through its router, as native events arrive: `OnPointer` sees `Pointer` with the node under the point, `View.Drag` and an inline editor behave as with the mouse. A press over a control placed on the view (`View.Overlay`, `View.Edit`) fails, since that control would take it.
- Any other control gets the listener events `MouseDown`, `MouseMove`, `MouseUp` (and `MouseDoubleClick` for the second press), so `CanvasView.OnMouseDown` and the like run. Controls that react to a click by themselves (a button) do not: use `Click` for them.
- A press focuses the control without activating the window. The view's own focus on press (`SetFocus`) needs an active window, which a QA run does not have, so the driver gives the focus the way `Focus` does. To send keys to a view, press it first, then `app.Key`; or call `Focus()`.

```go
v := app.Find(qa.ID("canvas"))
v.DoubleClickAt(150, 150)                      // opens the inline editor of the node there
app.Find(qa.ID("title-edit")).Type("Renamed")  // keeps the focus, so the edit is not committed
app.Key("Enter")                               // commits
v.DragTo(10, 10, 90, 50)
```

## Context menus and popovers

- A control with a context menu (`gowt.PopupMenu`) has a `Menu` node in the dump, with `MenuItem` nodes below it (submenus nested). Find an item through its control: `qa.Text("Rename").In(qa.ID("canvas"))`. `Click` runs it as a right click and a choice would: the menu's `OnShow` runs first, so the app refreshes the items, then the item's own selection event. A disabled item is refused after `OnShow`. A menu with no items is shown to the app first (its `OnShow` runs, once per action), so items added there are in the dump and `Find` sees them; `RightClickAt` on a control with a context menu does the same for that menu, with no native menu and no tracking loop. The menu is always listed, as if open; a menu that is not open has no position, so its nodes have no `Bounds`.
- An open popover (`Window.Popover`) is a root of the dump with class `Popover`, next to the window's own tree, with the popover's widgets below it. Its `Bounds` are in the popover's own coordinates. Give the popover `gowt.ID` to find it by name. `Close()` on the root closes it as a click outside does; its `OnClose` runs. `Esc` (`app.Key("Esc")` or `Key("Esc")` on a control of the popover) goes to the popover that is open: its `OnEscape` handler runs, and unless that returns true the popover closes. On macOS the popover is an `NSPopover` and its window is not a normal one; the dump still lists it.
- `app.Shot` includes the open popovers of the window: each is captured on its own and drawn into the window's image at its place; the image grows when a popover reaches past the window. On Windows the shot then does not bring the window to the front, which would close the popover. Which window a shot takes: `app.Shot` the first one; `app.ShotOf(name, sel)` the window that holds the control `sel` picks (for a control in a popover, the window it belongs to), the way to shoot a Preferences or a second document window; `app.ShotTitle(name, title)` the first window with that title; `app.ShotWindow(name, index)` the window at that position of the dump, popovers not counted. The order of the windows is the toolkit's and on Windows it is the stacking order, which a capture changes: use `ShotOf` or `ShotTitle` there.

## Drag and drop

`Element.DragDropTo(target)` drags this control or row onto `target` (a control or a row) when both have a `gowt.DragFrom` and a `gowt.DropOn`. The source row is selected first, as the mouse press before a drag selects it; on a Tree or Table without a row in the selector, the selected row is dragged. The point is the middle of the row or control; `DragDropToAt(target, x, y)` takes the drop point in the target control's coordinates, for a canvas.

```go
app.Find(qa.Text("apple").In(qa.ID("src"))).DragDropTo(app.Find(qa.Text("crate").In(qa.ID("dst"))))
app.Find(qa.Text("pear").In(qa.ID("src"))).DragDropToAt(app.Find(qa.ID("canvas")), 100, 60)
```

What runs is SWT's own drag logic, without an OS drag session: the `DragDetect` event on the source control (its other listeners see it), `DragStart` (`Drag.OnStart` may cancel), `DragEnter`, `DragOver` (`Drop.Over`), `DragLeave`, `DropAccept`, `DragSetData`, `Drop` and `DragEnd` (`Drag.OnDone`). The types are those the source's `Transfer`s offer and the target's accept; the operation is chosen by the rules of the platform's `DropTarget` for a plain drag with no key held; the data goes through `javaToNative` of the source and `nativeToJava` of the target. The call returns when the drop is done. Nothing depends on the window being active or on the pointer.

Differences from a real drag, the same on all three OSes: `DragOver` runs once, not for each mouse move; there is no drag image, cursor feedback or auto-scroll; on macOS a Tree and a Table take the generic path, not the `NSOutlineView` data source calls; a Windows `DragEnter` gets the data types from the source's `Transfer`s, not from `IDataObject.EnumFormatEtc`. The refusal cases are errors: no `DragFrom` on the source, no `DropOn` on the target, a point outside the control. A drag nobody accepts (`Over` returns false, `OnStart` returns false) is not an error; read it from the app's own state (`OnDone` gets `OpNone`).

Real pointer drags are checked by `TestDndRealMouse` in the repository root (`xdotool` on Linux, `SendInput` on Windows, `CGEventPost` on macOS, which needs the Accessibility permission and skips without it).

## Clipboard

A QA app never touches the system clipboard. Its `gowt.Clipboard` and every `swt.Clipboard` read and write the file `clipboard.json` in `GOWT_QA_DATA`, which holds text, RTF, HTML, a URL, an image (PNG), file paths and custom types (bytes, by the type name of the `Transfer`). `App(t)` empties it. The test reads and sets it directly:

```go
app.SetClipboard(qa.Clipboard{Text: "t", HTML: "<i>h</i>", Files: []string{"/a"}, Image: pngBytes})
app.Find(qa.ID("paste")).Click()      // the app pastes from its Clipboard
c := app.Clipboard()                  // what the app copied: c.Text, c.HTML, c.Files, c.Image, c.Custom
```

As on a system clipboard, one `SetContents` replaces all formats. The X11 selection is not kept. The native copy and paste of a text control (`Text.Copy`, the field's own menu) still use the system clipboard: a test goes through `Clipboard`, or through `Key`, which sends no OS event.

## Dialogs

In a QA build `MessageBox`, `Confirm`, `Prompt`, `FileDialog`, `DirDialog`, `ColorDialog`, `FontDialog` and `PrintDialog` are not shown. Queue the answer before the action:

```go
app.Answer(qa.Dialog{Kind: "confirm", Reply: true})
app.Find(qa.ID("delete")).Click()
d := app.Dialogs()[0] // Kind, Title, Message, Buttons, Dir, Filters, Initial, Password, Multiline ...
```

| Kind | Reply |
|---|---|
| `message` | button name: `"OK"`, `"Cancel"`, `"Yes"`, `"No"`, `"Retry"`, `"Abort"`, `"Ignore"` |
| `confirm` | `true` or `false` |
| `prompt` | the text of the field, as the app gets it; `Cancel: true` stands for Cancel, Esc or the window button |
| `file` | a path, or a list of paths for a `Multi` open dialog |
| `dir` | a path |
| `color` | `"#rrggbb"` |
| `font` | `gowt.Font` fields, e.g. `map[string]any{"Name": "Menlo", "Size": 12}` |
| `print` | the path of a PDF file: `PrintDialog` returns a job that writes it, as `PrintToPDF` does |

`Cancel: true` answers as a dismissed dialog. Answers are used in order per kind. A dialog with no answer gets Cancel and fails the action that opened it, so a test never hangs on a native dialog. `App(t)` clears answers and the record.

A prompt is scripted before its shell exists, so the driver sees it in `Dialogs()` and never in the dump: `Kind` is `"prompt"`, `Message` is the `PromptData.Label` above the field, and `Initial`, `Password` and `Multiline` say how the field is set up. `Reply` holds the text the app got.

## Waiting

An action returns after `settle`; call `app.Settle()` yourself after something the test did not start, for example a timer. Settle loops until all of these hold:

- the UI queue is empty: pending `app.Async` and `rx` effects, and window relayouts;
- no `app.Job` or `app.Track` is running, and its `Then` callbacks have run;
- no `app.After` timer shorter than one second is waiting;
- two dumps taken in a row are equal.

It does not wait for jobs started with `gowt.BackgroundJob()`, for `app.After` of one second or more, or for `app.Every`.

Settle gives up after 5 seconds. The error says what it was still waiting for:

```
settle: not quiet after 5s: waiting: job "Download report" 4.2s, track "Send message" 1.0s, 1 timer
settle: not quiet after 5s: waiting: nothing queued; the dump kept changing
```

The second form means the UI never stopped changing, for example a clock label. Stop such updates in the QA build or in `reset`.

`act` and `settle` answer with `{"settle_ms": 412}`: the milliseconds the wait itself took, apart from the action. `commands.log` repeats it as a `<cmd> took 412ms to settle` line under the command, so a report tells a slow action from a slow settle.

Tests should not sleep. `app.Eventually` (see Actions) is for the rare condition outside the app; for the app's own work, make the app tell the driver about it:

| Work | Wrap it in | Waited for |
|---|---|---|
| Your goroutine: a request, a file scan | `app.Job(name, fn)`; update the UI in `.Then(...)` | yes |
| Work gowt does not start: a library callback, your own HTTP client | `done := app.Track(name)`; call `done()` inside `app.Async` after the result is shown | yes |
| A poll or sync loop that never ends | `app.Job(name, fn, gowt.BackgroundJob())` | no, but listed |

```go
app.Job("Load greeting", func(ctx context.Context, p *gowt.JobProgress) error {
	time.Sleep(time.Second) // a slow request
	return nil
}).Then(func(error) { greeting.Set("Loaded") })
```

The click that starts this job returns after the job and its `Then` have finished, so the test reads the result at once. A bare `go func()` that calls `app.Async` is invisible to settle: wrap it. Details of `Job`, `Track` and `Jobs` are in [events.md](events.md#background-work-job-track-jobs).

`app.Jobs()` returns the running jobs and tracks, background ones included, as `[]qa.Job` (`Name`, `Background`, `Track`, `ElapsedMS`, `Done`, `Total`, `Text`).

## State and isolation

- The socket is in a private directory under `$XDG_RUNTIME_DIR`, `/tmp` or `TMPDIR`, whichever has a path short enough for a unix socket (under 100 bytes), so a long `TMPDIR` does not give `bind: invalid argument`; the data directory and the log stay in `TMPDIR`. If none fits, `App(t)` fails and names the limit. An app started by hand with a `GOWT_QA_SOCKET` of 104 bytes or more fails the same way. On Windows the app falls back to a loopback port when the unix socket does not bind, so the length does not matter there.
- One app process serves a whole test package. The process starts at the first `qatest.App(t)` and stops after the last test. Tests of one package must not run in parallel.
- `qatest.App(t)` calls the `"reset"` handler before each test. Without one the state carries over from the previous test, and a suite whose tests open documents leaves one more window on screen with every test: close the extra windows in `reset` too, not only the fields. A QA build with no `reset` handler says so in its log once; qatest ignores the refusal, so this line is the only sign.
- `qatest.RestartPerTest = true`, set in `TestMain` before `Main`, starts a fresh process for every `App(t)` instead. It is slow and gives a clean slate, including the data directory.
- The data directory is `GOWT_QA_DATA`, a new empty temp directory per process, removed when the app stops unless `GOWT_QA_KEEP` is set. An app that stores files in the user's directory will leave test data there; read `qa.EnvData` and use it when set.
- If a command times out or the connection breaks, the session is marked broken, the test fails, and the next `App(t)` starts a new process.
- `app.State(name, key, value, ...)` calls a handler from the test and returns its JSON result: `app.State("greeting")`, `app.State("chat", "room", "general")`. Handlers run on the UI thread; use them to read or set model state that has no control on screen, or to seed data.

## Snapshot and restore

A snapshot is one JSON document of the app's stores and of the windows, tabs, trees and scroll views declared with `gowt.Remember` (see [store.md](store.md)). Two protocol commands carry it:

- `snapshot` answers with the document as the result; `app.Snapshot()` returns it as bytes. A value that does not encode is left out and named in `app.log`, so one bad key does not refuse the document.
- `restore` takes the document as the whole `args` and applies it: `app.Call("restore", json.RawMessage(snap))`. A key the app cannot apply comes back in the error and the rest is applied; keys the document does not name keep their state.
- `GOWT_QA_SNAPSHOT` names a file with a document the app restores once, after building the interface and before the socket serves. A missing or broken file is a warning in the log; the app starts as usual.

`qatest.StartFrom` starts every app process from a snapshot instead of the `"reset"` handler, so a test begins in the saved state; `RestartPerTest` applies it again for every test:

```go
app := qatest.App(t)
app.State("add", "n", 3)
qatest.StartFrom = app.Snapshot() // the state every later App(t) starts from
app = qatest.App(t)               // a new process, already holding 3
```

## Describing handlers

A handler can say what it sets and which arguments it reads. `qatest` does not use the text; a tool that drives the app does: a bridge over `qa/client` lists the handlers and offers each as a tool, so an agent knows what `app.State(...)` changes and what to pass. `qa.Doc` describes the handler, `qa.Param` one argument; `Type` and `Example` are optional hints. The test still calls `app.State` as before.

```go
qa.Handle("reset", func(a qa.Args) error { greeting.Set(a.String("greeting")); return nil },
	qa.Doc("Return the window to its start state; tests call it before each test."),
	qa.Param{Name: "greeting", Doc: "the greeting to start with, empty by default", Type: "string"})
```

The `handlers` command of the server answers `[{"name": "reset", "doc": "...", "params": [{"name": "greeting", "doc": "...", "type": "string"}]}]`, sorted by name, with the empty fields left out; a handler registered without options is just its name. [`examples/qa`](../examples/qa) is the sample.

## Screenshots and artifacts

- `app.Shot("name")` saves `name.png` of the first window, open popovers included, and returns the path. For another window call `app.Call("shot", map[string]any{"window": 1})`. Before the capture the shot asks every `gfx/view` view in that window for a frame and waits, for at most 3 s, until one came and no tile is queued or being drawn, so a camera change made just before shows. A view that animates all the time is captured as it is after 3 s. On macOS the view capture leaves out CALayer content, so the shot draws the view's tile layers over it from the compositor's own images (no window server, no screen recording permission).
- A failed test saves the following into `$GOWT_QA_ARTIFACTS/<test name>` (a new temp directory when the variable is unset; the path is logged):

| File | Content |
|---|---|
| `failure.png` | screenshot of the first window |
| `dump.json` | the full control tree |
| `commands.log` | every command sent, with arguments, result or error, and time taken; a command that waited for the app also has a `<cmd> took <ms>ms to settle` line |
| `app.log` | the app's stdout and stderr, whole: a crash prints its cause before the goroutines |
| `<name>.pprof` | a CPU profile the test recorded with `StartProfile`, see below |
| `<name>.heap.pprof` | a heap profile the test recorded with `HeapProfile`, see below |

If the connection to the app is already lost, the screenshot and the dump are skipped and the log files are still written.

### CPU profile

`app.StartProfile("send")` starts a CPU profile of the app and returns the function that stops it and returns its path:

```go
stop := app.StartProfile("send") // <artifact dir>/send.pprof
app.Find(qa.ID("send")).Click()  // the click and the settle after it
path := stop()                   // go tool pprof -top path, or -http=:0 for the browser view
```

The profile runs on the app's own process from the start command to the stop, so it covers the action and the quiet that follows it: a slow layout, a timer, a job that settles late. The file goes to the test's artifact directory, and a profile the test forgot to stop is stopped when the test ends, so a failed test has it too. Over the protocol the command is `profile`: `{"path": "/abs/send.pprof"}` starts it, `{"stop": true}` ends it and answers `{"path": "...", "ms": 1400}`. The app never picks the file: a relative path is refused, since the app does not run in the test's directory. Both calls run on the UI thread, so the profile starts at the point the test chose and two starts cannot overlap.

### Memory

`app.Memory()` reads the memory of the app: `Alloc`, `HeapAlloc`, `HeapInuse`, `Sys`, `NumGC` and the goroutines, and where the platform reports them, `phys_footprint` (macOS, the figure Activity Monitor shows) and the number of open native handles (macOS `proc_pidinfo`, Linux `/proc/self/fd`, Windows `GetProcessHandleCount`). The macOS footprint comes from `task_info` with `TASK_VM_INFO` in libSystem, because `mach_task_basic_info` carries `resident_size` but no footprint. A figure the platform does not report is absent from the answer, not zero. Every figure is read on the UI thread, like the profile.

Over the protocol the command is `memory`: `{"gc": true}` collects before it reads, and `{"heap": "/abs/ui.heap.pprof"}` writes a heap profile of the app, which collects on its own, and answers the figures it took on the way. A relative path is refused, since the app does not run in the test's directory. `app.HeapProfile("ui")` writes `<artifact dir>/ui.heap.pprof` and returns its path: `go tool pprof -sample_index=inuse_space path` shows what the heap holds, `alloc_space` what the test allocated in all.

`app.CheckGrowth("send", 20, qatest.MemLimit{Alloc: 4 << 20, Goroutines: 2}, scenario)` reads the memory, runs the scenario 20 times, reads it again and fails the test with the numbers when the app grew past a field the limit names; the `Growth` it returns is available either way. A zero field is not checked, and the limits are the test's own: a scenario that opens a window grows by more than one that types into a field.

## Driving the app from an MCP client

`tooling/gowtmcp` is a bridge for an agent: it serves the app as MCP tools over stdin and stdout, so a model can read the window, act on it and take a screenshot. It is a module of its own (`tooling/gowtmcp/go.mod`), so the MCP SDK never enters the dependencies of the library or of an app.

```sh
cd tooling/gowtmcp && go build -o ../../bin/gowt-mcp .   # or: go run . --attach ...
go build -tags gowtqa -o bin/qaapp ./examples/qa
bin/gowt-mcp --app bin/qaapp        # start the QA build, stop it when the client goes
bin/gowt-mcp --attach /tmp/q123/s   # or drive a QA build that already runs
```

Exactly one of the two flags is required. `--app` builds nothing: it starts the binary it is given with `GOWT_QA_SOCKET` and `GOWT_QA_DATA` in a fresh temporary directory (the socket under `/tmp` or `$XDG_RUNTIME_DIR`, where a unix path fits), waits up to 30 s for `ping`, and when the MCP client disconnects sends `quit`, kills the process after 5 s if it is still there, and removes the directory. With `--attach` the app is left running; only the connection is closed.

| Tool | Arguments | Answer |
|---|---|---|
| `snapshot` | `max_nodes` (200) | the tree as text, one node per line |
| `act` | `selector`, `action`, `args`, `settle` (true), `timeout_ms` | the snapshot after the action |
| `settle` | `timeout_ms` | the snapshot after the app went quiet |
| `dialogs` | `clear`, `answer{kind, reply, cancel}` | the dialogs asked, then the snapshot |
| `jobs` | - | one line per job: name, progress, time, text |
| `screenshot` | `window` (0), `title`, `selector` | a PNG of one window |
| `state` | `name`, `args` | the value of the `qa.Handle` handler, then the snapshot |
| `expect_text` | `selector`, `text` | the control and the text it shows, or an error |
| `expect_visible` | `selector`, `visible` (true) | the control and its visible flag, or an error |
| `expect_checked` | `selector`, `checked` (true) | the control and its checked flag, or an error |
| `test_source` | `clear` (false) | the recorded scenario as a `qatest` test file |

Selectors and actions are the ones of the protocol: `selector` has `id`, `class`, `text` (a leading `~` matches a part) and `within`; `action` is one of `click`, `type`, `check`, `select`, `activate`, `expand`, `collapse`, `focus`, `close`, `scroll`, `scrollevent`, `pinch`, `pointer`, `drag`, `key`; `args` holds what the action reads, such as `{"text": "Ada"}` for `type`, `{"on": true}` for `check`, `{"keys": "Enter"}` for `key`. The `handlers` command of the server lists the app's handlers for a client that wants to describe `state` calls.

A snapshot is the dump in compact text: `Class#id "text" value="..." [flags]`, two spaces per level, the flags `disabled`, `hidden`, `focused`, `checked`/`unchecked` and `selected=0,2`. Long values are clipped, and past `max_nodes` the last line says what was left out:

```
Shell#main "QA sample"
  Composite
    Text#name "Your name" value="Ada" [focused]
    Button#greet "Greet"
  Table#rows [selected=0]
    TableItem "Ada"
… 12 more nodes not shown (raise max_nodes, 200 of 212 shown)
```

A session, as the client sees it:

```
→ snapshot
← Shell#main "QA sample" ...
→ act {"selector": {"id": "name"}, "action": "type", "args": {"text": "Ada"}}
← Text#name "Your name" value="Ada" [focused] ...
→ act {"selector": {"id": "greet"}, "action": "click"}
← Label#greeting "Hello, Ada" ...
→ dialogs {"answer": {"kind": "confirm", "reply": true}}
← confirm "Replace?" reply=true ...
→ screenshot {}
← image/png
```

The bridge takes no part in the UI: `cd tooling/gowtmcp && go test ./...` runs every tool against a fake QA server on a unix socket, with no display and no app process.

### Recording a scenario as a test

Every `act`, `settle` and `state` call and every passed `expect_*` check stays in memory as the scenario of the session; `test_source` prints it as a `qatest` test file, ready to drop into a `_test.go`. A control the dump shows with an `#id` is picked by `qa.ID`; a control without one is picked by its class and text under the nearest ancestor ID, and the test carries a `// TODO: gowt.ID("...") on this control in <class>` line: add the ID in the app and replace the selector. The three `expect_*` tools compose the check from the `snapshot` dump on the bridge side, since the protocol has no expect command, and fail the call when the app disagrees. `test_source {"clear": true}` prints the file and starts a new scenario; the header names the app and the steps it recorded.

```
→ act {"selector": {"id": "name"}, "action": "type", "args": {"text": "Ada"}}
→ act {"selector": {"class": "TableItem", "text": "Ada"}, "action": "click"}
→ expect_text {"selector": {"id": "greeting"}, "text": "Hello, Ada"}
→ test_source {}
← // Recorded by gowt-mcp in the QA session with bin/qaapp: 3 steps (act type, act click, expect_text).
  // The package needs a TestMain: qatest.Main(m, "bin/qaapp").
  ...
  func TestRecorded(t *testing.T) {
      app := qatest.App(t)
      app.Find(qa.ID("name")).Type("Ada")
      // TODO: gowt.ID("ada") on this control in TableItem
      app.Find(qa.Selector{Class: "TableItem", Text: "Ada"}.In(qa.ID("rows"))).Click()
      if n := app.Find(qa.ID("greeting")).Node(); n.Text != "Hello, Ada" && n.Value != "Hello, Ada" {
          t.Errorf("%s: text %q value %q, want %q", n.Class, n.Text, n.Value, "Hello, Ada")
      }
  }
```

## Limits

- The search field of a native toolbar (`look.ToolbarItem.OnSearch`, macOS) is in the dump as a `Text` with the item's `ID`, the title as `Text` and the field's text as `Value`, as the search `Text` of the bar on Windows and Linux. `Type` sets the text and runs `OnSearch` once with it; `Key("Enter")` runs it with the text; `Key("Esc")` clears the field, runs it with "" and folds the field; `Focus` expands the field. No other key reaches it.
- The push items and group segments of a `look.SetToolbar` toolbar are `ToolItem` nodes with the item's `ID` and `Title` (as `Text`), natively on macOS too; `Click` runs the item's `OnClick`, and fails on a disabled one. Give the item `ToolbarItem.ID` to pick it with `qa.ID`. A text item (`ToolbarItem.Text`) has the shown text as `Text`; on Windows and Linux it is a `Button` node. On macOS the native nodes have `Bounds` from the AppKit view that shows the item (all 0 where none is found; the segments of a group are taken as equally wide). On Windows and Linux an item hidden by toolbar overflow becomes a `MenuItem` in the `More` menu with the same `ID`; it returns to `ToolItem` when it fits again.
- Not in the dump: the spacers and the other parts of a native toolbar set with `look.SetToolbar` (NSToolbar), column headers of a table, the tray, the macOS application menu (the window's own menu bar object is walked), and the content of a `Browser` or web view. Native dialogs (message boxes, file choosers) are not in the dump either; see Dialogs.
- A modal dialog the facade does not route (one opened through `Unwrap()` or a custom modal `Shell` loop) blocks the UI thread. Commands that need it fail after 10 seconds with `the UI thread did not answer in 10s (a modal dialog?)`.
- There is no true headless mode on macOS and Windows: the app opens real windows on the desktop, without taking the focus. On Linux run the test under Xvfb (`xvfb-run go test ...`). The gowt stand for Linux is Docker with Xvfb.
- The QA driver ran on the Windows 11 arm64 virtual machine (the `qa/qatest` suite, pointer, context menu and popover tests included), not on a machine with the QA build in daily use; under CrossOver/Wine it was not run. See [platforms.md](platforms.md).
- Input is semantic. A click, also `ClickAt`, is delivered to the control even when another control covers it on screen, and a text is typed into a field the user could not focus. A test can pass where a real user would be blocked. Check overlaps with `Bounds` and by eye with a screenshot.
- `Type` sends characters without key modifiers, input methods or shortcuts.
- Pixel output is not compared; `Shot` is for you to look at.
