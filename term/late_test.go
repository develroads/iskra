//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// left is what a program that comes after tm would read, typed as a line.
func left(t *testing.T, s *os.File) string {
	t.Helper()
	st := ttyState(t, s)
	p := polled(st)
	setState(s.Fd(), s.Fd(), &p)
	defer setState(s.Fd(), s.Fd(), &st)
	var b [256]byte
	n, _ := read(s.Fd(), b[:])
	return string(b[:max(n, 0)])
}

// TestSilentRestore: a terminal that did not answer the probe is not waited for a second time, nor asked, once an answer
// can no longer be on its way; and what was typed for the shell is there.
func TestSilentRestore(t *testing.T) {
	for _, modes := range []Features{0, Mouse} {
		tm, m, out := ptyTerm(t, rich)
		if tm.Probe().Answered {
			t.Fatal("answered")
		}
		tm.Raw()
		tm.Enable(modes)
		tm.mu.Lock()
		tm.asked = tm.asked.Add(-lateLimit)
		tm.mu.Unlock()
		if modes == 0 {
			m.WriteString("make test\r")
			time.Sleep(20 * time.Millisecond)
		} else {
			m.WriteString("ab\x1b[<35;4;4Mc") // what is there is read, for the report in it
			time.Sleep(20 * time.Millisecond)
		}
		t0 := time.Now()
		tm.Restore()
		if d := time.Since(t0); d > 50*time.Millisecond {
			t.Errorf("modes %b: Restore took %v", modes, d)
		}
		if n := strings.Count(out.String(), "\x1b[c"); n != 1 {
			t.Errorf("modes %b: asked %d times", modes, n)
		}
		if modes == 0 {
			if s := left(t, tm.In); s != "make test\r" {
				t.Errorf("left for the shell: %q", s)
			}
			continue
		}
		var b [64]byte
		if n, _ := tm.Read(b[:]); string(b[:n]) != "abc" {
			t.Errorf("read after it: %q", b[:n])
		}
	}
}

// TestLateRestore: while an answer may be on its way it is waited for, and what is typed meanwhile is kept for Read.
func TestLateRestore(t *testing.T) {
	tm, m, out := ptyTerm(t, rich)
	tm.Probe()
	m.WriteString("a\x1b[?2026;2") // the start of a reply, and the rest once Restore waits
	go func() {
		time.Sleep(30 * time.Millisecond)
		m.WriteString("$y\x1b[?62;22cb")
	}()
	tm.Restore()
	if s := left(t, tm.In); s != "" {
		t.Errorf("left for the shell: %q", s)
	}
	var b [64]byte
	if n, _ := tm.Read(b[:]); string(b[:n]) != "ab" {
		t.Errorf("read after it: %q", b[:n])
	}
	if n := strings.Count(out.String(), "\x1b[c"); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// TestCutReplyLate: a reply that the limit cut, and one that a later read cut, are never keys.
func TestCutReplyLate(t *testing.T) {
	tm, m, _ := ptyTerm(t, rich)
	m.WriteString("a\x1b]11;rgb:10")
	tm.Probe()
	tm.Raw()
	defer tm.Restore()
	got := ""
	read := func() {
		t.Helper()
		var b [64]byte
		n, err := tm.Read(b[:])
		if err != nil {
			t.Fatal(err)
		}
		got += string(b[:n])
	}
	read()
	w, err := NewWaker()
	if err != nil {
		t.Skip(err)
	}
	defer w.Close()
	if in, _, _ := tm.Wait(w, 0); in || got != "a" {
		t.Fatalf("a reply's start is input: %q", got)
	}
	for _, s := range []string{"10/10", "10/1010\x1b", "\\b", "\x1b[?62;2", "2cc"} {
		m.WriteString(s)
		time.Sleep(10 * time.Millisecond)
		read()
	}
	if want := "a\x1b]11;rgb:1010/1010/1010\x1b\\b\x1b[?62;22cc"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}
}

// TestApplyWhileStopped: settings changed as a stop is under way are the program's after it, and not the shell's.
func TestApplyWhileStopped(t *testing.T) {
	tm, _, _ := ptyTerm(t, rich)
	before := ttyState(t, tm.In)
	tm.NoEcho()
	defer tm.Restore()
	defer func() { stopProcess = stopSelf }()
	stopProcess = func(bool) {
		if err := tm.Raw(); err != nil {
			t.Error(err)
		}
		if ttyState(t, tm.In) != before {
			t.Error("the settings changed while stopped")
		}
	}
	tm.suspend()
	if ttyState(t, tm.In) != tm.stateOf(rawMode) {
		t.Error("not raw after the fg")
	}
}

// TestStdPipes: on pipes Std is a plain terminal that nothing changes, and asks nobody.
func TestStdPipes(t *testing.T) {
	r, w, _ := os.Pipe()
	in, out := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = r, w
	tm := Std(App{}, false)
	os.Stdin, os.Stdout = in, out
	if tm.Mode.Rung != Plain || tm.Mode.Input || tm.In != r || tm.Out != w || tm.Probe().Took != 0 || tm.Raw() != ErrNotTerminal {
		t.Errorf("%+v", tm.Mode)
	}
	tm.Enable(Paste)
	tm.Restore()
	w.Close()
	if b, _ := io.ReadAll(r); len(b) != 0 {
		t.Errorf("written: %q", b)
	}
}
