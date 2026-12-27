package ui

import "testing"

// TestOvers: a line that waits has not ended, so nothing is told of it.
func TestOvers(t *testing.T) {
	m := NewMulti()
	a, b := m.Spin("a", 0, 0), m.Spin("b", 0, 0)
	p := m.Bar("c", 10, Count, 0, 0)
	m.End(a, Waiting, "", 1)
	if n := m.overs(); n != 0 {
		t.Errorf("%d have ended, of one that waits and two that run", n)
	}
	m.Finish(p, Waiting, "", 1)
	m.End(b, Done, "", 1)
	if n := m.overs(); n != 1 || m.animated() {
		t.Errorf("%d have ended, of one that is done; animated: %v", n, m.animated())
	}
}
