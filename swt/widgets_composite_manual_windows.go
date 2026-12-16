//go:build windows

package swt

// InheritBackground lets a composite created with H_SCROLL or V_SCROLL take its parent's background
// like a plain composite: createHandle_ skips WidgetTHEME_BACKGROUND for those style bits.
func (this *Composite) InheritBackground() {
	this.state |= WidgetTHEME_BACKGROUND
	this.updateBackgroundMode_()
}
