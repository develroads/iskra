// Package testkit runs a ui.Widget in a test without a terminal: keys, the mouse, a paste, a window that changes and a
// clock moved by hand go in, and what a person would see comes out as text, or as a golden file.
//
//	s := testkit.InPlace(w, 80, 24)
//	s.Type("my-app")
//	s.Key(term.KeyEnter)
//	if s.Result != ui.Finished { ... }
//	s.Golden(t, "testdata/name.golden")
package testkit

import (
	"bytes"
	"math"
	"os"
	"strings"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

// Stage is a widget on a window that is not there. Its fields may be changed between calls.
type Stage struct {
	W          ui.Widget
	Look       ui.Look
	Color      bool // false: as with NO_COLOR
	Cols, Rows int  // the window
	Now        int64
	// Result is the last event's; once it is ui.Finished, ui.GaveUp or ui.Quit the widget has no more events.
	Result  ui.Result
	inPlace bool
}

// InPlace is w asked in a window of cols by rows, as ui.Ask does it: as high as ui.AskRows says, a column less wide.
func InPlace(w ui.Widget, cols, rows int) *Stage {
	s := Full(w, cols, rows)
	s.inPlace = true
	if o, ok := w.(ui.Opener); ok {
		if done, err := o.Open(); done && err == nil {
			s.Result = ui.Finished
		} else if done {
			s.Result = ui.GaveUp
		}
	}
	return s
}

// Full is w on a full screen of cols by rows.
func Full(w ui.Widget, cols, rows int) *Stage {
	return &Stage{W: w, Look: ui.Look{Theme: &ui.Dark, Glyphs: &ui.Unicode}, Color: true, Cols: cols, Rows: rows}
}

// Key presses k with the modifiers given.
func (s *Stage) Key(k term.Key, mod ...term.Mod) ui.Result {
	ev := term.Event{Kind: term.KindKey, Key: k}
	for _, m := range mod {
		ev.Mod |= m
	}
	return s.Event(ev)
}

// Type types t, a key a rune.
func (s *Stage) Type(t string) ui.Result {
	for _, r := range t {
		s.Key(term.Key(r))
	}
	return s.Result
}

// Paste pastes the pieces, one after another as a terminal's reads give them: anywhere, also inside a character.
// (Bracketed: a paste is never keys.)
func (s *Stage) Paste(pieces ...string) ui.Result {
	s.Event(term.Event{Kind: term.KindPasteStart})
	for _, t := range pieces {
		b := []byte(t)
		s.Event(term.Event{Kind: term.KindPaste, Data: b})
		clear(b) // the event's bytes are the host's: a widget that keeps them is found out
	}
	return s.Event(term.Event{Kind: term.KindPasteEnd})
}

// Click presses and lets go the mouse's first button at column x of row y.
func (s *Stage) Click(x, y int) ui.Result {
	s.Event(term.Event{Kind: term.KindMouse, X: x, Y: y})
	return s.Event(term.Event{Kind: term.KindMouse, Type: term.Release, X: x, Y: y})
}

// Event draws the widget (as a person sees it before answering) and gives it ev, unless it has ended.
func (s *Stage) Event(ev term.Event) ui.Result {
	if s.Result == ui.Finished || s.Result == ui.GaveUp || s.Result == ui.Quit {
		return s.Result
	}
	s.draw()
	s.Result = s.W.Event(ev)
	return s.Result
}

func (s *Stage) draw() *draw.Screen {
	cols, rows := s.Cols, s.Rows
	if s.inPlace {
		cols = min(max(cols-1, 1), draw.MaxRegionCols)
		rows = ui.AskRows(s.W, cols, rows)
	}
	c := draw.NewScreen(cols, rows)
	c.Color = s.Color
	f := ui.NewFrame(c, &s.Look, s.Now)
	s.W.Draw(&f)
	return c
}

// Text is what is seen now, a line a row, blank ends cut.
func (s *Stage) Text() string { return s.lines((*draw.Screen).AppendRow) }

// Caret is where the widget has the terminal's cursor; ok false: hidden.
func (s *Stage) Caret() (x, y int, ok bool) { return s.draw().Cursor() }

// Styled is Text with its colours and attributes, as escape sequences.
func (s *Stage) Styled() string { return s.lines((*draw.Screen).AppendStyled) }

func (s *Stage) lines(row func(*draw.Screen, []byte, int) []byte) string {
	c := s.draw()
	_, rows := c.Size()
	var b []byte
	for y := range rows {
		b = append(row(c, b, y), '\n')
	}
	return string(b)
}

// Frames draws one frame on a full screen each time it is called, for a test that no frame allocates. Count many frames as one run:
// a mean over runs, which testing.AllocsPerRun gives without its fraction, hides an allocation that not every frame makes.
//
//	frame := s.Frames()
//	n := testing.AllocsPerRun(1, func() {
//		for range 1000 {
//			frame()
//		}
//	})
func (s *Stage) Frames() func() {
	cols, rows := s.Cols, s.Rows
	c := draw.NewScreen(cols, rows)
	c.Color = s.Color
	f := new(ui.Frame)
	return func() {
		c.Clear()
		*f = ui.NewFrame(c, &s.Look, s.Now)
		s.W.Draw(f)
	}
}

// Next is when the widget asked to be drawn again, and false when it waits for an event.
func (s *Stage) Next() (int64, bool) {
	c := draw.NewScreen(max(s.Cols, 1), max(s.Rows, 1))
	f := ui.NewFrame(c, &s.Look, s.Now)
	next := int64(math.MaxInt64)
	f.Clock(&next)
	s.W.Draw(&f)
	return next, next != math.MaxInt64
}

// T is what Golden needs of a *testing.T.
type T interface {
	Helper()
	Fatal(...any)
	Errorf(string, ...any)
}

// Golden holds Styled to the file at path. With GOLDEN=update in the environment it writes the file instead: look at
// its diff.
func (s *Stage) Golden(t T, path string) {
	t.Helper()
	got := []byte(s.Styled())
	if os.Getenv("GOLDEN") == "update" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s: not as it was (GOLDEN=update writes it):\n%s\nwas:\n%s", path, s.Text(), strings.TrimSpace(string(want)))
	}
}
