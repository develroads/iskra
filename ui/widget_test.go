package ui

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// note is a widget for the tests: it keeps the keys typed and what it was asked to draw.
type note struct {
	name  string
	keys  []byte
	at    [2]int // the last mouse press
	focus bool
	turn  bool
}

func (n *note) Height(int) (int, int) { return 1, 2 }
func (n *note) Draw(f *Frame) {
	n.focus = f.Focus
	x := f.S.Text(0, 0, n.name, draw.Style{})
	f.S.TextBytes(x, 0, n.keys, draw.Style{})
	if f.H > 1 {
		f.S.Fill(0, f.H-1, 500, "=", draw.Style{})
	}
	if n.turn {
		f.Again(f.Now + 5)
	}
}
func (n *note) Event(ev term.Event) Result {
	if ev.Kind == term.KindMouse {
		n.at = [2]int{ev.X, ev.Y}
		return Used
	}
	switch ev.Key {
	case term.KeyTab:
		return Ignored
	case term.KeyEnter:
		return Finished
	case term.KeyEscape:
		return GaveUp
	}
	n.keys = append(n.keys, byte(ev.Key))
	return Used
}

func rows(s *draw.Screen) string {
	_, h := s.Size()
	var b []byte
	for y := range h {
		b = append(s.AppendRow(b, y), '\n')
	}
	return string(b)
}

// TestFrameDraw: a widget draws from (0, 0) wherever it stands, nothing of it outside its part, and the frame is after
// it what it was before.
func TestFrameDraw(t *testing.T) {
	s := draw.NewScreen(12, 5)
	next := int64(never)
	f := NewFrame(s, &defaultLook, 10)
	f.Clock(&next)
	was := f
	a := &note{name: "a", turn: true}
	f.Draw(a, layout.Rect{X: 3, Y: 1, W: 4, H: 3}, true)
	if got := rows(s); got != "\n   a\n\n   ====\n\n" {
		t.Errorf("%q", got)
	}
	if f != was || next != 15 || !a.focus {
		t.Errorf("the frame changed: %+v, next %d, focus %v", f, next, a.focus)
	}
	f.Focus = false
	f.Draw(a, layout.Rect{X: 10, Y: 0, W: 50, H: 50}, true)
	if a.focus {
		t.Error("the focus given by one that has it not")
	}
	f.Draw(a, layout.Rect{X: 20, W: 5, H: 5}, true) // outside: not drawn
	if s.Text(0, 0, "whole", draw.Style{}); !strings.HasPrefix(rows(s), "whole") {
		t.Error("the place not left")
	}
}

// TestLogViewPane: the log view in a pane draws what it draws alone on a screen of that size.
func TestLogViewPane(t *testing.T) {
	v := NewLogView(100, 1<<16)
	v.SetTitle("logs 中文")
	for range 30 {
		v.Add([]byte("12:00 | "), []byte("a line with 中文 and more than fits its pane"), false)
	}
	alone, in := draw.NewScreen(30, 8), draw.NewScreen(60, 20)
	f := NewFrame(alone, &defaultLook, 0)
	v.Draw(&f)
	f = NewFrame(in, &defaultLook, 0)
	in.Fill(0, 0, 60, "x", draw.Style{})
	f.Draw(v, layout.Rect{X: 7, Y: 5, W: 30, H: 8}, true)
	for y := range 8 {
		got := strings.TrimPrefix(string(in.AppendRow(nil, y+5)), "       ")
		if want := string(alone.AppendRow(nil, y)); got != want {
			t.Errorf("row %d: %q, want %q", y, got, want)
		}
	}
	if !strings.HasPrefix(rows(in), strings.Repeat("x", 60)) {
		t.Error("drawn outside its pane")
	}
}

func TestMatch(t *testing.T) {
	b := []Binding{
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}}, Act: 1},
		{Keys: [4]Stroke{{Key: 'N'}, {Key: 'f', Mod: term.ModCtrl}, {Key: term.KeyTab, Mod: term.ModShift}}, Act: 2},
	}
	k := term.KindKey
	for _, c := range []struct {
		ev  term.Event
		act int
		ok  bool
	}{
		{term.Event{Kind: k, Key: 'k'}, 1, true},
		{term.Event{Kind: k, Key: 'k', Mod: term.ModCapsLock | term.ModNumLock}, 1, true},
		{term.Event{Kind: k, Key: 'k', Type: term.Repeat}, 1, true},
		{term.Event{Kind: k, Key: 'k', Type: term.Release}, 0, false},
		{term.Event{Kind: k, Key: 'k', Mod: term.ModCtrl}, 0, false},
		{term.Event{Kind: k, Key: 'N', Mod: term.ModShift}, 2, true},
		{term.Event{Kind: k, Key: 'f'}, 0, false},
		{term.Event{Kind: k, Key: 'f', Mod: term.ModCtrl}, 2, true},
		{term.Event{Kind: k, Key: term.KeyTab}, 0, false},
		{term.Event{Kind: k, Key: term.KeyTab, Mod: term.ModShift}, 2, true},
		{term.Event{Kind: k}, 0, false}, // never the empty places of a table
		{term.Event{Kind: term.KindPaste, Key: 'k'}, 0, false},
	} {
		if act, ok := Match(b, c.ev); act != c.act || ok != c.ok {
			t.Errorf("%+v: %d %v", c.ev, act, ok)
		}
	}
}

func TestHints(t *testing.T) {
	b := []Binding{{Hint: Hint{Key: "↑↓", Word: "move"}}, {}, {Hint: Hint{Key: "enter", Word: "select"}}}
	for _, c := range []struct {
		w    int
		g    *Glyphs
		want string
	}{{40, &Unicode, "↑↓ move · enter select"}, {22, &Unicode, "↑↓ move · enter select"}, {21, &Unicode, "↑↓ move"}, {40, &ASCII, "up/down move - enter select"}} {
		s := draw.NewScreen(c.w, 1)
		f := NewFrame(s, &Look{Theme: &Sixteen, Glyphs: c.g}, 0)
		end := f.Hints(0, 0, b)
		if got := string(s.AppendRow(nil, 0)); got != c.want || end != draw.SafeWidth(c.want) {
			t.Errorf("%d: %q, the end %d", c.w, got, end)
		}
	}
	s := draw.NewScreen(40, 1)
	f := NewFrame(s, nil, 0)
	f.back = true // with neither Enter nor Esc beside it
	if f.Hints(0, 0, b[:1]); string(s.AppendRow(nil, 0)) != "↑↓ move · shift+tab back" {
		t.Errorf("%q", s.AppendRow(nil, 0))
	}
}

func TestGroup(t *testing.T) {
	a, b := &note{name: "a"}, &note{name: "b"}
	g := NewGroup(a, b)
	s := draw.NewScreen(20, 2)
	f := NewFrame(s, &defaultLook, 0)
	draw2 := func() {
		g.Draw(&f, 0, layout.Rect{W: 10, H: 2})
		g.Draw(&f, 1, layout.Rect{X: 10, W: 10, H: 2})
	}
	draw2()
	g.Event(key('1'))
	g.Event(key(term.KeyTab))
	g.Event(key('2'))
	draw2()
	if string(a.keys) != "1" || string(b.keys) != "2" || a.focus || !b.focus {
		t.Errorf("a %q %v, b %q %v", a.keys, a.focus, b.keys, b.focus)
	}
	g.Event(term.Event{Kind: term.KindKey, Key: term.KeyTab, Mod: term.ModShift})
	g.Event(term.Event{Kind: term.KindKey, Key: term.KeyTab, Mod: term.ModShift})
	if g.Focus() != 1 {
		t.Error("Shift-Tab does not go round")
	}
	if g.SetFocus(0); g.Event(term.Event{Kind: term.KindMouse, X: 13, Y: 1}) != Used || g.Focus() != 1 || b.at != [2]int{3, 1} {
		t.Errorf("a press: focus %d, at %v", g.Focus(), b.at)
	}
	if g.Event(key(term.KeyEnter)) != Finished {
		t.Error("the end of one is not the group's")
	}
	if g.SetFocus(0); g.Event(term.Event{Kind: term.KindMouse, X: 13, Button: 64}) != Used || g.Focus() != 0 {
		t.Error("the wheel moves the focus")
	}
	g.Draw(&f, 0, layout.Rect{W: 10, H: 2}) // a frame without b
	if g.Event(term.Event{Kind: term.KindMouse, X: 13}) != Ignored {
		t.Error("the mouse finds a widget that is not drawn")
	}
	in := NewGroup(&note{}, &note{})
	in.Inner = true
	out, last := NewGroup(&split{in}, b), key(term.KeyTab)
	back := last
	back.Mod = term.ModShift
	for i, want := range []struct {
		ev      term.Event
		out, in int
	}{{last, 0, 1}, {last, 1, 0}, {last, 0, 0}, {back, 1, 1}} {
		if out.Event(want.ev); out.Focus() != want.out || in.Focus() != want.in {
			t.Errorf("step %d: outer %d, inner %d", i, out.Focus(), in.Focus())
		}
	}
	if NewGroup().Event(key('x')) != Ignored {
		t.Error("an empty group")
	}
}

func TestStack(t *testing.T) {
	base, over := &note{name: "base"}, &note{name: "over"}
	st := &Stack{Base: base}
	s := draw.NewScreen(40, 9)
	f := NewFrame(s, &Look{Theme: &Dark, Glyphs: &Unicode}, 0)
	show := func() { s.Clear(); st.Draw(&f) }
	show()
	st.Event(key('1'))
	var ended Result
	st.Push(over, func(r Result) { ended = r })
	st.Event(key('y'))           // typed before it was seen
	st.Event(key(term.KeyEnter)) // so was this
	if show(); len(over.keys) > 0 || st.Len() != 1 || base.focus || !over.focus {
		t.Fatalf("a key from before the dialog answered it: %q, %d over", over.keys, st.Len())
	}
	if row := string(s.AppendRow(nil, 3)); !strings.Contains(row, "over") || strings.Contains(rows(s), "==\n==") {
		t.Errorf("%s", rows(s))
	}
	if b := string(s.AppendStyled(nil, 3)); !strings.Contains(b, "48;2;46;49;51m▎\x1b[38;2;226;227;228m over") {
		t.Errorf("the surface is not under the words: %q", b)
	}
	st.Event(key('2'))
	if st.Event(key(term.KeyEscape)) != Used || ended != GaveUp || st.Len() != 0 {
		t.Errorf("ended %d, %d over", ended, st.Len())
	}
	st.Event(key('3'))
	if string(base.keys) != "13" || string(over.keys) != "2" {
		t.Errorf("base %q, over %q", base.keys, over.keys)
	}
	st.Push(over, nil)
	if least, want := st.Height(40); least != 3 || want != 4 { // the dialog's, and its edge
		t.Errorf("height %d, %d", least, want)
	}
	for _, h := range []int{1, 2, 3} { // no room for the edge: the dialog itself is still seen
		s := draw.NewScreen(40, h)
		f := NewFrame(s, &defaultLook, 0)
		if st.Draw(&f); !strings.Contains(rows(s), "over") {
			t.Errorf("%d rows: the dialog has the keys and is not seen:\n%s", h, rows(s))
		}
	}
	st.Event(key(term.KeyEnter))
	for i := range maxLayers + 1 {
		if st.Push(over, nil) != (i < maxLayers) {
			t.Fatalf("Push %d", i)
		}
	}
	f.Look = defaultLook // no surface colour: lines tell the panel
	if show(); !strings.Contains(rows(s), "────") {
		t.Errorf("%s", rows(s))
	}
}

// TestHostsZeroAlloc: a frame of widgets in widgets, and one of a dialog over them, allocates nothing.
func TestHostsZeroAlloc(t *testing.T) {
	d := new(Dash)
	fillDash(d, 3)
	v := NewLogView(100, 1<<16)
	v.Add(nil, []byte("a line"), false)
	g := NewGroup(d, v)
	st := &Stack{Base: &split{g}}
	st.Push(&note{name: "over"}, nil)
	s := draw.NewScreen(100, 30)
	look := Look{Theme: &Dark, Glyphs: &Unicode}
	f := new(Frame)
	if n := allocs.In(allocs.Frames, func() {
		s.Clear()
		*f = NewFrame(s, &look, 0)
		st.Draw(f)
	}); n != 0 {
		t.Errorf("%v allocs a frame", n)
	}
}

type split struct{ *Group }

func (p *split) Height(int) (int, int) { return 1, 1 }
func (p *split) Draw(f *Frame) {
	var b [2]layout.Rect
	for i, r := range layout.Row(b[:0], layout.Rect{W: f.W, H: f.H}, 1, []layout.Track{layout.Fr(1), layout.Fr(2)}) {
		p.Group.Draw(f, i, r)
	}
}

// TestFrameLook: a frame's look is whole, whatever was given, and tells everything by attributes where there is no colour;
// hints and a dialog are drawn with it.
func TestFrameLook(t *testing.T) {
	for _, k := range []*Look{nil, {}, {Theme: &Dark}, {Glyphs: &ASCII}} {
		for _, color := range []bool{true, false} {
			s := draw.NewScreen(40, 6)
			s.Color = color
			f := NewFrame(s, k, 0)
			f.Hints(0, 0, textKeys[:3])
			st := &Stack{Base: &note{name: "base"}}
			st.Push(&note{name: "over"}, nil)
			if st.Draw(&f); !strings.Contains(rows(s), "over") {
				t.Errorf("%s", rows(s))
			}
			switch {
			case !color && f.Look.Theme != &Sixteen:
				t.Error("a theme of colours without colour")
			case color && k != nil && k.Theme != nil && f.Look.Theme != k.Theme, k != nil && k.Glyphs != nil && f.Look.Glyphs != k.Glyphs:
				t.Error("not the look given")
			}
		}
	}
}
