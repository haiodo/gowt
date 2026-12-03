//go:build !gowtsnap

package gowt

func (a *App) armSnap(path string, errp *error) func() { return func() {} }
