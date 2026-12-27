package ui

import "testing"

// TestTick: a board that runs draws each of the spinner's frames once: none skipped, none twice.
func TestTick(t *testing.T) {
	now := int64(1_000_000_123)
	last := now / spinNS
	for i := 0; i < 1000; i++ {
		now += int64(tick(now)) + int64(i%7)*1e6 // the timer up to 6 ms late
		if f := now / spinNS; f != last+1 {
			t.Fatalf("tick %d: the spinner's frame %d after %d", i, f, last)
		} else {
			last = f
		}
	}
}
