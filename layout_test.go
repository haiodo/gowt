package gowt

import (
	"errors"
	"strings"
	"testing"

	"github.com/haiodo/gowt/swt"
)

func placed(t *testing.T, layout string, opts ...Option) any {
	t.Helper()
	var pl placement
	for _, o := range opts {
		o.(place)(&pl)
	}
	d, err := pl.data("Button", layout)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func placedErr(layout string, opts ...Option) (any, error) {
	var pl placement
	for _, o := range opts {
		o.(place)(&pl)
	}
	return pl.data("Button", layout)
}

func misplacedErr(layout string, opts ...Option) error {
	_, err := placedErr(layout, opts...)
	return err
}

func TestPlacementComposes(t *testing.T) {
	d := placed(t, "Grid", GrowX(), Span(2), Size(0, 40)).(*swt.GridData)
	if d.HorizontalAlignment != swt.FILL || !d.GrabExcessHorizontalSpace || d.HorizontalSpan != 2 || d.HeightHint != 40 || d.WidthHint != swt.DEFAULT {
		t.Errorf("GrowX, Span(2), Size(0, 40): %+v", d)
	}
	if d.VerticalAlignment != swt.BEGINNING || d.GrabExcessVerticalSpace {
		t.Errorf("GrowX must leave the vertical axis alone: %+v", d)
	}
	d = placed(t, "Grid", Grow(), Place(AlignEnd, AlignCenter)).(*swt.GridData)
	if d.HorizontalAlignment != swt.END || d.VerticalAlignment != swt.CENTER || !d.GrabExcessHorizontalSpace || !d.GrabExcessVerticalSpace {
		t.Errorf("Place after Grow must change only the alignment: %+v", d)
	}
	d = placed(t, "Grid", Cell(GridCell{SpanX: 3, Width: 100}), GrowY()).(*swt.GridData)
	if d.HorizontalSpan != 3 || d.WidthHint != 100 || d.VerticalAlignment != swt.FILL || !d.GrabExcessVerticalSpace {
		t.Errorf("GrowY after Cell must keep the cell: %+v", d)
	}
	d = placed(t, "Grid", GrowX(), Indent(12, 4), Span(2)).(*swt.GridData)
	if d.HorizontalIndent != 12 || d.VerticalIndent != 4 || d.HorizontalSpan != 2 || !d.GrabExcessHorizontalSpace {
		t.Errorf("GrowX, Indent(12, 4), Span(2): %+v", d)
	}
	if err := misplacedErr("Flow", Indent(5, 0)); err == nil || !strings.Contains(err.Error(), "Indent") {
		t.Errorf("Indent in a Flow: %v", err)
	}
	if r := placed(t, "Flow", Size(120, 0)).(*swt.RowData); r.Width != 120 || r.Height != swt.DEFAULT {
		t.Errorf("Size in a Flow: %+v", r)
	}
	if f := placed(t, "Form", Anchor(FormCell{Left: Percent(0, 5)}), Size(80, 0)).(*swt.FormData); f.Width != 80 || f.Left == nil {
		t.Errorf("Size after Anchor in a Form: %+v", f)
	}
	for _, l := range []string{"VBox", "HBox"} {
		if _, ok := placed(t, l, GrowX()).(*swt.GridData); !ok {
			t.Errorf("GrowX in a %s must give GridData", l)
		}
	}
}

func TestGrowWhereEveryChildFills(t *testing.T) {
	for _, l := range []string{"Split", "Fill", "Pages", "Tabs", "CTabs"} {
		for _, o := range []Option{Grow(), GrowX(), GrowY()} {
			if d, err := placedErr(l, o); d != nil || err != nil {
				t.Errorf("%s: got %v, %v; want no layout data and no error", l, d, err)
			}
		}
	}
}

func TestPlacementUnderForeignLayout(t *testing.T) {
	cases := []struct {
		layout string
		opts   []Option
		want   string
	}{
		{"Flow", []Option{Cell(GridCell{})}, "Cell on Button needs a VBox, HBox or Grid parent, not Flow"},
		{"Fill", []Option{Size(10, 10), GrowX()}, "Size on Button needs a VBox, HBox, Grid, Flow or Form parent, not Fill"},
		{"Split", []Option{Grow(), Span(2)}, "Span on Button needs a VBox, HBox or Grid parent, not Split"},
		{"Form", []Option{Grow()}, "Grow on Button needs a VBox, HBox or Grid parent, not Form"},
		{"Grid", []Option{Anchor(FormCell{})}, "Anchor on Button needs a Form parent, not Grid"},
		{"Pages", []Option{Size(10, 0)}, "Size on Button needs a VBox, HBox, Grid, Flow or Form parent, not Pages"},
		{"", []Option{GrowX()}, "GrowX on Button needs a VBox, HBox or Grid parent, not a parent without a layout"},
	}
	for _, c := range cases {
		err := misplacedErr(c.layout, c.opts...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.layout, err, c.want)
		}
	}
}

func TestDispatchReportsAndContinues(t *testing.T) {
	var got []error
	a := &App{}
	a.OnError(func(err error) { got = append(got, err) })
	if !a.dispatch(func() bool { panic("boom") }) {
		t.Error("a step that panicked must count as busy so the loop reads the next event")
	}
	a.dispatch(func() bool { panic(swt.NewSWTExceptionCode(swt.ERROR_WIDGET_DISPOSED)) })
	if a.dispatch(func() bool { return false }) {
		t.Error("an idle step must stay idle")
	}
	var se *swt.SWTException
	if len(got) != 2 || got[0].Error() != "gowt: panic: boom" || !errors.As(got[1], &se) {
		t.Errorf("OnError got %v", got)
	}
}

func TestIgnoreDisposed(t *testing.T) {
	func() {
		defer ignoreDisposed()
		swt.Error(swt.ERROR_DEVICE_DISPOSED)
	}()
	defer func() {
		if recover() == nil {
			t.Error("an error other than a disposed display must pass")
		}
	}()
	func() {
		defer ignoreDisposed()
		swt.Error(swt.ERROR_WIDGET_DISPOSED)
	}()
}

// The child of a titled Group stays inside the Group's client area once the window is shown.
func TestGroupChildInsideClientArea(t *testing.T) {
	guiRun(t, func(app *App, w *Window) {
		items := make([]string, 40)
		for i := range items {
			items[i] = "item"
		}
		g := put[*GroupView](w, Group("Sessions", Grow(), List(items, Grow())))
		w.SetSize(600, 400)
		app.Async(func() {
			ca := g.g.GetClientArea()
			b := g.g.GetChildren()[0].GetBounds()
			if b.Height == 0 || b.Y < ca.Y || b.Y+b.Height > ca.Y+ca.Height || b.X+b.Width > ca.X+ca.Width {
				t.Errorf("list %v outside the client area %v of a group %v", b, ca, g.g.GetBounds())
			}
		})
	})
}

func TestAlign(t *testing.T) {
	for a, want := range map[Align]int32{AlignStart: swt.BEGINNING, AlignCenter: swt.CENTER, AlignEnd: swt.END, AlignFill: swt.FILL} {
		got, err := a.swt()
		if err != nil || got != want {
			t.Errorf("Align(%d).swt() = %d, %v, want %d", a, got, err, want)
		}
	}
	if _, err := Align(9).swt(); err == nil || !strings.Contains(err.Error(), "unknown Align 9") {
		t.Errorf("Align(9).swt(): %v", err)
	}
	if _, err := placedErr("Grid", Place(Align(9), AlignStart)); err == nil || !strings.Contains(err.Error(), "unknown Align 9") {
		t.Errorf("Place(9, Start) in a Grid: %v", err)
	}
}
