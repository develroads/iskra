package ui

import (
	"testing"
	"unsafe"

	"github.com/develroads/iskra/term"
)

// TestChooseAgain: a question opened again has what was marked, no filter, and may be answered anew; one with nothing
// to choose needs no asking (Ask and Line begin with Open).
func TestChooseAgain(t *testing.T) {
	o := []Option{{Name: "a"}, {Name: "b"}, {Name: "c", Off: true}}
	s := &Select{Options: o}
	m := &MultiSelect{Options: o}
	for range 2 {
		for _, w := range []Widget{s, m} {
			if done, err := w.(Opener).Open(); done || err != nil {
				t.Fatal(done, err)
			}
		}
	}
	for _, k := range []term.Key{'/', 'b', term.KeyEnter} {
		s.Event(key(k))
	}
	for _, k := range []term.Key{term.KeyDown, ' ', '/', 'a', term.KeyEnter, term.KeyEnter} {
		m.Event(key(k))
	}
	if s.Chosen() != 1 || len(m.Chosen()) != 1 {
		t.Fatal(s.Chosen(), m.Chosen())
	}
	s.Open()
	m.Open()
	if s.Chosen() != -1 || m.Chosen() != nil || s.list.filtered() || m.list.filtered() || len(s.list.shown) != 3 {
		t.Error("not open again")
	}
	s.Event(key(term.KeyEnter))
	m.Event(key(term.KeyEnter))
	if s.Chosen() != 1 || len(m.Chosen()) != 1 || m.Chosen()[0] != 1 {
		t.Errorf("what was marked is lost: %d %v", s.Chosen(), m.Chosen())
	}
	for i, v := range []struct {
		w    Opener
		done bool
		err  error
	}{
		{&Select{}, true, term.ErrNoAnswer}, {&Select{Options: o[2:]}, true, term.ErrNoAnswer},
		{&MultiSelect{Options: o, Min: 3}, true, term.ErrNoAnswer}, {&MultiSelect{Options: o, Min: 2}, false, nil},
		{&MultiSelect{Options: o[2:]}, true, nil},
	} {
		if done, err := v.w.Open(); done != v.done || err != v.err {
			t.Errorf("%d: %v %v", i, done, err)
		}
	}
}

// TestFindOption: a number is what the list shows beside an option, before it is an option's name.
func TestFindOption(t *testing.T) {
	o := []Option{{Name: "2"}, {Name: "3"}, {Name: "5"}}
	for a, want := range map[string]int{"1": 0, "2": 1, "3": 2, "5": 2, "4": -1, "": -1} {
		if got := findOption(o, a); got != want {
			t.Errorf("%q: %d, want %d", a, got, want)
		}
	}
}

// TestConfirmAgain: a Confirm asked again has what was marked, and is answered anew.
func TestConfirmAgain(t *testing.T) {
	c := &Confirm{Question: "?"}
	c.Open()
	c.Event(key('y'))
	if done, err := c.Open(); done || err != nil || c.Yes() {
		t.Errorf("%v %v, still answered %v", done, err, c.Yes())
	}
	if c.Event(key(term.KeyEnter)) != Finished || !c.Yes() {
		t.Error("the mark is lost")
	}
	c.Open()
	if c.Event(key('n')); c.Yes() {
		t.Error("the old answer")
	}
}

// TestChooseSize: a list that is never filtered carries no editor.
func TestChooseSize(t *testing.T) {
	if s, m := unsafe.Sizeof(Select{}), unsafe.Sizeof(MultiSelect{}); s > 384 || m > 400 {
		t.Errorf("a Select is %d bytes, a MultiSelect %d", s, m)
	}
	s := &Select{Options: []Option{{Name: "a"}}}
	s.Event(key(term.KeyDown))
	if s.list.q != nil {
		t.Error("an editor before the filter is opened")
	}
}
