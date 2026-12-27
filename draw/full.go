package draw

import (
	"sync"

	"github.com/develroads/iskra/internal/winch"
	"github.com/develroads/iskra/term"
)

// Full is the full screen: the alternate screen, the whole
// window drawn by one Screen (absolute moves), only what changed written. The terminal's main screen, its
// scrollback and the cursor are left as they were and come back whole after: Stop, a signal (term's
// guard: AltScreen and HideCursor are modes it takes back), a panic (the caller defers Stop, or Abort inside a
// frame), and a stop (Ctrl-Z: term's Suspend leaves the alternate screen; fg enters it again and the next frame
// draws the screen whole). A frame drawn while a stop is under way, or laid out before one, is dropped
// (term.WriteIn), never written over the shell's screen.
//
// The grids are carved once (NewFull) for MaxFullCols by MaxFullRows; a larger window is drawn in its top-left
// MaxFullCols by MaxFullRows cells (the rest left blank).
type Full struct {
	mu    sync.Mutex
	t     *term.Term
	s     *Screen
	winch winch.Watcher
	tcols int
	trows int
	again bool // Repaint: the size is read anew
	on    bool
}

// Full screen limits: the slab NewFull carves (two grids of 16-byte cells: 2 MiB, and 256 KiB of change list).
const (
	MaxFullCols = 512
	MaxFullRows = 128
)

// NewFull is a full screen on t, or nil when t cannot draw one: not the rich rung, or its Out not a terminal (the
// plain rung, --json, CI, TERM=dumb, a pipe). Nothing is written until Start.
func NewFull(t *term.Term) *Full {
	if t == nil || t.Out == nil || t.Mode.Rung != term.Rich || !term.IsTerminal(t.Out) {
		return nil
	}
	s := NewScreen(MaxFullCols, MaxFullRows)
	s.fenced = true
	s.Color = t.Mode.Color
	s.Rows = t.Mode.Rows
	return &Full{t: t, s: s}
}

// Start enters the alternate screen with the cursor hidden; the first frame draws it whole.
func (f *Full) Start() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.on {
		return
	}
	f.on = true
	f.t.Enable(term.HideCursor | term.AltScreen)
	f.s.Sync = f.t.Caps().Sync
	f.winch = winch.Watch() // before the size is read: one that comes between is not missed
	f.tcols, f.trows = size(f.t)
	f.s.resumes = f.t.Resumes()
	f.s.Resize(f.tcols, f.trows)
	f.s.Invalidate()
}

// Begin locks the screen for a frame and gives it, as large as the window (within the limits): the caller draws
// the whole frame (Clear first), then calls End. A window of another size, and a return from a stop, are applied
// here: they need no more than a frame.
func (f *Full) Begin() *Screen {
	f.mu.Lock()
	f.adapt()
	return f.s
}

// End renders the frame drawn since Begin (only what changed is written) and unlocks. It returns the bytes written.
func (f *Full) End() int {
	n := 0
	if f.on {
		n = f.s.Render(f.t)
	}
	f.mu.Unlock()
	return n
}

// Repaint makes the next frame read the window's size anew and draw every row whole (Ctrl-L: the person says the screen is not what
// was drawn). A program that listens for SIGWINCH itself calls it before the frame it draws for that: the signal may reach the program
// a moment before it reaches the screen, whose frame would have the old size until the next one.
func (f *Full) Repaint() {
	f.mu.Lock()
	f.again = true
	f.s.Invalidate()
	f.mu.Unlock()
}

// adapt applies a return from a stop and a resize (the lock held).
func (f *Full) adapt() {
	if !f.on {
		return
	}
	changed := f.winch.Changed() || f.again
	f.again = false
	if n := f.t.Resumes(); n != f.s.resumes && n%2 == 0 { // back from a stop: fg entered the alternate screen anew
		f.s.resumes = n
		f.s.Invalidate()
		changed = true // a window resized meanwhile told the shell, not this program
	}
	if !changed {
		return
	}
	c, h := size(f.t)
	if c == f.tcols && h == f.trows {
		return
	}
	f.tcols, f.trows = c, h
	f.s.Resize(c, h)
	f.s.Invalidate() // the terminal reflowed or cut what it showed: every row drawn whole
}

// Stop leaves the full screen: the main screen and the cursor as they were. A nil Full does nothing.
func (f *Full) Stop() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopLocked()
}

// Abort is Stop from inside a frame (between Begin and End, the lock held): a panic's way out of a frame.
func (f *Full) Abort() {
	f.stopLocked()
	f.mu.Unlock()
}

func (f *Full) stopLocked() {
	if !f.on {
		return
	}
	f.on = false
	f.winch.Stop()
	f.t.Disable(term.AltScreen | term.HideCursor)
}

// Stats are the screen's counters.
func (f *Full) Stats() Stats {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.s.stats
}

// AppendRow appends row y of the frame being drawn (the back grid) as text: each cell's cluster, a wide cell's
// right half skipped, the row's blank end left out. For tests, and for a program that mirrors its screen as text.
func (s *Screen) AppendRow(dst []byte, y int) []byte {
	if y < 0 || y >= s.rows {
		return dst
	}
	row := s.back[y*s.stride : y*s.stride+s.cols]
	n := len(row)
	for n > 0 && row[n-1].n == 1 && row[n-1].t[0] == ' ' {
		n--
	}
	for x := 0; x < n; x++ {
		c := &row[x]
		if c.w == 0 {
			continue
		}
		dst = s.glyph(dst, c)
	}
	return dst
}

// AppendStyled appends row y of the frame being drawn as AppendRow does, with its styles as escapes and none left on
// at its end: a line for a program to print as any other, that stays in the terminal's history. Between frames only.
func (s *Screen) AppendStyled(dst []byte, y int) []byte {
	if y < 0 || y >= s.rows {
		return dst
	}
	row := s.back[y*s.stride : y*s.stride+s.cols]
	n := len(row)
	for n > 0 && row[n-1].n == 1 && row[n-1].t[0] == ' ' && row[n-1].bg == 0 && row[n-1].attr&(Underline|Reverse|Strike) == 0 {
		n--
	}
	was := s.cur
	s.cur = Style{}
	for x := 0; x < n; x++ {
		c := &row[x]
		if c.w == 0 {
			continue
		}
		dst = s.sgr(dst, Style{Fg: c.fg, Bg: c.bg, Attr: c.attr})
		dst = s.glyph(dst, c)
	}
	dst = s.sgr(dst, Style{})
	s.cur = was
	return dst
}
