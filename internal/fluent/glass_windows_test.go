package fluent

import (
	"os"
	"runtime"
	"testing"

	"github.com/haiodo/gowt/swt"
)

// Disposing a window that used Glass removes the focus filters; the event table compares listeners, so
// a func-typed listener panicked there.
func TestGlassDisposeRemovesFilters(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := swt.NewDisplay()
	defer d.Dispose()
	sh := swt.NewShellDisplay(d)
	c := swt.NewCompositeParentStyle(sh, 0)
	swt.NewButton(c, swt.PUSH)
	swt.NewLabel(c, 0)
	Glass(c, true)
	sh.Dispose()
	if !c.IsDisposed() {
		t.Fatal("composite not disposed")
	}
}

// A Text adopted by the glass takes the fill of the palette Glass ran under; a theme switch has to
// give it the new one, or a field of a dark window stays white.
func TestGlassFollowsTheme(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rgb := func(c *swt.Color) RGB { r := c.GetRGB(); return RGB{uint8(r.Red), uint8(r.Green), uint8(r.Blue)} }
	d := swt.NewDisplay()
	defer d.Dispose()
	sh := swt.NewShellDisplay(d)
	c := swt.NewCompositeParentStyle(sh, 0)
	field := swt.NewText(c, swt.NONE)
	d.ForceColorScheme(2) // light, the path App.SetAppearance takes
	Glass(c, true)
	light := rgb(field.GetBackground())
	d.ForceColorScheme(1)
	d.SendEvent(swt.Settings, swt.NewEvent())
	got, want := rgb(field.GetBackground()), Current(d).Fill
	if got != want {
		t.Errorf("field %v after the theme switch, want the dark fill %v", got, want)
	}
	if got == light {
		t.Errorf("field kept %v across the theme switch", light)
	}
	if !Current(d).Dark {
		t.Fatal("the palette did not switch to dark")
	}
}
