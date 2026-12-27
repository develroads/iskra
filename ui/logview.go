package ui

import (
	"strconv"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/unseen"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// LogView is the full screen's log view: lines kept in a ring carved at start
// (its bytes and its line slots: NewLogView's room, never grown; the oldest dropped first and counted), drawn
// newest at the bottom while it follows; scrolled back, paused, searched, wrapped or cut, with a header (the
// caller's title, the lines kept and dropped) and a footer (the follow's state, the keys).
//
// The boundary rows are drawn where the ring and the stream have edges, so a person never mistakes an edge for the
// whole: above the oldest line kept, how many were dropped before it (or that it is the first); the caller's own
// (Divide: where what was read ends and what is followed begins, a page cut short); and End's row where the
// follow ended, and why.
//
// Every line is text from outside: Add sanitizes it before it is kept (escape sequences
// dropped whole, every other control, C1, a bidirectional control and invalid UTF-8 a '?', a tab spaces to the
// next stop of 8, a trailing CR dropped), and the screen draws it cluster by cluster (draw.Screen.Text:
// no byte of it reaches the terminal but a printable cluster's).
//
// Add may be called from any goroutine (the stream's); keys and frames come from the full screen's (Full).
// Nothing allocates after NewLogView: Add, a key and a frame.
type LogView struct {
	mu    sync.Mutex
	buf   []byte    // the bytes' ring
	lines []logLine // the lines' ring
	first int       // lines' index of the oldest line kept
	n     int       // lines kept
	wr    int       // where the next line's bytes go in buf
	seq   uint64    // lines ever added (the newest kept is seq-1; the oldest seq-n)
	drop  uint64    // lines dropped (the ring's room)
	tmp   []byte    // Add's scratch (a line sanitized, before it is cut to its room)

	title label
	state State // Running: following; Done: ended; Failed: failed
	note  label // End's words

	follow bool   // the bottom is the newest line (new lines scroll the view)
	paused bool   // the person paused (p): the view holds where it is
	bottom uint64 // when not following: the seq at the view's bottom
	top    bool   // the view's top on the oldest line (g): its bottom found as the next frame lays it out
	wrap   bool
	hx     int // no-wrap: the columns scrolled to the right

	mode   uint8 // modeView, modeSearch (typing a query), modeHelp
	q      [128]byte
	nq     int
	sq     [128]byte // the query searched (Enter): n, N and the highlights go on with it while another is typed
	nsq    int
	fail   [128]uint8 // the query's failure table (KMP: a search linear in the text, whatever the query)
	fold   bool       // the query has no capital letter: ASCII letters folded (smart case)
	pend   [4]byte    // a pasted rune split between two pastes' chunks
	np     int
	hasQ   bool   // a query searched (n and N go on with it)
	match  uint64 // the line of the last match found
	hasM   bool
	msg    label // a word in the footer until the next key ("not found")
	bodyH  int   // the body's rows at the last frame (a page)
	starts [draw.MaxFullRows]uint64
	skips  [draw.MaxFullRows]int16
	told   bool // Frame.told, as it was drawn last (the host's: no lock)
	bare   bool // no header: what it says stands beside the pane's title
}

type logLine struct {
	off   uint32
	n     uint32
	head  uint16 // the trusted head's bytes (time, service): drawn dim
	kind  uint8  // lineCut added: more came than the line keeps
	ascii bool   // every byte printable ASCII (a cell a byte: its rows and cuts by arithmetic)
}

const (
	lineLog  = iota
	lineWarn // a line of stderr: its head marked
	lineMark // a boundary row (Divide, End)

	lineCut = 0x80
)

const (
	modeView = iota
	modeSearch
	modeHelp
)

// LogLineRoom is the most bytes a line keeps once sanitized (a longer one is cut at a cluster's end, and drawn with the look's mark after it):
// 16 KiB of its text, and a head.
const LogLineRoom = 16<<10 + 256

// NewLogView carves a log view for lines lines and bytes bytes of their text (at least LogLineRoom). Its memory is
// bytes + 12 B a line + 4·LogLineRoom of scratch (66 KiB), all of it now.
func NewLogView(lines, bytes int) *LogView {
	lines, bytes = max(lines, 16), max(bytes, LogLineRoom)
	return &LogView{buf: make([]byte, bytes), lines: make([]logLine, lines), tmp: make([]byte, 0, 4*LogLineRoom),
		follow: true, wrap: true}
}

// SetTitle sets the header's words (the caller's: what is followed, from where).
func (v *LogView) SetTitle(s string) {
	v.mu.Lock()
	v.title.set(s)
	v.mu.Unlock()
}

// Add keeps a line: head is the caller's own text (a time, a name: drawn dim, sanitized too), body the
// line from outside; warn marks it (standard error's, say). The oldest lines give their room when the ring is full.
func (v *LogView) Add(head, body []byte, warn bool) {
	v.mu.Lock()
	kind := uint8(lineLog)
	if warn {
		kind = lineWarn
	}
	v.addLocked(head, body, kind)
	v.mu.Unlock()
}

// Divide adds a boundary row (where what was read ends and what is followed begins; a page cut short).
func (v *LogView) Divide(text string) {
	v.mu.Lock()
	v.addLocked(nil, unsafe.Slice(unsafe.StringData(text), len(text)), lineMark)
	v.mu.Unlock()
}

// End marks the follow's end: its row (text: why) and the footer's state (failed or ended).
func (v *LogView) End(failed bool, text string) {
	v.mu.Lock()
	v.state = Done
	if failed {
		v.state = Failed
	}
	v.note.set(text)
	v.addLocked(nil, unsafe.Slice(unsafe.StringData(text), len(text)), lineMark)
	v.mu.Unlock()
}

func (v *LogView) addLocked(head, body []byte, kind uint8) {
	// the scratch's room (4·LogLineRoom, never grown): a head of 512 bytes and its text (4.6 KiB, every byte a tab), a
	// body of 2·LogLineRoom and its text (LogLineRoom and a byte); a longer one is cut first (LogLineRoom)
	hc := len(head) > 512
	if hc {
		head = head[:512] // a head that long is no head (the caller's own text): drawn as the line
	}
	bc := len(body) > 2*LogLineRoom
	if bc {
		body = body[:2*LogLineRoom]
	}
	t, col, _ := sanitizeLog(v.tmp[:0], head, 0)
	h := len(t)
	if hc {
		h = 0
	}
	t, _, cut := sanitizeLog(t, body, col)
	if cut || bc || len(t) > LogLineRoom {
		k := 0
		for k < len(t) {
			n, _, _ := draw.Next(unsafe.String(&t[k], len(t)-k))
			if k+n > LogLineRoom-3 {
				break
			}
			k += n
		}
		t = t[:k]
		kind |= lineCut
	}
	v.tmp = t[:0]
	if len(v.lines) == 0 {
		return
	}
	// the bytes' room: the line contiguous (from 0 when it does not fit before the end). The bytes in use run from
	// the oldest line's start to wr, around the ring's end; the oldest lines are dropped until [lo, hi) is free of
	// them (and one when every slot is taken)
	u1 := v.wr
	if v.wr+len(t)+1 > len(v.buf) { // a byte more a line: none is empty, so the oldest's start equal to wr is a full ring
		v.wr = 0
	}
	lo, hi := v.wr, v.wr+len(t)+1
	for v.n > 0 {
		u0 := int(v.lines[v.first].off)
		var hit bool
		if u0 < u1 {
			hit = u0 < hi && lo < u1
		} else { // around the end (or the ring full: u0 == u1)
			hit = u0 < hi || lo < u1 || u0 == u1
		}
		if !hit && v.n < len(v.lines) {
			break
		}
		v.first++
		if v.first == len(v.lines) {
			v.first = 0
		}
		v.n--
		v.drop++
	}
	copy(v.buf[lo:], t)
	k := v.first + v.n
	if k >= len(v.lines) {
		k -= len(v.lines)
	}
	ascii := true
	for _, c := range t {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	v.lines[k] = logLine{off: uint32(lo), n: uint32(len(t)), head: uint16(h), kind: kind, ascii: ascii}
	v.n++
	v.wr = hi
	v.seq++
}

// sanitizeLog appends line made safe to show (see LogView), cluster by cluster as the screen draws it
// (every control, a format control included, a '?'; a cluster with no base left out, so
// a row's cells are the clusters' widths and nothing is clipped unseen): escape sequences dropped whole, a tab spaces
// to the next stop of 8 from column col (the line's own start: the head's width for a body, as a terminal expands
// the text form's tab), a trailing CR dropped. It writes at most len(line) bytes, then LogLineRoom+1 at most past
// dst's length; more is cut (cut: true). It answers the column after the text.
func sanitizeLog(dst, line []byte, col int) (_ []byte, _ int, cut bool) {
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	start := len(dst)
	dst = term.AppendSafe(dst, line, term.Tab|term.Strip)
	end := len(dst)
	// built after the safe text (as the screen draws it), then moved to its place; the column counted on what was
	// built (a cluster left out can join its neighbours into one), from the last tab's stop
	seg := end // the output since the last tab
	for i := start; i < end; {
		if dst[i] == '\t' {
			col += draw.SafeWidth(unsafe.String(unsafe.SliceData(dst[seg:]), len(dst)-seg))
			sp := 8 - col%8
			if len(dst)-end+sp > LogLineRoom+1 {
				cut = true
				break
			}
			for ; sp > 0; sp-- {
				dst = append(dst, ' ')
			}
			col += 8 - col%8
			seg = len(dst)
			i++
			continue
		}
		n, w, _ := draw.Next(unsafe.String(&dst[i], end-i))
		if w == 0 { // no base, or a break between words: the screen draws nothing for it
			i += n
			continue
		}
		if len(dst)-end+n > LogLineRoom+1 {
			cut = true
			break
		}
		dst = append(dst, dst[i:i+n]...) // safe already, and what is in it may need its neighbours (a joiner)
		i += n
	}
	if seg < len(dst) {
		col += draw.SafeWidth(unsafe.String(&dst[seg], len(dst)-seg))
	}
	n := copy(dst[start:], dst[end:])
	return dst[:start+n], col, cut
}

// Lines is the lines ever added (kept or dropped since): the stream's count.
func (v *LogView) Lines() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return int(v.seq)
}

// at is the line of seq s (kept: seq-n ≤ s < seq).
func (v *LogView) at(s uint64) *logLine {
	k := v.first + int(s-(v.seq-uint64(v.n)))
	if k >= len(v.lines) {
		k -= len(v.lines)
	}
	return &v.lines[k]
}

func (v *LogView) text(l *logLine) []byte { return v.buf[l.off : l.off+l.n] }

func (v *LogView) oldest() uint64 { return v.seq - uint64(v.n) }

// logKeyList are the keys of a LogView, in the order its help shows them.
var logKeyList = []Hint{
	{"q", "quit"}, {"↑ ↓ k j Enter", "a line"}, {"PgUp PgDn b space Ctrl-B Ctrl-F", "a page"},
	{"g G Home End", "the oldest, the newest"},
	{"p", "pause, follow again"}, {"f", "follow"}, {"/", "search (Enter: find, Esc: cancel)"},
	{"n N", "the next match, older; newer"}, {"w", "wrap or cut the long lines"}, {"← → h l", "across, when cut"},
	{"Ctrl-L", "draw again"}, {"Ctrl-Z", "stop (fg: back)"}, {"Ctrl-C", "quit"}, {"?", "these keys"},
}

// key handles a key (the full screen's reader); it answers the exit code when the person quits (-1: not).
func (v *LogView) key(ev term.Event) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	if ev.Kind != term.KindMouse { // it does nothing here: what is said stays
		v.msg.n = 0
	}
	switch ev.Kind {
	case term.KindPaste:
		if v.mode == modeSearch {
			v.pasted(ev.Data)
		}
		return -1
	case term.KindKey:
	default:
		return -1
	}
	if ev.Type == term.Release {
		return -1
	}
	if ev.Mod&term.ModCtrl != 0 && ev.Key == 'c' {
		return 130
	}
	switch v.mode {
	case modeHelp:
		v.mode = modeView
		return -1
	case modeSearch:
		switch ev.Key {
		case term.KeyEscape:
			v.mode = modeView
		case term.KeyEnter:
			v.mode = modeView
			v.hasQ = v.nq > 0
			if v.hasQ {
				v.nsq = copy(v.sq[:], v.q[:v.nq])
				from := v.viewBottom()
				v.find(from, true, true)
			}
		case term.KeyBackspace:
			for v.nq > 0 {
				v.nq--
				if v.q[v.nq]&0xc0 != 0x80 {
					break
				}
			}
		default:
			if ev.Mod&^(term.ModShift|term.ModCapsLock|term.ModNumLock) == 0 && ev.Key < 0x110000 {
				v.typed(rune(ev.Key))
			} else if !edits(Stroke{ev.Key, ev.Mod &^ locks}) { // (those do nothing here, and nothing elsewhere)
				return notMine
			}
		}
		return -1
	}
	if ev.Mod&^(term.ModShift|term.ModCapsLock|term.ModNumLock) != 0 {
		switch {
		case ev.Mod&term.ModCtrl != 0 && ev.Key == 'b':
			v.scroll(-v.page())
		case ev.Mod&term.ModCtrl != 0 && ev.Key == 'f':
			v.scroll(v.page())
		default:
			return notMine
		}
		return -1
	}
	switch ev.Key {
	case 'q', 'Q':
		return 0
	case term.KeyUp, 'k':
		v.scroll(-1)
	case term.KeyDown, 'j', term.KeyEnter:
		v.scroll(1)
	case term.KeyPageUp, 'b':
		v.scroll(-v.page())
	case term.KeyPageDown, ' ':
		v.scroll(v.page())
	case term.KeyHome, 'g':
		v.follow, v.paused, v.top = false, true, true
	case term.KeyEnd, 'G', 'f':
		v.follow, v.paused, v.top = true, false, false
	case 'p':
		v.top = false
		if v.follow {
			v.follow, v.paused = false, true
			v.bottom = v.seq - 1
			v.clampLocked() // an empty view: no line to hold
		} else {
			v.follow, v.paused = true, false
		}
	case '/':
		v.mode, v.nq, v.np = modeSearch, 0, 0
	case 'n':
		if v.hasQ {
			v.find(v.from(), true, false)
		}
	case 'N':
		if v.hasQ {
			v.find(v.from(), false, false)
		}
	case 'w':
		v.wrap, v.hx = !v.wrap, 0
	case term.KeyLeft, 'h':
		v.hx = max(v.hx-8, 0)
	case term.KeyRight, 'l':
		if !v.wrap {
			v.hx = min(v.hx+8, LogLineRoom)
		}
	case '?':
		if v.told { // the Stack's
			return notMine
		}
		v.mode = modeHelp
	default:
		return notMine
	}
	return -1
}

// pasted types a paste's bytes into the query, rune by rune (a rune split between chunks joined; an invalid byte
// dropped).
func (v *LogView) pasted(b []byte) {
	// a rune begun in the last chunk: its continuation bytes from this one (a byte that continues nothing ends it:
	// the begun bytes dropped, that byte read as itself)
	for v.np > 0 && len(b) > 0 && !utf8.FullRune(v.pend[:v.np]) && b[0]&0xc0 == 0x80 {
		v.pend[v.np] = b[0]
		v.np++
		b = b[1:]
	}
	if v.np > 0 && (len(b) > 0 || utf8.FullRune(v.pend[:v.np])) {
		if r, n := utf8.DecodeRune(v.pend[:v.np]); n == v.np && r != utf8.RuneError {
			v.typed(r)
		}
		v.np = 0
	}
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n <= 1 {
			if !utf8.FullRune(b) { // the rune's end in the next chunk
				v.np = copy(v.pend[:], b)
				return
			}
			b = b[1:]
			continue
		}
		v.typed(r)
		b = b[n:]
	}
}

func (v *LogView) typed(r rune) {
	if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 {
		return
	}
	var b [4]byte
	n := 0
	if r < 0x80 {
		b[0], n = byte(r), 1
	} else {
		n = utf8Encode(b[:], r)
	}
	if n == 0 {
		return
	}
	// a rune the screen draws as '?' (a format control: the kept lines hold '?' where they had one) is no query's
	if r != '?' {
		var t [8]byte
		if out, _ := draw.AppendText(t[:0], unsafe.String(&b[0], n), 2); len(out) == 1 && out[0] == '?' {
			return
		}
	}
	if v.nq+n <= len(v.q) {
		v.nq += copy(v.q[v.nq:], b[:n])
	}
}

func utf8Encode(b []byte, r rune) int {
	switch {
	case r < 0x800:
		b[0], b[1] = byte(0xc0|r>>6), byte(0x80|r&0x3f)
		return 2
	case r < 0x10000:
		if r >= 0xd800 && r < 0xe000 {
			return 0
		}
		b[0], b[1], b[2] = byte(0xe0|r>>12), byte(0x80|(r>>6)&0x3f), byte(0x80|r&0x3f)
		return 3
	case r < 0x110000:
		b[0], b[1], b[2], b[3] = byte(0xf0|r>>18), byte(0x80|(r>>12)&0x3f), byte(0x80|(r>>6)&0x3f), byte(0x80|r&0x3f)
		return 4
	}
	return 0
}

// page is a page's lines (the body's rows at the last frame, less one kept for context).
func (v *LogView) page() int { return max(v.bodyH-1, 1) }

// viewBottom is the seq at the view's bottom now.
func (v *LogView) viewBottom() uint64 {
	if v.follow || v.n == 0 {
		return v.seq - 1
	}
	return v.bottom
}

// from is where n and N search from: the last match, else the view's bottom.
func (v *LogView) from() uint64 {
	if v.hasM && v.match >= v.oldest() && v.match < v.seq {
		return v.match
	}
	return v.viewBottom()
}

// scroll moves the view by d lines (up: negative); leaving the bottom pauses, reaching it follows again unless the
// person paused.
func (v *LogView) scroll(d int) {
	if v.top && !v.follow {
		if d < 0 { // the oldest line's top is shown: nothing is above it
			return
		}
		v.top = false // down from the top: from the last line it began
	}
	v.top = false
	if v.n == 0 {
		return
	}
	b := int64(v.viewBottom()) + int64(d)
	if b >= int64(v.seq)-1 {
		v.bottom = v.seq - 1
		if !v.paused {
			v.follow = true
		}
		return
	}
	v.follow = false
	v.bottom = uint64(max(b, int64(v.oldest())))
	v.clampLocked()
}

// clampLocked keeps a held view's bottom on a line kept (the ring may have dropped it).
func (v *LogView) clampLocked() {
	if v.n == 0 {
		v.bottom = v.seq
		return
	}
	v.bottom = min(max(v.bottom, v.oldest()), v.seq-1)
}

// find searches for the query from seq s, older (back) or newer, s itself when incl; it holds the view on the match.
func (v *LogView) find(s uint64, back, incl bool) {
	if v.n == 0 {
		v.msg.set("not found")
		return
	}
	v.prep()
	lo, hi := v.oldest(), v.seq-1
	s = min(max(s, lo), hi)
	if !incl {
		if back {
			if s == lo {
				v.msg.set("no older match")
				return
			}
			s--
		} else {
			if s == hi {
				v.msg.set("no newer match")
				return
			}
			s++
		}
	}
	for {
		if v.index(v.text(v.at(s))) >= 0 {
			v.match, v.hasM = s, true
			v.follow, v.paused, v.top = false, true, false
			v.bottom = min(s+uint64(v.page()/2), hi)
			return
		}
		if back {
			if s == lo {
				break
			}
			s--
		} else {
			if s == hi {
				break
			}
			s++
		}
	}
	v.msg.set("not found")
}

// prep readies the query for index: its case (smart case: a capital letter typed asks for the case) and its
// failure table.
func (v *LogView) prep() {
	q := v.sq[:v.nsq]
	v.fold = true
	for _, c := range q {
		if c >= 'A' && c <= 'Z' {
			v.fold = false
		}
	}
	if len(q) == 0 {
		return
	}
	v.fail[0] = 0
	k := 0
	for i := 1; i < len(q); i++ {
		for k > 0 && q[i] != q[k] {
			k = int(v.fail[k-1])
		}
		if q[i] == q[k] {
			k++
		}
		v.fail[i] = uint8(k)
	}
}

// index is the first place of the query in b (prep'd: ASCII letters folded when fold), or -1: Knuth-Morris-Pratt,
// a pass over b whatever the query (a log line built against a naive search costs no more).
func (v *LogView) index(b []byte) int {
	q := v.sq[:v.nsq]
	if len(q) == 0 {
		return -1
	}
	k := 0
	for i := 0; i < len(b); i++ {
		c := b[i]
		if v.fold && c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		for k > 0 && c != q[k] {
			k = int(v.fail[k-1])
		}
		if c == q[k] {
			k++
			if k == len(q) {
				return i + 1 - len(q)
			}
		}
	}
	return -1
}

// Height: a view is for the full screen, or a pane of it.
func (v *LogView) Height(int) (int, int) { return 3, 24 }

// Draw draws the view (Widget).
func (v *LogView) Draw(f *Frame) {
	v.told, v.bare = f.told, f.H >= 3 && f.W >= 9 && v.beside(f)
	if !v.bare {
		v.draw(f.S, &f.Look, f.W, f.H)
		return
	}
	was := f.S.Enter(layout.Rect{X: 1, W: f.W - 1, H: f.H}) // clear of the line between the panes
	v.draw(f.S, &f.Look, f.W-1, f.H)
	f.S.Leave(was)
}

// beside puts the header's words beside the pane's title, or the number of lines alone.
func (v *LogView) beside(f *Frame) bool {
	var b [len(v.title.b) + 48]byte
	v.mu.Lock()
	t := append(b[:0], v.title.b[:v.title.n]...)
	if v.title.n > 0 {
		t = append(t, " "...)
		t = append(append(t, f.Look.Glyphs.Dot...), " "...)
	}
	n := len(t)
	t = v.lineCount(t)
	v.mu.Unlock()
	return f.tell(t) || f.tell(t[n:])
}

// Keys are the view's keys, or the search's while it is typed (Keyed).
func (v *LogView) Keys(dst []Binding) []Binding {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.mode == modeSearch {
		return append(dst, searchKeys...)
	}
	if v.told {
		return append(dst, logKeys[1:]...)
	}
	return append(dst, logKeys...)
}

// Event takes a key (Widget): Quit for q, GaveUp for Ctrl-C.
func (v *LogView) Event(ev term.Event) Result { return paneResult(ev, v.key(ev)) }

// notMine is a pane's answer to a key it has no use for.
const notMine = -2

// paneResult is a pane's exit code (-1: none) as a Result. Tab is no key of the panes': it is a Group's.
func paneResult(ev term.Event, code int) Result {
	switch {
	case code == 0:
		return Quit
	case code > 0:
		return GaveUp
	case code == notMine, ev.Kind == term.KindKey && ev.Key == term.KeyTab:
		return Ignored
	}
	return Used
}

// draw draws the view on s, cols by rows: the header, the body, the footer.
func (v *LogView) draw(s *draw.Screen, k *Look, cols, rows int) {
	lk := lookOn(s, k)
	k = &lk
	v.mu.Lock()
	defer v.mu.Unlock()
	if rows < 3 || cols < 8 {
		s.Text(0, 0, "a larger window, please", k.Theme.Text)
		return
	}
	head := 1
	if v.bare {
		head = 0
	} else {
		v.header(s, k, cols)
	}
	v.bodyH = rows - 1 - head
	v.prep()
	if !v.follow && v.n > 0 && v.bottom < v.oldest() { // the lines held in view were dropped: the view keeps to the oldest
		v.top = true
	}
	if !v.follow {
		v.clampLocked() // before the footer counts the lines below (help draws no body)
	}
	if v.mode == modeHelp {
		helpBox(s, k, head, cols, v.bodyH, logKeyList)
	} else {
		v.body(s, k, head, cols, v.bodyH)
	}
	v.footer(s, k, rows-1, cols)
}

func (v *LogView) header(s *draw.Screen, k *Look, cols int) {
	was := header(s, k, cols)
	defer s.Leave(was)
	bold := k.Theme.Text
	bold.Attr |= draw.Bold
	x := v.title.draw(s, k, 1, 0, cols-2, bold)
	var b [64]byte
	t := v.lineCount(b[:0])
	w := draw.WidthBytes(t)
	if cols-1-w > x+1 {
		s.TextBytes(cols-1-w, 0, t, k.Theme.Word(k.Theme.Muted))
	}
}

// lineCount appends how many lines there are, and how many were dropped.
func (v *LogView) lineCount(t []byte) []byte {
	t = append(AppendCount(t, int64(v.n)), " lines"...)
	if v.drop > 0 {
		t = append(AppendCount(append(t, ", "...), int64(v.drop)), " dropped"...)
	}
	return t
}

func (v *LogView) footer(s *draw.Screen, k *Look, y, cols int) {
	th, bold := k.Theme, k.Theme.Text
	bold.Attr |= draw.Bold
	if v.mode == modeSearch {
		x := s.Text(0, y, "/", bold)
		q := v.q[:v.nq]
		// the query's end shown when it is wider than the row
		for draw.SafeWidth(unsafe.String(unsafe.SliceData(q), len(q))) > cols-3 && len(q) > 0 {
			n, _, _ := draw.Next(unsafe.String(&q[0], len(q)))
			q = q[n:]
		}
		x = s.TextBytes(x, y, q, th.Text)
		s.Text(x, y, k.Glyphs.Caret, th.Accent)
		return
	}
	x := 0
	switch {
	case v.state == Failed:
		x = s.Text(0, y, k.Glyphs.Fail, th.Fail) + 1
		x = v.note.draw(s, k, x, y, cols-x, th.Word(th.Fail))
	case v.state == Done:
		x = s.Text(0, y, k.Glyphs.OK, th.OK) + 1
		x = v.note.draw(s, k, x, y, cols-x, th.Text)
	case v.follow:
		x = s.Text(s.Text(0, y, k.Glyphs.Active, th.Muted)+1, y, "following", th.Word(th.Muted))
	default:
		x = s.Text(s.Text(0, y, k.Glyphs.Answered, th.Warn)+1, y, "paused", th.Word(th.Warn))
		if nb := v.seq - 1 - v.viewBottom(); nb > 0 && v.n > 0 {
			var b [40]byte
			t := append(AppendCount(append(b[:0], ", "...), int64(nb)), " below"...)
			if x+len(t) <= cols { // a number whole or not at all
				x = s.TextBytes(x, y, t, th.Word(th.Warn))
			}
		}
	}
	if v.msg.n > 0 {
		x = v.msg.draw(s, k, x+2, y, cols-x-2, bold)
	}
	if !v.wrap {
		x = s.Text(x, y, "  cut", th.Word(th.Muted))
		if v.hx > 0 {
			var b [24]byte
			if t := strconv.AppendInt(append(b[:0], " +"...), int64(v.hx), 10); x+len(t) <= cols {
				x = s.TextBytes(x, y, t, th.Word(th.Muted))
			}
		}
	}
	if !v.told {
		footHints(s, k, x, y, cols, logHints)
	}
}

// logKeys are the keys that do something, and searchKeys the search's beside what is typed.
var (
	logKeys = []Binding{
		{Keys: [4]Stroke{{Key: '?'}}}, // the first: not under a Stack with hints
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: term.KeyDown}, {Key: 'j'}}, Hint: Hint{"↑↓", "scroll"}},
		{Keys: [4]Stroke{{Key: '/'}}, Hint: Hint{"/", "search"}},
		{Keys: [4]Stroke{{Key: 'n'}, {Key: 'N'}}, Hint: Hint{"n N", "next match"}, More: true},
		{Keys: [4]Stroke{{Key: 'p'}}, Hint: Hint{"p", "pause"}},
		{Keys: [4]Stroke{{Key: 'f'}}, Hint: Hint{"f", "follow"}, More: true},
		{Keys: [4]Stroke{{Key: 'w'}}, Hint: Hint{"w", "wrap"}},
		{Keys: [4]Stroke{{Key: 'h'}, {Key: 'l'}, {Key: term.KeyLeft}, {Key: term.KeyRight}}, Hint: Hint{"h l", "across"}, More: true},
		{Keys: [4]Stroke{{Key: 'b'}, {Key: term.KeyPageUp}, {Key: 'b', Mod: term.ModCtrl}}, Hint: Hint{"b", "page up"}, More: true},
		{Keys: [4]Stroke{{Key: ' '}, {Key: term.KeyPageDown}, {Key: 'f', Mod: term.ModCtrl}}, Hint: Hint{"space", "page down"}, More: true},
		{Keys: [4]Stroke{{Key: 'g'}, {Key: term.KeyHome}}, Hint: Hint{"g", "oldest"}, More: true},
		{Keys: [4]Stroke{{Key: 'G'}, {Key: term.KeyEnd}}, Hint: Hint{"G", "newest"}, More: true},
		{Keys: [4]Stroke{{Key: term.KeyEnter}}},
		{Keys: [4]Stroke{{Key: 'q'}, {Key: 'Q'}}, Hint: Hint{"q", "quit"}},
		{Keys: [4]Stroke{{Key: term.KeyUp, Mod: term.ModShift}, {Key: term.KeyDown, Mod: term.ModShift}, {Key: term.KeyLeft, Mod: term.ModShift}, {Key: term.KeyRight, Mod: term.ModShift}}},
		{Keys: [4]Stroke{{Key: term.KeyPageUp, Mod: term.ModShift}, {Key: term.KeyPageDown, Mod: term.ModShift}, {Key: term.KeyHome, Mod: term.ModShift}, {Key: term.KeyEnd, Mod: term.ModShift}}},
		{Keys: [4]Stroke{{Key: term.KeyEnter, Mod: term.ModShift}}},
	}
	searchKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyBackspace}}, Text: true},
		{Keys: [4]Stroke{{Key: term.KeyEnter}}, Hint: Hint{"enter", "find"}},
		{Keys: [4]Stroke{{Key: term.KeyEscape}}, Hint: Hint{"esc", "cancel"}},
	}
)

var logHints = []Hint{{"q", "quit"}, {"/", "search"}, {"p", "pause"}, {"w", "wrap"}, {"?", "keys"}}

// body draws the lines, newest at the bottom, from row y0, h rows.
func (v *LogView) body(s *draw.Screen, k *Look, y0, cols, h int) {
	if v.n == 0 {
		v.edge(s, k, y0+h-1, cols)
		return
	}
	// upward from the bottom line: each line's rows (wrapped) until the body is full; the top line may show only
	// its last rows
	if v.top && !v.follow { // from the oldest down: the edge's row, then lines (the oldest's first rows) until the body is full
		y := v.edge(s, k, y0, cols)
		v.bottom = v.oldest() // the edge's row alone (a body of one row): the view's bottom still the oldest
		for sq := v.oldest(); y < y0+h; sq++ {
			v.bottom = sq // the view's bottom: the last line begun (a key's scroll goes on from it)
			y = v.drawLine(s, k, y, y0+h, cols, v.at(sq), 0)
			if sq == v.seq-1 {
				break
			}
		}
		return
	}
	bot := v.viewBottom()
	if !v.follow {
		v.clampLocked()
		bot = v.bottom
	}
	m := 0 // the lines in view
	left := h
	sq := bot
	for left > 0 {
		r := v.rowsOf(v.at(sq), cols)
		skip := 0
		if r > left {
			skip, r = r-left, left
		}
		v.starts[m], v.skips[m] = sq, int16(skip)
		m++
		left -= r
		if sq == v.oldest() {
			break
		}
		sq--
	}
	y := y0
	if left > 0 { // the oldest line is in view: the ring's edge above it
		if !v.bare { // beside a title the lines begin below it, as any pane's do
			y += left - 1
		}
		y = v.edge(s, k, y, cols)
	}
	for i := m - 1; i >= 0; i-- {
		y = v.drawLine(s, k, y, y0+h, cols, v.at(v.starts[i]), int(v.skips[i]))
	}
}

// edge draws the row above the oldest line kept: what was dropped before it. It returns the row after it.
func (v *LogView) edge(s *draw.Screen, k *Look, y, cols int) int {
	if v.bare && v.n > 0 && v.drop == 0 { // nothing is above it: the title has the number
		return y
	}
	var b [96]byte
	t := b[:0]
	switch {
	case v.drop > 0:
		t = append(AppendCount(t, int64(v.drop)), " older lines dropped (the view keeps "...)
		t = append(AppendCount(t, int64(len(v.lines))), ")"...)
	case v.n == 0:
		t = append(t, "no lines yet"...)
	default:
		t = append(t, "the first line"...)
	}
	rule(s, k, y, cols, t, true)
	return y + 1
}

// rule draws words in a line of the look's, on row y; words wider than the window are cut.
func rule(s *draw.Screen, k *Look, y, cols int, t []byte, ascii bool) {
	st := k.Theme.Word(k.Theme.Muted)
	x := s.Fill(0, y, 2, k.Glyphs.Line, k.Theme.Border) + 1
	if n, _ := fit(t, cols-x-3, ascii); n < len(t) {
		n, used := fit(t, cols-x-4, ascii)
		s.TextBytes(x, y, t[:n], st)
		x = s.Text(x+used, y, k.Glyphs.More, st)
	} else {
		x = s.TextBytes(x, y, t, st)
	}
	s.Fill(x+1, y, 2, k.Glyphs.Line, k.Theme.Border)
}

// rowsOf is the rows line l takes at cols (1 when cut).
func (v *LogView) rowsOf(l *logLine, cols int) int {
	if !v.wrap || l.kind&^lineCut == lineMark {
		return 1
	}
	mark := int(l.kind >> 7) // the cell of a cut line's mark
	if l.ascii {
		return max(int(l.n)+mark+cols-1, cols) / cols
	}
	t := v.text(l)
	r, used := 0, 0
	for len(t) > 0 || r == 0 {
		var n int
		n, used = draw.SafeFit(unsafe.String(unsafe.SliceData(t), len(t)), cols)
		if n == 0 && len(t) > 0 { // a cluster wider than the row: one row of its own
			n, _, _ = draw.Next(unsafe.String(&t[0], len(t)))
		}
		t = t[n:]
		r++
	}
	if used+mark > cols {
		r++
	}
	return r
}

// fit is draw.SafeFit of t in w cells, by arithmetic for an ASCII line.
func fit(t []byte, w int, ascii bool) (n, used int) {
	if ascii {
		n = min(len(t), max(w, 0))
		return n, n
	}
	return draw.SafeFit(unsafe.String(unsafe.SliceData(t), len(t)), w)
}

// drawLine draws line l from row y (its first skip rows left out) up to row end; it returns the row after it.
func (v *LogView) drawLine(s *draw.Screen, k *Look, y, end, cols int, l *logLine, skip int) int {
	t := v.text(l)
	cut := l.kind&lineCut != 0
	kind := l.kind &^ lineCut
	if kind == lineMark { // a row; words wider than the window cut with "…" (the follow's end said again on quit)
		rule(s, k, y, cols, t, l.ascii)
		return y + 1
	}
	head := int(l.head)
	hst := k.Theme.Word(k.Theme.Muted)
	if kind == lineWarn {
		if hst = k.Theme.Word(k.Theme.Warn); !k.Theme.Words {
			hst.Attr |= draw.Bold // told by its weight, where no colour does
		}
	}
	if !v.wrap {
		// cut: the columns from hx on, "…" at the row's end when more follows
		p, col := 0, 0
		if l.ascii {
			p = min(v.hx, len(t))
			col = p
		}
		for p < len(t) && col < v.hx {
			n, w, _ := draw.Next(unsafe.String(&t[p], len(t)-p))
			p += n
			col += w
		}
		x := max(col-v.hx, 0)
		n, used := fit(t[p:], cols-x, l.ascii)
		more := p+n < len(t)
		if cut && !more && col >= v.hx { // its own end in view
			more = true
			if x+used < cols {
				cols = x + used + 1
			}
		}
		if more {
			n, used = fit(t[p:], cols-x-1, l.ascii)
		}
		var hits [16]int32
		v.span(s, k, x, y, t, p, p+n, head, hst, hits[:v.hits(&hits, t, p, p+n)])
		if more {
			s.Text(x+used, y, k.Glyphs.More, k.Theme.Word(k.Theme.Muted))
		}
		return y + 1
	}
	p, row := 0, 0
	var hits [16]int32
	for (p < len(t) || row == 0) && y < end {
		n, used := fit(t[p:], cols, l.ascii)
		if n == 0 && p < len(t) {
			n, _, _ = draw.Next(unsafe.String(&t[p], len(t)-p))
		}
		if row >= skip {
			v.span(s, k, 0, y, t, p, p+n, head, hst, hits[:v.hits(&hits, t, p, p+n)])
			y++
		}
		p += n
		row++
		if cut && p == len(t) { // on the last row, or one of its own
			if used == cols {
				used = 0
				if row >= skip {
					y++
				}
				row++
			}
			if row > skip && y <= end {
				s.Text(used, y-1, k.Glyphs.More, k.Theme.Word(k.Theme.Muted))
			}
		}
	}
	return min(y, end)
}

// hits finds the query's matches that touch t[a:b] (a row shown; at most 16), searching only around it: a frame's
// search costs the bytes on the screen, not the lines' whole length.
func (v *LogView) hits(h *[16]int32, t []byte, a, b int) int {
	if !v.hasQ || v.nsq == 0 || a >= b {
		return 0
	}
	lo, hi := max(a-v.nsq+1, 0), min(b+v.nsq-1, len(t))
	nh := 0
	for p := lo; nh < len(h); {
		i := v.index(t[p:hi])
		if i < 0 {
			break
		}
		h[nh] = int32(p + i)
		nh++
		p += i + v.nsq
	}
	return nh
}

// whole is e, or where t[a:e] ends without a joiner that is there for what follows it: by itself the piece would show a '?'.
func whole(t []byte, a, e int) int {
	if k := e - 3; k > a && e < len(t) && t[k] == 0xe2 {
		s := unsafe.String(&t[a], e-a)
		if r, _ := utf8.DecodeRuneInString(s[k-a:]); r&^1 == 0x200c && !unseen.Kept(s, k-a, r) {
			return k
		}
	}
	return e
}

// span draws t[a:b] at (x, y): the head's part in hst, the rest plain, a match's bytes as what is selected.
func (v *LogView) span(s *draw.Screen, k *Look, x, y int, t []byte, a, b, head int, hst draw.Style, hits []int32) {
	nq := v.nsq
	for a < b {
		// the next boundary: the head's end, a match's start or end
		e := b
		st := k.Theme.Text
		if a < head {
			e, st = min(e, head), hst
		}
		in := false
		for _, h := range hits {
			hs, he := int(h), int(h)+nq
			if a >= hs && a < he {
				in, e = true, min(e, he)
			} else if hs > a {
				e = min(e, hs)
			}
		}
		if in {
			st = k.Theme.Selected
		}
		if e < b { // a boundary inside a cluster (a match's byte, a head fused with its body's mark): the cluster's end
			p := a
			for p < e {
				n, _, _ := draw.Next(unsafe.String(&t[p], b-p))
				p += n
			}
			e = p
		}
		x = s.TextBytes(x, y, t[a:whole(t, a, e)], st)
		a = e
	}
}
