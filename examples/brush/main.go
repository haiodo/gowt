// Command brush paints freehand strokes on a canvas with adjustable size, opacity, colour, grid and undo.
package main

import (
	"fmt"
	"log"

	"github.com/haiodo/gowt"
)

const (
	minSize    = 1
	maxSize    = 50
	minOpacity = 10
	maxOpacity = 100
	gridStep   = 24
)

var paper = gowt.RGB{R: 255, G: 255, B: 255}

type point struct {
	X, Y int
}

type stroke struct {
	Color   gowt.RGB
	Size    int
	Opacity int
	Points  []point
}

type drawing struct {
	strokes []stroke
}

func (d *drawing) begin(p point, color gowt.RGB, size, opacity int) {
	d.strokes = append(d.strokes, stroke{
		Color:   color,
		Size:    size,
		Opacity: opacity,
		Points:  []point{p},
	})
}

func (d *drawing) extend(p point) {
	if len(d.strokes) == 0 {
		return
	}
	s := &d.strokes[len(d.strokes)-1]
	if n := len(s.Points); n > 0 && s.Points[n-1] == p {
		return
	}
	s.Points = append(s.Points, p)
}

func (d *drawing) undo() {
	if n := len(d.strokes); n > 0 {
		d.strokes = d.strokes[:n-1]
	}
}

func (d *drawing) clear() {
	d.strokes = nil
}

func blend(fg, bg gowt.RGB, opacity int) gowt.RGB {
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 100 {
		opacity = 100
	}
	return gowt.RGB{
		R: mixChannel(fg.R, bg.R, opacity),
		G: mixChannel(fg.G, bg.G, opacity),
		B: mixChannel(fg.B, bg.B, opacity),
	}
}

func mixChannel(fg, bg uint8, opacity int) uint8 {
	return uint8((int(fg)*opacity + int(bg)*(100-opacity) + 50) / 100)
}

func paint(g *gowt.GC, d *drawing, bg gowt.RGB, grid bool) {
	w, h := g.Size()
	g.SetFill(bg)
	g.FillRect(0, 0, w, h)
	if grid {
		g.SetColor(gowt.RGB{R: 228, G: 228, B: 232})
		g.SetLineWidth(1)
		for x := gridStep; x < w; x += gridStep {
			g.Line(x, 0, x, h)
		}
		for y := gridStep; y < h; y += gridStep {
			g.Line(0, y, w, y)
		}
	}
	for _, s := range d.strokes {
		drawStroke(g, s, bg)
	}
}

func drawStroke(g *gowt.GC, s stroke, bg gowt.RGB) {
	if len(s.Points) == 0 {
		return
	}
	c := blend(s.Color, bg, s.Opacity)
	if len(s.Points) == 1 {
		p := s.Points[0]
		g.SetFill(c)
		g.FillOval(p.X-s.Size/2, p.Y-s.Size/2, s.Size, s.Size)
		return
	}
	g.SetColor(c)
	g.SetLineWidth(s.Size)
	for i := 1; i < len(s.Points); i++ {
		a, b := s.Points[i-1], s.Points[i]
		g.Line(a.X, a.Y, b.X, b.Y)
	}
}

type swatch struct {
	name  string
	color gowt.RGB
}

func brush() gowt.Option {
	var (
		canvas       *gowt.CanvasView
		sizeLabel    *gowt.LabelView
		opacityLabel *gowt.LabelView
	)
	swatches := []swatch{
		{"Black", gowt.RGB{R: 20, G: 20, B: 20}},
		{"Red", gowt.RGB{R: 220, G: 50, B: 47}},
		{"Green", gowt.RGB{R: 40, G: 160, B: 70}},
		{"Blue", gowt.RGB{R: 37, G: 99, B: 235}},
	}
	d := &drawing{}
	brushSize := 6
	opacity := 100
	color := swatches[0].color
	grid := false
	dragging := false

	var swatchButtons []gowt.Option
	for _, sw := range swatches {
		c := sw.color
		swatchButtons = append(swatchButtons, gowt.Button(sw.name,
			gowt.Small(),
			gowt.Background(c),
			gowt.Foreground(gowt.RGB{R: 255, G: 255, B: 255}),
			gowt.OnClick(func() { color = c })))
	}

	swatchGrid := append([]gowt.Option{gowt.GrowX(), gowt.Gap(6)}, swatchButtons...)

	return gowt.HBox(gowt.Grow(),
		gowt.Canvas(func(g *gowt.GC) {
			paint(g, d, paper, grid)
		},
			gowt.Grow(), gowt.Border(), gowt.Ref(&canvas),
			gowt.OnMouseDown(func(m gowt.Mouse) {
				if m.Button != 1 {
					return
				}
				dragging = true
				d.begin(point{m.X, m.Y}, color, brushSize, opacity)
				canvas.Redraw()
			}),
			gowt.OnMouseMove(func(m gowt.Mouse) {
				if !dragging {
					return
				}
				d.extend(point{m.X, m.Y})
				canvas.Redraw()
			}),
			gowt.OnMouseUp(func(m gowt.Mouse) {
				dragging = false
			})),
		gowt.VBox(gowt.Size(210, 0), gowt.GrowY(), gowt.Padding(12), gowt.Gap(8),
			gowt.Label("Brush"),
			gowt.Label(fmt.Sprintf("Size: %d px", brushSize), gowt.Ref(&sizeLabel)),
			gowt.Scale(minSize, maxSize, gowt.Value(brushSize), gowt.GrowX(),
				gowt.OnChange(func(v int) {
					brushSize = v
					sizeLabel.SetText(fmt.Sprintf("Size: %d px", v))
				})),
			gowt.Label(fmt.Sprintf("Opacity: %d%%", opacity), gowt.Ref(&opacityLabel)),
			gowt.Scale(minOpacity, maxOpacity, gowt.Value(opacity), gowt.GrowX(),
				gowt.OnChange(func(v int) {
					opacity = v
					opacityLabel.SetText(fmt.Sprintf("Opacity: %d%%", v))
				})),
			gowt.Label("Colour"),
			gowt.Grid(2, swatchGrid...),
			gowt.Button("Grid", gowt.Check(),
				gowt.OnChange(func(on bool) {
					grid = on
					canvas.Redraw()
				})),
			gowt.HBox(
				gowt.Button("Undo", gowt.OnClick(func() {
					dragging = false
					d.undo()
					canvas.Redraw()
				})),
				gowt.Button("Clear", gowt.OnClick(func() {
					dragging = false
					d.clear()
					canvas.Redraw()
				}))),
		),
	)
}

func main() {
	err := gowt.Run(func(app *gowt.App) {
		w := app.Window("Brush", brush())
		w.SetSize(860, 560)
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}
