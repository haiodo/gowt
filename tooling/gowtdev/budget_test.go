package main

import (
	"testing"
	"time"
)

func TestBudgetLine(t *testing.T) {
	change := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	b := budget{
		change: change,
		built:  change.Add(1211 * time.Millisecond),
		ready:  change.Add(1834 * time.Millisecond),
	}
	if got, want := b.line(), "change -> window ready 1834 ms (build 1211 ms, stop and start 623 ms)"; got != want {
		t.Errorf("line() = %q, want %q", got, want)
	}
	if got, want := b.startLine(), "first start: window ready 1834 ms (build 1211 ms)"; got != want {
		t.Errorf("startLine() = %q, want %q", got, want)
	}
	if b.Total() != b.Build()+b.Start() {
		t.Errorf("total %v is not build %v plus start %v", b.Total(), b.Build(), b.Start())
	}
}

func TestBuildFailedLine(t *testing.T) {
	change := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	b := budget{change: change, built: change.Add(812 * time.Millisecond)}
	for _, tc := range []struct {
		running bool
		want    string
	}{
		{running: true, want: "gowt-dev: build failed in 812 ms; the app keeps running"},
		{running: false, want: "gowt-dev: build failed in 812 ms; nothing is running until a change builds"},
	} {
		if got := b.buildFailed(tc.running); got != tc.want {
			t.Errorf("buildFailed(%v) = %q, want %q", tc.running, got, tc.want)
		}
	}
}
