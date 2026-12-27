//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/term"
)

// asker asks before it does what x is for.
type asker struct {
	s          *Stack
	asked, yes int
}

func (w *asker) Height(int) (int, int) { return 1, 5 }
func (w *asker) Draw(f *Frame)         { f.Text(0, 0, f.W, "base", f.Look.Theme.Text) }
func (w *asker) Event(ev term.Event) Result {
	if ev.Key != 'x' {
		return Ignored
	}
	w.asked++
	w.s.Push(&Dialog{W: &YesNo{Text: "sure"}}, func(r Result) {
		if r == Finished {
			w.yes++
		}
	})
	return Used
}

// TestTypedAhead: x and y in one read: the y is not the answer to a question that nobody has seen, however the frames fall.
func TestTypedAhead(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	ws := struct{ Row, Col, X, Y uint16 }{10, 60, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	collect(m)
	frameHook = func(at int) {
		if at == 2 {
			time.Sleep(40 * time.Millisecond) // time for a frame before each key
		}
	}
	w := &asker{}
	w.s = &Stack{Base: w}
	u := Run(term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true}), w.s)
	defer func() { u.Stop(); frameHook = nil }()
	is := func(what string, f func() bool) {
		t.Helper()
		until(t, what, func() (ok bool) { u.Do(func() { ok = f() }); return })
	}
	for n := range 5 {
		m.WriteString("xy")
		is("not asked", func() bool { return w.asked == n+1 })
		is("the question not shown", func() bool { return w.yes > 0 || w.s.drawn == 1 })
		m.WriteString("n")
		is("n does not end it", func() bool { return w.s.Len() == 0 })
	}
	if w.yes > 0 {
		t.Errorf("%d of 5 were answered unseen", w.yes)
	}
	m.WriteString("x")
	is("the question not shown", func() bool { return w.s.drawn == 1 })
	m.WriteString("y")
	is("a y that was meant is lost", func() bool { return w.yes == 1 })
}

// counter shows how many keys came.
type counter struct{ n int }

func (w *counter) Height(int) (int, int) { return 1, 1 }
func (w *counter) Draw(f *Frame)         { f.Text(w.n%f.W, 0, 1, "x", f.Look.Theme.Text) }
func (w *counter) Event(term.Event) Result {
	w.n++
	return Used
}

// TestOneFrameAKey: a key costs one frame, not a second that writes nothing and that the next key waits behind.
func TestOneFrameAKey(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	ws := struct{ Row, Col, X, Y uint16 }{10, 60, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	collect(m)
	u := Run(term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true}), &counter{})
	defer u.Stop()
	until(t, "no first frame", func() bool { return u.Stats().Frames > 0 })
	time.Sleep(50 * time.Millisecond)
	was := u.Stats()
	const keys = 40
	for n := range keys {
		m.WriteString("j")
		until(t, "a key without its frame", func() bool { return u.Stats().Frames > was.Frames+n })
		time.Sleep(40 * time.Millisecond)
	}
	if got := u.Stats(); got.Frames != was.Frames+keys || got.Idle != was.Idle {
		t.Errorf("%d keys: %d frames, and %d that wrote nothing", keys, got.Frames-was.Frames, got.Idle-was.Idle)
	}
}
