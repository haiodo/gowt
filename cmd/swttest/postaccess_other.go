//go:build !darwin

package main

// canPostEvents is always true outside macOS, where posting synthetic events needs no permission.
func canPostEvents() bool { return true }
