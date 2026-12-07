//go:build gowtqa

package qa

import "runtime"

// readMem takes the figures the "memory" command answers with, after any collection the command asked
// for: the Go heap and the goroutines, then what native reads on this platform.
func readMem() Mem {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	m := Mem{
		Alloc:      ms.Alloc,
		HeapAlloc:  ms.HeapAlloc,
		HeapInuse:  ms.HeapInuse,
		Sys:        ms.Sys,
		NumGC:      ms.NumGC,
		Goroutines: runtime.NumGoroutine(),
	}
	m.PhysFootprint, m.Handles = native()
	return m
}
