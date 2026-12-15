package main

import (
	"testing"
	"time"

	"github.com/haiodo/gowt/gfx"
)

func TestFrameStatsWindow(t *testing.T) {
	s := &frameStats{window: time.Second}
	for i := 0; i < 150; i++ {
		s.Add(10 * time.Millisecond)
	}
	if got := s.Frames(); got != 100 {
		t.Errorf("kept %d frames, want 100 in a one second window", got)
	}
	if got := s.Average(); got != 10*time.Millisecond {
		t.Errorf("average %v, want 10ms", got)
	}
	if got := s.Millis(); got != 10 {
		t.Errorf("Millis %v, want 10", got)
	}
	if got := s.FPS(); got != 100 {
		t.Errorf("FPS %v, want 100", got)
	}
}

func TestFrameStatsUneven(t *testing.T) {
	s := &frameStats{window: time.Second}
	s.Add(16 * time.Millisecond)
	s.Add(34 * time.Millisecond)
	if got := s.Average(); got != 25*time.Millisecond {
		t.Errorf("average %v, want 25ms", got)
	}
	if got := s.FPS(); got != 40 {
		t.Errorf("FPS %v, want 40", got)
	}
}

func TestFrameStatsIgnoresBadAndResets(t *testing.T) {
	s := &frameStats{window: time.Second}
	s.Add(0)
	s.Add(-time.Millisecond)
	if got := s.Frames(); got != 0 {
		t.Fatalf("kept %d samples of a non-positive interval", got)
	}
	if got := s.FPS(); got != 0 {
		t.Errorf("FPS of an empty window %v, want 0", got)
	}
	s.Add(20 * time.Millisecond)
	s.Reset()
	if got := s.Frames(); got != 0 {
		t.Errorf("kept %d samples after Reset", got)
	}
	if got := s.Millis(); got != 0 {
		t.Errorf("Millis after Reset %v, want 0", got)
	}
}

func TestScenePictureFollowsLoad(t *testing.T) {
	light := scenePicture(800, 600, 0, 2)
	heavy := scenePicture(800, 600, 0, 12)
	if light.Len() >= heavy.Len() {
		t.Errorf("load 2 draws %d bytes, load 12 draws %d: the picture must grow", light.Len(), heavy.Len())
	}
	if b := heavy.Bounds; b.W() < 800 || b.H() < 600 {
		t.Errorf("bounds %v do not cover the 800x600 view", b)
	}
}

func TestCurvePath(t *testing.T) {
	p := curvePath(400, 300, 200, 1.5, 3, 12)
	if got, want := len(p.Pts), points+1; got != want {
		t.Errorf("%d points, want %d", got, want)
	}
	if last := p.Verbs[len(p.Verbs)-1]; last != gfx.ClosePath {
		t.Errorf("last verb %v, want ClosePath", last)
	}
	for _, pt := range p.Pts {
		if pt.X < 0 || pt.X > 800 || pt.Y < 0 || pt.Y > 600 {
			t.Errorf("point %v outside the view", pt)
		}
	}
}
