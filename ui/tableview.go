package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// TableView is a table to move in: a header that stays, one row marked, sorted by a column, filtered as a List is. It keeps no copy
// of the cells: Cell is asked for those in view. Table is the other one: a command prints it, once.
//
// Columns are as wide as what was seen of them; in a narrow window those marked Cut give, down to their Min, and where that is
// not enough the left and right keys go by a column, and through one that is wider than the window. s sorts by the next
// column, S turns the order, and so does a click on the header.
//
// The rows are the program's to change. A larger Count means rows added at the end, the others as they were: only the new are
// looked at, and put where they belong. After any other change call Refresh. The mark stays on its row, by its
// index; where that is gone or filtered out it is on the nearest one shown (a Count that goes to 0 and back has lost it: Mark).
//
// Enter is the program's: a Bound round the table takes it and asks At. While the table is on the screen its fields and
// the rows are changed in Full.Do.
type TableView struct {
	Cols  []Col
	Count int // the rows there are (at most 2,147,483,647)
	// Cell is what stands in a row's column, which may come from outside, and its style (none: the column's). It does not
	// allocate.
	Cell func(row, col int) (string, draw.Style)
	// Compare orders two rows by a column: below 0, a is before b. Rows it calls equal stay as they come. None: no
	// sorting.
	Compare func(col, a, b int) int
	// ID is what a row is, wherever it stands; it does not allocate. With it Refresh keeps the mark on its row though that is at
	// another index now, and where it is gone the mark keeps its place, on another row, which At tells once a frame has shown it. No
	// two are the same: of two that are, the mark may go from one to the other, to the first. None: a row is its index.
	ID     func(row int) uint64
	NoFoot bool // no last row with the place and the hints: the program shows Keys. A filter is shown

	rows rowset
	by   int // the column sorted by, and one; 0: none
	desc bool
	wide []int // the columns' widths as seen, then as drawn
	seen int   // how many of the first rows were measured
	left int   // the first column drawn
	skip int   // cells of it that are left out, where it is wider than the window
	room int   // the cells there were for columns
	more bool  // there is more on the right
	gap  int   // the cells between two columns: more where the window has them to spare
	find int   // a column to bring into view, and one
	head struct {
		drawn      bool
		left, skip int
		x          int // where the first began
	} // as the last frame showed it: a click means that
}

// At is the row marked, -1 while none is shown. With ID it is a row the person can have meant: -1 too from when the marked one is
// gone, or hidden, until a frame has shown the mark in its new place, and keys that come before that move by what was seen. Without ID
// it may be another row than the one on the screen, after a Refresh: a key that deletes what is marked needs ID.
func (t *TableView) At() int {
	t.settle()
	return t.rows.marked()
}

// Mark marks a row, by its index, and brings it into view: after a Refresh too, where what was marked is at another index now
// (ID does that by itself). A row that is not shown leaves the mark on the nearest one that is. While a filter is typed, Esc still goes
// back to where the person was.
func (t *TableView) Mark(row int) { t.rows.put(t, max(row, 0)) }

// SortBy sorts by a column (-1: as they come); desc: the greatest first. The mark stays on its row.
func (t *TableView) SortBy(col int, desc bool) {
	if t.Compare == nil || col >= len(t.Cols) {
		return
	}
	for t.mute(col) {
		col--
	}
	t.by, t.desc, t.find, t.rows.again = max(col, -1)+1, desc, max(col, -1)+1, true
}

// Refresh looks at all rows again, and sorts them, before the next frame: they changed, not only by some at the end. No
// column gets narrower.
func (t *TableView) Refresh() { t.rows.again, t.seen = true, 0 }

// Keys is what the keys do now, or the filter's while it is typed (Keyed).
func (t *TableView) Keys(dst []Binding) []Binding { return append(dst, t.keys()...) }

func (t *TableView) keys() []Binding {
	t.fit()
	base := sortKeys
	if t.Compare == nil || len(t.Cols) == 0 {
		base = rowKeys
	}
	return t.rows.keys(base, t.Count, t.left > 0 || t.skip > 0 || t.more)
}

func (t *TableView) total() int            { return t.Count }
func (t *TableView) ids() func(int) uint64 { return t.ID }
func (t *TableView) holds(row int, word string) bool {
	for c := range t.Cols {
		if s, _ := t.Cell(row, c); holds(s, word) {
			return true
		}
	}
	return false
}

func (t *TableView) sorted() bool { return t.by > 0 }
func (t *TableView) compare(a, b int) int {
	if t.by > 0 {
		if c := t.Compare(t.by-1, a, b); c != 0 {
			if (c < 0) != t.desc {
				return -1
			}
			return 1
		}
	}
	return a - b
}

// fit forgets what was of columns, or of an order, that are no more.
func (t *TableView) fit() {
	n := len(t.Cols)
	if len(t.wide) != 2*n {
		t.wide, t.seen, t.rows.again = make([]int, 2*n), 0, true
		t.left, t.skip, t.more, t.head.drawn = 0, 0, false, false
	}
	if t.by > n || t.by > 0 && t.Compare == nil {
		t.by, t.rows.again = 0, true
	}
	if t.find > n {
		t.find = 0
	}
}

func (t *TableView) settle() {
	t.fit()
	t.rows.settle(t)
}

// Height is the header, the rows and the foot (Widget).
func (t *TableView) Height(int) (int, int) {
	n := max(t.Count, 1) + 1
	if !t.NoFoot || t.rows.filtered() {
		return 3, n + 1
	}
	return 2, n
}

const (
	colGap    = 2
	colGapMax = 6 // farther apart the eye loses the row
)

// widths is each column's as it is drawn in room columns, and settles which is the first.
func (t *TableView) widths(from, to, room int) []int {
	n := len(t.Cols)
	wide, w := t.wide[:n], t.wide[n:]
	room = max(room, 1)
	t.room = room
	for ; t.seen < min(t.rows.n, rowsSeen); t.seen++ {
		for c := range wide {
			t.widen(wide, t.seen, c, cellsMax)
		}
	}
	// To twice the window: a column that wide is cut, or gone through, as one far wider is, whose end is found on the way.
	for c := range wide {
		most := 2 * room
		if c == t.left {
			most += t.skip
		}
		for i := from; i < to && wide[c] < most; i++ {
			t.widen(wide, t.rows.row(i), c, most)
		}
	}
	total := 0
	t.gap = colGap
	for c := range w {
		k := wider(0, t.Cols[c].Head, cellsMax)
		if t.Compare != nil && k > 0 {
			k += 2 // the arrow's, so that sorting moves nothing
		}
		if t.over(c) {
			k -= 1 + wide[c+1]
		}
		w[c] = max(wide[c], k)
		total += w[c]
		if c > 0 {
			total += t.before(c)
		}
	}
	total = cutCols(t.Cols, w, total, room)
	last := 0 // the first column that all the rest is seen from
	for ; last < n-1 && total > room; last++ {
		total -= w[last] + t.before(last+1)
	}
	if c := t.find - 1; c >= 0 {
		if c != t.left {
			t.skip = 0
		}
		t.left = min(t.left, c)
		for end := t.xOf(w, c) + w[c]; t.left < c && end > room; t.left++ {
			end -= w[t.left] + t.before(t.left+1)
		}
		t.find = 0
	}
	if t.left > last {
		t.left, t.skip = last, 0
	}
	t.skip = max(min(t.skip, w[t.left]-room), 0)
	t.more = t.left < last || w[t.left]-t.skip > room
	t.spread(room - total)
	return w
}

// spread gives the cells to spare to the space between the columns; what is left then stays at the right end.
func (t *TableView) spread(spare int) {
	if spare <= 0 || t.left > 0 || t.more {
		return
	}
	n := 0
	for c := 1; c < len(t.Cols); c++ {
		n += b2i(!t.Cols[c].Near)
	}
	if n > 0 {
		t.gap = min(colGap+spare/n, colGapMax)
	}
}

// over is whether the head of column c goes on over the next, which has none and stands near: a mark, and its word.
func (t *TableView) over(c int) bool { return t.mute(c+1) && !t.Cols[c].Right }

// mute is whether column c belongs to the one before it, and has no head to sort by.
func (t *TableView) mute(c int) bool {
	return c > 0 && c < len(t.Cols) && t.Cols[c].Near && t.Cols[c].Head == ""
}

// before is the cells between column c and the one before it.
func (t *TableView) before(c int) int {
	if c < len(t.Cols) && t.Cols[c].Near {
		return 1
	}
	return t.gap
}

// xOf is where column c begins, from the first drawn.
func (t *TableView) xOf(w []int, c int) (x int) {
	for i := t.left; i < c; i++ {
		x += w[i] + t.before(i+1)
	}
	return x
}

func (t *TableView) widen(wide []int, row, c, most int) {
	s, _ := t.Cell(row, c)
	wide[c] = wider(wide[c], s, most)
}

// Draw draws the header and the rows in view (Widget).
func (t *TableView) Draw(f *Frame) {
	r := &t.rows
	t.settle()
	r.drawn, r.seen, t.head.drawn = r.drawn[:0], r.seen[:0], false
	h := r.room(f.H, t.NoFoot || r.beside(f))
	if h > 0 && len(t.Cols) > 0 {
		t.body(f, h)
	}
	if h < f.H {
		r.foot(f, f.H-1, t.keys())
	}
}

// body is all but the foot, in h rows.
func (t *TableView) body(f *Frame, h int) {
	r := &t.rows
	from, to := r.show(t, h-1)
	rowsX := f.rowsX()
	room := f.W - rowsX
	if f.scrolls(h-1, r.len()) {
		room -= scrollX
	}
	w := t.widths(from, to, room)
	t.top(f, w)
	if h == 1 {
		return
	}
	if r.len() == 0 {
		r.none(f, 1)
		return
	}
	for i := from; i < to; i++ {
		y, row, x := i-from+1, r.row(i), rowsX-t.skip // the skipped cells fall outside the clip
		all, own := f.rowStyle(y, i == r.at)
		was := f.S.Clip(layout.Rect{X: rowsX, W: room, H: f.H})
		for c := t.left; c < len(w) && x < rowsX+room; c++ {
			s, st := t.Cell(row, c)
			if st == (draw.Style{}) {
				st = t.Cols[c].Style
			}
			if own {
				st = f.onRow(st, all)
			}
			if i == r.at && c == 0 {
				st.Attr |= draw.Bold
			}
			at := x
			if t.Cols[c].Right {
				at += w[c] - wider(0, s, w[c])
			}
			f.Text(at, y, min(x+w[c], rowsX+room)-at, s, st)
			x += w[c] + t.before(c+1)
		}
		f.S.SetClip(was)
	}
	f.thumb(1, h-1, from, r.len(), r.at-from+1)
	r.glow(f, 1, from, to)
}

// top is the header; that of a column gone through stays beside what is seen of it.
func (t *TableView) top(f *Frame, w []int) {
	th, g, x := f.Look.Theme, f.Look.Glyphs, f.rowsX()
	mute, before := th.Word(th.Faint), x/2
	t.head.drawn, t.head.left, t.head.skip, t.head.x = true, t.left, t.skip, x
	edge := f.W
	if t.more {
		edge -= 2 // the mark's
	}
	for c := t.left; c < len(w) && x < f.W; c++ {
		next := x + w[c] + t.before(c+1)
		col, st, arrow, all := &t.Cols[c], mute, "", w
		w := w[c]
		if t.over(c) {
			w += 1 + all[c+1]
		}
		if c == t.left {
			w -= t.skip
		}
		if c == t.by-1 {
			st, arrow = th.hintKey(), g.Asc
			if t.desc {
				arrow = g.Desc
			}
		}
		n, end := wider(0, col.Head, cellsMax), min(x+w, edge)
		at := x
		if col.Right {
			at = max(end-n, x)
		}
		if arrow != "" { // before a number's head, whose end is the numbers' own
			if col.Right {
				f.Text(max(at-2, x), 0, 1, arrow, st)
				at = max(at, x+2)
			} else {
				f.Text(min(at+n+1, end-1), 0, 1, arrow, st)
				end = max(min(end, at+w-2), at)
			}
		}
		if end > at {
			f.Text(at, 0, end-at, col.Head, st)
		}
		if x = next; c == t.left {
			x -= t.skip
		}
	}
	if t.left > 0 || t.skip > 0 {
		f.S.Text(before, 0, "<", mute)
	}
	if t.more {
		f.S.Text(f.W-1, 0, ">", mute)
	}
}

// Event takes the keys of Keys, the wheel, and a click on a row or on the header (Widget).
func (t *TableView) Event(ev term.Event) Result {
	keys := t.keys()
	if ev.Kind == term.KindMouse && ev.Type == term.Press {
		switch {
		case ev.Button == 66:
			return t.side(-1)
		case ev.Button == 67:
			return t.side(1)
		case ev.Button == 0 && ev.Y == 0:
			return t.click(ev.X)
		}
	}
	switch act, _ := Match(keys, ev); act {
	case rowsLeft:
		return t.side(-1)
	case rowsRight:
		return t.side(1)
	case rowsSort:
		c := t.by
		for t.mute(c) {
			c++
		}
		t.SortBy(c%len(t.Cols), false)
		return Used
	case rowsTurn:
		t.SortBy(max(t.by-1, 0), t.by > 0 && !t.desc)
		return Used
	}
	return t.rows.event(t, ev, keys, 1)
}

// side goes a column on, or most of a window through one that is wider.
func (t *TableView) side(d int) Result {
	if t.left == 0 && t.skip == 0 && !t.more {
		return Ignored
	}
	n, step := len(t.Cols), max(t.room*3/4, 1)
	over := t.wide[n+t.left] - t.room // the cells of the first column that there is no room for
	switch {
	case d < 0 && t.skip > 0:
		t.skip = max(t.skip-step, 0)
	case d < 0:
		t.left = max(t.left-1, 0)
	case t.skip < over:
		t.skip = min(t.skip+step, over)
	case t.left < n-1:
		t.left, t.skip = t.left+1, 0
	}
	return Used
}

// click sorts by the column whose head is at x, or turns its order.
func (t *TableView) click(x int) Result {
	n := len(t.Cols)
	if t.Compare == nil || !t.head.drawn {
		return Ignored
	}
	at := t.head.x - t.head.skip
	for c := t.head.left; c < n; c++ {
		w := t.wide[n+c]
		if t.mute(c + 1) {
			w++ // the cell between the two too
		}
		if x >= max(at, t.head.x) && x < at+w {
			for t.mute(c) {
				c--
			}
			t.SortBy(c, t.by == c+1 && !t.desc)
			return Used
		}
		if at += w; !t.mute(c + 1) {
			at += t.before(c + 1)
		}
	}
	return Ignored
}
