package draw

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/develroads/iskra/term"
)

// place is a region on a test's terminal, its bytes passed through a file: no pty, no signal, no wait.
type place struct {
	t   *testing.T
	r   *Region
	v   *vt
	tm  *term.Term
	out *os.File
	at  int64
}

func newPlace(t *testing.T, cols, rows int) *place {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	tm := term.Open(nil, f, term.Mode{Rung: term.Rich, Terminal: true, Color: true, Basic: true})
	s := NewScreen(MaxRegionCols, MaxRegionRows)
	s.inline = true
	s.rows, s.shown, s.cy = 0, 0, 0
	r := &Region{t: tm, s: s, text: make([]byte, 0, 8<<10), fixed: [2]int{cols, rows}}
	return &place{t: t, r: r, v: newVT(cols, rows), tm: tm, out: f}
}

// flush gives the terminal what was written since.
func (p *place) flush() {
	b := make([]byte, 64<<10)
	for {
		n, _ := p.out.ReadAt(b, p.at)
		if n == 0 {
			return
		}
		p.at += int64(n)
		p.v.Write(b[:n])
	}
}

// frame draws h rows, each almost the frame's width, marked with f.
func (p *place) frame(h, f int) {
	s := p.r.Begin(h)
	s.Clear()
	cols, rows := s.Size()
	for y := 0; y < rows; y++ {
		s.Text(0, y, fmt.Sprintf("%d:%d 中", f, y), Style{Fg: Green})
		s.Fill(10, y, cols-11-y, "=", Style{})
	}
	p.r.End()
	p.flush()
}

// narrow makes the terminal cols wide, rewrapping or cutting its rows; told says whether the program can know yet.
func (p *place) resize(cols int, cut, told bool) {
	if cut {
		p.v.clip(cols)
	} else {
		p.v.resize(cols, p.v.rows)
	}
	p.v.late = !told
	if told {
		p.r.fixed[0] = cols
	}
}

func (p *place) all() []string { return append(append([]string{}, p.v.hist...), rowsText(p.v)...) }

func rowsText(v *vt) (r []string) {
	for y := 0; y < v.rows; y++ {
		r = append(r, v.rowText(y))
	}
	return r
}

// check: the lines above whole and in order, the region's frame right below them, nothing after it.
func (p *place) check(what string, above []string) {
	p.t.Helper()
	all := p.all()
	if p.v.err != nil {
		p.t.Fatalf("%s: %v", what, p.v.err)
	}
	for i, l := range above {
		if i >= len(all) || all[i] != l {
			p.t.Fatalf("%s: the line %q above is lost:\n%s", what, l, strings.Join(all, "\n"))
		}
	}
	at := len(above) - len(p.v.hist)
	for y := 0; y < p.v.rows-at; y++ {
		if y < p.r.s.rows {
			if err := p.v.matches(p.r.s, at+y, y); err != nil {
				p.t.Fatalf("%s: %v\n%s", what, err, strings.Join(all, "\n"))
			}
		} else if p.v.rowText(at+y) != "" {
			p.t.Fatalf("%s: a stale row %q\n%s", what, p.v.rowText(at+y), strings.Join(all, "\n"))
		}
	}
}

// TestRegionResize: from any width to any other, on a terminal that rewraps its rows and on one that
// cuts them, no line above the region is lost and no row of an old frame stays; also when a frame drawn for the old
// width met the new one (the program not told yet), and with a line printed right after.
func TestRegionResize(t *testing.T) {
	above := []string{"one", "two", "three", "four", "five"}
	step := 5
	if testing.Short() {
		step = 25
	}
	for _, cut := range []bool{false, true} {
		for from := 20; from <= 120; from += step {
			for to := 20; to <= 120; to += step {
				for _, late := range []bool{false, true} {
					what := fmt.Sprintf("cut %v, %d to %d, late %v", cut, from, to, late)
					p := newPlace(t, from, 40)
					p.tm.Write([]byte(strings.Join(above, "\n") + "\n"))
					p.r.Start()
					p.frame(4, 1)
					p.check(what+", before", above)
					if late {
						p.resize(to, cut, false)
						p.frame(4, 2) // for the old width, on the new window
						p.frame(3, 3)
						p.r.fixed[0], p.v.late = to, false
					} else {
						p.resize(to, cut, true)
					}
					p.frame(4, 4)
					p.check(what, above)
					p.r.Print([]byte("six"))
					p.flush()
					p.frame(2, 5)
					p.check(what+", printed", append(above[:5:5], "six"))
				}
			}
		}
	}
}

// TestRegionResizeInFrame: the window changes while a frame is drawn (between Begin and End).
func TestRegionResizeInFrame(t *testing.T) {
	for _, cut := range []bool{false, true} {
		p := newPlace(t, 80, 20)
		p.tm.Write([]byte("one\ntwo\n"))
		p.r.Start()
		p.frame(5, 1)
		s := p.r.Begin(5)
		s.Clear()
		for y := 0; y < 5; y++ {
			s.Fill(0, y, 79, "x", Style{})
		}
		p.resize(30, cut, false)
		p.r.fixed = [2]int{30, 20}
		p.r.End()
		p.flush()
		p.v.late = false
		if got := p.v.rowText(6); got != strings.Repeat("x", 30) || p.v.rowText(7) != "" {
			t.Errorf("cut %v: the frame is not cut at the window's end: %q", cut, p.all())
		}
		p.frame(5, 2)
		p.check(fmt.Sprintf("cut %v", cut), []string{"one", "two"})
	}
}

// TestRegionExit: put back by Restore (as a signal does) with a frame up, the terminal's cursor is on the row
// after the region, wrapping again: what comes next is written below it, not into it. Stopped, on a fresh line.
func TestRegionExit(t *testing.T) {
	p := newPlace(t, 40, 12)
	p.tm.Write([]byte("one\n"))
	p.r.Start()
	p.frame(4, 1)
	if p.v.y != 1 || p.v.x != 0 || !p.v.nowrap {
		t.Fatalf("between frames the cursor is at %d,%d, nowrap %v", p.v.x, p.v.y, p.v.nowrap)
	}
	p.tm.Restore()
	p.flush()
	if p.v.y != 5 || p.v.x != 0 || p.v.nowrap || p.v.hidden {
		t.Errorf("put back, the cursor is at %d,%d, nowrap %v, hidden %v", p.v.x, p.v.y, p.v.nowrap, p.v.hidden)
	}
	for _, keep := range []bool{true, false} {
		p := newPlace(t, 40, 12)
		p.tm.Write([]byte("one\n"))
		p.r.Start()
		p.frame(4, 1)
		p.r.Stop(keep)
		p.tm.Restore() // nothing more to move past
		p.flush()
		if want := map[bool]int{true: 5, false: 1}[keep]; p.v.y != want || p.v.x != 0 || p.v.nowrap {
			t.Errorf("stopped, keep %v: the cursor at %d,%d, want row %d", keep, p.v.x, p.v.y, want)
		}
	}
}

// TestRegionDropped: the window made shorter in steps, the region at its bottom and the program told only a frame or
// more later: no line above is lost, whatever the terminal did with the rows below the cursor.
func TestRegionDropped(t *testing.T) {
	var above []string
	for i := range 30 {
		above = append(above, fmt.Sprintf("line %d", i))
	}
	for _, h := range []int{1, 2, 4, 8} {
		for by := 1; by <= 6; by++ {
			for lag := 0; lag <= 3; lag++ {
				p := newPlace(t, 40, 24)
				p.tm.Write([]byte(strings.Join(above, "\n") + "\n"))
				p.r.Start()
				p.frame(h, 0)
				sizes := []int{24}
				f := 1
				for rows := 24 - by; rows >= 5; rows -= by {
					p.v.drop(rows)
					sizes = append(sizes, rows)
					p.r.fixed[1] = sizes[max(len(sizes)-1-lag, 0)]
					p.frame(h, f)
					f++
				}
				p.r.fixed[1] = p.v.rows
				p.r.Print([]byte("printed"))
				p.flush()
				p.frame(h, f)
				what := fmt.Sprintf("%d rows, by %d, told %d frames late", h, by, lag)
				if p.v.err != nil {
					t.Fatalf("%s: %v", what, p.v.err)
				}
				all := p.all()
				k := 0
				for _, l := range all {
					if k < 30 && l == above[k] || k == 30 && l == "printed" {
						k++
					}
				}
				if k != 31 {
					t.Fatalf("%s: %d of 31 lines left in order:\n%s", what, k, strings.Join(all, "\n"))
				}
				n := p.r.s.rows
				if n != min(h, p.v.rows-1) {
					t.Fatalf("%s: %d rows drawn", what, n)
				}
				for y := range n {
					if err := p.v.matches(p.r.s, p.v.y+y, y); err != nil {
						t.Fatalf("%s: %v\n%s", what, err, strings.Join(all, "\n"))
					}
				}
			}
		}
	}
}

// TestRegionPrintShorter: a line printed right after the window got shorter: the region is cut to it, no copy pushed
// into the history.
func TestRegionPrintShorter(t *testing.T) {
	p := newPlace(t, 40, 14)
	p.r.Start()
	p.frame(8, 1)
	p.v.drop(5)
	p.r.fixed[1] = 5
	p.r.Print([]byte("printed"))
	p.flush()
	if n := strings.Count(strings.Join(p.all(), "\n"), "1:0 "); n != 1 || p.r.s.rows != 4 {
		t.Errorf("%d copies of the first row, %d rows:\n%s", n, p.r.s.rows, strings.Join(p.all(), "\n"))
	}
}

// TestRegionWrap: Print's text wraps, the region's rows do not, and the terminal is left wrapping also where the modes
// were put back in between.
func TestRegionWrap(t *testing.T) {
	p := newPlace(t, 20, 12)
	p.r.Start()
	p.frame(2, 1)
	p.r.Print([]byte("x"))
	p.flush()
	b, err := os.ReadFile(p.out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, "\x1b[?7hx\r\n\x1b[?7l") {
		t.Errorf("the text is not written wrapping: %q", s)
	}
	if !p.v.nowrap {
		t.Error("the region's rows wrap after a Print")
	}
	p.tm.Restore()
	p.r.Print([]byte("y"))
	p.r.Stop(true)
	p.tm.Restore()
	p.flush()
	if p.v.nowrap || p.v.hidden {
		t.Errorf("left with nowrap %v, the cursor hidden %v", p.v.nowrap, p.v.hidden)
	}
}

// TestRegionAfterRestore: the terminal put back with the region up: the region stays there whole, and what comes after
// (its end, a frame) begins below it.
func TestRegionAfterRestore(t *testing.T) {
	for _, frame := range []bool{false, true} {
		for _, keep := range []bool{false, true} {
			p := newPlace(t, 40, 20)
			p.r.Start()
			p.frame(4, 1)
			p.tm.Restore()
			if frame {
				p.frame(3, 2)
			}
			p.r.Stop(keep)
			p.tm.Write([]byte("after\n"))
			p.flush()
			all := strings.Join(p.all(), "\n")
			want := 4
			if frame && keep {
				want = 7
			}
			if n := strings.Count(all, "中"); n != want || p.v.rowText(want) != "after" || p.v.err != nil {
				t.Errorf("frame %v, keep %v: %d rows, want %d (%v)\n%s", frame, keep, n, want, p.v.err, all)
			}
		}
	}
}

// TestRegionStopResized: the window changed since the last frame, and the region stops with no frame between: its last
// frame is drawn again whole (or erased), and the output goes on right below.
func TestRegionStopResized(t *testing.T) {
	for _, keep := range []bool{false, true} {
		p := newPlace(t, 80, 24)
		p.tm.Write([]byte("one\n"))
		p.r.Start()
		p.frame(4, 1)
		p.v.resize(30, 24)
		p.v.late = true // the frame is of the old width, cut
		p.r.fixed[0] = 30
		p.r.Stop(keep)
		p.tm.Write([]byte("after\n"))
		p.flush()
		want := map[bool]int{true: 5, false: 1}[keep]
		if p.v.rowText(0) != "one" || p.v.rowText(want) != "after" || p.v.rowText(want+1) != "" {
			t.Errorf("keep %v:\n%s", keep, strings.Join(p.all(), "\n"))
		}
	}
}

// TestRegionRoom: the room is the window's as it is now, past what a region can fill too.
func TestRegionRoom(t *testing.T) {
	p := newPlace(t, 80, 100)
	p.r.Start()
	if c, h := p.r.Room(); c != 79 || h != 100 {
		t.Errorf("%d by %d", c, h)
	}
	p.r.fixed = [2]int{30, 10}
	if c, h := p.r.Room(); c != 29 || h != 10 {
		t.Errorf("after a resize %d by %d", c, h)
	}
}
