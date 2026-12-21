package gowt

import (
	"testing"

	"github.com/haiodo/gowt/internal/fluent"
)

func TestCTabsDarkTextColors(t *testing.T) {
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
		tabs := put[*CTabsView](darkWindow, CTabs(Tab("one"), Tab("two")))
		r := &tabRenderer{f: tabs.Unwrap()}
		p := r.palette()
		if p.fg != (RGB{255, 255, 255}) || p.dim != mixRGB(p.strip, p.fg, 0.75) {
			t.Errorf("dark text colors: foreground %v, secondary %v", p.fg, p.dim)
		}
		tabs.SetForeground(RGB{7, 8, 9})
		if got := r.palette().fg; got != (RGB{7, 8, 9}) {
			t.Errorf("explicit foreground: %v", got)
		}
		tabs.SetForeground(nil)
		darkWindow.SetBackground(RGB{144, 144, 144})
		if got := r.palette().fg; got != rgbOf(tabs.Unwrap().GetForeground().GetRGB()) {
			t.Errorf("inherited light background: foreground %v", got)
		}
		app.SetAppearance(AppearanceLight)
		lightWindow := app.Window("light")
		defer lightWindow.Close()
		lightTabs := put[*CTabsView](lightWindow, CTabs(Tab("one")))
		p = (&tabRenderer{f: lightTabs.Unwrap()}).palette()
		if p.dim != secondaryText() {
			t.Errorf("light secondary: %v", p.dim)
		}
	})
	if highContrast {
		t.Skip("high contrast enabled")
	}
}

func TestNoBorderDarkColors(t *testing.T) {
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
		plain := put[*TextView](darkWindow, Text(NoBorder()))
		pal := fluent.Current(app.display)
		if got := bg(&plain.t.Control); got != (RGB{pal.Fill.R, pal.Fill.G, pal.Fill.B}) {
			t.Errorf("dark background: %v", got)
		}
		if got := fg(&plain.t.Control); got != (RGB{pal.Text.R, pal.Text.G, pal.Text.B}) {
			t.Errorf("dark foreground: %v", got)
		}
		custom := put[*TextView](darkWindow, Text(NoBorder(), Background(RGB{1, 2, 3}), Foreground(RGB{4, 5, 6})))
		if got := bg(&custom.t.Control); got != (RGB{1, 2, 3}) {
			t.Errorf("custom background: %v", got)
		}
		if got := fg(&custom.t.Control); got != (RGB{4, 5, 6}) {
			t.Errorf("custom foreground: %v", got)
		}
	})
	if highContrast {
		t.Skip("high contrast enabled")
	}
}
