package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// List shows the program's rows, one of them marked. It keeps no copy: Item is asked for what is in view, so moving through a million rows
// costs a frame what a hundred do; a filter and Refresh go over all of them. / filters: words that must all be in a row's name or note, in any case.
//
//	l := &ui.List{Count: len(files), Item: func(i int) (name, note string) { return files[i].Name, files[i].Kind }}
//
// The rows are the program's to change. A larger Count means rows added at the end, the others as they were: only the new are
// looked at. After any other change call Refresh. The mark stays on its row, by its index; where that is gone or
// filtered out it is on the nearest one shown (a Count that goes to 0 and back has lost it: Mark).
//
// Enter is the program's: a widget around the list takes it and asks At. While the list is on the screen its fields and
// the rows are changed in Full.Do.
type List struct {
	Count int                             // the rows there are (at most 2,147,483,647)
	Item  func(i int) (name, note string) // row i's words, which may come from outside; it does not allocate
	// ID is what a row is, wherever it stands; it does not allocate. With it Refresh keeps the mark on its row though that is at
	// another index now, and where it is gone the mark keeps its place, on another row, which At tells once a frame has shown it. No
	// two are the same: of two that are, the mark may go from one to the other, to the first. None: a row is its index.
	ID     func(row int) uint64
	NoFoot bool // no last row with the place and the hints: the program shows Keys. A filter is shown

	rows  rowset
	noteX int // the widest name so far
	seen  int // how many of the first rows were measured
}

// At is the row marked, -1 while none is shown. With ID it is a row the person can have meant: -1 too from when the marked one is
// gone, or hidden, until a frame has shown the mark in its new place, and keys that come before that move by what was seen. Without ID
// it may be another row than the one on the screen, after a Refresh: a key that deletes what is marked needs ID.
func (l *List) At() int {
	l.rows.settle(l)
	return l.rows.marked()
}

// Mark marks a row, by its index, and brings it into view: after a Refresh too, where what was marked is at another index now
// (ID does that by itself). A row that is not shown leaves the mark on the nearest one that is. While a filter is typed, Esc still goes
// back to where the person was.
func (l *List) Mark(row int) { l.rows.put(l, max(row, 0)) }

// Refresh looks at all rows again, before the next frame: they changed, not only by some at the end.
func (l *List) Refresh() { l.rows.again, l.seen = true, 0 }

// Keys is what the keys do now, or the filter's while it is typed (Keyed).
func (l *List) Keys(dst []Binding) []Binding { return append(dst, l.keys()...) }

func (l *List) keys() []Binding { return l.rows.keys(rowKeys, l.Count, false) }

func (l *List) total() int            { return l.Count }
func (l *List) ids() func(int) uint64 { return l.ID }
func (l *List) sorted() bool          { return false }
func (l *List) compare(a, b int) int  { return a - b }
func (l *List) holds(i int, word string) bool {
	name, note := l.Item(i)
	return holds(name, word) || holds(note, word)
}

// Height is its rows and the foot (Widget).
func (l *List) Height(int) (int, int) {
	n := max(l.Count, 1)
	if !l.NoFoot || l.rows.filtered() {
		return 2, n + 1
	}
	return 1, n
}

// Draw draws the rows in view (Widget).
func (l *List) Draw(f *Frame) {
	r := &l.rows
	r.settle(l)
	r.drawn, r.seen = r.drawn[:0], r.seen[:0]
	h := r.room(f.H, l.NoFoot || r.beside(f))
	if h < f.H {
		r.foot(f, f.H-1, l.keys())
	}
	if h == 0 {
		return
	}
	if r.len() == 0 {
		r.none(f, 0)
		return
	}
	for ; l.seen < min(r.n, rowsSeen); l.seen++ {
		l.widen(l.seen, cellsMax)
	}
	from, to := r.show(l, h)
	rowsX := f.rowsX()
	t, room := f.Look.Theme, f.W-rowsX
	if f.scrolls(h, r.len()) {
		room -= scrollX
	}
	most := max(room/2, 20)
	for i := from; i < to; i++ {
		l.widen(r.row(i), most)
	}
	noteX := min(l.noteX+2, most)
	for i := from; i < to; i++ {
		y := i - from
		name, note := l.Item(r.row(i))
		ns, ms := t.Text, t.Word(t.Muted)
		if st, own := f.rowStyle(y, i == r.at); own {
			ns, ms = st, st
		}
		if i == r.at {
			ns.Attr |= draw.Bold
		}
		f.Text(rowsX, y, room, name, ns)
		if note != "" {
			nx := max(wider(0, name, room)+2, noteX)
			if room-nx >= wider(0, note, 12) {
				f.Text(rowsX+nx, y, room-nx, note, ms)
			}
		}
	}
	f.thumb(0, h, from, r.len(), r.at-from)
	r.glow(f, 0, from, to)
}

func (l *List) widen(i, most int) {
	name, _ := l.Item(i)
	l.noteX = wider(l.noteX, name, most)
}

// Event takes the keys of Keys, the wheel and a click on a row (Widget).
func (l *List) Event(ev term.Event) Result { return l.rows.event(l, ev, l.keys(), 0) }
