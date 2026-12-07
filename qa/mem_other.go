//go:build gowtqa && !darwin && !linux && !windows

package qa

// native reports neither figure on a platform without a footprint and a handle count, so both stay
// absent from the answer.
func native() (footprint *uint64, handles *int) { return nil, nil }
