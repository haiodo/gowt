package gowt

import (
	"github.com/haiodo/gowt/swt"
	"testing"
)

func TestHintDarkBackground(t *testing.T) {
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
		w := app.Window("hint")
		defer w.Close()
		var text *TextView
		w.Add(Text(NoBorder(), Hint("first"), Ref(&text)))
		if got := rgbOf(hintColor(text.t).GetRGB()); got != (RGB{182, 182, 182}) {
			t.Errorf("dark hint: %v", got)
		}
		text.SetHint("")
		if got := text.t.GetMessage(); got != "" {
			t.Errorf("cleared hint: %q", got)
		}
		text.SetHint("second")
		if got := text.t.GetMessage(); got != "second" {
			t.Errorf("hint: %q", got)
		}
		text.SetForeground(RGB{220, 220, 220})
		if got := rgbOf(hintColor(text.t).GetRGB()); got != (RGB{159, 159, 159}) {
			t.Errorf("custom foreground hint: %v", got)
		}
		text.SetBackground(RGB{240, 240, 240})
		want := rgbOf(app.display.GetSystemColor(swt.COLOR_WIDGET_DISABLED_FOREGROUND).GetRGB())
		if got := rgbOf(hintColor(text.t).GetRGB()); got != want {
			t.Errorf("light background hint: %v, want %v", got, want)
		}
	})
	if skipped {
		t.Skip("high contrast enabled")
	}
}
