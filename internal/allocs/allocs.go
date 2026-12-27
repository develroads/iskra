// Package allocs counts a test's allocations, one in as many calls as the test makes too. testing.AllocsPerRun gives a mean without its
// fraction: one allocation in each 1,000 of 1,001 calls and more is 0 there.
package allocs

import (
	"runtime"
	"runtime/debug"
	"testing"
)

// rounds is how often In counts at most before it takes an allocation for one that never ends.
const rounds = 30

// Frames is how many frames a test of one counts together: an allocation once in 1,500 of them is found, one much rarer may not be.
const Frames = 2000

// In is how many allocations runs calls of f make together, after as many to warm up: the least of up to 30 such rounds, the first with
// none being the last. So what f does at least once in runs calls is found, and what is rarer may not be.
//
// Rounds with one or two are the runtime's, and end. It counts the whole process's allocations: Go's garbage collector makes some for itself,
// so it rests meanwhile, and what is made anew only because the collector took it is not seen here. An assertion to an interface
// type has a cache of the types it met, made larger by chance, about once in 1,000 times that it lacks one: up to once for each such
// line and type, over many rounds.
func In(runs int, f func()) int {
	runtime.GC() // one under way is ended
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	round := func() {
		for range runs {
			f()
		}
	}
	least := int(testing.AllocsPerRun(1, round))
	for i := 1; i < rounds && least > 0; i++ {
		least = min(least, int(testing.AllocsPerRun(1, round)))
	}
	return least
}
