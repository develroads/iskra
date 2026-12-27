package ui

import (
	"strings"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// question is what every question has, whatever it asks: its mark on the rail, its title, the keys that work below it, and
// once it has ended the two rows that stay: the question and what was said. A widget draws only what is between.
//
//	◆  Which region?          ▲  What to add?           ◇  Which region?
//	│  ● Frankfurt            │  □ Tests                │  Frankfurt
//	╰  enter select           ╰  Choose at least 1
type question struct {
	state stepState
	said  string // the answer; or why it was refused
	room  int    // the columns of its words, last time
}

type stepState uint8

const (
	stepOpen stepState = iota
	stepRefused
	stepAnswered
	stepGivenUp
)

const (
	stepX    = 3  // where the content begins, beside the rail
	proseMax = 80 // words are broken before this column
	saidMax  = 3  // the rows an answer keeps at most
)

func (s *question) ended() bool { return s.state >= stepAnswered }

// over is the end it had: a widget gives it to every event after, and nothing changes any more.
func (s *question) over() (Result, bool) {
	switch s.state {
	case stepAnswered:
		return Finished, true
	case stepGivenUp:
		return GaveUp, true
	}
	return Ignored, false
}

// reopen is the question asked again, with what was marked as it was.
//
//go:noinline
func (s *question) reopen() { s.state, s.said = stepOpen, "" }

// keys appends those that do something now to dst: once it has ended, every key only ends it again, and none is named.
func (s *question) keys(dst, b []Binding) []Binding {
	if s.ended() {
		return append(dst, anyKey[:]...)
	}
	return append(dst, b...)
}

// answer, giveUp, end and reopen are called from many places, once a question: written into each they make a program bigger (TestSize).
//
//go:noinline
func (s *question) answer(a string) Result {
	s.state, s.said = stepAnswered, a
	return Finished
}

//go:noinline
func (s *question) giveUp() Result { return s.end("cancelled") }

// says is q with its answer, for one row (Stepper's Said).
func (s *question) says(q string) (question, answer string) {
	if s.state != stepAnswered {
		return "", ""
	}
	return q, s.said
}

// end ends it without an answer, and says why.
//
//go:noinline
func (s *question) end(why string) Result {
	s.state, s.said = stepGivenUp, why
	return GaveUp
}

func (s *question) refuse(why string) Result {
	s.state, s.said = stepRefused, why
	return Used
}

// typed is that a key was taken: what was refused may be put right now.
func (s *question) typed() Result {
	if s.state == stepRefused {
		s.state, s.said = stepOpen, ""
	}
	return Used
}

// height is a question's with least to want rows between its title and its foot; once ended, what stays of it.
func (s *question) height(q string, width, least, want int) (int, int) {
	s.room = proseRoom(width)
	n := wrapRows(q, s.room) + s.footRows(width)
	if s.ended() {
		return n, n
	}
	return n + least, n + want
}

func (s *question) footRows(width int) int {
	if s.state == stepOpen {
		return 1
	}
	n := wrapRows(s.said, proseRoom(width))
	if s.ended() {
		n = min(n, saidMax)
	}
	return n
}

// draw draws all of it but what is between, whose first row and number of rows it returns: none once it has ended, or
// where the window has no room. least as in between; at, if any, stands before the hints of keys.
func (s *question) draw(f *Frame, q string, least int, keys []Binding, at []byte) (y, rows int) {
	t, g := f.Look.Theme, f.Look.Glyphs
	mark, ms, qs := g.Active, t.Accent, t.Text
	qs.Attr |= draw.Bold
	switch s.state {
	case stepRefused:
		mark, ms = g.Warn, t.Warn
	case stepAnswered:
		mark, ms, qs = g.Answered, t.Muted, t.Word(t.Muted)
	case stepGivenUp:
		mark, ms, qs = g.Cancelled, t.Muted, t.Word(t.Muted)
	}
	room := proseRoom(f.W)
	if s.ended() {
		n := f.wrap(0, f.H, room, q, qs)
		f.S.Text(0, 0, mark, ms)
		for i := 1; i < n; i++ {
			f.S.Text(0, i, g.Rail, t.Border)
		}
		as := t.Text // the answer is what is read again, not the question
		if s.state == stepGivenUp {
			as = t.Word(t.Muted)
		}
		for i := range f.wrap(n, min(f.H-n, saidMax), room, s.said, as) {
			f.S.Text(0, n+i, g.Rail, t.Border)
		}
		return 0, 0
	}
	top, rows := s.between(f, q, least)
	foot := max(f.H-top-rows, 0)
	f.wrap(0, top, room, q, qs)
	f.S.Text(0, 0, mark, ms)
	for i := 1; i < f.H-1; i++ {
		f.S.Text(0, i, g.Rail, ms)
	}
	if f.H > 1 {
		f.S.Text(0, f.H-1, g.RailEnd, ms)
	}
	switch {
	case foot == 0:
	case s.state == stepRefused:
		f.wrap(f.H-foot, foot, room, s.said, t.Word(t.Warn))
	case f.Focus: // the keys work here and nowhere else
		x := stepX
		if len(at) > 0 && x+draw.WidthBytes(at) <= f.W {
			x = f.S.TextBytes(x, f.H-1, at, t.Word(t.Muted))
		}
		f.dotHints(x, f.H-1, keys)
	}
	return top, rows
}

// between is where what a widget draws itself begins, and its rows: the least it needs go before the foot, and a row of
// the question before them.
func (s *question) between(f *Frame, q string, least int) (y, rows int) {
	if s.ended() {
		return 0, 0
	}
	foot := min(s.footRows(f.W), max(f.H-1-least, 0))
	y = min(wrapRows(q, proseRoom(f.W)), max(f.H-foot-least, 1))
	return y, max(f.H-foot-y, 0)
}

//
//go:noinline
func proseRoom(width int) int { return max(min(width, proseMax)-stepX, 1) }

// wrap draws t beside the rail from row y in at most rows rows, the last cut where that is too few, and returns how many
// it took.
func (f *Frame) wrap(y, rows, room int, t string, st draw.Style) int {
	n := 0
	for ; n < rows; n++ {
		line, rest := breakLine(t, room)
		if n == rows-1 && rest != "" {
			line, rest = t, ""
		}
		f.Text(stepX, y+n, room, line, st)
		if t = rest; t == "" {
			return n + 1
		}
	}
	return n
}

// wrapRows is how many rows t takes in room columns (one for no text).
func wrapRows(t string, room int) int {
	for n := 1; ; n++ {
		if _, t = breakLine(t, room); t == "" {
			return n
		}
	}
}

// breakLine is what of t stands on a line of room columns, broken at a space where there is one, and what is left.
func breakLine(t string, room int) (line, rest string) {
	n, _ := draw.SafeFit(t, room)
	if n == len(t) {
		return t, ""
	}
	if n == 0 { // a cluster wider than the room
		n, _, _ = draw.Next(t)
	}
	if t[n:] != "" && t[n] != ' ' {
		if i := strings.LastIndexByte(t[:n], ' '); i > 0 {
			n = i
		}
	}
	return t[:n], strings.TrimLeft(t[n:], " ")
}

// cancels: Esc, and Ctrl-C so that the last frame says so (Ask then ends with ErrInterrupted).
var cancels = [4]Stroke{{Key: term.KeyEscape}, {Key: 'c', Mod: term.ModCtrl}}
