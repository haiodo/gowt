package look_test

import (
	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/cocoa"
)

func inspectorEdgeLineVisible(insp *gowt.Panel) (visible, ok bool) {
	return cocoa.EdgeLineVisible(insp.Unwrap().View)
}
