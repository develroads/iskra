package ui

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
)

// TestQuestionKeys: a question in a dialog, and in a pane, of a Stack that shows the hints: one row of them, which is right also
// while something is typed; a ? typed goes into the text, else it opens the help.
func TestQuestionKeys(t *testing.T) {
	opts := func() []Option { return []Option{{Name: "ant?"}, {Name: "bee?"}, {Name: "cow"}} }
	name := func() *Text {
		return &Text{Question: "Name", Suggest: func(s string) string { return "api?x" }}
	}
	type step struct {
		keys []term.Key
		want string // the keys told, in order
		more string // and in a pane
		text bool   // characters are typed: no key that is one is named, not even the help's
	}
	k := func(s string, more ...term.Key) (l []term.Key) {
		for _, r := range s {
			l = append(l, term.Key(r))
		}
		return append(l, more...)
	}
	const enter, esc, tab = term.KeyEnter, term.KeyEscape, term.KeyTab
	for what, c := range map[string]struct {
		w     func() Widget
		steps []step
		typed func(w Widget) string // where ? has gone
	}{
		"confirm": {func() Widget { return &Confirm{Question: "Sure"} }, []step{{nil, "y/n answer · enter select · esc cancel", " · tab pane", false}}, nil},
		"select": {func() Widget { return &Select{Question: "One", Options: opts()} }, []step{
			{nil, "↑↓ move · enter select · / filter · esc cancel", " · tab pane", false},
			{k("/"), "↑↓ move · enter select · esc no filter", " · tab pane", true},
			{k("c"), "enter select · esc no filter", " · tab pane", true},
			{k("zz"), "esc no filter", " · tab pane", true},
		}, func(w Widget) string { return string(w.(*Select).list.filter()) }},
		"multi": {func() Widget { return &MultiSelect{Question: "Any", Options: opts()} }, []step{
			{nil, "↑↓ move · space toggle · enter confirm · a all · / filter · esc cancel", " · tab pane", false},
			{k("/"), "↑↓ move · enter keep filter · esc no filter", " · tab pane", true},
			{k("b", enter), "space toggle · enter confirm · a all · / filter · esc no filter", " · tab pane", false},
			{k("/"), "enter keep filter · esc no filter", " · tab pane", true},
		}, func(w Widget) string { return string(w.(*MultiSelect).list.filter()) }},
		"text": {func() Widget { return name() }, []step{
			{nil, "enter confirm · esc cancel", " · tab pane", true},
			{k("a"), "tab complete · enter confirm · esc cancel", "", true},
			{[]term.Key{tab}, "enter confirm · esc cancel", " · tab pane", true},
		}, func(w Widget) string { return w.(*Text).Value() }},
		"flow": {func() Widget {
			return &Flow{Steps: []Step{{Ask: &Confirm{Question: "Sure"}}, {Ask: &Select{Question: "One", Options: opts()}}, {Ask: name()}}}
		}, []step{
			{nil, "y/n answer · enter select · esc cancel", " · tab pane", false},
			{k("y"), "↑↓ move · enter select · shift+tab back · / filter · esc cancel", " · tab pane", false},
			{k("/zz"), "shift+tab back · esc no filter", " · tab pane", true},
			{[]term.Key{esc, enter}, "enter confirm · shift+tab back · esc cancel", " · tab pane", true},
		}, func(w Widget) string { return w.(*Flow).open().(*Text).Value() }},
		"work": {func() Widget { return &Work{Board: NewMulti()} }, []step{{nil, "", "tab pane", false}}, nil},
	} {
		for _, pane := range []bool{false, true} {
			w, st := c.w(), &Stack{Hints: true}
			if pane {
				st.Base = nested(w, newBox("", ""), newBox("", ""), newBox("", ""))
			} else {
				st.Base = newBox("", "")
				st.Push(&Dialog{Title: "t", W: w}, nil)
			}
			g := newStage(st, 150, 30)
			for i, s := range c.steps {
				for _, key := range s.keys {
					g.key(key)
				}
				rows := g.rows()
				got, help := strings.CutSuffix(rows[29], "? help")
				got = strings.TrimSpace(got)
				if help == s.text {
					t.Errorf("%s, pane %v, %d: help %v", what, pane, i, help)
				}
				want := s.want + s.more
				if pane && got != want && (s.text || !strings.HasPrefix(got, want+" · ")) || !pane && got != strings.TrimPrefix(s.want+" · esc close", " · ") && got != s.want {
					t.Errorf("%s, pane %v, %d: %q, want %q", what, pane, i, got, want)
				}
				if !pane && strings.Contains(s.want, "esc") && strings.Contains(got, "close") {
					t.Errorf("%s: two uses of Esc: %q", what, got)
				}
				for _, h := range strings.Split(s.want, " · ") {
					if n := strings.Count(strings.Join(rows, "\n"), h); h != "" && n != 1 {
						t.Errorf("%s, pane %v, %d: %q is there %d times\n%s", what, pane, i, h, n, strings.Join(rows, "\n"))
					}
				}
			}
			n := st.Len()
			if g.key('?'); c.typed == nil {
				if what != "work" && st.Len() != n+1 {
					t.Errorf("%s, pane %v: no help", what, pane)
				}
			} else if got := c.typed(w); st.Len() != n || !strings.HasSuffix(got, "?") {
				t.Errorf("%s, pane %v: ? went elsewhere, typed %q", what, pane, got)
			}
			for range 9 { // the hints' room is there
				g.rows()
			}
			f := NewFrame(g.s, &g.look, 0)
			if a := allocs.In(allocs.Frames, func() { g.s.Clear(); g.w.Draw(&f) }); a != 0 {
				t.Errorf("%s, pane %v: %v allocs a frame", what, pane, a)
			}
		}
	}
	// once it has ended every key only ends it again: none is named, whoever holds it
	for _, w := range []Widget{&Confirm{Question: "a"}, &Flow{Steps: []Step{{Ask: &Confirm{Question: "a"}}}}} {
		g := newStage(&Stack{Hints: true, Base: nested(w, newBox("", ""), newBox("", ""), newBox("", ""))}, 100, 20)
		g.key('y')
		if s := strings.TrimSpace(g.rows()[19]); strings.Contains(s, "answer") || strings.Contains(s, "pane") || strings.Contains(s, "help") {
			t.Errorf("ended: %q", s)
		}
	}
	// of a step that does not tell its keys none is named but the flow's own
	f := &Flow{Steps: []Step{{Ask: &Confirm{Question: "a"}}, {Ask: struct {
		Widget
		liner
	}{&asks{}, liner{}}}}}
	g := newStage(&Stack{Hints: true, Base: f}, 100, 12)
	g.key('y')
	if s := strings.TrimSpace(g.rows()[11]); s != "shift+tab back" {
		t.Errorf("%q", s)
	}
}

// TestHintsEdges: a flow that asked nothing, more hints than are ever shown, and where the mark stands, without a dot behind it.
func TestHintsEdges(t *testing.T) {
	f := &Flow{}
	f.Open()
	if k := f.Keys(nil); len(k) != 1 || !k[0].all {
		t.Errorf("%v", k)
	}
	many := make([]Binding, 200)
	for i := range many {
		many[i] = Binding{Keys: [4]Stroke{{Key: 'z'}}, Hint: Hint{"z", "z"}}
	}
	s := draw.NewScreen(300, 1)
	fr := NewFrame(s, &defaultLook, 0)
	fr.Hints(0, 0, many)
	g := newStage(&Stack{Hints: true, Base: &Select{Question: "?", Options: make([]Option, 9)}}, 60, 6)
	if r := g.rows(); strings.TrimSpace(r[4]) != "╰  1/9" {
		t.Errorf("%q", r[4])
	}
}

type liner struct{}

func (liner) Line(*term.Term) error { return nil }

// TestFilterKept: Esc on a filter that is kept leaves the mark on what it found; on one never kept, where it was before it.
func TestFilterKept(t *testing.T) {
	for _, c := range []struct {
		keys []term.Key
		want int
	}{
		{[]term.Key{'/', 'c', term.KeyEscape}, 1},
		{[]term.Key{'/', 'c', term.KeyEnter, term.KeyEscape}, 2},
		{[]term.Key{'/', 'c', term.KeyEnter, '/', term.KeyBackspace, 'd', term.KeyEscape}, 2},
	} {
		m := &MultiSelect{Question: "?", Options: []Option{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}}
		l := &List{Count: 4, Item: func(i int) (string, string) { return m.Options[i].Name, "" }}
		for _, w := range []Widget{m, l} {
			g := newStage(w, 40, 10)
			for _, k := range append([]term.Key{term.KeyDown}, c.keys...) {
				g.key(k)
			}
			g.rows()
		}
		if m.list.cur != c.want || l.At() != c.want {
			t.Errorf("%v: %d, List's %d, want %d", c.keys, m.list.cur, l.At(), c.want)
		}
	}
}
