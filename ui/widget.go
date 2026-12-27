package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Widget is what the hosts run: Ask in place, below a command's output, and Run on the full screen. A host never calls
// two of its methods at once, so a widget needs no lock of its own unless the program changes it from elsewhere (then:
// Full.Do).
type Widget interface {
	// Height is how many rows the widget needs at least, and how many it would like, at this width. The full screen
	// does not ask: it gives what there is.
	Height(width int) (min, want int)
	// Draw draws the widget on f, all of it, from (0, 0). It is called for every frame: nothing in it allocates.
	Draw(f *Frame)
	// Event is a key, a paste or the mouse (X and Y as Draw's, from 0), which only comes where the program asked for it: Run.
	Event(ev term.Event) Result
}

// Keyed is a Widget that tells its keys as they are now: its tables, and those of what has the focus within it before its own,
// since that sees a key first. A Stack makes its hints and its help of them. While text is typed, a Binding with Text is among
// them. Of a widget that is not Keyed nothing is known, so no key is named while it has the focus; one that takes no key has a
// Keys that returns dst.
type Keyed interface {
	Keys(dst []Binding) []Binding // dst with them appended
}

// Opener is a Widget that is told, by each Ask, that it is about to be asked: also a second time, when it begins again
// from what it holds. done: there is nothing to ask, nothing is drawn or read, and Ask returns err.
type Opener interface {
	Open() (done bool, err error)
}

// Stepper is what a Prompt may have beside, for a Flow that it is a step of: all of the package's have it. Without it a step
// is only asked again: the program sees by Flow.Answered that an answer counts no more.
type Stepper interface {
	// Undo: what it answered counts no more, and its next key is a first one. It is called before each asking, also when the
	// flow goes back to it, and when the flow goes back past it. What was marked or typed may be there again when it is asked again, but no secret.
	Undo()
	// Wipe: the flow was given up. A secret is wiped; what is drawn stays as it is.
	Wipe()
	// Said is the question and its answer for one row, where the window is small; no question: it is drawn as ever.
	// It is called in every frame of a small window, up to twice, and does not allocate.
	Said() (question, answer string)
}

// Result is what a widget made of an event.
type Result uint8

const (
	Ignored  Result = iota // not the widget's: who holds it may use it (Tab)
	Used                   // the widget may look different now
	Finished               // answered: the host ends
	GaveUp                 // given up: the host ends
	Quit                   // left, by a key such as q: Run ends with 0; a question or work in place is given up
)

// Frame is one drawing of a widget: where, how it looks, and the time.
type Frame struct {
	S     *draw.Screen // its (0, 0) is the widget's, and nothing lands outside W by H
	W, H  int
	Look  Look  // whole: its Theme and Glyphs are never nil
	Now   int64 // the board's clock (Now), or a test's
	Focus bool  // the keys go to this widget
	next  *int64
	back  bool   // Shift-Tab goes to the question before (a Flow's): Hints says so
	told  bool   // a Stack shows the keys, and has the help: a pane's own are not wanted
	x, y  int    // where (0, 0) is on the screen
	held  *Bound // what holds the widget has these keys behind it
	hot   *hot   // a Toast's: what it may not cover
	slot  *slot  // room beside the title of the pane this is in
}

// hot is where what has the keys was drawn; over: it is a Stack's, over its base.
type hot struct {
	r    layout.Rect
	over bool
}

// slot is the right end of a pane's title: the first widget drawn in the pane that has a place to tell, 4 of 40, tells it there, and
// needs no row of its own for it.
type slot struct {
	b     [64]byte
	n     int
	room  int
	taken bool
}

// tell puts t beside the pane's title, where there is one with room for it and nobody was there before, and only where the hints are
// told elsewhere: they need the row.
func (f *Frame) tell(t []byte) bool {
	s := f.slot
	if s == nil || s.taken || !f.told || len(t) > s.room || len(t) > len(s.b) {
		return false
	}
	s.n, s.taken = copy(s.b[:], t), true
	return true
}

// NewFrame is a frame over all of s, for a program that draws a widget itself (a test, a picture). What look leaves out
// (nil: all of it) is the default's; on a screen without colour the theme is the one that tells everything by attributes.
func NewFrame(s *draw.Screen, look *Look, now int64) Frame {
	w, h := s.Size()
	return Frame{S: s, W: w, H: h, Look: lookOn(s, look), Now: now, Focus: true}
}

// Again asks for another frame at the time at, for what moves. A widget that does not ask is drawn when something
// happened, and never on a clock.
func (f *Frame) Again(at int64) {
	if f.next != nil && at < *f.next {
		*f.next = at
	}
}

// Caret puts the terminal's own cursor at (x, y), shown: where typed text goes. Only the widget with the focus has it;
// without a call the cursor is hidden.
func (f *Frame) Caret(x, y int) {
	if f.Focus {
		f.S.Caret(x, y)
	}
}

// Clock makes *next the time of the next frame asked for (Again), for a host of the program's own.
func (f *Frame) Clock(next *int64) { f.next = next }

// Draw draws w in the part r of f; focus says whether the keys go to it (never where f has them not).
func (f *Frame) Draw(w Widget, r layout.Rect, focus bool) {
	r = r.Intersect(layout.Rect{W: f.W, H: f.H})
	if r.W <= 0 || r.H <= 0 {
		return
	}
	in := *f
	in.W, in.H, in.Focus = r.W, r.H, f.Focus && focus
	in.x, in.y = f.x+r.X, f.y+r.Y
	if in.hot != nil && in.Focus {
		in.hot.r = layout.Rect{X: in.x, Y: in.y, W: r.W, H: r.H}
	}
	if in.told {
		_, in.told = w.(Keyed)
	}
	was := f.S.Enter(r)
	*f, in = in, *f // the frame there is, lent: nothing new for the heap
	w.Draw(f)
	*f = in
	f.S.Leave(was)
}

// Text draws t at (x, y), cut with the look's mark where it is longer than room cells, and returns the column after.
func (f *Frame) Text(x, y, room int, t string, st draw.Style) int {
	return textCut(f.S, &f.Look, x, y, room, t, st)
}
