//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What went wrong once in the edges of a terminal's life (a prompt, a stop, a probe that is late), each held here.

func ptyTerm(t *testing.T, m Mode) (*Term, *os.File, *output) {
	t.Helper()
	mf, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	t.Cleanup(func() { mf.Close(); s.Close() })
	out := collect(mf)
	// the echo off: the terminal echoes lines typed ahead as they come, in among a prompt's own (Linux)
	if st, err := getState(s.Fd(), s.Fd()); err == nil {
		st = noEcho(st)
		setState(s.Fd(), s.Fd(), &st)
	}
	return Open(s, s, m), mf, out
}

var rich = Mode{Rung: Rich, Input: true, Terminal: true}

// Where replies cannot be read (Windows: probeReads), the probe sends nothing: they would land in the shell.
func TestProbeNotSentWithoutRead(t *testing.T) {
	probeReads = false
	defer func() { probeReads = true }()
	tm, _, out := ptyTerm(t, rich)
	if c := tm.Probe(); c.Took != 0 || c.Answered {
		t.Fatalf("%+v", c)
	}
	tm.Restore()
	time.Sleep(20 * time.Millisecond)
	if strings.Contains(out.String(), "\x1b") {
		t.Fatalf("sent %q", out.String())
	}
}

// A change the program makes while it is stopped (a prompt's end, Restore) is not undone by the stop's re-apply
// after fg.
func TestSuspendKeepsLaterChange(t *testing.T) {
	tm, _, _ := ptyTerm(t, rich)
	before := ttyState(t, tm.In)
	tm.Raw()
	defer func() { stopProcess = stopSelf }()
	stopProcess = func(bool) { tm.Cooked() } // the program's goroutine, while the process is stopped
	tm.Suspend()
	if st := ttyState(t, tm.In); st != before {
		t.Fatal("raw mode applied again over the program's Cooked")
	}
	tm.Raw()
	stopProcess = func(bool) { tm.Restore() }
	tm.Suspend()
	if st := ttyState(t, tm.In); st != before {
		t.Fatal("raw mode applied again after Restore")
	}
	// the echo turned off while stopped (the guard still on): kept, not raw mode again
	tm.Raw()
	stopProcess = func(bool) { tm.NoEcho() }
	tm.Suspend()
	if st := ttyState(t, tm.In); echoes(&st) || st.t.Lflag&syscall.ICANON == 0 {
		t.Fatal("raw mode applied again over the program's NoEcho")
	}
	tm.Restore()
	// and without a change meanwhile, fg applies the program's settings again
	tm.Raw()
	mid := ttyState(t, tm.In)
	stopProcess = func(bool) {}
	tm.Suspend()
	if st := ttyState(t, tm.In); st != mid {
		t.Fatal("not applied again")
	}
	tm.Restore()
}

// Keys the probe read (raw, typed ahead) are a prompt's first: Enter as \r, Backspace and Ctrl-U edited, what
// follows the line kept for the next prompt; and none of them stays in the Term's memory once taken.
func TestPendingLine(t *testing.T) {
	tm, _, _ := ptyTerm(t, Mode{Rung: Plain, Input: true})
	tm.keep([]byte("yex\x7fs\rsecond\rju\x15ok\r"))
	var buf [16]byte
	for _, want := range []string{"yes", "second", "ok"} {
		if n, err := tm.Line("? ", buf[:], ""); err != nil || string(buf[:n]) != want {
			t.Fatalf("%q %v, want %q", buf[:n], err, want)
		}
	}
	if tm.npend != 0 || strings.Trim(string(tm.pend[:]), "\x00") != "" {
		t.Fatalf("left in pend: %q", tm.pend[:16])
	}
	tm.keep([]byte("\x03"))
	if _, err := tm.Line("? ", buf[:], ""); err != ErrCancelled {
		t.Fatal(err)
	}
	// a cancelled or killed answer's bytes are wiped from the caller's buffer
	buf = [16]byte{}
	tm.keep([]byte("hunt\x03"))
	if _, err := tm.Secret("? ", buf[:], ""); err != ErrCancelled || strings.Trim(string(buf[:]), "\x00") != "" {
		t.Fatalf("%v %q", err, buf)
	}
	tm.keep([]byte("hunt\x15ok\r"))
	if n, err := tm.Secret("? ", buf[:], ""); err != nil || string(buf[:n]) != "ok" || strings.Trim(string(buf[n:]), "\x00") != "" {
		t.Fatalf("%v %q", err, buf)
	}
	tm.keep([]byte("é\x7fa\r"))
	if n, err := tm.Line("? ", buf[:], ""); err != nil || string(buf[:n]) != "a" {
		t.Fatalf("%q %v", buf[:n], err)
	}
	// Read hands out what was kept, and wipes it
	tm.keep([]byte("hunter2"))
	var b [3]byte
	tm.Read(b[:])
	if string(tm.pend[:4]) != "ter2" || strings.Trim(string(tm.pend[4:]), "\x00") != "" {
		t.Fatalf("pend after Read: %q", tm.pend[:8])
	}
}

// A menu item from outside cannot add a line to the menu (nor a question's interpolated name).
func TestPromptNoForgedLine(t *testing.T) {
	tm, m, out := ptyTerm(t, Mode{Rung: Plain, Input: true})
	m.WriteString("1\r")
	if i, err := tm.Select("release", []string{"r41\n  2) r39", "r40"}, -1, "--to"); i != 0 || err != nil {
		t.Fatal(i, err)
	}
	out.wait(t, "release: ")
	if o := out.String(); !strings.Contains(o, "  1) r41?  2) r39\r\n  2) r40") {
		t.Fatalf("%q", o)
	}
}

// After a probe the terminal answered, with nothing else changed, the guard is off: the signals' own way again.
func TestProbeUnguards(t *testing.T) {
	tm, m, out := ptyTerm(t, rich)
	go func() {
		out.wait(t, "\x1b[c")
		m.WriteString("\x1b[?62;22c")
	}()
	if c := tm.Probe(); !c.Answered {
		t.Fatal("not answered")
	}
	tm.mu.Lock()
	g := tm.guard
	tm.mu.Unlock()
	if g != nil {
		t.Fatal("the guard still on")
	}
}

// The probe's replies arriving after its limit (a slow link) do not begin a prompt's answer: the prompt drains them
// first.
func TestLateRepliesBeforePrompt(t *testing.T) {
	tm, m, out := ptyTerm(t, rich)
	if c := tm.Probe(); c.Answered {
		t.Fatal("answered")
	}
	// the probe's replies, late
	m.WriteString("\x1b[?2026;2$y\x1b[?1u\x1b[?62;22c")
	time.Sleep(20 * time.Millisecond)
	go func() {
		out.wait(t, "[y/N]: ")
		m.WriteString("y\r")
	}()
	if ok, err := tm.Confirm("go?", false, "--yes"); !ok || err != nil {
		t.Fatalf("%v %v; output %q", ok, err, out.String())
	}
	tm.Restore()
}

// A reply cut by the probe's limit is not kept as typed input; a lone ESC is.
func TestCutReplyNotKept(t *testing.T) {
	tm, m, _ := ptyTerm(t, rich)
	m.WriteString("\x1b[?2026;2")
	tm.Probe()
	if tm.npend != tm.cut {
		t.Fatalf("kept %q for Read", tm.pend[:tm.npend])
	}
	if tm.Restore(); tm.npend != 0 {
		t.Fatal("a reply's start left after Restore")
	}
	tm2, m2, _ := ptyTerm(t, rich)
	m2.WriteString("\x1b")
	tm2.Probe()
	if string(tm2.pend[:tm2.npend]) != "\x1b" {
		t.Fatalf("kept %q", tm2.pend[:tm2.npend])
	}
	tm2.mu.Lock()
	tm2.owed = 0
	tm2.mu.Unlock()
	tm2.Restore()
}

// A mode the program enables while the process is stopping is kept, and Restore turns it off (fg's re-apply once
// overwrote it).
func TestSuspendKeepsEnabled(t *testing.T) {
	tm, _, out := ptyTerm(t, rich)
	tm.Raw()
	tm.Enable(Paste)
	defer func() { stopProcess = stopSelf }()
	stopProcess = func(bool) { tm.Enable(Mouse) }
	tm.suspend()
	if tm.sent != Paste|Mouse {
		t.Fatalf("sent %b", tm.sent)
	}
	tm.Restore()
	time.Sleep(20 * time.Millisecond)
	if !strings.Contains(out.String(), modeOff[2]) {
		t.Fatalf("mouse not turned off: %q", out.String())
	}
}

// TestWriteInAcrossStop: output drawn in place is dropped while a stop is
// under way, whether laid out before it (the old count) or during it (the odd count a frame read as the stop began),
// and after fg the old positions' output is dropped too; only output laid out at the new, even count is written.
func TestWriteInAcrossStop(t *testing.T) {
	tm, _, out := ptyTerm(t, rich)
	tm.Raw()
	defer tm.Restore()
	e := tm.Resumes()
	if !tm.WriteIn([]byte("frame-a"), e, 0, 0) {
		t.Fatal("dropped before any stop")
	}
	var old, mid bool
	defer func() { stopProcess = stopSelf }()
	stopProcess = func(bool) { // the board's goroutine, as the stop begins
		old = tm.WriteIn([]byte("frame-b"), e, 0, 0)
		mid = tm.WriteIn([]byte("frame-m"), tm.Resumes(), 0, 0)
	}
	tm.Suspend()
	if old || mid || tm.Resumes() != e+2 {
		t.Fatalf("written during the stop: old %v, its own count %v; resumes %d", old, mid, tm.Resumes())
	}
	if tm.WriteIn([]byte("frame-c"), e, 0, 0) || tm.WriteIn([]byte("frame-c"), e+1, 0, 0) || !tm.WriteIn([]byte("frame-d"), e+2, 0, 0) {
		t.Fatal("after fg: an old count's frame written, or the new one dropped")
	}
	time.Sleep(20 * time.Millisecond)
	if o := out.String(); !strings.Contains(o, "frame-a") || strings.Contains(o, "frame-b") || strings.Contains(o, "frame-m") ||
		strings.Contains(o, "frame-c") || !strings.Contains(o, "frame-d") {
		t.Fatalf("%q", o)
	}
}

// TestUndoResetsStyle: a frame cut by a signal between its writes leaves no colour and no
// synchronized update on: the way back resets SGR (and ends mode 2026 where the probe found it) when output went
// through Write, with no mode of its own enabled.
func TestUndoResetsStyle(t *testing.T) {
	tm, _, out := ptyTerm(t, rich)
	tm.caps.Sync = true
	tm.Write([]byte("\x1b[?2026h\x1b[31mhalf a frame"))
	tm.Restore()
	time.Sleep(20 * time.Millisecond)
	o := out.String()
	i := strings.LastIndex(o, "half a frame")
	if j, k := strings.LastIndex(o, "\x1b[m"), strings.LastIndex(o, "\x1b[?2026l"); j < i || k < i {
		t.Fatalf("no reset after the frame: %q", o)
	}
}

// TestModesAcrossStop: a mode turned on or off while a stop is under way is not written to the
// shell's terminal; it is on, or off, after the fg.
func TestModesAcrossStop(t *testing.T) {
	tm, _, out := ptyTerm(t, rich)
	defer tm.Restore()
	defer func() { stopProcess = stopSelf }()
	tm.Enable(HideCursor)
	var during string
	stopProcess = func(bool) {
		time.Sleep(20 * time.Millisecond)
		n := len(out.String())
		tm.Enable(NoWrap)
		tm.Disable(HideCursor)
		time.Sleep(20 * time.Millisecond)
		during = out.String()[n:]
	}
	tm.suspend()
	if during != "" || tm.sent != NoWrap {
		t.Fatalf("written during the stop: %q; after it on: %b, want %b", during, tm.sent, NoWrap)
	}
}

// TestEnableEnded: once a signal or Exit put the terminal back for good, no mode is turned on again.
func TestEnableEnded(t *testing.T) {
	tm, _, out := ptyTerm(t, rich)
	tm.Enable(NoWrap)
	tm.mu.Lock()
	tm.restoreLocked()
	tm.ended = true
	tm.mu.Unlock()
	if m := tm.Enable(NoWrap); m != 0 || tm.sent != 0 {
		t.Errorf("Enable gave %b, sent %b", m, tm.sent)
	}
	time.Sleep(20 * time.Millisecond)
	if o := out.String(); strings.LastIndex(o, "\x1b[?7l") > strings.LastIndex(o, "\x1b[?7h") {
		t.Errorf("left not wrapping: %q", o)
	}
}
