package main

import (
	"testing"

	"github.com/haiodo/gowt"
)

func TestBlend(t *testing.T) {
	fg := gowt.RGB{R: 200, G: 50, B: 20}
	bg := gowt.RGB{R: 255, G: 255, B: 255}
	cases := []struct {
		opacity int
		want    gowt.RGB
	}{
		{0, bg},
		{100, fg},
		{50, gowt.RGB{R: 228, G: 153, B: 138}},
		{-10, bg},
		{150, fg},
	}
	for _, tc := range cases {
		if got := blend(fg, bg, tc.opacity); got != tc.want {
			t.Errorf("blend(fg, bg, %d) = %v, want %v", tc.opacity, got, tc.want)
		}
	}
}

func TestDrawingUndoClear(t *testing.T) {
	d := &drawing{}
	black := gowt.RGB{R: 0, G: 0, B: 0}

	d.undo() // empty: no-op

	d.begin(point{1, 2}, black, 4, 80)
	d.extend(point{1, 2}) // duplicate of the last point
	d.extend(point{3, 4})
	if len(d.strokes) != 1 || len(d.strokes[0].Points) != 2 {
		t.Fatalf("after begin/extend: %+v", d.strokes)
	}

	second := point{10, 20}
	d.begin(second, black, 3, 100)
	if len(d.strokes) != 2 {
		t.Fatalf("len(strokes) = %d, want 2", len(d.strokes))
	}

	d.undo()
	if len(d.strokes) != 1 || d.strokes[0].Points[0] != (point{1, 2}) {
		t.Fatalf("after undo: %+v", d.strokes)
	}

	d.undo()
	if len(d.strokes) != 0 {
		t.Fatalf("after second undo: %+v", d.strokes)
	}
	d.undo() // empty again: no-op

	d.begin(point{5, 6}, black, 2, 10)
	d.clear()
	if len(d.strokes) != 0 {
		t.Fatalf("after clear: %+v", d.strokes)
	}
}
