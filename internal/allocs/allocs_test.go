package allocs

import (
	"runtime/debug"
	"testing"
)

var sink *[64]byte

// TestIn: one allocation in 1,000 calls is none to testing.AllocsPerRun, and one here.
func TestIn(t *testing.T) {
	n := 0
	rare := func() {
		if n++; n%1000 == 0 {
			sink = new([64]byte)
		}
	}
	if got := testing.AllocsPerRun(1000, rare); got != 0 {
		t.Errorf("AllocsPerRun counts %v now: this package may go", got)
	}
	if got := In(1000, rare); got != 1 {
		t.Errorf("%d allocations, not 1", got)
	}
	if got := In(1000, func() { n++ }); got != 0 {
		t.Errorf("%d allocations where there are none", got)
	}
	grown := make([]int, 0, 1)
	if got := In(100, func() {
		if len(grown) < 100 {
			grown = append(grown, 1)
		}
	}); got != 0 {
		t.Errorf("%d allocations of a buffer that has its size", got)
	}
	n = 0
	if got := In(1, func() { n++; sink = new([64]byte) }); got != 1 || n > 2*rounds || n > 100 {
		t.Errorf("%d allocations after %d calls of what always makes one", got, n)
	}
	was := debug.SetGCPercent(77)
	defer debug.SetGCPercent(was)
	In(3, func() {
		if at := debug.SetGCPercent(-1); at != -1 {
			t.Errorf("the collector may run while In counts: GOGC=%d", at)
		}
	})
	if at := debug.SetGCPercent(77); at != 77 {
		t.Errorf("the collector is left at GOGC=%d, not 77", at)
	}
}
