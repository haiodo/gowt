//go:build !darwin

package look_test

import "github.com/haiodo/gowt"

func inspectorEdgeLineVisible(*gowt.Panel) (visible, ok bool) { return false, false }
