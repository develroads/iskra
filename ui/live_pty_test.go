//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// The in-place region on every way out, on real
// pseudo-terminals: a child (this test binary, TestLiveChild) draws a board in place on the pty; the test is the
// terminal (it answers the probe) and the shell (a session leader keeps the terminal; the test compares the
// terminal's settings by stty before and after). After each way out the cursor is shown (the last DECTCEM is on),
// the settings are as before, the lines printed above the region are intact, and a signal's exit code is 128 + n.

type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func collect(m *os.File) *output {
	o := &output{}
	go func() {
		var buf [4096]byte
		for {
			n, err := m.Read(buf[:])
			o.mu.Lock()
			o.b.Write(buf[:n])
			o.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return o
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

func (o *output) waitN(t *testing.T, s string, n int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if strings.Count(o.String(), s) >= n {
			return
		}
	}
	t.Fatalf("%q (%d) never came; output %q", s, n, o.String())
}

func (o *output) number(t *testing.T, key string) int {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		s := o.String()
		if i := strings.Index(s, key); i >= 0 {
			s = s[i+len(key):]
			if j := strings.IndexAny(s, "\r\n"); j >= 0 {
				n, err := strconv.Atoi(s[:j])
				if err != nil {
					t.Fatalf("%s%q", key, s[:j])
				}
				return n
			}
		}
	}
	t.Fatalf("%q never came; output %q", key, o.String())
	return 0
}

// stty is the terminal's settings (stty -g on it), PENDIN left out (the kernel's, not a setting).
func stty(t *testing.T, s *os.File) string {
	t.Helper()
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = s
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	g := strings.TrimSpace(string(out))
	f := strings.Split(g, ":")
	for i, kv := range f {
		if runtime.GOOS == "darwin" {
			if v, ok := strings.CutPrefix(kv, "lflag="); ok {
				n, _ := strconv.ParseUint(v, 16, 64)
				f[i] = "lflag=" + strconv.FormatUint(n&^pendin, 16)
			}
		} else if i == 3 {
			n, _ := strconv.ParseUint(kv, 16, 64)
			f[i] = strconv.FormatUint(n&^pendin, 16)
		}
	}
	return strings.Join(f, ":")
}

type child struct {
	m, s   *os.File
	leader *exec.Cmd
	pid    int
	out    *output
	before string
}

func startChild(t *testing.T, scenario string) *child {
	t.Helper()
	if testing.Short() {
		t.Skip("starts processes on a pty")
	}
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	ws := struct{ Row, Col, X, Y uint16 }{24, 80, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	c := &child{m: m, s: s}
	c.before = stty(t, s)
	c.leader = exec.Command(os.Args[0], "-test.run=^TestLiveChild$")
	c.leader.Env = []string{"ISKRA_UI_CHILD=leader", "ISKRA_UI_PROG=" + scenario, "TERM=xterm-256color",
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	c.leader.Stdin, c.leader.Stdout, c.leader.Stderr = s, s, s
	c.leader.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	c.out = collect(m)
	if err := c.leader.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c.pid > 0 {
			syscall.Kill(-c.pid, syscall.SIGKILL)
		}
		c.leader.Process.Kill()
		c.leader.Wait()
		m.Close()
		s.Close()
	})
	c.pid = c.out.number(t, "PID=")
	if strings.HasSuffix(scenario, "-quiet") { // it asks nothing
		return c
	}
	// the probe: answered as a terminal with synchronized output
	c.out.waitN(t, "\x1b[c", 1)
	if !strings.HasSuffix(scenario, "-late") { // the test answers, after the probe's limit
		c.m.WriteString("\x1b[?2026;2$y\x1b[?62;22c")
	}
	return c
}

func (c *child) exit(t *testing.T) int {
	t.Helper()
	return c.out.number(t, "EXIT=")
}

func leader() {
	cmd := exec.Command(os.Args[0], "-test.run=^TestLiveChild$")
	cmd.Env = append(os.Environ(), "ISKRA_UI_CHILD="+os.Getenv("ISKRA_UI_PROG"))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Foreground: true, Ctty: 0}
	signal.Ignore(syscall.SIGTTOU, syscall.SIGTTIN)
	if err := cmd.Start(); err != nil {
		fmt.Println("START", err)
		os.Exit(1)
	}
	fmt.Printf("PID=%d\n", cmd.Process.Pid)
	err := cmd.Wait()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
		if st, ok := ee.Sys().(syscall.WaitStatus); ok && st.Signaled() {
			code = 128 + int(st.Signal())
		}
	}
	fmt.Printf("EXIT=%d\n", code)
	time.Sleep(time.Hour)
}

func stopped(pid int) bool {
	if runtime.GOOS == "linux" {
		b, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if i := bytes.LastIndexByte(b, ')'); i > 0 && i+2 < len(b) {
			return b[i+2] == 'T' || b[i+2] == 't'
		}
		return false
	}
	out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return bytes.HasPrefix(bytes.TrimSpace(out), []byte("T"))
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatal(what)
}

// cursorShown: the last DECTCEM the child wrote shows the cursor.
func cursorShown(out string) bool {
	return strings.LastIndex(out, "\x1b[?25h") > strings.LastIndex(out, "\x1b[?25l")
}

func TestLivePaths(t *testing.T) {
	for _, v := range []struct {
		name string
		do   func(t *testing.T, c *child)
		code int
	}{
		{"return", func(t *testing.T, c *child) { c.m.WriteString("q\n") }, 0},
		{"sigint", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGINT) }, 130},
		{"ctrl-c", func(t *testing.T, c *child) { c.m.WriteString("\x03") }, 130},
		{"sigterm", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGTERM) }, 143},
		{"sighup", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGHUP) }, 129},
		{"sigquit", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGQUIT) }, 131},
		{"panic", func(t *testing.T, c *child) { c.m.WriteString("p\n") }, 2},
		{"panic in a frame", func(t *testing.T, c *child) { c.m.WriteString("f\n") }, 2},
		{"panic in the region's End", func(t *testing.T, c *child) { c.m.WriteString("e\n") }, 2},
		{"sigtstp", func(t *testing.T, c *child) {
			syscall.Kill(c.pid, syscall.SIGTSTP)
			until(t, "the child did not stop", func() bool { return stopped(c.pid) })
			if !cursorShown(c.out.String()) {
				t.Fatalf("stopped with the cursor hidden: %q", c.out.String())
			}
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("stopped: settings %s, before %s", st, c.before)
			}
			c.m.WriteString("")                       // the shell would print its lines here
			n := strings.Count(c.out.String(), "web") // while stopped: the board may be drawn again at once after the fg
			syscall.Kill(-c.pid, syscall.SIGCONT)
			until(t, "fg: the cursor not hidden again", func() bool { return !cursorShown(c.out.String()) })
			c.m.WriteString("r\n") // a frame after fg
			until(t, "fg: the board not drawn again", func() bool { return strings.Count(c.out.String(), "web") > n })
			c.m.WriteString("q\n")
		}, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			c := startChild(t, "live")
			c.out.waitN(t, "READY", 1)
			c.out.waitN(t, "web", 1)
			if cursorShown(c.out.String()) {
				t.Fatal("the cursor not hidden while the board is drawn")
			}
			v.do(t, c)
			if code := c.exit(t); code != v.code {
				t.Fatalf("exit %d, want %d; output %q", code, v.code, c.out.String())
			}
			time.Sleep(20 * time.Millisecond)
			out := c.out.String()
			if !cursorShown(out) {
				t.Fatalf("the cursor left hidden: %q", out)
			}
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("settings %s, before %s", st, c.before)
			}
			if strings.Contains(v.name, "panic") && !strings.Contains(out, "panic: ") {
				t.Fatal("no panic told")
			}
			// the panic's words begin on their own line: after the region, not over it
			if i := strings.Index(out, "panic: "); i > 0 && !strings.HasSuffix(strings.TrimSuffix(out[:i], "\x1b[?7h\x1b[?25h"), "\n") {
				t.Fatalf("the panic written over the region: %q", out[max(i-40, 0):i+12])
			}
		})
	}
}

// TestLiveScreen: what a terminal shows after the board ran, lines printed above it, a resize and the end: the
// lines above intact and in order, the board's last frame below them, nothing left of an earlier frame.
func TestLiveScreen(t *testing.T) {
	c := startChild(t, "live")
	c.out.waitN(t, "READY", 1)
	c.out.waitN(t, "web", 1)
	ws := struct{ Row, Col, X, Y uint16 }{24, 50, 0, 0}
	ioctl(c.s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws)) // the kernel sends SIGWINCH once (the pty is the child's)
	c.m.WriteString("w\n")                                   // the board's loop takes the signal: the region must still see the new width
	c.out.waitN(t, "width ", 1)
	if out := c.out.String(); !strings.Contains(out, "width 49") {
		t.Fatalf("the region's width after a resize to 50 columns: %q", out[strings.LastIndex(out, "width "):])
	}
	c.m.WriteString("l\n") // a line above
	c.out.waitN(t, "line two", 1)
	c.m.WriteString("q\n")
	if code := c.exit(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
	out := c.out.String()
	i, j := strings.Index(out, "READY"), strings.LastIndex(out, "line two")
	if i < 0 || j < i {
		t.Fatalf("%q", out)
	}
	if strings.Count(out, "\x1b[?25l") != 1 || strings.Count(out, "\x1b[?25h") != 1 {
		t.Fatalf("the cursor hidden %d times, shown %d: %q", strings.Count(out, "\x1b[?25l"),
			strings.Count(out, "\x1b[?25h"), out)
	}
}

func TestLiveChild(t *testing.T) {
	scenario := os.Getenv("ISKRA_UI_CHILD")
	if scenario == "" {
		t.Skip("the child of the pty tests")
	}
	if scenario == "leader" {
		leader()
	}
	if prog, ok := strings.CutPrefix(scenario, "exec "); ok { // a program of its own
		args := strings.Fields(prog)
		t.Fatal(syscall.Exec(args[0], args, os.Environ()))
	}
	if strings.HasPrefix(scenario, "app") {
		appChild(scenario)
		return
	}
	if strings.HasPrefix(scenario, "probe") {
		probeChild(strings.TrimSuffix(scenario, "-late"))
		return
	}
	if strings.HasPrefix(scenario, "ask") {
		askChild(scenario)
		return
	}
	if scenario == "flow" {
		flowChild(term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout)))
	}
	if scenario == "choose-inline" {
		chooseInline(term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout)))
	}
	if scenario == "choose" {
		chooseChild()
		return
	}
	if strings.HasPrefix(scenario, "full") {
		fullChild(scenario)
		return
	}
	tm := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer tm.Restore()
	tm.Probe() // the program's own probe: the region then uses synchronized output (the test's terminal has it)
	m := NewMulti()
	l := Start(tm, m)
	if l == nil {
		fmt.Println("NOT LIVE")
		os.Exit(9)
	}
	defer l.Stop(true)
	l.Print([]byte("READY\nline one\n"))
	now := time.Now().UnixNano()
	m.End(m.Spin("plan", 0, now), Done, "", now+41e6)
	m.Spin("images", 0, now)
	p := m.Bar("web", 100<<20, Bytes, 0, now)
	go func() {
		for {
			time.Sleep(20 * time.Millisecond)
			p.Cur.Add(1 << 16)
		}
	}()
	var b [64]byte
	for {
		n, err := os.Stdin.Read(b[:])
		if err != nil {
			return
		}
		switch {
		case bytes.IndexByte(b[:n], 'q') >= 0:
			return
		case bytes.IndexByte(b[:n], 'p') >= 0:
			panic("boom")
		case bytes.IndexByte(b[:n], 'f') >= 0:
			m.lock()
			m.lines[0] = ref{true, len(m.pr) + 1} // the next frame panics on the board's goroutine
			m.unlock()
			l.Kick()
			time.Sleep(time.Hour)
		case bytes.IndexByte(b[:n], 'e') >= 0:
			m.lock()
			l.end = func() int { panic("boom in End") } // the next frame's End panics, the region's lock held
			m.unlock()
			l.Kick()
			time.Sleep(time.Hour)
		case bytes.IndexByte(b[:n], 'l') >= 0:
			l.Print([]byte("line two\n"))
		case bytes.IndexByte(b[:n], 'r') >= 0:
			m.Retext(1, "images again")
		case bytes.IndexByte(b[:n], 'w') >= 0:
			time.Sleep(300 * time.Millisecond) // frames drawn meanwhile (the bar moves every 20 ms)
			l.Print(fmt.Appendf(nil, "width %d\n", l.r.Width()))
		}
	}
}

// TestLiveResize: the board's loop takes the window's signal from the region's channel; the region must still read
// the new size at the next frame (it once waited for a signal the loop had taken, and drew at the old width).
func TestLiveResize(t *testing.T) {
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
	tm := term.Open(nil, s, term.Mode{Rung: term.Rich, Terminal: true, Basic: true})
	defer tm.Restore()
	b := NewMulti()
	l := Start(tm, b)
	if l == nil {
		t.Fatal("not live")
	}
	defer l.Stop(true)
	now := time.Now().UnixNano()
	b.End(b.Spin("plan", 0, now), Done, "", now) // nothing animated: the loop waits on its channels alone
	l.Kick()
	time.Sleep(50 * time.Millisecond)
	if w := l.r.Width(); w != 79 {
		t.Fatalf("width %d", w)
	}
	ws.Col = 50
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	syscall.Kill(os.Getpid(), syscall.SIGWINCH)
	deadline := time.Now().Add(2 * time.Second)
	for l.r.Width() != 49 {
		if time.Now().After(deadline) {
			t.Fatalf("the region's width after a resize to 50 columns: %d", l.r.Width())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// wideNote is a widget that says how wide its last frame was.
type wideNote struct{ w atomic.Int64 }

func (n *wideNote) Height(int) (int, int)   { return 1, 1 }
func (n *wideNote) Draw(f *Frame)           { n.w.Store(int64(f.W)); f.S.Text(0, 0, "x", draw.Style{}) }
func (n *wideNote) Event(term.Event) Result { return Ignored }

// TestTook: a host has the signal for a new size before what it draws on has it: the frame it draws for that is laid out for the new
// size all the same.
func TestTook(t *testing.T) {
	for name, run := range map[string]func(tm *term.Term, out *output, resized func(chan os.Signal)){
		"live": func(tm *term.Term, out *output, resized func(chan os.Signal)) {
			b := NewMulti()
			b.End(b.Spin(strings.Repeat("a", 60), 0, 0), Done, "", 0)
			l := Start(tm, b)
			defer l.Stop(true)
			l.Kick()
			out.waitN(t, "aaaaa", 1)
			resized(l.resized)
			until(t, "live: laid out for the old size", func() bool { return strings.Contains(out.String(), defaultLook.Glyphs.More) })
		},
		"full": func(tm *term.Term, _ *output, resized func(chan os.Signal)) {
			w := &wideNote{}
			u := Run(tm, w)
			defer u.Stop()
			until(t, "no frame", func() bool { return w.w.Load() == 80 })
			resized(u.resized)
			until(t, "full: laid out for the old size", func() bool { return w.w.Load() == 50 })
		},
		"in place": func(tm *term.Term, _ *output, resized func(chan os.Signal)) {
			w, h := &wideNote{}, NewInline(tm)
			defer h.Close()
			h.While(w, func(context.Context) error {
				until(t, "no frame", func() bool { return w.w.Load() == 79 })
				resized(h.resized)
				until(t, "in place: laid out for the old size", func() bool { return w.w.Load() == 49 })
				return nil
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, s, err := openPty()
			if err != nil {
				t.Skip("no pty:", err)
			}
			defer m.Close()
			defer s.Close()
			size := func(cols uint16) {
				ws := struct{ Row, Col, X, Y uint16 }{24, cols, 0, 0}
				ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws)) // no signal: the test has no controlling terminal
			}
			size(80)
			tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
			defer tm.Restore()
			run(tm, collect(m), func(c chan os.Signal) {
				time.Sleep(200 * time.Millisecond) // the frames before are drawn: a region's End reads the size itself
				size(50)
				c <- syscall.SIGWINCH
			})
		})
	}
}

// TestLiveIdle (an idle dashboard makes 0 system calls a second): a board with nothing running draws no frame
// and writes nothing (its loop waits on its channels: no timer, no size read) until something changes.
func TestLiveIdle(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	var drawn atomic.Int64 // the bytes the terminal had
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := m.Read(b)
			if err != nil {
				return
			}
			drawn.Add(int64(n))
		}
	}()
	ws := struct{ Row, Col, X, Y uint16 }{24, 80, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	tm := term.Open(nil, s, term.Mode{Rung: term.Rich, Terminal: true, Basic: true})
	defer tm.Restore()
	b := NewMulti()
	l := Start(tm, b)
	if l == nil {
		t.Fatal("not live")
	}
	defer l.Stop(true)
	now := time.Now().UnixNano()
	p := b.Bar("web", 100, Bytes, 0, now)
	p.Cur.Store(100)
	b.Finish(p, Done, "", now)
	l.Kick()
	time.Sleep(100 * time.Millisecond)
	was := drawn.Load()
	if was == 0 {
		t.Fatal("no frame drawn")
	}
	time.Sleep(1200 * time.Millisecond)
	if n := drawn.Load(); n != was {
		t.Fatalf("idle: %d bytes, then %d", was, n)
	}
	b.Note(p, "kept") // a change draws again
	l.Kick()
	time.Sleep(50 * time.Millisecond)
	if drawn.Load() == was {
		t.Fatal("a change drew nothing")
	}
}
