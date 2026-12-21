package gowt

import "testing"

func TestTabsDarkBackgroundAndSelection(t *testing.T) {
	skipped := false
	guiRun(t, func(app *App, _ *Window) {
		app.SetAppearance(AppearanceDark)
		if app.display.GetHighContrast() {
			skipped = true
			return
		}
		if !app.display.DarkContent() {
			t.Error("dark content unavailable")
			return
		}
		w := app.Window("tabs")
		defer w.Close()
		var tabs *TabsView
		var page *Panel
		w.Add(Tabs(Ref(&tabs), Tab("one"), Tab("two", Ref(&page))))
		tabs.Select(1)
		if got := tabs.Index(); got != 1 {
			t.Errorf("selection: %d", got)
		}
		if got := rgbOf(page.control().GetBackground().GetRGB()); got != (RGB{32, 32, 32}) {
			t.Errorf("page background: %v", got)
		}
		tabs.SetBackground(RGB{240, 240, 240})
		tabs.SetForeground(RGB{7, 8, 9})
		if got := rgbOf(tabs.control().GetBackground().GetRGB()); got != (RGB{240, 240, 240}) {
			t.Errorf("explicit background: %v", got)
		}
		if got := rgbOf(tabs.control().GetForeground().GetRGB()); got != (RGB{7, 8, 9}) {
			t.Errorf("explicit foreground: %v", got)
		}
	})
	if skipped {
		t.Skip("high contrast enabled")
	}
}
