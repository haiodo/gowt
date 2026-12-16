// Command master lists the gowt examples as cards with a screenshot and a description; a card opens
// an in-window detail view with the full description, source code and a Run button.
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/swt"
)

const (
	cardWidth  = 340
	cardHeight = 300
	descHeight = 60
)

var logf = log.Printf

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	root, err := findRoot(cwd)
	if err != nil {
		log.Fatal(err)
	}
	entries, err := discover(root)
	if err != nil {
		log.Fatal(err)
	}

	err = gowt.Run(func(app *gowt.App) {
		w := app.Window("gowt examples")
		var open func(entry)
		showGrid := func() {
			w.Clear()
			var cards []gowt.Option
			for _, e := range entries {
				e := e
				var thumb gowt.Option
				if path, ok := screenshotPath(root, e.name, e.app, runtime.GOOS); ok {
					if img := loadThumb(app, path); img != nil {
						thumb = gowt.Label("", gowt.Size(thumbWidth, thumbHeight), gowt.Init(func(l *gowt.LabelView) { l.SetImage(img) }))
					}
				}
				if thumb == nil {
					thumb = gowt.VBox(gowt.Size(thumbWidth, thumbHeight),
						gowt.Spacer(),
						gowt.Label("No screenshot yet", gowt.GrowX(), gowt.Center(), gowt.Foreground(gowt.SecondaryText)),
						gowt.Spacer())
				}
				cards = append(cards, gowt.Section(gowt.Size(cardWidth, cardHeight),
					gowt.Init(func(s *gowt.SectionView) {
						attachClick(&s.Unwrap().Control, func() { open(e) })
					}),
					gowt.VBox(gowt.Grow(), gowt.Gap(8),
						thumb,
						gowt.Label(e.title(), gowt.Typeface(gowt.Font{Scale: 1.1, Weight: gowt.Semibold})),
						gowt.Label(e.cardDesc, gowt.Wrap(), gowt.Size(thumbWidth, descHeight), gowt.Foreground(gowt.SecondaryText)))))
			}
			w.Add(gowt.Scroll(gowt.Grow(), gowt.NoHScroll(), gowt.Padding(18),
				gowt.Flow(append([]gowt.Option{gowt.Size(1052, 0), gowt.Gap(16)}, cards...)...)))
		}
		open = func(e entry) {
			code, err := loadSource(filepath.Join(root, e.relDir))
			if err != nil {
				logf("source %s: %v", e.relDir, err)
			}
			w.Clear()
			w.Add(
				gowt.HBox(gowt.GrowX(), gowt.Gap(12),
					gowt.Button("Back", gowt.OnClick(showGrid)),
					gowt.Label(breadcrumb(e), gowt.Foreground(gowt.SecondaryText)),
					gowt.Spacer(),
					gowt.Button("Run", gowt.OnClick(func() { launch(root, e.relDir) }))),
				gowt.Label(e.title(), gowt.Typeface(gowt.Type.Title)),
				gowt.Label(e.desc, gowt.Wrap(), gowt.GrowX()),
				gowt.StyledText(gowt.ReadOnly(), gowt.Scrollbars(), gowt.LineNumbers(), gowt.Border(), gowt.Grow(),
					gowt.Init(func(t *gowt.StyledTextView) {
						t.SetFont(gowt.Type.Mono)
						if err != nil {
							t.SetText("Could not load source: " + err.Error())
							return
						}
						t.SetText(code)
					})))
		}

		showGrid()
		w.SetSize(1140, 780)
		w.SetMinSize(1140, 360)
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}

func attachClick(c *swt.Control, f func()) {
	c.AddMouseListener(swt.MouseListenerMouseDownAdapter(func(e *swt.MouseEvent) {
		if e.Button == 1 {
			f()
		}
	}))
	if comp, ok := c.Impl().(*swt.Composite); ok {
		for _, child := range comp.GetChildren() {
			attachClick(child, f)
		}
	}
}
