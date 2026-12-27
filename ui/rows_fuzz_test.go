package ui

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// plainRows is what a list or a table must show, worked out the plain way: all rows gone over each time.
type plainRows struct {
	w      Widget
	rs     *rowset
	count  *int
	match  func(row int, q []byte) bool
	order  func(a, b int) int
	want   []int // the rows shown
	drawn  []int // those the last frame showed
	cur    int
	own    int
	filter string
	wheel  bool // turned since the last frame
	ids    func(row int) uint64
	curID  ident
	ownID  ident
	seen   []ident // drawn's
	at     int     // cur's place in want
	moved  bool    // by the program, since the last look
	begun  bool
	again  bool // refreshed, or sorted, since the last look
	fresh  bool // nothing is other than in the last frame
	n      int
	spot   int // the mark's place in drawn, -1: not there
}

func (p *plainRows) settle() {
	n, f := *p.count, strings.TrimRight(string(p.rs.filter()), " ")
	other := f != p.filter && !p.moved
	if f != p.filter || p.moved || p.again || n != p.n {
		p.fresh = false
	}
	p.filter, p.again, p.n = f, false, n
	if p.ids != nil && n == 0 { // the marks wait
		if other {
			p.cur, p.curID = p.own, p.ownID
		}
		p.want = p.want[:0]
		return
	}
	gone, lost := false, false
	if p.ids != nil {
		p.cur, gone = p.seek(p.cur, p.curID)
		p.own, lost = p.seek(p.own, p.ownID)
	}
	row, unseen, ownUnseen := p.cur, p.curID.unseen, p.ownID.unseen || lost
	if other {
		row, gone, unseen = p.own, lost, ownUnseen
	}
	unseen = unseen || gone
	p.moved = false
	row, p.own = min(row, max(n-1, 0)), min(p.own, max(n-1, 0))
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	slices.SortStableFunc(all, p.order)
	p.want = p.want[:0]
	from, last := slices.Index(all, row), -1
	p.cur = -1
	for i, k := range all {
		if !p.match(k, []byte(f)) {
			continue
		}
		p.want = append(p.want, k)
		if last = k; i >= from && p.cur < 0 {
			p.cur = k
		}
	}
	if p.cur < 0 {
		p.cur = last
	}
	at := p.at
	if p.at = 0; last < 0 {
		p.cur = row
	} else {
		if gone { // its place is what is left of it
			p.cur = p.want[min(at, len(p.want)-1)]
		} else if !p.begun {
			p.cur = p.want[0]
		}
		unseen = unseen || p.begun && p.cur != row
		p.at, p.begun = slices.Index(p.want, p.cur), true
		if !p.rs.typing || lost {
			p.own, ownUnseen = p.cur, unseen
		}
	}
	p.curID, p.ownID = p.ident(p.cur), p.ident(p.own)
	p.curID.unseen, p.ownID.unseen = unseen && p.ids != nil, ownUnseen && p.ids != nil
}

// meant is what At says: none that was not seen since its row went.
func (p *plainRows) meant() int {
	if len(p.want) == 0 || p.curID.unseen {
		return -1
	}
	return p.cur
}

// seenAt marks the row drawn at place i, if it is still shown.
func (p *plainRows) seenAt(i int) bool {
	row, gone := p.drawn[i], false
	if p.ids != nil {
		row, gone = p.seek(row, p.seen[i])
	}
	if gone || !slices.Contains(p.want, row) {
		return false
	}
	p.mark(row)
	p.at, p.spot = slices.Index(p.want, row), i
	return true
}

// move is the mark d places on, by what was drawn where the rows are others now, else as they are.
func (p *plainRows) move(d int) {
	if i := p.spot + d; p.ids != nil && !p.fresh && p.spot >= 0 && i >= 0 && i < len(p.drawn) && p.seenAt(i) {
		return
	}
	at := min(max(p.at+d, 0), len(p.want)-1)
	p.moveTo(at)
}

func (p *plainRows) moveTo(at int) {
	unseen := p.ids != nil && (p.curID.unseen || !p.fresh && p.want[at] != p.cur)
	if p.spot >= 0 {
		if p.spot += at - p.at; !p.fresh && at != p.at || p.spot < 0 || p.spot >= len(p.drawn) {
			p.spot = -1
		}
	}
	p.mark(p.want[at])
	p.at, p.curID.unseen, p.ownID.unseen = at, unseen, unseen
}

func (p *plainRows) ident(row int) ident {
	if p.ids == nil || row >= *p.count {
		return ident{}
	}
	return ident{id: p.ids(row), ok: true}
}

func (p *plainRows) seek(row int, id ident) (int, bool) {
	for k := 0; id.ok && k < *p.count; k++ {
		if p.ids(k) == id.id {
			return k, false
		}
	}
	return row, id.ok
}

func (p *plainRows) mark(row int) {
	p.cur, p.own, p.begun = row, row, true
	p.curID, p.ownID = p.ident(row), p.ident(row)
}

// told is the program's Mark.
func (p *plainRows) told(row int) {
	own, id := p.own, p.ownID
	if p.mark(row); p.rs.typing {
		p.own, p.ownID = own, id
	}
	p.moved, p.spot = true, -1
}

// event gives ev to the widget, and says what it must have done to the mark.
func (p *plainRows) event(ev term.Event, keys []Binding) {
	if ev.Kind == term.KindMouse {
		if ev.Button >= 64 {
			p.settle()
			p.wheel = true
			was := slices.Index(p.want, p.cur)
			if p.w.Event(ev); len(p.want) > 0 {
				if is := slices.Index(p.want, p.rs.cur); is >= 0 && max(is-was, was-is) <= wheel {
					p.moveTo(is)
				}
			}
			return
		}
		y := ev.Y
		if _, ok := p.w.(*TableView); ok {
			y--
		}
		on := y >= 0 && y < len(p.drawn)
		if on {
			p.settle()
		}
		if p.w.Event(ev); on {
			p.seenAt(y)
		}
		return
	}
	act, ok := Match(keys, ev)
	step, moves := 0, ok
	switch act {
	case listUp:
		step = -1
	case listDown:
		step = 1
	case listPageUp:
		step = -p.rs.page
	case listPageDown:
		step = p.rs.page
	case listFirst, listLast, listEnter:
	case listLeave:
		p.cur, p.curID, p.moved, p.spot = p.own, p.ownID, true, -1
		moves = false
	default:
		moves = false
	}
	if moves {
		p.settle()
		if act == listEnter { // kept, with nothing shown too
			p.own, p.ownID = p.cur, p.curID
		}
		if len(p.want) > 0 {
			switch act {
			case listEnter:
			case listFirst:
				p.moveTo(0)
			case listLast:
				p.moveTo(len(p.want) - 1)
			default:
				p.move(step)
			}
		}
	}
	p.w.Event(ev)
}

// FuzzRows types keys at a list and at a table of the same rows, clicks, turns the wheel, and changes the rows, and holds what
// each shows and marks to the plain way.
func FuzzRows(f *testing.F) {
	f.Add("jj/up^k", "api worker 中文 up", uint8(5))
	f.Add("/a b~G/a<<b", "ab\x1b[31m\xff é", uint8(1))
	f.Add("ssS/x<^gjj-sS+", "x y xx X", uint8(9))
	f.Add("--------GG++++,3!,1*#^,2:", "a b c d e f g h i j k l m n", uint8(5))
	f.Add("/e^#!@~;s;S;s0$&,&*", "one three five six seven eight", uint8(4))
	f.Add("jj!/a!<!~=G-!", "a b c d e", uint8(133))
	f.Add("/a@4b@~s!2=!,3-,+!%%%%!***=", "a ab b abc ba", uint8(135))
	f.Add("jj,!,:!,j:+,=,k:j:!,G,:/a:!,^:~:", "a b ab c d e", uint8(134))
	f.Add("00/A00;^~", " A", uint8(70)) // a filter kept that lets nothing through
	f.Fuzz(func(t *testing.T, keys, words string, high uint8) {
		names := strings.Split(words, " ")
		if len(names) > 50 || len(keys) > 60 {
			return
		}
		turned, states := 0, []string{"up", "down", ""}
		flipped := false
		base := func(r int) int { // which one is at r now
			if flipped {
				r = 2*len(names) - 1 - r
			}
			return r + turned
		}
		name := func(r int) string { return names[base(r)%len(names)] }
		cell := func(r, c int) (string, draw.Style) {
			if c == 0 {
				return name(r), draw.Style{}
			}
			return states[r%3], draw.Style{}
		}
		l := &List{Count: len(names), Item: func(i int) (string, string) { return name(i), states[i%3] }}
		cols := []Col{{Head: "A", Cut: true}, {Head: "B"}}
		v := &TableView{Cols: cols, Count: len(names), Cell: cell,
			Compare: func(_, a, b int) int { return cmp.Compare(len(name(a)), len(name(b))) }}
		s := draw.NewScreen(30, 1+int(high%20))
		plain := []*plainRows{
			{w: l, rs: &l.rows, count: &l.Count, order: func(a, b int) int { return a - b },
				match: func(r int, q []byte) bool { return matches(name(r), states[r%3], q) }},
			{w: v, rs: &v.rows, count: &v.Count, order: func(a, b int) int {
				c := 0
				if v.by > 0 && v.by <= len(v.Cols) {
					if c = v.Compare(0, a, b); v.desc {
						c = -c
					}
				}
				return c
			}, match: func(r int, q []byte) bool {
				switch len(v.Cols) {
				case 0:
					return matches("", "", q)
				case 1:
					return matches(name(r), "", q)
				}
				return matches(name(r), states[r%3], q)
			}},
		}
		if high >= 128 {
			l.ID = func(r int) uint64 {
				if r < 0 || r >= l.Count {
					t.Fatalf("the ID of row %d of %d", r, l.Count)
				}
				return uint64(base(r))
			}
			v.ID = l.ID
			plain[0].ids, plain[1].ids = l.ID, l.ID
		}
		for at, r := range keys {
			ev, rows := key(term.Key(r)), l.Count
			switch r {
			case '^':
				ev.Key = term.KeyEnter
			case '~':
				ev.Key = term.KeyEscape
			case '<':
				ev.Key = term.KeyBackspace
			case '_':
				ev.Key = term.KeyPageDown
			case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
				ev = term.Event{Kind: term.KindMouse, X: 5, Y: int(r - '0')}
			case '&', '$':
				ev = term.Event{Kind: term.KindMouse, Button: 64, Y: 1}
				if r == '&' {
					ev.Button = 65
				}
			case '-':
				rows--
				ev.Key = 0
			case '+':
				rows++
				ev.Key = 0
			case '*':
				rows += 7
				ev.Key = 0
			case '%':
				rows /= 2
				ev.Key = 0
			case '!':
				turned++
				l.Refresh()
				v.Refresh()
				ev.Key = 0
			case '=':
				flipped = !flipped
				l.Refresh()
				v.Refresh()
				ev.Key = 0
			case '@':
				plain[0].told(at)
				plain[1].told(at)
				l.Mark(at)
				v.Mark(at)
				ev.Key = 0
			case '#':
				v.SortBy(at%3-1, at%2 == 0)
				ev.Key = 0
			case ';':
				v.Cols = cols[:at%3]
				ev.Key = 0
			case ',', ':':
				ev.Key = 0
			}
			if r == '!' || r == '=' {
				plain[0].again, plain[1].again = true, true
			} else if r == '#' || r == ';' {
				plain[1].again = true
			}
			l.Count = min(max(rows, 0), 2*len(names))
			v.Count = l.Count
			for i, p := range plain {
				if ev.Key != 0 || ev.Kind == term.KindMouse {
					bind := l.Keys(nil)
					if i == 1 {
						bind = v.Keys(nil)
					}
					p.event(ev, bind)
				}
				if r == ':' { // asked between two frames
					p.settle()
					if got := p.w.(interface{ At() int }).At(); got != p.meant() {
						t.Fatalf("%q at %d, %T: At %d, want %d of %v", keys, at, p.w, got, p.meant(), p.want)
					}
				}
				if strings.HasPrefix(keys[at:], string(r)+",") { // no frame before the next
					continue
				}
				rs, top, page := p.rs, p.rs.top, p.rs.page
				s.Clear()
				fr := NewFrame(s, nil, 0)
				p.w.Draw(&fr)
				p.settle()
				if rs.len() != len(p.want) {
					t.Fatalf("%q at %d, %T: %d shown, want %v", keys, at, p.w, rs.len(), p.want)
				}
				for i, k := range p.want {
					if rs.row(i) != k {
						t.Fatalf("%q at %d, %T: %d in place %d, want %v", keys, at, p.w, rs.row(i), i, p.want)
					}
				}
				p.drawn, p.seen = p.drawn[:0], p.seen[:0]
				if len(p.want) == 0 {
					if rs.marked() != -1 {
						t.Fatalf("%q at %d, %T: %d marked of none", keys, at, p.w, rs.marked())
					}
					continue
				}
				if p.rs.curID.unseen != (p.curID.unseen && len(rs.drawn) == 0) {
					t.Fatalf("%q at %d, %T: unseen %v", keys, at, p.w, rs.curID.unseen)
				}
				if rs.cur != p.cur || rs.row(rs.at) != p.cur {
					t.Fatalf("%q at %d, %T: %d marked, want %d of %v", keys, at, p.w, rs.marked(), p.cur, p.want)
				}
				if len(rs.drawn) == 0 {
					continue
				}
				if rs.at < rs.top || rs.at >= rs.top+rs.page {
					t.Fatalf("%q at %d, %T: the mark at %d is out of view, %d and %d on", keys, at, p.w, rs.at, rs.top, rs.page)
				}
				if !p.wheel && page == rs.page && top+page <= len(p.want) && rs.at >= top && rs.at < top+page && rs.top != top {
					t.Fatalf("%q at %d, %T: the view went from %d to %d, the mark at %d", keys, at, p.w, top, rs.top, rs.at)
				}
				p.wheel = false
				p.fresh, p.spot, p.curID.unseen = true, rs.at-rs.top, false
				if p.own == p.cur {
					p.ownID.unseen = false
				}
				p.drawn = append(p.drawn, p.want[rs.top:min(rs.top+rs.page, len(p.want))]...)
				for _, k := range p.drawn {
					p.seen = append(p.seen, p.ident(k))
				}
			}
		}
	})
}

// TestCutCols: many cells taken at once are the same ones as taken one by one.
func TestCutCols(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		cols, w := make([]Col, 1+r.IntN(6)), []int(nil)
		total := 0
		for c := range cols {
			cols[c].Cut, cols[c].Min = r.IntN(4) > 0, r.IntN(12)
			w = append(w, r.IntN(40))
			total += w[c]
		}
		width, want := r.IntN(120), slices.Clone(w)
		left := total
		for left > width {
			best := -1
			for c := range cols {
				if cols[c].Cut && want[c] > cols[c].least() && (best < 0 || want[c] > want[best]) {
					best = c
				}
			}
			if best < 0 {
				break
			}
			want[best]--
			left--
		}
		was := slices.Clone(w)
		if got := cutCols(cols, w, total, width); got != left || !slices.Equal(w, want) {
			t.Fatalf("%v of %+v in %d: %v, want %v", was, cols, width, w, want)
		}
	}
}

// TestRowsRoom: the room of rows that are gone is given back.
func TestRowsRoom(t *testing.T) {
	v := &TableView{Cols: []Col{{Head: "A"}}, Count: 100_000, Cell: func(int, int) (string, draw.Style) { return "a", draw.Style{} },
		Compare: func(_, a, b int) int { return b - a }}
	v.SortBy(0, false)
	v.Event(key('/'))
	v.Event(key('a'))
	v.At()
	if cap(v.rows.order) < v.Count || cap(v.rows.shown) < v.Count {
		t.Fatal("not sorted and filtered")
	}
	v.Count = 100
	if v.At(); cap(v.rows.order) > 1000 || cap(v.rows.shown) > 1000 {
		t.Errorf("room for %d and %d of 100 rows", cap(v.rows.order), cap(v.rows.shown))
	}
}
