//go:build gowtqa && linux

package qa

import "os"

// native counts the open descriptors of the process, the entries of /proc/self/fd. Linux has no
// phys_footprint to report, so that figure stays absent.
func native() (footprint *uint64, handles *int) {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil, nil
	}
	n := len(entries) - 1 // the directory itself is one of them while it is being read
	if n < 0 {
		n = 0
	}
	return nil, &n
}
