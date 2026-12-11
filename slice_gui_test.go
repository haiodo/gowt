package gowt

import (
	"testing"

	"github.com/haiodo/gowt/rx"
)

// A Slice is a Reader, so Rows takes it as it takes a State of a slice.
func TestRowsFromSlice(t *testing.T) {
	guiRun(t, func(app *App, w *Window) {
		list := rx.NewSlice([]proc{{1, "a", "0"}, {2, "b", "0"}})
		tb := put[*TableView](w, Table(Rows(list, procKey, fillProc),
			Init(func(t *TableView) { t.Column("Name", 80); t.Column("CPU", 50) })))
		if got := tableTexts(tb); got != "a:0 b:0" {
			t.Fatalf("first fill %q", got)
		}
		list.SetAt(0, proc{1, "a2", "5"}) // same key: the row is filled again
		rx.Flush()
		if got := tableTexts(tb); got != "a2:5 b:0" {
			t.Errorf("after SetAt %q", got)
		}
		list.Append(proc{3, "c", "1"})
		rx.Flush()
		if got := tableTexts(tb); got != "a2:5 b:0 c:1" {
			t.Errorf("after Append %q", got)
		}
		list.Remove(1)
		rx.Flush()
		if got := tableTexts(tb); got != "a2:5 c:1" {
			t.Errorf("after Remove %q", got)
		}
	})
}

// A virtual table keeps the row count in step with a Slice and its fill reads the Slice: no new
// binding, Watch is enough.
func TestVirtualTableSlice(t *testing.T) {
	guiRun(t, func(app *App, w *Window) {
		names := rx.NewSlice([]string{"a", "b", "c"})
		tb := put[*TableView](w, VirtualTable(0, func(r *TableRow, i int) {
			if i < names.Len() {
				r.SetTextAt(0, names.At(i))
			}
		}, Init(func(t *TableView) { t.Column("Name", 120) })))
		sync := func(v []string) {
			tb.Batch(func() {
				tb.SetRowCount(len(v))
				tb.Refresh() // a fill reads the Slice by index, so the materialized rows are stale
			})
		}
		Watch(tb, names, sync)
		if tb.Len() != 3 || tb.RowAt(0).TextAt(0) != "a" {
			t.Fatalf("first fill: len=%d row0=%q", tb.Len(), tb.RowAt(0).TextAt(0))
		}
		names.Append("d")
		rx.Flush()
		if tb.Len() != 4 || tb.RowAt(3).TextAt(0) != "d" {
			t.Errorf("after Append: len=%d row3=%q", tb.Len(), tb.RowAt(3).TextAt(0))
		}
		names.SetAt(0, "a2")
		rx.Flush()
		if got := tb.RowAt(0).TextAt(0); got != "a2" {
			t.Errorf("after SetAt: %q", got)
		}
		names.Remove(1)
		rx.Flush()
		if tb.Len() != 3 || tb.RowAt(1).TextAt(0) != "c" {
			t.Errorf("after Remove: len=%d row1=%q", tb.Len(), tb.RowAt(1).TextAt(0))
		}
	})
}
