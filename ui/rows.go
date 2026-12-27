package ui

import (
	"bytes"
	"math"
	"slices"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// source is a program's rows, as a rowset asks for them.
type source interface {
	total() int
	holds(row int, word string) bool // word is somewhere in the row, in any case
	sorted() bool
	compare(a, b int) int // the order of two rows, which are never equal, where they are sorted
	ids() func(row int) uint64
}

// ident is which row a mark is on: a program's rows may be at other indices after a Refresh.
type ident struct {
	id uint64
	ok bool // it was asked; else the index alone counts
	// The mark came here since its own row went, and no frame has shown it here: nobody means this one.
	unseen bool
}

func identOf(src source, row int) ident {
	if f := src.ids(); f != nil && row >= 0 && row < src.total() {
		return ident{id: f(row), ok: true}
	}
	return ident{}
}

// rowset is what List and TableView share: which rows are shown and in what order, the one marked, the part in view, the
// filter. A frame costs what is in view, however many rows there are. What goes over the rows waits for a frame, for At, or for
// a key that moves among them: keys of a filter typed between two frames cost one pass, and so do three sorts. Rows that
// are added are sifted and sorted alone, and merged.
type rowset struct {
	n      int     // how many of the rows are in order and shown
	order  []int32 // the rows sorted; none: as they come
	shown  []int32 // those the filter lets through, in that order
	sifted bool    // shown counts
	again  bool    // the rows are others, or in another order: all of it anew
	moved  bool    // cur is not yet found among them
	by     [filterMax]byte
	nby    int // the filter that shown is of
	at     int // the place marked
	cur    int // the row marked
	own    int // where the mark returns when a filter is left that was not kept; else cur
	curID  ident
	ownID  ident
	drawn  []int32 // the rows the last frame showed: a click means these
	seen   []ident // and which they were
	spot   int     // the mark's place among them, and one; 0: it is not there
	fresh  bool    // rows, order and filter are as that frame had them
	top    int
	page   int
	begun  bool // a row was marked; until then it is the first shown, not the program's first
	typing bool
	q      *edit // from the first / on
	b      [64]byte
	tail   Ease // the light behind the mark, on its way to it
}

const (
	rowsX    = 3 // where a row's words begin, behind the pointer (Frame.rowsX)
	wheel    = 3 // rows a turn of the wheel
	rowsSeen = 1000
	cellsMax = 1024 // the first rows' texts are measured no further
	rowsRoom = 1024 // places a buffer may have to spare, beside a quarter
)

const (
	rowsSort = iota + 100
	rowsTurn
	rowsLeft
	rowsRight
)

// Of these the first two count only where there is more at the sides, and the last, Esc, only while there is a filter; else
// they are the program's.
var (
	rowKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyLeft}, {Key: 'h'}}, Act: rowsLeft},
		{Keys: [4]Stroke{{Key: term.KeyRight}, {Key: 'l'}}, Act: rowsRight},
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: 'p', Mod: term.ModCtrl}}, Act: listUp, Hint: Hint{"↑↓", "move"}},
		{Keys: [4]Stroke{{Key: '/'}}, Act: listFilter, Hint: Hint{"/", "filter"}},
		{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'j'}, {Key: 'n', Mod: term.ModCtrl}}, Act: listDown},
		{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: listPageUp},
		{Keys: [4]Stroke{{Key: term.KeyPageDown}}, Act: listPageDown},
		{Keys: [4]Stroke{{Key: term.KeyHome}, {Key: 'g'}}, Act: listFirst},
		{Keys: [4]Stroke{{Key: term.KeyEnd}, {Key: 'G'}}, Act: listLast},
		{Keys: [4]Stroke{{Key: term.KeyEscape}}, Act: listLeave, Hint: Hint{"esc", "no filter"}},
	}
	sortKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyLeft}, {Key: 'h'}}, Act: rowsLeft},
		{Keys: [4]Stroke{{Key: term.KeyRight}, {Key: 'l'}}, Act: rowsRight},
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: 'p', Mod: term.ModCtrl}}, Act: listUp, Hint: Hint{"↑↓", "move"}},
		{Keys: [4]Stroke{{Key: '/'}}, Act: listFilter, Hint: Hint{"/", "filter"}},
		{Keys: [4]Stroke{{Key: 's'}}, Act: rowsSort, Hint: Hint{"s", "sort"}},
		{Keys: [4]Stroke{{Key: 'S'}}, Act: rowsTurn, Hint: Hint{"S", "reverse"}, More: true},
		{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'j'}, {Key: 'n', Mod: term.ModCtrl}}, Act: listDown},
		{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: listPageUp},
		{Keys: [4]Stroke{{Key: term.KeyPageDown}}, Act: listPageDown},
		{Keys: [4]Stroke{{Key: term.KeyHome}, {Key: 'g'}}, Act: listFirst},
		{Keys: [4]Stroke{{Key: term.KeyEnd}, {Key: 'G'}}, Act: listLast},
		{Keys: [4]Stroke{{Key: term.KeyEscape}}, Act: listLeave, Hint: Hint{"esc", "no filter"}},
	}
	rowFilterKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'p', Mod: term.ModCtrl}}, Act: listUp, Hint: Hint{"↑↓", "move"}},
		{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: listEnter, Hint: Hint{"enter", "keep filter"}},
		{Keys: [4]Stroke{{Key: term.KeyEscape}}, Act: listLeave, Hint: Hint{"esc", "no filter"}},
		{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'n', Mod: term.ModCtrl}}, Act: listDown},
		{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: listPageUp},
		{Keys: [4]Stroke{{Key: term.KeyPageDown}}, Act: listPageDown},
		{Keys: [4]Stroke{{Key: term.KeyBackspace}, {Key: 'h', Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModShift}}, Act: listErase, Text: true},
		{Keys: [4]Stroke{{Key: 'u', Mod: term.ModCtrl}}, Act: listClear},
	}
)

// keys are those of base that do something now, or the filter's while it is typed.
func (r *rowset) keys(base []Binding, rows int, side bool) []Binding {
	if r.typing {
		return rowFilterKeys
	}
	from, to := 2, len(base)
	if side {
		from = 0
	}
	if !r.filtered() {
		if to--; rows <= 0 {
			to = 2
		}
	}
	return base[from:to]
}

func (r *rowset) filter() []byte {
	if r.q == nil {
		return nil
	}
	return r.q.text()
}

func (r *rowset) filtered() bool { return r.typing || len(r.filter()) > 0 }

// len is how many rows are shown, row the one at place i of them.
func (r *rowset) len() int {
	if r.sifted {
		return len(r.shown)
	}
	return max(r.n, 0)
}

func (r *rowset) row(i int) int {
	switch {
	case r.sifted:
		return int(r.shown[i])
	case len(r.order) > 0:
		return int(r.order[i])
	}
	return i
}

// marked is the row marked, -1: none is shown, or none that somebody can have meant.
func (r *rowset) marked() int {
	if r.len() == 0 || r.curID.unseen {
		return -1
	}
	return r.cur
}

// put marks a row, wherever it is, for the program: Esc in a filter that is being typed still goes back to where the person was.
func (r *rowset) put(src source, row int) {
	r.cur, r.curID, r.moved, r.begun, r.spot = row, identOf(src, row), true, true, 0
	if !r.typing {
		r.own, r.ownID = r.cur, r.curID
	}
}

// find puts cur and own to where their rows are among n now, in one pass at most, and says which are gone.
func (r *rowset) find(ids func(int) uint64, n int) (cur, own bool) {
	cur = r.curID.ok && (r.cur >= n || ids(r.cur) != r.curID.id)
	own = r.ownID.ok && (r.own >= n || ids(r.own) != r.ownID.id)
	for k := 0; k < n && (cur || own); k++ {
		id := ids(k)
		if cur && id == r.curID.id {
			r.cur, cur = k, false
		}
		if own && id == r.ownID.id {
			r.own, own = k, false
		}
	}
	return cur, own
}

// settle brings what is shown up to the filter, the order and how many rows there are. The mark stays on its row; where that
// is not shown, it goes to the next one after it that is, else to the last before it. Where the rows have IDs and its own is
// gone, it keeps its place.
func (r *rowset) settle(src source) {
	n := min(max(src.total(), 0), math.MaxInt32)
	q := bytes.TrimRight(r.filter(), " ")
	same := bytes.Equal(q, r.by[:r.nby])
	if n == r.n && same && !r.again && !r.moved {
		return
	}
	ids := src.ids()
	r.fresh = false
	if ids != nil && n == 0 { // the marks wait for their rows
		if !same && !r.moved {
			r.cur, r.curID = r.own, r.ownID
		}
		r.n, r.nby, r.again, r.sifted = 0, copy(r.by[:], q), false, false
		r.order, r.shown = r.order[:0], r.shown[:0]
		return
	}
	gone, ownGone := false, false
	if ids != nil && (r.again || n < r.n || r.n == 0) {
		gone, ownGone = r.find(ids, n)
	}
	row, unseen, ownUnseen := r.cur, r.curID.unseen, r.ownID.unseen || ownGone
	if !same && !r.moved {
		row, gone, unseen = r.own, ownGone, ownUnseen // so that a filter typed on and erased finds back
	}
	unseen = unseen || gone
	if r.again || n < r.n {
		r.order, r.shown = spare(r.order, n), spare(r.shown, n)[:0]
		if !src.sorted() || len(r.order) != n { // else it is sorted from the order it had, which is often near
			r.order = r.order[:0]
		}
		r.n, r.sifted = 0, false
	}
	switch {
	case !src.sorted():
	case r.n == 0 && len(r.order) == n:
		sortRows(src, r.order)
	default:
		r.order = r.add(src, r.order, r.n, n, nil)
	}
	switch {
	case len(q) == 0:
		r.shown, r.sifted = r.shown[:0], false
	case r.sifted && bytes.HasPrefix(q, r.by[:r.nby]):
		if !same { // what holds the longer filter held the one it was typed on from
			to := r.shown[:0]
			for _, k := range r.shown {
				if lets(src, int(k), q) {
					to = append(to, k)
				}
			}
			r.shown = to
		}
		r.shown = r.add(src, r.shown, r.n, n, q)
	case len(r.order) > 0:
		r.shown = grow(r.shown[:0], n)
		for _, k := range r.order {
			if lets(src, int(k), q) {
				r.shown = append(r.shown, k)
			}
		}
		r.sifted = true
	default:
		r.shown, r.sifted = r.add(src, grow(r.shown[:0], n), 0, n, q), true
	}
	r.n, r.nby, r.again, r.moved = n, copy(r.by[:], q), false, false

	r.cur, r.own = min(row, max(n-1, 0)), min(r.own, max(n-1, 0))
	at := r.at
	r.at = 0
	if r.len() > 0 {
		switch {
		case gone:
			r.at = min(at, r.len()-1)
		case r.begun:
			r.at = r.place(src, r.cur)
		}
		to := r.row(r.at)
		unseen = unseen || r.begun && to != r.cur
		if r.begun, r.cur = true, to; !r.typing || ownGone {
			r.own, ownUnseen = r.cur, unseen
		}
	}
	r.curID, r.ownID = identOf(src, r.cur), identOf(src, r.own)
	r.curID.unseen, r.ownID.unseen = unseen && ids != nil, ownUnseen && ids != nil
}

// add puts the rows from from up to n that q lets through into l, each in its place.
func (r *rowset) add(src source, l []int32, from, n int, q []byte) []int32 {
	old := len(l)
	if from >= n {
		return l
	}
	room := n - from
	if old > 0 && src.sorted() {
		room *= 2 // merge's own
	}
	l = grow(l, room)
	for k := from; k < n; k++ {
		if len(q) == 0 || lets(src, k, q) {
			l = append(l, int32(k))
		}
	}
	if src.sorted() {
		sortRows(src, l[old:])
		merge(src, l, old)
	}
	return l
}

func sortRows(src source, l []int32) {
	slices.SortFunc(l, func(a, b int32) int { return src.compare(int(a), int(b)) })
}

// merge brings l in order, whose parts up to old and from there are; it has room for the second once more behind it.
func merge(src source, l []int32, old int) {
	if old == 0 || old == len(l) || src.compare(int(l[old-1]), int(l[old])) < 0 {
		return
	}
	add := l[len(l) : 2*len(l)-old]
	copy(add, l[old:])
	for i := len(add) - 1; i >= 0; i-- {
		at := after(src, l[:old], int(add[i]))
		copy(l[at+i+1:], l[at:old])
		l[at+i], old = add[i], at
	}
}

// after is the first place in l of a row that is row or comes after it.
func after(src source, l []int32, row int) int {
	lo, hi := 0, len(l)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if k := int(l[m]); k != row && src.compare(k, row) < 0 {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

// place is where row is, or the next one after it that is shown, or the last.
func (r *rowset) place(src source, row int) int {
	l := r.order
	if r.sifted {
		l = r.shown
	}
	if len(l) == 0 {
		return row
	}
	at := after(src, l, row)
	if at == len(l) || int(l[at]) != row {
		if src.sorted() { // cells that changed, and no Refresh: the order is not what compare says now
			if i := slices.Index(l, int32(row)); i >= 0 {
				return i
			}
		}
	}
	return min(at, len(l)-1)
}

// grow is l with room for n more, and for some after those.
func grow(l []int32, n int) []int32 {
	if n += len(l); n <= cap(l) {
		return l
	}
	return append(make([]int32, 0, n+n/4+16), l...)
}

// spare is l, or none where n rows are far below its room, which is given back.
func spare(l []int32, n int) []int32 {
	if cap(l) > 4*n+rowsRoom {
		return nil
	}
	return l
}

// lets is whether every word of q is in the row.
func lets(src source, row int, q []byte) bool {
	for {
		w, rest := word(q)
		if w == "" {
			return true
		}
		if !src.holds(row, w) {
			return false
		}
		q = rest
	}
}

// mark puts the mark at a place, for the person. Where the rows are others than those they saw, nobody can mean the row there
// before it is seen.
func (r *rowset) mark(src source, at int) {
	if n := r.len(); n > 0 {
		unseen, from, was := r.curID.unseen, r.at, r.cur
		r.at = min(max(at, 0), n-1)
		r.cur = r.row(r.at)
		r.curID = identOf(src, r.cur)
		r.curID.unseen = r.curID.ok && (unseen || !r.fresh && r.cur != was)
		if r.spot > 0 {
			if r.spot += r.at - from; !r.fresh && r.at != from || r.spot < 1 || r.spot > len(r.seen) {
				r.spot = 0
			}
		}
		r.own, r.ownID = r.cur, r.curID
	}
}

// click marks the row that was drawn at place i, if it is still there.
func (r *rowset) click(src source, i int) Result {
	r.settle(src)
	if !r.toSeen(src, i) {
		return Ignored
	}
	return Used
}

// toSeen marks the row that was drawn at place i, wherever it is; false: it is gone, or not shown any more.
func (r *rowset) toSeen(src source, i int) bool {
	row, n, ids := int(r.drawn[i]), src.total(), src.ids()
	if id := r.seen[i].id; ids != nil && r.seen[i].ok && (row >= n || ids(row) != id) {
		for row = 0; row < n && ids(row) != id; row++ {
		}
	}
	if row >= n || r.len() == 0 {
		return false
	}
	at := r.place(src, row)
	if r.row(at) != row {
		return false
	}
	r.mark(src, at)
	r.curID.unseen, r.ownID.unseen, r.spot = false, false, i+1
	return true
}

// step moves the mark by d rows. Where the rows are others since the last frame it is by what was drawn there, as the
// person saw it, if the row meant is one of those and still shown.
func (r *rowset) step(src source, d int) {
	if i := r.spot - 1 + d; src.ids() != nil && !r.fresh && r.spot > 0 && i >= 0 && i < len(r.seen) && r.toSeen(src, i) {
		return
	}
	r.mark(src, r.at+d)
}

// event is a key's, a paste's or the mouse's; the first row is drawn at y.
func (r *rowset) event(src source, ev term.Event, keys []Binding, y int) Result {
	if ev.Kind == term.KindMouse {
		if ev.Type != term.Press {
			return Ignored
		}
		switch ev.Button {
		case 0:
			if i := ev.Y - y; i >= 0 && i < len(r.drawn) {
				return r.click(src, i)
			}
		case 64, 65: // the view moves, the mark only as it must to stay in it
			r.settle(src)
			r.view(r.page)
			d := wheel
			if ev.Button == 64 {
				d = -wheel
			}
			r.top = max(min(r.top+d, r.len()-r.page), 0)
			r.mark(src, min(max(r.at, r.top), r.top+r.page-1))
			return Used
		}
		return Ignored
	}
	act, ok := Match(keys, ev)
	if !ok {
		if r.typing {
			if took, _ := r.q.event(ev, filterMax); took {
				return Used
			}
		}
		return Ignored
	}
	switch act {
	case listUp, listDown, listPageUp, listPageDown, listFirst, listLast, listEnter:
		r.settle(src)
	}
	switch act {
	case listUp:
		r.step(src, -1)
	case listDown:
		r.step(src, 1)
	case listPageUp:
		r.step(src, -r.page)
	case listPageDown:
		r.step(src, r.page)
	case listFirst:
		r.mark(src, 0)
	case listLast:
		r.mark(src, r.len()-1)
	case listFilter:
		if r.typing = true; r.q == nil {
			r.q = new(edit)
		}
	case listEnter:
		r.typing, r.own, r.ownID = false, r.cur, r.curID
	case listErase:
		r.q.remove(r.q.before(r.q.at), r.q.at)
	case listClear:
		*r.q = edit{}
	case listLeave:
		r.typing = false
		*r.q = edit{}
		r.cur, r.curID, r.moved, r.spot = r.own, r.ownID, true, 0
	default:
		return Ignored
	}
	return Used
}

// room is how many rows of h there are for the rows themselves: the foot has the last, where it is wanted and there is more
// than one; a filter always has it while it is typed.
func (r *rowset) room(h int, noFoot bool) int {
	if r.typing || h > 1 && (!noFoot || r.filtered()) {
		h--
	}
	return max(h, 0)
}

// view is the places in view, in rows rows: those that were, unless the mark would leave them. From more than a page away it
// comes to the middle.
func (r *rowset) view(rows int) (from, to int) {
	r.page = max(rows, 1)
	if r.at < r.top-r.page || r.at >= r.top+2*r.page {
		r.top = r.at - r.page/2
	}
	r.top = min(max(r.top, r.at-r.page+1), r.at)
	r.top = max(min(r.top, r.len()-r.page), 0)
	return r.top, min(r.top+rows, r.len())
}

// show is view for a frame, which a click then means.
func (r *rowset) show(src source, rows int) (from, to int) {
	from, to = r.view(rows)
	for i := from; i < to; i++ {
		r.drawn = append(r.drawn, int32(r.row(i)))
		r.seen = append(r.seen, identOf(src, r.row(i)))
	}
	if r.spot = 0; r.at >= from && r.at < to {
		r.fresh, r.spot = true, r.at-from+1
		if r.curID.unseen = false; r.own == r.cur {
			r.ownID.unseen = false
		}
	}
	return from, to
}

// foot draws on row y the filter, where the mark stands, and the keys.
func (r *rowset) foot(f *Frame, y int, keys []Binding) {
	t, x := f.Look.Theme, 1
	mute := t.Word(t.Muted)
	if r.typing {
		b := AppendCount(r.b[:0], int64(r.len()))
		b = AppendCount(append(b, " of "...), int64(r.n))
		x, end := f.S.Text(x, y, "/", t.Accent)+1, f.W
		if n := len(b) + 1; end-n-2-x >= 12 {
			f.S.TextBytes(end-n, y, b, mute)
			end -= n + 2
		}
		r.q.draw(f, x, y, end, "", "")
		return
	}
	if q := r.filter(); len(q) > 0 {
		x = f.S.Text(x, y, "/", t.Accent)
		x = f.Text(x, y, max(f.W/3, 1), r.q.string(), t.Text)
	}
	if n := r.len(); n > 0 {
		b := AppendCount(r.b[:0], int64(r.at+1))
		b = AppendCount(append(b, '/'), int64(n))
		x = f.note(x, y, b)
	}
	if f.Focus {
		f.dotHints(x, y, keys)
	}
}

// beside tells next to the pane's title where the mark stands, where that is possible: then no row is needed for it.
func (r *rowset) beside(f *Frame) bool {
	if r.typing || r.filtered() {
		return false
	}
	b := r.b[:0]
	if n := r.len(); n > 0 {
		b = AppendCount(b, int64(r.at+1))
		b = AppendCount(append(b, '/'), int64(n))
	}
	return f.tell(b)
}

// thumb draws at the right edge, from row y0 on, which part of n rows is in view: h of them from top on. on is the row that is marked, whose
// background it keeps.
func (f *Frame) thumb(y0, h, top, n, on int) {
	if !f.scrolls(h, n) {
		return
	}
	t := f.Look.Theme
	size := max(h*h/n, 1)
	at := y0 + (top*(h-size)+(n-h)/2)/(n-h)
	for y := at; y < at+size; y++ {
		st := t.Border
		if f.Focus {
			if st = t.Faint; y == on {
				st.Bg = t.Selected.Bg
				st.Attr |= t.Selected.Attr
			}
		}
		f.S.Text(f.W-1, y, f.Look.Glyphs.Scroll, st)
	}
}

// scrolls is whether h rows of n have a thumb beside them, which takes scrollX cells.
func (f *Frame) scrolls(h, n int) bool { return n > h && h > 1 && f.W >= 20 }

const scrollX = 2

// note draws b, muted, behind what ends at x (1: nothing does), whole or not at all.
func (f *Frame) note(x, y int, b []byte) int {
	need := len(b)
	if x > 1 {
		need += 3
	}
	if x+need > f.W {
		return x
	}
	if x > 1 {
		x = f.S.Text(x+1, y, f.Look.Glyphs.Dot, f.Look.Theme.Border) + 1
	}
	return f.S.TextBytes(x, y, b, f.Look.Theme.Word(f.Look.Theme.Muted))
}

// dotHints is Hints behind what ends at x, with the dot only where a hint follows; at a row's beginning, without.
func (f *Frame) dotHints(x, y int, keys []Binding) {
	if x <= 1 || x == stepX {
		f.Hints(x, y, keys)
		return
	}
	if f.Hints(x+3, y, keys) > x+3 {
		f.S.Text(x+1, y, f.Look.Glyphs.Dot, f.Look.Theme.Border)
	}
}

// rowsX is where a row's words begin: behind the pointer, or, where the row is filled, in the column of the pane's title.
func (f *Frame) rowsX() int {
	if f.filled() {
		return 1
	}
	return rowsX
}

// onRow is st on the marked row, all: what is quiet elsewhere is bright there, what has a colour keeps it on a filled one.
func (f *Frame) onRow(st, all draw.Style) draw.Style {
	t := f.Look.Theme
	if !f.filled() || st.Fg == 0 || st.Fg == t.Text.Fg || st.Fg == t.Muted.Fg || st.Fg == t.Faint.Fg {
		return all
	}
	if st.Fg == t.Soft.Fg { // a mark there is part of where the person is
		st.Fg = t.Accent.Fg
	}
	st.Bg = all.Bg
	return st
}

// rowStyle draws what tells the marked row, and returns the style all its words then have (own false: each its own).
func (f *Frame) rowStyle(y int, marked bool) (st draw.Style, own bool) {
	if !marked {
		return st, false
	}
	t, ps := f.Look.Theme, f.Look.Theme.Muted
	if f.Focus {
		st, own, ps = t.Selected, true, t.Accent
		f.S.FillRect(layout.Rect{Y: y, W: f.W, H: 1}, " ", st)
		if st.Bg != 0 {
			ps.Bg = st.Bg
		} else {
			ps = st
		}
	}
	if f.filled() {
		if !f.Focus {
			ps = t.Border
		}
		f.S.Text(0, y, f.Look.Glyphs.Edge, ps)
		return st, own
	}
	f.S.Text(1, y, f.Look.Glyphs.Pointer, ps)
	return st, own
}

// none says why there is no row.
func (r *rowset) none(f *Frame, y int) {
	why := "nothing to show"
	if r.n > 0 {
		why = "no match"
	}
	f.Text(f.rowsX(), y, f.W-f.rowsX(), why, f.Look.Theme.Word(f.Look.Theme.Muted))
}

// wider is how wide a column of w cells is with s in it, looked at no further than to most: what is not seen costs nothing.
func wider(w int, s string, most int) int {
	if w >= most || len(s) <= w { // no byte is more than a cell
		return w
	}
	_, n := draw.SafeFit(s, most)
	return max(w, n)
}

// glow lets the marked row cool from its edge to its other end, and draws what the mark left on the rows it passed: those from from to to are
// drawn from row y on, all but their warmth.
func (r *rowset) glow(f *Frame, y, from, to int) {
	if !f.Focus {
		r.tail.Set(float64(r.at))
		return
	}
	if r.at >= from && r.at < to {
		f.heat(0, y+r.at-from, f.W, 1)
	}
	f.trail(&r.tail, r.at, from, to, 0, y, f.W, 0)
}
