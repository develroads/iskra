package ui

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Work is what comes after the questions, on the same rail: a board of what is being done, and the closing lines. It is
// drawn again at the spinner's pace until it has ended, whatever the board was told meanwhile. Where End is not called,
// While closes the rail: with its error, or with nothing more to say. (A command that asks nothing has Start, for a Multi alone.)
//
//	work := &ui.Work{Board: ui.NewMulti()}
//	err := h.While(work, func(ctx context.Context) error {
//		id := work.Board.Spin("Install", 0, ui.Now())
//		...
//		work.Board.End(id, ui.Done, "", ui.Now())
//		work.End(ui.Done, "Created my-app", "cd my-app")
//		return nil
//	})
//
// Below a Flow, or a question asked alone, it goes on with the rail, by a row of it first. A line of the board that is
// indented stands beside the rail, one that is not has its mark on it, as a question has.
type Work struct {
	Board *Multi

	mu    sync.Mutex
	state State // Running, until End
	lines []string
	ended bool
	left  bool // Ctrl-C
	run   Ease // the light down the rail: as the work begins, and as a line of it ends
	ends  int  // 1 + the lines that have ended
}

// End ends the rail with lines, the first of them what became of it. It may be called from any goroutine, once the
// board's lines have ended.
func (w *Work) End(st State, lines ...string) {
	w.mu.Lock()
	w.state, w.lines, w.ended = st, lines, true
	w.mu.Unlock()
}

// over is how While ended (Inline).
func (w *Work) over(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ended = true; len(w.lines) > 0 {
		return
	}
	switch {
	case errors.Is(err, ErrInterrupted) || errors.Is(err, ErrGivenUp) || errors.Is(err, context.Canceled):
		w.left = true
	case err != nil:
		why, _, _ := strings.Cut(err.Error(), "\n")
		w.state, w.lines, w.left = Failed, []string{why}, false
	case !w.left && w.state == Running:
		w.state = Done
	}
}

// closing is the closing lines there are.
func (w *Work) closing() []string {
	if len(w.lines) == 0 && w.left {
		return cancelledLine[:]
	}
	return w.lines
}

// bare is that the rail only ends.
func (w *Work) bare() bool { return w.ended && len(w.closing()) == 0 }

var cancelledLine = [...]string{"cancelled"}

// Height is all of it (Widget).
func (w *Work) Height(width int) (int, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 1 + w.Board.Lines()
	if c := w.closing(); len(c) > 0 {
		n += 1 + closingRows(c, width) + 2*b2i(w.apart()) // a row before what to do next, and one after
	} else if w.bare() {
		n++
	}
	return n, n
}

// apart is whether what follows the first of the closing lines stands by itself: what to do next, to be copied.
func (w *Work) apart() bool { return w.state == Done && len(w.lines) > 1 }

func closingRows(lines []string, width int) int {
	n := 0
	for _, l := range lines {
		n += wrapRows(l, proseRoom(width))
	}
	return n
}

// Draw draws the board and below it the closing lines, which go before the board where there is no room for both
// (Widget).
func (w *Work) Draw(f *Frame) {
	w.mu.Lock()
	defer w.mu.Unlock()
	t, g := f.Look.Theme, f.Look.Glyphs
	c, end, gap := w.closing(), 0, 0
	if len(c) > 0 {
		if spare := f.H - 1 - closingRows(c, f.W) - w.Board.Lines(); w.apart() && spare > 0 {
			gap = 1
			end = b2i(spare > 2) // empty, before what the shell writes
		}
		end = min(1+gap+end+closingRows(c, f.W), f.H)
	} else if w.bare() {
		end = 1
	}
	m := w.Board
	m.lock()
	n := m.n
	top := 0
	if n+end < f.H {
		top = 1
	}
	rows := min(n, f.H-end-top)
	for y := range top + rows {
		f.S.Text(0, y, g.Rail, t.Border)
	}
	if rows > 0 {
		was := f.S.Enter(layout.Rect{Y: top, W: f.W, H: rows})
		look := m.look
		m.look = f.Look
		m.Draw(f.S, rows, f.Now)
		m.look = look
		f.S.Leave(was)
	}
	if n := 1 + m.overs(); n > w.ends {
		w.ends = n
		w.run.Set(0)
	}
	f.runs(0, top+rows-1, f.light(&w.run, 1, 2*Slow))
	// a line may begin at any time until the end is told, and nobody else asks for a frame then
	moving := !w.ended || m.animated()
	m.unlock()
	if moving {
		f.Again(f.Now + int64(f.Look.tick(f.Now)))
	}
	if end == 0 {
		return
	}
	y := top + rows
	if len(c) > 0 && end > gap+closingRows(c, f.W) {
		f.S.Text(0, y, g.Rail, t.Border)
		y++
	}
	mark, ms := g.RailEnd, t.OK
	switch {
	case len(w.lines) == 0 && w.left:
		mark, ms = g.Cancelled, t.Muted
	case w.state == Failed:
		mark, ms = g.Fail, t.Fail
	case w.state != Done:
		mark, ms = g.Cancelled, t.Muted
	}
	f.S.Text(0, y, mark, ms)
	wide := 0
	for _, l := range c[min(1, len(c)):] {
		wide = min(max(wide, draw.SafeWidth(l)), proseRoom(f.W))
	}
	for i, l := range c {
		st := t.Text
		if i == 0 {
			st.Attr |= draw.Bold
		} else if w.apart() && f.filled() { // one quiet block
			if i == 1 {
				y += gap
			}
			f.S.FillRect(layout.Rect{X: stepX - 1, Y: y, W: wide + 2, H: min(wrapRows(l, proseRoom(f.W)), f.H-y)}, " ", t.Surface)
			st = t.Surface
		} else if i == 1 {
			y += gap
		}
		y += f.wrap(y, f.H-y, proseRoom(f.W), l, st)
	}
}

// Keys are none (Keyed).
func (w *Work) Keys(dst []Binding) []Binding { return dst }

// Event takes nothing but Ctrl-C, to say so in the last frame where the program does not (Widget).
func (w *Work) Event(ev term.Event) Result {
	if ev.Kind == term.KindKey && ev.Type != term.Release && ctrlC(ev) {
		w.mu.Lock()
		w.left = true
		w.mu.Unlock()
	}
	return Ignored
}
