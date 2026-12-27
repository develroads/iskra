package ui_test

import (
	"cmp"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

// numbered is n rows, row00 and on.
func numbered(n int) *ui.List {
	return &ui.List{Count: n, Item: func(i int) (string, string) { return fmt.Sprintf("row%02d", i), "" }}
}

// atOnce gives w events with no frame between them, as the keys of one read come.
func atOnce(s *testkit.Stage, evs ...term.Event) {
	s.Text()
	for _, ev := range evs {
		s.W.Event(ev)
	}
}

func typed(t string) (evs []term.Event) {
	for _, r := range t {
		evs = append(evs, key(term.Key(r)))
	}
	return evs
}

func click(x, y int) term.Event { return term.Event{Kind: term.KindMouse, X: x, Y: y} }

func hasMark(t *testing.T, at interface{ At() int }, want int, what string) {
	t.Helper()
	if got := at.At(); got != want {
		t.Errorf("%s: at %d, want %d", what, got, want)
	}
}

// TestRowsClickDrawn: a click means the row that was seen there, whatever changed since that frame.
func TestRowsClickDrawn(t *testing.T) {
	for name, change := range map[string]func(*ui.List){
		"refreshed": (*ui.List).Refresh,
		"grown":     func(l *ui.List) { l.Count++ },
		"asked":     func(l *ui.List) { l.Count++; l.At() },
		"moved":     func(l *ui.List) { l.Mark(90); l.At() },
		"turned":    func(l *ui.List) { l.Event(term.Event{Kind: term.KindMouse, Button: 65}) },
		"filtered":  func(l *ui.List) { l.Event(key('/')); l.Event(key('w')); l.At() },
	} {
		l := numbered(100)
		s := testkit.Full(l, 40, 11)
		l.Mark(50)
		row := strings.Split(s.Text(), "\n")[3]
		change(l)
		l.Event(click(5, 3))
		if got := fmt.Sprintf("row%02d", l.At()); !strings.Contains(row, got) {
			t.Errorf("%s: a click on %q marks %s", name, row, got)
		}
	}
	l := numbered(5)
	atOnce(testkit.Full(l, 40, 11))
	if l.Count = 2; l.Event(click(5, 4)) != ui.Ignored {
		t.Error("a click on a row that is gone")
	}
}

// TestRowsViewStays: rows that come or are looked at again do not move the view.
func TestRowsViewStays(t *testing.T) {
	l := numbered(100)
	s := testkit.Full(l, 40, 11)
	l.Mark(5)
	for range 14 {
		s.Key('j')
	}
	was := s.Text()
	has(t, s, "row10", "▎row19")
	l.Refresh()
	if got := s.Text(); got != was {
		t.Errorf("after Refresh:\n%s", got)
	}
	l.Count++
	if got := strings.ReplaceAll(s.Text(), "/101", "/100"); got != was {
		t.Errorf("after a row more:\n%s", got)
	}
	s.Key('j') // and one row on, not half a page
	has(t, s, "row11", "▎row20")
}

// TestRowsNoColumns: columns that go, all of them too, are neither sorted by nor asked for.
func TestRowsNoColumns(t *testing.T) {
	v := serviceTable()
	s := testkit.Full(v, 60, 6)
	v.SortBy(2, true)
	s.Text()
	for n := 2; n >= 0; n-- {
		v.Cols = v.Cols[:n]
		cmp, cell := v.Compare, v.Cell
		v.Compare = func(c, a, b int) int {
			if c >= n {
				t.Fatalf("column %d of %d compared", c, n)
			}
			return cmp(c, a, b)
		}
		v.Cell = func(r, c int) (string, draw.Style) {
			if c >= n {
				t.Fatalf("column %d of %d asked for", c, n)
			}
			return cell(r, c)
		}
		atOnce(s, click(4, 0), key('S'), key('l'), key('j'))
		v.Count--
		if s.Text(); n == 0 && (s.Key('s') != ui.Ignored || strings.Contains(s.Text(), "sort")) {
			t.Error("no column, and it is sorted")
		}
	}
	new(ui.TableView).Event(key('s'))
}

// TestRowsMarkStays: the mark is on its row through a sort, Refresh and rows more, though a filter put it there.
func TestRowsMarkStays(t *testing.T) {
	v := serviceTable()
	s := testkit.Full(v, 60, 6)
	s.Type("/w")
	s.Key(term.KeyEnter)
	hasMark(t, v, 1, "filtered")
	v.SortBy(2, true)
	hasMark(t, v, 1, "sorted")
	v.Refresh()
	hasMark(t, v, 1, "refreshed")
	v.Count -= 2
	v.At()
	v.Count += 2
	hasMark(t, v, 1, "rows more")
	s.Key(term.KeyEscape)
	hasMark(t, v, 1, "the filter kept, then cleared")

	l := serviceList()
	s = testkit.Full(l, 60, 6)
	l.Mark(6) // search
	s.Type("/a")
	hasMark(t, l, 6, "shown")
	s.Type("u")
	hasMark(t, l, 8, "the next one after it")
	s.Key(term.KeyBackspace)
	s.Key(term.KeyBackspace)
	s.Type("we")
	hasMark(t, l, 2, "none after it: the last before")
	s.Key(term.KeyEscape)
	hasMark(t, l, 6, "a filter not kept")
	atOnce(s, append(typed("/we"), key(term.KeyEnter), key(term.KeyEscape))...)
	hasMark(t, l, 2, "kept and cleared between two frames")

	v = serviceTable() // by CPU: worker mail cdn billing web cron auth api データ search
	v.SortBy(2, false)
	v.Mark(3)
	s = testkit.Full(v, 60, 6)
	s.Type("/il")
	hasMark(t, v, 7, "the last before it, in the order that is seen")
	s.Key(term.KeyBackspace)
	s.Key(term.KeyBackspace)
	s.Type("ap")
	hasMark(t, v, 0, "the next in the order that is seen")
}

// TestRowsMarkAmongChanges: under a filter too the mark leaves its row only when that is no longer shown, and then stays
// where it went.
func TestRowsMarkAmongChanges(t *testing.T) {
	names := []string{"a", "b", "w2", "w3", "w4"}
	l := &ui.List{Count: 5, Item: func(i int) (string, string) { return names[i], "" }}
	s := testkit.Full(l, 40, 6)
	s.Type("/w")
	hasMark(t, l, 2, "filtered")
	names[1] = "w1"
	l.Refresh()
	hasMark(t, l, 2, "a nearer one came while the filter is typed")
	s.Key(term.KeyEnter)
	names[2] = "x"
	l.Refresh()
	hasMark(t, l, 3, "its row went")
	s.Key(term.KeyEscape)
	hasMark(t, l, 3, "and the filter")

	num := []int{5, 3, 9, 1, 7}
	v := &ui.TableView{Cols: []ui.Col{{Head: "N"}}, Count: 5, Cell: func(int, int) (string, draw.Style) { return "x", draw.Style{} },
		Compare: func(_, a, b int) int { return cmp.Compare(num[a], num[b]) }}
	v.SortBy(0, false)
	for row := range num {
		v.Mark(row)
		hasMark(t, v, row, "sorted")
		copy(num, []int{1, 9, 2, 8, 3}) // and no Refresh
		s = testkit.Full(v, 40, 6)
		s.Type("/x")
		hasMark(t, v, row, "cells that changed under a sort")
		s.Key(term.KeyEscape)
		hasMark(t, v, row, "and the filter gone")
	}
}

// TestRowsMark: a program marks a row, seen or not, and finds one again after Refresh.
func TestRowsMark(t *testing.T) {
	l := numbered(100)
	s := testkit.Full(l, 40, 11)
	l.Mark(60)
	has(t, s, "▎row60", "61/100")
	if row := strings.Split(s.Text(), "\n")[5]; !strings.Contains(row, "row60") {
		t.Errorf("from afar it comes to the middle, not %q", row)
	}
	l.Mark(1000)
	hasMark(t, l, 99, "past the end")
	l.Mark(-3)
	hasMark(t, l, 0, "before the first")
	v := serviceTable()
	v.SortBy(0, false)
	s = testkit.Full(v, 40, 6)
	v.Mark(2)
	has(t, s, "▎web")
	s.Type("/down")
	v.Mark(9)
	has(t, s, "▎cdn")
	atOnce(testkit.Full(l, 40, 11))
	l.Mark(60)
	l.Event(term.Event{Kind: term.KindMouse, Button: 65})
	hasMark(t, l, 60, "the wheel, after Mark")
}

// TestTableViewSideKeys: left, right, h and l are the program's where all columns are seen.
func TestTableViewSideKeys(t *testing.T) {
	v := serviceTable()
	s := testkit.Full(v, 60, 6)
	side := func() bool {
		_, ok := ui.Match(v.Keys(nil), key('l'))
		return ok
	}
	sides := []term.Event{key('h'), key('l'), key(term.KeyLeft), key(term.KeyRight), {Kind: term.KindMouse, Button: 66}, {Kind: term.KindMouse, Button: 67}}
	s.Text()
	for _, ev := range sides {
		if v.Event(ev) != ui.Ignored || side() {
			t.Errorf("%v taken, and nothing to scroll", ev)
		}
	}
	s.Cols = 14
	s.Text()
	for _, ev := range sides {
		if v.Event(ev) != ui.Used || !side() {
			t.Errorf("%v not taken", ev)
		}
	}
	l := serviceList()
	testkit.Full(l, 14, 6).Text()
	if _, ok := ui.Match(l.Keys(nil), key('l')); ok || l.Event(key('l')) != ui.Ignored {
		t.Error("a list has no sides")
	}
}

// TestRowsOnePass: what is typed between two frames is one pass, and three sorts are one.
func TestRowsOnePass(t *testing.T) {
	const n = 10000
	asked := 0
	l := numbered(n)
	item := l.Item
	l.Item = func(i int) (string, string) { asked++; return item(i) }
	s := testkit.Full(l, 40, 11)
	atOnce(s)
	asked = 0
	for _, ev := range typed("/row1") {
		l.Event(ev)
	}
	l.Keys(nil)
	if asked != 0 {
		t.Errorf("%d rows asked for by the keys", asked)
	}
	if s.Text(); asked < n || asked > n+200 {
		t.Errorf("%d rows asked for by the frame", asked)
	}

	compared := 0
	v := bigTable(n)
	compare := v.Compare
	v.Compare = func(c, a, b int) int { compared++; return compare(c, a, b) }
	s = testkit.Full(v, 40, 11)
	s.Key('S')
	s.Text()
	once := compared
	v = bigTable(n)
	v.Compare = func(c, a, b int) int { compared++; return compare(c, a, b) }
	s = testkit.Full(v, 40, 11)
	atOnce(s)
	compared = 0
	for _, ev := range typed("SSS") {
		v.Event(ev)
	}
	if compared != 0 {
		t.Errorf("%d compared by the keys", compared)
	}
	if s.Text(); compared == 0 || compared > once {
		t.Errorf("%d compared by the frame, %d by one sort", compared, once)
	}
}

// TestRowsGrow: rows added are the only ones asked for and compared, and stand where they belong.
func TestRowsGrow(t *testing.T) {
	const n = 100_000
	for _, keys := range []string{"", "/a", "s", "s/a"} {
		v := bigTable(n)
		asked, compared := 0, 0
		cell, compare := v.Cell, v.Compare
		v.Cell = func(r, c int) (string, draw.Style) { asked++; return cell(r, c) }
		v.Compare = func(c, a, b int) int { compared++; return compare(c, a, b) }
		s := testkit.Full(v, 80, 20)
		s.Type(keys)
		s.Text()
		asked, compared = 0, 0
		v.Count += 8
		if s.Text(); asked > 400 || compared > 800 {
			t.Errorf("%q: %d cells asked for, %d comparisons for 8 rows more", keys, asked, compared)
		}
		frame := s.Frames()
		v.Count++
		frame()
		if a := allocs.In(allocs.Frames, func() { v.Count++; frame() }); a != 0 {
			t.Errorf("%q: %v allocs for a row more", keys, a)
		}
	}
}

// TestTableViewWideColumn: a column wider than the window is gone through to its end, and back.
func TestTableViewWideColumn(t *testing.T) {
	for _, long := range []string{strings.Repeat("0123456789", 300) + "END", strings.Repeat("中文", 700) + "END"} {
		for _, right := range []bool{false, true} {
			v := &ui.TableView{Cols: []ui.Col{{Head: "A"}, {Head: "LONG", Right: right}, {Head: "Z"}}, Count: 2,
				Compare: func(int, int, int) int { return 0 },
				Cell:    func(r, c int) (string, draw.Style) { return []string{"a", long, "z"}[c], draw.Style{} }}
			s := testkit.Full(v, 40, 5)
			for i := 0; !strings.Contains(s.Text(), "END"); i++ {
				if s.Key('l'); i > 200 {
					t.Fatalf("no end:\n%s", s.Text())
				}
			}
			s.Key('h')
			if has(t, s, "LONG", "<", ">"); strings.Contains(s.Text(), " a ") {
				t.Errorf("back by more than a window:\n%s", s.Text())
			}
			for !strings.Contains(s.Text(), "END") {
				s.Key('l')
			}
			if got := s.Text(); strings.Contains(got, " a ") {
				t.Errorf("a column that is left out:\n%s", got)
			}
			if s.Click(20, 0); !strings.Contains(s.Text(), "END") {
				t.Errorf("a click on its header scrolls:\n%s", s.Text())
			}
			v.SortBy(-1, false)
			s.Key('l')
			has(t, s, "Z", " z")
			if row := strings.Split(s.Text(), "\n")[0]; strings.Contains(row, ">") {
				t.Errorf("more on the right: %q", row)
			}
			for i := 0; !strings.Contains(s.Text(), " a "); i++ {
				if s.Key('h'); i > 200 {
					t.Fatalf("no way back:\n%s", s.Text())
				}
			}
		}
	}
}

// TestTableViewKeepsWidths: Refresh forgets no width seen far down.
func TestTableViewKeepsWidths(t *testing.T) {
	v := &ui.TableView{Cols: []ui.Col{{Head: "A"}, {Head: "B"}}, Count: 5000, Cell: func(r, c int) (string, draw.Style) {
		if r == 4000 && c == 0 {
			return "far wider than the rest", draw.Style{}
		}
		return "x", draw.Style{}
	}}
	l := &ui.List{Count: 5000, Item: func(i int) (string, string) { a, _ := v.Cell(i, 0); return a, "note" }}
	for _, w := range []interface {
		ui.Widget
		Mark(int)
		Refresh()
	}{v, l} {
		s := testkit.Full(w, 60, 6)
		w.Mark(4000)
		s.Text()
		w.Mark(0)
		was := s.Text()
		w.Refresh()
		if got := s.Text(); got != was {
			t.Errorf("%T: was\n%s\nis\n%s", w, was, got)
		}
	}
}

// TestTableViewOneRow: with one row the filter has it, and a click there sorts nothing; nor one between frames elsewhere.
func TestTableViewOneRow(t *testing.T) {
	v := serviceTable()
	s := testkit.Full(v, 40, 1)
	s.Type("/")
	s.Click(5, 0)
	if s.Rows = 6; strings.Contains(s.Text(), "↑") {
		t.Errorf("sorted by a click on the filter:\n%s", s.Text())
	}
	s.Key(term.KeyEscape)
	s.Cols = 14
	atOnce(s, key('l'), click(5, 0)) // on SERVICE, as it was seen
	s.Cols = 60
	has(t, s, "SERVICE ↑")
}

// TestTableViewLeast: a comparison may return any number.
func TestTableViewLeast(t *testing.T) {
	v := serviceTable()
	v.Compare = func(_, a, b int) int {
		return map[int]int{-1: math.MinInt, 1: math.MaxInt}[cmp.Compare(services[a].cpu, services[b].cpu)]
	}
	v.SortBy(2, true)
	s := testkit.Full(v, 40, 6)
	s.Key('g')
	for _, want := range []int{6, 4, 0, 8, 2, 3, 7, 1, 5, 9} {
		hasMark(t, v, want, "descending")
		s.Key('j')
	}
}

// TestLongCells: a frame costs what is seen of its cells, however long they are.
func TestLongCells(t *testing.T) {
	frame := func(n int, list bool) (least time.Duration) {
		cell := strings.Repeat("中", n)
		v := longTable(8, cell)
		for c := range v.Cols {
			v.Cols[c].Right = c%2 == 0
		}
		var w ui.Widget = v
		if list {
			w = &ui.List{Count: 1000, Item: func(int) (string, string) { return cell, cell }}
		}
		f := testkit.Full(w, 120, 40).Frames()
		f() // the first measures more
		least = time.Hour
		for range 30 {
			from := time.Now()
			w.Event(key(term.KeyPageDown))
			f()
			least = min(least, time.Since(from))
		}
		return least
	}
	for _, list := range []bool{false, true} {
		if a, b := frame(200, list), frame(20000, list); b > 5*a {
			t.Errorf("%v, and %v with cells a hundred times as long (a list: %v)", a, b, list)
		}
	}
}

// TestMarkBegins: until something was marked the mark is on the first row shown, not on the program's first, which the order
// may put anywhere; from then on it is a row's.
func TestMarkBegins(t *testing.T) {
	load := []int{3, 9, 5}
	table := func() *ui.TableView {
		tv := &ui.TableView{Cols: []ui.Col{{Head: "LOAD"}}, Cell: func(row, _ int) (string, draw.Style) { return "x", draw.Style{} },
			Compare: func(_, a, b int) int { return load[a] - load[b] }}
		tv.SortBy(0, true)
		return tv
	}
	tv := table()
	if tv.At() != -1 { // nothing to mark yet
		t.Fatal(tv.At())
	}
	if tv.Count = 3; tv.At() != 1 {
		t.Errorf("marked at first: %d, want the greatest, 1", tv.At())
	}
	if tv.SortBy(0, false); tv.At() != 1 {
		t.Errorf("another order moved the mark to %d", tv.At())
	}
	tv = table()
	tv.Count = 3
	if tv.Mark(0); tv.At() != 0 {
		t.Errorf("the program marked 0, it is on %d", tv.At())
	}
}
