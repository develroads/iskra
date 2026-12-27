package ui

import (
	"math/bits"
	"strconv"
	"strings"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// The dashboard pieces (gauge, sparkline, status dot, key hints, a table drawn
// on a screen) and the dashboard that lays them out (Dash: a header, tables, a footer), drawn on the full screen.
// Each piece draws into a draw.Screen at a place and a width and allocates nothing; the screen writes only the cells
// that changed, so a dashboard whose numbers did not move writes nothing at all.

// Hint is a key and what it does (the footer's hints, the help's list).
type Hint struct{ Key, Word string }

// keyWidth is the cells drawKey takes for a hint's key.
func keyWidth(k *Look, key string) int {
	if k.Glyphs.Arrows == Unicode.Arrows {
		return draw.Width(key)
	}
	w := 0
	for len(key) > 0 {
		t, n := keyWord(k, key)
		w, key = w+draw.Width(t), key[n:]
	}
	return w
}

// drawKey draws a hint's key, its arrows as words where the look has none.
func drawKey(s *draw.Screen, k *Look, x, y int, key string, st draw.Style) int {
	if k.Glyphs.Arrows == Unicode.Arrows {
		return s.Text(x, y, key, st)
	}
	for len(key) > 0 {
		t, n := keyWord(k, key)
		x, key = s.Text(x, y, t, st), key[n:]
	}
	return x
}

// keyWord is what key begins with, as it is drawn without arrows, and its length there.
func keyWord(k *Look, key string) (string, int) {
	if strings.HasPrefix(key, "↑↓") {
		return k.Glyphs.Arrows, len("↑↓")
	}
	n, _, _ := draw.Next(key)
	switch key[:n] {
	case "↑":
		return "up", n
	case "↓":
		return "down", n
	case "←":
		return "left", n
	case "→":
		return "right", n
	}
	return key[:n], n
}

// DrawHints draws hints from (x, y) within w cells, joined by the look's dot (whole hints only: one that does not fit is
// left out, with those after it): the key, its word muted. It returns the column after the last.
func DrawHints(s *draw.Screen, k *Look, x, y, w int, hints []Hint) int {
	l := lookOn(s, k)
	k = &l
	end := x + w
	for i, h := range hints {
		need := keyWidth(k, h.Key) + 1 + draw.Width(h.Word)
		if i > 0 {
			need += 3
		}
		if x+need > end {
			break
		}
		if i > 0 {
			x = s.Text(x+1, y, k.Glyphs.Dot, k.Theme.Border) + 1
		}
		x = drawKey(s, k, x, y, h.Key, k.Theme.Text)
		x = s.Text(x+1, y, h.Word, k.Theme.Word(k.Theme.Faint))
	}
	return x
}

// hintsWidth is the cells DrawHints takes for all of hints.
func hintsWidth(k *Look, hints []Hint) int {
	w := 0
	for i, h := range hints {
		if i > 0 {
			w += 3
		}
		w += keyWidth(k, h.Key) + 1 + draw.Width(h.Word)
	}
	return w
}

// footHints draws hints at a footer's right end after column x, as many whole ones as fit.
func footHints(s *draw.Screen, k *Look, x, y, cols int, hints []Hint) {
	w := hintsWidth(k, hints)
	if x > 0 {
		x += 2
	}
	if cols-w >= x {
		DrawHints(s, k, cols-w, y, w, hints)
	} else {
		DrawHints(s, k, x, y, cols-x, hints)
	}
}

// helpBox draws the keys as a list from row y0, h rows: each key in a column of its own, its word after it.
func helpBox(s *draw.Screen, k *Look, y0, cols, h int, keys []Hint) {
	kw := 0
	for _, h := range keys {
		kw = max(kw, keyWidth(k, h.Key))
	}
	bold := k.Theme.Text
	bold.Attr |= draw.Bold
	s.Text(2, y0, "Keys (any key: back)", bold)
	for i, h2 := range keys {
		y := y0 + 2 + i
		if y >= y0+h {
			break
		}
		drawKey(s, k, 4, y, h2.Key, bold)
		s.Text(4+kw+2, y, h2.Word, k.Theme.Text)
	}
}

// header takes s's first row for a pane's header: over the look's panel colour, where it has one. Leave ends it.
func header(s *draw.Screen, k *Look, cols int) draw.Place {
	was := s.Enter(layout.Rect{W: cols, H: 1})
	s.Under(k.Theme.Surface)
	s.Fill(0, 0, cols, " ", k.Theme.Surface)
	return was
}

func dot(s *draw.Screen, k *Look, x, y int, st State) int {
	switch st {
	case Done:
		return s.Text(x, y, k.Glyphs.OK, k.Theme.OK)
	case Failed:
		return s.Text(x, y, k.Glyphs.Fail, k.Theme.Fail)
	case Waiting:
		return s.Text(x, y, k.Glyphs.Wait, k.Theme.Muted)
	}
	return s.Text(x, y, k.Glyphs.Active, k.Theme.Accent)
}

// Spark is a sparkline's samples: the last 64 values, oldest dropped (a fixed ring).
type Spark struct {
	Least int64 // the least range the heights are of, 0: what there is. Smaller changes than that stay small

	v    [sparkRoom]int64
	n, i int   // samples kept; the next one's slot
	came bool  // since Draw
	hot  Ease  // the newest one's heat: 1 as it comes
	lit  int64 // when one last came in hot
}

const sparkRoom = 64

// Add adds a sample (negative: 0).
func (p *Spark) Add(v int64) {
	p.v[p.i] = max(v, 0)
	p.i = (p.i + 1) % sparkRoom
	p.n = min(p.n+1, sparkRoom)
	p.came = true
}

// Draw draws the newest samples that fit in w cells from (x, y), each one of the look's eight heights, scaled from the
// lowest shown to the highest (or over Least, where they are closer; all equal without it: all the middle). In the
// theme's Soft they cool with their age, from the accent, which is now; and one that came since the last frame comes in hot, at most
// three a second. Until the next comes nothing moves. It returns the column after.
func (p *Spark) Draw(f *Frame, x, y, w int, st draw.Style) int {
	if p.came && p.hot.on && (p.lit == 0 || f.Now-p.lit > int64(time.Second/3)) {
		p.hot.Set(1)
		p.lit = f.Now
	}
	p.came = false
	end := p.draw(f.S, &f.Look, x, y, w, st)
	if v := f.light(&p.hot, 0, Slow); v > 0 && end > x {
		f.Tint(layout.Rect{X: end - 1, Y: y, W: 1, H: 1}, f.Look.spark(), v)
	}
	return end
}

// Last is the newest sample (0 when none).
func (p *Spark) Last() int64 {
	if p.n == 0 {
		return 0
	}
	return p.v[(p.i+sparkRoom-1)%sparkRoom]
}

// Len is the samples kept.
func (p *Spark) Len() int { return p.n }

// draw is Draw without what moves.
func (p *Spark) draw(s *draw.Screen, k *Look, x, y, w int, st draw.Style) int {
	l := lookOn(s, k)
	k = &l
	n := min(p.n, w)
	if n == 0 {
		return x
	}
	var lo, hi int64 = -1, 0
	for j := 0; j < n; j++ {
		v := p.v[(p.i+sparkRoom-n+j)%sparkRoom]
		hi = max(hi, v)
		if lo < 0 || v < lo {
			lo = v
		}
	}
	span := max(hi-lo, p.Least)
	lo = max(lo-(span-(hi-lo))/2, 0) // what is there in the middle of it
	hot := k.Theme.Embers[0] != 0
	for j := 0; j < n; j++ {
		v := p.v[(p.i+sparkRoom-n+j)%sparkRoom]
		g := 3
		if span > 0 {
			g = int(mulDiv(uint64(v-lo), 7, uint64(span)))
		}
		at := st
		if hot && st == k.Theme.Soft {
			at.Fg = k.Theme.Embers[ember(n-1-j)]
		}
		x = s.Text(x, y, k.Glyphs.Spark[g], at)
	}
	return x
}

// ember is which of a theme's embers a sample of that age has: each lasts one sample longer than the one before it.
func ember(age int) int {
	i := 0
	for i < len(Theme{}.Embers)-1 && age > i {
		age -= i + 1
		i++
	}
	return i
}

// mulDiv is a·b/c rounded down, without overflow; c > 0.
func mulDiv(a, b, c uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	if hi >= c {
		return ^uint64(0)
	}
	q, _ := bits.Div64(hi, lo, c)
	return q
}

// Lines is the lines the table takes (its header and its rows).
func (t *Table) Lines() int {
	if t.NoHead {
		return t.nrow
	}
	return t.nrow + 1
}

// Draw draws the table's lines from line from (0: the header, when it has one), at most n of them, at (x, y), for a
// width of w cells: the widths and cuts of Append (Widths' rule), a line that still does not fit cut at the row's
// end. Colour is the screen's (Screen.Color). It returns the lines drawn.
func (t *Table) Draw(s *draw.Screen, x, y, w, from, n int) int {
	k := lookOn(s, &t.Look)
	return t.draw(s, &k, x, y, w, from, n)
}

func (t *Table) draw(s *draw.Screen, k *Look, x, y, w, from, n int) int {
	var b [16]int
	cw := t.widths(b[:], w)
	drawn := 0
	for l := from; l < t.Lines() && drawn < n; l++ {
		r := l
		if !t.NoHead {
			r = l - 1
		}
		t.drawLine(s, k, x, y+drawn, cw, r)
		drawn++
	}
	return drawn
}

// drawLine draws row r (-1: the header) at (x, y).
func (t *Table) drawLine(s *draw.Screen, k *Look, x, y int, w []int, r int) {
	gap := t.gap()
	x += t.Inset
	for c := range t.Cols {
		col := &t.Cols[c]
		var str string
		var cw int
		var st draw.Style
		if r < 0 {
			str, cw, st = col.Head, draw.SafeWidth(col.Head), k.Theme.Word(k.Theme.Muted)
		} else {
			ce := &t.cells[r*len(t.Cols)+c]
			str, cw, st = t.str(ce), ce.w, col.Style
			if ce.has {
				st = ce.st
			}
		}
		at := x
		if cw > w[c] {
			n, _ := draw.SafeFit(str, w[c]-1)
			e := s.Text(at, y, str[:n], st)
			s.Text(e, y, k.Glyphs.More, st)
		} else {
			if col.Right {
				at += w[c] - cw
			}
			s.Text(at, y, str, st)
		}
		x += w[c] + gap
	}
}

// Dash is a page of tables under a line that says how things are (a `status --watch`): a header, with a title, a mark
// and its word, a sparkline and a note; the tables, one below the other, scrolled where they are taller than the window;
// and the keys. The zero Dash is an empty one. Its fields and its tables are changed by Full.Do from another goroutine than the
// widget's own.
type Dash struct {
	Title string
	State State
	Word  string // what State is in words, "answering"
	Spark Spark  // a sparkline behind them, once it has a sample
	Value string // and its newest value, as the program writes it: "12 ms"
	Note  string

	tabs  [maxDashTables]Table
	gap   [maxDashTables]bool
	n     int
	more  int // tables there was no room for
	top   int // the body's line at the window's top (scrolled)
	help  bool
	bodyH int
	told  bool // Frame.told, as it was drawn last
}

const maxDashTables = 96

// dashKeyList are the keys of a Dash, in the order its help shows them.
var dashKeyList = []Hint{
	{"q", "quit"}, {"↑ ↓ k j", "a line"}, {"PgUp PgDn b space Ctrl-B Ctrl-F", "a page"},
	{"g G Home End", "the top, the end"}, {"Ctrl-L", "draw again"}, {"Ctrl-Z", "stop (fg: back)"},
	{"Ctrl-C", "quit"}, {"?", "these keys"},
}

var dashHints = []Hint{{"q", "quit"}, {"↑↓", "scroll"}, {"?", "keys"}}

// Reset takes the tables away, to be added anew. Their memory is kept, so filling them again as before allocates nothing.
func (d *Dash) Reset() { d.n, d.more = 0, 0 }

// Add adds a table below the others, after an empty line where gap says so. The program fills it (Row, Set) and may set its
// Inset and NoHead. There is room for 96: nil for one more, and the page's last line says how many it does not show.
func (d *Dash) Add(cols []Col, gap bool) *Table {
	if d.n == maxDashTables {
		d.more++
		return nil
	}
	t := &d.tabs[d.n]
	t.Reset()
	t.Cols, t.Inset, t.NoHead, t.Gap = cols, 0, false, 0
	d.gap[d.n] = gap
	d.n++
	return t
}

// lines is the body's lines.
func (d *Dash) lines() int {
	n := 0
	for i := 0; i < d.n; i++ {
		if d.gap[i] {
			n++
		}
		n += d.tabs[i].Lines()
	}
	if d.more > 0 {
		n++
	}
	return n
}

// key handles a key; it answers the exit code when the person quits (-1: not).
func (d *Dash) key(ev term.Event) int {
	if ev.Kind != term.KindKey || ev.Type == term.Release {
		return -1
	}
	if ev.Mod&term.ModCtrl != 0 && ev.Key == 'c' {
		return 130
	}
	if d.help {
		d.help = false
		return -1
	}
	page := max(d.bodyH-1, 1)
	if ev.Mod&^(term.ModShift|term.ModCapsLock|term.ModNumLock) != 0 {
		switch {
		case ev.Mod&term.ModCtrl != 0 && ev.Key == 'b':
			d.top -= page
		case ev.Mod&term.ModCtrl != 0 && ev.Key == 'f':
			d.top += page
		default:
			return notMine
		}
		d.clamp()
		return -1
	}
	switch ev.Key {
	case 'q', 'Q':
		return 0
	case term.KeyUp, 'k':
		d.top--
	case term.KeyDown, 'j':
		d.top++
	case term.KeyPageUp, 'b':
		d.top -= page
	case term.KeyPageDown, ' ':
		d.top += page
	case term.KeyHome, 'g':
		d.top = 0
	case term.KeyEnd, 'G':
		d.top = d.lines()
	case '?':
		if d.told { // the Stack's
			return notMine
		}
		d.help = true
	default:
		return notMine
	}
	d.clamp()
	return -1
}

func (d *Dash) clamp() { d.top = max(min(d.top, d.lines()-d.bodyH), 0) }

// Height is the header, the body and the footer (Widget).
func (d *Dash) Height(int) (int, int) { return 3, d.lines() + 2 }

// Draw draws the dashboard (Widget).
func (d *Dash) Draw(f *Frame) {
	d.told = f.told
	d.draw(f.S, &f.Look, f.W, f.H)
}

// Keys are the dashboard's keys (Keyed).
func (d *Dash) Keys(dst []Binding) []Binding {
	if d.told {
		return append(dst, dashKeys[1:]...)
	}
	return append(dst, dashKeys...)
}

var dashKeys = []Binding{
	{Keys: [4]Stroke{{Key: '?'}}}, // the first: not under a Stack with hints
	{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: term.KeyDown}, {Key: 'j'}}, Hint: Hint{"↑↓", "scroll"}},
	{Keys: [4]Stroke{{Key: 'b'}, {Key: term.KeyPageUp}, {Key: 'b', Mod: term.ModCtrl}}, Hint: Hint{"b", "page up"}, More: true},
	{Keys: [4]Stroke{{Key: ' '}, {Key: term.KeyPageDown}, {Key: 'f', Mod: term.ModCtrl}}, Hint: Hint{"space", "page down"}, More: true},
	{Keys: [4]Stroke{{Key: 'g'}, {Key: term.KeyHome}}, Hint: Hint{"g", "top"}, More: true},
	{Keys: [4]Stroke{{Key: 'G'}, {Key: term.KeyEnd}}, Hint: Hint{"G", "end"}, More: true},
	{Keys: [4]Stroke{{Key: 'q'}, {Key: 'Q'}}, Hint: Hint{"q", "quit"}},
	{Keys: [4]Stroke{{Key: term.KeyUp, Mod: term.ModShift}, {Key: term.KeyDown, Mod: term.ModShift}}},
	{Keys: [4]Stroke{{Key: term.KeyPageUp, Mod: term.ModShift}, {Key: term.KeyPageDown, Mod: term.ModShift}, {Key: term.KeyHome, Mod: term.ModShift}, {Key: term.KeyEnd, Mod: term.ModShift}}},
}

// Event takes a key (Widget): Quit for q, GaveUp for Ctrl-C.
func (d *Dash) Event(ev term.Event) Result { return paneResult(ev, d.key(ev)) }

// draw draws the dashboard on s, cols by rows.
func (d *Dash) draw(s *draw.Screen, k *Look, cols, rows int) {
	l := lookOn(s, k)
	k = &l
	if rows < 3 || cols < 8 {
		s.Text(0, 0, "a larger window, please", k.Theme.Text)
		return
	}
	// the header: the title, the dot, the sparkline and its last value, the note
	was := header(s, k, cols)
	bold := k.Theme.Text
	bold.Attr |= draw.Bold
	x := textCut(s, k, 1, 0, cols-2, d.Title, bold)
	x = dot(s, k, x+2, 0, d.State)
	x = textCut(s, k, x+1, 0, cols-x-1, d.Word, k.Theme.Text)
	if d.Spark.Len() > 0 && x+20 < cols {
		x = d.Spark.draw(s, k, x+2, 0, min(d.Spark.Len(), 24), k.Theme.Soft)
		if d.Value != "" {
			x = textCut(s, k, x+1, 0, cols-x-1, d.Value, k.Theme.Text)
		}
	}
	if d.Note != "" {
		textCut(s, k, x+2, 0, cols-x-2, d.Note, k.Theme.Word(k.Theme.Muted))
	}
	s.Leave(was)
	d.bodyH = rows - 2
	if d.help {
		helpBox(s, k, 1, cols, rows-2, dashKeyList)
	} else {
		d.clamp()
		d.body(s, k, 1, cols, rows-2)
	}
	// the footer: where the body is, the hints
	fx := 0
	if n := d.lines(); n > d.bodyH {
		var b [48]byte
		t := strconv.AppendInt(append(b[:0], "lines "...), int64(d.top+1), 10)
		t = strconv.AppendInt(append(t, '-'), int64(min(d.top+d.bodyH, n)), 10)
		t = strconv.AppendInt(append(t, " of "...), int64(n), 10)
		if len(t) <= cols { // whole or not at all
			fx = s.TextBytes(0, rows-1, t, k.Theme.Word(k.Theme.Muted))
		}
	}
	if !d.told {
		footHints(s, k, fx, rows-1, cols, dashHints)
	}
}

// body draws the body's lines from d.top on, h rows from row y0.
func (d *Dash) body(s *draw.Screen, k *Look, y0, cols, h int) {
	line, y := 0, y0
	for i := 0; i < d.n && y < y0+h; i++ {
		if d.gap[i] {
			if line >= d.top {
				y++
			}
			line++
		}
		t := &d.tabs[i]
		tl := t.Lines()
		if line+tl <= d.top {
			line += tl
			continue
		}
		from := max(d.top-line, 0)
		y += t.draw(s, k, 0, y, cols, from, y0+h-y)
		line += tl
	}
	if d.more > 0 && y < y0+h && line >= d.top {
		var b [64]byte
		t := strconv.AppendInt(append(append(b[:0], k.Glyphs.More...), ' '), int64(d.more), 10)
		t = append(t, " more the screen does not keep"...)
		s.TextBytes(0, y, t, k.Theme.Word(k.Theme.Muted))
	}
}
