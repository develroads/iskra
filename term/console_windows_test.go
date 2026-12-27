package term

import (
	"os"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

// TestRealConsole (runs on Windows only, with a console: Windows Terminal, conhost, a VM's): the console's
// modes as Open, Raw, NoEcho and Restore leave them, read back from kernel32. Skipped without a console (CI, a pipe,
// ssh without a pty).
func TestRealConsole(t *testing.T) {
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no console:", err)
	}
	defer in.Close()
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no console:", err)
	}
	defer out.Close()
	before, err := getState(in.Fd(), out.Fd())
	if err != nil || !before.hasIn || !before.hasOut {
		t.Skipf("no console: %+v %v", before, err)
	}
	defer setState(in.Fd(), out.Fd(), &before)

	tm := Open(in, out, Mode{Rung: Rich, Terminal: true, Input: true})
	if tm.Mode.Rung != Rich {
		t.Fatalf("a VT console (Windows 10 1703 or later) made plain: %q", tm.Mode.Why)
	}
	s, _ := getState(in.Fd(), out.Fd())
	if s.out&conVTProcessing == 0 {
		t.Errorf("Open: output %#x, VT processing off", s.out)
	}
	if err := tm.Raw(); err != nil {
		t.Fatal(err)
	}
	s, _ = getState(in.Fd(), out.Fd())
	if s.in&(conEchoInput|conLineInput|conProcessedInput) != 0 || s.in&conVTInput == 0 {
		t.Errorf("Raw: input %#x", s.in)
	}
	if err := tm.NoEcho(); err != nil {
		t.Fatal(err)
	}
	s, _ = getState(in.Fd(), out.Fd())
	if s.in&conEchoInput != 0 || s.in&conLineInput == 0 {
		t.Errorf("NoEcho: input %#x", s.in)
	}
	if err := tm.Restore(); err != nil {
		t.Fatal(err)
	}
	s, _ = getState(in.Fd(), out.Fd())
	if s.in != before.in {
		t.Errorf("Restore: input %#x, was %#x", s.in, before.in)
	}
	if s.out != before.out|conVTProcessing { // kept on by design: Rich output may follow (Open's doc)
		t.Errorf("Restore: output %#x, want %#x", s.out, before.out|conVTProcessing)
	}
	if c, r, err := tm.Size(); err != nil || c < 1 || r < 1 {
		t.Errorf("Size: %d x %d, %v", c, r, err)
	}
}

// TestRealConsolePipedIn: stdin a pipe, stdout the console: Open turns the
// output's VT processing on all the same, and the program stays Rich.
func TestRealConsolePipedIn(t *testing.T) {
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no console:", err)
	}
	defer out.Close()
	before, err := getState(noFd, out.Fd())
	if err != nil || !before.hasOut {
		t.Skipf("no console: %+v %v", before, err)
	}
	defer setState(noFd, out.Fd(), &before)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	tm := Open(r, out, Mode{Rung: Rich, Terminal: true})
	if tm.Mode.Rung != Rich {
		t.Fatalf("made plain: %q", tm.Mode.Why)
	}
	if err := tm.Raw(); err != ErrNotTerminal {
		t.Errorf("Raw with a piped input: %v, want ErrNotTerminal", err)
	}
	s, _ := getState(noFd, out.Fd())
	if s.out&conVTProcessing == 0 {
		t.Errorf("output %#x: VT processing off", s.out)
	}
}

// TestRealConsoleSizeNoAlloc: a full screen reads the console's size each frame (no resize
// signal here): it allocates nothing.
func TestRealConsoleSizeNoAlloc(t *testing.T) {
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no console:", err)
	}
	defer out.Close()
	if _, _, err := size(out.Fd()); err != nil {
		t.Skip("no console:", err)
	}
	if n := allocs.In(100, func() { size(out.Fd()) }); n != 0 {
		t.Errorf("size: %v allocs", n)
	}
}
