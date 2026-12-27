package testkit

import (
	"os"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

type field struct{ s string }

func (w *field) Height(int) (int, int) { return 1, 50 }
func (w *field) Draw(f *ui.Frame) {
	x := f.S.Text(0, 0, "name: ", f.Look.Theme.Accent)
	f.Caret(f.S.Text(x, 0, w.s, draw.Style{}), 0)
	f.S.Text(0, f.H-1, "last", draw.Style{})
	f.Again(f.Now + 80)
}
func (w *field) Event(ev term.Event) ui.Result {
	switch {
	case ev.Kind == term.KindPaste:
		w.s += "<" + string(ev.Data) + ">"
	case ev.Kind == term.KindMouse && ev.Type == term.Press:
		w.s += "!"
	case ev.Kind != term.KindKey:
		return ui.Ignored
	case ev.Key == term.KeyEnter:
		return ui.Finished
	default:
		w.s += string(rune(ev.Key))
	}
	return ui.Used
}

func TestStage(t *testing.T) {
	w := &field{}
	s := InPlace(w, 40, 20)
	s.Type("my")
	if x, y, ok := s.Caret(); x != 8 || y != 0 || !ok {
		t.Errorf("the caret at %d,%d %v", x, y, ok)
	}
	s.Paste("a", "pp")
	s.Click(3, 0)
	if s.Key(term.KeyEnter) != ui.Finished || s.Type("more") != ui.Finished || w.s != "my<a><pp>!" {
		t.Errorf("%q, %v", w.s, s.Result)
	}
	if got := s.Text(); got != "name: my<a><pp>!\n\n\n\n\n\n\nlast\n" { // two rows in five of 20
		t.Errorf("%q", got)
	}
	if s.Rows = 6; strings.Count(s.Text(), "\n") != 2 {
		t.Errorf("in a smaller window: %q", s.Text())
	}
	if s.Rows = 100; strings.Count(s.Text(), "\n") != 40 {
		t.Errorf("in a high window: %d rows", strings.Count(s.Text(), "\n"))
	}
	s.Now = 1000
	if at, ok := s.Next(); !ok || at != 1080 {
		t.Errorf("next %d %v", at, ok)
	}
	if n := allocs.In(allocs.Frames, s.Frames()); n != 0 {
		t.Errorf("%v allocs a frame", n)
	}
	if f := Full(&field{}, 10, 4); strings.Count(f.Text(), "\n") != 4 {
		t.Errorf("%q", f.Text())
	}
}

type fake struct{ failed bool }

func (f *fake) Helper()               {}
func (f *fake) Fatal(...any)          { f.failed = true }
func (f *fake) Errorf(string, ...any) { f.failed = true }

type quits struct{ field }

func (w *quits) Event(ev term.Event) ui.Result {
	if ev.Key == 'q' {
		return ui.Quit
	}
	return ui.Used
}

// TestStageQuit: a widget that was left has no more events.
func TestStageQuit(t *testing.T) {
	if s := Full(&quits{}, 20, 2); s.Type("aqb") != ui.Quit {
		t.Error(s.Result)
	}
}

func TestGolden(t *testing.T) {
	p := t.TempDir() + "/x.golden"
	s := Full(&field{s: "a"}, 20, 2)
	t.Setenv("GOLDEN", "update")
	s.Golden(t, p)
	t.Setenv("GOLDEN", "")
	s.Golden(t, p)
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "\x1b[38;2;255;144;68mname: ") {
		t.Errorf("the colours are not held: %q", b)
	}
	s.W.(*field).s = "b"
	var f fake
	if s.Golden(&f, p); !f.failed {
		t.Error("a change passes")
	}
}
