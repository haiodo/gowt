// Command logviewer browses 100k generated log entries: a substring search, a minimum-level
// filter, a virtual table and a details pane, with the query kept across runs.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/rx"
)

// entry is one log line; level is an index into levelNames.
type entry struct {
	time    time.Time
	level   int
	source  string
	message string
}

var levelNames = []string{"INFO", "WARN", "ERROR"}

var sources = []string{"api", "auth", "cache", "db", "queue", "render", "scheduler", "web"}

var messages = []string{
	"request served in 12ms",
	"connection refused, retrying",
	"timeout waiting for upstream",
	"cache miss for user profile",
	"slow query took 480ms",
	"queue drained",
	"render frame dropped",
	"auth token refreshed",
	"disk write failed",
	"retry budget exhausted",
}

func main() {
	entries := generate(100_000)

	query := gowt.NewStore("logviewer.query", "")
	level := gowt.NewStore("logviewer.level", 0)

	path, err := statePath()
	if err != nil {
		log.Printf("logviewer: %v", err)
		path = ""
	}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if err := gowt.RestoreStores(data); err != nil {
				log.Printf("logviewer: restore %s: %v", path, err)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("logviewer: read %s: %v", path, err)
		}
	}

	err = gowt.Run(func(app *gowt.App) {
		filtered := rx.ComputeFunc(func() []int {
			return filterIndexes(entries, query.Get(), level.Get()-1)
		}, nil)
		selected := rx.New(-1)
		detail := rx.Compute(func() string {
			i := selected.Get()
			list := filtered.Get()
			if i < 0 || i >= len(list) {
				return "Select a row to see the whole entry."
			}
			e := entries[list[i]]
			return fmt.Sprintf("%s  %s  %s\n\n%s",
				e.time.Format(time.RFC3339Nano), levelNames[e.level], e.source, e.message)
		})

		var tb *gowt.TableView
		w := app.Window("Log viewer")
		w.Add(
			gowt.HBox(
				gowt.Text(gowt.Search(), gowt.Hint("Filter source or message"), gowt.GrowX(), gowt.Bind(query.State)),
				gowt.Combo([]string{"All", "Info", "Warn", "Error"}, gowt.ReadOnly(), gowt.Bind(level.State)),
				gowt.Label("", gowt.BindText(rx.Compute(func() string {
					return fmt.Sprintf("Showing %d of %d", len(filtered.Get()), len(entries))
				}))),
			),
			gowt.Split(gowt.Grow(), gowt.Divider(),
				gowt.Init(func(s *gowt.SplitView) { s.SetWeights(3, 2) }),
				gowt.VirtualTable(0, func(r *gowt.TableRow, i int) {
					list := filtered.Peek()
					if i >= len(list) {
						return
					}
					e := entries[list[i]]
					r.SetTextAt(0, e.time.Format("2006-01-02 15:04:05.000"))
					r.SetTextAt(1, levelNames[e.level])
					r.SetTextAt(2, e.source)
				}, gowt.Grow(),
					gowt.Ref(&tb),
					gowt.Init(func(t *gowt.TableView) {
						t.Column("Time", 220)
						t.Column("Level", 70)
						t.Column("Source", 120)
					}),
					gowt.OnSelect(func(i int) { selected.Set(i) })),

				gowt.Text(gowt.Multiline(), gowt.ReadOnly(), gowt.BindText(detail)),
			),
		)
		gowt.Watch(tb, filtered, func(v []int) {
			tb.Batch(func() {
				tb.SetRowCount(len(v))
				tb.Refresh()
			})
			if selected.Peek() >= len(v) {
				selected.Set(-1)
			}
		})
		w.OnClose(func() bool {
			if path != "" {
				if err := saveStores(path); err != nil {
					log.Printf("logviewer: save %s: %v", path, err)
				}
			}
			return true
		})
		w.SetSize(1000, 640)
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}

// generate makes n entries from a fixed seed, so every run shows the same log.
func generate(n int) []entry {
	rng := rand.New(rand.NewPCG(42, 7))
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	entries := make([]entry, n)
	for i := range entries {
		at = at.Add(time.Duration(rng.IntN(400)) * time.Millisecond)
		lv := 0
		switch p := rng.IntN(100); {
		case p >= 90:
			lv = 2
		case p >= 70:
			lv = 1
		}
		entries[i] = entry{
			time:    at,
			level:   lv,
			source:  sources[rng.IntN(len(sources))],
			message: messages[rng.IntN(len(messages))],
		}
	}
	return entries
}

// filterIndexes returns the indexes of entries at or above minLevel whose source or message
// contains query, ignoring case; an empty query matches everything.
func filterIndexes(entries []entry, query string, minLevel int) []int {
	q := strings.ToLower(query)
	out := make([]int, 0, len(entries))
	for i, e := range entries {
		if e.level < minLevel {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.source), q) && !strings.Contains(strings.ToLower(e.message), q) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// statePath is where the query and level are kept between runs.
func statePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "logviewer", "state.json"), nil
}

// saveStores writes the declared stores as JSON; a partial snapshot is not written.
func saveStores(path string) error {
	data, err := gowt.SnapshotStores()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
