package ui_test

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

// TestViewportWrap: lines are broken at words, nothing is lost or cut, and the place stays when the width changes.
func TestViewportWrap(t *testing.T) {
	v := &ui.Viewport{Wrap: true, NoFoot: true}
	v.SetText("one two three\n\nfour abcdefghijkl five\n中文中文 x\nend")
	s := testkit.Full(v, 9, 12)
	if got, want := s.Text(), "one two\nthree\n\nfour\nabcdefghi\njkl five\n中文中文\nx\nend\n\n\n\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if _, h := v.Height(9); h != 9 {
		t.Errorf("%d rows high", h)
	}
	if v.Keys(nil) != nil || v.Event(key('l')) != ui.Ignored {
		t.Error("keys, and all is in view")
	}
	s.Rows = 3
	for range 5 {
		s.Key('j')
	}
	if !strings.HasPrefix(s.Text(), "jkl five\n") {
		t.Fatalf("%q", s.Text())
	}
	for _, w := range []int{30, 4, 13, 1, 9} {
		s.Cols = w
		s.Text()
	}
	if !strings.HasPrefix(s.Text(), "jkl five\n") {
		t.Errorf("after five widths: %q", s.Text())
	}
	s.Cols = 30
	if !strings.HasPrefix(s.Text(), "four abcdefghijkl five\n") {
		t.Errorf("wide: %q", s.Text())
	}
	s.Cols = 9
	s.Text()
	v.SetText("other words of the same\nplace")
	if got := v.Keys(nil); len(got) == 0 || !strings.HasPrefix(s.Text(), "words of\nthe same\nplace\n") {
		t.Errorf("another text: %d keys, %q", len(got), s.Text())
	}
	v.SetText("zero\n\nfour abcdefghijkl five")
	s.Rows = 1
	s.Key('g')
	s.Key('j')
	s.Key('j')
	v.Wrap = false
	if got := s.Text(); !strings.HasPrefix(got, "four abc") {
		t.Errorf("no longer broken: %q", got)
	}
	v.Wrap = true // and broken again: the place is that line's
	if got := s.Text(); got != "four\n" {
		t.Errorf("broken again: %q", got)
	}
	if n := allocs.In(allocs.Frames, s.Frames()); n != 0 {
		t.Errorf("%v allocs", n)
	}
	new(ui.Viewport).Height(3)
	empty := &ui.Viewport{Wrap: true}
	testkit.Full(empty, 5, 3).Key('j')
	empty.SetText("")
	testkit.Full(empty, 5, 3).Key('j')
}
