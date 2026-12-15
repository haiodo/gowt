// Command fps animates a load scene and overlays frame rate and frame time as a HUD.
package main

import (
	"fmt"
	"log"
	"math"
	"sync/atomic"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/gfx"
	"github.com/haiodo/gowt/gfx/view"
)

const (
	curves = 48 // the most the load knob asks for
	points = 96 // segments of one curve
	tape   = 64 // bars in the frame-time tape, one per frame
	window = time.Second
	slow   = 33 * time.Millisecond // a bar this long fills the tape
)

var bg = gfx.RGB(11, 14, 20)

// palette colours the curves by their index.
var palette = [...]gfx.Color{
	gfx.RGB(88, 196, 255), gfx.RGB(126, 231, 200), gfx.RGB(180, 160, 255),
	gfx.RGB(255, 158, 130), gfx.RGB(255, 214, 128), gfx.RGB(120, 220, 140),
}

// frameStats is the rolling window behind the HUD: the frames of the last window and no more.
type frameStats struct {
	window time.Duration
	d      []time.Duration
	total  time.Duration
}

func (s *frameStats) Add(d time.Duration) {
	if d <= 0 {
		return
	}
	s.d = append(s.d, d)
	s.total += d
	for len(s.d) > 1 && s.total-s.d[0] >= s.window {
		s.total -= s.d[0]
		s.d = s.d[1:]
	}
}

func (s *frameStats) Reset() { s.d, s.total = s.d[:0], 0 }

func (s *frameStats) Frames() int { return len(s.d) }

func (s *frameStats) Average() time.Duration {
	if len(s.d) == 0 {
		return 0
	}
	return s.total / time.Duration(len(s.d))
}

// Millis is the average frame time, what the HUD shows.
func (s *frameStats) Millis() float64 { return float64(s.Average()) / float64(time.Millisecond) }

func (s *frameStats) FPS() float64 {
	if a := s.Average(); a > 0 {
		return float64(time.Second) / float64(a)
	}
	return 0
}

// scenePicture draws the animated load: curves spinning around the middle of the view.
func scenePicture(w, h, angle float64, load int) *gfx.Picture {
	rec := gfx.NewRecorder()
	rec.FillRect(gfx.R(0, 0, w, h), bg)
	r := math.Min(w, h) * 0.38
	for i := 0; i < load; i++ {
		c := palette[i%len(palette)].WithAlpha(0.85)
		rec.StrokePath(curvePath(w/2, h/2, r, angle, i, load), gfx.StrokeStyle{Width: 2, Cap: gfx.CapRound, Join: gfx.JoinRound}, c)
	}
	return rec.Finish()
}

// curvePath is one wobbling circle, turned by angle and sized by its place among the load.
func curvePath(cx, cy, r, angle float64, i, load int) *gfx.Path {
	rad := r * (0.18 + 0.82*(float64(i)+0.5)/float64(max(load, 1)))
	ph := angle + float64(i)*0.7
	p := &gfx.Path{}
	for n := 0; n <= points; n++ {
		t := 2 * math.Pi * float64(n) / points
		rr := rad * (1 + 0.14*math.Sin(3*t+ph) + 0.06*math.Sin(5*t-ph*1.7))
		x, y := cx+rr*math.Cos(t+ph), cy+rr*math.Sin(t+ph)
		if n == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return p
}

// hudPicture is the badge over the view: the rate, the frame time and a bar per frame.
func hudPicture(st *frameStats) *gfx.Picture {
	rec := gfx.NewRecorder()
	box := gfx.R(12, 12, 256, 108)
	rec.FillRRect(box, 10, gfx.RGBA(12, 16, 22, 0.74))
	rec.StrokeRRect(box, 10, gfx.StrokeStyle{Width: 1}, gfx.RGBA(255, 255, 255, 0.14))
	rec.Text(fmt.Sprintf("%.1f fps", st.FPS()), 26, 46, gfx.Font{Size: 22}, gfx.White)
	rec.Text(fmt.Sprintf("%.2f ms per frame, %d in the window", st.Millis(), st.Frames()),
		26, 66, gfx.Font{Size: 11}, gfx.RGB(150, 160, 176))
	for i, d := range st.d[:min(len(st.d), tape)] {
		h := math.Min(float64(d)/float64(slow), 1) * 24
		c := gfx.RGB(120, 220, 140)
		switch {
		case d > slow:
			c = gfx.RGB(255, 120, 110)
		case d > 2*slow/3:
			c = gfx.RGB(255, 200, 100)
		}
		rec.FillRect(gfx.R(26+float64(i)*3, 102-h, 2, h), c)
	}
	return rec.Finish()
}

func main() {
	var load atomic.Int32
	load.Store(12)
	err := gowt.Run(func(app *gowt.App) {
		scene := gfx.NewScene()
		node, hudNode := gfx.NewNode(1), gfx.NewNode(2)
		scene.Update(func(tx *gfx.Tx) { tx.Add(nil, node) })
		st := &frameStats{window: window}
		var comp *gfx.Compositor
		var last time.Time
		var count *gowt.LabelView

		canvas := view.New(scene, func(v *view.View) {
			comp = v.Compositor()
			comp.HUD().Update(func(tx *gfx.Tx) { tx.Add(nil, hudNode) })
			// The scene draws in view points (camera at the origin, zoom 1). OnFrame keeps the
			// compositor wanting a frame on every display tick, so the load animates by itself.
			comp.OnFrame(func(fi gfx.FrameInfo) {
				now := time.Now()
				if !last.IsZero() {
					if d := now.Sub(last); d < window {
						st.Add(d)
					} else {
						st.Reset() // a hidden window stops the clock, and the gap is not a frame
					}
				}
				last = now
				w, h, _ := comp.Viewport()
				if w <= 0 || h <= 0 {
					return
				}
				pic := scenePicture(w, h, float64(fi.Time)/float64(time.Second), int(load.Load()))
				scene.Update(func(tx *gfx.Tx) { tx.SetPicture(node, pic) })
				hp := hudPicture(st)
				comp.HUD().Update(func(tx *gfx.Tx) { tx.SetPicture(hudNode, hp) })
			})
		}, gowt.Grow())

		w := app.Window("fps",
			gowt.VBox(gowt.Grow(), gowt.Padding(0), gowt.Gap(0),
				canvas,
				gowt.HBox(gowt.GrowX(), gowt.Padding(gowt.Spacing.SM),
					gowt.Label("Load", gowt.Place(gowt.AlignStart, gowt.AlignCenter)),
					gowt.Scale(1, curves, gowt.Value(12), gowt.GrowX(), gowt.OnChange(func(n int) {
						load.Store(int32(n))
						count.SetText(fmt.Sprintf("%d curves", n))
					})),
					gowt.Label("12 curves", gowt.Ref(&count), gowt.Size(80, 0)))))
		w.SetSize(900, 600)
		w.OnDispose(func() { comp.OnFrame(nil) })
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}
