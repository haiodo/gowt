//go:build !darwin

package look_test

// paneCardGap is the gap between a pane and the window edges in pixels: the card inset of look on
// Windows and Linux.
func paneCardGap() int32 { return 7 }
