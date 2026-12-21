package swt

import "github.com/haiodo/gowt/internal/win32"

func (this *Label) defaultForeground_() int32 {
	if this.display.DarkContent() && !this.display.GetHighContrast() {
		background := this.findBackgroundControl_()
		if background != nil && background.backgroundImage == nil {
			color := background.GetBackgroundPixel()
			// Below this luminance white has more contrast than black.
			if win32.PrefersLightText(uint8(color), uint8(color>>8), uint8(color>>16)) {
				return 0xffffff
			}
		}
	}
	return this.Control.defaultForeground_()
}
