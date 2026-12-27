//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package draw

import (
	"io"
	"syscall"
	"testing"
	"unsafe"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
)

// TestFullRepaint: a program that had the signal before the screen has it: after Repaint the frame has the new size, and without a
// signal or Repaint nobody asks for the size.
func TestFullRepaint(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	go io.Copy(io.Discard, m)
	size := func(cols uint16) {
		ws := struct{ Row, Col, X, Y uint16 }{24, cols, 0, 0}
		ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws)) // no signal: the test has no controlling terminal
	}
	size(80)
	tm := term.Open(nil, s, term.Mode{Rung: term.Rich, Terminal: true, Basic: true})
	defer tm.Restore()
	f := NewFull(tm)
	f.Start()
	cols := func() int {
		c, _ := f.Begin().Size()
		f.End()
		return c
	}
	for i, want := range []uint16{50, 90, 60} {
		was := cols()
		size(want)
		if got := cols(); got != was {
			t.Fatalf("%d: %d columns before anybody was told, not %d", i, got, was)
		}
		f.Repaint()
		if got := cols(); got != int(want) {
			t.Fatalf("%d: %d columns after Repaint, not %d", i, got, want)
		}
	}
	size(70)
	if got := cols(); got != 60 {
		t.Errorf("%d columns: Repaint is to have the size read once, not in each frame after it", got)
	}
	if n := allocs.In(allocs.Frames, func() { f.Repaint(); cols() }); n != 0 {
		t.Errorf("%d allocations", n)
	}
	f.Stop()
}

// TestStopListens: once it is stopped a screen listens for the signal no more, and once it is started again it does.
func TestStopListens(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	go io.Copy(io.Discard, m)
	tm := term.Open(nil, s, term.Mode{Rung: term.Rich, Terminal: true, Basic: true})
	defer tm.Restore()
	f, r := NewFull(tm), NewRegion(tm)
	// a watcher that listens says "changed" for a signal alone; one that does not, each time
	listens := func(changed func() bool) bool {
		for range 3 {
			if !changed() {
				return true
			}
		}
		return false
	}
	for range 2 {
		f.Start()
		if !listens(f.winch.Changed) {
			t.Error("a full screen does not listen")
		}
		if f.Stop(); listens(f.winch.Changed) {
			t.Error("a full screen that was stopped listens")
		}
		r.Start()
		if !listens(r.winch.Changed) {
			t.Error("a region does not listen")
		}
		if r.Stop(false); listens(r.winch.Changed) {
			t.Error("a region that was stopped listens")
		}
	}
}
