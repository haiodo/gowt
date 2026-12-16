package gowt

import (
	"math"
	"testing"
	"time"
)

func TestTimerMillis(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want int32
	}{
		{0, 0},
		{1500 * time.Millisecond, 1500},
		{24 * time.Hour, int32((24 * time.Hour).Milliseconds())},
		{25 * 24 * time.Hour, math.MaxInt32},
		{time.Duration(math.MaxInt64), math.MaxInt32},
	} {
		if got := timerMillis(c.d); got != c.want {
			t.Errorf("timerMillis(%v) = %d, want %d", c.d, got, c.want)
		}
	}
}
