//go:build gowtqa && windows

package qa

import (
	"syscall"
	"unsafe"
)

// handleCount is GetProcessHandleCount of kernel32, loaded on the first call: an app that no test
// measures never pays for it.
var handleCount = syscall.NewLazyDLL("kernel32.dll").NewProc("GetProcessHandleCount")

// native counts the handles of the process. Windows has no phys_footprint to report, so that figure
// stays absent.
func native() (footprint *uint64, handles *int) {
	proc, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, nil
	}
	var n uint32
	if r, _, _ := handleCount.Call(uintptr(proc), uintptr(unsafe.Pointer(&n))); r == 0 {
		return nil, nil
	}
	v := int(n)
	return nil, &v
}
