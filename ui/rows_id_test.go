package ui_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

type load struct{ id, load int }

// loads is a table and a list of the same rows, which have IDs.
func loads(rows *[]load) (*ui.TableView, *ui.List) {
	name := func(r int) string { return fmt.Sprintf("id%02d", (*rows)[r].id) }
	id := func(r int) uint64 { return uint64((*rows)[r].id) }
	tv := &ui.TableView{Cols: []ui.Col{{Head: "NAME"}}, Count: len(*rows), ID: id,
		Cell:    func(r, _ int) (string, draw.Style) { return name(r), draw.Style{} },
		Compare: func(_, a, b int) int { return (*rows)[a].load - (*rows)[b].load }}
	return tv, &ui.List{Count: len(*rows), ID: id, Item: func(r int) (string, string) { return name(r), "" }}
}

// TestRowID: with IDs the mark stays on its row through Refresh, sorted and filtered and with rows added; where that is gone,
// on its place.
func TestRowID(t *testing.T) {
	first := []load{{10, 5}, {11, 9}, {12, 1}, {13, 7}, {14, 3}}
	rows := slices.Clone(first)
	tv, l := loads(&rows)
	tv.SortBy(0, true) // 11 13 10 14 12
	s, sl := testkit.Full(tv, 40, 10), testkit.Full(l, 40, 10)
	set := func(r ...load) {
		rows = r
		tv.Count, l.Count = len(r), len(r)
		tv.Refresh()
		l.Refresh()
	}
	marked := func(what string, table, list int) {
		t.Helper()
		s.Text()
		sl.Text()
		if a, b := rows[tv.At()].id, rows[l.At()].id; a != table || b != list {
			t.Errorf("%s: on %d and %d, want %d and %d", what, a, b, table, list)
		}
	}
	tv.Mark(3)
	l.Mark(3)
	marked("marked", 13, 13)
	set(load{14, 3}, load{13, 2}, load{20, 8}, load{12, 1})
	marked("at another index and place", 13, 13)
	rows = append(rows, load{21, 9}, load{22, 1})
	tv.Count, l.Count = 6, 6
	marked("rows more", 13, 13)
	set(load{30, 9}, load{31, 8}, load{32, 7}, load{33, 6}, load{34, 5}) // the table's was fourth of 6, the list's second
	marked("gone", 33, 31)
	set(rows[0], rows[1])
	marked("gone, and fewer than its place", 31, 31)
	set()
	if s.Text(); tv.At() != -1 || l.At() != -1 {
		t.Errorf("none, and %d and %d marked", tv.At(), l.At())
	}
	set(load{40, 1}, load{31, 0})
	marked("there again after none", 31, 31)

	set(first...)
	tv.Mark(0)
	l.Mark(0)
	marked("marked again", 10, 10)
	s.Type("/id1")
	sl.Type("/id1")
	s.Type("4")
	sl.Type("4")
	marked("filtered", 14, 14)
	set(load{14, 9}, load{50, 1}, load{10, 5})
	marked("filtered and refreshed", 14, 14)
	s.Key(term.KeyEscape)
	sl.Key(term.KeyEscape)
	marked("esc after that", 10, 10)

	s.Type("/id14")
	sl.Type("/id14")
	marked("filtered again", 14, 14)
	set(load{50, 1}, load{51, 9}, load{14, 3}) // where the person was is gone
	marked("only the filtered one left", 14, 14)
	s.Key(term.KeyEscape)
	sl.Key(term.KeyEscape)
	marked("esc, and no row to go back to", 14, 14)

	for y, line := range strings.Split(s.Text(), "\n") { // a click means what was seen, though Refresh came between
		if strings.Contains(line, "id14") {
			set(load{60, 1}, load{61, 2}, load{14, 0})
			if tv.Event(click(5, y)) != ui.Used || rows[tv.At()].id != 14 {
				t.Errorf("a click on 14 marks %d", rows[tv.At()].id)
			}
			s.Text()
			set(load{60, 1}, load{61, 2})
			if tv.Event(click(5, 3)) != ui.Ignored {
				t.Error("a click on a row that is gone")
			}
		}
	}
}

// TestRowIDUnseen: from when the marked row is gone or hidden until a frame, At is none; and keys before that frame mean what was
// drawn, or nothing.
func TestRowIDUnseen(t *testing.T) {
	first := []load{{10, 9}, {11, 8}, {12, 7}, {13, 6}, {14, 5}}
	for name, v := range map[string]struct {
		then []load
		do   string
		want int // before a frame; -1: none
		seen int // after it
	}{
		"gone":                      {[]load{{10, 9}, {11, 8}, {13, 6}, {14, 5}}, "", -1, 13},
		"gone, and another first":   {[]load{{20, 10}, {10, 9}, {11, 8}, {14, 5}}, "", -1, 11},
		"gone, then down":           {[]load{{20, 10}, {10, 9}, {11, 8}, {13, 6}}, "j", 13, 13},
		"gone, then up twice":       {[]load{{10, 1}, {11, 2}, {20, 3}}, "kk", 10, 10},
		"another order, then down":  {[]load{{10, 1}, {11, 2}, {12, 9}, {13, 4}, {14, 5}}, "j", 13, 13},
		"the one below gone too":    {[]load{{10, 9}, {11, 8}, {14, 5}, {21, 4}}, "j", -1, 21},
		"only the one below gone":   {[]load{{12, 9}, {20, 8}, {14, 5}}, "j", -1, 20},
		"gone, then the first":      {[]load{{20, 10}, {10, 9}, {11, 8}}, "g", -1, 20},
		"still there":               {[]load{{20, 10}, {12, 1}}, "", 12, 12},
		"gone, and a filter":        {[]load{{20, 10}, {11, 9}, {13, 1}}, "/id1", -1, 13},
		"gone, a filter and esc":    {[]load{{20, 10}, {11, 9}, {13, 1}}, "/id1~", -1, 13},
		"only a filter hides it":    {first, "/14", -1, 14},
		"hidden, and esc brings it": {first, "/14~", 12, 12},
		"hidden, enter, no esc":     {first, "/14^", -1, 14},
	} {
		rows := slices.Clone(first)
		tv, l := loads(&rows)
		tv.SortBy(0, true)
		for _, w := range []interface {
			ui.Widget
			At() int
			Mark(int)
			Refresh()
		}{tv, l} {
			rows = slices.Clone(first)
			tv.Count, l.Count = 5, 5
			w.Refresh()
			w.Mark(2)
			s := testkit.Full(w, 40, 10)
			s.Text()
			if rows = v.then; w == ui.Widget(l) {
				slices.SortFunc(rows, func(a, b load) int { return b.load - a.load }) // the list has no order of its own
			}
			tv.Count, l.Count = len(rows), len(rows)
			w.Refresh()
			w.At()
			for _, r := range v.do {
				ev := key(term.Key(r))
				switch r {
				case '~':
					ev.Key = term.KeyEscape
				case '^':
					ev.Key = term.KeyEnter
				}
				w.Event(ev)
			}
			got := -1
			if at := w.At(); at >= 0 {
				got = rows[at].id
			}
			if s.Text(); got != v.want || rows[w.At()].id != v.seen {
				t.Errorf("%T, %s: %d, and after a frame %d; want %d and %d", w, name, got, rows[w.At()].id, v.want, v.seen)
			}
		}
	}
}

// TestClickHidden: a click on a row that a filter typed since hides does nothing, with IDs and without.
func TestClickHidden(t *testing.T) {
	for _, ids := range []bool{false, true} {
		rows := []load{{10, 9}, {11, 8}, {12, 7}, {23, 6}}
		tv, _ := loads(&rows)
		if !ids {
			tv.ID = nil
		}
		s := testkit.Full(tv, 40, 10)
		tv.Mark(1)
		atOnce(s, append(typed("/id1"), click(5, 4))...)
		if tv.At() != 1 {
			t.Errorf("IDs %v: the mark went to %d", ids, tv.At())
		}
		if atOnce(s); tv.Event(click(5, 1)) != ui.Used || tv.At() != 0 {
			t.Errorf("IDs %v: a click on one that is shown: %d", ids, tv.At())
		}
	}
}

// TestMarkInFilter: a program's Mark while a filter is typed moves the mark, and Esc still goes back to where the person was; after a
// filter that was kept there is no way back but the mark.
func TestMarkInFilter(t *testing.T) {
	for _, text := range []string{"", "ro"} {
		for _, frame := range []bool{true, false} {
			l := numbered(20)
			s := testkit.Full(l, 40, 30)
			l.Mark(5)
			s.Type("/" + text)
			l.Mark(9)
			if frame {
				hasMark(t, l, 9, "marked in a filter")
			}
			l.Event(key(term.KeyEscape))
			hasMark(t, l, 5, fmt.Sprintf("%q, then esc, a frame between: %v", text, frame))
			s.Type("/" + text)
			s.Key(term.KeyDown)
			l.Mark(12)
			s.Key(term.KeyEnter)
			s.Key(term.KeyEscape)
			hasMark(t, l, 12, "kept, then esc")
		}
	}
}

// TestRowIDZeroAlloc: a million rows that all stand elsewhere, the mark's among them, with nothing allocated.
func TestRowIDZeroAlloc(t *testing.T) {
	turn, l := turning()
	s := testkit.Full(l, 80, 20)
	frame := s.Frames()
	frame()
	turn()
	frame()
	turns := 1
	if n := allocs.In(5, func() { turn(); frame(); turns++ }); n != 0 {
		t.Errorf("%v allocs", n)
	}
	if at := l.At(); at != million-3-turns {
		t.Errorf("the mark is on %d", at)
	}
}

// turning is a list whose rows all go up by one each turn, the last of them marked.
func turning() (turn func(), l *ui.List) {
	at := 0
	l = bigList(million)
	l.ID = func(r int) uint64 { return uint64(r + at) }
	l.Mark(million - 3)
	return func() { at++; l.Refresh() }, l
}

// BenchmarkRowID1M: a Refresh of a million rows and its frame, the mark looked for to the end; Refresh1M is without IDs.
func BenchmarkRowID1M(b *testing.B)   { benchTurn(b, true) }
func BenchmarkRefresh1M(b *testing.B) { benchTurn(b, false) }

func benchTurn(b *testing.B, ids bool) {
	l, turned := bigList(million), false
	if ids {
		l.ID = func(r int) uint64 {
			if turned {
				r = million - 1 - r
			}
			return uint64(r)
		}
	}
	frame := testkit.Full(l, 120, 40).Frames()
	frame()
	b.ReportAllocs()
	for b.Loop() {
		turned = false
		l.Mark(0) // and then that is the last one looked at
		turned = true
		l.Refresh()
		frame()
	}
}

// TestMarkedRowFull: the marked row's background goes to the right edge, in every theme, scrolled sideways too.
func TestMarkedRowFull(t *testing.T) {
	v := serviceTable()
	for name, w := range map[string]ui.Widget{"table": v, "list": serviceList()} {
		for theme, th := range map[string]*ui.Theme{"dark": &ui.Dark, "light": &ui.Light, "sixteen": &ui.Sixteen, "none": nil} {
			for _, cols := range []int{14, 60} {
				if th == nil {
					th = &ui.Dark
				}
				s := testkit.Full(w, cols, 6)
				s.Look.Theme, s.Color = th, theme != "none"
				for _, side := range []bool{false, true} {
					if side {
						s.Key(term.KeyRight)
					}
					for _, line := range strings.Split(s.Styled(), "\n") {
						if strings.Contains(line, "›") && draw.Width(sgr.ReplaceAllString(line, "")) != cols {
							t.Errorf("%s, %s, %d wide, sideways %v: the marked row ends early: %q", name, theme, cols, side, line)
						}
					}
				}
			}
		}
	}
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;:]*m")
