package draw

import (
	"math/rand/v2"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
)

// TestClip: nothing drawn under a clip changes a cell outside it, but the other half of a wide cell drawn over; no
// half of a wide cell is ever left alone; and the terminal shows the grid (random text, wide clusters, random clips).
func TestClip(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 1))
	const cols, rows = 24, 5
	s := NewScreen(cols, rows)
	v := newVT(cols, rows)
	words := []string{"abc", "漢字", "a漢b字c", "👩‍🚀x", "é", "─", " "}
	n := 20_000
	if testing.Short() {
		n = 2_000
	}
	for k := 0; k < n; k++ {
		s.Clear()
		for y := 0; y < rows; y++ {
			for x := r.IntN(3); x < cols; x++ {
				x = s.Text(x, y, words[r.IntN(len(words))], Style{Fg: Red})
			}
		}
		before := append([]Cell(nil), s.back...)
		c := layout.Rect{X: r.IntN(cols+4) - 2, Y: r.IntN(rows+2) - 1, W: r.IntN(cols), H: r.IntN(rows + 1)}
		was := s.Clip(c)
		for j := 0; j < 4; j++ {
			x, y, w := r.IntN(cols+8)-6, r.IntN(rows), words[r.IntN(len(words))]
			switch r.IntN(3) {
			case 0:
				s.Text(x, y, w+w+w, Style{Fg: Blue})
			case 1:
				s.Fill(x, y, r.IntN(cols+4), "·", Style{Fg: Blue})
			case 2:
				s.Fill(x, y, r.IntN(6), "漢", Style{Fg: Blue})
			}
		}
		s.SetClip(was)
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				a, b := before[y*cols+x], s.back[y*cols+x]
				if a != b && !c.Contains(x, y) {
					half := (x == c.X-1 && a.w == 2 || x == c.X+c.W && a.w == 0) && b.w == 1 && b.t[0] == ' '
					if !half {
						t.Fatalf("clip %v: the cell at %d,%d outside it changed: %+v, %+v", c, x, y, a, b)
					}
				}
				if b.w == 2 && (x+1 == cols || s.back[y*cols+x+1].w != 0) || b.w == 0 && (x == 0 || s.back[y*cols+x-1].w != 2) {
					t.Fatalf("clip %v: half a wide cell at %d,%d", c, x, y)
				}
			}
		}
		v.Write(s.AppendRender(nil))
		for y := 0; y < rows; y++ {
			if err := v.matches(s, y, y); err != nil {
				t.Fatalf("clip %v: %v", c, err)
			}
		}
	}
}

// TestClipNests: a clip in a clip is their common part; SetClip puts the first back; Clear ends both.
func TestClipNests(t *testing.T) {
	s := NewScreen(10, 4)
	a := s.Clip(layout.Rect{X: 2, Y: 1, W: 5, H: 2})
	b := s.Clip(layout.Rect{X: 0, Y: 2, W: 4, H: 9})
	s.FillRect(s.Rect(), "x", Style{})
	n := 0
	for i, c := range s.back {
		if c.t[0] == 'x' {
			n++
			if i != 22 && i != 23 {
				t.Errorf("cell %d drawn", i)
			}
		}
	}
	if n != 2 || a != s.Rect() || b != (layout.Rect{X: 2, Y: 1, W: 5, H: 2}) {
		t.Errorf("%d cells drawn; the clips were %v, %v", n, a, b)
	}
	s.Clear()
	if x := s.Text(0, 0, "0123456789", Style{}); x != 10 || s.back[0].t[0] != '0' {
		t.Error("Clear left a clip")
	}
}

func TestClipZeroAlloc(t *testing.T) {
	s := NewScreen(80, 10)
	if n := allocs.In(allocs.Frames, func() {
		was := s.Clip(layout.Rect{X: 5, Y: 1, W: 20, H: 5})
		s.FillRect(s.Rect(), " ", Style{Bg: Blue})
		s.Text(-3, 2, "漢字 and more than fits in the clip", Style{})
		s.SetClip(was)
	}); n != 0 {
		t.Errorf("%v allocs", n)
	}
}

// TestClipEdges: a wide cluster the clip cuts is a space inside it, at either edge, the pool of long clusters full or
// not; one wholly outside takes nothing of the pool.
func TestClipEdges(t *testing.T) {
	const wide = "👩‍🚀" // interned: longer than a cell holds
	for _, full := range []bool{false, true} {
		s := NewScreen(12, 1)
		if full {
			s.pool.n = poolN
		}
		n := s.pool.n
		s.Fill(0, 0, 12, "x", Style{})
		s.Clip(layout.Rect{X: 3, W: 4, H: 1})
		s.Text(0, 0, wide, Style{})
		if s.pool.n != n {
			t.Errorf("full %v: a cluster outside the clip took room in the pool", full)
		}
		s.Text(2, 0, wide, Style{}) // cut by the start
		end := s.Text(6, 0, wide, Style{})
		var got []byte
		for _, c := range s.back {
			got = append(got, c.t[0])
		}
		if string(got) != "xxx xx xxxxx" || end != 7 {
			t.Errorf("full %v: %q, the end %d", full, got, end)
		}
	}
}

// TestClipHuge: a rectangle "to the edge" (the largest int) clips and fills to the edge.
func TestClipHuge(t *testing.T) {
	const huge = int(^uint(0) >> 1)
	s := NewScreen(6, 3)
	was := s.Clip(layout.Rect{X: 2, W: huge, H: huge})
	s.FillRect(layout.Rect{Y: 1, W: huge, H: huge}, "x", Style{})
	s.SetClip(was)
	n := 0
	for _, c := range s.back {
		if c.t[0] == 'x' {
			n++
		}
	}
	if n != 8 {
		t.Errorf("%d cells filled, want 8", n)
	}
}

// TestClipResize: a new size ends the clip.
func TestClipResize(t *testing.T) {
	s := NewScreen(10, 2)
	s.Clip(layout.Rect{X: 4, Y: 1, W: 2, H: 1})
	s.Resize(8, 2)
	if s.Clip(s.Rect()) != s.Rect() {
		t.Error("Resize left the old clip")
	}
}

// TestClipTouch: frames drawn over each other with no Clear between: half a wide cell blanked beside what is drawn
// reaches the terminal too.
func TestClipTouch(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 2))
	s, v := NewScreen(16, 2), newVT(17, 2)
	for k := 0; k < 5000; k++ {
		was := s.Clip(layout.Rect{X: r.IntN(16), W: 1 + r.IntN(8), H: 2})
		if g := []string{"漢", "x"}[r.IntN(2)]; r.IntN(2) == 0 {
			s.Fill(r.IntN(18)-2, r.IntN(2), 1+r.IntN(6), g, Style{})
		} else {
			s.Text(r.IntN(18)-2, r.IntN(2), g+g, Style{})
		}
		s.SetClip(was)
		v.Write(s.AppendRender(nil))
		for y := 0; y < 2; y++ {
			if err := v.matches(s, y, y); err != nil {
				t.Fatalf("frame %d: %v", k, err)
			}
		}
	}
}

// TestAppendStyled: a row with its styles, none left on, wide and long clusters whole; the next frame's own state is
// not touched.
func TestAppendStyled(t *testing.T) {
	s := NewScreen(12, 2)
	s.Text(s.Text(0, 0, "ok", Style{Fg: Green}), 0, " 漢", Style{Attr: Bold})
	s.Fill(0, 1, 3, " ", Style{Bg: Red})
	if got := string(s.AppendStyled(nil, 0)); got != "\x1b[32mok\x1b[0;1m 漢\x1b[m" {
		t.Errorf("%q", got)
	}
	if got := string(s.AppendStyled(nil, 1)); got != "\x1b[41m   \x1b[m" {
		t.Errorf("a coloured blank is drawn: %q", got)
	}
	if s.cur != (Style{}) || len(s.AppendStyled(nil, 2)) != 0 {
		t.Error("the screen's own state, or a row it does not have")
	}
}

// TestEnter: places within places: each from its own (0, 0), clipped by all of them, with its own colours under, and
// each left as it was entered.
func TestEnter(t *testing.T) {
	s := NewScreen(12, 6)
	a := s.Enter(layout.Rect{X: 2, Y: 1, W: 8, H: 4})
	s.Under(Style{Bg: Blue, Attr: Bold})
	b := s.Enter(layout.Rect{X: 3, Y: 1, W: 20, H: 20})
	if end := s.Text(1, 0, "inner, cut", Style{}); end != 5 {
		t.Errorf("the end is %d, want 5", end)
	}
	if end := s.Fill(0, 2, 3, "-", Style{Bg: Red}); end != 3 {
		t.Errorf("the fill's end is %d", end)
	}
	if was := s.Clip(layout.Rect{W: 1, H: 9}); was != (layout.Rect{W: 5, H: 3}) {
		t.Errorf("the clip within: %v", was)
	}
	s.FillRect(layout.Rect{W: 9, H: 9}, "|", Style{})
	s.Leave(b)
	s.Text(0, 3, "outer", Style{})
	s.Leave(a)
	s.Text(0, 0, "all", Style{})
	want := []string{"all", "", "     |inne", "     |", "  outer-", ""}
	for y, w := range want {
		if got := string(s.AppendRow(nil, y)); got != w {
			t.Errorf("row %d: %q, want %q", y, got, w)
		}
	}
	at := func(x, y int) Cell { return s.back[y*s.stride+x] }
	if at(6, 2).bg != Blue || at(6, 2).attr != 0 || at(2, 4).bg != Blue || at(6, 4).t[0] != 'r' || at(7, 4).bg != Red || at(0, 0).bg != 0 {
		t.Errorf("colours under: %v %v %v %v %v", at(6, 2), at(2, 4), at(6, 4), at(7, 4), at(0, 0))
	}
}
