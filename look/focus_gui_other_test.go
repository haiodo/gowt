//go:build !darwin

package look_test

import "github.com/haiodo/gowt/swt"

func nativeFocusReady(*swt.Shell) (bool, string) {
	return true, ""
}
