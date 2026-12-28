package look

import "github.com/haiodo/gowt"

const glassTintKey = "gowt.look.glassTint"

// SetGlassTint tints the glass of c so the content under it shows through less: macOS 26 sets the
// NSGlassEffectView tintColor, older macOS a denser material; the tint survives a glass reinstall.
// For the content pane of a window with a widget toolbar, the tint fades down its central row.
func SetGlassTint(c Container, tint gowt.RGBA) {
	comp := c.AsComposite()
	setGlassTint(comp, tint)
	s := comp.GetShell()
	h := headersOf(s)
	if h != nil && h.content != nil && comp == h.Content.Unwrap() {
		for _, paint := range h.content.tint {
			paint.c.Redraw()
		}
	}
	if b := bars[s]; b != nil && (b.content == &comp.Control || h != nil && h.content != nil && comp == h.Content.Unwrap()) {
		b.updateTint()
	}
}
