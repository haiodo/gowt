//go:build !darwin

package look

func syncNativeToolbarHeaders(*toolbarHeaders)   {}
func installNativeToolbarTint(*toolbarHeaders)   {}
func restoreNativeToolbarHeader(*toolbarHeaders) {}
