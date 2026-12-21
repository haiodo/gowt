package main

import (
	"fmt"
	"log"
	"os"

	g "github.com/haiodo/gowt"
	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/rx"
)

func main() {
	if err := g.Run(func(app *g.App) {
		var errors []string
		if os.Getenv(qa.EnvSocket) != "" {
			app.OnError(func(err error) { errors = append(errors, err.Error()); log.Print(err) })
		}
		qa.HandleValue("errors", func(qa.Args) (any, error) { return errors, nil })
		w := app.Window("Вход", g.Padding(16))
		mode := rx.New(0)
		registration := rx.Compute(func() bool { return mode.Get() == 1 })
		qa.Handle("mode", func(a qa.Args) error { mode.Set(a.Int("index")); return nil })
		var selector *g.SegmentedView
		terms, news := rx.New(false), rx.New(false)
		labels := []string{"Электронная почта", "Пароль", "Имя", "Фамилия", "Телефон"}
		ids := []string{"left", "top", "inside"}
		values := []*rx.State[string]{rx.New(""), rx.New(""), rx.New(""), rx.New(""), rx.New("")}
		var fields [5]*g.TextView
		var canvases [5]*g.CanvasView
		input := func(tab, i int) g.Option {
			opts := []g.Option{g.ID(fmt.Sprintf("%s-%d", ids[tab], i)), g.AccessibleLabel(labels[i]), g.Bind(values[i])}
			if i == 1 {
				opts = append(opts, g.Password())
			}
			if tab == 2 {
				opts = append(opts, g.NoBorder(), g.Hint(labels[i]), g.Ref(&fields[i]))
			} else {
				opts = append(opts, g.Border(), g.GrowX())
			}
			if tab != 2 && i >= 2 {
				opts = append(opts, g.BindVisible(registration))
			}
			return g.Text(opts...)
		}
		left := []g.Option{g.GrowX()}
		top := []g.Option{g.GrowX(), g.Gap(g.Spacing.MD)}
		inside := []g.Option{g.Gap(g.Spacing.MD)}
		for i, label := range labels {
			idx := i
			labelOpts := []g.Option{}
			groupOpts := []g.Option{g.GrowX()}
			canvasOpts := []g.Option{g.Border(), g.GrowX(), g.Size(340, 52), g.Ref(&canvases[i])}
			if i >= 2 {
				labelOpts = append(labelOpts, g.BindVisible(registration))
				groupOpts = append(groupOpts, g.BindVisible(registration))
				canvasOpts = append(canvasOpts, g.BindVisible(registration))
			}
			left = append(left, g.Field(label, input(0, i), labelOpts...))
			top = append(top, g.VBox(append(groupOpts, g.Label(label), input(1, i))...))
			inside = append(inside, g.Canvas(func(gc *g.GC) {
				if fields[idx] == nil {
					return
				}
				width, height := canvases[idx].Size()
				gc.Unwrap().SetBackground(fields[idx].Unwrap().GetBackground())
				gc.FillRect(0, 0, width, height)
				if fields[idx].Text() != "" {
					gc.SetFont(g.Type.Caption)
					gc.Unwrap().SetForeground(fields[idx].Unwrap().GetForeground())
					gc.Unwrap().DrawTextStringXYIsTransparent(label, 12, 4, true)
				}
			}, canvasOpts...))
		}
		ready := rx.Compute(func() bool {
			if values[0].Get() == "" || values[1].Get() == "" {
				return false
			}
			if mode.Get() == 0 {
				return true
			}
			return values[2].Get() != "" && values[3].Get() != "" && values[4].Get() != "" && terms.Get()
		})
		title := rx.Compute(func() string {
			if mode.Get() == 1 {
				return "Зарегистрироваться"
			}
			return "Войти"
		})
		resize := func() {
			app.Flush()
			width := int(w.Unwrap().GetSize().X)
			size := w.Unwrap().ComputeSize(int32(width), -1)
			w.SetSize(width, int(size.Y))
			if mode.Get() == 1 {
				w.SetTitle("Регистрация")
			} else {
				w.SetTitle("Вход")
			}
		}
		w.Add(g.VBox(g.Grow(), g.Gap(16),
			g.Segmented([]g.Segment{{Text: "Вход"}, {Text: "Регистрация"}}, g.Ref(&selector), g.Bind(mode)),
			g.Tabs(g.ID("tabs"), g.Grow(),
				g.Tab("Слева", g.Fields(left...)),
				g.Tab("Сверху", g.VBox(top...)),
				g.Tab("Внутри", inside...)),
			g.VBox(g.GrowX(), g.BindVisible(registration),
				g.Button("Принимаю условия", g.ID("terms"), g.Check(), g.Bind(terms)),
				g.Button("Получать новости", g.ID("news"), g.Check(), g.Bind(news))),
			g.HBox(g.GrowX(), g.Spacer(g.GrowX()),
				g.Button("Отмена", g.OnClick(func() { w.Close() })),
				g.Button("Войти", g.ID("login"), g.Primary(), g.BindText(title), g.BindEnabled(ready), g.OnClick(func() { w.Close() })))))
		for i := range canvases {
			idx := i
			canvases[i].AddChild(input(2, i))
			layout := func() {
				width, _ := canvases[idx].Size()
				y := 16
				if fields[idx].Text() != "" {
					y = 25
				}
				canvases[idx].SetChildBounds(fields[idx], 12, y, width-24, 22)
				canvases[idx].Redraw()
			}
			canvases[i].OnResize(func(int, int) { layout() })
			g.Watch(canvases[i], values[i], func(string) { layout() })
			canvases[i].OnMouseDown(func(g.Mouse) { fields[idx].Focus() })
		}
		g.Watch(selector, mode, func(int) { app.Async(resize) })
		w.SetSize(480, 1)
		resize()
		w.Show()
	}); err != nil {
		log.Fatal(err)
	}
}
