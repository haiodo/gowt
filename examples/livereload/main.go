// Command livereload is the app of docs/live-reload.md: tooling/gowtdev rebuilds and restarts it
// while it is edited, and the window, the tab and the tree come back where they were.
//
// From the repository root, with the tooling module's own go.mod:
//
//	(cd tooling/gowtdev && go run . ../../examples/livereload)
package main

import (
	"fmt"
	"log"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/rx"
)

func main() {
	// Stores are what a restart carries: the counter and the note are declared once, at startup,
	// and a snapshot names them by name. The GUI reads them; a build without -tags gowtqa keeps
	// them as plain rx state.
	count := gowt.NewStore("livereload.count", 0)
	note := gowt.NewStore("livereload.note", "")

	err := gowt.Run(func(app *gowt.App) {
		w := app.Window("Live reload",
			// The only remembered widget the window needs: bounds, size and the ID of the focused
			// control are in its state, so the new build opens in place with the same field focused.
			gowt.Remember("window"),
			gowt.Label("", gowt.ID("count"), gowt.BindText(rx.Compute(func() string {
				return fmt.Sprintf("Count: %d", count.Get())
			}))),
			gowt.Button("Count", gowt.ID("count-button"), gowt.OnClick(func() { count.Set(count.Peek() + 1) })),
			gowt.Tabs(gowt.Remember("tabs"), gowt.Grow(),
				gowt.Tab("Note",
					gowt.Text(gowt.ID("note"), gowt.Multiline(), gowt.Grow(),
						gowt.BindText(note.State),
						gowt.OnChange(func(s string) { note.Set(s) }))),
				gowt.Tab("Tree",
					gowt.Tree(gowt.Remember("tree"), gowt.Init(func(t *gowt.TreeView) {
						src := t.Node("src")
						src.Node("main.go")
						src.Node("watch.go")
						src.SetExpanded(true)
						t.Node("README.md")
					})))),
		)
		w.SetSize(420, 300)
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}
