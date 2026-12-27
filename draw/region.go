package draw

import (
	"sync"
	"unicode/utf8"

	"github.com/develroads/iskra/internal/unseen"
	"github.com/develroads/iskra/internal/winch"
	"github.com/develroads/iskra/term"
)

// Region is the in-place region: the last lines of the terminal,
// below the scrolling output, redrawn in place (progress bars), while lines printed through it (Print) scroll
// above. Only what changed is written (Screen); the cursor is hidden while the region lives and shown again
// after: Stop, a signal (term's guard: HideCursor is one of the modes it takes back, and the line ends), a
// panic (the caller defers Stop: a panic unwinds through it before the runtime prints), a stop and fg (term's
// Suspend shows it, fg hides it again, and the region is drawn anew below what the shell wrote).
//
// The region never corrupts what is above it: it moves the cursor only inside its own lines, it is never wider than
// the window less one column (no line reaches the last column, so none wraps on its own), and one taller than the
// window is clipped to it (never erased and drawn again in a loop: ink's flicker). Output written past it (another
// goroutine's fmt.Println to the same terminal) does break it: a program prints through Print while a region lives.
//
// Between frames the cursor stands on the region's first row. A resize is then no guess: whether the terminal rewrapped
// the region's rows or cut them, the region is erased from the cursor down and drawn again. A frame with a caret
// (Screen.Caret) has the cursor there instead, y rows down. After a resize the region is then erased from y rows above
// the cursor: never more than there are, so no line above it is ever lost; and all of them, but where a row above the
// caret was wider than the window became and the terminal rewrapped it (its first piece may stay above). A frame that a narrower
// window meets on its way is cut at the window's end (term.NoWrap), not wrapped over the rows below.
type Region struct {
	mu      sync.Mutex
	t       *term.Term
	s       *Screen
	winch   winch.Watcher
	tcols   int // the window's size, as last read
	trows   int
	resumes int
	on      bool
	fixed   [2]int // a test's window (0: the terminal's)
	text    []byte // Print's scratch (fixed)
}

// Region limits: a region is at most MaxRegionRows high and MaxRegionCols wide (a wider window draws it in its first
// MaxRegionCols columns). They size the slab NewRegion carves.
const (
	MaxRegionRows = 48
	MaxRegionCols = 512
)

// NewRegion is a region on t, or nil when t cannot draw one: not the rich rung, or its Out not a terminal (the plain
// rung, --json, CI, TERM=dumb, a pipe). Nothing is written until Start.
func NewRegion(t *term.Term) *Region {
	if t == nil || t.Out == nil || t.Mode.Rung != term.Rich || !term.IsTerminal(t.Out) {
		return nil
	}
	s := NewScreen(MaxRegionCols, MaxRegionRows)
	s.inline = true
	s.rows, s.shown, s.cy = 0, 0, 0
	s.Color = t.Mode.Color
	s.Rows = t.Mode.Rows
	return &Region{t: t, s: s, text: make([]byte, 0, 8<<10)}
}

// Start hides the cursor and begins the region on the cursor's line (the output before it ends with a new line).
func (r *Region) Start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.on {
		return
	}
	r.on = true
	r.t.Enable(term.HideCursor | term.NoWrap)
	// synchronized output where the program probed and found it; the region sends no probe of its own (it would
	// wait up to 100 ms for a terminal that does not answer, and read the input): its frames are a few lines
	r.s.Sync = r.t.Caps().Sync
	r.winch = winch.Watch() // before the size is read: one that comes between is not missed
	r.tcols, r.trows = r.size()
	r.resumes = r.t.Resumes()
	r.s.resumes = r.resumes
}

// Begin locks the region for a frame and gives the screen to draw it on, h rows high (clipped to the window and to
// MaxRegionRows) and as wide as the window less one column: the caller draws the whole frame (Clear first), then
// calls End. A window of another size, and a return from a stop, are applied here: they need no more than a frame. Where the program
// listens for SIGWINCH itself, the signal may reach it a moment before it reaches the region: a frame drawn at once may then be
// laid out for the old size (it is cut to the new one), and the next has the new one.
func (r *Region) Begin(h int) *Screen {
	r.mu.Lock()
	r.adapt()
	s := r.s
	s.Resize(r.width(), min(h, r.maxRows()))
	return s
}

// Room is how many columns a frame begun now has, and how many rows the window: a resize or a return from a stop is
// applied first, so that a frame's height can be chosen for the width it will have.
func (r *Region) Room() (cols, rows int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapt()
	return r.width(), r.trows
}

// End renders the frame drawn since Begin (only what changed is written) and unlocks.
func (r *Region) End() int {
	n := 0
	if r.on {
		r.fit() // the window changed since Begin?
		n = r.s.Render(r.t)
	}
	r.mu.Unlock()
	return n
}

// fit reads the window's size again before the frame there is, laid out for an earlier one, is drawn: where it changed
// the frame is drawn from the region's first row as it is, cut where it no longer fits; the next Begin gives the new
// width.
func (r *Region) fit() {
	if c, h := r.size(); c != r.tcols || h != r.trows {
		if r.s.shown > 0 {
			r.restart()
		}
		r.tcols, r.trows = c, h
	}
	r.s.Resize(r.s.cols, min(r.s.rows, r.maxRows()))
}

// Rows is how many rows a region can show now: the window's rows less one (a region the window's height would
// push its first line off the top as its cursor parks; clipped, never redrawn in a loop).
func (r *Region) Rows() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maxRows()
}

func (r *Region) maxRows() int { return min(max(r.trows-1, 1), MaxRegionRows) }

func (r *Region) width() int { return min(max(r.tcols-1, 1), MaxRegionCols) }

// Width is how many columns a frame has: the window's less one, as of the last frame (or Start).
func (r *Region) Width() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.width()
}

// adapt applies a resize and a return from a stop (the lock held).
func (r *Region) adapt() {
	if !r.on {
		return
	}
	changed := r.winch.Changed() || r.fixed[0] > 0
	if n := r.t.Resumes(); n != r.resumes && n%2 == 0 { // back from a stop (odd: one under way; its frames dropped)
		// the shell wrote below the region while the program was stopped; the cursor is on a fresh line: a new
		// region there (the old one stays above, as it was)
		r.resumes, r.s.resumes = n, n
		r.s.shown, r.s.cy, r.s.cx = 0, 0, -1
		r.s.Invalidate()
		changed = true // a window resized meanwhile told the shell, not this program
	}
	if !changed {
		return
	}
	c, h := r.size()
	if c == r.tcols && h == r.trows {
		return
	}
	if r.s.shown > 0 {
		r.restart()
	}
	r.tcols, r.trows = c, h
}

func (r *Region) size() (int, int) {
	if r.fixed[0] > 0 {
		return r.fixed[0], r.fixed[1]
	}
	return size(r.t)
}

// size is t's window, 80 by 24 where it says none (a pseudo-terminal never sized).
func size(t *term.Term) (int, int) {
	c, h, err := t.Size()
	if err != nil || c <= 0 || h <= 0 {
		return 80, 24
	}
	return c, h
}

// restart erases the region as the window shows it now and makes it new, from its first row, where the cursor stands
// between frames: however the terminal placed the other rows (rewrapped, cut), they are below it. Rows a terminal
// pushed into its history (the region, rewrapped, taller than the window) cannot be reached: their copy stays there.
func (r *Region) restart() {
	s := r.s
	b := s.up(s.sgr(s.hide(s.out[:0]), Style{}))
	b = eraseDown(b)
	s.shown, s.cy, s.cx = 0, 0, -1
	r.write(b)
	s.out = b[:0]
	s.Invalidate()
}

// Print writes text above the region (lines that scroll: a log, a step's words): the region is erased, the text
// written (sanitized: a control byte is '?', escape sequences dropped whole; it ends with a new line), and the region
// drawn again below it, all under the region's lock (no frame between). Without a region started it writes the text
// sanitized the same way.
func (r *Region) Print(text []byte) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on {
		r.writeSafe(text)
		return
	}
	r.adapt()
	r.fit()
	s := r.s
	b := s.out[:0]
	if s.Sync {
		b = append(b, "\x1b[?2026h"...)
	}
	b = s.hide(b)
	if s.shown > 0 {
		b = s.move(b, 0, 0)
		b = s.sgr(b, Style{})
		b = eraseDown(b)
	} else {
		b = s.sgr(b, Style{})
	}
	s.shown, s.cy, s.cx = 0, 0, -1
	r.write(b)
	r.t.Disable(term.NoWrap) // the text wraps as any output does; the region's rows do not
	r.writeSafe(text)        // the text scrolls: not positional, never dropped (only the erase before it is)
	r.t.Enable(term.NoWrap)
	s.Invalidate()
	for y := 0; y < s.rows; y++ {
		s.tlo[y], s.thi[y] = 0, int32(s.cols)
	}
	s.out = b[:0]
	n := s.Render(r.t)
	if s.Sync && n == 0 {
		r.write(syncOff)
	}
}

// Stop ends the region: kept, its last frame stays and the output goes on below it; else it is erased and the
// output goes on where it began. The cursor is shown again. A nil region does nothing.
func (r *Region) Stop(keep bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked(keep, false)
}

// Abort is Stop from inside a frame (between Begin and End, the lock held): a panic's way out of a frame. The last
// frame on the terminal stays; the cursor is shown; the lock is let go.
func (r *Region) Abort() {
	r.stopLocked(true, true)
	r.mu.Unlock()
}

// stopLocked: torn says that the frame there is was being drawn (Abort): it is not drawn again.
func (r *Region) stopLocked(keep, torn bool) {
	if !r.on {
		return
	}
	r.winch.Stop()
	s := r.s
	if c, h := r.size(); s.shown > 0 && (c != r.tcols || h != r.trows) {
		if keep && !torn {
			r.fit()
			s.Render(r.t)
		} else {
			r.restart()
		}
	}
	r.on = false
	b := s.hide(s.out[:0])
	if keep && s.shown > 0 {
		b = s.move(b, 0, s.shown-1)
		b = s.sgr(b, Style{})
		b = append(b, '\n')
	} else if s.shown > 0 {
		b = s.move(b, 0, 0)
		b = s.sgr(b, Style{})
		b = eraseDown(b)
	}
	s.shown, s.cy, s.cx = 0, 0, -1
	r.write(b)
	s.out = b[:0]
	s.Resize(s.cols, 0) // started again, it begins with nothing: a Print before its first frame draws no old one
	r.t.Disable(term.HideCursor | term.NoWrap)
}

// writeSafe writes text sanitized, ending with a new line, in pieces of the scratch's size cut where nothing is
// split: after a new line, else before an escape sequence or a rune that would straddle the cut.
func (r *Region) writeSafe(text []byte) {
	for len(text) > 0 {
		k := cutAt(text, cap(r.text)/2-4)
		w := term.AppendSafe(r.text[:0], text[:k], term.Tab|term.Newline|term.Strip)
		text = text[k:]
		if len(text) == 0 && (len(w) == 0 || w[len(w)-1] != '\n') {
			w = append(w, '\n')
		}
		r.t.Write(returns(w))
	}
}

// returns puts a carriage return before each new line of w, in place: a raw terminal's new line only goes down, and to any other the
// return is nothing new.
func returns(w []byte) []byte {
	n := 0
	for _, c := range w {
		if c == '\n' {
			n++
		}
	}
	i := len(w)
	for range n {
		w = append(w, 0)
	}
	for j := len(w); n > 0; {
		i, j = i-1, j-1
		if w[j] = w[i]; w[i] == '\n' {
			j--
			w[j] = '\r'
			n--
		}
	}
	return w
}

// cutAt is where text's first piece of at most max bytes ends: all of it when it fits; else after the last new line
// in it; else before an escape that starts in its last 1 KiB (a sequence is never cut; an OSC 8 link's URL is long),
// and never inside a rune, nor beside a joiner or its like, which the sanitizer asks what stands there.
func cutAt(text []byte, max int) int {
	if len(text) <= max {
		return len(text)
	}
	for k := max; k > 0; k-- {
		if text[k-1] == '\n' {
			return k
		}
	}
	k := max
	for i := max - 1; i >= 0 && i >= max-1024; i-- {
		if text[i] == 0x1b {
			k = i
			break
		}
	}
	for k > 0 && (text[k]&0xc0 == 0x80 || onOther(utf8.DecodeRune(text[k:])) || onOther(utf8.DecodeLastRune(text[:k]))) {
		k--
	}
	if k == 0 { // an escape at the start that runs past the piece: cut it at max (the sanitizer drops its rest)
		k = max
	}
	return k
}

// onOther is whether r is a character that nobody sees, which may need those beside it.
//
//go:noinline
func onOther(r rune, _ int) bool {
	return r >= 0xa0 && !unseen.Plain(r)
}

var (
	syncOff = []byte("\x1b[?2026l")
)

// write writes what the region draws in place: dropped once a stop began since its positions were laid out.
func (r *Region) write(b []byte) { r.t.WriteIn(b, r.resumes, r.s.below(), r.s.cols) }
