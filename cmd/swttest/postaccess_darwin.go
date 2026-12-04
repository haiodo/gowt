package main

import "github.com/ebitengine/purego"

// canPostEvents reports whether the system lets this process post synthetic events
// (CGPreflightPostEventAccess): without the Accessibility permission Display.Post reports success,
// but the posted events never reach the widget. A system without the symbol counts as no permission.
func canPostEvents() bool {
	sym, err := purego.Dlsym(purego.RTLD_DEFAULT, "CGPreflightPostEventAccess")
	if err != nil {
		return false
	}
	var allowed func() bool
	purego.RegisterFunc(&allowed, sym)
	return allowed()
}
