package ui_test

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

// TestToastShowFor: a message takes the place of the one about the same thing, and of no other.
func TestToastShowFor(t *testing.T) {
	to := &ui.Toast{W: numbered(3)}
	s := testkit.Full(to, 60, 12)
	s.Now = 1
	to.ShowFor("a", ui.Running, "a begins")
	to.ShowFor("b", ui.Running, "b begins")
	has(t, s, "a begins", "b begins")
	s.Now += 3e9
	to.ShowFor("a", ui.Done, "a ended")
	if has(t, s, "a ended", "b begins"); strings.Contains(s.Text(), "a begins") {
		t.Errorf("both:\n%s", s.Text())
	}
	s.Now += 2e9 // the others' time is over, the new one's is not
	if has(t, s, "a ended"); strings.Contains(s.Text(), "b begins") {
		t.Errorf("it had the old one's time:\n%s", s.Text())
	}
	to.ShowFor("", ui.Done, "first")
	to.ShowFor("", ui.Done, "second")
	has(t, s, "first", "second")
}
