package main

import (
	"fmt"
	"time"
)

// budget is one cycle of the loop as the user feels it: the moment the loop noticed the change, the
// moment the new build was there, and the moment its window answered. The segments do not overlap,
// so Total, Build and Start add up.
type budget struct {
	change time.Time
	built  time.Time
	ready  time.Time
}

// Total is the time from the noticed change to the new window.
func (b budget) Total() time.Duration { return b.ready.Sub(b.change) }

// Build is the share of it the compiler took, from the noticed change to the new binary.
func (b budget) Build() time.Duration { return b.built.Sub(b.change) }

// Start is the rest: the snapshot, the quit, the start and the ping of the new build.
func (b budget) Start() time.Duration { return b.ready.Sub(b.built) }

// line is the one line a cycle prints: how long the change took to become a window, with the build
// and the stop and start apart.
func (b budget) line() string {
	return fmt.Sprintf("change -> window ready %d ms (build %d ms, stop and start %d ms)",
		b.Total().Milliseconds(), b.Build().Milliseconds(), b.Start().Milliseconds())
}

// startLine is the line of the first build and start, which follows no change: from the build to the
// window.
func (b budget) startLine() string {
	return fmt.Sprintf("first start: window ready %d ms (build %d ms)",
		b.Total().Milliseconds(), b.Build().Milliseconds())
}

// buildFailed is the line that follows the compiler's output: how long the build took and what still
// runs.
func (b budget) buildFailed(running bool) string {
	tail := "nothing is running until a change builds"
	if running {
		tail = "the app keeps running"
	}
	return fmt.Sprintf("gowt-dev: build failed in %d ms; %s", b.Build().Milliseconds(), tail)
}
