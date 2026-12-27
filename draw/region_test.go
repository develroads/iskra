//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package draw

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/term"
)

// A region on a real pseudo-terminal, in this process: what it writes is read from the pty's other end into the
// test's terminal (vt). After each step the terminal shows the lines printed above in order, the region's frame
// below them, and nothing left of an earlier frame; resized narrower, the terminal rewraps (as most do) and the
// region still neither eats a line above nor leaves a stale one.
func TestRegionVT(t *testing.T) {
	m, sl, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer sl.Close()
	setSize := func(c, r int) {
		ws := struct{ Row, Col, X, Y uint16 }{uint16(r), uint16(c), 0, 0}
		ioctl(sl.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	}
	setSize(60, 12)
	got := make(chan []byte, 1024)
	go func() {
		for {
			b := make([]byte, 4096)
			n, err := m.Read(b)
			if n > 0 {
				got <- b[:n]
			}
			if err != nil {
				close(got)
				return
			}
		}
	}()
	v := newVT(60, 12)
	drain := func() {
		for {
			select {
			case b := <-got:
				v.Write(b)
			case <-time.After(50 * time.Millisecond):
				if v.err != nil {
					t.Fatal(v.err)
				}
				return
			}
		}
	}
	tm := term.Open(nil, sl, term.Mode{Rung: term.Rich, Terminal: true, Color: true, Basic: true})
	r := NewRegion(tm)
	if r == nil {
		t.Fatal("no region on a pty")
	}
	logs := []string{}
	r.t.Write([]byte("before 1\nbefore 2\n"))
	logs = append(logs, "before 1", "before 2")
	r.Start()
	frame := func(h, f int) {
		s := r.Begin(h)
		s.Clear()
		_, rows := s.Size()
		for y := 0; y < rows; y++ {
			s.Text(0, y, "row "+strconv.Itoa(y)+" frame "+strconv.Itoa(f)+" "+strings.Repeat("中", f%9)+strings.Repeat("-", f*3%40), Style{Fg: Green})
		}
		r.End()
		drain()
		// the lines above, then the region
		top := len(v.hist)
		all := append(append([]string{}, v.hist...), rowsOf(v)...)
		for i, l := range logs {
			if all[i] != l {
				t.Fatalf("frame %d: line %d is %q, want %q\n%s", f, i, all[i], l, strings.Join(all, "\n"))
			}
		}
		_ = top
		at := len(logs) - len(v.hist) // the region's first row on the terminal
		for y := 0; y < rows; y++ {
			if err := v.matches(s, at+y, y); err != nil {
				t.Fatalf("frame %d: %v\n%s", f, err, strings.Join(all, "\n"))
			}
		}
		for y := at + rows; y < v.rows; y++ {
			if v.rowText(y) != "" {
				t.Fatalf("frame %d: a stale row %d: %q", f, y, v.rowText(y))
			}
		}
	}
	for f, h := range []int{2, 4, 3, 6, 1, 5} {
		frame(h, f)
	}
	for i := 0; i < 8; i++ { // lines printed above, enough to scroll
		l := "log " + strconv.Itoa(i) + " \x1b[31mred\x1b[m"
		r.Print([]byte(l + "\n"))
		logs = append(logs, "log "+strconv.Itoa(i)+" red")
		frame(3+i%3, 10+i)
	}
	// narrower: the terminal rewraps the region's long lines
	setSize(30, 12)
	v.resize(30, 12)
	syscall.Kill(os.Getpid(), syscall.SIGWINCH)
	time.Sleep(20 * time.Millisecond)
	frame(4, 30)
	r.Print([]byte("after resize\n"))
	logs = append(logs, "after resize")
	frame(4, 31)
	// fewer rows than the region wants: clipped to the window less one
	setSize(30, 4)
	v.resize(30, 4)
	syscall.Kill(os.Getpid(), syscall.SIGWINCH)
	time.Sleep(20 * time.Millisecond)
	s := r.Begin(10)
	if _, rows := s.Size(); rows != 3 {
		t.Fatalf("%d rows in a window of 4", rows)
	}
	r.End()
	drain()
	r.Stop(true)
	drain()
	if v.hidden {
		t.Fatal("the cursor left hidden")
	}
}

func rowsOf(v *vt) []string {
	var r []string
	for y := 0; y < v.rows; y++ {
		r = append(r, v.rowText(y))
	}
	return r
}

// TestRegionShorter: the window gets shorter at the same width with the region's top rows pushed
// into the history: the region starts again where the cursor is, whole (it once drew only the changed cells, at
// rows the terminal no longer had, and left the screen blank but for them).
func TestRegionShorter(t *testing.T) {
	m, sl, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer sl.Close()
	setSize := func(c, r int) {
		ws := struct{ Row, Col, X, Y uint16 }{uint16(r), uint16(c), 0, 0}
		ioctl(sl.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	}
	setSize(60, 12)
	got := make(chan []byte, 1024)
	go func() {
		for {
			b := make([]byte, 4096)
			n, err := m.Read(b)
			if n > 0 {
				got <- b[:n]
			}
			if err != nil {
				close(got)
				return
			}
		}
	}()
	v := newVT(60, 12)
	drain := func() {
		for {
			select {
			case b := <-got:
				v.Write(b)
			case <-time.After(50 * time.Millisecond):
				return
			}
		}
	}
	tm := term.Open(nil, sl, term.Mode{Rung: term.Rich, Terminal: true, Color: true, Basic: true})
	r := NewRegion(tm)
	r.Start()
	defer r.Stop(true)
	frame := func(f int) {
		s := r.Begin(9)
		s.Clear()
		_, rows := s.Size()
		for y := 0; y < rows; y++ {
			s.Text(0, y, "row "+strconv.Itoa(y)+" frame "+strconv.Itoa(f), Style{})
		}
		r.End()
		drain()
	}
	frame(1)
	frame(2)
	setSize(60, 5)
	v.resize(60, 5)
	syscall.Kill(os.Getpid(), syscall.SIGWINCH)
	time.Sleep(20 * time.Millisecond)
	frame(3)
	frame(4)
	if v.err != nil {
		t.Fatal(v.err)
	}
	for y := 0; y < 4; y++ {
		if want := "row " + strconv.Itoa(y) + " frame 4"; v.rowText(y) != want {
			t.Fatalf("row %d: %q, want %q (screen %q)", y, v.rowText(y), want, rowsOf(v))
		}
	}
}

// TestPrintNotStarted: a region not started (or stopped) prints the text sanitized as a
// started one does: a host's escape never reaches the terminal by that way.
func TestPrintNotStarted(t *testing.T) {
	m, sl, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer sl.Close()
	tm := term.Open(nil, sl, term.Mode{Rung: term.Rich, Terminal: true, Basic: true})
	r := NewRegion(tm)
	r.Print([]byte("before\x1b[2J\x1b]52;c;eA==\x07 after"))
	b := make([]byte, 256)
	n, _ := m.Read(b)
	if out := string(b[:n]); !strings.Contains(out, "before") || !strings.Contains(out, "after") || strings.Contains(out, "\x1b") {
		t.Fatalf("%q", out)
	}
}

// TestPrintLongLine: a line longer than Print's piece, with an escape sequence (a colour,
// a long OSC 8 link) across the piece's end: the sequence is never cut, so none of it reaches the terminal as text.
func TestPrintLongLine(t *testing.T) {
	m, sl, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer sl.Close()
	tm := term.Open(nil, sl, term.Mode{Rung: term.Rich, Terminal: true, Basic: true})
	r := NewRegion(tm)
	piece := cap(r.text)/2 - 4
	for _, v := range []struct {
		before int
		esc    string
	}{{3, "\x1b[31m"}, {500, "\x1b]8;;https://example.com/" + strings.Repeat("p", 600) + "\x1b\\"}} {
		esc := v.esc
		text := strings.Repeat("a", piece-v.before) + esc + "red" + strings.Repeat("b", 200) + "\n"
		done := make(chan string)
		go func() {
			var all []byte
			b := make([]byte, 8192)
			for !strings.HasSuffix(string(all), "\n") {
				n, err := m.Read(b)
				all = append(all, b[:n]...)
				if err != nil {
					break
				}
			}
			done <- string(all)
		}()
		r.Print([]byte(text))
		out := <-done
		if strings.Contains(out, "[31m") || strings.Contains(out, "]8;;") || strings.Contains(out, "pppp") ||
			!strings.Contains(out, "redbbb") {
			t.Fatalf("%q: the sequence cut: ...%q", esc[:4], out[max(0, len(out)-300):])
		}
	}
}

// TestCutOnOther: a long line is not cut before what stands on the character before it, which would then be shown as '?'.
func TestCutOnOther(t *testing.T) {
	for _, one := range []string{"\u2764\ufe0f\u200d\U0001f525", "2\u200cن", "ក\u200bខ", "\u200e-1 pay"} {
		text := []byte(strings.Repeat(one, 40))
		whole := term.AppendSafe(nil, text, 0)
		for max := 20; max < 60; max++ {
			k := cutAt(text, max)
			if got := term.AppendSafe(term.AppendSafe(nil, text[:k], 0), text[k:], 0); !bytes.Equal(got, whole) {
				t.Fatalf("at %d of %d: %+q", k, max, got)
			}
		}
	}
}

// TestPrintRaw: lines printed stand at the first column in raw mode (where a new line only goes down) and in the terminal's own
// (where it returns as well), and look the same.
func TestPrintRaw(t *testing.T) {
	for _, raw := range []bool{false, true} {
		m, sl, err := openPty()
		if err != nil {
			t.Skip("no pty:", err)
		}
		defer m.Close()
		defer sl.Close()
		tm := term.Open(sl, sl, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
		if raw {
			if err := tm.Raw(); err != nil {
				t.Fatal(err)
			}
		}
		NewRegion(tm).Print([]byte("one\ntwo\nthree"))
		v, b, all := newVT(20, 5), make([]byte, 256), ""
		for strings.Count(all, "\n") < 3 {
			n, err := m.Read(b)
			if err != nil {
				t.Fatal(err)
			}
			all += string(b[:n])
		}
		tm.Restore()
		if strings.Count(all, "\n") != strings.Count(all, "\r\n") { // what the pty gives is what a terminal gets
			t.Errorf("raw %v: a new line only goes down in %q", raw, all)
		}
		v.Write([]byte(all))
		if got := strings.TrimRight(strings.Join(rowsText(v), "|"), "|"); got != "one|two|three" {
			t.Errorf("raw %v: %q from %q", raw, got, all)
		}
	}
}

// TestAbort: a panic once Begin has the lock, in Begin itself or in the drawing, has a way out: Abort, after which the lock is free and
// Stop, which the caller has deferred, returns.
func TestAbort(t *testing.T) {
	leave := func(what string, begin func(), abort func(), free func() bool) {
		t.Helper()
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal(what, "no panic")
				}
				abort()
			}()
			begin()
			panic("in the drawing")
		}()
		if !free() {
			t.Fatal(what, "the lock is held after Abort")
		}
	}
	free := func(mu *sync.Mutex) func() bool {
		return func() bool { ok := mu.TryLock(); return ok }
	}
	var f, g Full // without a terminal Begin panics as it reads the size; drawn once, it does not
	leave("Full.Begin:", func() { f.Begin() }, f.Abort, free(&f.mu))
	p := newPlace(t, 20, 5)
	g.t, g.s = p.tm, NewScreen(20, 5)
	leave("Full:", func() { g.Begin() }, g.Abort, free(&g.mu))
	var r Region
	leave("Region.Begin:", func() { r.Begin(1) }, r.Abort, free(&r.mu))
	p.r.Start()
	leave("Region:", func() { p.r.Begin(1) }, p.r.Abort, free(&p.r.mu))
}
