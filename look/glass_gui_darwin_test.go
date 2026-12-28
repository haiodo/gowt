package look_test

import (
	"os"
	"testing"
	"time"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/cocoa"
	"github.com/haiodo/gowt/look"
)

// alphaAt draws v without the views behind it and returns the alpha at x, y from its top left.
func alphaAt(v *cocoa.NSView, x, y float64) float64 {
	b := v.Bounds()
	rep := v.BitmapImageRepForCachingDisplayInRect(b)
	v.CacheDisplayInRect(b, rep)
	return cocoa.NewNSColorOverload1(cocoa.Msg(rep.Id, "colorAtX:y:", int64(x*float64(rep.PixelsWide())/b.Width), int64(y*float64(rep.PixelsHigh())/b.Height))).AlphaComponent()
}

// Nothing in a SetGlass panel paints a background: Scroll, StyledText, a Label added later. Painting the
// StyledText and adding a Split pane (a new sash) after SetGlass must not hit a disposed background Color.
func TestGlassContentClear(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var scroll *gowt.ScrollView
	var split *gowt.SplitView
	var errs []error
	var text *gowt.StyledTextView
	var late *gowt.LabelView
	var labelAlpha, lateAlpha, textBgAlpha int32
	var scrollPix, textPix float64
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			app.OnError(func(e error) { errs = append(errs, e) })
			w := app.Window("glass")
			w.SetSize(400, 300)
			var glass *gowt.Panel
			var label *gowt.LabelView
			w.Add(gowt.VBox(gowt.Ref(&glass), gowt.Grow(), gowt.Padding(12),
				gowt.Scroll(gowt.Grow(), gowt.Ref(&scroll),
					gowt.Label("label", gowt.Ref(&label)),
					gowt.StyledText(gowt.ReadOnly(), gowt.Wrap(), gowt.GrowX(), gowt.Size(0, 80), gowt.Ref(&text),
						gowt.Init(func(t *gowt.StyledTextView) { t.SetText("styled") }))),
				gowt.Split(gowt.GrowX(), gowt.Size(0, 40), gowt.Ref(&split), gowt.Label("a"), gowt.Label("b"))))
			look.SetGlass(glass, true)
			w.Show()
			app.After(100*time.Millisecond, func() {
				scroll.Add(gowt.Label("late", gowt.Ref(&late)))
				split.Add(gowt.Label("c"))
				app.After(200*time.Millisecond, func() {
					labelAlpha = label.Unwrap().GetBackground().GetAlpha()
					lateAlpha = late.Unwrap().GetBackground().GetAlpha()
					textBgAlpha = text.Unwrap().GetBackground().GetAlpha()
					sv := scroll.Unwrap().View
					scrollPix = alphaAt(sv, sv.Bounds().Width-4, sv.Bounds().Height-4)
					tv := text.Unwrap().View
					textPix = alphaAt(tv, tv.Bounds().Width-4, tv.Bounds().Height-4)
					w.Close()
				})
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range errs {
		t.Errorf("OnError: %v", e)
	}
	for name, a := range map[string]int32{"label": labelAlpha, "label added later": lateAlpha, "StyledText": textBgAlpha} {
		if a != 0 {
			t.Errorf("%s background alpha %d, want 0", name, a)
		}
	}
	if scrollPix > 0.01 {
		t.Errorf("Scroll paints alpha %.2f below its content, want 0", scrollPix)
	}
	if textPix > 0.01 {
		t.Errorf("StyledText paints alpha %.2f past its text, want 0", textPix)
	}
}

func TestPaneKeepsLateChildrenClearAfterGlassOff(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	var pane, plain *gowt.Panel
	var paneLate, plainLate, colored *gowt.Panel
	var paneAlpha, plainAlpha, coloredAlpha int32
	var coloredRGB gowt.RGB
	var err error
	onMain(func() {
		err = gowt.Run(func(app *gowt.App) {
			w := app.Window("pane background")
			w.SetSize(600, 400)
			var content *gowt.Panel
			w.Add(gowt.VBox(gowt.Ref(&content), gowt.Grow(),
				gowt.VBox(gowt.Ref(&plain), gowt.GrowX())),
				gowt.VBox(gowt.Ref(&pane), gowt.Grow()))
			look.SetInspector(w, content, pane, 220)
			look.SetGlass(plain, true)
			w.Show()
			app.After(100*time.Millisecond, func() {
				look.SetGlass(pane, false)
				look.SetGlass(plain, false)
				pane.Add(gowt.HBox(gowt.Ref(&paneLate), gowt.GrowX(), gowt.Label("late")))
				pane.Add(gowt.HBox(gowt.Ref(&colored), gowt.GrowX(), gowt.Background(gowt.RGB{R: 10, G: 20, B: 30})))
				plain.Add(gowt.HBox(gowt.Ref(&plainLate), gowt.GrowX(), gowt.Label("late")))
				app.After(200*time.Millisecond, func() {
					paneAlpha = paneLate.Unwrap().GetBackground().GetAlpha()
					plainAlpha = plainLate.Unwrap().GetBackground().GetAlpha()
					bg := colored.Unwrap().GetBackground()
					coloredAlpha = bg.GetAlpha()
					coloredRGB = gowt.RGB{R: uint8(bg.GetRed()), G: uint8(bg.GetGreen()), B: uint8(bg.GetBlue())}
					w.Close()
				})
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if paneAlpha != 0 {
		t.Errorf("pane late child alpha = %d, want 0", paneAlpha)
	}
	if plainAlpha != 255 {
		t.Errorf("ordinary panel late child alpha = %d, want 255", plainAlpha)
	}
	if coloredAlpha != 255 || coloredRGB != (gowt.RGB{R: 10, G: 20, B: 30}) {
		t.Errorf("explicit background = %+v alpha %d", coloredRGB, coloredAlpha)
	}
}
