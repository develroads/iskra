package ui

import (
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Bound is a widget with keys of the program's own: W has each event first, and what it ignores is looked up in Bind. So a
// letter typed into W's filter is text, whatever it is bound to. A Stack's hints and help have the keys of both, whether the
// Stack is round it or in it.
//
//	&ui.Bound{W: table, Bind: []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'q'}}, Hint: ui.Hint{Key: "q", Word: "quit"}}}}
//
// It is asked like W too: one round a question is a Prompt, and a step of a Flow (Flow.Answered takes either of them).
type Bound struct {
	W    Widget
	Bind []Binding
	// Do is what the keys of a Binding with this Act do; nil: they quit (Quit). Where it answers Quit or GaveUp, W is told as by
	// Ctrl-C, so that its last frame says so and a secret in it is wiped. Finished is an answer: W's, not a way to leave.
	Do func(act int) Result

	up *Bound // the one round it, of the last frame
}

// Height is W's (Widget).
func (b *Bound) Height(width int) (int, int) { return b.W.Height(width) }

// Draw draws W (Widget).
func (b *Bound) Draw(f *Frame) {
	b.up, f.held = f.held, b
	f.Draw(b.W, layout.Rect{W: f.W, H: f.H}, true)
	f.held = b.up
}

// Keys are W's, then its own (Keyed).
func (b *Bound) Keys(dst []Binding) []Binding { return append(keysIn(b.W, dst), b.Bind...) }

// Event gives ev to W, and to Do what W ignores and Bind has (Widget).
func (b *Bound) Event(ev term.Event) Result {
	if r := b.W.Event(ev); r != Ignored {
		return r
	}
	act, ok := Match(b.Bind, ev)
	if !ok {
		return Ignored
	}
	r := Quit
	if b.Do != nil {
		r = b.Do(act)
	}
	if r == Quit || r == GaveUp {
		b.W.Event(term.Event{Kind: term.KindKey, Key: 'c', Mod: term.ModCtrl})
	}
	return r
}

const errNoLine term.Error = "it can only be asked on a terminal that is drawn on"

// Line asks W line by line (Prompt); where W is none, it is an error.
func (b *Bound) Line(t *term.Term) error {
	if p, ok := b.W.(Prompt); ok {
		return p.Line(t)
	}
	return errNoLine
}

// Open is W's, if it has one (Opener).
func (b *Bound) Open() (done bool, err error) {
	if o, ok := b.W.(Opener); ok {
		return o.Open()
	}
	return false, nil
}

// Undo is W's, if it has one (Stepper).
func (b *Bound) Undo() {
	if s, ok := b.W.(Stepper); ok {
		s.Undo()
	}
}

// Wipe is W's, if it has one (Stepper).
func (b *Bound) Wipe() {
	if s, ok := b.W.(Stepper); ok {
		s.Wipe()
	}
}

// Said is W's, if it has one (Stepper).
func (b *Bound) Said() (question, answer string) {
	if s, ok := b.W.(Stepper); ok {
		return s.Said()
	}
	return "", ""
}

// What the hosts and a Flow ask of the package's own widgets, passed on: each answers as if W were there itself.

func (b *Bound) isFlow() bool {
	f, ok := b.W.(interface{ isFlow() bool })
	return ok && f.isFlow()
}

func (b *Bound) answered() bool {
	a, ok := b.W.(interface{ answered() bool })
	return !ok || a.answered()
}

func (b *Bound) none() {
	if n, ok := b.W.(interface{ none() }); ok {
		n.none()
	}
}

func (b *Bound) over(err error) {
	if o, ok := b.W.(interface{ over(err error) }); ok {
		o.over(err)
	}
}

func (b *Bound) rowsIn(cols, rows, least, want int) (int, bool) {
	if u, ok := b.W.(interface {
		rowsIn(cols, rows, least, want int) (int, bool)
	}); ok {
		return u.rowsIn(cols, rows, least, want)
	}
	return 0, false
}

// bare is w without what is Bound round it.
//
//go:noinline
func bare(w Widget) Widget {
	for {
		b, ok := w.(*Bound)
		if !ok {
			return w
		}
		w = b.W
	}
}
