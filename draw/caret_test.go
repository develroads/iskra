package draw

import (
	"fmt"
	"strings"
	"testing"

	"github.com/develroads/iskra/layout"
)

// ask draws a question: a title title cells wide, the caret's row, two rows under it as wide as the frame.
func (p *place) ask(title, x, f int) {
	s := p.r.Begin(4)
	s.Clear()
	cols, _ := s.Size()
	s.Fill(s.Text(0, 0, fmt.Sprint(f), Style{Fg: Green}), 0, title-1, "t", Style{})
	s.Fill(0, 1, x, "a", Style{})
	s.Caret(min(x, cols-1), 1)
	for y := 2; y < 4; y++ {
		s.Fill(0, y, cols, "=", Style{})
	}
	p.r.End()
	p.flush()
}

// seen checks that the cursor is seen at (x, y) of the region, whose first row is right below the lines above.
func (p *place) seen(what string, above, x, y int) {
	p.t.Helper()
	if at := above - len(p.v.hist) + y; p.v.hidden || p.v.x != x || p.v.y != at {
		p.t.Fatalf("%s: the cursor at %d,%d (hidden %v), want %d,%d", what, p.v.x, p.v.y, p.v.hidden, x, at)
	}
}

// TestCaretResize (with the terminal's cursor at a caret below the region's first row): from any width to
// any other no line above is lost, whatever the terminal does and whenever the program is told; and no row of an old
// frame stays but where a row above the caret, or the caret's before it, was wider than the window became.
func TestCaretResize(t *testing.T) {
	above := []string{"one", "two", "three", "four", "five"}
	stale := 0
	for _, cut := range []bool{false, true} {
		for from := 20; from <= 120; from += 10 {
			for to := 20; to <= 120; to += 10 {
				for _, title := range []int{12, from - 1} {
					for _, late := range []bool{false, true} {
						what := fmt.Sprintf("cut %v, %d to %d, title %d, late %v", cut, from, to, title, late)
						p := newPlace(t, from, 40)
						p.tm.Write([]byte(strings.Join(above, "\n") + "\n"))
						p.r.Start()
						p.ask(title, 8, 1)
						p.check(what+", before", above)
						p.seen(what+", before", 5, 8, 1)
						if late {
							p.resize(to, cut, false)
							p.ask(title, 8, 2)
							p.r.fixed[0], p.v.late = to, false
						} else {
							p.resize(to, cut, true)
						}
						p.ask(min(title, to-1), 8, 3)
						if !cut && title > to { // the exception: rows above the caret, rewrapped
							stale++
							for i, l := range p.all()[:5] {
								if l != above[i] {
									t.Fatalf("%s: the line %q above is lost:\n%s", what, above[i], strings.Join(p.all(), "\n"))
								}
							}
							continue
						}
						p.check(what, above)
						p.seen(what, 5, 8, 1)
						p.r.Print([]byte("six"))
						p.flush()
						p.check(what+", printed", append(above[:5:5], "six"))
						p.seen(what+", printed", 6, 8, 1)
					}
				}
			}
		}
	}
	if stale == 0 {
		t.Error("the exception was not met")
	}
}

// TestCaretDropped: the window made shorter under a region with the caret: nothing above is lost.
func TestCaretDropped(t *testing.T) {
	var above []string
	for i := range 30 {
		above = append(above, fmt.Sprintf("line %d", i))
	}
	for by := 1; by <= 6; by++ {
		for lag := range 3 {
			p := newPlace(t, 40, 24)
			p.tm.Write([]byte(strings.Join(above, "\n") + "\n"))
			p.r.Start()
			p.ask(10, 5, 0)
			sizes := []int{24}
			for rows := 24 - by; rows >= 6; rows -= by {
				p.v.drop(rows)
				sizes = append(sizes, rows)
				p.r.fixed[1] = sizes[max(len(sizes)-1-lag, 0)]
				p.ask(10, 5, 1)
			}
			k := 0
			for _, l := range p.all() {
				if k < 30 && l == above[k] {
					k++
				}
			}
			if k != 30 || p.v.err != nil {
				t.Fatalf("by %d, told %d late: %d of 30 lines left (%v):\n%s", by, lag, k, p.v.err, strings.Join(p.all(), "\n"))
			}
		}
	}
}

// TestCaretShown: the cursor is shown at the caret, hidden without one, moved alone when only it moved, and an unchanged
// frame writes nothing.
func TestCaretShown(t *testing.T) {
	p := newPlace(t, 40, 12)
	p.r.Start()
	size := func() int64 { i, _ := p.out.Stat(); return i.Size() }
	p.ask(10, 5, 1)
	p.seen("shown", 0, 5, 1)
	n := size()
	p.ask(10, 5, 1)
	if size() != n {
		t.Error("an unchanged frame writes")
	}
	p.r.s.Clear()
	move := func(x int, on bool) {
		s := p.r.Begin(4)
		if s.caret = on; on {
			s.Caret(x, 1)
		}
		p.r.End()
		p.flush()
	}
	p.ask(10, 5, 1)
	n = size()
	move(3, true)
	p.seen("moved", 0, 3, 1)
	if d := size() - n; d > 20 {
		t.Errorf("%d bytes to move the cursor", d)
	}
	move(0, false)
	if !p.v.hidden || p.v.x != 0 || p.v.y != 0 {
		t.Errorf("without a caret: hidden %v, at %d,%d", p.v.hidden, p.v.x, p.v.y)
	}
	move(3, true)
	p.seen("again", 0, 3, 1)
}

// TestCaretExit: put back, or stopped, with the cursor at a caret: what comes next is written below the region; and
// after a stop and its fg the caret is shown again.
func TestCaretExit(t *testing.T) {
	for _, how := range []string{"restore", "keep", "erase", "torn"} {
		p := newPlace(t, 40, 12)
		p.tm.Write([]byte("one\n"))
		p.r.Start()
		p.ask(10, 5, 1)
		switch how {
		case "restore":
			p.tm.Restore()
		case "keep", "erase":
			p.r.Stop(how == "keep")
		case "torn":
			p.r.Begin(4).Clear()
			p.r.Abort()
		}
		p.flush()
		want := 5
		if how == "erase" {
			want = 1
		}
		if p.v.x != 0 || p.v.y != want || p.v.hidden || p.v.nowrap {
			t.Errorf("%s: the cursor at %d,%d, want row %d; hidden %v, nowrap %v", how, p.v.x, p.v.y, want, p.v.hidden, p.v.nowrap)
		}
		if how != "restore" { // begun again: nothing of the old one
			p.r.Start()
			p.r.Print([]byte("two"))
			p.flush()
			if n := strings.Count(strings.Join(p.all(), "\n"), "1t"); n != want/5 {
				t.Errorf("%s: a line printed as it begins again draws the old frame", how)
			}
			p.ask(10, 5, 2)
			all := strings.Join(p.all(), "\n")
			if old, now := strings.Count(all, "1t"), strings.Count(all, "2t"); now != 1 || old != want/5 {
				t.Errorf("%s, begun again: %d old titles, %d new:\n%s", how, old, now, all)
			}
			p.seen(how+", begun again", want+1, 5, 1)
		} else {
			p.ask(10, 5, 2)
			p.seen("after Restore", 5, 5, 1)
		}
	}
}

// TestCaretClip: a caret counts from where its widget stands, and outside its part it is none.
func TestCaretClip(t *testing.T) {
	s := NewScreen(20, 5)
	s.Clear()
	was := s.Enter(layout.Rect{X: 4, Y: 2, W: 6, H: 2})
	if s.Caret(3, 1); !s.caret || s.tx != 7 || s.ty != 3 {
		t.Errorf("%v at %d,%d", s.caret, s.tx, s.ty)
	}
	if s.Caret(6, 1); s.caret {
		t.Error("a caret outside")
	}
	s.Caret(5, 0)
	s.Leave(was)
	if x, y, ok := s.Cursor(); !ok || x != 9 || y != 2 {
		t.Error("lost by Leave")
	}
	if s.Clear(); s.caret {
		t.Error("kept by Clear")
	}
	// a full screen: moved to it, shown, hidden again
	v := newVT(20, 5)
	s.Caret(7, 3)
	v.Write(s.AppendRender(nil))
	if v.x != 7 || v.y != 3 || v.hidden {
		t.Errorf("at %d,%d hidden %v", v.x, v.y, v.hidden)
	}
	if b := s.AppendRender(nil); len(b) != 0 {
		t.Errorf("unchanged: %q", b)
	}
	s.Clear()
	if v.Write(s.AppendRender(nil)); !v.hidden {
		t.Error("not hidden")
	}
}

func TestReturns(t *testing.T) {
	for in, want := range map[string]string{"": "", "a": "a", "\n": "\r\n", "a\n\nb\n": "a\r\n\r\nb\r\n"} {
		if got := string(returns([]byte(in))); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
