package ui

import (
	"math"
	"math/bits"
	"strconv"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/develroads/iskra/draw"
)

// State is a line's state; every state has a glyph and a word, never a colour alone.
type State uint8

const (
	Running State = iota
	Done
	Failed
	Waiting
)

// Unit is what a progress counts.
type Unit uint8

const (
	Bytes Unit = iota
	Count
)

// A spinner's clock: 80 ms a frame.
const (
	spinNS    = 80e6
	spinAfter = 150e6 // how long a step runs before its spinner turns
)

// label is a fixed room for a line's words (never grown: longer words are cut at a grapheme cluster's end).
type label struct {
	b   [120]byte
	n   int
	w   int  // its width, measured once
	cut bool // it ends in "…", which is drawn as the look's own mark
}

// set keeps s, cut at a cluster's end with "…" when longer than the room (never cut without saying so).
func (l *label) set(s string) {
	room := len(l.b)
	if len(s) > room {
		room -= len("…")
	}
	n := 0
	for n < len(s) {
		k, _, _ := draw.Next(s[n:])
		if n+k > room {
			break
		}
		n += k
	}
	l.n = copy(l.b[:], s[:n])
	if l.cut = n < len(s); l.cut {
		l.n += copy(l.b[l.n:], "…")
	}
	l.w = draw.SafeWidth(l.str())
}

func (l *label) str() string { return unsafe.String(&l.b[0], l.n) }

// draw draws the label at (x, y) in room cells, cut with the look's mark where it, or set, had to.
func (l *label) draw(s *draw.Screen, k *Look, x, y, room int, st draw.Style) int {
	t := l.str()
	if !l.cut && l.w <= room {
		return s.Text(x, y, t, st)
	}
	if room < 2 {
		return x
	}
	if l.cut {
		t = t[:l.n-len("…")]
	}
	n, _ := draw.SafeFit(t, room-1)
	return s.Text(s.Text(x, y, t[:n], st), y, k.Glyphs.More, st)
}

// spinner is a step that runs, then is done or failed: a spinner and its words while it runs, then a mark (✓, ✗)
// with its time. Its fields are set through the Multi that holds it (under its lock).
type spinner struct {
	text, note label
	state      State
	start, end int64 // unix ns
	indent     int
}

// Progress is a bar: an amount done of a total, its rate and ETA. Cur and Total are atomics: any goroutine may
// move them (a transfer's writer), and the board reads them as it draws.
type Progress struct {
	Total, Cur atomic.Int64
	text, note label
	unit       Unit
	state      State
	start, end int64
	indent     int
	// the rate's samples: (time, amount) every sampleNS at most, the last window's
	st   [24]sample
	head int
	nst  int
	fill Ease // the part of the bar that is drawn full, on its way to what is done
}

type sample struct{ t, v int64 }

const (
	sampleNS = 250e6
	windowNS = 5e9
	minNS    = 1e9
)

// sample keeps (now, cur) when the last one is sampleNS old.
func (p *Progress) sample(now, cur int64) {
	if p.nst > 0 && now-p.st[(p.head+len(p.st)-1)%len(p.st)].t < sampleNS {
		return
	}
	p.st[p.head] = sample{now, cur}
	p.head = (p.head + 1) % len(p.st)
	p.nst = min(p.nst+1, len(p.st))
}

// rate is the amount a second over the last window (the oldest sample within windowNS of now against now), and
// whether it is known (a second of samples at least).
func (p *Progress) rate(now, cur int64) (int64, bool) {
	var old sample
	found := false
	for k := 1; k <= p.nst; k++ {
		s := p.st[(p.head+len(p.st)-k)%len(p.st)]
		if now-s.t > windowNS {
			break
		}
		old, found = s, true
	}
	if !found || now-old.t < minNS {
		return 0, false
	}
	return perSecond(cur-old.v, now-old.t), true
}

// eta is the time left for rest at r a second, rounded up to the second (a day at most: past it a guess).
func eta(rest, r int64) int64 {
	q := rest / r
	if rest%r != 0 {
		q++
	}
	return min(q, 86400) * 1e9
}

// perSecond is n a second over d nanoseconds, without overflow (n·1e9 passes int64 at 9.2 GB), clamped at the
// largest int64; 0 for a negative n or d ≤ 0.
func perSecond(n, d int64) int64 {
	if n <= 0 || d <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(n), 1e9)
	if hi >= uint64(d) {
		return math.MaxInt64
	}
	q, _ := bits.Div64(hi, lo, uint64(d))
	return int64(min(q, math.MaxInt64))
}

// Multi is a board of lines drawn in place: spinners and progress bars, in the order added (steps, a bar a
// service, a bar a layer under it). Start draws it alone, as a Live; a Work shows it in a While, below questions. It has room for 64 lines; one more is not added (nil, -1).
type Multi struct {
	mu    sync.Mutex
	lines [maxLines]ref
	n     int
	sp    [maxLines]spinner
	nsp   int
	pr    [maxLines]Progress
	npr   int
	live  *Live
	look  Look
}

// SetLook sets how the board is drawn (LookFor's, usually); without it, in the terminal's 16 colours.
func (m *Multi) SetLook(l Look) {
	m.lock()
	defer m.unlock()
	m.look = l
	m.changed()
}

// maxLines is a board's room, as its documentation has it.
const maxLines = 64

type ref struct {
	bar bool
	i   int
}

// NewMulti is an empty board.
func NewMulti() *Multi {
	return &Multi{}
}

//go:noinline
func (m *Multi) lock()   { m.mu.Lock() }
func (m *Multi) unlock() { m.mu.Unlock() }

// changed asks the live region for a frame (when there is one).
func (m *Multi) changed() {
	if m.live != nil {
		m.live.Kick()
	}
}

// Spin adds a running step (indent: its depth, 0 a top line) and returns its id, -1 when the board is full.
func (m *Multi) Spin(text string, indent int, now int64) int {
	m.lock()
	defer m.unlock()
	if m.n == maxLines || m.nsp == maxLines {
		return -1
	}
	s := &m.sp[m.nsp]
	*s = spinner{state: Running, start: now, indent: indent}
	s.text.set(text)
	m.lines[m.n] = ref{false, m.nsp}
	m.n++
	m.nsp++
	m.changed()
	return m.nsp - 1
}

// End ends step id: Done or Failed, with a note after its time ("" none).
func (m *Multi) End(id int, st State, note string, now int64) {
	if id < 0 {
		return
	}
	m.lock()
	defer m.unlock()
	s := &m.sp[id]
	s.state, s.end = st, now
	s.note.set(note)
	m.changed()
}

// Retext changes step id's words.
func (m *Multi) Retext(id int, text string) {
	if id < 0 {
		return
	}
	m.lock()
	defer m.unlock()
	m.sp[id].text.set(text)
	m.changed()
}

// Bar adds a progress bar of total (in unit) and returns it, nil when the board is full. Move it with
// Cur.Store/Add from any goroutine.
func (m *Multi) Bar(text string, total int64, unit Unit, indent int, now int64) *Progress {
	m.lock()
	defer m.unlock()
	if m.n == maxLines || m.npr == maxLines {
		return nil
	}
	p := &m.pr[m.npr]
	p.Total.Store(total)
	p.Cur.Store(0)
	p.text.set(text)
	p.note.n = 0
	p.fill.Set(0)
	p.unit, p.state, p.start, p.end, p.indent, p.head, p.nst = unit, Running, now, 0, indent, 0, 0
	m.lines[m.n] = ref{true, m.npr}
	m.n++
	m.npr++
	m.changed()
	return p
}

// Restart starts bar p again from nothing: a new total, its count 0, its rate's samples and its start now (a
// transfer that begins after its bar was shown, or begins again).
func (m *Multi) Restart(p *Progress, total int64, now int64) {
	if p == nil {
		return
	}
	m.lock()
	defer m.unlock()
	p.Total.Store(total)
	p.Cur.Store(0)
	p.fill.Set(0)
	p.state, p.start, p.end, p.head, p.nst = Running, now, 0, 0, 0
	m.changed()
}

// Finish ends bar p: Done or Failed, with a note ("" none).
func (m *Multi) Finish(p *Progress, st State, note string, now int64) {
	if p == nil {
		return
	}
	m.lock()
	defer m.unlock()
	p.state, p.end = st, now
	p.note.set(note)
	m.changed()
}

// Outcome sets an ended bar's state and note, its time as it ended (a transfer's bar ended at its last byte, its
// outcome known later).
func (m *Multi) Outcome(p *Progress, st State, note string) {
	if p == nil {
		return
	}
	m.lock()
	defer m.unlock()
	p.state = st
	p.note.set(note)
	m.changed()
}

// Note sets bar p's note (words after its numbers while it runs).
func (m *Multi) Note(p *Progress, note string) {
	if p == nil {
		return
	}
	m.lock()
	defer m.unlock()
	p.note.set(note)
	m.changed()
}

// Lines is how many lines the board has.
func (m *Multi) Lines() int {
	m.lock()
	defer m.unlock()
	return m.n
}

// Cut drops the lines from n on (the bars of a step that is done): their rooms are reused.
func (m *Multi) Cut(n int) {
	m.lock()
	defer m.unlock()
	for m.n > n {
		m.n--
		r := m.lines[m.n]
		if r.bar && r.i == m.npr-1 {
			m.npr--
		} else if !r.bar && r.i == m.nsp-1 {
			m.nsp--
		}
	}
	m.changed()
}

// animated: a line still running (the spinner turns, the rate moves): the board wants frames on a clock.
func (m *Multi) animated() bool { return m.count(Running, Running) > 0 }

// overs is how many lines have ended.
func (m *Multi) overs() int { return m.n - m.count(Running, Waiting) }

// count is how many lines are in the state a or b.
func (m *Multi) count(a, b State) (n int) {
	for i := 0; i < m.n; i++ {
		r := m.lines[i]
		st := &m.sp[r.i].state
		if r.bar {
			st = &m.pr[r.i].state
		}
		if *st == a || *st == b {
			n++
		}
	}
	return n
}

// Draw draws the board on s from row 0, at most rows lines, at now. Of a board with more lines it shows those that
// run, then those that failed, then the newest of the others, all in the board's order, and a last line saying how many more there are.
// It allocates nothing.
func (m *Multi) Draw(s *draw.Screen, rows int, now int64) {
	cols, _ := s.Size()
	k := lookOn(s, &m.look)
	// the bars' columns, one place and one length for all of them; by the labels and the totals alone, so nothing moves
	// as the amounts do
	var c barCols
	lw := 0
	for i := 0; i < m.n; i++ {
		if r := m.lines[i]; r.bar {
			p := &m.pr[r.i]
			w := step*p.indent + p.text.w
			lw, c.done = max(lw, w), max(c.done, w)
			var b [32]byte
			cur, total := p.Cur.Load(), p.Total.Load()
			tw := len(p.amount(b[:0], total))
			aw := tw // the widest an amount up to the total gets
			if p.unit == Bytes {
				aw = len("1023 KiB")
			} else if total <= 0 || cur > total { // no total to go by
				aw = max(len("999 999 999"), len(p.amount(b[:0], cur)))
			}
			c.num = max(c.num, len("100%  ")+aw+len(" of ")+tw)
			c.rate = max(c.rate, aw+len("/s  ETA 59m59s"))
			if p.state == Failed { // ended: its average is known, and may be any
				var rb [48]byte
				rt, _ := p.rest(rb[:0], cur, total, now)
				c.rate = max(c.rate, len(rt))
			}
		} else {
			sp := &m.sp[r.i]
			c.done = max(c.done, step*sp.indent+sp.text.w)
		}
	}
	c.at = step + min(lw, max(cols/3, 8)) + 2
	c.done = step + min(c.done, cols/2)
	// the rate gives way first, then the time, then the bar
	if room := cols - c.at - 2 - c.num; room >= barMin {
		c.w = min(max(room-2-c.rate, barMin), barMax)
		if room-c.w < 2+len("ETA 59m59s") { // not even the time beside it
			c.w = min(room, barMax)
		}
	}
	n := m.n
	if n > rows {
		n = max(rows-1, 0)
	}
	// where not all have room, those that run go before those that failed, and these before the others, the newest first
	var show [maxLines]bool
	left := n
	for rank := 0; rank < 3 && left > 0; rank++ {
		for j := 0; j < m.n && left > 0; j++ {
			i := j
			if rank == 2 {
				i = m.n - 1 - j
			}
			if !show[i] && m.rank(i) == rank {
				show[i] = true
				left--
			}
		}
	}
	for i, y := 0, 0; i < m.n; i++ {
		if !show[i] {
			continue
		}
		r := m.lines[i]
		if r.bar {
			m.pr[r.i].draw(s, &k, y, cols, &c, now)
		} else {
			m.sp[r.i].draw(s, &k, y, cols, &c, now)
		}
		y++
	}
	if n < m.n && rows > 0 {
		var b [32]byte
		t := append(strconv.AppendInt(append(append(b[:0], k.Glyphs.More...), "  "...), int64(m.n-n), 10), " more"...)
		s.TextBytes(0, n, t, k.Theme.Muted)
	}
}

func (m *Multi) rank(i int) int {
	r := m.lines[i]
	var st State
	if r.bar {
		st = m.pr[r.i].state
	} else {
		st = m.sp[r.i].state
	}
	switch st {
	case Running:
		return 0
	case Failed:
		return 1
	}
	return 2
}

// step is where a line's words begin after its mark, the rail's own column, and how far in a line under another is.
const step = 3

// barCols are the columns the bars of a board share: where the bar begins, its length (0: no room for one), the room of
// the percentage with its amounts and of the rate after it; and where the longest words of all lines end, which the times stand behind.
type barCols struct{ at, w, num, rate, done int }

const barMin, barMax = 8, 30

func (sp *spinner) draw(s *draw.Screen, k *Look, y, cols int, c *barCols, now int64) {
	x := step * sp.indent
	at := x + step
	switch sp.state {
	case Running:
		// a step over at once never turns: no flash of a glyph before its mark
		g := k.Glyphs.Active
		if now-sp.start >= spinAfter && !k.Still && len(k.Glyphs.Spin) > 0 {
			g = k.Glyphs.Spin[(now/spinNS)%int64(len(k.Glyphs.Spin))]
		}
		s.Text(x, y, g, k.Theme.Accent)
	case Done:
		s.Text(x, y, k.Glyphs.OK, k.Theme.OK)
	case Failed:
		s.Text(x, y, k.Glyphs.Fail, k.Theme.Fail)
	default:
		s.Text(x, y, k.Glyphs.Wait, k.Theme.Muted)
	}
	x = sp.text.draw(s, k, at, y, cols-at, k.Theme.Text)
	if sp.state == Running && now-sp.start >= spinAfter && k.Motion && k.lit() {
		k.shimmer(s, at, y, x-at, now-sp.start)
	}
	x = max(x, c.done)
	end := sp.end
	if sp.state == Running || sp.state == Waiting {
		end = now
	}
	var b [24]byte
	if t := AppendDuration(b[:0], end-sp.start); x+2+len(t) <= cols { // whole or not at all
		x = s.TextBytes(x+2, y, t, k.Theme.Muted)
	}
	if sp.note.n > 0 {
		st := k.Theme.Muted
		if sp.state == Failed {
			st = k.Theme.Word(k.Theme.Fail)
		}
		sp.note.draw(s, k, x+2, y, cols-x-2, st)
	}
}

// shimmer is a light that goes through the words of what is under way, w cells from x on: once in two seconds.
func (k *Look) shimmer(s *draw.Screen, x, y, w int, t int64) {
	k.glow(s, x+int(float64(t%2e9)/1.4e9*float64(w+8))-4, x, x+w, y, 1)
}

// drawBar draws a bar w cells long, num of den of it full by half cells and never more than that.
func drawBar(s *draw.Screen, k *Look, x, y, w int, num, den uint64, st draw.Style) int {
	half := 0
	if den > 0 {
		half = int(mulDiv(min(num, den), uint64(w)*2, den))
	}
	bx := s.Fill(x, y, half/2, k.Glyphs.Full, st)
	if half%2 == 1 {
		bx = s.Text(bx, y, k.Glyphs.Half, st)
	}
	s.Fill(bx, y, x+w-bx, k.Glyphs.Empty, k.Theme.Border)
	return x + w
}

// bar draws the bar: while it runs what is full eases towards what is done, never past it, with a light at its head.
func (p *Progress) bar(s *draw.Screen, k *Look, x, y, w int, cur, total uint64, st draw.Style, now int64) int {
	if p.state == Running && k.Motion && total > 0 {
		is := float64(min(cur, total)) / float64(total)
		if p.fill.to > is {
			p.fill.Set(is)
		}
		p.fill.send(is, now, Slow)
		if v := p.fill.Value(now); v != is {
			const parts = 1 << 20
			end := drawBar(s, k, x, y, w, uint64(v*parts), parts, st)
			k.glow(s, x+int(v*float64(w)-0.5), x, x+w, y, min(2-2*float64(now-p.fill.at)/float64(Slow), 1))
			return end
		}
	}
	return drawBar(s, k, x, y, w, cur, total, st)
}

func (p *Progress) draw(s *draw.Screen, k *Look, y, cols int, c *barCols, now int64) {
	cur, total := p.Cur.Load(), p.Total.Load()
	if p.state == Running {
		p.sample(now, cur)
	}
	x := step * p.indent
	switch p.state {
	case Done:
		s.Text(x, y, k.Glyphs.OK, k.Theme.OK)
	case Failed:
		s.Text(x, y, k.Glyphs.Fail, k.Theme.Fail)
	default:
		s.Text(x, y, k.Glyphs.Send, k.Theme.Accent)
	}
	x += step
	if p.state == Done { // what, and how long: a bar that is full says nothing more
		x = p.text.draw(s, k, x, y, cols-x, k.Theme.Text)
		var b [64]byte
		t := AppendDuration(b[:0], p.end-p.start)
		n := len(t)
		if x = max(x, c.done); p.unit == Bytes {
			t = p.amount(append(t, "  "...), cur)
		}
		if x+2+len(t) > cols { // the time whole, or nothing
			t = t[:n]
		}
		if x+2+len(t) <= cols {
			x = s.TextBytes(x+2, y, t, k.Theme.Muted)
		}
		if p.note.n > 0 {
			p.note.draw(s, k, x+2, y, cols-x-2, k.Theme.Muted)
		}
		return
	}
	x = max(p.text.draw(s, k, x, y, max(c.at-2-x, 2), k.Theme.Text)+2, c.at)
	// numbers first (they are kept on a narrow line; the bar gives way)
	var nb [96]byte
	num := nb[:0]
	pct := int64(0)
	if total > 0 {
		pct = min(cur*100/total, 100)
	}
	for n := max(pct, 1); n < 100; n *= 10 { // the numbers' own column, right-aligned
		num = append(num, ' ')
	}
	num = strconv.AppendInt(num, pct, 10)
	num = append(num, "%  "...)
	num = p.amount(num, cur)
	num = append(num, " of "...)
	num = p.amount(num, total)
	var rb [48]byte
	rt, tm := p.rest(rb[:0], cur, total, now)
	if c.w > 0 {
		st := k.Theme.Accent
		if p.state == Failed {
			st = k.Theme.Fail
		}
		x = p.bar(s, k, x, y, c.w, uint64(max(cur, 0)), uint64(max(total, 0)), st, now) + 2
	}
	if x+len(num) > cols { // the numbers whole or not at all: the percentage alone, else nothing
		num = num[:len("100%")]
		if x+len(num) > cols {
			num = num[:0]
		}
	}
	at := x
	x = s.TextBytes(x, y, num, k.Theme.Text)
	// the rate and the time, else the time alone, whole or not at all ("23.2 MiB/" would read as a rate); in a column of
	// their own where there is room for it
	for _, t := range [2][]byte{rt, rt[tm:]} {
		if len(t) == 0 || x+2+len(t) > cols {
			continue
		}
		if to := at + c.num; to > x && to+2+len(t) <= cols {
			x = to
		}
		x = s.TextBytes(x+2, y, t, k.Theme.Muted)
		break
	}
	if p.note.n > 0 {
		st := k.Theme.Muted
		if p.state == Failed {
			st = k.Theme.Word(k.Theme.Fail)
		}
		p.note.draw(s, k, x+2, y, cols-x-2, st)
	}
}

// rest appends what stands after a bar's amounts, the rate and the time (left, or taken), and says where the time begins.
func (p *Progress) rest(b []byte, cur, total, now int64) ([]byte, int) {
	if p.state != Running {
		if d := p.end - p.start; d > 0 && cur > 0 {
			b = append(p.amount(b, perSecond(cur, d)), "/s avg  "...)
		}
		return AppendDuration(b, p.end-p.start), len(b)
	}
	r, ok := p.rate(now, cur)
	switch {
	case ok && r > 0:
		b = append(p.amount(b, r), "/s"...)
		if total <= cur {
			return b, len(b)
		}
		b = append(b, "  "...)
		return AppendDuration(append(b, "ETA "...), eta(total-cur, r)), len(b)
	case !ok || total <= cur:
	case cur == 0:
		b = append(b, "waiting"...) // nothing sent yet (a layer queued behind the lanes' others)
	default:
		b = append(b, "stalled"...) // nothing moved in the last window
	}
	return b, 0
}

func (p *Progress) amount(b []byte, n int64) []byte {
	if p.unit == Bytes {
		return AppendBytes(b, n)
	}
	return AppendCount(b, n)
}

// textCut draws t at (x, y) in room cells: whole when it fits, else cut at a cluster's end with the look's mark (…) (a line's words
// never end mid-word without saying so); nothing when room is under 2.
func textCut(s *draw.Screen, k *Look, x, y, room int, t string, st draw.Style) int {
	if len(t) <= room { // no byte is more than a cell
		return s.Text(x, y, t, st)
	}
	n, _ := draw.SafeFit(t, room) // no further: a text may be far longer than what is seen of it
	if n == len(t) {
		return s.Text(x, y, t, st)
	}
	if room < 2 {
		return x
	}
	n, _ = draw.SafeFit(t[:n], room-1)
	more := defaultLook.Glyphs.More
	if k != nil && k.Glyphs != nil { // a frame made without a look
		more = k.Glyphs.More
	}
	return s.Text(s.Text(x, y, t[:n], st), y, more, st)
}
