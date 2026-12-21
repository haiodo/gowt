package gowt

import (
	"testing"

	"github.com/haiodo/gowt/swt"
)

func TestLabelDarkBackgroundForeground(t *testing.T) {
	highContrast := false
	guiRun(t, func(app *App, w *Window) {
		app.SetAppearance(AppearanceDark)
		if app.display.GetHighContrast() {
			highContrast = true
			return
		}
		if !app.display.DarkContent() {
			t.Error("dark content unavailable")
			return
		}
		darkWindow := app.Window("dark")
		defer darkWindow.Close()
		box := put[*Panel](darkWindow, VBox())
		label := put[*LabelView](box, Label("label"))
		if got := fg(label.ctl); got != (RGB{255, 255, 255}) {
			t.Errorf("dark background: foreground %v", got)
		}
		label.SetForeground(RGB{7, 8, 9})
		if got := fg(label.ctl); got != (RGB{7, 8, 9}) {
			t.Errorf("explicit foreground: %v", got)
		}
		label.SetForeground(nil)
		if got := fg(label.ctl); got != (RGB{255, 255, 255}) {
			t.Errorf("reset foreground: %v", got)
		}
		label.SetBackground(RGB{0, 200, 0})
		want := rgbOf(app.display.GetSystemColor(swt.COLOR_WIDGET_FOREGROUND).GetRGB())
		if got := fg(label.ctl); got != want {
			t.Errorf("green background: foreground %v, system %v", got, want)
		}
		app.SetAppearance(AppearanceLight)
		label.SetBackground(RGB{32, 32, 32})
		if got := fg(label.ctl); got != want {
			t.Errorf("light appearance: foreground %v, system %v", got, want)
		}
		app.SetAppearance(AppearanceDark)
		label.SetBackground(RGB{240, 240, 240})
		if got := fg(label.ctl); got != want {
			t.Errorf("light background: foreground %v, system %v", got, want)
		}
	})
	if highContrast {
		t.Skip("high contrast enabled")
	}
}
