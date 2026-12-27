package ui

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

func bindOf(keys string) (b []Binding) {
	for i, k := range keys {
		b = append(b, Binding{Keys: [4]Stroke{{Key: term.Key(k)}}, Act: i + 1, Hint: Hint{string(k), "own-" + string(k)}})
	}
	return b
}

func boundTo(w Widget, keys string) (*Bound, *[]int) {
	acts := new([]int)
	return &Bound{W: w, Bind: bindOf(keys), Do: func(act int) Result { *acts = append(*acts, act); return Used }}, acts
}

func frameOf(w Widget, cols, rows int) string {
	s := draw.NewScreen(cols, rows)
	f := NewFrame(s, nil, 0)
	w.Draw(&f)
	var b []byte
	for y := range rows {
		b = append(s.AppendRow(b, y), '\n')
	}
	return string(b)
}

// TestBoundOrder: W has a key first, its own come after, and what neither has is Ignored.
func TestBoundOrder(t *testing.T) {
	b, acts := boundTo(&TableView{Count: 3, Cols: []Col{{Head: "A"}}, Cell: func(int, int) (string, draw.Style) { return "x", draw.Style{} },
		Compare: func(_, a, b int) int { return a - b }}, "sx")
	frameOf(b, 40, 10)
	if r := b.Event(key('x')); r != Used || len(*acts) != 1 || (*acts)[0] != 2 {
		t.Errorf("x: %v, %v", r, *acts)
	}
	if b.Event(key('s')); len(*acts) != 1 {
		t.Error("s sorts the table and is not the program's")
	}
	if r := b.Event(key('u')); r != Ignored {
		t.Errorf("u: %v", r)
	}
	up := key('x')
	up.Type = term.Release
	if r := b.Event(up); r != Ignored || len(*acts) != 1 {
		t.Error("a key let go is none")
	}
	if b.Do = nil; b.Event(key('x')) != Quit {
		t.Error("without Do a key quits")
	}
}

// TestBoundFilter: while a filter is typed no key of the program's own works, nor is it named; after it they do.
func TestBoundFilter(t *testing.T) {
	log := NewLogView(10, 1000)
	log.Add(nil, []byte("line"), false)
	for name, w := range map[string]Widget{
		"list": &List{Count: 3, Item: func(int) (string, string) { return "xo", "" }},
		"table": &TableView{Count: 3, Cols: []Col{{Head: "A"}}, Cell: func(int, int) (string, draw.Style) {
			return "xo", draw.Style{}
		}},
		"log":    log,
		"select": &Select{Question: "Which?", Options: []Option{{Name: "xo"}, {Name: "xoy"}}},
	} {
		b, acts := boundTo(w, "xo")
		b.Bind = append(b.Bind, Binding{Keys: [4]Stroke{{Key: term.KeyDelete}}, Act: 9})
		st := &Stack{Base: b, Hints: true}
		if s := frameOf(st, 100, 10); !strings.Contains(s, "own-x") {
			t.Errorf("%s: no hint: %s", name, s)
		}
		st.Event(key('/'))
		if s := frameOf(st, 100, 10); strings.Contains(s, "own-x") {
			t.Errorf("%s: a hint for a letter that is typed: %s", name, s)
		}
		for _, k := range []term.Key{term.KeyDelete, 'x', 'o', term.KeyDelete} {
			st.Event(key(k))
		}
		if len(*acts) != 0 {
			t.Errorf("%s: typed into the filter, and done: %v", name, *acts)
		}
		st.Event(key(term.KeyEscape))
		frameOf(st, 100, 10)
		if st.Event(key('x')); len(*acts) != 1 {
			t.Errorf("%s: after the filter: %v", name, *acts)
		}
	}
}

// mute is a widget that is not Keyed.
type mute struct{}

func (mute) Height(int) (int, int)   { return 1, 1 }
func (mute) Draw(*Frame)             {}
func (mute) Event(term.Event) Result { return Ignored }

type byLine struct {
	mute
	err error
}

func (l byLine) Line(*term.Term) error { return l.err }

// TestBoundUnkeyed: of a widget that does not tell its keys nothing is known, bound or not.
func TestBoundUnkeyed(t *testing.T) {
	b, _ := boundTo(mute{}, "x")
	if s := frameOf(&Stack{Base: b, Hints: true}, 60, 5); strings.Contains(s, "own-x") || strings.Contains(s, "help") {
		t.Error(s)
	}
	if done, err := b.Open(); done || err != nil {
		t.Error("it has nothing to open")
	}
	if b.Line(nil) == nil {
		t.Error("what is no question was asked line by line")
	}
	if err := (&Bound{W: byLine{err: ErrGivenUp}}).Line(nil); err != ErrGivenUp {
		t.Error("a question's line by line is not passed on:", err)
	}
	if q, _ := b.Said(); q != "" {
		t.Error("it says nothing")
	}
	b.Undo()
	b.Wipe()
	b.over(nil)
	b.none()
	if _, ok := b.rowsIn(10, 10, 1, 1); ok || b.isFlow() || !b.answered() {
		t.Error("what it has not is not answered for")
	}
}

// TestBoundDraws: the same frame as W's own, its caret and its size too; and the mouse at the same place.
func TestBoundDraws(t *testing.T) {
	two := func() *Split {
		return NewSplit(Pane{Panes: []Pane{{Title: "a", W: &Text{Question: "Name"}}, {Title: "b", W: newBox("b", "")}}})
	}
	w, b := two(), &Bound{W: two()}
	click := term.Event{Kind: term.KindMouse, Type: term.Press, X: 50, Y: 3}
	for _, step := range []term.Event{key('h'), click, key('q')} {
		sw, sb := draw.NewScreen(80, 10), draw.NewScreen(80, 10)
		fw, fb := NewFrame(sw, nil, 0), NewFrame(sb, nil, 0)
		w.Draw(&fw)
		b.Draw(&fb)
		wx, wy, wo := sw.Cursor()
		bx, by, bo := sb.Cursor()
		if wx != bx || wy != by || wo != bo {
			t.Errorf("caret %d,%d,%v, W's %d,%d,%v", bx, by, bo, wx, wy, wo)
		}
		for y := range 10 {
			if x, z := string(sw.AppendStyled(nil, y)), string(sb.AppendStyled(nil, y)); x != z {
				t.Errorf("row %d: %q, W's %q", y, z, x)
			}
		}
		if x, z := w.Event(step), b.Event(step); x != z {
			t.Errorf("%v: %v, W's %v", step, z, x)
		}
	}
	long := func() *Flow {
		return &Flow{Steps: []Step{{Ask: &Select{Question: "Which?", Options: make([]Option, 14)}}}}
	}
	if x, z := AskRows(long(), 80, 24), AskRows(&Bound{W: long()}, 80, 24); x != z || x <= 24*2/5 {
		t.Errorf("a flow has %d rows, bound %d", x, z)
	}
}

// TestBoundInFlow: a step that is bound is what it is without: skipped, undone, wiped, folded, asked for by either name.
func TestBoundInFlow(t *testing.T) {
	name, secret := &Text{Question: "Name"}, &Text{Question: "Word", Secret: true}
	last := &Confirm{Question: "Sure?"}
	bn := &Bound{W: name, Bind: bindOf("x")}
	w := &Flow{Steps: []Step{{Ask: bn}, {Ask: &Bound{W: secret}}, {Ask: last}}}
	if done, err := w.Open(); done || err != nil {
		t.Fatal(done, err)
	}
	typed := func(s string) {
		for _, r := range s {
			w.Event(key(term.Key(r)))
		}
		w.Event(key(term.KeyEnter))
	}
	if w.Answered(name) {
		t.Error("answered before it was")
	}
	typed("ax")
	typed("pw")
	if name.Value() != "ax" || !w.Answered(name) || !w.Answered(bn) || !w.Answered(secret) || w.Answered(last) {
		t.Errorf("name %q, %v %v %v", name.Value(), w.Answered(name), w.Answered(bn), w.Answered(secret))
	}
	if s := frameOf(w, 60, 6); !strings.Contains(s, "Name   ax") { // folded: Said
		t.Errorf("not folded:\n%s", s)
	}
	back := key(term.KeyTab)
	back.Mod = term.ModShift
	if w.Event(back); w.Answered(secret) {
		t.Error("gone back to, and still answered")
	}
	w.Event(back)
	typed("y") // it is asked again: its first key is no end
	if name.Value() != "axy" || !w.Answered(bn) || w.Answered(secret) {
		t.Errorf("asked again: %q", name.Value())
	}
	if (&Bound{W: &Text{Question: "Name"}}).answered() {
		t.Error("answered, and never asked")
	}
	sure := &Bound{W: &Confirm{Question: "Sure?"}}
	sure.Event(key('y'))
	was := sure.answered()
	if sure.Undo(); !was || sure.answered() {
		t.Error("answered, undone, and still answered")
	}
	typed("pw")
	if w.Event(key(term.KeyEscape)); len(secret.Bytes()) != 0 {
		t.Error("a secret left after the flow was given up")
	}
	if done, err := (&Flow{Steps: []Step{{Ask: &Bound{W: &Flow{}}}}}).Open(); !done || err != errFlow {
		t.Error("a flow as a step, bound:", done, err)
	}
	none := &Select{Question: "Which?"}
	w = &Flow{Steps: []Step{{Ask: &Bound{W: none}}}}
	if done, err := w.Open(); !done || err != term.ErrNoAnswer {
		t.Fatal(done, err)
	}
	plain := &Select{Question: "Which?"}
	v := &Flow{Steps: []Step{{Ask: plain}}}
	v.Open()
	if x, z := frameOf(v, 60, 6), frameOf(w, 60, 6); x != z {
		t.Errorf("nothing to choose:\n%s\nbound:\n%s", x, z)
	}
	work := &Work{Board: NewMulti()}
	if (&Bound{W: work}).over(nil); work.state != Done {
		t.Error("the work was not told that it is over")
	}
}

// TestBoundLeaves: a key that quits is no answer: what holds the widget has it as given up, and the widget says so.
func TestBoundLeaves(t *testing.T) {
	ask := func() (*Select, *Bound) {
		w := &Select{Question: "Which?", Options: []Option{{Name: "a"}, {Name: "b"}}}
		return w, &Bound{W: w, Bind: bindOf("q")}
	}
	w, b := ask()
	b.Event(key(term.KeyDown))
	if r := b.Event(key('q')); r != Quit || w.Chosen() != -1 || !strings.Contains(frameOf(b, 40, 3), "cancelled") {
		t.Errorf("%v, chosen %d:\n%s", r, w.Chosen(), frameOf(b, 40, 3))
	}
	secret := &Text{Question: "Word", Secret: true}
	for _, r := range []Result{Quit, GaveUp} {
		secret.Undo()
		b = &Bound{W: secret, Bind: []Binding{{Keys: [4]Stroke{{Key: term.KeyF1}}}}, Do: func(int) Result { return r }}
		b.Event(key('p'))
		if len(secret.Bytes()) != 1 {
			t.Fatal("not typed")
		}
		if got := b.Event(key(term.KeyF1)); got != r || len(secret.Bytes()) != 0 {
			t.Errorf("%v: %v, %q left of a secret", r, got, secret.Bytes())
		}
	}
	first := &Text{Question: "Word", Secret: true}
	_, b = ask()
	f := &Flow{Steps: []Step{{Ask: first}, {Ask: b}}}
	f.Event(key('p'))
	f.Event(key(term.KeyEnter))
	if r := f.Event(key('q')); r != Quit || f.Answered(first) || len(first.Bytes()) != 0 || !strings.Contains(frameOf(f, 40, 12), "cancelled") {
		t.Errorf("a step: %v:\n%s", r, frameOf(f, 40, 12))
	}
	var told []Result
	_, b = ask()
	s := &Stack{Base: newBox("base", "")}
	s.Push(&Dialog{Title: "D", W: b}, func(r Result) { told = append(told, r) })
	frameOf(s, 60, 20)
	if r := s.Event(key('q')); r != Used || s.Len() != 0 || len(told) != 1 || told[0] != GaveUp {
		t.Errorf("a dialog: %v, %v", r, told)
	}
	work := &Work{Board: NewMulti()}
	b = &Bound{W: work, Bind: bindOf("q")}
	b.Event(key('q'))
	b.over(ErrGivenUp)
	if s := frameOf(b, 40, 3); !strings.Contains(s, Unicode.Cancelled+"  cancelled") {
		t.Errorf("work that was left:\n%s", s)
	}
	log := NewLogView(10, 100)
	if r := log.Event(key('q')); r != Quit {
		t.Errorf("q in a log: %v", r)
	}
}

// TestBoundRoundStack: the hints and the help of a Stack have the keys of what is round it, but not while a dialog has them all.
func TestBoundRoundStack(t *testing.T) {
	st := &Stack{Base: &List{Count: 1, Item: func(int) (string, string) { return "a", "" }}, Hints: true}
	in, _ := boundTo(st, "x")
	out, acts := boundTo(in, "xy")
	if s := frameOf(out, 100, 10); strings.Count(s, "own-x") != 1 || !strings.Contains(s, "own-y") || !strings.Contains(s, "? help") {
		t.Errorf("hints:\n%s", s)
	}
	out.Event(key('?'))
	if s := frameOf(out, 100, 20); !strings.Contains(s, "Keys") || strings.Count(s, "own-x") != 1 || !strings.Contains(s, "own-y") {
		t.Errorf("help:\n%s", s)
	}
	if out.Event(key('y')); len(*acts) != 0 {
		t.Error("a key went past the help")
	}
	out.Event(key(term.KeyEscape))
	st.Push(&Dialog{Title: "D", W: &YesNo{Text: "words"}}, nil)
	if s := frameOf(out, 100, 20); strings.Contains(s, "own-") {
		t.Errorf("keys that do not work under a dialog:\n%s", s)
	}
	st.Hints, st.over[0].w = false, &Stack{Base: newBox("in it", ""), Hints: true}
	if s := frameOf(out, 100, 20); strings.Contains(s, "own-") {
		t.Errorf("a stack in a dialog names keys past it:\n%s", s)
	}
}

// TestFilterEdits: while a filter is typed every key that edits a line is the filter's, and edits it.
func TestFilterEdits(t *testing.T) {
	log := NewLogView(10, 1000)
	log.Add(nil, []byte("line"), false)
	opts := []Option{{Name: "ab"}, {Name: "abc"}}
	list, sel, many := &List{Count: 2, Item: func(i int) (string, string) { return opts[i].Name, "" }}, &Select{Question: "Which?", Options: opts}, &MultiSelect{Question: "Which?", Options: opts}
	for name, w := range map[string]Widget{"list": list, "select": sel, "multiselect": many, "log": log} {
		b := &Bound{W: w, Do: func(int) Result { return Used }}
		var strokes []Stroke
		for i := range textKeys {
			if a := textKeys[i].Act; a == textTake || a == textEnter || a == textEsc {
				continue
			}
			for _, k := range textKeys[i].Keys {
				if k.Key != 0 {
					strokes = append(strokes, k)
					b.Bind = append(b.Bind, Binding{Keys: [4]Stroke{k}, Act: len(strokes), Hint: Hint{"key", "own"}})
				}
			}
		}
		did := 0
		b.Do = func(act int) Result { did = act; return Used }
		frameOf(b, 80, 10)
		b.Event(key('/'))
		for _, text := range []string{"", "ab"} {
			for _, r := range text {
				b.Event(key(term.Key(r)))
			}
			if s := frameOf(&Stack{Base: b, Hints: true}, 100, 10); strings.Contains(s, "key own") {
				t.Errorf("%s: a hint for a key of the filter's:\n%s", name, s)
			}
			for _, k := range strokes {
				ev := key(k.Key)
				ev.Mod = k.Mod
				if b.Event(ev); did != 0 {
					t.Errorf("%s, %q typed: %v went to the program", name, text, k)
					did = 0
				}
			}
		}
	}
	for name, v := range map[string]struct {
		w Widget
		q func() string
	}{"list": {list, func() string { return string(list.rows.filter()) }}, "select": {sel, func() string { return string(sel.list.filter()) }}} {
		v.w.Event(key(term.KeyEscape))
		v.w.Event(key('/'))
		for _, k := range []term.Key{'b', term.KeyHome, 'a', term.KeyRight, 'x', term.KeyLeft, term.KeyDelete} {
			v.w.Event(key(k))
		}
		if v.q() != "ab" {
			t.Errorf("%s: %q", name, v.q())
		}
	}
}

func TestBoundZeroAlloc(t *testing.T) {
	b := &Bound{W: &List{Count: 1000, Item: func(int) (string, string) { return "row", "" }}, Bind: bindOf("x"),
		Do: func(int) Result { return Used }}
	st := &Stack{Base: b, Hints: true}
	out := &Bound{W: st, Bind: bindOf("y"), Do: b.Do}
	s := draw.NewScreen(80, 24)
	var f Frame
	one := func() {
		s.Clear()
		f = NewFrame(s, nil, 0)
		f.Draw(out, layout.Rect{W: 80, H: 24}, true)
	}
	one()
	if n := allocs.In(allocs.Frames, func() {
		one()
		out.Event(key(term.KeyDown))
		out.Event(key('x'))
		out.Event(key('y'))
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkBoundKey(b *testing.B) {
	b.ReportAllocs()
	w := &Bound{W: &List{Count: 1000, Item: func(int) (string, string) { return "row", "" }}, Bind: bindOf("x"),
		Do: func(int) Result { return Used }}
	for range b.N {
		w.Event(key('x'))
	}
}
