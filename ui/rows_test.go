package ui_test

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

type service struct {
	name, state string
	cpu         int
}

var services = []service{
	{"api", "up", 12}, {"worker", "down", 0}, {"web", "up", 7}, {"cron", "up", 7}, {"データ", "up", 31},
	{"mail", "paused", 0}, {"search", "up", 88}, {"billing", "up", 3}, {"auth", "up", 9}, {"cdn", "down", 0},
}

func serviceList() *ui.List {
	return &ui.List{Count: len(services), Item: func(i int) (string, string) { return services[i].name, services[i].state }}
}

func serviceTable() *ui.TableView {
	nums := make([]string, len(services))
	for i, s := range services {
		nums[i] = fmt.Sprint(s.cpu, " %")
	}
	return &ui.TableView{
		Cols: []ui.Col{{Head: "SERVICE"}, {Head: "STATE"}, {Head: "CPU", Right: true}}, Count: len(services),
		Cell: func(r, c int) (string, draw.Style) {
			switch c {
			case 0:
				return services[r].name, draw.Style{}
			case 1:
				if services[r].state == "down" {
					return "down", draw.Style{Fg: draw.Red}
				}
				return services[r].state, draw.Style{}
			}
			return nums[r], draw.Style{}
		},
		Compare: func(c, a, b int) int {
			switch c {
			case 0:
				return strings.Compare(services[a].name, services[b].name)
			case 1:
				return strings.Compare(services[a].state, services[b].state)
			}
			return cmp.Compare(services[a].cpu, services[b].cpu)
		},
	}
}

func wheelAt(s *testkit.Stage, button uint8, x, y int) ui.Result {
	return s.Event(term.Event{Kind: term.KindMouse, Button: button, X: x, Y: y})
}

func TestList(t *testing.T) {
	l := serviceList()
	s := testkit.Full(l, 60, 5) // four rows in view, and the foot
	at := func(want int, what string) {
		t.Helper()
		if s.Text(); l.At() != want {
			t.Errorf("%s: at %d, want %d\n%s", what, l.At(), want, s.Text())
		}
	}
	at(0, "at first")
	s.Key(term.KeyUp)
	at(0, "up from the first")
	s.Key('j')
	s.Key(term.KeyPageDown)
	at(5, "a page down")
	has(t, s, "▎mail", "6/10", "↑↓ move · / filter")
	s.Key('G')
	at(9, "the last")
	s.Key(term.KeyDown)
	at(9, "down from the last")
	wheelAt(s, 64, 5, 1) // rows 3 to 6 are in view then
	at(6, "the wheel takes the mark along")
	s.Click(5, 0)
	at(3, "a click")
	if s.Click(5, 4) != ui.Ignored || s.Key(term.KeyEnter) != ui.Ignored || s.Key(term.KeyEscape) != ui.Ignored || s.Key(term.KeyTab) != ui.Ignored {
		t.Error("the foot, Enter, Esc or Tab taken")
	}
	at(3, "keys of the program's")

	s.Type("/UP we")
	at(2, "filtered")
	has(t, s, "▎web", "/ UP we", "1 of 10")
	if s.Type("x"); l.At() != -1 {
		t.Errorf("no match: at %d", l.At())
	}
	has(t, s, "no match")
	s.Key(term.KeyBackspace)
	s.Key(term.KeyEnter)
	has(t, s, "/UP we · 1/1 · ↑↓ move · / filter · esc no filter")
	s.Key(term.KeyEscape)
	at(2, "a kept filter gone, the mark stays")
	s.Key('j')
	s.Type("/up")
	at(3, "the mark stays where the filter lets its row through")
	s.Type(" we")
	at(2, "filtered again")
	s.Key(term.KeyEscape)
	at(3, "a filter that was not kept gone, back where it was")
	has(t, s, "4/10")

	l.Count = 2
	at(1, "fewer rows")
	l.Count = 0
	at(-1, "none")
	has(t, s, "nothing to show")
	if s.Key(term.KeyDown) != ui.Ignored || strings.Contains(s.Text(), "move") {
		t.Error("a key that does nothing is taken, or hinted at")
	}
}

// TestListRefresh: rows that changed are filtered again only when the program says so, and then all of them are.
func TestListRefresh(t *testing.T) {
	names := []string{"a", "b", "ab"}
	l := &ui.List{Count: 3, Item: func(i int) (string, string) { return names[i], "" }}
	s := testkit.Full(l, 40, 6)
	s.Type("/a")
	has(t, s, "2 of 3")
	names[1] = "ba"
	l.Refresh()
	has(t, s, "3 of 3")
}

func TestTableView(t *testing.T) {
	v := serviceTable()
	s := testkit.Full(v, 60, 6) // the header, four rows, the foot
	first := func(want string) {
		t.Helper()
		if row := strings.Split(s.Text(), "\n")[1]; !strings.Contains(row, want) {
			t.Errorf("first is %q, want %s", row, want)
		}
	}
	s.Key('j') // worker
	s.Key('s')
	has(t, s, "SERVICE ↑", "▎worker")
	if v.At() != 1 {
		t.Errorf("the mark left its row for %d", v.At())
	}
	s.Key('g')
	first("api")
	s.Key('S')
	s.Key('g')
	has(t, s, "SERVICE ↓")
	first("データ")
	s.Key('s')
	s.Key('s') // CPU, and rows that are equal as they come
	s.Key('g')
	has(t, s, "↑ CPU")
	for i, want := range []int{1, 5, 9, 7, 2, 3} {
		if v.At() != want {
			t.Errorf("by CPU, place %d: row %d, want %d", i, v.At(), want)
		}
		s.Key('j')
	}
	s.Click(4, 0) // the header: by name; again: turned
	has(t, s, "SERVICE ↑")
	s.Click(4, 0)
	has(t, s, "SERVICE ↓")
	s.Type("/down")
	s.Key(term.KeyEnter)
	s.Key('g')
	has(t, s, "worker", "cdn", "1/2")
	first("worker") // sorted, filtered
	v.SortBy(-1, false)
	s.Key(term.KeyEscape)
	s.Key('g')
	first("api")
	if v.Compare = nil; s.Key('s') != ui.Ignored || strings.Contains(s.Text(), "sort") || s.Click(4, 0) != ui.Ignored {
		t.Error("sorted without an order")
	}
	before := s.Text()
	s.Key('G')
	if strings.Split(s.Text(), "\n")[0] != strings.Split(before, "\n")[0] {
		t.Error("the header moved with the rows")
	}
}

// TestTableViewSide: what does not fit is reached by whole columns, and a column sorted by comes into view.
func TestTableViewSide(t *testing.T) {
	v := &ui.TableView{Count: 1, Cell: func(_, c int) (string, draw.Style) { return "value-" + string(rune('a'+c)), draw.Style{} },
		Compare: func(int, int, int) int { return 0 }}
	for c := range 6 {
		v.Cols = append(v.Cols, ui.Col{Head: "H" + string(rune('A'+c))})
	}
	s := testkit.Full(v, 25, 4) // two columns of seven, and a piece
	has(t, s, "HA", "value-a  value-b", ">")
	s.Key(term.KeyRight)
	has(t, s, "<", "value-b  value-c")
	for range 9 {
		s.Key('l')
	}
	if got := s.Text(); !strings.Contains(got, "value-e  value-f") || strings.Contains(strings.Split(got, "\n")[0], ">") {
		t.Errorf("the end:\n%s", got)
	}
	s.Key(term.KeyLeft)
	has(t, s, "value-d  value-e")
	s.Key('s') // the first column
	has(t, s, "HA ↑", "value-a")
	s.Key('s')
	s.Key('s')
	s.Key('s')
	has(t, s, "HD ↑", "value-d")
	v.Cols[0].Cut, v.Cols[1].Cut = true, true
	for i := range v.Cols[2:] {
		v.Cols[2+i].Cut, v.Cols[2+i].Min = true, 2
	}
	s.Cols = 40
	s.Key('h')
	s.Key('h')
	s.Key('h')
	if got := s.Text(); strings.Contains(strings.Split(got, "\n")[0], ">") || !strings.Contains(got, "…") {
		t.Errorf("columns that may be cut are, before any is left out:\n%s", got)
	}
}

// TestTableViewWider: a window made wider shows columns again on the left before it leaves room on the right.
func TestTableViewWider(t *testing.T) {
	v := serviceTable()
	s := testkit.Full(v, 14, 5)
	s.Key('l')
	s.Key('l')
	has(t, s, "CPU")
	s.Cols = 60
	has(t, s, "SERVICE", "CPU")
}

// TestRowsNoFoot: without the last row the rows have it, but a filter is always seen; the program shows what Keys says.
func TestRowsNoFoot(t *testing.T) {
	l, v := serviceList(), serviceTable()
	l.NoFoot, v.NoFoot = true, true
	for _, w := range []interface {
		ui.Widget
		ui.Keyed
	}{l, v} {
		s := testkit.Full(w, 60, 5)
		if got := s.Text(); strings.Contains(got, "move") || strings.TrimSpace(strings.Split(got, "\n")[4]) == "" {
			t.Errorf("\n%s", got)
		}
		if k := w.Keys(nil); len(k) == 0 || k[0].Hint.Word != "move" {
			t.Errorf("keys %v", k)
		}
		s.Type("/up")
		has(t, s, "/ up", "7 of 10")
		s.Key(term.KeyEnter)
		has(t, s, "/up · 1/7")
	}
}

// TestRowsAsked: the first frame of many rows asks for a few of them.
func TestRowsAsked(t *testing.T) {
	n := 0
	l, v := bigList(million), bigTable(million)
	item, cell := l.Item, v.Cell
	l.Item = func(i int) (string, string) { n++; return item(i) }
	v.Cell = func(r, c int) (string, draw.Style) { n++; return cell(r, c) }
	for _, w := range []ui.Widget{l, v} {
		if n = 0; testkit.Full(w, 80, 24).Text() == "" || n > 4000 {
			t.Errorf("%T: %d rows or cells asked for", w, n)
		}
	}
}

func TestViewport(t *testing.T) {
	var b strings.Builder
	for i := range 30 {
		fmt.Fprintf(&b, "line %d\tand 中文 far to the right of it all, column by column\r\n", i)
	}
	v := new(ui.Viewport)
	v.SetText(b.String())
	s := testkit.Full(v, 40, 6)
	has(t, s, "line 0  and 中文", "…", "1-5 of 30 · ↑↓ scroll")
	s.Key(term.KeyPageDown)
	s.Key('j')
	has(t, s, "line 6", "7-11 of 30")
	s.Key('G')
	s.Key('j')
	has(t, s, "line 29", "26-30 of 30")
	wheelAt(s, 64, 0, 0)
	has(t, s, "23-27 of 30")
	s.Key(term.KeyRight)
	if got := s.Text(); !strings.HasPrefix(got, "and 中文") {
		t.Errorf("sideways:\n%s", got)
	}
	has(t, s, "column 9")
	for range 9 {
		s.Key('l')
	}
	has(t, s, "column by column\n")
	for _, k := range "Gjjjk" { // between two frames: past the end is the end
		v.Event(key(term.Key(k)))
	}
	has(t, s, "25-29 of 30")
	s.Rows = 40
	if s.Text(); s.Key('j') != ui.Used { // still too wide
		t.Error("a key with a use not taken")
	}
	s.Cols = 90
	if s.Text(); s.Key('j') != ui.Ignored || len(v.Keys(nil)) > 0 || strings.Contains(s.Text(), "scroll") {
		t.Errorf("all is seen, and it scrolls:\n%s", s.Text())
	}
	v.SetText("")
	s.Text()
}

const million = 1_000_000

var tag = [...]string{"alpha", "beta", "gamma", "delta"}

func bigTable(n int) *ui.TableView {
	names := make([]string, 1000)
	for i := range names {
		names[i] = fmt.Sprintf("row-%03d", i)
	}
	return &ui.TableView{Cols: []ui.Col{{Head: "NAME"}, {Head: "TAG"}, {Head: "N", Right: true}}, Count: n,
		Cell: func(r, c int) (string, draw.Style) {
			if c == 1 {
				return tag[r%4], draw.Style{}
			}
			return names[(r*(c+1))%1000], draw.Style{}
		},
		Compare: func(c, a, b int) int { return cmp.Compare(a*(7919+2*c)%million, b*(7919+2*c)%million) }}
}

func bigList(n int) *ui.List {
	t := bigTable(n)
	return &ui.List{Count: n, Item: func(i int) (string, string) {
		s, _ := t.Cell(i, 0)
		return s, tag[i%4]
	}}
}

// TestRowsZeroAlloc: with a million rows no frame and no key allocates, sorted and filtered too, once the first sort and
// the first filter made their room.
func TestRowsZeroAlloc(t *testing.T) {
	text := new(ui.Viewport)
	text.SetText(strings.Repeat("a line of text that is wider than its view, by far\n", 10000))
	for name, w := range map[string]ui.Widget{"list": bigList(million), "table": bigTable(million), "viewport": text} {
		s := testkit.Full(w, 40, 24)
		frame := s.Frames()
		keys := []term.Event{{Kind: term.KindKey, Key: 'j'}, {Kind: term.KindKey, Key: term.KeyPageDown}, {Kind: term.KindKey, Key: 'G'},
			{Kind: term.KindKey, Key: term.KeyRight}, {Kind: term.KindMouse, Button: 64, Y: 3}, {Kind: term.KindMouse, X: 5, Y: 3}, {Kind: term.KindKey, Key: 'g'}}
		all := func() {
			for _, ev := range keys {
				w.Event(ev)
				frame()
			}
		}
		check := func(what string, runs int, f func()) {
			t.Helper()
			f()
			if n := allocs.In(runs, f); n != 0 {
				t.Errorf("%s, %s: %v allocs", name, what, n)
			}
		}
		check("moving", allocs.Frames/len(keys), all)
		if name == "viewport" {
			continue
		}
		if name == "table" {
			check("sorting", 1, func() { w.Event(term.Event{Kind: term.KindKey, Key: 'S'}); frame() })
			check("moving, sorted", allocs.Frames/len(keys), all)
		}
		check("filtering", 1, func() {
			for _, k := range []term.Key{'/', 'g', 'a', ' ', '7', term.KeyBackspace, term.KeyEnter} {
				w.Event(term.Event{Kind: term.KindKey, Key: k})
				frame()
			}
			all()
			w.Event(term.Event{Kind: term.KindKey, Key: term.KeyEscape})
			frame()
		})
	}
}

// rowStates are what the goldens and TestRowsStates look at.
func rowStates() []struct {
	name string
	s    *testkit.Stage
} {
	type st = struct {
		name string
		s    *testkit.Stage
	}
	mk := func(name string, w ui.Widget, keys string) st {
		s := testkit.Full(w, 40, 7)
		for _, r := range keys {
			switch r {
			case '^':
				s.Key(term.KeyEnter)
			case '>':
				s.Key(term.KeyRight)
			default:
				s.Key(term.Key(r))
			}
		}
		return st{name, s}
	}
	wide := func() ui.Widget {
		v := new(ui.Viewport)
		v.SetText(strings.Repeat("a line of text that is wider than its view\n", 20))
		return v
	}
	return []st{
		mk("list", serviceList(), "jj"), mk("list, first", serviceList(), ""), mk("list, filter typed", serviceList(), "/up"),
		mk("list, filter kept", serviceList(), "/up^j"), mk("list, no match", serviceList(), "/zz"),
		mk("list, empty", &ui.List{}, ""), mk("list, no focus", &unfocused{serviceList()}, "jj"),
		mk("table", serviceTable(), "j"), mk("table, sorted", serviceTable(), "sj"), mk("table, turned", serviceTable(), "SSj"),
		mk("table, by a number", serviceTable(), "sssj"), mk("table, filtered", serviceTable(), "/down^"),
		mk("viewport", wide(), ""), mk("viewport, scrolled", wide(), "jj>"),
	}
}

// unfocused is a widget beside the one that has the keys.
type unfocused struct{ *ui.List }

func (u *unfocused) Draw(f *ui.Frame) { f.Focus = false; u.List.Draw(f) }

// TestRowsGolden: the states in the six themes, both glyph sets and three widths, and what no frame may do.
func TestRowsGolden(t *testing.T) {
	for _, v := range []struct {
		name  string
		theme *ui.Theme
		color bool
		g     *ui.Glyphs
	}{
		{"dark", &ui.Dark, true, &ui.Unicode}, {"light", &ui.Light, true, &ui.Unicode}, {"dark256", &ui.Dark256, true, &ui.Unicode},
		{"light256", &ui.Light256, true, &ui.Unicode}, {"16", &ui.Sixteen, true, &ui.Unicode}, {"16-ascii", &ui.Sixteen, true, &ui.ASCII},
		{"none", &ui.Dark, false, &ui.Unicode}, {"none-ascii", &ui.Dark, false, &ui.ASCII},
	} {
		var all strings.Builder
		for _, st := range rowStates() {
			for _, cols := range []int{40, 80, 120} {
				st.s.Look, st.s.Color, st.s.Cols = ui.Look{Theme: v.theme, Glyphs: v.g}, v.color, cols
				all.WriteString("== " + st.name + "\n" + st.s.Styled())
				for _, line := range strings.Split(st.s.Text(), "\n") {
					if strings.HasSuffix(line, " ") || draw.SafeWidth(line) > cols {
						t.Errorf("%s, %s: %q", v.name, st.name, line)
					}
					if v.g == &ui.ASCII && strings.ContainsFunc(strings.ReplaceAll(line, "データ", ""), func(r rune) bool { return r > 126 }) {
						t.Errorf("%s, %s: not ASCII: %q", v.name, st.name, line)
					}
				}
			}
		}
		path := "testdata/rows-" + v.name + ".golden"
		if os.Getenv("GOLDEN") == "update" {
			if err := os.WriteFile(path, []byte(all.String()), 0o644); err != nil {
				t.Fatal(err)
			}
		} else if want, err := os.ReadFile(path); err != nil || string(want) != all.String() {
			t.Errorf("%s: not as it was (GOLDEN=update writes it, look at the diff): %v", path, err)
		}
	}
}

// TestRowsStates: without colour, in ASCII too, no two states are drawn alike.
func TestRowsStates(t *testing.T) {
	for _, g := range []*ui.Glyphs{&ui.Unicode, &ui.ASCII} {
		seen := map[string]string{}
		for _, st := range rowStates() {
			st.s.Color, st.s.Look.Glyphs = false, g
			got := st.s.Styled()
			if was, ok := seen[got]; ok {
				t.Errorf("%s is drawn as %s", st.name, was)
			}
			seen[got] = st.name
		}
	}
}

// FuzzViewport: any text, at any size and place, is drawn without a panic and as many lines as it has.
func FuzzViewport(f *testing.F) {
	f.Add("a\tb\r\n中文\n\x1b[31mred\xff", uint8(9), uint8(4), "jlG")
	f.Add("e\u0301\n\n\n👨‍👩‍👧 x", uint8(2), uint8(1), "ll")
	f.Add("one two  three\n\n  four 中文中文中文 five", uint8(133), uint8(2), "jjjj")
	f.Fuzz(func(t *testing.T, text string, cols, rows uint8, keys string) {
		if len(keys) > 40 {
			return
		}
		v := new(ui.Viewport)
		v.SetText(text)
		if v.Wrap = cols >= 128; v.Wrap {
			cols -= 128
			s := testkit.Full(v, 1+int(cols), 1+int(rows))
			s.Type(keys)
			was := s.Text()
			for _, w := range []int{3, 90, 1} {
				s.Cols = w
				s.Text()
			}
			if s.Cols = 1 + int(cols); s.Text() != was {
				t.Fatalf("%q, and after other widths %q", was, s.Text())
			}
			if cols > 1 && rows > 0 && !strings.Contains(text, "…") && strings.Contains(was, "…") {
				t.Fatalf("cut: %q of %q", was, text)
			}
			return
		}
		s := testkit.Full(v, 1+int(cols), 1+int(rows))
		if _, h := v.Height(80); h != max(strings.Count(strings.TrimSuffix(text, "\n"), "\n")+1, 1)+1 {
			t.Fatalf("%d rows of %q", h, text)
		}
		s.Type(keys)
		if out := s.Styled(); strings.Contains(s.Text(), "\x1b") {
			t.Fatalf("%q", out)
		}
	})
}

func benchRows(b *testing.B, w ui.Widget, evs ...term.Event) {
	frame := testkit.Full(w, 120, 40).Frames()
	frame()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		w.Event(evs[i%len(evs)])
		frame()
	}
}

var scrolls = []term.Event{{Kind: term.KindKey, Key: term.KeyPageDown}, {Kind: term.KindKey, Key: term.KeyPageDown}, {Kind: term.KindKey, Key: term.KeyPageUp}}

func BenchmarkListFrame100(b *testing.B)      { benchRows(b, bigList(100), scrolls...) }
func BenchmarkListFrame1M(b *testing.B)       { benchRows(b, bigList(million), scrolls...) }
func BenchmarkTableViewFrame100(b *testing.B) { benchRows(b, bigTable(100), scrolls...) }
func BenchmarkTableViewFrame1M(b *testing.B)  { benchRows(b, bigTable(million), scrolls...) }

// The first key of a filter goes over all rows; the next only over what is left.
func BenchmarkListFilter1M(b *testing.B) {
	l := bigList(million)
	benchRows(b, l, key('/'), key('g'), key(term.KeyEscape))
}

// benchGrow is a row more before each frame.
func benchGrow(b *testing.B, keys string) {
	v := bigTable(million)
	s := testkit.Full(v, 120, 40)
	s.Type(keys)
	frame := s.Frames()
	frame()
	b.ReportAllocs()
	for b.Loop() {
		v.Count++
		frame()
	}
}

// benchRefresh is all rows looked at again before each frame, none of them changed.
func benchRefresh(b *testing.B, keys string) {
	v := bigTable(million)
	s := testkit.Full(v, 120, 40)
	s.Type(keys)
	frame := s.Frames()
	frame()
	b.ReportAllocs()
	for b.Loop() {
		v.Refresh()
		frame()
	}
}

func BenchmarkRefresh1MSorted(b *testing.B)   { benchRefresh(b, "s") }
func BenchmarkRefresh1MFiltered(b *testing.B) { benchRefresh(b, "/a") }

func BenchmarkGrow1M(b *testing.B)               { benchGrow(b, "") }
func BenchmarkGrow1MFiltered(b *testing.B)       { benchGrow(b, "/a") }
func BenchmarkGrow1MSorted(b *testing.B)         { benchGrow(b, "s") }
func BenchmarkGrow1MSortedFiltered(b *testing.B) { benchGrow(b, "s/a") }

// Another column each time, and the same one turned.
func BenchmarkTableViewSort1M(b *testing.B) { benchRows(b, bigTable(million), key('s')) }
func BenchmarkTableViewTurn1M(b *testing.B) { benchRows(b, bigTable(million), key('S')) }

// longTable has cells far wider than the window.
func longTable(cols int, cell string) *ui.TableView {
	v := &ui.TableView{Count: 1000, Cell: func(int, int) (string, draw.Style) { return cell, draw.Style{} }}
	for range cols {
		v.Cols = append(v.Cols, ui.Col{Head: "LONG", Cut: true})
	}
	return v
}

func BenchmarkTableViewLong4(b *testing.B) {
	benchRows(b, longTable(4, strings.Repeat("abcde ", 170)[:1000]), scrolls...)
}
func BenchmarkTableViewLong8(b *testing.B) {
	benchRows(b, longTable(8, strings.Repeat("abcde ", 170)[:1000]), scrolls...)
}
func BenchmarkTableViewLongWide(b *testing.B) {
	benchRows(b, longTable(4, strings.Repeat("中文", 500)), scrolls...)
}

func key(k term.Key) term.Event { return term.Event{Kind: term.KindKey, Key: k} }

// TestTableNear: a Near column stands one cell from the one before, the room is shared between the others and no more than
// colGapMax wide, and a press on a head, wherever its column went, sorts by it.
func TestTableNear(t *testing.T) {
	dark := ui.Dark
	v := &ui.TableView{Cols: []ui.Col{{Head: "NAME"}, {Head: "CPU", Right: true}, {Near: true}, {}, {Head: "STATE", Near: true}}, Count: 2,
		Cell: func(row, col int) (string, draw.Style) {
			return []string{"api", "12", "==", "*", "up"}[col], draw.Style{}
		}, Compare: func(_, a, b int) int { return a - b }}
	for _, w := range []int{40, 60, 100} {
		s := testkit.Full(v, w, 5)
		s.Look = ui.Look{Theme: &dark, Glyphs: &ui.Unicode}
		rows := strings.Split(s.Text(), "\n")
		if !strings.Contains(rows[1], "12 == ") || !strings.Contains(rows[1], "* up") {
			t.Errorf("%d cells: %q", w, rows[1])
		}
		if gap := strings.Index(rows[1], "*") - strings.Index(rows[1], "=="); gap < 4 || gap > 2+8+2 {
			t.Errorf("%d cells: %d from the meter to the dot: %q", w, gap, rows[1])
		}
		s.Click(strings.Index(rows[0], "STATE"), 0)
		if head, _, _ := strings.Cut(s.Text(), "\n"); !strings.Contains(head, "STATE ↑") {
			t.Errorf("%d cells: the head pressed is not sorted by: %q", w, head)
		}
		s.Click(strings.Index(rows[0], "CPU"), 0)
		if head, _, _ := strings.Cut(s.Text(), "\n"); !strings.Contains(head, "↑ CPU") {
			t.Errorf("%d cells: the head pressed is not sorted by: %q", w, head)
		}
	}
}

// TestTableNearSort: a Near column without a head is not sorted by: s passes it, and SortBy and a press on it, on the cell between, or on
// the head are of the pair, whose head is whole beside the arrow.
func TestTableNearSort(t *testing.T) {
	by := 0
	v := &ui.TableView{Cols: []ui.Col{{Head: "NAME"}, {Head: "STATE"}, {Near: true}, {Head: "CPU", Right: true}, {Near: true}}, Count: 2,
		Cell: func(row, col int) (string, draw.Style) {
			return []string{"api", "*", "up", "12", "=="}[col], draw.Style{}
		}, Compare: func(col, a, b int) int { by = col; return a - b }}
	s := testkit.Full(v, 60, 5)
	head := func() string { h, _, _ := strings.Cut(s.Text(), "\n"); return h }
	head()
	for i, want := range []string{"NAME ↑", "STATE ↑", "↑ CPU", "NAME ↑"} {
		s.Key('s')
		if got := head(); !strings.Contains(got, want) || by != []int{0, 1, 3, 0}[i] {
			t.Errorf("s, %d: %q, by %d", i, got, by)
		}
	}
	row := strings.Replace(strings.Split(s.Text(), "\n")[1], "▎", " ", 1) // bytes are cells then
	for want, from := range map[int][2]int{1: {strings.Index(row, "*"), strings.Index(row, "up") + 2}, 3: {strings.Index(row, "12"), strings.Index(row, "==") + 2}} {
		for x := from[0]; x < from[1]; x++ {
			v.SortBy(0, false)
			s.Text()
			s.Click(x, 0)
			first := head()
			if by != want {
				t.Errorf("a press on %d sorts by %d, not %d", x, by, want)
			}
			s.Click(x, 0)
			if again := head(); again == first || by != want {
				t.Errorf("a second press on %d does not turn it: %q", x, again)
			}
		}
	}
	v.SortBy(2, false)
	if got := head(); !strings.Contains(got, "STATE ↑") || by != 1 {
		t.Errorf("SortBy the second of the pair: %q, by %d", got, by)
	}
}
