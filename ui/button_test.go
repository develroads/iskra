package ui

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// TestButtons: the marked answer is told by its fill and the pointer, which moves no word; where there is nothing to fill with, by brackets, the
// pointer and reverse. A press anywhere on one answers. The one that does harm has its own colour, only while it is marked.
func TestButtons(t *testing.T) {
	for _, v := range []struct {
		name  string
		look  Look
		color bool
	}{
		{"dark", Look{Theme: &Dark, Glyphs: &Unicode}, true}, {"light", Look{Theme: &Light, Glyphs: &Unicode}, true},
		{"16", Look{Theme: &Sixteen, Glyphs: &Unicode}, true}, {"none", Look{Theme: &Dark, Glyphs: &Unicode}, false},
		{"ascii", Look{Theme: &Dark, Glyphs: &ASCII}, false},
	} {
		for i := range 4 {
			harm, yes := i&1 != 0, i&2 != 0
			got, want := draw.NewScreen(40, 1), draw.NewScreen(40, 1)
			got.Color, want.Color = v.color, v.color
			got.Clear()
			want.Clear()
			f := NewFrame(got, &v.look, 0)
			(&YesNo{Danger: harm, Default: yes}).Draw(&f)
			th, a, b := f.Look.Theme, f.Look.Theme.Quiet, f.Look.Theme.Button
			if yes {
				if a, b = b, a; harm {
					a = th.Danger
				}
			}
			if th.Quiet.Bg != 0 { // the word in the middle
				want.Fill(0, 0, 9, " ", a)
				want.Fill(11, 0, 8, " ", b)
				want.Text(3, 0, "Yes", a)
				want.Text(14, 0, "No", b)
				if yes { // more than the fill tells it
					want.Text(1, 0, "›", a)
				} else {
					want.Text(12, 0, "›", b)
				}
			} else {
				want.Text(2, 0, "[ Yes ]", a)
				want.Text(13, 0, "[ No ]", b)
				want.Text(11*b2i(!yes), 0, v.look.Glyphs.Pointer, th.Accent)
			}
			if g, w := string(got.AppendStyled(nil, 0)), string(want.AppendStyled(nil, 0)); g != w {
				t.Errorf("%s, harm %v, yes %v:\n%q, want\n%q", v.name, harm, yes, g, w)
			}
		}
	}
	for _, p := range []struct {
		x    int
		want Result
	}{{0, Finished}, {8, Finished}, {9, Used}, {10, Used}, {11, GaveUp}, {18, GaveUp}, {19, Used}} {
		g := newStage(&YesNo{}, 40, 1)
		g.text()
		if r := g.mouse(term.Press, 0, p.x, 0); r != p.want {
			t.Errorf("a press at %d: %d, want %d", p.x, r, p.want)
		}
	}
}

// TestConfirmMouse: a press on a button answers, elsewhere it does nothing; the answer is what the button says.
func TestConfirmMouse(t *testing.T) {
	for word, yes := range map[string]bool{"Yes": true, "No": false} {
		c := &Confirm{Question: "Go on?"}
		g := newStage(c, 40, 6)
		if r := g.mouse(term.Press, 0, 0, 0); r != Ignored {
			t.Errorf("a press beside them: %d", r)
		}
		for y, l := range g.rows() {
			if x := strings.Index(l, word); x >= 0 {
				if r := g.mouse(term.Press, 0, draw.SafeWidth(l[:x])+2, y); r != Finished || c.Yes() != yes {
					t.Errorf("%s: %d, %v", word, r, c.Yes())
				}
				break
			}
		}
	}
}

// TestBeside: where the mark stands is told in the pane's title, and the rows have the row it had; a filter still has its foot.
func TestBeside(t *testing.T) {
	l := &List{Count: 40, Item: func(int) (string, string) { return "row", "" }}
	st := &Stack{Hints: true, Base: NewSplit(Pane{Panes: []Pane{{Title: "All", W: l}, {Title: "b", W: newBox("b", "")}}})}
	g := newStage(st, 60, 12)
	if r := g.rows(); !strings.Contains(r[0], "1/40 ─") || strings.Contains(strings.Join(r[1:], ""), "1/40") {
		t.Errorf("%s", strings.Join(r, "\n"))
	}
	g.key('/')
	if r := g.rows(); strings.Contains(r[0], "/40") {
		t.Errorf("%s", strings.Join(r, "\n"))
	}
}

// TestButtonsNarrow: whatever the width, both words can be told, none is outside, and what is seen is what a press hits.
func TestButtonsNarrow(t *testing.T) {
	for _, n := range [][2]string{{"Yes", "No"}, {"Stop every one of them", "Keep"}, {"停止する", "そのまま"}} {
		for w := 1; w < 60; w++ {
			for h := 1; h < 4; h++ {
				y := &YesNo{Yes: n[0], No: n[1]}
				newStage(y, w, h).text()
				a, b := y.b.at[0], y.b.at[1]
				all := layout.Rect{W: w, H: h}
				if !a.Intersect(b).Empty() || w > 4 && (a.Intersect(all) != a || b.Intersect(all) != b) {
					t.Fatalf("%q in %dx%d: %v %v", n, w, h, a, b)
				}
				if w > 12 && (a.W < 4 || b.W < 4) {
					t.Errorf("%q in %dx%d: %v %v", n, w, h, a, b)
				}
			}
		}
	}
}

// TestButtonsMarked: the marked one has a pointer beside its colour, however narrow it is, in every look.
func TestButtonsMarked(t *testing.T) {
	for _, g := range []*Glyphs{&Unicode, &ASCII} {
		for _, th := range []*Theme{&Dark, &Dark256, &Sixteen} {
			for w := 1; w < 40; w++ {
				for h := 1; h < 4; h++ {
					for _, turned := range []bool{false, true} {
						y := &YesNo{Yes: "Delete", No: "Keep", turned: turned}
						s := draw.NewScreen(w, h)
						s.Color = true
						f := NewFrame(s, &Look{Theme: th, Glyphs: g}, 0)
						y.b.draw(&f, 0, 0, h, y.Yes, y.No, turned, false)
						r := y.b.at[b2i(!turned)]
						if got := []rune(string(s.AppendRow(nil, r.Y))); r.X >= len(got) || !strings.Contains(string(got[r.X:]), g.Pointer) {
							t.Errorf("%d by %d, yes %v: no pointer in %q from %d", w, h, turned, string(got), r.X)
						}
					}
				}
			}
		}
	}
}

// TestVeil: under a dialog all has one colour, and has its own again after it; in the dialog nothing changed.
func TestVeil(t *testing.T) {
	st := &Stack{Base: newBox("base words", "")}
	g := newStage(st, 50, 12)
	st.Push(&Dialog{Title: "Sure?", W: &YesNo{}}, nil)
	g.text()
	want := draw.NewScreen(50, 1)
	want.Clear()
	want.Restyle(want.Rect(), Dark.Veil)
	want.Text(0, 0, g.rows()[0], Dark.Veil)
	if s := g.styled(0); s != string(want.AppendStyled(nil, 0)) {
		t.Errorf("%q", s)
	}
	g.key('n')
	g.text()
	if g.styled(0) == string(want.AppendStyled(nil, 0)) {
		t.Error("the veil stays")
	}
}

// TestThumb: it is at the top on the first rows, at the bottom on the last, within its rows for any of them, and there only when
// there is more than what is seen.
func TestThumb(t *testing.T) {
	for _, n := range []int{5, 6, 7, 40, 1000, 1000000} {
		for top := 0; top <= n-5; top += max(1, (n-5)/7) {
			s := draw.NewScreen(30, 7)
			s.Clear()
			f := NewFrame(s, &defaultLook, 0)
			f.thumb(1, 5, top, n, -1)
			var at []int
			for y := range 7 {
				if strings.Contains(string(s.AppendRow(nil, y)), Unicode.Scroll) {
					at = append(at, y)
				}
			}
			switch {
			case n == 5:
				if at != nil {
					t.Errorf("a thumb with nothing to scroll: %v", at)
				}
			case len(at) == 0 || at[0] < 1 || at[len(at)-1] > 5, top == 0 && at[0] != 1, top == n-5 && at[len(at)-1] != 5:
				t.Errorf("%d of %d: %v", top, n, at)
			}
		}
	}
}

// TestLookZeroAlloc: a frame with all the look has allocates nothing: titles that tell a place, thumbs, the veil, a dialog's buttons.
func TestLookZeroAlloc(t *testing.T) {
	l := &List{Count: 400, Item: func(int) (string, string) { return "row", "" }}
	v := NewLogView(100, 1<<14)
	v.SetTitle("came and went")
	for range 40 {
		v.Add(nil, []byte("a line"), false)
	}
	st := &Stack{Hints: true, Base: NewSplit(Pane{Panes: []Pane{{Title: "All", W: l}, {Title: "Log", W: v}}})}
	for _, th := range []*Theme{&Sixteen, &Dark, &Light} {
		g := newStage(st, 100, 30)
		g.look.Theme = th
		if s := g.text(); !strings.Contains(s, "came and went · 40 lines ─") && st.Len() == 0 {
			t.Errorf("%s", s)
		}
		if st.Len() == 0 {
			st.Push(&Dialog{Title: "Sure?", W: &YesNo{Danger: true}}, nil)
		}
		f := NewFrame(g.s, &g.look, 0)
		if n := allocs.In(allocs.Frames, func() {
			g.s.Clear()
			st.Draw(&f)
		}); n != 0 {
			t.Errorf("%v allocations", n)
		}
	}
}

// TestPanels: filled panes have no line; the one with the keys has the edge and its title is pressed where it is seen.
func TestPanels(t *testing.T) {
	a, b := newBox("a", ""), newBox("b", "")
	g := newStage(NewSplit(Pane{Panes: []Pane{{Title: "Left", W: a}, {Title: "Main", W: b}}}), 41, 8)
	g.look.Theme = &Dark
	r := g.rows()
	if s := strings.Join(r, "\n"); strings.ContainsAny(s, "─│┬┴›") || !strings.HasPrefix(r[0], "▎Left") || strings.Count(s, "▎") != 1 {
		t.Errorf("%s", s)
	}
	g.mouse(term.Press, 0, draw.SafeWidth(r[0][:strings.Index(r[0], "Main")]), 0)
	if s := g.rows()[0]; !strings.HasPrefix(s, " Left") || !strings.Contains(s, "▎Main") {
		t.Errorf("%q", s)
	}
}

// TestHairline: the line between two filled panes is a hair, found with the whole of its cell, in the accent while the mouse has it, and
// what is under a dialog leaves it; that between an upper and a lower pane is seen when it is held.
func TestHairline(t *testing.T) {
	sp := NewSplit(Pane{Down: true, Panes: []Pane{{Title: "Top", W: newBox("", "")},
		{Panes: []Pane{{Title: "Left", W: newBox("", "")}, {Title: "Main", W: newBox("", "")}}}}})
	st := &Stack{Base: sp}
	g := newStage(st, 41, 16)
	g.look.Theme = &Dark
	x, y := 0, 12
	g.rows()
	for _, b := range sp.bars {
		x = b.x
	}
	line := func() string { return g.styled(y) }
	gap, held := "38;2;52;54;57", "38;2;255;144;68" // Dark.Gap, and the accent
	if s := line(); !strings.Contains(s, hair) || strings.Contains(s, held) || !strings.Contains(s, gap) {
		t.Errorf("%q", s)
	}
	g.mouse(term.Press, 0, x, y)
	if g.rows(); !strings.Contains(line(), held) {
		t.Errorf("held: %q", line())
	}
	g.mouse(term.Release, 0, x+4, y)
	if g.rows(); strings.Contains(line(), held) || sp.bars[0].x != x+4 {
		t.Errorf("let go at %d, it is at %d: %q", x+4, sp.bars[0].x, line())
	}
	row := sp.n[sp.leaf[1]].r.Y
	g.mouse(term.Press, 0, 3, row)
	if s := g.rows()[row]; !strings.Contains(s, "Left ───") {
		t.Errorf("held: %q", s)
	}
	g.mouse(term.Release, 0, 3, row-2)
	if s := g.rows()[row-2]; !strings.Contains(s, "Left ") || strings.Contains(s, "─") {
		t.Errorf("let go: %q", s)
	}
}

// TestLogBesideTitle: a log's first line stands on the first row of its pane.
func TestLogBesideTitle(t *testing.T) {
	v := NewLogView(100, 1<<14)
	v.SetTitle("web")
	v.Add(nil, []byte("the oldest"), false)
	v.Add(nil, []byte("the newest"), false)
	g := newStage(&Stack{Hints: true, Base: NewSplit(Pane{Panes: []Pane{{Title: "Log", W: v}}})}, 60, 12)
	if r := g.rows(); !strings.Contains(r[1], "the oldest") || !strings.Contains(r[2], "the newest") {
		t.Errorf("%s", strings.Join(r, "\n"))
	}
}

// TestEmbers: heat is what is recent. A sparkline cools with its values' age, the first the longest; the marked row's background cools
// to its other end and its words and marks keep their colours, but a soft mark there has the accent; flat where a theme has no tones for it.
func TestEmbers(t *testing.T) {
	var p Spark
	for i := range int64(24) {
		p.Add(i)
	}
	s := draw.NewScreen(30, 1)
	s.Color = true
	p.draw(s, &Look{Theme: &Dark, Glyphs: &Unicode}, 0, 0, 24, Dark.Soft)
	at := 0
	for i, n := range []int{9, 5, 4, 3, 2, 1} { // from the oldest
		c := Dark.Embers[len(Dark.Embers)-1-i]
		w := draw.NewScreen(30, 1)
		w.Color = true
		p.draw(w, &Look{Theme: &Dark, Glyphs: &Unicode}, 0, 0, 24, draw.Style{Fg: c})
		if !strings.Contains(string(s.AppendStyled(nil, 0)), string(draw.AppendSGR(nil, draw.Style{}, draw.Style{Fg: c}))+string([]rune(string(w.AppendRow(nil, 0)))[at:at+n])) {
			t.Errorf("not %d cells of %x from %d on: %q", n, c, at, s.AppendStyled(nil, 0))
		}
		at += n
	}
	if a, b := ember(0), ember(1000); a != 0 || b != len(Dark.Embers)-1 {
		t.Errorf("now %d, long ago %d", a, b)
	}
	v := &TableView{Cols: []Col{{Head: "NAME"}, {Near: true}}, Count: 2, Cell: func(_, c int) (string, draw.Style) {
		return []string{"api", "━"}[c], []draw.Style{{}, Dark.Soft}[c]
	}}
	for _, th := range []*Theme{&Dark, &Dark256} {
		g := newStage(v, 40, 4)
		g.look.Theme = th
		g.rows()
		row, bg := g.styled(1), 0
		for _, c := range th.Glow {
			if c != 0 && strings.Contains(row, strings.TrimPrefix(strings.TrimSuffix(string(draw.AppendSGR(nil, draw.Style{}, draw.Style{Bg: c})), "m"), "\x1b[")) {
				bg++
			}
		}
		if th == &Dark && (bg != len(th.Glow) || !strings.Contains(row, "38;2;255;144;68m━")) || th == &Dark256 && strings.Count(row, "48;5;") != 1 {
			t.Errorf("%d tones: %q", bg, row)
		}
	}
}
