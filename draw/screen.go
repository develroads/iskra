package draw

import (
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/develroads/iskra/internal/unseen"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Screen is the grid of cells and its renderer: the application draws a frame into the back
// grid; Render compares each row's touched range with the front grid (what the terminal shows) and writes only the
// cells that changed, with the cheapest cursor move and only the SGR parameters that changed, in one write (more only
// when a frame outgrows the output buffer), inside synchronized output (mode 2026) when the terminal has it. A frame
// where nothing changed writes nothing. The grids, the row ranges, the cluster pool and the output buffer are carved
// at NewScreen for the largest size the screen will take and reused: a frame allocates nothing.
//
// A screen addresses the whole window (full: the cursor by absolute moves too) or a region of lines at the end of
// the output (inline: relative moves only, the lines made by new lines; Region drives it).
type Screen struct {
	cols, rows   int // the size drawn now
	stride, maxR int // the capacity: columns a row, rows
	front, back  []Cell
	tlo, thi     []int32 // each row's touched range [lo, hi) in back since the last render
	dirty        []bool  // a row whose terminal content is unknown: erased first, then drawn whole
	x0, x1       int     // the clip's columns [x0, x1) and rows [y0, y1): what Text and Fill may draw in
	y0, y1       int
	ox, oy       int   // where (0, 0) of Text, Fill and Clip is (Enter)
	under        Style // the colours of what is drawn without its own (Under)
	pool         *pool
	out          []byte  // the output buffer (fixed capacity)
	chg          []int32 // a render's changed cells (fixed capacity: every cell)

	cx, cy int   // the terminal's cursor, as the last bytes left it (cx -1: the column unknown)
	cur    Style // the terminal's SGR state

	caret  bool // the frame has the terminal's cursor at (tx, ty), shown (Caret)
	tx, ty int
	lit    bool // the terminal shows it now

	inline  bool
	fenced  bool // a full screen's (Full): written only while no stop began since its frame was laid out
	resumes int  // the terminal's stops (term.Resumes) this region's positions are of
	shown   int  // inline: the region's lines on the terminal now (the cursor parked on the first, or at the caret)
	flushed int  // bytes a render wrote out before its end (spill)

	// Sync wraps a frame in synchronized output (mode 2026: the probe's Caps.Sync).
	Sync bool
	// Color false drops every colour as it is drawn (NO_COLOR, or term's Mode.Color).
	Color bool
	// Rows repaints each changed row whole (every cell from its first column to its blank end, then the rest of the
	// line erased), never a run of cells addressed inside a row: the fallback where positioned writes may be reordered (ConPTY: term's Mode.Rows, on by
	// default on Windows). An unchanged row, and so an unchanged frame, still writes nothing.
	Rows  bool
	stats Stats
}

// Stats are a screen's counters since it was made.
type Stats struct {
	Frames   int // renders that wrote something
	Idle     int // renders that wrote nothing (nothing changed)
	compared int // cells compared
	emitted  int // cells written
	Bytes    int // bytes written
}

const reserve = 320 // the most one cell's move, SGR, glyph and erase take: the buffer is written out before it fills

// NewScreen carves a screen for at most maxCols by maxRows, drawn now at that size.
func NewScreen(maxCols, maxRows int) *Screen {
	maxCols, maxRows = max(maxCols, 1), max(maxRows, 1)
	n := maxCols * maxRows
	cells := make([]Cell, 2*n)
	s := &Screen{stride: maxCols, maxR: maxRows, front: cells[:n:n], back: cells[n:], pool: new(pool),
		tlo: make([]int32, maxRows), thi: make([]int32, maxRows), dirty: make([]bool, maxRows),
		out: make([]byte, 0, 32<<10), chg: make([]int32, 0, n), cx: -1, Color: true}
	s.cols, s.rows = maxCols, maxRows
	s.x1, s.y1 = maxCols, maxRows
	for i := range s.back {
		s.back[i] = blank
	}
	s.Invalidate()
	return s
}

// Size is the size drawn now.
func (s *Screen) Size() (cols, rows int) { return s.cols, s.rows }

// Resize sets the size drawn, within the capacity (clipped to it). A change of width blanks the back grid and makes
// every row unknown (the application draws the frame again, as it does each frame); rows added come blank.
func (s *Screen) Resize(cols, rows int) {
	cols, rows = min(max(cols, 1), s.stride), min(max(rows, 0), s.maxR)
	if cols != s.cols {
		s.cols = cols
		for y := 0; y < s.maxR; y++ {
			row := s.back[y*s.stride : (y+1)*s.stride]
			for x := range row {
				row[x] = blank
			}
			s.dirty[y] = true
			s.tlo[y], s.thi[y] = 0, int32(s.stride)
		}
		s.cx = -1
	}
	for y := s.rows; y < rows; y++ {
		row := s.back[y*s.stride : y*s.stride+s.cols]
		for x := range row {
			row[x] = blank
		}
		s.dirty[y] = true
		s.tlo[y], s.thi[y] = 0, int32(s.cols)
	}
	s.rows = rows
	s.whole()
}

func (s *Screen) whole() {
	s.x0, s.y0, s.x1, s.y1, s.ox, s.oy, s.under = 0, 0, s.cols, s.rows, 0, 0, Style{}
}

// Rect is the whole screen.
func (s *Screen) Rect() layout.Rect { return layout.Rect{W: s.cols, H: s.rows} }

// Clip narrows what may be drawn to the part of r within the clip there is, and returns that one, for SetClip to put
// back: was := s.Clip(r); ...; s.SetClip(was). Text and Fill keep their coordinates; what of theirs
// lies outside is not drawn. A wide cluster that the clip's edge would cut in two is a space inside it. One thing
// reaches outside: drawing over half of a wide cell blanks its other half, which no terminal can show alone.
func (s *Screen) Clip(r layout.Rect) (was layout.Rect) {
	was = layout.Rect{X: s.x0 - s.ox, Y: s.y0 - s.oy, W: s.x1 - s.x0, H: s.y1 - s.y0}
	s.SetClip(r.Intersect(was))
	return was
}

// Place is what Leave goes back to.
type Place struct {
	clip   layout.Rect
	ox, oy int
	under  Style
}

// Enter makes r the screen for what is drawn until Leave: (0, 0) is its corner, and nothing lands outside it nor
// outside the clip there was. A widget so draws the same wherever it stands. Clear and Resize leave every place; Size, Rect and ClearRow are
// the whole screen's in any.
//
//	was := s.Enter(r)
//	...
//	s.Leave(was)
func (s *Screen) Enter(r layout.Rect) (was Place) {
	was = Place{ox: s.ox, oy: s.oy, under: s.under}
	was.clip = s.Clip(r)
	s.ox, s.oy = s.ox+r.X, s.oy+r.Y
	return was
}

// Under gives st's colours to what is drawn without its own until Leave: a panel's surface, seen between its words.
func (s *Screen) Under(st Style) { s.under = Style{Fg: st.Fg, Bg: st.Bg} }

// own is st as it is drawn: over the colours there are under it, or without any.
func (s *Screen) own(st Style) Style {
	if !s.Color {
		return st.NoColor()
	}
	if st.Fg == 0 {
		st.Fg = s.under.Fg
	}
	if st.Bg == 0 {
		st.Bg = s.under.Bg
	}
	return st
}

// Leave ends what Enter began.
func (s *Screen) Leave(was Place) {
	s.ox, s.oy, s.under = was.ox, was.oy, was.under
	s.SetClip(was.clip)
}

// SetClip makes r, within the screen, the clip. Clear and Resize make it the whole screen again.
func (s *Screen) SetClip(r layout.Rect) {
	r.X, r.Y = r.X+s.ox, r.Y+s.oy
	r = r.Intersect(s.Rect())
	s.x0, s.y0, s.x1, s.y1 = r.X, r.Y, r.X+r.W, r.Y+r.H
}

// Invalidate makes the next render draw every row whole (the terminal's content unknown: a resize, a stop).
func (s *Screen) Invalidate() {
	for y := 0; y < s.maxR; y++ {
		s.dirty[y] = true
		s.tlo[y], s.thi[y] = 0, int32(s.stride)
	}
	s.cx, s.cur = -1, Style{}
	if !s.inline {
		s.cy = -1
	}
}

// Clear blanks the back grid (the application then draws the whole frame). A cluster pool three quarters full is
// emptied here, nothing on the back grid then holding a cluster of it, and the next frame repainted whole (the
// front grid's cells still name the old entries): a long session's many distinct clusters never run it out.
func (s *Screen) Clear() {
	if s.pool.n >= poolN*3/4 {
		s.pool.reset()
		s.Invalidate()
	}
	s.whole()
	s.caret = false
	for y := 0; y < s.rows; y++ {
		s.ClearRow(y)
	}
}

// Caret puts the terminal's own cursor at (x, y) once the frame is drawn, and shows it: where typed text goes, so that
// an input method's window opens there. A frame that does not ask (Clear forgets it), or asks outside the clip, has
// the cursor hidden.
func (s *Screen) Caret(x, y int) {
	x, y = x+s.ox, y+s.oy
	s.caret = x >= s.x0 && x < s.x1 && y >= s.y0 && y < s.y1
	s.tx, s.ty = x, y
}

// Cursor is where the frame has the terminal's cursor; ok false: hidden.
func (s *Screen) Cursor() (x, y int, ok bool) { return s.tx, s.ty, s.caret }

// hide hides the cursor where it is shown: it is not seen running about while a frame is written.
func (s *Screen) hide(b []byte) []byte {
	if s.lit {
		b = append(b, "\x1b[?25l"...)
		s.lit = false
	}
	return b
}

// ClearRow blanks row y, whole, whatever the clip.
func (s *Screen) ClearRow(y int) {
	if y < 0 || y >= s.rows {
		return
	}
	row := s.back[y*s.stride : y*s.stride+s.cols]
	for x := range row {
		row[x] = blank
	}
	s.touch(y, 0, s.cols)
}

//iskra:hot
func (s *Screen) touch(y, lo, hi int) {
	if int32(lo) < s.tlo[y] {
		s.tlo[y] = int32(lo)
	}
	if int32(hi) > s.thi[y] {
		s.thi[y] = int32(hi)
	}
}

// Text draws t at (x, y) in st, cluster by cluster, clipped at the row's end (or the Clip's), and returns the column after it. A
// wide cluster that would cross the end is a space. Text from outside is safe here: a control (C0, DEL, C1, a
// bidirectional override, CR, LF) is drawn as '?', an invalid byte as U+FFFD, a cluster with no base (a lone
// combining mark) not at all, a cluster that hides a character nobody sees as '?' in its cells; no byte of t reaches the terminal but a printable cluster's.
//
//iskra:hot
func (s *Screen) Text(x, y int, t string, st Style) int {
	return s.text(x+s.ox, y+s.oy, t, st) - s.ox
}

// text is Text in the grid's own coordinates.
func (s *Screen) text(x, y int, t string, st Style) int {
	if y < s.y0 || y >= s.y1 || x >= s.x1 {
		return x
	}
	st = s.own(st)
	row := s.back[y*s.stride : y*s.stride+s.cols]
	x0, x1 := s.x0, min(s.x1, len(row))
	lo := max(x, x0)
	for i := 0; i < len(t) && x < x1; {
		c := t[i]
		if c-0x20 < 0x5f && (i+1 == len(t) || t[i+1] < utf8.RuneSelf) { // printable ASCII, alone
			if x >= x0 {
				if cell := (Cell{t: [4]byte{c}, n: 1, w: 1, attr: st.Attr, fg: st.Fg, bg: st.Bg}); row[x].w == 1 {
					row[x] = cell
				} else {
					s.put(row, x, cell)
				}
			}
			x++
			i++
			continue
		}
		n, w, unc := Next(t[i:])
		cl := t[i : i+n]
		i += n
		var cell Cell
		switch {
		case w == 0 && (c < 0x20 || c == 0x7f || isControl(t, i-n)):
			cell = Cell{t: [4]byte{'?'}, n: 1, w: 1}
		case w == 0:
			continue
		case n == 1 && c >= utf8.RuneSelf: // an invalid byte
			cell = Cell{t: [4]byte{0xef, 0xbf, 0xbd}, n: 3, w: 1}
		case x < x0 || x+w > x1: // outside the clip, or cut in two by its edge: a space for the half inside
			if at := max(x, x0); at < min(x+w, x1) {
				s.put(row, at, styled(blank, st))
			}
			x = min(x+w, x1)
			continue
		case n > 2 && (n > 3 || c < 0xe4 || c > 0xed) && unseen.In(t, i-n, i): // as wide as it would be; an ideograph or a syllable alone hides nothing
			x = s.instead(row, x, w, Cell{t: [4]byte{'?'}, n: 1, w: 1}, st)
			continue
		default:
			cell = Cell{n: uint8(n), w: uint8(w)}
			if n <= 4 {
				copy(cell.t[:], cl)
			} else if k, ok := s.pool.intern(cl); ok {
				cell.n = pooled
				cell.t = [4]byte{byte(k), byte(k >> 8)}
			} else { // the pool is full: a replacement character (and a space for a wide cluster's second cell)
				x = s.instead(row, x, w, Cell{t: [4]byte{0xef, 0xbf, 0xbd}, n: 3, w: 1}, st)
				continue
			}
			if unc {
				cell.f = fUncertain
			}
		}
		cell = styled(cell, st)
		if x >= x0 {
			s.put(row, x, cell)
		}
		x += int(cell.w)
	}
	if x > lo { // and the cells beside: a wide cell's other half put() blanked
		s.touch(y, max(lo-1, 0), min(x+1, s.cols))
	}
	return x
}

// TextBytes is Text of b.
func (s *Screen) TextBytes(x, y int, b []byte, st Style) int {
	return s.Text(x, y, unsafe.String(unsafe.SliceData(b), len(b)), st)
}

// Fill draws the cluster g n times from (x, y) and returns the column after (g read once: a bar's cells).
func (s *Screen) Fill(x, y, n int, g string, st Style) int {
	return s.fill(x+s.ox, y+s.oy, n, g, st) - s.ox
}

func (s *Screen) fill(x, y, n int, g string, st Style) int {
	if n <= 0 || y < s.y0 || y >= s.y1 || x >= s.x1 {
		return x
	}
	if len(g) == 0 {
		return x
	}
	k, w, unc := Next(g)
	if k != len(g) || w != 1 || k > 4 || unc { // not one plain cluster of one cell: drawn as text
		for ; n > 0 && x < s.x1; n-- {
			x = s.text(x, y, g, st)
		}
		return x
	}
	st = s.own(st)
	c := Cell{n: uint8(k), w: 1, attr: st.Attr, fg: st.Fg, bg: st.Bg}
	copy(c.t[:], g)
	row := s.back[y*s.stride : y*s.stride+s.cols]
	if x < s.x0 { // what lies before the clip
		k := min(s.x0-x, n)
		x, n = x+k, n-k
	}
	lo := x
	if x1 := min(s.x1, len(row), x+n); x < x1 { // a wide cell can be cut in two at the ends alone
		s.put(row, x, c)
		s.put(row, x1-1, c)
		in := row[x:x1]
		for k := 1; k < len(in); k *= 2 {
			copy(in[k:], in[:k])
		}
		x = x1
	}
	if x > lo {
		s.touch(y, max(lo-1, 0), min(x+1, s.cols))
	}
	return x
}

// FillRect fills r with g, one cluster (Fill, row by row).
func (s *Screen) FillRect(r layout.Rect, g string, st Style) {
	v := r.Intersect(layout.Rect{X: r.X, Y: s.y0 - s.oy, W: r.W, H: s.y1 - s.y0})
	for y := v.Y; y < v.Y+v.H; y++ {
		s.Fill(r.X, y, r.W, g, st)
	}
}

// seen is what of r is in the clip, in cells of the whole screen.
//
//go:noinline
func (s *Screen) seen(r layout.Rect) layout.Rect {
	r.X, r.Y = r.X+s.ox, r.Y+s.oy
	return r.Intersect(layout.Rect{X: s.x0, Y: s.y0, W: s.x1 - s.x0, H: s.y1 - s.y0})
}

// FillOver fills r with g, one cluster of one cell, over the background each cell has: half a row of another colour, a hairline. It is
// background too, which Restyle leaves as it is.
func (s *Screen) FillOver(r layout.Rect, g string, st Style) {
	r = s.seen(r)
	if k, w, unc := Next(g); r.Empty() || k == 0 || k != len(g) || w != 1 || k > 4 || unc {
		return
	}
	if !s.Color {
		st = st.NoColor()
	}
	c := Cell{n: uint8(len(g)), w: 1, attr: st.Attr, fg: st.Fg, f: fGround}
	copy(c.t[:], g)
	for y := r.Y; y < r.Y+r.H; y++ {
		row := s.back[y*s.stride:][:s.cols]
		for x := r.X; x < r.X+r.W; x++ {
			c.bg = row[x].bg
			s.put(row, x, c)
		}
		s.touch(y, max(r.X-1, 0), min(r.X+r.W+1, s.cols))
	}
}

// Whole blanks, outside r, the rest of each word that the edge of r cuts, for a panel over r. A wide character on the edge goes whole.
func (s *Screen) Whole(r layout.Rect) {
	r = s.seen(r)
	if r.Empty() {
		return
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		row := s.back[y*s.stride:][:s.cols]
		a, b, on := r.X, r.X+r.W, row[r.X+r.W-1].word()
		if row[a].word() {
			for a > 0 && row[a-1].word() {
				a--
				row[a].clear()
			}
		}
		if row[r.X].w == 0 { // the left half went, or stood at the clip's edge
			row[r.X].clear()
		}
		if on {
			if row[b-1].w == 2 { // its right half goes
				row[b-1].clear()
			}
			for b < len(row) && row[b].word() {
				row[b].clear()
				b++
			}
		}
		s.touch(y, a, b)
	}
}

// clear leaves c its background alone.
func (c *Cell) clear() { *c = Cell{t: blank.t, n: 1, w: 1, bg: c.bg} }

// word is whether c has a part of a word: neither a space nor a line.
func (c *Cell) word() bool {
	return c.w != 1 || c.t[0] != ' ' && c.f&fGround == 0 && !box(string(c.t[:3]))
}

// Restyle gives what stands in r another style and leaves its text, and its background where st has none: what is under a dialog, stepping back.
func (s *Screen) Restyle(r layout.Rect, st Style) {
	r = s.seen(r)
	if r.Empty() {
		return
	}
	st = s.own(st)
	for y := r.Y; y < r.Y+r.H; y++ {
		row := s.back[y*s.stride+r.X:][:r.W]
		for x := range row {
			c := &row[x]
			if c.f&fGround != 0 {
				continue
			}
			if c.attr, c.fg = st.Attr, st.Fg; st.Bg != 0 {
				c.bg = st.Bg
			}
		}
		s.touch(y, r.X, r.X+r.W)
	}
}

// isControl: the cluster at s[i] begins with a C1 control, a bidirectional override or isolate, another format control the
// grapheme rules break around, or a character that nobody sees (drawn as '?': nothing of it reaches the terminal). One of these that is needed, a break between
// Khmer words or a mark of direction, takes no cell, and is not drawn at all.
func isControl(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return !unseen.Plain(r) && !unseen.Dropped(s, i, r) && !unseen.Kept(s, i, r)
}

// instead puts c for a cluster of w cells, a space in its second, and returns the column after it.
func (s *Screen) instead(row []Cell, x, w int, c Cell, st Style) int {
	s.put(row, x, styled(c, st))
	if w == 2 {
		s.put(row, x+1, styled(blank, st))
	}
	return x + w
}

// put sets row[x] (x in range), keeping wide cells whole: a half overwritten blanks the other half.
//
//iskra:hot
func (s *Screen) put(row []Cell, x int, c Cell) {
	if old := row[x]; old.w == 0 && x > 0 { // the right half of a wide cell: its left half goes
		row[x-1] = styled(blank, Style{Fg: row[x-1].fg, Bg: row[x-1].bg})
	} else if old.w == 2 && x+1 < len(row) {
		row[x+1] = styled(blank, Style{Fg: old.fg, Bg: old.bg})
	}
	row[x] = c
	if c.w == 2 {
		if x+2 < len(row) && row[x+1].w == 2 {
			row[x+2] = styled(blank, Style{Fg: row[x+1].fg, Bg: row[x+1].bg})
		}
		row[x+1] = Cell{w: 0, n: 0, attr: c.attr, fg: c.fg, bg: c.bg}
	}
}

// Render writes the frame's changes to t (Out, through t.Write: a signal's restore never lands inside a write) and
// makes them the front. It returns the bytes written.
func (s *Screen) Render(t *term.Term) int {
	b := s.render(s.out[:0], t)
	n := len(b)
	if n > 0 {
		s.write(t, b)
	}
	s.out = b[:0]
	return n + s.flushed
}

// write writes b to t: a region's screen (in place) only while no stop began since the region's frame was laid out
// (term.WriteIn), and so a full screen's (Full: a stop leaves the alternate screen); a bare screen's always.
func (s *Screen) write(t *term.Term, b []byte) {
	if s.inline || s.fenced {
		t.WriteIn(b, s.resumes, s.below(), s.cols)
		return
	}
	t.Write(b)
}

// AppendRender is Render into dst, for tests and for a caller that writes itself.
func (s *Screen) AppendRender(dst []byte) []byte { return s.render(dst, nil) }

// emit writes b out when it nears its capacity (Render's buffer is fixed; AppendRender's grows).
func (s *Screen) spill(b []byte, t *term.Term) []byte {
	if t != nil && cap(b)-len(b) < reserve {
		s.write(t, b)
		s.flushed += len(b)
		return b[:0]
	}
	return b
}

// changed says whether row y's cells in [lo, hi) differ between the back grid and the front (Rows' test).
//
//iskra:hot
func (s *Screen) changed(y, lo, hi int) bool {
	base := y * s.stride
	back := s.back[base+lo : base+hi]
	front := s.front[base+lo : base+hi]
	for x := range back {
		s.stats.compared++
		if !eq(&back[x], &front[x]) {
			return true
		}
	}
	return false
}

// row writes row y whole (Rows): from its first column every cell up to its blank end, blanks as spaces, then one
// erase of the rest of the line where the terminal may show something there (the front grid says so, or the row is
// unknown: dirty); the row is never blank on the terminal between the two, and no cursor move is made inside it
// (only after an uncertain width is the cursor re-addressed).
//
//iskra:hot
func (s *Screen) row(b []byte, y int, t *term.Term, unknown bool) []byte {
	base := y * s.stride
	back := s.back[base : base+s.cols]
	front := s.front[base : base+s.cols]
	end := len(back)
	for end > 0 && back[end-1].blankDefault() {
		end--
	}
	b = s.move(b, 0, y)
	for x := 0; x < end; x++ {
		c := &back[x]
		front[x] = *c
		if c.w == 0 { // a right half: written with its left half
			continue
		}
		if c.w == 2 && x+1 < len(front) {
			front[x+1] = back[x+1]
		}
		b = s.emit(b, base+x, t)
	}
	// the terminal still shows something past the blank end: known from the front grid, or unknown (the row dirty:
	// a resize the terminal reflowed, a return from a stop) and so erased
	stale := unknown && end < len(front)
	for k := end; k < len(front) && !stale; k++ {
		if front[k] != blank {
			stale = true
			break
		}
	}
	if stale {
		b = s.move(b, end, y)
		b = s.sgr(b, Style{})
		b = append(b, "\x1b[K"...)
		for k := end; k < len(front); k++ {
			front[k] = blank
		}
	}
	return s.spill(b, t)
}

//iskra:hot
func (s *Screen) render(b []byte, t *term.Term) []byte {
	s.flushed = 0
	start := len(b)
	if s.Sync {
		b = append(b, "\x1b[?2026h"...)
	}
	lit := s.lit
	b = s.hide(b)
	mark := len(b)
	if s.inline {
		b = s.reshape(b)
	}
	if !s.inline && s.cy < 0 { // the cursor's place unknown: the first move is absolute
		s.cx = -1
	}
	// the diff: each touched row's changed cells, kept in order (their index in the grid); a blank end of a row
	// becomes one erase at once
	chg := s.chg[:0]
	for y := 0; y < s.rows; y++ {
		lo, hi := int(s.tlo[y]), min(int(s.thi[y]), s.cols)
		s.tlo[y], s.thi[y] = int32(s.stride), 0
		if s.Rows && (s.dirty[y] || lo < hi && s.changed(y, lo, hi)) {
			b = s.row(b, y, t, s.dirty[y])
			s.dirty[y] = false
			continue
		}
		if s.dirty[y] {
			s.dirty[y] = false
			b = s.move(b, 0, y)
			b = s.sgr(b, Style{})
			b = append(b, "\x1b[2K"...)
			front := s.front[y*s.stride : (y+1)*s.stride]
			for x := range front {
				front[x] = blank
			}
			lo, hi = 0, s.cols
		}
		if lo >= hi {
			continue
		}
		base := y * s.stride
		back := s.back[base : base+s.cols]
		front := s.front[base : base+s.cols]
		tail := -1 // the first column of the row's blank end (found when a changed blank is met)
		force := false
		for x := lo; x < hi; x++ {
			c := back[x]
			s.stats.compared++
			if eq(&back[x], &front[x]) && !force {
				continue
			}
			if tail < 0 && c.blankDefault() {
				tail = len(back)
				for tail > x && back[tail-1].blankDefault() {
					tail--
				}
			}
			if x >= tail && tail >= 0 && c.blankDefault() && !force { // the rest of the row blank: one erase
				same := true
				for k := x; k < len(back); k++ {
					if front[k] != blank {
						same = false
						break
					}
				}
				if !same {
					b = s.move(b, x, y)
					b = s.sgr(b, Style{})
					b = append(b, "\x1b[K"...)
					for k := x; k < len(back); k++ {
						front[k] = blank
					}
				}
				break
			}
			front[x] = c
			if c.w == 0 { // a right half: its left half is written (it changed with it)
				continue
			}
			if c.w == 2 && x+1 < len(front) {
				front[x+1] = back[x+1]
			}
			k := int32(base + x)
			if c.f&fUncertain != 0 || force {
				k |= late
			}
			chg = append(chg, k)
			// after a cluster terminals disagree on, the next cell is written too (it may have been drawn over)
			force = c.f&fUncertain != 0
			if force && hi <= x+int(c.w) {
				hi = min(x+int(c.w)+1, s.cols)
			}
			if force {
				x += int(c.w) - 1
			}
		}
	}
	// the writes, a style at a time (a colour said once for every cell of it, in the grid's order), the cells
	// near an uncertain width last, in order
	for i := 0; i < len(chg); i++ {
		if chg[i] < 0 || chg[i]&late != 0 {
			continue
		}
		k := chg[i]
		c0 := s.back[k]
		for j := i; j < len(chg); j++ {
			k2 := chg[j]
			if k2 < 0 || k2&late != 0 {
				continue
			}
			c := &s.back[k2]
			if c.attr != c0.attr || c.fg != c0.fg || c.bg != c0.bg {
				continue
			}
			b = s.emit(b, int(k2), t)
			chg[j] = -1
		}
	}
	for i := range chg {
		if chg[i] < 0 || chg[i]&late == 0 {
			continue
		}
		b = s.emit(b, int(chg[i]&^late), t)
	}
	s.chg = chg[:0]
	caret := s.caret && s.tx < s.cols && s.ty < s.rows // a frame cut since it was drawn may have lost it
	if caret {
		b = s.move(b, s.tx, s.ty)
	} else if s.inline && s.shown > 0 {
		b = s.move(b, 0, 0) // the first row: wherever a resize rewraps the others to, the region begins at the cursor
	}
	b = s.sgr(b, Style{})
	if len(b) == mark && s.flushed == 0 && caret == lit { // nothing changed: nothing written, not even the brackets
		s.stats.Idle++
		s.lit = lit
		return b[:start]
	}
	if caret {
		b = append(b, "\x1b[?25h"...)
		s.lit = true
	}
	if s.Sync {
		b = append(b, "\x1b[?2026l"...)
	}
	s.stats.Frames++
	s.stats.Bytes += len(b) - start + s.flushed
	return b
}

// below is the region's rows below the cursor (inline), as the bytes laid out so far leave it.
func (s *Screen) below() int {
	if !s.inline {
		return 0
	}
	return max(s.shown-s.cy, 0)
}

// up goes to the region's first row from the caret's by the rows between: what is right whatever a resize did to them.
func (s *Screen) up(b []byte) []byte {
	if s.cy > 0 {
		b = csi(b, s.cy, 'A')
	}
	s.cy = 0
	return b
}

// eraseDown erases from the start of the cursor's row to the window's end; the cursor stays on the row, its column 0
// or 1. Never ED at column 0: on the window's first row tmux takes that for a clear and keeps a copy in its history.
func eraseDown(b []byte) []byte { return append(b, "\r\x1b[K\x1b[C\x1b[J\r"...) }

// reshape (inline) makes the region's lines on the terminal as many as the rows drawn: new lines below its last
// (the terminal scrolls them in), or the lines past the rows erased. With none shown the cursor is on the region's
// first line (its column unknown).
func (s *Screen) reshape(b []byte) []byte {
	if s.shown == 0 {
		if s.rows == 0 {
			return b
		}
		s.shown, s.cy, s.cx = 1, 0, -1
		s.dirty[0] = true
	}
	switch {
	case s.rows > s.shown:
		b = s.move(b, 0, s.shown-1)
		b = s.sgr(b, Style{})
		for k := s.shown; k < s.rows; k++ {
			b = append(b, '\n')
			s.dirty[k] = true
		}
		s.shown, s.cy, s.cx = s.rows, s.rows-1, -1 // a new line returns the carriage only where the output maps it
	case s.rows < s.shown:
		b = s.move(b, 0, s.rows)
		b = s.sgr(b, Style{})
		if s.rows == 0 {
			b = eraseDown(b)
			s.cx = -1
		} else {
			b = append(b, "\x1b[J"...)
		}
		s.shown = s.rows
	}
	return b
}

// eq compares two cells as two words.
func eq(a, b *Cell) bool {
	p, q := (*[2]uint64)(unsafe.Pointer(a)), (*[2]uint64)(unsafe.Pointer(b))
	return p[0] == q[0] && p[1] == q[1]
}

// late marks a changed cell written after the others (beside an uncertain width).
const late = 1 << 30

// emit writes the cell at grid index k.
//
//iskra:hot
func (s *Screen) emit(b []byte, k int, t *term.Term) []byte {
	c := &s.back[k]
	x, y := k%s.stride, k/s.stride
	b = s.move(b, x, y)
	b = s.sgr(b, Style{Fg: c.fg, Bg: c.bg, Attr: c.attr})
	b = s.glyph(b, c)
	s.stats.emitted++
	s.cx += int(c.w)
	if c.f&fUncertain != 0 { // the terminal may have drawn it wider or narrower: the next move is absolute
		s.cx = -1
	}
	if s.cx >= s.cols && !s.inline { // a full screen's last column: the terminal's cursor waits on it, a wrap pending
		s.cx = -1
	}
	return s.spill(b, t)
}

// glyph appends c's cluster.
//
//iskra:hot
func (s *Screen) glyph(b []byte, c *Cell) []byte {
	if c.n == pooled {
		k := int(c.t[0]) | int(c.t[1])<<8
		return append(b, s.pool.b[k][:s.pool.l[k]]...)
	}
	return append(b, c.t[:c.n]...)
}

// move puts the terminal's cursor at (x, y): relative moves inline; in full, an absolute one where it is shorter.
//
//iskra:hot
func (s *Screen) move(b []byte, x, y int) []byte {
	if s.cy == y && s.cx == x {
		return b
	}
	// the relative way: up or down, then along the row
	rel := 0
	dy := y - s.cy
	if dy != 0 {
		rel = 3 + digits(abs(dy))
		if abs(dy) == 1 {
			rel = 3
		}
	}
	hx, hcost := s.horiz(x, y)
	rel += hcost
	if !s.inline && (s.cy < 0 || 4+digits(y+1)+digits(x+1) < rel) {
		b = append(b, 0x1b, '[')
		b = strconv.AppendInt(b, int64(y+1), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(x+1), 10)
		b = append(b, 'H')
		s.cx, s.cy = x, y
		return b
	}
	if dy < 0 {
		b = csi(b, -dy, 'A')
	} else if dy > 0 && s.inline {
		// IND, not CUD: a window made shorter since may have dropped the rows below, and CUD would stop at its bottom,
		// the way back up then ending above the region; a line feed scrolls there, and the count stays true
		for range dy {
			b = append(b, 0x1b, 'D')
		}
	} else if dy > 0 {
		b = csi(b, dy, 'B')
	}
	s.cy = y
	return s.along(b, x, y, hx)
}

// The ways along a row (horiz's answer).
const (
	hNone = iota
	hCR
	hCRRight
	hCHA
	hRight
	hLeft
	hRewrite
)

// horiz is the cheapest way along row y from the cursor's column to x, and its bytes.
//
//iskra:hot
func (s *Screen) horiz(x, y int) (int, int) {
	cx := s.cx
	if cx == x && cx >= 0 {
		return hNone, 0
	}
	if x == 0 {
		return hCR, 1
	}
	best, cost := hCHA, 3+digits(x+1)
	if cx < 0 {
		if c := 1 + 3 + digits(x); x > 1 && c < cost || x == 1 && 4 < cost {
			best, cost = hCRRight, c
		}
		return best, cost
	}
	if dx := x - cx; dx > 0 {
		if c := 3 + digits(dx); c < cost || dx == 1 && 3 < cost {
			best, cost = hRight, c
			if dx == 1 {
				cost = 3
			}
		}
		// the cells between written again, when they are on the terminal already in the current style
		if dx <= 6 && y < s.rows {
			back := s.back[y*s.stride : y*s.stride+s.cols]
			front := s.front[y*s.stride : y*s.stride+s.cols]
			ok, n := true, 0
			for k := cx; k < x && ok; k++ {
				c := back[k]
				ok = c == front[k] && c.n == 1 && c.w == 1 && c.f == 0 && c.attr == s.cur.Attr && c.fg == s.cur.Fg &&
					c.bg == s.cur.Bg
				n++
			}
			if ok && n < cost {
				best, cost = hRewrite, n
			}
		}
	} else if c := 3 + digits(-dx); c < cost {
		best, cost = hLeft, c
	}
	return best, cost
}

//iskra:hot
func (s *Screen) along(b []byte, x, y, how int) []byte {
	switch how {
	case hCR:
		b = append(b, '\r')
	case hCRRight:
		b = csi(append(b, '\r'), x, 'C')
	case hCHA:
		b = csi(b, x+1, 'G')
	case hRight:
		b = csi(b, x-s.cx, 'C')
	case hLeft:
		b = csi(b, s.cx-x, 'D')
	case hRewrite:
		row := s.back[y*s.stride:]
		for k := s.cx; k < x; k++ {
			b = append(b, row[k].t[0])
		}
	}
	s.cx = x
	return b
}

// csi appends ESC [ n f (n 1 left out).
func csi(b []byte, n int, f byte) []byte {
	b = append(b, 0x1b, '[')
	if n != 1 {
		b = strconv.AppendInt(b, int64(n), 10)
	}
	return append(b, f)
}

func digits(n int) int {
	d := 1
	for n >= 10 {
		n /= 10
		d++
	}
	return d
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// sgr changes the terminal's style to st with the fewest bytes: the parameters that changed, or a reset and st's.
//
//iskra:hot
func (s *Screen) sgr(b []byte, st Style) []byte {
	cur := s.cur
	if cur == st {
		return b
	}
	s.cur = st
	start := len(b)
	b = append(b, 0x1b, '[')
	p0 := len(b)
	off := cur.Attr &^ st.Attr
	add := st.Attr &^ cur.Attr
	if off&(Bold|Dim) != 0 {
		b = param(b, p0, 22)
		add |= st.Attr & (Bold | Dim)
	}
	for _, a := range attrOff {
		if off&a.a != 0 {
			b = param(b, p0, a.off)
		}
	}
	for _, a := range attrOn {
		if add&a.a != 0 {
			b = param(b, p0, a.on)
		}
	}
	if st.Fg != cur.Fg {
		b = color(b, p0, '3', st.Fg)
	}
	if st.Bg != cur.Bg {
		b = color(b, p0, '4', st.Bg)
	}
	// the reset's way: 0 then everything st has
	var r [80]byte
	rb := append(r[:0], 0x1b, '[')
	if st != (Style{}) {
		rb = append(rb, '0')
		for _, a := range attrOn {
			if st.Attr&a.a != 0 {
				rb = param(rb, 2, a.on)
			}
		}
		if st.Fg != 0 {
			rb = color(rb, 2, '3', st.Fg)
		}
		if st.Bg != 0 {
			rb = color(rb, 2, '4', st.Bg)
		}
	}
	rb = append(rb, 'm')
	if len(rb) < len(b)-start+1 {
		return append(b[:start], rb...)
	}
	return append(b, 'm')
}

var attrOn = [...]struct {
	a  Attr
	on int
}{{Bold, 1}, {Dim, 2}, {Italic, 3}, {Underline, 4}, {Reverse, 7}, {Strike, 9}}

var attrOff = [...]struct {
	a   Attr
	off int
}{{Italic, 23}, {Underline, 24}, {Reverse, 27}, {Strike, 29}}

// param appends ";n" (or "n" first after the CSI at p0).
func param(b []byte, p0, n int) []byte {
	if len(b) > p0 {
		b = append(b, ';')
	}
	return strconv.AppendInt(b, int64(n), 10)
}

// color appends a colour's parameters, base '3' (foreground) or '4' (background).
func color(b []byte, p0 int, base byte, c Color) []byte {
	if len(b) > p0 {
		b = append(b, ';')
	}
	switch {
	case c == 0:
		return append(b, base, '9')
	case c&colorPalette != 0:
		n := int(c & 255)
		switch {
		case n < 8:
			return append(b, base, byte('0'+n))
		case n < 16 && base == '3':
			return append(b, '9', byte('0'+n-8))
		case n < 16:
			return append(b, '1', '0', byte('0'+n-8))
		}
		b = append(b, base, '8', ';', '5', ';')
		return strconv.AppendInt(b, int64(n), 10)
	}
	b = append(b, base, '8', ';', '2', ';')
	b = strconv.AppendInt(b, int64(c>>16&255), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(c>>8&255), 10)
	b = append(b, ';')
	return strconv.AppendInt(b, int64(c&255), 10)
}

// pool interns the clusters longer than 4 bytes (emoji sequences, combining runs), shared by both grids: a cluster
// is one index, so cells still compare with ==. It is carved with the screen and never grows; Clear empties it when
// it is three quarters full; a frame drawn without Clear that finds it full draws a new long cluster as U+FFFD.
type pool struct {
	b   [poolN][poolMax]byte
	l   [poolN]uint8
	idx [2 * poolN]uint16 // open addressing: 0 empty, else the index + 1
	n   int
}

const (
	poolN   = 512
	poolMax = 32
)

func (p *pool) reset() {
	p.idx = [2 * poolN]uint16{}
	p.n = 0
}

func (p *pool) intern(s string) (int, bool) {
	if len(s) > poolMax {
		return 0, false
	}
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	m := uint32(len(p.idx) - 1)
	for k := h & m; ; k = (k + 1) & m {
		e := p.idx[k]
		if e == 0 {
			if p.n == poolN {
				return 0, false
			}
			i := p.n
			p.n++
			copy(p.b[i][:], s)
			p.l[i] = uint8(len(s))
			p.idx[k] = uint16(i + 1)
			return i, true
		}
		if string(p.b[e-1][:p.l[e-1]]) == s {
			return int(e - 1), true
		}
	}
}
