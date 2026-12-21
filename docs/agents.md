# gowt in one page

The idioms below are the ones to write. Longer explanations are in [windows-layouts.md](windows-layouts.md), [widgets.md](widgets.md) and [events.md](events.md). `go doc github.com/haiodo/gowt.<Name>` gives the full signature, and each constructor's doc ends with an "Options:" line.

## A window

```go
err := gowt.Run(func(app *gowt.App) {
	name := rx.New("")                                       // state shared by the widgets below
	w := app.Window("Contacts")                              // hidden until Show; children stack top to bottom
	w.Add(
		gowt.HBox(gowt.GrowX(),
			gowt.Label("Contacts"),
			gowt.Spacer(),                                   // pushes the button to the right
			gowt.Button("Clear", gowt.OnClick(func() { name.Set("") }))),
		gowt.Fields(gowt.GrowX(),                            // a form: label | field per row, labels aligned as the OS does
			gowt.Field("Name", gowt.Text(gowt.GrowX(), gowt.Hint("Full name"), gowt.Bind(name))),
			gowt.Field("Notes", gowt.Text(gowt.Multiline(), gowt.Grow(), gowt.Size(0, 80)), gowt.FieldTop())),
		gowt.HBox(gowt.GrowX(),
			gowt.Spacer(),
			gowt.Button("Cancel", gowt.OnClick(w.Close)),
			gowt.Button("Save", gowt.Primary(), gowt.OnClick(func() { save(name.Get()) }),
				gowt.BindEnabled(rx.Compute(func() bool { return name.Get() != "" })))))
	w.Show()                                                 // packs to the content size unless SetSize was called
})
if err != nil {
	log.Fatal(err)
}
```

- A constructor (`gowt.Label`, `gowt.Button`, `gowt.HBox`, ...) returns a description, a `gowt.Option`. The widget is created when the description is passed to its parent: to a container constructor, to `app.Window(title, ...)` or to `container.Add(...)`. The nesting of the calls is the nesting on screen.
- Everything about a widget goes into its option list: placement, style, events (`OnClick`, `OnChange`, `OnSelect`, `OnActivate`), initial state (`Hint`, `Checked`, `Selected`, `Value`) and rx bindings (`Bind`, `BindText`, `BindValue`, `BindEnabled`, `BindVisible`).
- Data the screen shares lives in `rx` state (`rx.New`, `rx.Compute`); widgets bind to it, callbacks `Set` it. No variable per widget.
- Rows of a Table or Tree that show rx state are declared with `Rows`, `Nodes` (and `Items` for a List or Combo), see below. Imperative setup (columns, fixed rows, `Split.SetWeights`, tool bar items) goes in `gowt.Init(func(t *gowt.TableView) {...})`, which runs once the widget and its children exist. Widget types end in `View`; containers are `*gowt.Panel`.
- `gowt.Ref(&x)` (`var x *gowt.PagesView`) is for a widget a later callback calls into (`pages.Show`, `canvas.Redraw`) when no state fits. Ref is set by the `Add` or `app.Window` call that creates the widget.
- A child whose callback uses `w` goes into `w.Add(...)`, after `w` exists. Children that do not can go straight into `app.Window("Title", children...)`.
- Closing parens go on the line of the last child; the indentation shows the nesting.
- `w.Show()` comes last, once the content is built.

## Containers

| On screen | Constructor |
|---|---|
| a column | `gowt.VBox(children...)`; a Window, Group, Tab page and Scroll content are columns too |
| a row | `gowt.HBox(children...)`, one column per child |
| a form with labels beside controls | `gowt.Fields(gowt.Field("Name", control)...)`, labels trailing on macOS, leading elsewhere |
| a table of cells | `gowt.Grid(columns, children...)` |
| a row that wraps | `gowt.Flow(children...)` |
| children sharing the space equally, or one filling it | `gowt.Fill(children...)`, `Fill(gowt.Vertical(), ...)` |
| edges attached to siblings | `gowt.Form(children...)` with `Anchor(gowt.FormCell{...})` |
| one page at a time | `gowt.Pages(children...)`, `pages.Show(i)`, `pages.Current()`; `page.Dispose()` removes one and shows a neighbour |
| tabs | `gowt.Tabs(gowt.Tab("General", children...), gowt.Tab("Advanced", ...))` |
| a titled frame | `gowt.Group("Options", children...)` |
| a scrolled column | `gowt.Scroll(children...)` |
| panes with draggable sashes | `gowt.Split(children...)`, `split.SetWeights(1, 3)`; `gowt.Divider()` draws a separator hairline on each sash |
| settings rows on a card | `gowt.Section(rows...)` |
| a collapsible inspector section | `gowt.Disclosure("Layout", gowt.Trailing(buttons...), children...)` |
| a part whose failure shows in place | `gowt.Boundary(children...)`, `Failed(func(err, reset) Option)`; see [events.md](events.md#boundary-errors-shown-in-place) |

`Gap(points)` is the space between children (default `Spacing.SM`), `Padding(points)` the space from the container's edge (default `Spacing.PageMargin` for a Window and a Tab page, `Spacing.SM` for a Group, 0 elsewhere).

## Input forms

- For new forms, put the label above the input and a wrapping error below it. Use the default `VBox` gap of `Spacing.SM` (8 points at base density) and `Spacing.MD` between groups. In a box or grid, let the input and its containers fill the width with `GrowX()`.
- For a [floating label](../examples/login/main.go), apply `GrowX()` to the canvas. Size the input created by `CanvasView.AddChild` with `SetChildBounds`. A canvas has no layout.
- Use one label string for the visible `Label` and the input's `AccessibleLabel`. Keep the label visible after typing. Use `Border()` when a text field blends into its background.
- Show the correction under the field it applies to. Give the message `Wrap()` and room to grow. Flush pending bindings with `app.Flush()` before measuring the updated form.
- Check labels and errors in both appearances. Aim for at least 4.5:1 for normal text. Share `Adaptive` foreground colors by role when the system colors fail this check.

[Registration examples](specs/registration.html) and [measurements](specs/defaults.md#проверка-правил-оформления-на-примере-регистрации).

## Placement

| On screen | Option |
|---|---|
| a field as wide as the row allows | `GrowX()` |
| an area that takes all free space | `Grow()` |
| free height only (a list in a column) | `GrowY()` |
| one cell across n columns of a Grid | `Span(n)` |
| a width or height hint in points | `Size(w, h)`, 0 keeps the natural one |
| moved right or down inside its cell | `Indent(x, y)` |
| aligned right / centred in its cell | `Place(gowt.AlignEnd, gowt.AlignCenter)` |
| everything at once, also `SpanY` | `Cell(gowt.GridCell{...})` |
| empty space that pushes the next children to the end | `gowt.Spacer()` |
| a horizontal or vertical line | `gowt.Separator()`, `gowt.Separator(gowt.Vertical())` |

Options add up; when two set the same thing the later one wins. They work in a VBox, HBox and Grid; `Size` also works in `Flow` and `Form`, `Anchor(FormCell{...})` only in `Form`. A child of `Split`, `Fill`, `Pages`, `Tabs` or `CTabs` fills its part: `Grow`, `GrowX` and `GrowY` are accepted there and change nothing, the other options are errors. An option the parent cannot use is reported to `App.OnError` with the option, the widget and the layout in the message; the widget keeps its natural size.

## Events and state

```go
gowt.Button("Delete", gowt.OnClick(onDelete))
gowt.Text(gowt.OnChange(func(s string) { query.Set(s) }), gowt.OnActivate(search))
gowt.List(names, gowt.OnSelect(func(i int) { show(names[i]) }), gowt.OnActivate(open))
gowt.Tree(gowt.OnSelect(func(n *gowt.Node) { show(n.Text()) }))
// a List row has no icon: a row with an icon is a Table without columns
gowt.Table(gowt.Init(func(t *gowt.TableView) { t.ShowHeader(false); t.ShowLines(false); t.Row(name).SetImageAt(0, img) }))
gowt.Switch("Wi-Fi", gowt.Checked(true), gowt.OnChange(func(on bool) { wifi(on) }))
gowt.Scale(0, 100, gowt.Value(30), gowt.OnChange(func(v int) { volume(v) }))
gowt.Number(0, 2000, gowt.Prefix("W"), gowt.Suffix("px"), gowt.Small(), gowt.Bind(width)) // inspector field; drag "W" to scrub

on := rx.New(true)                                 // Svelte-style state
gowt.Switch("Enable", gowt.Bind(on))               // two-way: a click sets on, on.Set(false) unchecks
gowt.Button("Remember", gowt.Check(), gowt.BindEnabled(on))
gowt.Label("", gowt.BindText(rx.Compute(func() string { return fmt.Sprint("on: ", on.Get()) })))

go func() {                                        // slow work off the UI thread
	r := fetch()
	status.Post(r)                                 // rx state from any goroutine; or app.Async(func() { ... })
}()
app.Job("Export", func(ctx context.Context, p *gowt.JobProgress) error { return export(ctx) }).Then(showResult) // tracked goroutine, Then on the UI thread
app.After(time.Second, tick)                       // once
stop := app.Every(time.Second, tick)               // repeats until stop()
file.Item("&Save", save, gowt.Shortcut("Cmd+S"))   // Cmd+S binds the key and shows it; Ctrl+S on Windows and Linux
w.OnKey("Cmd+[", back)                             // a key for the whole window, without a menu item; text fields keep their editing keys

app.OnError(func(err error) { status.Set(err.Error()) }) // errors in callbacks and misused options; the app keeps running
gowt.Boundary(gowt.Failed(func(err error, reset func()) gowt.Option { // errors of the widgets inside, shown in their place
	return gowt.Button("Retry: "+err.Error(), gowt.OnClick(reset))
}), gowt.Label("", gowt.BindText(summary)))
```

One event name per concept: the handler's parameter is what the widget reports (`OnChange(func(string))` for a Text, `OnChange(func(int))` for a Scale). `Bind` takes `*rx.State[string]` (Text, Combo text), `[bool]` (Switch, Check button) or `[int]` (Scale, Slider, Spinner, Combo or List index), `[float64]` (Number). A binding lives as long as its widget. `gowt.Watch(w, reader, apply)` binds anything else. The methods of the same names (`text.OnChange(f)`, `table.OnSelect(f)`) add handlers after creation; menu and tool items take their callback as an argument.

Widgets belong to the UI thread: touch them only in the setup function and in callbacks. `Async`, `Sync`, `Quit` and `State.Post` are the calls safe from any goroutine.

## Store and snapshot

A `gowt.Store[T]` is a named `rx.State[T]` declared once with `gowt.NewStore(name, v)` for the state an app keeps across screens or tests. It embeds the state, so `Get`, `Peek`, `Set`, `Update` and `Post` are the state's, `Watch(w, s, apply)` takes the store and `Bind(s.State)` the state; comparable values are compared with `==` as `rx.New`, others notify on every `Set` as `rx.NewFunc` with a nil `eq`. `gowt.SnapshotStores()` writes every declared store into one JSON object, name to value, and `gowt.RestoreStores(b)` sets the values back in one batch; only declared stores are collected, never the widgets, so the app decides what the snapshot holds. The default codec is `encoding/json`, and `gowt.NewStoreCodec` takes a `StoreCodec[T]` for a value JSON does not carry, a map with non-string keys for example. A store that does not encode, a name that is not declared and a value of another type are reported (`errors.Join`) while the other stores are still written or set; a store absent from a snapshot keeps its value. Nothing is written to disk: the caller keeps the bytes; the QA build and the development mode are the callers. Call both on the UI thread while the event loop runs (`app.Sync`); before `Run` they work from any goroutine. A name declared twice, and an empty name, panic.

```go
theme := gowt.NewStore("theme", "light")            // a second "theme" panics
rows := gowt.NewStore("rows", []string{"a", "b"})   // a slice: every Set notifies
gowt.Switch("Dark", gowt.Bind(theme.State))
snap, err := gowt.SnapshotStores()                  // {"rows":["a","b"],"theme":"light"}
err = gowt.RestoreStores(snap)                      // one batch; values back
```

A `Window` can be in the same document: `gowt.Remember(key)` on the window, and `gowt.Snapshot()` writes one object with the section `"stores"` (`SnapshotStores` writes it) and `"remembered"`, key to widget state; `gowt.Restore(b)` sets both back in one `rx.Batch`. A window remembers its bounds and the `gowt.ID` of the control with the focus; called after the interface is built, `Restore` puts the window back and, once shown, focuses the control again, without bringing the window to the front. A key no widget declares, a window that is gone, an ID missing from the rebuilt window and a state that does not encode are reported (`errors.Join`) while the rest is applied; two widgets with one key, and an empty key, are reported to `App.OnError`. `Remembered` (`SnapshotState`, `RestoreState`) is the contract for a widget with state: a Window, a Tabs, a Tree and a Scroll implement it, and another widget joins by implementing it, with no change to `Remember`, `Snapshot` or `Restore`.

A `Tabs` remembers the selected tab, `{"index":2}`; a `Tree` the path of every expanded node, the text of the first column from the root down, `{"expanded":[["src"],["src/main"]]}`; a `Scroll` the origin of its content, `{"x":0,"y":50}`. `Restore` expands the nodes it finds and scrolls on the next turn, once the content is laid out. A tab index the folder does not have and a node path the tree does not have are reported (`errors.Join`) while the rest is applied; a folder with no tab selected and a tree with no node open are the empty state, not an error. A tree that builds its children lazily in `OnExpand` does not get them back: `SetExpanded` fires no `OnExpand`, so a path below the built tree is reported as missing.

```go
w := app.Window("Notes", gowt.Remember("notes.window"))
w.Add(gowt.Text(gowt.ID("editor"), gowt.Focused()))
w.Show()
snap, err := gowt.Snapshot()   // {"stores":{...},"remembered":{"notes.window":{"x":120,"y":90,"width":620,"height":460,"focus":"editor"}}}
err = gowt.Restore(snap)       // after the interface is built: bounds, size and focus back
```

An older document is not a failure. A store it does not name keeps the value `NewStore` gave it at startup; a name the app no longer declares and a value that no longer fits the store's type come back in the returned error (`errors.Join`) while the other stores and widgets are still applied, so the app starts with its defaults and runs on. The document reaches the disk only through the test tools: `qatest` writes the snapshot it starts from into the app's data directory, the one passed as `GOWT_QA_DATA` (`qa.EnvData`) and made under the test's temporary directory. The library returns bytes and writes no snapshot to the working or the home directory in any build.

## Context

`gowt.Provide(v)` puts a value into the tree and `gowt.Context[T](w)` reads the nearest one above `w`, `w` included, as Svelte's `setContext`/`getContext`: an app store or service reaches the screens below a container without a package variable. The key is the type of the value, so same-typed values at different levels are told apart by depth, and a widget with no `Provide` above it gets the zero value and `false`. `Provide` is an option of the container (`Window`, `Panel`, `Group`, `Scroll`, a Tab page): it is applied before the children exist, so they read it while they are built, and it stays on the container's control, so `Clear` and `Add`, `Rows` or `Each` keep it for the children they build later. A `Boundary` makes its children before its own options, so there it is seen only by widgets added later.

```go
w.Add(gowt.VBox(gowt.Provide(store),                // every child of this VBox sees store
	gowt.Button("Save", gowt.Init(func(b *gowt.ButtonView) {
		s, _ := gowt.Context[*Store](b)             // getContext: the nearest store above b, b included
		b.OnClick(func() { s.Save() })
	})),
))
```

## Changing a widget later

Every widget, windows and containers included, has the same common methods (they are also the methods of the `Widget` interface):

```go
save.SetEnabled(false)
details.SetVisible(false)          // in a VBox, HBox, Grid or Flow the neighbours take the space
title.SetFont(gowt.Font{Weight: gowt.Semibold})
warn.SetForeground(gowt.RGB{R: 200, G: 40, B: 40})
row.SetBackground(gowt.Adaptive{Light: gowt.RGB{R: 250, G: 250, B: 250}, Dark: gowt.RGB{R: 40, G: 40, B: 44}})
name.SetTooltip("Full name")
name.Focus()
row.Dispose()                      // removes it; the parent is laid out again
row.OnDispose(stop)                // runs when row is disposed or its window closes
```

`Enabled()` and `Visible()` read the state back. A colour is an `RGB`, an `Adaptive{Light, Dark}`, which the widget switches with the system theme by itself, or `gowt.SecondaryText`, the system's dimmed text colour (a second line, a value next to its name), which follows the theme as well; a background on a container also shows behind its labels and boxes. A `Font` with `Scale` and no `Size` is sized from the system font (`Font{Scale: 1.2, Weight: gowt.Semibold}` for a heading), and widgets with equal fonts share one native font. Widget-specific setters are methods too: `label.SetText`, `text.Text`, `button.SetChecked`, `progress.SetValue`. Tool items and menu items have their own `SetEnabled`.

A setter that changes a widget's size lays its parents out again by itself, on the next event-loop turn (or at `app.Flush()`), once for all the changes of that turn: `SetText` of a Label, Button, Switch, Link or tool item, `SetImage`, `SetFont`, a Group's `SetTitle`, a Combo's `SetItems`, and `BindText` on those widgets. A setter that leaves the size as it was costs no layout. A `Text` or `List` keeps its size and scrolls. A `Wrap()` label breaks its text at the width its cell gets and grows in height: give it `GrowX()` and let its containers fill the width (`GrowX()` up to the window), or give it `Size(w, 0)`; otherwise its one-line width widens the column and the text is cut at the window edge.

A container has `Add(children...)` (create more children at its end, also after Show), `Relayout()` (lay the children out again after a change made through `Unwrap()`) and `Clear()` (dispose every child, for content that is rebuilt). `table.Batch(f)` and `tree.Batch(f)` repaint once after many row changes in `f`.

## Buttons, columns, line numbers, avatars, appearance

```go
gowt.Button("Save", gowt.Primary())                // default button, system accent look
gowt.Button("Delete", gowt.Destructive())          // red on GTK, standard on Windows, hasDestructiveAction on macOS
gowt.Segmented([]gowt.Segment{{Text: "Fixed"}, {Text: "Hug"}, {Text: "Fill"}}, gowt.Small(), gowt.Bind(mode)) // one of a few; Momentary() for +/-
gowt.Button("Wrap", gowt.Toggle(), gowt.Bind(wrap)) // stays pressed; with Borderless() an icon toggle in a section header
t.Column("Subject", gowt.Scaled(200), gowt.Fit())  // Table or Tree column that follows its content
gowt.StyledText(gowt.Scrollbars(), gowt.LineNumbers())
gowt.Canvas(func(g *gowt.GC) { w, h := g.Size(); chart(g, w, h) }, gowt.Grow())
t.Row("Ann").SetImageAt(0, app.AvatarImage("AM", gowt.RGB{R: 130, G: 80, B: 230}, 24)) // round; CircleImage(img, 24) for a photo
app.SetAppearance(gowt.AppearanceDark)            // or AppearanceLight; AppearanceSystem follows the OS again
```

- A badge or chip is a small `Canvas`, not a widget: [widgets.md](widgets.md#badges-and-chips).
- `SetAppearance` is first in the setup function. macOS and Linux switch live; on Windows the title bars switch live and the content only for windows created afterwards, and part of it stays light, see [cross-platform-look.md](cross-platform-look.md#forcing-dark-or-light).

## The window

`w.SetSize(800, 600)` fixes the start size in points, `w.SetMinSize(400, 300)` the smallest one the user can drag to, and `app.ScreenSize()` gives the area a window can take on the primary monitor.

`gowt.Text(gowt.Focused())` gives that widget the keyboard focus when the window is first shown; without it SWT focuses the first control, and on macOS with Full Keyboard Access on a button there gets the focus ring. With several `Focused` in a window the last one created wins. A `Focused` widget added to a window on screen takes the focus on the next event-loop turn, or when its window is next activated. A window laid out by `look.SetSidebar` or `look.SetInspector` without `Focused` focuses its first List, Table or Tree, in the content first, then in the sidebar.

## Tables, trees, tool bars

```go
var t *gowt.TableView                              // OnSelect reads the rows later
w.Add(
	gowt.ToolBar(gowt.Init(func(tb *gowt.ToolBarView) { tb.Item("Open", open) })),
	gowt.Table(gowt.Grow(), gowt.Ref(&t), gowt.OnSelect(func(i int) { show(t.RowAt(i).TextAt(0)) }),
		gowt.Init(func(t *gowt.TableView) {
			t.Column("Name", 200)
			t.Column("Size", 80, gowt.Right())
			t.Row("report.pdf", "1.2 MB").SetData(file)
		})),
	gowt.Tree(gowt.Grow(), gowt.Init(func(tree *gowt.TreeView) {
		docs := tree.Node("Documents")
		docs.Node("report.pdf")
	})))
```

Rows, nodes, columns, tool items and menu items are not widgets: they come from their owner's methods. Wrappers are fresh per call, so keep per-row state with `SetData`/`Data`.

Rows that show data in rx state are declared, as Svelte's `{#each list as item (key)}`: one row per element, matched by key when the state changes. Only new rows and rows whose element is no longer `==` run `fill`; the rest, selection and expansion included, stay as they are. The element type must be comparable: a struct of strings and numbers, or a pointer (compared by identity).

```go
procs := rx.NewSlice([]proc(nil))                   // or rx.NewFunc([]proc(nil), nil) with Set or Post of a new slice per poll
gowt.Table(gowt.Grow(), gowt.Init(func(t *gowt.TableView) { t.Column("Name", 200); t.Column("CPU", 60) }),
	gowt.Rows(procs, func(p proc) int { return p.pid }, func(r *gowt.TableRow, p proc) {
		r.SetTextAt(0, p.name)
		r.SetTextAt(1, p.cpu)
	}))
gowt.Tree(gowt.Grow(), gowt.Nodes(dirs, dir.path, kidsOf, func(n *gowt.Node, d dir, created bool) {
	n.SetText(d.name)
	if created {
		n.SetExpanded(true)                         // initial state only: a node the user collapsed stays collapsed
	}
}))
gowt.List(nil, gowt.Items(names))                  // *rx.State[[]string]; also Combo
```

The binding owns the rows: no `Row`, `Remove` or `Clear` by hand on that widget. `kidsOf(d dir) []dir` returns a node's children (nil for a flat tree); `fill` runs after them, and `created` is false when only the element changed. A key that moves among its siblings gets its row made again (fill runs, selection and expansion are kept). Columns go in `Init`; `Rows` fills after it whatever the order of the options.

`VirtualTable(count, fill, opts...)` is the index-based alternative to `Rows` for large data: `fill(row, index)` runs only when the native table materializes that row, not for every element up front. Change the data source, then call `table.Refresh()` to refill materialized rows; `table.SetRowCount(n)` changes the count. Unlike `Rows`, it needs no rx state or keys and does no diffing. Columns still go in `Init`, whatever the option order. A `*rx.Slice[T]` that feeds it goes through `Watch`: set the count and `Refresh` in one `Batch`, or the materialized rows keep the old text (see [events.md](events.md#rows-bound-to-state)).

## Leaving the facade

`Unwrap()` returns the swt object for what the facade lacks (drawing into an image, key events of one widget). Before writing `Unwrap()`, check this page and `go doc`: mouse events on `Canvas`, cell clicks on `Table`/`Tree`, the common methods above, `Relayout`, `Batch`, `SetMinSize`, `Shortcut`, `Window.OnKey`, `Rows`/`Nodes`/`Items`, `GC.SetFont`, `Font.Scale`, `App.SystemFont`, `Adaptive`, `Indent`, `App.Flush`, `TrimHead` and `look.DragsWindow` exist already. The packages `jface` and `browser` are the SWT port for porting Java code; new screens do not use them.

## Option to widgets

The common options work on every widget: `Disabled()`, `Tooltip(s)`, `Background(paint)`, `Foreground(paint)`, `Typeface(font)`, `Custom(f)`, `Ref(&x)`, `Init(f)`, `BindEnabled(r)`, `BindVisible(r)`, `Focused()` (not on a Window), and the placement options above. `Gap`, `Padding` and children work on containers. Items (`Tab`, `ToolBar.Item`, `Menu.Item`, `Column`) read only the style options listed for them. Any other option is reported to `App.OnError` and the widget is created without it.

| Option | Widgets |
|---|---|
| `Check()` | Button, Table, Tree, ToolBar.Item, Menu.Item |
| `Shortcut(keys)` | Menu.Item |
| `Radio()` | Button, ToolBar.Item, Menu.Item |
| `Multiline()`, `Password()`, `Search()` | Text |
| `ReadOnly()` | Text, Combo, Spinner, StyledText |
| `Border()` | VBox, HBox, Grid, Flow, Fill, Form, Pages, Boundary, Label, Text, Canvas, Scroll, CTabs, Spinner, StyledText |
| `NoBorder()` | List, Table, Tree, Text, Number, StyledText |
| `Prefix(s)`, `PrefixImage(img)`, `Suffix(s)` | single-line Text, Number |
| `Step(x)` | Number |
| `MultiSelect()` | List, Table, Tree |
| `NoBackground()` | Text, StyledText |
| `CellSelect()` | Tree |
| `Simple()` | Combo |
| `Vertical()` | Scale, Slider, Progress, Split, Sash, Separator, Flow, Fill |
| `Divider()` | Split: a hairline in the system separator colour on each sash, the thin divider of an `NSSplitView`, on every system |
| `Smooth()`, `Indeterminate()` | Progress |
| `Flat()` | ToolBar |
| `Wrap()` | Label, StyledText, ToolBar |
| `Scrollbars()`, `LineNumbers()` | StyledText |
| `Primary()`, `Destructive()` | push Button |
| `Borderless()` | push or Toggle Button |
| `Circle()` | push Button |
| `Toggle()` | Button |
| `Small()` | Segmented, Button, single-line Text, Number |
| `Momentary()` | Segmented |
| `Collapsed()`, `Trailing(children...)` | Disclosure |
| `Fit()` | Table.Column, Tree.Column |
| `Field(label, control, opts...)`, `FieldTop()` | children of `Fields` |
| `Bottom()` | Tabs, CTabs |
| `Closable()` | Tab in a CTabs |
| `DropDown()` | DateTime, ToolBar.Item |
| `AsTime()`, `AsCalendar()` | DateTime |
| `Right()`, `Center()` | Table.Column, Tree.Column, Label |
| `OnClick(f)` | Button `func()`, Link `func(href string)` |
| `OnChange(f)` | Text, Combo, StyledText `func(string)`; Switch, Check/Radio/Toggle Button `func(bool)`; Scale, Slider, Spinner `func(int)`; Number `func(float64)` or `func(int)`; DateTime `func(time.Time)` |
| `OnSelect(f)` | Combo, List, Table, Tabs, CTabs, Segmented `func(int)`; Tree `func(*Node)` |
| `OnActivate(f)` | Text `func()`; List, Table `func(int)`; Tree `func(*Node)` |
| `Hint(s)` | Text |
| `Checked(b)` | Switch, Check/Radio/Toggle Button |
| `Selected(i)` | Combo, List, Table, Tabs, CTabs, Segmented |
| `Value(n)` | Scale, Slider, Spinner, Progress, Number |
| `Bind(state)` | Text, Combo (`string`); Switch, Check or Toggle Button, Disclosure (`bool`); Scale, Slider, Spinner, Progress, Combo, List, Segmented (`int`); Number (`float64` or `int`) |
| `BindText(r)` | widgets with `SetText`: Label, Button, Switch, Link, Text, Combo, StyledText |
| `BindValue(r)` | Progress |
| `Rows(list, key, fill)` | Table |
| `Nodes(list, key, children, fill)` | Tree |
| `Items(list)` | List, Combo |
| `Failed(f)` | Boundary |
| `Gap(n)`, `Padding(n)` | Window, VBox, HBox, Grid, Flow, Fill, Form, Group, Tab, Scroll, Boundary |
| `Grow()`, `GrowX()`, `GrowY()`, `Span(n)`, `Place(h, v)`, `Indent(x, y)`, `Cell(...)` | any widget in a VBox, HBox or Grid |
| `Size(w, h)` | any widget in a VBox, HBox, Grid, Flow or Form |
| `Anchor(...)` | any widget in a Form |
