package ui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// stage draws w on cols by rows; the look has colour or none.
type stage struct {
	w    Widget
	s    *draw.Screen
	look Look
	now  int64
	next int64
}

// newStage has lines between the panes and buttons in brackets, as where there are no colours to fill them with: they are seen in a frame's text.
func newStage(w Widget, cols, rows int) *stage {
	lined := Dark
	lined.Panel, lined.Quiet = draw.Style{}, draw.Style{}
	return &stage{w: w, s: draw.NewScreen(cols, rows), look: Look{Theme: &lined, Glyphs: &Unicode}}
}

func (g *stage) rows() []string {
	g.s.Clear()
	g.next = never
	f := NewFrame(g.s, &g.look, g.now)
	f.next = &g.next
	g.w.Draw(&f)
	return screenText(g.s)
}

func (g *stage) text() string { return strings.Join(g.rows(), "\n") }

func (g *stage) key(k term.Key, mod ...term.Mod) Result {
	g.rows()
	ev := key(k)
	for _, m := range mod {
		ev.Mod |= m
	}
	return g.w.Event(ev)
}

func (g *stage) mouse(ty term.Type, b uint8, x, y int) Result {
	g.rows()
	return g.w.Event(term.Event{Kind: term.KindMouse, Type: ty, Button: b, X: x, Y: y})
}

func (g *stage) styled(y int) string { return string(g.s.AppendStyled(nil, y)) }

// box is a note that ignores Esc and what is no letter of its own.
type box struct {
	note
	own string
}

func (b *box) Event(ev term.Event) Result {
	if ev.Kind == term.KindKey && (ev.Key > 126 || !strings.ContainsRune(b.own, rune(ev.Key))) {
		return Ignored
	}
	return b.note.Event(ev)
}

func (b *box) Keys(dst []Binding) []Binding {
	for _, r := range b.own {
		dst = append(dst, Binding{Keys: [4]Stroke{{Key: term.Key(r)}}, Hint: Hint{string(r), "own " + string(r)}})
	}
	return dst
}

func newBox(name, own string) *box { return &box{note: note{name: name}, own: own} }

func TestTabs(t *testing.T) {
	a, b, c := newBox("A", "2"), newBox("B", ""), newBox("C", "")
	tabs := &Tabs{Tabs: []Tab{{"app", a}, {"prod", b}, {"logs", c}}, Note: "healthy", State: Done}
	g := newStage(tabs, 40, 5)
	if r := g.rows(); r[0] != "  app  prod  logs             ✓ healthy" || r[1] != "A" {
		t.Errorf("%q", r)
	}
	if g.key('2'); tabs.At() != 0 || string(a.keys) != "2" {
		t.Error("the tab took a key of what it shows")
	}
	for _, s := range []struct {
		k   term.Key
		mod term.Mod
		at  int
		r   Result
	}{{'3', 0, 2, Used}, {']', 0, 0, Used}, {'[', 0, 2, Used}, {'2', 0, 1, Used}, {'4', 0, 1, Ignored}, {'9', 0, 1, Ignored},
		{term.KeyPageDown, term.ModCtrl, 2, Used}, {term.KeyPageUp, term.ModCtrl, 1, Used}, {'x', 0, 1, Ignored}} {
		if r := g.key(s.k, s.mod); r != s.r || tabs.At() != s.at {
			t.Errorf("%v: %d, at %d", s, r, tabs.At())
		}
	}
	if r := g.rows(); r[1] != "B" || a.focus && !b.focus {
		t.Errorf("%q", r)
	}
	g.mouse(term.Press, 0, 14, 0)
	if g.mouse(term.Press, 0, 5, 3); tabs.At() != 2 || c.at != [2]int{5, 2} {
		t.Errorf("a press: at %d, %v", tabs.At(), c.at)
	}
	// no room: the tab shown always is, and a mark where there are more
	for _, v := range []struct {
		w, at int
		want  string
	}{{12, 0, "  app      …"}, {12, 2, "… logs"}, {5, 1, "…   …"}, {17, 1, "… prod  logs"}} {
		g := newStage(tabs, v.w, 3)
		tabs.Show(v.at)
		if r := g.rows(); r[0] != v.want {
			t.Errorf("%d: %q, want %q", v.w, r[0], v.want)
		}
	}
	if (&Tabs{}).Event(key('1')) != Ignored || newStage(&Tabs{}, 4, 2).text() != "\n" {
		t.Error("no tabs")
	}
}

func nested(l, m, a, b Widget) *Split {
	return NewSplit(Pane{Panes: []Pane{
		{Title: "Left", W: l, Size: layout.Track{Basis: 12}},
		{Down: true, Panes: []Pane{{Title: "Main", W: m}, {Panes: []Pane{{Title: "A", W: a}, {Title: "B", W: b}}}}},
	}})
}

func TestSplit(t *testing.T) {
	w := []*box{newBox("l", "z"), newBox("m", ""), newBox("a", ""), newBox("b", "")}
	s := nested(w[0], w[1], w[2], w[3])
	g := newStage(s, 37, 8)
	want := `
─› Left ────┬── Main ────────────────
l           │m
            │
            │========================
            ├── A ───────┬── B ──────
            │a           │b
============│============│===========
────────────┴────────────┴───────────`[1:]
	if got := g.text(); got != want {
		t.Errorf("\n%s\nwant\n%s", got, want)
	}
	if g.key('z'); string(w[0].keys) != "z" || s.zoom {
		t.Error("the pane's own key taken")
	}
	g.key(term.KeyTab)
	g.key(term.KeyTab)
	if s.Focus() != 2 || g.key('z') != Used {
		t.Error("the focus")
	}
	if r := g.rows(); r[0] != "─› A 3/4 "+strings.Repeat("─", 28) || r[1] != "a" || !w[2].focus {
		t.Errorf("zoomed %q", r)
	}
	if g.mouse(term.Press, 0, 20, 2); w[3].at != [2]int{} || w[2].at != [2]int{20, 1} {
		t.Error("a pane that is not shown has the mouse")
	}
	if g.key(term.KeyTab); !strings.HasPrefix(g.text(), "─› B 4/4 ") {
		t.Error("zoomed, Tab does not show the next")
	}
	g.key('z')
	width := func(i int) int { g.rows(); return s.n[s.leaf[i]].r.W }
	height := func(i int) int { g.rows(); return s.n[s.leaf[i]].r.H }
	// from B: < > move the line between A and B, - + the one over both
	if was := width(3); g.key('<') != Used || width(3) != was+2 || g.key(term.KeyRight, term.ModShift) != Used || width(3) != was {
		t.Errorf("< >: %d", width(3))
	}
	if was := height(3); g.key('-') != Used || height(3) != was+1 || g.key('+') != Used || height(3) != was {
		t.Errorf("- +: %d", height(3))
	}
	s.SetFocus(0)
	if g.key('-') != Ignored || g.key('>') != Used || width(0) != 14 {
		t.Errorf("Left has no line across, and %d columns", width(0))
	}
	for range 40 { // as far as all stay worth showing
		g.key('>')
	}
	if width(0) != 19 || width(2) != 8 || width(3) != 8 || s.alone {
		t.Errorf("moved to the end: %d %d %d", width(0), width(2), width(3))
	}
	for range 40 {
		g.key('<')
	}
	if width(0) != 8 {
		t.Errorf("moved back: %d", width(0))
	}
}

// TestSplitShares: what a person made of the shares holds in a window of another size, and a pane of fixed cells keeps them.
func TestSplitShares(t *testing.T) {
	s := NewSplit(Pane{Panes: []Pane{{Title: "a", W: newBox("", ""), Size: layout.Cells(20)}, {Title: "b", W: newBox("", "")}, {Title: "c", W: newBox("", "")}}})
	g := newStage(s, 82, 6)
	s.SetFocus(1)
	for range 5 {
		g.key('>')
	}
	is := func(a, b, c int) {
		t.Helper()
		if g.rows(); s.n[1].r.W != a || s.n[2].r.W != b || s.n[3].r.W != c {
			t.Errorf("%d %d %d, want %d %d %d", s.n[1].r.W, s.n[2].r.W, s.n[3].r.W, a, b, c)
		}
	}
	is(20, 40, 20)
	g.s = draw.NewScreen(142, 6)
	is(20, 80, 40)
}

func TestSplitMouse(t *testing.T) {
	w := []*box{newBox("l", ""), newBox("m", ""), newBox("a", ""), newBox("b", "")}
	s := nested(w[0], w[1], w[2], w[3])
	g := newStage(s, 40, 12)
	g.rows()
	left := &s.n[s.leaf[0]].r
	g.mouse(term.Press, 0, 12, 5)
	g.mouse(term.Motion, 32, 14, 5)
	if left.W != 14 {
		t.Errorf("on the way: %d", left.W)
	}
	if g.mouse(term.Release, 0, 16, 9); left.W != 16 || s.drag != 0 {
		t.Errorf("let go: %d", left.W)
	}
	if g.mouse(term.Release, 0, 20, 9); left.W != 16 {
		t.Error("moved without being held")
	}
	// the title of A stands on the line under Main: a press gives A the keys, a pull moves the line
	r := s.n[s.leaf[2]].r
	g.mouse(term.Press, 0, r.X+4, r.Y)
	if g.mouse(term.Release, 0, r.X+4, r.Y); s.Focus() != 2 || s.n[s.leaf[2]].r != r {
		t.Error("a press on a title")
	}
	g.mouse(term.Press, 0, r.X+4, r.Y)
	if g.mouse(term.Release, 0, r.X+4, r.Y-2); s.n[s.leaf[2]].r.Y != r.Y-2 {
		t.Error("the line across did not follow")
	}
	// a drag whose end never came (a dialog over it) is over with the next press
	g.mouse(term.Press, 0, left.W, 5)
	g.mouse(term.Press, 0, 2, 5)
	if g.mouse(term.Release, 0, 30, 5); left.W != 16 {
		t.Errorf("a lost drag moves the line: %d", left.W)
	}
	if g.mouse(term.Press, 64, 25, 2); s.Focus() != 0 {
		t.Error("the wheel moves the focus")
	}
}

// TestSplitRandom: whatever the panes and the window: no pane over another or outside, the one with the keys seen, every line's
// arms met by its neighbour's, and no window where moving a line by the keys makes the panes give way to one alone.
func TestSplitRandom(t *testing.T) {
	arms := map[rune]int{'│': 3, '─': 12, '┬': 14, '┴': 13, '├': 11, '┤': 7, '┼': 15} // up 1, down 2, left 4, right 8
	rnd := rand.New(rand.NewPCG(5, 6))
	for range 1500 {
		n := 0
		var make func(deep int) Pane
		make = func(deep int) Pane {
			p := Pane{Down: rnd.IntN(2) == 0}
			switch n := 3 + rnd.IntN(20); rnd.IntN(6) {
			case 0:
				p.Size = layout.Cells(n)
			case 1:
				p.Size = layout.Track{Basis: n}
			case 2:
				p.Size = layout.Track{Basis: n, Min: rnd.IntN(n), Max: n + 1 + rnd.IntN(9)}
			case 3:
				p.Size = layout.Track{Grow: 1 + rnd.IntN(3), Min: rnd.IntN(9)}
			case 4:
				p.Size = layout.Track{Grow: 1, Max: n + 9}
			}
			if deep == 0 || rnd.IntN(3) == 0 {
				p.W, p.Title = newBox("", ""), [...]string{"", "a", "Logs of the api service", "日本語のログ", "é 日 x"}[rnd.IntN(5)]
				n++
				return p
			}
			for range 1 + rnd.IntN(3) {
				p.Panes = append(p.Panes, make(deep-1))
			}
			return p
		}
		s := NewSplit(make(3))
		limits, was := [][]layout.Track{}, []int{}
		for i := range s.n {
			limits = append(limits, append([]layout.Track(nil), s.n[i].tracks...))
		}
		cols, rows := 1+rnd.IntN(120), 1+rnd.IntN(40)
		for _, l := range s.leaf {
			s.g.w[s.n[l].leaf] = blankWidget{}
		}
		g := newStage(s, cols, rows)
		s.SetFocus(rnd.IntN(n))
		for range 6 {
			text := g.rows()
			alone := s.alone
			if !s.alone {
				for i, a := range s.leaf {
					ra := s.n[a].r
					if ra.W < 1 || ra.H < 1 || ra.X+ra.W > cols || ra.Y+ra.H > rows {
						t.Fatalf("pane %d at %v of %d by %d", i, ra, cols, rows)
					}
					for _, b := range s.leaf[:i] {
						if x := ra.Intersect(s.n[b].r); x.W > 0 && x.H > 0 {
							t.Fatalf("%v and %v", ra, s.n[b].r)
						}
					}
				}
				grid := [][]rune{}
				for _, l := range text {
					var row []rune
					for _, r := range l {
						row = append(row, r)
						for range draw.SafeWidth(string(r)) - 1 {
							row = append(row, 0)
						}
					}
					grid = append(grid, append(row, []rune(strings.Repeat(" ", cols-len(row)))...))
				}
				words := map[[2]int]bool{}
				for _, l := range s.leaf {
					n := &s.n[l]
					for x := n.t0; x < n.t1; x++ {
						words[[2]int{x, n.r.Y}] = true
					}
					if w := draw.SafeWidth(n.title); w > 0 && w <= n.r.W-5 {
						got := strings.ReplaceAll(string(grid[n.r.Y][n.r.X+2:n.r.X+w+4]), "\x00", "")
						if got != " "+n.title+" " {
							t.Fatalf("title %q of %q:\n%s", got, n.title, strings.Join(text, "\n"))
						}
					}
				}
				at := func(x, y int) int {
					if x < 0 || y < 0 || x >= cols || y >= rows || words[[2]int{x, y}] {
						return -1
					}
					return arms[grid[y][x]]
				}
				for y := range rows {
					for x := range cols {
						a := at(x, y)
						if a <= 0 {
							continue
						}
						if d := at(x, y+1); d >= 0 && (a&2 != 0) != (d&1 != 0) {
							t.Fatalf("(%d, %d) and below:\n%s", x, y, strings.Join(text, "\n"))
						}
						if d := at(x+1, y); d >= 0 && a&8 != 0 && d&4 == 0 || d > 0 && d&4 != 0 && a&8 == 0 {
							t.Fatalf("(%d, %d) and right:\n%s", x, y, strings.Join(text, "\n"))
						}
					}
				}
			}
			sizes := func(now bool) (all []int) {
				for i := range s.n {
					for k := range s.n[i].rects {
						all = append(all, s.n[i].size(k))
						if tr := &limits[i][k]; now && len(was) > 0 && all[len(all)-1] != was[len(all)-1] { // moved: within its limits
							if w := all[len(all)-1]; w < tr.Min || tr.Max > 0 && k < len(s.n[i].rects)-1 && w > max(tr.Max, was[len(all)-1]) {
								t.Fatalf("%d cells, was %d: %+v", w, was[len(all)-1], *tr)
							}
						}
					}
				}
				return all
			}
			was = sizes(false)
			g.key([]term.Key{'<', '>', '-', '+', term.KeyTab}[rnd.IntN(5)])
			if g.rows(); s.alone != alone {
				t.Fatalf("moving a line changed how many panes are seen: %d by %d, was %v, %v\nlimits %+v\nnow %+v", cols, rows, was, sizes(false), limits, s.n)
			}
			if !alone {
				sizes(true)
			}
		}
	}
}

type blankWidget struct{}

func (blankWidget) Height(int) (int, int)   { return 1, 1 }
func (blankWidget) Draw(*Frame)             {}
func (blankWidget) Event(term.Event) Result { return Ignored }

func TestDialog(t *testing.T) {
	base := newBox("base", "")
	st := &Stack{Base: base}
	y := &YesNo{Text: "It is answering 3 requests, and no other has started.", Yes: "Stop", No: "Keep"}
	d := &Dialog{Title: "Stop api?", W: y}
	g := newStage(st, 50, 12)
	for _, v := range []struct {
		keys []term.Key
		want Result
		open bool
	}{
		{[]term.Key{term.KeyEnter}, GaveUp, false}, {[]term.Key{term.KeyTab, term.KeyEnter}, Finished, false}, {[]term.Key{'y'}, Finished, false},
		{[]term.Key{'n'}, GaveUp, false}, {[]term.Key{term.KeyEscape}, GaveUp, false}, {[]term.Key{term.KeyLeft, term.KeyRight, term.KeyEnter}, GaveUp, false},
		{[]term.Key{'x'}, 9, true},
	} {
		got := Result(9)
		st.Push(d, func(r Result) { got = r })
		for _, k := range v.keys {
			g.key(k)
		}
		if got != v.want || st.Len() > 0 != v.open {
			t.Errorf("%v: %d, %d over", v.keys, got, st.Len())
		}
	}
	if s := g.text(); !strings.Contains(s, "Stop api?") || !strings.Contains(s, "  [ Stop ]  › [ Keep ]") || !strings.Contains(s, "has started.") {
		t.Errorf("%s", s)
	}
	if y.Default = true; !strings.Contains(g.text(), "› [ Stop ]    [ Keep ]") {
		t.Errorf("%s", g.text())
	}
	y.Default = false
	got := Result(9)
	st.over[0].done = func(r Result) { got = r }
	for y, l := range g.rows() { // the mouse on the button, wherever it stands
		if x := strings.Index(l, "Stop ]  ›"); x >= 0 {
			g.mouse(term.Press, 0, x, y)
		}
	}
	if got != Finished {
		t.Errorf("a press on Stop: %d", got)
	}
	// small windows: the buttons are always seen
	st = &Stack{Base: blankWidget{}}
	st.Push(d, nil)
	for h := 1; h < 9; h++ {
		s := newStage(st, 50, h).text()
		if _, after, ok := strings.Cut(s, "› [ Keep ]"); !ok || strings.TrimSpace(strings.SplitN(after, "\n", 2)[0]) != "" {
			t.Errorf("%d rows:\n%s", h, s)
		}
	}
	// around a widget that has no use for Esc, Esc closes
	if d := (&Dialog{W: newBox("", "")}); d.Event(key(term.KeyEscape)) != GaveUp || d.Event(key('x')) != Ignored {
		t.Error("Esc does not close a dialog")
	}
}

// TestHelp: the row of hints and the help are the tables of what has the keys, none that never gets there.
func TestHelp(t *testing.T) {
	a, b := newBox("a", "zq"), newBox("b", "")
	st := &Stack{Hints: true, Base: NewSplit(Pane{Panes: []Pane{{Title: "a", W: a}, {Title: "b", W: b}}})}
	g := newStage(st, 70, 16)
	last := func() string { r := g.rows(); return r[len(r)-1] }
	if s := last(); s != " z own z · q own q · tab pane"+strings.Repeat(" ", 34)+"? help" {
		t.Errorf("%q", s)
	}
	g.key(term.KeyTab)
	if s := last(); !strings.HasPrefix(s, " tab pane ") {
		t.Errorf("the other pane's: %q", s)
	}
	g.key(term.KeyTab)
	if g.key('?') != Used || st.Len() != 1 {
		t.Fatal("no help")
	}
	s := g.text()
	if !strings.Contains(s, "own z") || strings.Contains(s, "zoom") || !strings.Contains(s, "< >  width") || strings.Contains(s, "? help") {
		t.Errorf("%s", s)
	}
	g.key('?')
	if st.Len() != 0 || len(a.keys) != 0 {
		t.Error("? does not close it")
	}
	// over a dialog: its keys
	st.Push(&Dialog{Title: "Sure?", W: &YesNo{}}, nil)
	if g.key('?'); st.Len() != 2 || !strings.Contains(g.text(), "enter  select") {
		t.Errorf("%s", g.text())
	}
	g.key(term.KeyEscape)
	g.key('n')
	// a window too low: scrolled, to the end
	g = newStage(st, 70, 8)
	g.key('?')
	for range 20 {
		g.key(term.KeyDown)
	}
	if s := g.text(); !strings.Contains(s, "width") || !strings.Contains(s, "the end") || !strings.Contains(s, "↑↓ scroll") {
		t.Errorf("%s", s)
	}
	g.key(term.KeyEscape)
	if st.Hints = false; g.key('?') != Ignored || strings.Contains(g.text(), "tab pane") {
		t.Error("the help where no hints are wanted")
	}
}

// TestPaneKeys: the log view and the dashboard use exactly the keys their tables have, and leave the rest to who holds them.
func TestPaneKeys(t *testing.T) {
	v := NewLogView(10, 1000)
	d := new(Dash)
	for name, w := range map[string]Widget{"logs": v, "dash": d} {
		table := w.(Keyed).Keys(nil)
		for k := term.Key(' '); k < term.KeyEscape+40; k++ {
			if k == 0x7f {
				k = term.KeyEscape
			}
			for _, m := range []term.Mod{0, term.ModShift, term.ModCtrl, term.ModAlt} {
				ev := key(k)
				ev.Mod = m
				if ev.Key == 'c' && m == term.ModCtrl {
					continue // the host's
				}
				_, ok := Match(table, ev)
				if r := w.Event(ev); (r != Ignored) != ok {
					t.Errorf("%s: %v with %v: %d, in the table %v", name, k, m, r, ok)
				}
				if v.mode != modeView { // out of the search and the help
					w.Event(key(term.KeyEscape))
				}
				d.help = false
			}
		}
	}
	v.Event(key('/'))
	if k := v.Keys(nil); !k[0].Text || k[1].Hint.Word != "find" {
		t.Error("the search's keys")
	}
	v.Event(key(term.KeyEscape))
	// in a Stack with hints they show none of their own, and ? is the Stack's
	st := &Stack{Hints: true, Base: v}
	g := newStage(st, 80, 12)
	if s := g.text(); strings.Count(s, "search") != 1 || g.key('?') != Used || st.Len() != 1 || v.mode != modeView {
		t.Errorf("%s", s)
	}
}

func TestToast(t *testing.T) {
	b := newBox("base", "")
	st := &Toast{W: &Stack{Hints: true, Base: b}}
	g := newStage(st, 60, 8)
	g.now = 1e9
	if g.rows(); g.next != never {
		t.Error("a clock without a message")
	}
	st.Show(Done, "saved")
	st.Show(Failed, "not sent")
	g.now = 5e9 // the time counts from when it is seen
	if r := g.rows(); !strings.HasSuffix(r[7], "✗ not sent") || !strings.HasSuffix(r[6], "✓ saved") || r[0] != "base" || !strings.HasSuffix(r[5], "? help") || g.next != 9e9 {
		t.Errorf("%q next %d", r, g.next)
	}
	if g.key('x') != Ignored || g.key(term.KeyEnter) != Ignored {
		t.Error("a message took a key")
	}
	g.now = 9e9
	if s := g.text(); strings.Contains(s, "saved") || !strings.Contains(s, "not sent") || g.next != 13e9 {
		t.Errorf("%s next %d", s, g.next)
	}
	g.now = 13e9
	if s := g.text(); strings.Contains(s, "sent") || g.next != never {
		t.Errorf("%s next %d", s, g.next)
	}
	for i := range 5 {
		st.Show(Running, fmt.Sprint("m", i))
	}
	g = newStage(st, 60, 12)
	if s := g.text(); strings.Contains(s, "m1") || !strings.Contains(s, "m2") || !strings.Contains(s, "m4") {
		t.Errorf("%s", s)
	}
	st.Show(Done, strings.Repeat("a long word and more ", 20))
	for c := 1; c < 60; c += 7 {
		for r := 1; r < 9; r++ {
			newStage(st, c, r).rows()
		}
	}
}

// TestAppNoColor: which pane, tab and button is the one is told without colour, and a message from what is below it.
func TestAppNoColor(t *testing.T) {
	s := nested(newBox("", ""), newBox("", ""), newBox("", ""), newBox("", ""))
	tabs := &Tabs{Tabs: []Tab{{"one", s}, {"two", newBox("", "")}}}
	y := &YesNo{}
	see := func(w Widget) string {
		g := newStage(w, 60, 12)
		g.s.Color = false
		var b strings.Builder
		for i := range g.rows() {
			b.WriteString(g.styled(i))
		}
		return b.String()
	}
	seen := map[string]string{}
	add := func(what string, w Widget) {
		b := see(w)
		if other, ok := seen[b]; ok {
			t.Errorf("%s looks as %s", what, other)
		}
		if strings.Contains(b, "[3") || strings.Contains(b, "[4") && !strings.Contains(b, "[4m") {
			t.Errorf("%s: a colour", what)
		}
		seen[b] = what
	}
	for i := range 4 {
		s.SetFocus(i)
		add(fmt.Sprint("focus ", i), tabs)
	}
	s.zoom = true
	add("zoomed", tabs)
	tabs.Show(1)
	add("tab two", tabs)
	add("no", y)
	y.turned = true
	add("yes", y)
	for _, st := range []State{Running, Done, Failed, Waiting} {
		m := &Toast{W: tabs}
		m.Show(st, "words")
		add(fmt.Sprint("message ", st), m)
	}
}

// TestAppZeroAlloc: neither a frame nor a key of an application with all of these allocates, the help's opening included.
func TestAppZeroAlloc(t *testing.T) {
	d, v := new(Dash), NewLogView(100, 1<<16)
	fillDash(d, 3)
	v.Add(nil, []byte("a line"), false)
	sp := nested(d, v, newBox("a", ""), newBox("b", ""))
	st := &Stack{Hints: true, Base: &Tabs{Tabs: []Tab{{"app", sp}, {"logs", v}}, Note: "fine", State: Done}}
	to := &Toast{W: st}
	dlg := &Dialog{Title: "Sure?", W: &YesNo{Text: "Some words that take more than a row of a dialog as wide as this one is, or two."}}
	s := draw.NewScreen(120, 40)
	look, f := Look{Theme: &Dark, Glyphs: &Unicode}, new(Frame)
	now := int64(1)
	step := func() {
		s.Clear()
		*f = NewFrame(s, &look, now)
		to.Draw(f)
		now += 5e8
	}
	all := func() {
		for _, k := range [...]term.Key{term.KeyTab, '>', '<', '-', 'z', 'z', '?', term.KeyDown, term.KeyEscape, ']', '1'} {
			to.Event(key(k))
			step()
		}
		for _, e := range [...]term.Event{{Kind: term.KindMouse, X: 12, Y: 9}, {Kind: term.KindMouse, X: 14, Y: 9, Type: term.Release}} {
			to.Event(e)
			step()
		}
		to.Show(Done, "a message")
		st.Push(dlg, nil)
		step()
		to.Event(key(term.KeyTab))
		to.Event(key(term.KeyEnter))
		step()
	}
	all() // the help's room is made once
	if n := allocs.In(allocs.Frames/15, all); n != 0 {
		t.Errorf("%v allocs", n)
	}
}

func BenchmarkAppFrame(b *testing.B) {
	d, v := new(Dash), NewLogView(1000, 1<<20)
	fillDash(d, 3)
	for i := range 200 {
		v.Add(nil, fmt.Appendf(nil, "GET /items/%d 200 12ms", i), false)
	}
	to := &Toast{W: &Stack{Hints: true, Base: &Tabs{Tabs: []Tab{{"app", nested(d, v, newBox("a", ""), newBox("b", ""))}, {"logs", v}}}}}
	s := draw.NewScreen(120, 40)
	look, f := Look{Theme: &Dark, Glyphs: &Unicode}, new(Frame)
	b.ReportAllocs()
	for b.Loop() {
		s.Clear()
		*f = NewFrame(s, &look, 0)
		to.Draw(f)
	}
}

// TestTabsShrunk: a program may take tabs away at any time.
func TestTabsShrunk(t *testing.T) {
	last := newBox("", "")
	tabs := &Tabs{Tabs: []Tab{{"a", last}, {"b", newBox("", "")}, {"c", newBox("", "")}}}
	g := newStage(tabs, 30, 4)
	tabs.Show(2)
	g.rows()
	if k := tabs.Keys(nil); k[0].Hint.Key != "1-3" {
		t.Errorf("%q", k[0].Hint.Key)
	}
	tabs.Tabs = tabs.Tabs[:1]
	if tabs.At() != 0 {
		t.Error("At is past the last")
	}
	if tabs.Keys(nil); tabs.Event(key('x')) != Ignored || string(last.keys) != "" {
		t.Error("a key")
	}
	tabs.Show(0)
	tabs.Tabs = nil
	tabs.Keys(nil)
	tabs.Event(term.Event{Kind: term.KindMouse})
}

// asks takes every character as text, tells so where keyed, and draws its own hints, as a question does.
type asks struct{ got string }

func (a *asks) Height(int) (int, int) { return 1, 2 }
func (a *asks) Draw(f *Frame) {
	f.S.Text(0, 0, a.got, draw.Style{})
	f.Hints(0, f.H-1, asksKeys)
}
func (a *asks) Event(ev term.Event) Result {
	if ev.Key < term.KeyEscape {
		a.got += string(rune(ev.Key))
		return Used
	}
	return Ignored
}

var asksKeys = []Binding{{Text: true}, {Keys: [4]Stroke{{Key: term.KeyEnter}}, Hint: Hint{"enter", "answer"}}}

type keyedAsks struct{ asks }

func (a *keyedAsks) Keys(dst []Binding) []Binding { return append(dst, asksKeys...) }

// TestHintsOfText: while text is typed no letter is named as a key; of a widget that does not tell its keys, none is; and
// there is one row of hints, not two.
func TestHintsOfText(t *testing.T) {
	v := NewLogView(10, 1000)
	st := &Stack{Hints: true, Base: &Tabs{Tabs: []Tab{{"a", nested(v, newBox("", ""), newBox("", ""), newBox("", ""))}, {"b", v}}}}
	g := newStage(st, 100, 20)
	last := func() string { r := g.rows(); return strings.TrimSpace(r[len(r)-1]) }
	if s := last(); !strings.Contains(s, "tab pane · 1-2 tab") || !strings.HasSuffix(s, "? help") {
		t.Errorf("%q", s)
	}
	g.key('/')
	if s := last(); s != "enter find · esc cancel · tab pane" {
		t.Errorf("typing: %q", s)
	}
	for _, k := range []term.Key{'z', '1', '?', '<', ']'} {
		g.key(k)
	}
	if string(v.q[:v.nq]) != "z1?<]" || st.Len() != 0 {
		t.Errorf("typed %q", v.q[:v.nq])
	}
	g.key(term.KeyEscape)
	for _, x := range []struct {
		w    Widget
		want string
		rows int
	}{{&keyedAsks{}, "enter answer · esc close", 1}, {&asks{}, "", 1}} {
		st.Push(&Dialog{Title: "Name", W: x.w}, nil)
		if s := g.text(); last() != x.want || strings.Count(s, "enter answer") != x.rows {
			t.Errorf("%q in\n%s", last(), s)
		}
		if g.key('?'); st.Len() != 1 {
			t.Error("? typed opens the help")
		}
		g.key(term.KeyEscape)
	}
	g.key('z')
	if s := last(); !strings.Contains(s, "z all panes") || strings.Contains(s, "zoom") {
		t.Errorf("zoomed: %q", s)
	}
}

// TestHelpFirstFrame: what the help's own row names is what works in that very frame.
func TestHelpFirstFrame(t *testing.T) {
	st := &Stack{Hints: true, Base: newBox("", "abc")}
	g := newStage(st, 60, 16)
	g.key('?')
	for range 2 {
		if r := g.rows(); strings.TrimSpace(r[15]) != "esc close" {
			t.Errorf("%q", r[15])
		}
	}
}

func TestStackLayers(t *testing.T) {
	// ? on a dialog over the open help: one help, on top
	st := &Stack{Hints: true, Base: newBox("", "a")}
	g := newStage(st, 60, 16)
	g.key('?')
	st.Push(&Dialog{Title: "Sure?", W: &YesNo{}}, nil)
	g.key('?')
	if s := g.text(); st.Len() != 2 || strings.Count(s, "Keys") != 1 || !strings.Contains(s, "enter  select") {
		t.Errorf("%d layers\n%s", st.Len(), s)
	}
	g.key(term.KeyEscape)
	if g.key('n'); st.Len() != 0 {
		t.Errorf("%d left", st.Len())
	}
	// one that pushes the next in its Event, and ends
	var ended []string
	next := newBox("next", "")
	st = &Stack{Base: newBox("", "")}
	st.Push(pusher{newBox("first", ""), func() { st.Push(next, func(Result) { ended = append(ended, "next") }) }}, func(Result) { ended = append(ended, "first") })
	g = newStage(st, 60, 16)
	g.key('x')
	if st.Len() != 1 || fmt.Sprint(ended) != "[first]" {
		t.Fatalf("%d layers, ended %v", st.Len(), ended)
	}
	if st.Event(key('y')); len(next.keys) != 0 {
		t.Error("a key before a frame showed it")
	}
	if s := g.text(); !strings.Contains(s, "next") || strings.Contains(s, "first") {
		t.Errorf("%s", s)
	}
}

type pusher struct {
	*box
	push func()
}

func (p pusher) Event(term.Event) Result { p.push(); return Finished }

// TestStackKeys: a Stack within another tells its keys, and only the outer one shows them.
func TestStackKeys(t *testing.T) {
	in := &Stack{Hints: true, Base: newBox("", "a")}
	out := &Stack{Hints: true, Base: &Tabs{Tabs: []Tab{{"one", in}, {"two", newBox("", "")}}}}
	g := newStage(out, 60, 16)
	if s := g.text(); strings.Count(s, "own a") != 1 || strings.Count(s, "? help") != 1 || !strings.Contains(s, "1-2 tab") {
		t.Errorf("%s", s)
	}
	if g.key('?'); out.Len() != 1 || in.Len() != 0 {
		t.Error("whose help")
	}
	g.key(term.KeyEscape)
	in.Push(&Dialog{W: &YesNo{}}, nil)
	if s := g.text(); strings.Contains(s, "1-2 tab") || !strings.Contains(s, "y yes") {
		t.Errorf("a dialog has every key:\n%s", s)
	}
}

// TestSplitInner: Tab leaves a Split that is within a tab of a pane.
func TestSplitInner(t *testing.T) {
	two := func() *Split {
		s := NewSplit(Pane{Panes: []Pane{{W: newBox("", "")}, {W: newBox("", "")}}})
		s.Inner = true
		return s
	}
	a, b := two(), two()
	out := NewSplit(Pane{Panes: []Pane{{W: &Tabs{Tabs: []Tab{{"one", a}, {"two", newBox("", "")}}}}, {W: b}}})
	g := newStage(out, 80, 12)
	var at []string
	for range 5 {
		in := a
		if out.Focus() == 1 {
			in = b
		}
		at = append(at, fmt.Sprint(out.Focus(), in.Focus()))
		g.key(term.KeyTab)
	}
	if s := strings.Join(at, ", "); s != "0 0, 0 1, 1 0, 1 1, 0 0" {
		t.Error(s)
	}
}

func TestSplitLimits(t *testing.T) {
	p := func(a, b layout.Track) (*Split, *stage) {
		s := NewSplit(Pane{Panes: []Pane{{Title: "a", W: newBox("", ""), Size: a}, {Title: "b", W: newBox("", ""), Size: b}}})
		g := newStage(s, 101, 6)
		g.rows()
		return s, g
	}
	push := func(s *Split, g *stage, k term.Key) int {
		for range 60 {
			g.key(k)
		}
		g.rows()
		return s.n[1].r.W
	}
	s, g := p(layout.Track{Basis: 24, Min: 18, Max: 28}, layout.Track{})
	if a, b := push(s, g, '>'), push(s, g, '<'); a != 28 || b != 18 {
		t.Errorf("%d to %d, not 18 to 28", b, a)
	}
	g.mouse(term.Press, 0, 18, 3)
	if g.mouse(term.Motion, 0, 90, 3); s.n[1].r.W != 28 {
		t.Errorf("the mouse: %d", s.n[1].r.W)
	}
	if g.mouse(term.Motion, 0, 21, 3); s.n[1].r.W != 21 { // back within them it is below the pointer again
		t.Errorf("the mouse back: %d", s.n[1].r.W)
	}
	s, g = p(layout.Track{}, layout.Track{Grow: 1, Min: 30, Max: 60})
	if a, b := push(s, g, '>'), push(s, g, '<'); a != 70 || b != 40 {
		t.Errorf("%d to %d, not 40 to 70", b, a)
	}
	s, g = p(layout.Track{Basis: 40}, layout.Track{Basis: 60, Max: 60})
	if a := push(s, g, '<'); a != 40 {
		t.Errorf("%d: the pane after the line past its Max", a)
	}
	s, g = p(layout.Track{Basis: 24}, layout.Track{Basis: 24}) // the last takes what is left, and is still one of 24
	if push(s, g, '<'); s.n[1].r.W != 8 {
		t.Errorf("%d", s.n[1].r.W)
	}
	for range 11 {
		g.key('>')
	}
	g.s = draw.NewScreen(60, 6)
	if g.rows(); s.n[1].r.W != 30 {
		t.Errorf("%d of 30 in a smaller window", s.n[1].r.W)
	}
	s, g = p(layout.Cells(24), layout.Track{})
	if g.key('>') != Ignored || s.n[1].r.W != 24 || len(s.Keys(nil)) != 3 {
		t.Errorf("a line that cannot be moved: %d, %v", s.n[1].r.W, s.Keys(nil))
	}
}

// TestSplitSmall: z does nothing where it would show nothing, and Shift with an arrow is the split's before the pane's.
func TestSplitSmall(t *testing.T) {
	v := NewLogView(30, 1000)
	for range 30 {
		v.Add(nil, []byte("a line"), false)
	}
	s := NewSplit(Pane{Panes: []Pane{{Title: "a", W: v}, {Title: "b", W: newBox("", "")}}})
	g := newStage(s, 12, 8)
	if g.key('z') != Ignored || s.zoom {
		t.Error("zoomed in a window for one")
	}
	for _, b := range s.Keys(nil) {
		if b.Act == splitZoom && b.Hint.Key == "z" {
			t.Error("z named")
		}
	}
	g.s = draw.NewScreen(80, 8)
	g.rows()
	if was := s.n[1].r.W; g.key(term.KeyRight, term.ModShift) != Used || s.n[1].r.W != was+2 {
		t.Error("the log view took Shift and the arrow")
	}
	if v.follow = true; g.key(term.KeyUp, term.ModShift) != Used || v.follow { // no line across: the pane's
		t.Error("the log view did not get what the split has no use for")
	}
}

func TestYesNoLong(t *testing.T) {
	y := &YesNo{Text: "Text", Yes: "Stop it and all that depends on it", No: "Keep it running as it is"}
	for w := 9; w < 90; w++ {
		_, want := y.Height(w)
		for h := 1; h <= want; h++ {
			for _, no := range []bool{true, false} {
				y.turned = !no
				g := newStage(y, w, h)
				s := g.text()
				yes, keep := strings.Contains(s, " St") || strings.Contains(s, "›"), strings.Contains(s, " K") || strings.Contains(s, "›")
				if !yes || !keep || strings.Count(s, "›") != 1 || h == want && !(strings.Contains(s, "depends on it") && strings.Contains(s, "as it is")) && w > 38 {
					t.Fatalf("%d by %d:\n%s", w, h, s)
				}
				if l := g.rows(); h == want && (l[0] != "Text" || l[1] != "") {
					t.Fatalf("%d by %d: no room for the words:\n%s", w, h, s)
				}
				for i, r := range y.b.at { // both are on the screen, apart, and answer the mouse
					if r.W < 1 || r.X < 0 || r.X+r.W > w || r.Y < 0 || r.Y >= h || !r.Intersect(y.b.at[1-i]).Empty() {
						t.Fatalf("%d by %d: %v", w, h, y.b.at)
					}
					if want := []Result{Finished, GaveUp}[i]; g.mouse(term.Press, 0, r.X+r.W-1, r.Y) != want {
						t.Fatalf("%d by %d: button %d", w, h, i)
					}
				}
			}
		}
	}
}

// TestToastCovers: whatever the panes, the window and the messages: none is over what has the keys, or a dialog.
func TestToastCovers(t *testing.T) {
	rnd := rand.New(rand.NewPCG(7, 8))
	seen, held := 0, 0
	for range 3000 {
		sp := nested(newBox("", ""), newBox("", ""), newBox("", ""), newBox("", ""))
		sp.SetFocus(rnd.IntN(4))
		st := &Stack{Hints: rnd.IntN(2) == 0, Base: sp}
		if rnd.IntN(2) == 0 {
			st.Base = sp.g.w[0]
		}
		over := rnd.IntN(2) == 0
		if over {
			st.Push(&Dialog{Title: "Sure?", W: &YesNo{Text: strings.Repeat("words ", rnd.IntN(60))}}, nil)
		}
		to := &Toast{W: st}
		for i := range 1 + rnd.IntN(3) {
			to.Show(State(i), strings.Repeat("some words ", 1+rnd.IntN(9)))
		}
		g := newStage(to, 10+rnd.IntN(120), 4+rnd.IntN(40))
		s := g.text()
		for i := range to.n {
			m := &to.m[i]
			if m.until == 0 {
				held++
				continue
			}
			seen++
			if on := m.r.Intersect(to.hot.r); m.r.Y < 0 || m.r.Y+m.r.H > len(g.rows()) || !on.Empty() {
				t.Fatalf("%v over %v:\n%s", m.r, to.hot.r, s)
			}
		}
	}
	if seen < 1000 || held < 100 {
		t.Errorf("%d seen, %d held: the test tests little", seen, held)
	}
	// held by a dialog, shown as long after it
	st := &Stack{Base: newBox("", "")}
	st.Push(&Dialog{W: &YesNo{Text: strings.Repeat("words ", 60)}}, nil)
	to := &Toast{W: st}
	to.Show(Done, "saved")
	g := newStage(to, 40, 9)
	if s := g.text(); strings.Contains(s, "saved") || g.next != never {
		t.Errorf("%s", s)
	}
	g.now = 60e9
	if g.key('n'); !strings.Contains(g.text(), "saved") || g.next != 64e9 {
		t.Errorf("%d:\n%s", g.next, g.text())
	}
	// one that a dialog takes away before its time is over is there again after it
	st.Push(&Dialog{W: &YesNo{Text: strings.Repeat("words ", 60)}}, nil)
	if s := g.text(); strings.Contains(s, "saved") {
		t.Errorf("%s", s)
	}
	g.now = 90e9
	if g.key('n'); !strings.Contains(g.text(), "saved") || g.next != 94e9 {
		t.Errorf("%d:\n%s", g.next, g.text())
	}
}

// TestMouseHeld: the widget a button was pressed in has the mouse until it is let go, and motion says nothing to a log view.
func TestMouseHeld(t *testing.T) {
	a, b := newBox("a", ""), newBox("b", "")
	p := &split{NewGroup(a, b)}
	g := newStage(p, 40, 4)
	g.mouse(term.Press, 0, 2, 1)
	a.at, b.at = [2]int{}, [2]int{}
	if g.mouse(term.Motion, 0, 30, 2); a.at != [2]int{30, 2} || b.at != [2]int{} {
		t.Errorf("%v %v", a.at, b.at)
	}
	g.mouse(term.Release, 0, 30, 2)
	if g.mouse(term.Release, 0, 30, 2); b.at == [2]int{} || p.Focus() != 0 {
		t.Errorf("let go: %v", b.at)
	}
	v := NewLogView(10, 1000)
	v.Event(key('/'))
	v.Event(key('x'))
	if v.Event(key(term.KeyEnter)); v.msg.n == 0 {
		t.Fatal("no message")
	}
	if v.Event(term.Event{Kind: term.KindMouse, Type: term.Motion}); v.msg.n == 0 {
		t.Error("motion took the message away")
	}
}

// TestRowsInPanes: a list, a table and a viewport as panes: the screen's one row of hints names their keys with the
// panes', and while a filter is typed no key that is only a letter of it now.
func TestRowsInPanes(t *testing.T) {
	names := []string{"api", "web", "zoo", "worker"}
	l := &List{Count: 4, Item: func(i int) (string, string) { return names[i], "" }}
	tv := &TableView{Cols: []Col{{Head: "NAME"}}, Count: 4, Cell: func(row, _ int) (string, draw.Style) { return names[row], draw.Style{} },
		Compare: func(_, a, b int) int { return strings.Compare(names[a], names[b]) }}
	v := &Viewport{}
	v.SetText(strings.Repeat("a line\n", 40))
	sp := NewSplit(Pane{Panes: []Pane{{Title: "List", W: l}, {Title: "Table", W: tv}, {Title: "Text", W: v}}})
	g := newStage(&Stack{Base: sp, Hints: true}, 120, 12)
	foot := func() string { r := g.rows(); return r[len(r)-1] }
	has := func(what string, want bool, words ...string) {
		t.Helper()
		for _, w := range words {
			if strings.Contains(foot(), w) != want {
				t.Errorf("%s: %q in the hints: %v; %q", what, w, !want, foot())
			}
		}
	}
	has("the list", true, "move", "filter", "tab pane", "? help")
	if n := strings.Count(g.text(), " move"); n != 1 {
		t.Errorf("the hints are drawn %d times:\n%s", n, g.text())
	}
	g.key('/')
	has("typing", true, "keep filter", "no filter")
	has("typing", false, "z zoom", "? help")
	g.key('z')
	if at := l.At(); at != 2 || sp.zoom {
		t.Errorf("z while a filter is typed: at %d, zoomed %v", at, sp.zoom)
	}
	g.key(term.KeyEscape)
	g.key(term.KeyTab)
	has("the table", true, "sort")
	has("the table", false, "z zoom", "reverse")
	g.key('S')
	g.key(term.KeyTab)
	has("the text", true, "scroll")
	has("the text", false, "sort")
}
