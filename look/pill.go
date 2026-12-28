package look

import (
	"fmt"
	"runtime"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/svg"
	"github.com/haiodo/gowt/swt"
)

// The toolbar pills follow the DeepSeek Harness style: one rounded capsule per item or group with no
// fill at rest and a fill under the pointer and when pressed, the segments of a group split by a
// hairline. The native ToolBar cannot give these fill states, so the pills are drawn on canvases;
// each segment is its own canvas, which keeps its ID, tooltip and enabled state.

type pillState int

const (
	pillRest pillState = iota
	pillHover
	pillPressed
)

// pillSeparatorAlpha is the opacity of the hairline between the segments of a group.
const pillSeparatorAlpha = 0x1F

// pillInk is the fill colour over a bar of bg: black on a light bar, white on a dark one, so one
// alpha scheme serves both themes.
func pillInk(bg swt.RGB) swt.RGB {
	if luma(bg) > 128 {
		return swt.RGB{}
	}
	return swt.RGB{Red: 255, Green: 255, Blue: 255}
}

// pillAlpha is the opacity of the pill fill: transparent at rest, clearly darker under the pointer,
// darkest pressed.
func pillAlpha(s pillState) int32 {
	switch s {
	case pillHover:
		return 0x14
	case pillPressed:
		return 0x1F
	default:
		return 0
	}
}

// pillRadius is the corner radius of every pill of height h points: about 11, capped at a half
// circle, so all buttons of one size share one radius.
func pillRadius(h int32) int32 { return min(h/2, int32(gowt.Scaled(11))) }

// pillSeg is one segment of a toolbar pill: the button of a single item or one cell of a Group,
// drawn on its own canvas.
type pillSeg struct {
	it      ToolbarItem
	index   int // within the pill
	segs    int
	size    int // icon size in points
	canvas  *gowt.CanvasView
	image   *swt.Image
	fill    *swt.Color // the ink of the fills and the hairline, set by the bar restyle
	enabled bool
	hover   bool
	pressed bool
	focused bool
}

// pillItem adds it, or one segment per item of its Group, to p as pill buttons: one capsule, the
// segments of a group split by a hairline. icons collects the restyle closures, as for toolItem.
func pillItem(p *gowt.Panel, it ToolbarItem, size int, icons *[]func(on, off string) []*swt.Image) gowt.Widget {
	segs := it.Group
	if len(segs) == 0 {
		segs = []ToolbarItem{it}
	}
	if len(segs) == 1 {
		return newPillSeg(p, segs[0], 0, 1, size, icons).canvas
	}
	var group *gowt.Panel
	p.Add(gowt.HBox(gowt.Gap(0), gowt.Padding(0), gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.Ref(&group)))
	for i, g := range segs {
		newPillSeg(group, g, i, len(segs), size, icons)
	}
	return group
}

// newPillSeg adds the canvas of one segment to p and returns the segment.
func newPillSeg(p *gowt.Panel, it ToolbarItem, index, segs, size int, icons *[]func(on, off string) []*swt.Image) *pillSeg {
	s := &pillSeg{it: it, index: index, segs: segs, size: size, enabled: it.Enabled == nil || it.Enabled.Peek()}
	opts := []gowt.Option{
		gowt.Size(gowt.Spacing.ControlHeight, gowt.Spacing.ControlHeight),
		gowt.Place(gowt.AlignStart, gowt.AlignCenter),
		gowt.Tooltip(it.Title),
		gowt.AccessibleLabel(it.Title),
		gowt.Ref(&s.canvas),
	}
	if it.ID != "" {
		opts = append(opts, gowt.ID(it.ID))
	}
	p.Add(gowt.Canvas(s.paint, opts...))
	if runtime.GOOS == "linux" {
		// An explicit transparent color stops SWT painting a solid inherited background over the row.
		c := s.canvas.Unwrap()
		c.SetBackgroundWithColor(c.GetDisplay().GetSystemColor(swt.COLOR_TRANSPARENT))
	}
	s.fill = swt.NewColorRgb(&swt.RGB{})
	s.canvas.OnDispose(func() {
		s.fill.Dispose()
		s.fill = nil
	})
	if !s.enabled {
		s.canvas.Unwrap().SetEnabled(false)
	}
	pillTabStop(s.canvas.Unwrap())
	s.wire()
	if it.Enabled != nil {
		gowt.Watch(s.canvas, it.Enabled, func(on bool) {
			s.enabled = on
			s.canvas.Unwrap().SetEnabled(on)
			s.canvas.Redraw()
		})
	}
	shape, symbol := barSymbols[it.Symbol]
	var data string
	switch {
	case it.Icon != nil:
		s.image = it.Icon.Unwrap()
	case len(it.IconSVG) > 0:
		data = string(it.IconSVG)
	case symbol:
		data = fmt.Sprintf(barSVG, shape)
	}
	*icons = append(*icons, func(on, _ string) []*swt.Image {
		s.setInk(pillInk(*p.Unwrap().GetBackground().GetRGB()))
		if data == "" {
			return nil
		}
		img := swt.NewImageDeviceImageDataProvider(s.canvas.Unwrap().GetDisplay(), svg.NewImageDataProvider([]byte(data), size, size, on))
		s.image = img
		s.canvas.Redraw()
		return []*swt.Image{img}
	})
	return s
}

// setInk changes the fill colour and repaints; the bar restyle chooses it from the row background.
func (s *pillSeg) setInk(c swt.RGB) {
	if s.fill != nil {
		s.fill.Dispose()
	}
	s.fill = swt.NewColorRgb(&c)
	if s.canvas != nil && !s.canvas.Unwrap().IsDisposed() {
		s.canvas.Redraw()
	}
}

func (s *pillSeg) wire() {
	c := s.canvas
	c.OnMouseDown(func(gowt.Mouse) {
		if s.enabled {
			c.Unwrap().SetFocus()
			s.pressed = true
			c.Redraw()
		}
	})
	c.OnMouseUp(func(gowt.Mouse) {
		if !s.pressed {
			return
		}
		s.pressed = false
		c.Redraw()
		if s.enabled && s.it.OnClick != nil {
			s.it.OnClick()
		}
	})
	c.Unwrap().AddMouseTrackListener(swt.MouseTrackListenerMouseEnterAdapter(func(*swt.MouseEvent) {
		s.hover = true
		c.Redraw()
	}))
	c.Unwrap().AddMouseTrackListener(swt.MouseTrackListenerMouseExitAdapter(func(*swt.MouseEvent) {
		s.hover, s.pressed = false, false
		c.Redraw()
	}))
	// Keyboard parity with the Button and ToolItem the pill replaces: the canvas takes the focus (a
	// Tab stop on Windows, a tab group elsewhere), Space or Enter presses it, a ring shows the focus.
	key := func(down bool) func(*swt.KeyEvent) {
		return func(e *swt.KeyEvent) {
			if e.KeyCode != int32(swt.SPACE) && e.KeyCode != int32(swt.CR) && e.KeyCode != swt.KEYPAD_CR {
				return
			}
			if down {
				if s.enabled && !s.pressed {
					s.pressed = true
					c.Redraw()
				}
				return
			}
			was := s.pressed
			s.pressed = false
			c.Redraw()
			if was && s.enabled && s.it.OnClick != nil {
				s.it.OnClick()
			}
		}
	}
	c.Unwrap().AddKeyListener(swt.KeyListenerKeyPressedAdapter(key(true)))
	c.Unwrap().AddKeyListener(swt.KeyListenerKeyReleasedAdapter(key(false)))
	c.Unwrap().AddFocusListener(swt.FocusListenerFocusGainedAdapter(func(*swt.FocusEvent) {
		s.focused = true
		c.Redraw()
	}))
	c.Unwrap().AddFocusListener(swt.FocusListenerFocusLostAdapter(func(*swt.FocusEvent) {
		s.focused, s.pressed = false, false
		c.Redraw()
	}))
}

// state is how the segment draws now: pressed beats hover, a disabled segment stays at rest.
func (s *pillSeg) state() pillState {
	if !s.enabled {
		return pillRest
	}
	switch {
	case s.pressed:
		return pillPressed
	case s.hover:
		return pillHover
	default:
		return pillRest
	}
}

// paint draws the segment: the hover or press fill, the hairline before a later segment and the icon.
func (s *pillSeg) paint(g *gowt.GC) {
	w, h := g.Size()
	if w <= 0 || h <= 0 || s.fill == nil {
		return
	}
	iw, ih := int32(w), int32(h)
	gc := g.Unwrap()
	if st := s.state(); st != pillRest {
		r := max(pillRadius(ih)-1, 0)
		gc.SetAlpha(pillAlpha(st))
		gc.SetBackground(s.fill)
		gc.FillRoundRectangle(1, 1, iw-2, ih-2, r, r)
		gc.SetAlpha(0xFF)
	}
	if s.index > 0 {
		gc.SetAlpha(pillSeparatorAlpha)
		gc.SetForeground(s.fill)
		y0, y1 := ih/4, ih-ih/4
		gc.DrawLine(0, y0, 0, y1)
		gc.SetAlpha(0xFF)
	}
	if s.focused {
		gc.SetAlpha(0x66)
		gc.SetForeground(s.fill)
		r := max(pillRadius(ih)-1, 0)
		gc.DrawRoundRectangle(1, 1, iw-2, ih-2, r, r)
		gc.SetAlpha(0xFF)
	}
	if s.image != nil {
		b := s.image.GetBounds()
		if !s.enabled {
			gc.SetAlpha(0x66)
		}
		gc.DrawImage(s.image, (iw-b.Width)/2, (ih-b.Height)/2)
		gc.SetAlpha(0xFF)
	}
}
