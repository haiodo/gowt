//go:build !darwin && !windows && !linux

package look

import "github.com/haiodo/gowt/swt"

func setBackdrop(*swt.Shell, Backdrop) {}

func setRoundedCorners(*swt.Shell, bool) {}

func topInset(*swt.Shell) int { return 0 }

func setTitleVisible(*swt.Shell, bool) {}

func classic() {}

func setFullSizeContent(*swt.Shell, bool) {}

func panesOverlayLayer(*swt.Shell, bool) {}

func setGlass(*swt.Composite, bool) {}

func setGlassRadius(*swt.Composite, float64) {}

func setMaterial(*swt.Composite, bool) {}

func glassButton(*swt.Control) {}

func setGlassBorder(*swt.Control, bool) {}

func setGlassFocusRing(*swt.Control, bool) {}

func setDarkContent(*swt.Display, bool) {}

func setToolbar(*swt.Shell, []ToolbarItem) bool { return false }

func toolbarItemWidth(*swt.Shell, string) int { return 0 }

func setToolbarTrailingInset(*swt.Shell, int) {}

func setGlassGroup(*swt.Composite, float64) {}

func sidebarInset() int32 { return 0 }

func cardTop() int32 { return 0 }

// paneHeaderRows is false: there is no fallback bar to put in a pane header.
func paneHeaderRows() bool { return false }

func panesOverlayAvailable() bool { return false }

func setPaneCard(*swt.Composite, bool) {}

func stylePaneHeader(*swt.Composite, *swt.Composite) {}

func raisePaneHeader(*swt.Composite) {}

func sidebarPadding() int32 { return 0 }

func setSidebarChrome(*swt.Shell, *swt.Composite, *swt.Control) {}

func syncSidebar(*swt.Shell, *swt.Composite, [4]int32, bool) {}

func inspectorInset() int32 { return 0 }

func syncInspector(*swt.Composite, [4]int32, bool) {}

// sidebarDivider leaves a gap for the sash: an SWT sash here paints its own background and would cover
// the content edge.
func sidebarDivider() int32 { return 4 }

// startUnfocused does nothing: SWT keeps its choice, the first control.
func startUnfocused(*swt.Shell) {}

func sidebarFullHeightAvailable() bool { return false }

func inspectorFullHeightAvailable() bool { return false }

func bottomPanelFloatingAvailable() bool { return false }

func contentFullHeightAvailable() bool { return false }

func fullHeightSidebar(*swt.Shell, *swt.Composite, bool) {}

func fullHeightInspector(*swt.Shell, *swt.Composite, bool) {}

func syncSidebarScrollUnderToolbar(*swt.Composite, bool) {}
