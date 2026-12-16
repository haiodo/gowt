//go:build windows

package gowt

import "testing"

func TestScrollContentBackground(t *testing.T) {
	guiRun(t, func(app *App, w *Window) {
		parent, own := RGB{R: 10, G: 20, B: 30}, RGB{R: 40, G: 50, B: 60}
		var inherited, explicit *ScrollView
		w.Add(VBox(Background(parent),
			Scroll(Ref(&inherited), Label("inherited")),
			Scroll(Ref(&explicit), Background(own), Label("explicit")),
		))
		for _, tc := range []struct {
			name string
			s    *ScrollView
			want RGB
		}{
			{"inherited", inherited, parent},
			{"explicit", explicit, own},
		} {
			c := tc.s.s.GetContent()
			got := c.GetBackground().GetRGB()
			rgb := RGB{R: uint8(got.Red), G: uint8(got.Green), B: uint8(got.Blue)}
			if rgb != tc.want {
				t.Errorf("%s content background %v, want %v", tc.name, rgb, tc.want)
			}
		}
	})
}
