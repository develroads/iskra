package ui_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

func zones(n int) (o []ui.Option) {
	for i := range n {
		o = append(o, ui.Option{Name: fmt.Sprint("Zone ", i)})
	}
	return o
}

func has(t *testing.T, s *testkit.Stage, want ...string) {
	t.Helper()
	got := s.Text()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in\n%s", w, got)
		}
	}
}

func TestConfirm(t *testing.T) {
	for _, v := range []struct {
		def  bool
		keys []term.Key
		yes  bool
		res  ui.Result
	}{
		{false, []term.Key{term.KeyEnter}, false, ui.Finished},
		{true, []term.Key{term.KeyEnter}, true, ui.Finished},
		{false, []term.Key{'y'}, true, ui.Finished},
		{true, []term.Key{'N'}, false, ui.Finished},
		{false, []term.Key{term.KeyLeft, term.KeyLeft, term.KeyEnter}, true, ui.Finished},
		{true, []term.Key{term.KeyRight, term.KeyEnter}, false, ui.Finished},
		{false, []term.Key{' ', term.KeyEnter}, true, ui.Finished},
		{true, []term.Key{term.KeyEscape}, false, ui.GaveUp}, // what was marked is no answer
		{true, []term.Key{term.KeyTab}, false, ui.Ignored},
	} {
		c := &ui.Confirm{Question: "Deploy?", Default: v.def}
		s := testkit.InPlace(c, 60, 24)
		for _, k := range v.keys {
			s.Key(k)
		}
		if c.Yes() != v.yes || s.Result != v.res {
			t.Errorf("%v %v: %v, %v", v.def, v.keys, c.Yes(), s.Result)
		}
	}
}

func TestSelect(t *testing.T) {
	o := zones(30)
	o[0].Off, o[29].Off, o[5].Off = true, true, true
	w := &ui.Select{Question: "Which?", Options: o}
	s := testkit.InPlace(w, 60, 24)
	has(t, s, "● Zone 1\n", "– Zone 0   not available")
	if w.Chosen() != -1 {
		t.Error("chosen before it was answered")
	}
	at := func(want string) {
		t.Helper()
		has(t, s, "● "+want+"\n")
	}
	s.Key(term.KeyUp) // the one that is off is passed too, and not taken
	has(t, s, "› Zone 0")
	if s.Key(term.KeyEnter) != ui.Ignored || strings.Contains(s.Text(), "enter") {
		t.Error("Enter on one that is off")
	}
	s.Key(term.KeyUp) // round
	has(t, s, "› Zone 29  not available", "30/30")
	s.Key(term.KeyDown)
	s.Key(term.KeyDown)
	at("Zone 1")
	for range 5 {
		s.Key(term.KeyDown)
	}
	at("Zone 6")
	s.Key(term.KeyUp)
	s.Key(term.KeyUp)
	at("Zone 4")
	s.Key(term.KeyEnd)
	s.Key(term.KeyPageUp)
	at("Zone 23")
	s.Key('g')
	s.Key(term.KeyPageDown)
	at("Zone 6")
	s.Key(term.KeyDown)
	if s.Key(term.KeyEnter) != ui.Finished || w.Chosen() != 7 || s.Text() != "◇  Which?\n│  Zone 7\n" {
		t.Errorf("%d\n%s", w.Chosen(), s.Text())
	}
	for i, o := range [][]ui.Option{nil, {{Name: "a", Off: true}}} { // nothing to take: Enter takes nothing
		w := &ui.Select{Question: "Which?", Options: o}
		if s := testkit.InPlace(w, 60, 24); s.Result != ui.GaveUp {
			t.Errorf("%d: asked, with nothing to choose", i)
		}
		s := testkit.Full(w, 60, 5) // in a pane nobody asks it: its keys do nothing
		if s.Key(term.KeyDown); s.Key(term.KeyEnter) != ui.Ignored || w.Chosen() != -1 || strings.Contains(s.Text(), "enter") {
			t.Errorf("%d: %v", i, s.Result)
		}
	}
}

func TestSelectFilter(t *testing.T) {
	o := append(zones(12), ui.Option{Name: "東京", Note: "Tokyo\x1b]0;x\a"}, ui.Option{Name: strings.Repeat("長", 60)})
	w := &ui.Select{Question: "Which?", Options: o, Default: 11}
	s := testkit.InPlace(w, 50, 60)
	rows := strings.Count(s.Text(), "\n")
	caret := func(x, y int) { // the terminal's cursor is where the next character goes
		t.Helper()
		if cx, cy, ok := s.Caret(); !ok || cx != x || cy != y {
			t.Errorf("the cursor at %d, %d (%v), want %d, %d", cx, cy, ok, x, y)
		}
	}
	if _, _, ok := s.Caret(); ok {
		t.Error("a cursor, and nothing to type")
	}
	s.Type("/zone 1")
	has(t, s, "/ zone 1   3 of 14", "● Zone 11\n") // the one marked stays marked
	caret(11, 1)
	if n := strings.Count(s.Text(), "\n"); n != rows+1 {
		t.Errorf("%d rows, %d before: the list jumps", n, rows)
	}
	s.Type("q")
	has(t, s, "no match")
	if s.Key(term.KeyEnter) != ui.Ignored || !strings.Contains(s.Text(), "╰  esc no filter\n") {
		t.Error("Enter took what is not there, or a hint of a key that does nothing")
	}
	s.Key('u', term.ModCtrl)
	s.Type("TOKYO")
	has(t, s, "● 東京")
	s.Key('u', term.ModCtrl)
	s.Paste("東京\r\n")
	has(t, s, "/ 東京   1 of 14") // the line end of a paste is dropped
	caret(9, 1)
	s.Key(term.KeyBackspace)
	has(t, s, "/ 東   ")
	caret(7, 1)
	if s.Key(term.KeyEscape) != ui.Used || strings.Contains(s.Text(), "/ ") && !strings.Contains(s.Text(), "/ filter") {
		t.Error("Esc in the filter left the question")
	}
	s.Type("/")
	s.Paste("東京"[:4], "東京"[4:]) // cut in the middle of one
	has(t, s, "/ 東京   ")
	s.Key('u', term.ModCtrl)
	s.Paste(strings.Repeat("長", 100)) // more than it holds: whole characters, its end in view
	if got := s.Text(); strings.Contains(got, "\ufffd") || !strings.Contains(got, "/<長") {
		t.Errorf("%s", got)
	}
	s.Key('u', term.ModCtrl)
	s.Type("toky")
	if s.Key(term.KeyEnter) != ui.Finished || w.Chosen() != 12 {
		t.Errorf("%d", w.Chosen())
	}
}

func TestMultiSelect(t *testing.T) {
	o := zones(5)
	o[1].On, o[2].Off, o[2].On = true, true, true
	w := &ui.MultiSelect{Question: "What?", Options: o, Min: 2}
	s := testkit.InPlace(w, 90, 24)
	if s.Key(term.KeyEnter) != ui.Used {
		t.Fatal("too few taken")
	}
	has(t, s, "▲  What?", "Choose at least 2")
	s.Type(" ")
	has(t, s, "◆  What?", "■ Zone 0")
	s.Type("a")
	has(t, s, "■ Zone 4", "– Zone 2")
	s.Type("a") // all are: none now
	if strings.Contains(s.Text(), "■") {
		t.Errorf("%s", s.Text())
	}
	s.Type("/3")
	s.Key(term.KeyEnter)
	if s.Type(" "); s.Result != ui.Used { // the filter kept, its one option marked
		t.Fatal(s.Result)
	}
	has(t, s, "1 chosen · space toggle", "esc no filter")
	if s.Key(term.KeyEscape) != ui.Used { // a filter that is kept, dropped: the choices stay
		t.Fatal("Esc left the question")
	}
	has(t, s, "■ Zone 3", "esc cancel")
	s.Key(term.KeyHome)
	s.Type(" ")
	if s.Key(term.KeyEnter) != ui.Finished || !slices.Equal(w.Chosen(), []int{0, 3}) {
		t.Errorf("%v", w.Chosen())
	}
	has(t, s, "│  Zone 0, Zone 3")
	w = &ui.MultiSelect{Question: "What?", Options: o}
	s = testkit.InPlace(w, 60, 24)
	if s.Key('c', term.ModCtrl) != ui.GaveUp || w.Chosen() != nil {
		t.Errorf("%v", w.Chosen())
	}
}

// states are the widgets as they may stand at one moment.
func states() map[string]*testkit.Stage {
	o := []ui.Option{{Name: "ant"}, {Name: "bee"}, {Name: "cat"}}
	m := map[string]*testkit.Stage{}
	add := func(n string, w ui.Widget, keys ...term.Key) {
		s := testkit.InPlace(w, 60, 24)
		for _, k := range keys {
			s.Key(k)
		}
		m[n] = s
	}
	const enter, down, esc = term.KeyEnter, term.KeyDown, term.KeyEscape
	add("confirm", &ui.Confirm{Question: "?"})
	add("confirm yes", &ui.Confirm{Question: "?"}, term.KeyLeft)
	add("confirmed", &ui.Confirm{Question: "?"}, 'y')
	add("confirmed no", &ui.Confirm{Question: "?"}, 'n')
	add("select", &ui.Select{Question: "?", Options: o})
	add("select second", &ui.Select{Question: "?", Options: o}, down)
	add("select, one off", &ui.Select{Question: "?", Options: []ui.Option{o[0], o[1], {Name: "cat", Off: true}}})
	add("select filter", &ui.Select{Question: "?", Options: o}, '/')
	add("selected", &ui.Select{Question: "?", Options: o}, enter)
	add("select left", &ui.Select{Question: "?", Options: o}, esc)
	add("many", &ui.MultiSelect{Question: "?", Options: o})
	add("many second", &ui.MultiSelect{Question: "?", Options: o}, down)
	add("many on", &ui.MultiSelect{Question: "?", Options: o}, ' ')
	add("many filter", &ui.MultiSelect{Question: "?", Options: o}, '/', 'a')
	add("many filter kept", &ui.MultiSelect{Question: "?", Options: o}, '/', 'a', enter)
	add("many refused", &ui.MultiSelect{Question: "?", Options: o, Min: 1}, enter)
	add("many done", &ui.MultiSelect{Question: "?", Options: o, Min: 1}, 'a', enter)
	return m
}

// TestChooseStates: without colour or attributes, any two states still differ, in both glyph sets.
func TestChooseStates(t *testing.T) {
	for _, g := range []*ui.Glyphs{&ui.Unicode, &ui.ASCII} {
		was := map[string]string{}
		for n, s := range states() {
			s.Look = ui.Look{Theme: &ui.Sixteen, Glyphs: g}
			if o, ok := was[s.Text()]; ok {
				t.Errorf("%q and %q look alike:\n%s", n, o, s.Text())
			}
			was[s.Text()] = n
		}
	}
}

// TestChooseZeroAlloc: no frame of any state allocates, nor does a key that moves, marks or filters.
func TestChooseZeroAlloc(t *testing.T) {
	for n, s := range states() {
		if a := allocs.In(allocs.Frames, s.Frames()); a != 0 {
			t.Errorf("%s: %v allocs a frame", n, a)
		}
	}
	w := &ui.MultiSelect{Question: "?", Options: zones(100)}
	w.Height(80)
	long := append(slices.Repeat([]term.Key{'1'}, 120), term.KeyBackspace, term.KeyEscape)
	keys := append([]term.Key{term.KeyDown, ' ', 'a', '/', '1', term.KeyBackspace, term.KeyEscape, '/'}, long...)
	if a := allocs.In(50, func() {
		for _, k := range keys {
			w.Event(term.Event{Kind: term.KindKey, Key: k})
		}
	}); a != 0 {
		t.Errorf("%v allocs for the keys", a)
	}
}

// TestChooseSmall: any window: nothing panics, the question is seen, and from three rows on so is the option marked.
func TestChooseSmall(t *testing.T) {
	for cols := 1; cols < 50; cols++ {
		for rows := 1; rows < 12; rows++ {
			for _, w := range []ui.Widget{&ui.Confirm{Question: "Q uestion"}, &ui.Select{Question: "Q uestion", Options: zones(9), Default: 7},
				&ui.MultiSelect{Question: "Q uestion", Options: zones(9)}} {
				s := testkit.Full(w, cols, rows)
				got := s.Text()
				if cols > 4 && !strings.Contains(got, "Q") || cols > 12 && rows > 2 && !strings.ContainsAny(got, "●›") && !strings.Contains(got, "Yes") {
					t.Fatalf("%T, %d by %d:\n%s", w, cols, rows, got)
				}
			}
		}
	}
}

func BenchmarkSelect(b *testing.B) {
	s := testkit.Full(&ui.Select{Question: "Which region?", Options: zones(1000)}, 80, 24)
	f := s.Frames()
	b.ReportAllocs()
	for b.Loop() {
		f()
	}
}

func BenchmarkFilter(b *testing.B) {
	w := &ui.Select{Question: "Which region?", Options: zones(10000)}
	w.Event(term.Event{Kind: term.KindKey, Key: '/'})
	b.ReportAllocs()
	for b.Loop() {
		w.Event(term.Event{Kind: term.KindKey, Key: '9'})
		w.Event(term.Event{Kind: term.KindKey, Key: term.KeyBackspace})
	}
}

// TestStepFrame: a long question is all there, broken at spaces; the foot counts what is not in view; without the keys
// there are no hints.
func TestStepFrame(t *testing.T) {
	w := &ui.Select{Question: "Which of these many regions is to be used?", Options: zones(20), Default: 3}
	s := testkit.InPlace(w, 28, 30)
	has(t, s, "◆  Which of these many\n│  regions is to be used?\n│  ○ Zone 0\n", "╰  4/20 · enter select")
	s = testkit.InPlace(&ui.Select{Question: "Which?", Options: zones(3)}, 60, 30)
	if strings.Contains(s.Text(), "1/3") {
		t.Errorf("counts what is all in view:\n%s", s.Text())
	}
	c := draw.NewScreen(60, 5)
	f := ui.NewFrame(c, &s.Look, 0)
	f.Draw(s.W, layout.Rect{W: 60, H: 5}, false)
	if got := string(c.AppendRow(nil, 4)); got != "╰" {
		t.Errorf("hints for keys that go elsewhere: %q", got)
	}
}

// TestChooseReach: every option, and why it is off, can be brought into view.
func TestChooseReach(t *testing.T) {
	for _, off := range [][]int{{0, 10, 11}, {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}} {
		o := zones(12)
		for _, i := range off {
			o[i].Off, o[i].Note = true, fmt.Sprint("why ", i, ".")
		}
		for _, w := range []ui.Widget{&ui.Select{Question: "?", Options: o}, &ui.MultiSelect{Question: "?", Options: o}} {
			s := testkit.Full(w, 60, 6) // (one with nothing to choose is seen in a pane alone)
			seen := s.Text()
			has(t, s, "/12")
			for range 12 {
				s.Key(term.KeyDown)
				seen += s.Text()
			}
			for _, i := range off {
				if !strings.Contains(seen, fmt.Sprint("why ", i, ".")) {
					t.Errorf("%T: the reason of %d is never seen", w, i)
				}
			}
		}
	}
}

// TestFilterMark: the mark the user set is there again after a filter that did not let it through.
func TestFilterMark(t *testing.T) {
	w := &ui.Select{Question: "?", Options: zones(10), Default: 7}
	s := testkit.InPlace(w, 60, 60)
	for _, f := range []string{"/q", "/3"} { // nothing; another
		s.Type(f)
		s.Key(term.KeyEscape)
		has(t, s, "● Zone 7")
	}
	s.Type("/3")
	s.Key(term.KeyDown) // one shown: nowhere to go, no mark of the user's
	s.Key(term.KeyEscape)
	if s.Key(term.KeyEnter); w.Chosen() != 7 {
		t.Errorf("%d", w.Chosen())
	}
}

// TestChooseNone: a MultiSelect that cannot be answered ends and says why; one that may be empty is answered none.
func TestChooseNone(t *testing.T) {
	o := []ui.Option{{Name: "a"}, {Name: "b", Off: true}}
	s := testkit.InPlace(&ui.MultiSelect{Question: "?", Options: o, Min: 2}, 60, 24)
	if s.Result != ui.GaveUp {
		t.Error("asked, and no answer will do")
	}
	s = testkit.Full(&ui.MultiSelect{Question: "?", Options: o, Min: 2}, 60, 6)
	if s.Key(term.KeyEnter) != ui.GaveUp {
		t.Error("refused for ever")
	}
	has(t, s, "only 1 can be chosen, 2 are needed")
	w := &ui.MultiSelect{Question: "?", Options: o[1:]}
	if s = testkit.InPlace(w, 60, 24); s.Result != ui.Finished || len(w.Chosen()) != 0 {
		t.Error("asked, where the answer can only be none")
	}
	w = &ui.MultiSelect{Question: "?", Options: o[1:]}
	s = testkit.Full(w, 60, 5) // in a pane
	if strings.Contains(s.Text(), "space") || strings.Contains(s.Text(), "a all") {
		t.Errorf("hints for what does nothing:\n%s", s.Text())
	}
	if s.Key(term.KeyEnter) != ui.Finished || len(w.Chosen()) != 0 {
		t.Error("not none")
	}
	has(t, s, "│  none")
}

// TestChooseOver: nothing after the answer changes it.
func TestChooseOver(t *testing.T) {
	sel, many, sure := &ui.Select{Options: zones(3)}, &ui.MultiSelect{Options: zones(3)}, &ui.Confirm{Default: true}
	for _, w := range []ui.Widget{sel, many, sure} {
		for _, k := range []term.Key{term.KeyEnter, term.KeyDown, ' ', 'n', term.KeyEnter, term.KeyEscape} {
			if r := w.Event(term.Event{Kind: term.KindKey, Key: k}); r != ui.Finished {
				t.Errorf("%T: %v", w, r)
			}
		}
	}
	if sel.Chosen() != 0 || many.Chosen() != nil || !sure.Yes() {
		t.Errorf("%d %v %v", sel.Chosen(), many.Chosen(), sure.Yes())
	}
}

// TestChooseNarrow: what must not be lost where there is little room: why an option is off, the filter as it is typed,
// how many there are of a long answer.
func TestChooseNarrow(t *testing.T) {
	o := []ui.Option{{Name: "South America, second", Note: "no room left", Off: true}, {Name: "South America, first", Note: "120 ms"},
		{Name: "x", Note: "closed for repairs until the end of the winter", Off: true}}
	s := testkit.InPlace(&ui.Select{Question: "Which?", Options: o}, 40, 24)
	has(t, s, "no room left", "– x  closed for repairs")
	s = testkit.InPlace(&ui.Select{Question: "Which?", Options: []ui.Option{{Name: "Large, dedicated", Note: "not in this region", Off: true}}}, 41, 24)
	has(t, s, "…  not in this region\n")
	s = testkit.Full(&ui.Select{Question: "Which?", Options: o}, 40, 3)
	s.Type("/sou")
	has(t, s, "◆  Which?", "/ sou   ", "● South")
	w := &ui.MultiSelect{Question: "Which?", Options: zones(200)}
	s = testkit.InPlace(w, 60, 24)
	s.Type("a")
	s.Key(term.KeyEnter)
	got := strings.Join(strings.Fields(strings.ReplaceAll(s.Text(), "│", "")), " ")
	i := strings.LastIndex(got, ", and ")
	if n := strings.Count(s.Text(), "\n"); n != 4 || i < 0 {
		t.Fatalf("%d rows:\n%s", n, s.Text())
	}
	var left int
	fmt.Sscanf(got[i:], ", and %d more", &left)
	if shown := strings.Count(got[:i], "Zone"); shown+left != 200 || shown < 10 || len(w.Chosen()) != 200 {
		t.Errorf("%d shown, %d more", shown, left)
	}
	many := &ui.MultiSelect{Question: "Which?", Options: []ui.Option{{Name: strings.Repeat("long ", 90), On: true}, {Name: "b", On: true}}}
	s = testkit.InPlace(many, 60, 24)
	s.Key(term.KeyEnter)
	has(t, s, "│  2 chosen\n")
	one := &ui.Select{Question: "Which?", Options: many.Options}
	s = testkit.InPlace(one, 60, 24)
	if s.Key(term.KeyEnter); strings.Count(s.Text(), "\n") != 4 || !strings.Contains(s.Text(), "…") {
		t.Errorf("%s", s.Text())
	}
}

// TestFilterRow: a filter that is kept has no cursor, one that is typed goes before the count where there is no room for
// both, and it ends at its most bytes.
func TestFilterRow(t *testing.T) {
	w := &ui.MultiSelect{Question: "?", Options: zones(3)}
	s := testkit.InPlace(w, 60, 24)
	s.Type("/zone")
	if _, _, ok := s.Caret(); !ok {
		t.Error("no cursor where the filter is typed")
	}
	s.Key(term.KeyKPEnter)
	if _, _, ok := s.Caret(); ok || s.Result != ui.Used {
		t.Error("a cursor in a filter that is kept")
	}
	has(t, s, "/ zone   3 of 3")
	s = testkit.InPlace(&ui.Select{Question: "?", Options: zones(3)}, 19, 24)
	s.Type("/zone 1")
	if got := s.Text(); !strings.Contains(got, "/ zone 1\n") {
		t.Errorf("%s", got)
	}
	long := strings.Repeat("a", 200)
	one := &ui.Select{Question: "?", Options: []ui.Option{{Name: strings.Repeat("a", 128)}}}
	s = testkit.InPlace(one, 60, 24)
	s.Type("/")
	s.Paste(long)
	if s.Key(term.KeyKPEnter) != ui.Finished { // 128 of them fit, and are found
		t.Error("the filter took more than its most")
	}
	c := &ui.Confirm{Question: "?", Default: true}
	if s = testkit.InPlace(c, 60, 24); s.Key(term.KeyKPEnter) != ui.Finished || !c.Yes() {
		t.Error("the keypad's Enter")
	}
}
