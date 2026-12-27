//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
)

// The full screen on every way out, on real
// pseudo-terminals, as TestLivePaths: a child (fullChild) shows a log view on the full screen of a pty, lines added
// every 20 ms; the test is the terminal and the shell. After each way out the alternate screen is left (the last
// 1049 sent is its end: the shell's screen and its scrollback back as they were), the cursor shown, bracketed paste
// off, the terminal's settings (stty) as before, and the exit code as the way out says.

// altLeft: the last alternate-screen sequence the child wrote leaves it.
func altLeft(out string) bool {
	return strings.LastIndex(out, "\x1b[?1049l") > strings.LastIndex(out, "\x1b[?1049h")
}

func pasteOff(out string) bool {
	return strings.LastIndex(out, "\x1b[?2004l") > strings.LastIndex(out, "\x1b[?2004h")
}

func TestFullPaths(t *testing.T) {
	for _, v := range []struct {
		name, scenario string
		do             func(t *testing.T, c *child)
		code           int
	}{
		{"q", "full", func(t *testing.T, c *child) { c.m.WriteString("q") }, 0},
		{"ctrl-c key", "full", func(t *testing.T, c *child) { c.m.WriteString("\x03") }, 130},
		{"sigint", "full", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGINT) }, 130},
		{"sigterm", "full", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGTERM) }, 143},
		{"sighup", "full", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGHUP) }, 129},
		{"sigquit", "full", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGQUIT) }, 131},
		{"panic", "full-panic", func(t *testing.T, c *child) { c.m.WriteString("x") }, 2},
		{"panic in a frame", "full-panic-frame", func(t *testing.T, c *child) { c.m.WriteString("x") }, 2},
		{"panic in the screen's End", "full-panic-end", func(t *testing.T, c *child) { c.m.WriteString("x") }, 2},
		// a panic once the screen's lock is taken (its size read), in a goroutine of
		// the caller's (Guard), in the key reader (its own value told)
		{"panic in the screen's Begin", "full-panic-begin", func(t *testing.T, c *child) { c.m.WriteString("x") }, 2},
		{"panic in a goroutine", "full-panic-goroutine", func(t *testing.T, c *child) { c.m.WriteString("x") }, 2},
		// a goroutine that panics holding the pane's lock, a frame waiting on it
		{"panic holding the pane's lock", "full-panic-locked", func(t *testing.T, c *child) { c.m.WriteString("x") }, 2},
		{"panic in the key reader", "full-panic-key", func(t *testing.T, c *child) {
			c.m.WriteString("x") // armed once it is typed; then a key
			time.Sleep(100 * time.Millisecond)
			c.m.WriteString("\r")
		}, 2},
		{"a paste is no key", "full", func(t *testing.T, c *child) {
			c.m.WriteString("\x1b[200~\x03qqq\x1b[201~") // as keys: Ctrl-C, 130
			time.Sleep(100 * time.Millisecond)
			c.m.WriteString("q")
		}, 0},
		{"ctrl-z key and fg", "full", func(t *testing.T, c *child) { stopAndFg(t, c, "logs web", func() { c.m.WriteString("\x1a") }) }, 0},
		{"sigtstp and fg", "full", func(t *testing.T, c *child) {
			stopAndFg(t, c, "logs web", func() { syscall.Kill(c.pid, syscall.SIGTSTP) })
		}, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			c := startChild(t, v.scenario)
			c.out.waitN(t, "\x1b[?1049h", 1)
			c.out.waitN(t, "\x1b[?2026l", 4) // frames drawn as lines come
			if cursorShown(c.out.String()) || altLeft(c.out.String()) {
				t.Fatal("the full screen not entered with the cursor hidden")
			}
			v.do(t, c)
			if code := c.exit(t); code != v.code {
				t.Fatalf("exit %d, want %d; output %q", code, v.code, tail(c.out.String()))
			}
			time.Sleep(20 * time.Millisecond)
			out := c.out.String()
			if !altLeft(out) || !cursorShown(out) || !pasteOff(out) {
				t.Fatalf("left on the full screen (alt left %v, cursor %v, paste off %v): %q", altLeft(out),
					cursorShown(out), pasteOff(out), tail(out))
			}
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("settings %s, before %s", st, c.before)
			}
			if strings.Contains(v.name, "panic") {
				i := strings.Index(out, "panic: ")
				if i < 0 || i < strings.LastIndex(out, "\x1b[?1049l") {
					t.Fatalf("the panic not told on the main screen: %q", tail(out))
				}
				if want := map[string]string{"full-panic-key": "boom in the key reader", "full-panic-goroutine": "boom in a goroutine",
					"full-panic-begin": "boom in Begin", "full-panic-locked": "boom holding the lock"}[v.scenario]; want != "" && (!strings.Contains(out[i:], want) || strings.Contains(out[i:], "\n\tpanic: ")) {
					// told as the one panic (a panic of another value on top of it would read as the cause)
					t.Fatalf("the panic's own words not told alone (%q): %q", want, tail(out))
				}
			}
		})
	}
}

func tail(s string) string { return s[max(len(s)-600, 0):] }

// stopAndFg stops the child (stop), checks the terminal is the shell's meanwhile (the main screen, the cursor
// shown, the settings as before), continues it (fg) and checks the full screen comes back drawn whole; then q.
func stopAndFg(t *testing.T, c *child, shows string, stop func()) {
	t.Helper()
	stop()
	until(t, "the child did not stop", func() bool { return stopped(c.pid) })
	// the child's last bytes before it stopped may still be in the pty (the reader runs beside: a slow machine, an
	// emulated one): wait for them, then nothing after the screen's end (no frame drawn on the shell's screen)
	for end := time.Now().Add(2 * time.Second); !altLeft(c.out.String()) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	out := c.out.String()
	if !altLeft(out) || !cursorShown(out) {
		t.Fatalf("stopped on the full screen: %q", tail(out))
	}
	if after := out[strings.LastIndex(out, "\x1b[?1049l"):]; strings.Contains(after, "\x1b[?2026h") || strings.Contains(after, "\x1b[2K") {
		t.Fatalf("a frame drawn after the screen's end, on the shell's screen: %q", after)
	}
	if st := stty(t, c.s); st != c.before {
		t.Fatalf("stopped: settings %s, before %s", st, c.before)
	}
	n := len(c.out.String())
	syscall.Kill(-c.pid, syscall.SIGCONT)
	until(t, "fg: the full screen not entered again", func() bool { return !altLeft(c.out.String()) })
	// the screen drawn whole: its header and every row erased and drawn (24 rows), not only what changed
	until(t, "fg: the screen not drawn whole", func() bool {
		return strings.Count(c.out.String()[n:], "\x1b[2K") >= 24 && strings.Contains(c.out.String()[n:], shows)
	})
	c.m.WriteString("q")
}

// TestFullResize: a window made narrower and shorter: the next frame draws the screen whole at its new size.
func TestFullResize(t *testing.T) {
	c := startChild(t, "full")
	c.out.waitN(t, "\x1b[?2026l", 4) // frames drawn as lines come
	n := len(c.out.String())
	ws := struct{ Row, Col, X, Y uint16 }{12, 50, 0, 0}
	ioctl(c.s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		o := c.out.String()[n:]
		if i := strings.Index(o, "\x1b[1;1H\x1b[2K"); i >= 0 && strings.Count(o[i:], "\x1b[2K") >= 12 {
			// the header's count of lines ends a cell before the window's new right edge (50), not the old (80)
			h := regexp.MustCompile(`\x1b\[(?:1;)?(\d+)[GH](?:\x1b\[[\d;]*m)*(\d+ lines)`).FindStringSubmatch(o[i:])
			if h != nil { // else the frame is still coming
				if at, _ := strconv.Atoi(h[1]); at-1+len(h[2]) != 49 {
					t.Fatalf("the header not at the new width: %q", tail(o))
				}
				break
			}
		}
		if time.Now().After(end) {
			t.Fatalf("a resize not drawn whole: %q", tail(o))
		}
	}
	c.m.WriteString("q")
	if code := c.exit(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

// fullChild is the child of the full screen's pty tests: a log view on the pty's full screen, a line every 20 ms.
func fullChild(scenario string) {
	tm := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer tm.Restore()
	tm.Probe()
	v := NewLogView(1000, 1<<20)
	v.SetTitle("logs web")
	var armed, armedEnd, armedKey atomic.Bool
	frameHook = func(at int) {
		if at == 2 && armedKey.Load() {
			panic("boom in the key reader")
		}
		if at == 0 && armed.Load() {
			panic("boom in Begin")
		}
		if at == 1 && armedEnd.Load() {
			panic("boom in End")
		}
	}
	u := Run(tm, v)
	if u == nil {
		fmt.Println("NOT FULL")
		os.Exit(9)
	}
	defer u.Stop()
	go func() {
		for i := 1; ; i++ {
			v.Add([]byte("12:00:00 web | "), fmt.Appendf(nil, "line %d \x1b]0;owned\x07\x1b[2J", i), i%5 == 0)
			u.Kick()
			time.Sleep(20 * time.Millisecond)
		}
	}()
	switch scenario {
	case "full-panic", "full-panic-frame", "full-panic-end", "full-panic-begin", "full-panic-goroutine", "full-panic-key",
		"full-panic-locked":
		// the next key (the test's "x") sets it off: wait for it on the view's own reader (it reaches the log
		// view's search as text after '/')
		v.key(key('/'))
		for {
			time.Sleep(5 * time.Millisecond)
			v.mu.Lock()
			typed := v.nq > 0
			v.mu.Unlock()
			if typed {
				break
			}
		}
		switch scenario {
		case "full-panic":
			panic("boom")
		case "full-panic-frame":
			v.mu.Lock()
			v.lines = nil // the next frame indexes past it, the screen's lock held
			v.mu.Unlock()
		case "full-panic-end":
			armedEnd.Store(true)
		case "full-panic-begin":
			armed.Store(true)
		case "full-panic-goroutine":
			go func() {
				defer u.Guard()
				panic("boom in a goroutine")
			}()
		case "full-panic-locked":
			go func() {
				defer u.Guard()
				v.mu.Lock() // never unlocked: the next frame waits on it for ever
				u.Kick()
				time.Sleep(50 * time.Millisecond)
				panic("boom holding the lock")
			}()
		case "full-panic-key":
			armedKey.Store(true) // the next key (the test's Enter) panics on the key reader
		}
		u.Kick()
		time.Sleep(time.Hour)
	}
	code := <-u.Quit()
	if code != 0 {
		u.Stop()
		tm.Restore()
		os.Exit(code)
	}
}

// TestFullIdle (an idle dashboard makes 0 system calls a second): a dashboard where nothing changes draws no
// frame and writes nothing (its loop waits on its channels: no timer, no size read) until something does; a change
// writes only what changed.
func TestFullIdle(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	go func() {
		b := make([]byte, 4096)
		for {
			if _, err := m.Read(b); err != nil {
				return
			}
		}
	}()
	ws := struct{ Row, Col, X, Y uint16 }{24, 80, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
	defer tm.Restore()
	d := new(Dash)
	fillDash(d, 2)
	u := Run(tm, d)
	if u == nil {
		t.Fatal("no full screen")
	}
	defer u.Stop()
	time.Sleep(100 * time.Millisecond)
	st := u.Stats()
	if st.Frames == 0 {
		t.Fatal("no frame drawn")
	}
	time.Sleep(1200 * time.Millisecond)
	if st2 := u.Stats(); st2.Frames != st.Frames || st2.Idle != st.Idle || st2.Bytes != st.Bytes {
		t.Fatalf("idle: %+v, then %+v", st, st2)
	}
	u.Do(func() { fillDash(d, 2) }) // a poll that changed nothing: a frame, no byte
	time.Sleep(50 * time.Millisecond)
	if st3 := u.Stats(); st3.Bytes != st.Bytes || st3.Idle != st.Idle+1 {
		t.Fatalf("an unchanged poll wrote: %+v, before %+v", st3, st)
	}
	u.Do(func() { d.Spark.Add(5e6) })
	time.Sleep(50 * time.Millisecond)
	if st4 := u.Stats(); st4.Bytes == st.Bytes || st4.Bytes-st.Bytes > 64 {
		t.Fatalf("a sample: %d bytes", st4.Bytes-st.Bytes)
	}
}

// TestFullFrameZeroAlloc: a frame on the real path (Full.frame: the screen's Begin, the
// view drawn, End's render, term's fenced write to a pty) allocates nothing, a line added each frame: wrapped tall
// non-ASCII lines, a search's highlights, the oldest held (g), cut lines scrolled across, and a dashboard's.
func TestFullFrameZeroAlloc(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	go func() {
		b := make([]byte, 64<<10)
		for {
			if _, err := m.Read(b); err != nil {
				return
			}
		}
	}()
	ws := struct{ Row, Col, X, Y uint16 }{30, 100, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Color: true, Basic: true})
	defer tm.Restore()
	f := draw.NewFull(tm)
	if f == nil {
		t.Fatal("no full screen")
	}
	f.Start()
	defer f.Stop()
	v := NewLogView(500, 1<<20)
	v.SetTitle("logs web")
	u := &Full{t: tm, f: f, look: defaultLook, w: v}
	tall := []byte(strings.Repeat("中文 wide ünïcödé 😀 ", 30))
	head := []byte("12:00:00 web | ")
	for i := 0; i < 600; i++ {
		v.Add(head, tall, i%3 == 0)
	}
	v.key(key('/'))
	for _, c := range "wide" {
		v.key(key(term.Key(c)))
	}
	v.key(key(term.KeyEnter))
	i := 0
	for _, keys := range []string{"G", "g", "k", "w", "llll"} {
		for _, c := range keys {
			v.key(key(term.Key(c)))
		}
		u.frame()
		if n := allocs.In(allocs.Frames/4, func() {
			i++
			v.Add(head, tall[:len(tall)-i%7*4], i%2 == 0)
			u.frame()
		}); n != 0 {
			t.Errorf("after %q: %v allocs a frame", keys, n)
		}
	}
	d := new(Dash)
	fillDash(d, 6)
	u = &Full{t: tm, f: f, look: defaultLook, w: d}
	u.frame()
	if n := allocs.In(allocs.Frames/4, func() {
		d.Spark.Add(int64(i) * 1e6)
		i++
		u.frame()
	}); n != 0 {
		t.Errorf("a dashboard: %v allocs a frame", n)
	}
}

// TestFullDo: what a widget shows is changed from many goroutines at once, with frames and keys between, and needs no
// lock of its own (go test -race); a frame asked for by the clock comes.
func TestFullDo(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	ws := struct{ Row, Col, X, Y uint16 }{10, 40, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	out := collect(m)
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
	n := &note{name: "n:", turn: true}
	u := Run(tm, n)
	if u == nil {
		t.Fatal("no full screen")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 50 {
				u.Do(func() { n.keys = append(n.keys[:0], 'z') })
			}
		})
	}
	m.WriteString("k")
	wg.Wait()
	frames := u.Stats().Idle + u.Stats().Frames
	until(t, "the clock's frame did not come", func() bool { return u.Stats().Idle+u.Stats().Frames > frames+1 })
	m.WriteString("\r")
	if code := <-u.Quit(); code != 0 {
		t.Errorf("quit %d", code)
	}
	u.Stop()
	if o := out.String(); !strings.Contains(o, "n:") {
		t.Errorf("%q", o)
	}
	(*Full)(nil).Do(func() { n.name = "ran" })
	if n.name != "ran" {
		t.Error("a nil Full does not run it")
	}
}

// TestFullStopTwice: Stop from two goroutines at once (a quit and a Guard) closes
// nothing twice.
func TestFullStopTwice(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	go func() {
		b := make([]byte, 4096)
		for {
			if _, err := m.Read(b); err != nil {
				return
			}
		}
	}()
	for i := 0; i < 300; i++ {
		tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
		u := Run(tm, new(Dash))
		if u == nil {
			t.Fatal("no full screen")
		}
		var wg sync.WaitGroup
		var ready sync.WaitGroup
		ready.Add(1)
		for k := 0; k < 4; k++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ready.Wait()
				u.Stop()
			}()
		}
		ready.Done()
		wg.Wait()
	}
}

// glides is a widget that asks for a frame after each, and counts them.
type glides struct{ n, keys, seen int }

func (w *glides) Height(int) (int, int) { return 1, 1 }
func (w *glides) Draw(f *Frame) {
	w.n++
	w.seen = w.keys
	f.Text(w.n%f.W, 0, 1, "x", f.Look.Theme.Text)
	f.Again(f.Now)
}
func (w *glides) Event(term.Event) Result { w.keys++; return Used }

// TestKeyInMotion: a key while something moves is drawn at once, not at the next beat, and there are no more than 60 frames a second for it.
func TestKeyInMotion(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	ws := struct{ Row, Col, X, Y uint16 }{20, 40, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
	defer tm.Restore()
	collect(m)
	w := &glides{}
	u := Run(tm, w)
	defer u.Stop()
	n, begin := 0, time.Now()
	u.Do(func() { n = w.n })
	quick := 0
	for i := range 40 {
		time.Sleep(time.Duration(20+i%17) * time.Millisecond) // off the beat
		m.WriteString("k")
		time.Sleep(4 * time.Millisecond)
		u.Do(func() {
			if w.seen == i+1 {
				quick++
			}
		})
	}
	u.Do(func() { n = w.n - n })
	if most := int(time.Since(begin)*60/time.Second) + 3; n > most {
		t.Errorf("%d frames, over %d", n, most)
	}
	if quick < 20 { // of the beat's 16.7 ms a quarter would do by chance, 10; a loaded machine misses some, 12 in a virtual one beside another
		t.Errorf("%d of 40 keys were drawn within 4 ms", quick)
	}
}
