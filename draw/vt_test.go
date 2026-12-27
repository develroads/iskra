package draw

import (
	"fmt"
	"strconv"
	"strings"
)

// vt is a small terminal for the tests: it reads what a screen writes (the sequences the renderer and the region
// use, nothing else: anything unknown is an error) into cells, so a test compares what a terminal would show with
// what was drawn. A new line returns the carriage (a tty's output processing, ONLCR); a line feed on the last row
// scrolls (the top row into the history). Writing in the last column is an error: the renderer never does (a
// pending wrap is what corrupts a region).
type vt struct {
	cols, rows int
	cell       [][]vcell
	hist       []string // rows scrolled off the top
	x, y       int
	st         Style
	hidden     bool
	sync       int
	err        error
	lastOK     bool // the last column may be written (a full screen's): the cursor then waits there to wrap
	nowrap     bool // DECAWM off: what is past the last column is written over it
	late       bool // the program was not told of the window's size: it may write in the last column
	pending    bool // a cell was written in the last column: the next printed cell would wrap
}

type vcell struct {
	s  string // the cluster ("" the right half of a wide one)
	st Style
}

func newVT(cols, rows int) *vt {
	v := &vt{cols: cols, rows: rows}
	for range rows {
		v.cell = append(v.cell, v.blankRow())
	}
	return v
}

func (v *vt) blankRow() []vcell {
	r := make([]vcell, v.cols)
	for i := range r {
		r[i] = vcell{s: " "}
	}
	return r
}

func (v *vt) fail(f string, a ...any) {
	if v.err == nil {
		v.err = fmt.Errorf(f, a...)
	}
}

func (v *vt) lf() {
	if v.y == v.rows-1 {
		v.hist = append(v.hist, v.rowText(0))
		copy(v.cell, v.cell[1:])
		v.cell[v.rows-1] = v.blankRow()
	} else {
		v.y++
	}
}

func (v *vt) Write(b []byte) (int, error) {
	s := string(b)
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\r':
			v.x, v.pending = 0, false
			i++
		case c == '\n':
			v.x, v.pending = 0, false
			v.lf()
			i++
		case c == 0x1b:
			n := v.esc(s[i:])
			if n == 0 {
				v.fail("an escape not read: %q", s[i:min(len(s), i+12)])
				return len(b), nil
			}
			i += n
		case c < 0x20 || c == 0x7f:
			v.fail("a control byte %#x", c)
			i++
		default:
			n, w, _ := Next(s[i:])
			cl := s[i : i+n]
			i += n
			if w == 0 {
				v.fail("a cluster of no width written: %q", cl)
				continue
			}
			if v.pending {
				v.fail("written past the last column (it would wrap): %q", cl)
			}
			if v.nowrap && !v.late && v.x+w > v.cols-1 {
				v.fail("written into the last column of a window whose size is known: %q", cl)
			}
			if v.nowrap && v.x+w > v.cols-1 && w == 1 {
				if v.x > 0 && v.cell[v.y][v.cols-1].s == "" {
					v.cell[v.y][v.cols-2] = vcell{s: " "}
				}
				v.cell[v.y][v.cols-1] = vcell{s: cl, st: v.st}
				v.x = v.cols - 1
				continue
			}
			if v.x+w > v.cols-1 && !v.lastOK && !v.nowrap {
				v.fail("written into the last column: %q at %d", cl, v.x)
			}
			if v.x+w > v.cols {
				continue
			}
			row := v.cell[v.y]
			// a half of a wide cell overwritten: the other half goes (as terminals do)
			for k := v.x; k < v.x+w; k++ {
				if row[k].s == "" && k > 0 {
					row[k-1] = vcell{s: " ", st: row[k-1].st}
				}
				if k+1 < v.cols && row[k+1].s == "" && (k == v.x+w-1) {
					row[k+1] = vcell{s: " ", st: row[k+1].st}
				}
			}
			row[v.x] = vcell{s: cl, st: v.st}
			if w == 2 {
				row[v.x+1] = vcell{s: "", st: v.st}
			}
			v.x += w
			if v.x == v.cols && v.lastOK { // the cursor stays on the last column, a wrap pending
				v.x, v.pending = v.cols-1, true
			}
		}
	}
	return len(b), nil
}

// esc reads one sequence at s[0] (ESC) and applies it; 0 when it is not one this terminal knows.
func (v *vt) esc(s string) int {
	if strings.HasPrefix(s, "\x1bD") { // IND: down, the column kept, scrolling at the bottom
		x := v.x
		v.lf()
		v.x, v.pending = x, false
		return 2
	}
	if len(s) < 3 || s[1] != '[' {
		return 0
	}
	j := 2
	priv := false
	if s[j] == '?' {
		priv = true
		j++
	}
	k := j
	for k < len(s) && (s[k] >= '0' && s[k] <= '9' || s[k] == ';') {
		k++
	}
	if k >= len(s) {
		return 0
	}
	params := s[j:k]
	f := s[k]
	var ps []int
	if params != "" {
		for _, p := range strings.Split(params, ";") {
			n, _ := strconv.Atoi(p)
			ps = append(ps, n)
		}
	}
	p1 := func() int {
		if len(ps) == 0 || ps[0] == 0 {
			return 1
		}
		return ps[0]
	}
	if priv {
		switch {
		case params == "25" && f == 'l':
			v.hidden = true
		case params == "25" && f == 'h':
			v.hidden = false
		case params == "7":
			v.nowrap = f == 'l'
		case params == "2026" && f == 'h':
			v.sync++
		case params == "2026" && f == 'l':
			v.sync--
		default:
			return 0
		}
		return k + 1
	}
	switch f {
	case 'A':
		v.y = max(v.y-p1(), 0)
	case 'B':
		v.y = min(v.y+p1(), v.rows-1)
	case 'C':
		v.x = min(v.x+p1(), v.cols-1)
	case 'D':
		v.x = max(v.x-p1(), 0)
	case 'G':
		v.x = min(p1()-1, v.cols-1)
	case 'H':
		r, c := 1, 1
		if len(ps) > 0 && ps[0] > 0 {
			r = ps[0]
		}
		if len(ps) > 1 && ps[1] > 0 {
			c = ps[1]
		}
		v.y, v.x = min(r-1, v.rows-1), min(c-1, v.cols-1)
	case 'K':
		if len(ps) == 1 && ps[0] == 2 {
			v.cell[v.y] = v.blankRow()
			for i := range v.cell[v.y] {
				v.cell[v.y][i].st = Style{Bg: v.st.Bg}
			}
		} else if len(ps) == 0 || ps[0] == 0 {
			for i := v.x; i < v.cols; i++ {
				v.cell[v.y][i] = vcell{s: " ", st: Style{Bg: v.st.Bg}}
			}
			if v.x > 0 && v.cell[v.y][v.x].s == "" {
				v.cell[v.y][v.x-1] = vcell{s: " "}
			}
		} else {
			return 0
		}
	case 'J':
		if len(ps) != 0 && ps[0] != 0 {
			return 0
		}
		if v.x == 0 && v.y == 0 { // from the first cell tmux keeps what was there in its history
			for y := range v.rows {
				if t := v.rowText(y); t != "" {
					v.hist = append(v.hist, t)
				}
			}
		}
		for i := v.x; i < v.cols; i++ {
			v.cell[v.y][i] = vcell{s: " "}
		}
		for y := v.y + 1; y < v.rows; y++ {
			v.cell[y] = v.blankRow()
		}
	case 'm':
		v.sgr(ps)
		return k + 1 // a style keeps a pending wrap
	default:
		return 0
	}
	v.pending = false // a move or an erase ends it (xterm's)
	return k + 1
}

func (v *vt) sgr(ps []int) {
	if len(ps) == 0 {
		v.st = Style{}
		return
	}
	for i := 0; i < len(ps); i++ {
		p := ps[i]
		switch {
		case p == 0:
			v.st = Style{}
		case p == 1:
			v.st.Attr |= Bold
		case p == 2:
			v.st.Attr |= Dim
		case p == 3:
			v.st.Attr |= Italic
		case p == 4:
			v.st.Attr |= Underline
		case p == 7:
			v.st.Attr |= Reverse
		case p == 9:
			v.st.Attr |= Strike
		case p == 22:
			v.st.Attr &^= Bold | Dim
		case p == 23:
			v.st.Attr &^= Italic
		case p == 24:
			v.st.Attr &^= Underline
		case p == 27:
			v.st.Attr &^= Reverse
		case p == 29:
			v.st.Attr &^= Strike
		case p >= 30 && p <= 37:
			v.st.Fg = Palette(uint8(p - 30))
		case p >= 90 && p <= 97:
			v.st.Fg = Palette(uint8(p - 90 + 8))
		case p >= 40 && p <= 47:
			v.st.Bg = Palette(uint8(p - 40))
		case p >= 100 && p <= 107:
			v.st.Bg = Palette(uint8(p - 100 + 8))
		case p == 39:
			v.st.Fg = 0
		case p == 49:
			v.st.Bg = 0
		case p == 38 || p == 48:
			var c Color
			if i+2 < len(ps) && ps[i+1] == 5 {
				c = Palette(uint8(ps[i+2]))
				i += 2
			} else if i+4 < len(ps) && ps[i+1] == 2 {
				c = RGB(uint8(ps[i+2]), uint8(ps[i+3]), uint8(ps[i+4]))
				i += 4
			} else {
				v.fail("SGR %v", ps)
				return
			}
			if p == 38 {
				v.st.Fg = c
			} else {
				v.st.Bg = c
			}
		default:
			v.fail("SGR %d", p)
		}
	}
}

// rowText is row y's text, trailing spaces cut.
func (v *vt) rowText(y int) string {
	var b strings.Builder
	for _, c := range v.cell[y] {
		b.WriteString(c.s)
	}
	return strings.TrimRight(b.String(), " ")
}

// matches says where the terminal's row y (from column 0, cols cells) differs from the screen's back row sy.
func (v *vt) matches(s *Screen, y, sy int) error {
	row := s.back[sy*s.stride : sy*s.stride+s.cols]
	for x := 0; x < s.cols; x++ {
		c := row[x]
		got := v.cell[y][x]
		if c.w == 0 {
			if got.s != "" {
				return fmt.Errorf("row %d col %d: %q, want a wide cell's right half", y, x, got.s)
			}
			continue
		}
		want := string(c.t[:min(int(c.n), 4)])
		if c.n == pooled {
			k := int(c.t[0]) | int(c.t[1])<<8
			want = string(s.pool.b[k][:s.pool.l[k]])
		}
		st := Style{Fg: c.fg, Bg: c.bg, Attr: c.attr}
		if got.s != want || got.st != st {
			return fmt.Errorf("row %d col %d: %q %+v, want %q %+v", y, x, got.s, got.st, want, st)
		}
	}
	return nil
}

// clip gives the terminal a new width as xterm and GNU screen do: rows are cut or widened, none rewrapped; the cursor
// stays on its row.
func (v *vt) clip(cols int) {
	for y, row := range v.cell {
		r := make([]vcell, cols)
		for i := range r {
			r[i] = vcell{s: " "}
		}
		n := copy(r, row)
		if n < len(row) && row[n].s == "" { // half a wide cell left
			r[n-1] = vcell{s: " "}
		}
		v.cell[y] = r
	}
	v.cols, v.x = cols, min(v.x, cols-1)
}

// drop makes the terminal rows high as tmux does: rows below the cursor go first, whatever they hold, then rows from
// the top into the history. Higher, blank rows come at the bottom.
func (v *vt) drop(rows int) {
	for len(v.cell) > rows && len(v.cell)-1 > v.y {
		v.cell = v.cell[:len(v.cell)-1]
	}
	for len(v.cell) > rows {
		v.hist = append(v.hist, v.rowText(0))
		v.cell = v.cell[1:]
		v.y--
	}
	for len(v.cell) < rows {
		v.cell = append(v.cell, v.blankRow())
	}
	v.rows = rows
}

// resize gives the terminal a new size as most terminals do: a row longer than the new width is rewrapped
// into as many rows as it takes (the region's rows are hard lines: none was wrapped by the terminal), the cursor
// staying on its line's first piece; rows past the bottom go to the history from the top.
func (v *vt) resize(cols, rows int) {
	var all [][]vcell
	cy := 0
	for y := 0; y < v.rows; y++ {
		row := v.cell[y]
		n := len(row)
		for n > 0 && row[n-1].s == " " && row[n-1].st == (Style{}) {
			n--
		}
		if y == v.y {
			cy = len(all)
			if v.x < n { // on the piece that has it
				cy += v.x / cols
			}
		}
		if n == 0 {
			all = append(all, nil)
			continue
		}
		for i := 0; i < n; {
			k := min(cols, n-i)
			if i+k < n && row[i+k].s == "" { // a wide cell is not split
				k--
			}
			all = append(all, row[i:i+k])
			i += k
		}
	}
	// the rows below the cursor's last content that are empty are dropped first (the screen shrinks from there)
	for len(all) > rows && len(all)-1 > cy && all[len(all)-1] == nil {
		all = all[:len(all)-1]
	}
	for len(all) > rows {
		var b strings.Builder
		for _, c := range all[0] {
			b.WriteString(c.s)
		}
		v.hist = append(v.hist, strings.TrimRight(b.String(), " "))
		all = all[1:]
		cy--
	}
	v.cols, v.rows = cols, rows
	v.cell = nil
	for y := 0; y < rows; y++ {
		r := v.blankRow()
		if y < len(all) {
			copy(r, all[y])
		}
		v.cell = append(v.cell, r)
	}
	v.y, v.x = max(cy, 0), 0
}
