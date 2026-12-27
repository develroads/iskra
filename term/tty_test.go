//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The terminal's state on every exit path, on real pseudo-terminals: a child process (this test binary,
// TestPtyChild) runs with the pty as its controlling terminal; the test is the terminal emulator (it answers the
// probe) and the shell (it compares the terminal's settings before and after, and the modes sent and taken back).

func ttyState(t *testing.T, f *os.File) state {
	t.Helper()
	s, err := getState(f.Fd(), f.Fd())
	if err != nil {
		t.Fatal(err)
	}
	// PENDIN is the kernel's, not a setting: darwin sets it on every switch back to canonical mode (`stty -icanon;
	// stty icanon` sets it too) and clears it at the next input
	s.t.Lflag &^= syscall.PENDIN
	return s
}

// The echo turned off and put back as it was: a terminal whose echo was off before keeps it off (the first
// program built on iskra held the same in its secret prompt).
func TestNoEchoRestore(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	defer m.Close()
	defer s.Close()
	for _, echoBefore := range []bool{true, false} {
		st := ttyState(t, s)
		if echoBefore {
			st.t.Lflag |= syscall.ECHO
		} else {
			st.t.Lflag &^= syscall.ECHO
		}
		setState(s.Fd(), s.Fd(), &st)
		before := ttyState(t, s)
		tm := Open(s, s, Mode{Rung: Plain, Input: true})
		if err := tm.NoEcho(); err != nil {
			t.Fatal(err)
		}
		if mid := ttyState(t, s); echoes(&mid) {
			t.Fatal("the echo still on")
		}
		tm.Restore()
		tm.Restore() // twice: harmless
		if after := ttyState(t, s); after != before {
			t.Fatalf("echo before %v: the settings not put back as they were", echoBefore)
		}
	}
}

// A secret typed on a terminal: not echoed, read whole, the settings put back.
func TestSecretPty(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	defer m.Close()
	defer s.Close()
	out := collect(m)
	before := ttyState(t, s)
	tm := Open(s, s, Mode{Rung: Rich, Input: true, Terminal: true})
	go func() {
		out.wait(t, "(not shown): ") // typed once the prompt is up (the echo is off by then)
		m.Write([]byte("hunter2\r"))
	}()
	var buf [64]byte
	n, err := tm.Secret("the value (not shown): ", buf[:], "--value")
	if err != nil || string(buf[:n]) != "hunter2" {
		t.Fatalf("%q %v", buf[:n], err)
	}
	if after := ttyState(t, s); after != before {
		t.Fatal("the settings not put back")
	}
	out.wait(t, "(not shown): ")
	time.Sleep(50 * time.Millisecond)
	if strings.Contains(out.String(), "hunter2") {
		t.Fatalf("the secret was echoed: %q", out.String())
	}
	// too long: read to the line's end and wiped, the next line is the next answer's
	go func() {
		out.wait(t, "v: ")
		m.Write([]byte(strings.Repeat("x", 100) + "\nok\n"))
	}()
	if n, err := tm.Secret("v: ", buf[:], ""); err != ErrTooLong || n != 0 || !bytes.Equal(buf[:], make([]byte, 64)) {
		t.Fatalf("%d %v %q", n, err, buf[:])
	}
	if n, err := tm.Line("w: ", buf[:], ""); err != nil || string(buf[:n]) != "ok" {
		t.Fatalf("%q %v", buf[:n], err)
	}
}

// output is what the child wrote, as it comes.
type output struct {
	mu  sync.Mutex
	b   bytes.Buffer
	eof chan struct{}
}

func collect(m *os.File) *output {
	o := &output{eof: make(chan struct{})}
	go func() {
		var buf [4096]byte
		for {
			n, err := m.Read(buf[:])
			o.mu.Lock()
			o.b.Write(buf[:n])
			o.mu.Unlock()
			if err != nil {
				close(o.eof)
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

// wait until s is in the output (its n-th occurrence, n from 1).
func (o *output) waitN(t *testing.T, s string, n int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if strings.Count(o.String(), s) >= n {
			return
		}
	}
	t.Fatalf("%q (%d) never came; output %q", s, n, o.String())
}

func (o *output) wait(t *testing.T, s string) { t.Helper(); o.waitN(t, s, 1) }

// number waits for key and the number after it, its line ended (the line may come in two reads).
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

// child is TestPtyChild on a fresh pty, in the foreground of a session whose leader (the same binary, as a shell
// would be) stays alive: when a session's leader exits, the system revokes its terminal, and its settings could no
// longer be read.
type child struct {
	m, s   *os.File
	leader *exec.Cmd
	pid    int
	out    *output
	before state // the settings before the child started
}

// kid is the pid of the child's own child (the raw scenario's `sleep`).
func (c *child) kid(t *testing.T) int {
	t.Helper()
	return c.out.number(t, "KID=")
}

func startChild(t *testing.T, scenario string, setup func(s *os.File)) *child {
	t.Helper()
	if testing.Short() {
		t.Skip("starts processes on a pty")
	}
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	if setup != nil {
		setup(s)
	}
	c := &child{m: m, s: s}
	c.before = ttyState(t, s) // before the child can change it (Linux runs it soon enough to probe first)
	c.leader = exec.Command(os.Args[0], "-test.run=^TestPtyChild$")
	c.leader.Env = []string{"ISKRA_TERM_CHILD=leader", "ISKRA_TERM_PROG=" + scenario, "TERM=xterm-256color",
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	c.leader.Stdin, c.leader.Stdout, c.leader.Stderr = s, s, s
	c.leader.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	c.out = collect(m)
	if err := c.leader.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c.pid > 0 {
			syscall.Kill(-c.pid, syscall.SIGKILL) // the child and its own
		}
		c.leader.Process.Kill()
		c.leader.Wait()
		m.Close()
		s.Close()
	})
	c.pid = c.out.number(t, "PID=")
	return c
}

func (c *child) signal(sig syscall.Signal) { syscall.Kill(c.pid, sig) }

// answer plays a terminal that knows synchronized output and the kitty protocol: it answers the probe's burst.
func (c *child) answer(t *testing.T) {
	t.Helper()
	c.out.wait(t, "\x1b[c")
	c.m.WriteString("\x1b[?2026;2$y\x1b[?2027;0$y\x1b[?2048;0$y\x1b[?0u\x1bP1+r524742=382F382F38\x1b\\" +
		"\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\\x1b[?62;22c")
}

// exit is the child's exit code (128 + n when a signal ended it), as the leader saw it.
func (c *child) exit(t *testing.T) int {
	t.Helper()
	c.out.wait(t, "EXIT=")
	o := c.out.String()
	o = o[strings.Index(o, "EXIT=")+5:]
	if i := strings.IndexAny(o, "\r\n"); i >= 0 {
		o = o[:i]
	}
	code, err := strconv.Atoi(o)
	if err != nil {
		t.Fatalf("exit %q", o)
	}
	return code
}

// leader is the session's leader: it starts the child in a process group of its own in the terminal's foreground
// (as a shell with job control does), says its pid and its exit, and stays.
func leader() {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPtyChild$")
	cmd.Env = append(os.Environ(), "ISKRA_TERM_CHILD="+os.Getenv("ISKRA_TERM_PROG"))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Foreground: true, Ctty: 0}
	signal.Ignore(syscall.SIGTTOU, syscall.SIGTTIN)
	if os.Getenv("ISKRA_TERM_PROG") == "raw-nohup" {
		signal.Ignore(syscall.SIGHUP) // as nohup: inherited, ignored in the child from its start
	}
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

// balanced: every mode the child turned on it turned off, the last word on each is off.
func balanced(t *testing.T, out string) {
	t.Helper()
	for i := range modeOn {
		on, off := strings.LastIndex(out, modeOn[i]), strings.LastIndex(out, modeOff[i])
		if on >= 0 && off < on {
			t.Errorf("%q turned on and left on; output %q", modeOn[i], out)
		}
		if strings.Count(out, modeOn[i]) != strings.Count(out, modeOff[i]) {
			t.Errorf("%q: %d on, %d off", modeOn[i], strings.Count(out, modeOn[i]), strings.Count(out, modeOff[i]))
		}
	}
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

// TestRestorePaths: raw mode with bracketed paste, focus and mouse reports and the kitty protocol pushed (the
// probe found it), a child process running (`sleep`, as a program's ssh or docker), then each way out: a normal
// return, Ctrl-C read as a key, SIGINT, SIGTERM, SIGHUP, SIGQUIT, a panic, Ctrl-Z read as a key (stop, fg, then
// return), SIGTSTP (stop, fg, then return). After each the terminal's settings equal the ones before, every mode
// sent was taken back in the reverse order, and a stop stopped the child too.
func TestRestorePaths(t *testing.T) {
	for _, v := range []struct {
		name string
		do   func(t *testing.T, c *child, before, mid state)
		code int
	}{
		{"return", func(t *testing.T, c *child, _, _ state) { c.m.WriteString("q") }, 0},
		{"ctrl-c", func(t *testing.T, c *child, _, _ state) { c.m.WriteString("\x03") }, 130},
		{"sigint", func(t *testing.T, c *child, _, _ state) { c.signal(syscall.SIGINT) }, 130},
		{"sigterm", func(t *testing.T, c *child, _, _ state) { c.signal(syscall.SIGTERM) }, 143},
		{"sighup", func(t *testing.T, c *child, _, _ state) { c.signal(syscall.SIGHUP) }, 129},
		{"sigquit", func(t *testing.T, c *child, _, _ state) { c.signal(syscall.SIGQUIT) }, 131},
		{"panic", func(t *testing.T, c *child, _, _ state) { c.m.WriteString("p") }, 2},
		{"ctrl-z", func(t *testing.T, c *child, before, mid state) {
			c.m.WriteString("\x1a")
			fg(t, c, before, mid)
		}, 0},
		{"sigtstp", func(t *testing.T, c *child, before, mid state) {
			c.signal(syscall.SIGTSTP)
			fg(t, c, before, mid)
		}, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			c := startChild(t, "raw", nil)
			before := c.before
			c.answer(t)
			c.out.wait(t, "READY")
			mid := ttyState(t, c.s)
			if mid == before {
				t.Fatal("raw mode not applied")
			}
			out := c.out.String()
			for _, s := range []string{modeOn[0], modeOn[1], modeOn[2], modeOn[3]} {
				if !strings.Contains(out, s) {
					t.Fatalf("%q not sent; output %q", s, out)
				}
			}
			v.do(t, c, before, mid)
			if code := c.exit(t); code != v.code {
				t.Fatalf("exit %d, want %d; output %q", code, v.code, c.out.String())
			}
			if after := ttyState(t, c.s); after != before {
				t.Fatalf("the terminal's settings differ after the exit:\nbefore %+v\nafter  %+v", before, after)
			}
			time.Sleep(20 * time.Millisecond) // the last bytes through the pty
			out = c.out.String()
			balanced(t, out)
			// the way back in reverse: kitty popped first, paste last
			last := strings.LastIndex(out, modeOff[3])
			for _, i := range []int{2, 1, 0} {
				at := strings.LastIndex(out, modeOff[i])
				if at < last {
					t.Fatalf("%q before %q: %q", modeOff[i], out[last:], out)
				}
				last = at
			}
			if v.name == "panic" && !strings.Contains(c.out.String(), "boom") {
				t.Fatal("no panic told")
			}
		})
	}
}

// fg: the child stopped with the terminal as it was before, then continued with its own settings and modes again;
// then it returns.
func fg(t *testing.T, c *child, before, mid state) {
	t.Helper()
	until(t, "the child did not stop", func() bool { return stopped(c.pid) })
	until(t, "its child did not stop", func() bool { return stopped(c.kid(t)) })
	if st := ttyState(t, c.s); st != before {
		st2, _ := os.ReadFile("/proc/" + strconv.Itoa(c.pid) + "/stat")
		t.Fatalf("stopped: the terminal not put back:\nbefore %+v\nnow    %+v\n%s\n%q", before, st, st2, c.out.String())
	}
	balanced(t, c.out.String())
	syscall.Kill(-c.pid, syscall.SIGCONT) // the shell's fg: the job's group
	until(t, "continued: the program's settings not applied again", func() bool { return ttyState(t, c.s) == mid })
	until(t, "continued: the modes not sent again", func() bool { return strings.Count(c.out.String(), modeOn[3]) == 2 })
	if strings.Count(c.out.String(), modeOn[0]) != 2 || strings.Count(c.out.String(), modeOn[3]) != 2 {
		t.Fatalf("continued: the modes not sent again: %q", c.out.String())
	}
	c.m.WriteString("q")
}

// A secret prompt (echo off, the line discipline cooked): Ctrl-C there is SIGINT from the terminal; the echo is put
// back before the exit (130), and the line ends. An answer typed is never echoed.
func TestSecretPaths(t *testing.T) {
	t.Run("ctrl-c", func(t *testing.T) {
		c := startChild(t, "secret", nil)
		before := c.before
		c.out.wait(t, "secret: ")
		until(t, "echo not off", func() bool { st := ttyState(t, c.s); return !echoes(&st) })
		c.m.WriteString("abc\x03")
		if code := c.exit(t); code != 130 {
			t.Fatalf("exit %d; output %q", code, c.out.String())
		}
		if after := ttyState(t, c.s); after != before {
			t.Fatal("the settings differ after Ctrl-C")
		}
		if out := c.out.String(); strings.Contains(out, "abc") || !strings.HasSuffix(strings.TrimRight(out, "^C"), "\n") {
			t.Fatalf("output %q", out)
		}
	})
	t.Run("value", func(t *testing.T) {
		c := startChild(t, "secret", nil)
		before := c.before
		c.out.wait(t, "secret: ")
		c.m.WriteString("hunter2\n")
		c.out.wait(t, "len=7")
		if code := c.exit(t); code != 0 {
			t.Fatalf("exit %d", code)
		}
		if strings.Contains(c.out.String(), "hunter2") {
			t.Fatal("echoed")
		}
		if after := ttyState(t, c.s); after != before {
			t.Fatal("the settings differ")
		}
	})
	t.Run("echo off before", func(t *testing.T) {
		c := startChild(t, "secret", func(s *os.File) {
			st := ttyState(t, s)
			st.t.Lflag &^= syscall.ECHO
			setState(s.Fd(), s.Fd(), &st)
		})
		before := c.before
		c.out.wait(t, "secret: ")
		c.m.WriteString("x\n")
		c.exit(t)
		if after := ttyState(t, c.s); after != before || echoes(&after) {
			t.Fatal("the echo forced on after")
		}
	})
}

// TestProbe: the probe on a terminal that answers takes its replies (and well under 100 ms); on one that is
// silent it gives up at the limit, and the replies that come late are drained at the exit, never left for the shell
// to read as typed text. A key typed during the probe is kept for the program.
func TestProbe(t *testing.T) {
	t.Run("answered", func(t *testing.T) {
		c := startChild(t, "probe", nil)
		c.out.wait(t, "\x1b[c")
		c.m.WriteString("x") // typed during the probe
		c.answer(t)
		c.out.wait(t, "CAPS")
		c.m.WriteString("q")
		if code := c.exit(t); code != 0 {
			t.Fatalf("exit %d: %q", code, c.out.String())
		}
		out := c.out.String()
		line := out[strings.Index(out, "CAPS"):]
		line = line[:strings.IndexByte(line, '\n')]
		t.Log(line)
		for _, w := range []string{"answered=true", "sync=true", "clusters=false", "kitty=true", "truecolor=true",
			"dark=true", "pending=x"} {
			if !strings.Contains(line, w) {
				t.Errorf("%s not in %q", w, line)
			}
		}
		if strings.Count(out, "\x1b[c") != 1 {
			t.Error("drained though every reply had come")
		}
		took, _ := strconv.Atoi(line[strings.Index(line, "took=")+5 : strings.LastIndex(line, "us")])
		if took > 100_000 {
			t.Errorf("the probe took %d µs", took)
		}
	})
	t.Run("silent then late", func(t *testing.T) {
		c := startChild(t, "probe", nil)
		c.out.wait(t, "CAPS")
		start := time.Now()
		c.m.WriteString("\x1b[?2026;2$y\x1b[?1u\x1b[?62;22c") // the replies, late
		c.m.WriteString("q")
		if code := c.exit(t); code != 0 {
			t.Fatalf("exit %d", code)
		}
		out := c.out.String()
		if !strings.Contains(out, "answered=false") {
			t.Fatalf("%q", out)
		}
		t.Logf("drain and exit: %v", time.Since(start))
		// what a shell would read next: nothing
		st := ttyState(t, c.s)
		p := polled(st)
		setState(c.s.Fd(), c.s.Fd(), &p)
		var buf [64]byte
		n, _ := read(c.s.Fd(), buf[:])
		setState(c.s.Fd(), c.s.Fd(), &st)
		if n != 0 {
			t.Fatalf("left for the shell: %q", buf[:n])
		}
	})
	t.Run("basic", func(t *testing.T) {
		c := startChild(t, "probe-basic", nil)
		c.out.wait(t, "CAPS")
		c.exit(t)
		if strings.Contains(c.out.String(), "\x1b") {
			t.Fatalf("Terminal.app was sent a query: %q", c.out.String())
		}
	})
}

// Reports the terminal sends on its own (a focus report: Ghostty sends one as mode 1004 is turned on) that are in
// flight as the program ends are drained, not left for the shell: found on Ghostty, where the settings after the
// exit also differed (PENDIN, the input pending).
func TestReportsDrained(t *testing.T) {
	c := startChild(t, "raw", nil)
	before := c.before
	c.answer(t)
	c.out.wait(t, "READY")
	c.m.WriteString("q")
	c.out.wait(t, modeOff[1])       // focus reports off
	c.m.WriteString("\x1b[I\x1b[O") // two in flight
	c.out.waitN(t, "\x1b[c", 2)     // the drain's DA1 (the first was the probe's)
	c.m.WriteString("\x1b[?62;22c")
	if code := c.exit(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
	st := ttyState(t, c.s)
	if st != before {
		t.Fatal("the settings differ after")
	}
	p := polled(st)
	setState(c.s.Fd(), c.s.Fd(), &p)
	var buf [64]byte
	n, _ := read(c.s.Fd(), buf[:])
	setState(c.s.Fd(), c.s.Fd(), &st)
	if n != 0 {
		t.Fatalf("left for the shell: %q; output %q", buf[:n], c.out.String())
	}
}

// A signal ignored when the program started (nohup's SIGHUP) stays ignored: the guard does not make the program
// exit on it (it once did).
func TestIgnoredSignal(t *testing.T) {
	c := startChild(t, "raw-nohup", nil)
	before := c.before
	c.answer(t)
	c.out.wait(t, "READY")
	c.signal(syscall.SIGHUP)
	time.Sleep(100 * time.Millisecond)
	c.m.WriteString("q")
	if code := c.exit(t); code != 0 {
		t.Fatalf("exit %d: the ignored SIGHUP ended it", code)
	}
	if after := ttyState(t, c.s); after != before {
		t.Fatalf("the settings differ after:\nbefore %+v\nafter  %+v", before, after)
	}
}

// After a guard went off (a probe answered: nothing changed), the terminal's Ctrl-Z (SIGTSTP) still stops the
// program (Go keeps its handler for SIGTSTP once asked, and dropped the signal).
func TestStopAfterGuard(t *testing.T) {
	c := startChild(t, "cooked", nil)
	c.answer(t)
	c.out.wait(t, "READY answered=true")
	c.signal(syscall.SIGTSTP)
	until(t, "SIGTSTP did not stop the program", func() bool { return stopped(c.pid) })
	if st := ttyState(t, c.s); st != c.before {
		t.Fatal("the settings changed")
	}
	syscall.Kill(-c.pid, syscall.SIGCONT)
	c.m.WriteString("q\r")
	if code := c.exit(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

// Ctrl-Z read as a key by a program a script ran (in the script's process group): the script stops too, as with the
// terminal's own Ctrl-Z, and the terminal is put back (once only the program stopped, the shell
// waited on the script, and the terminal looked hung).
func TestStopKeyInScript(t *testing.T) {
	c := startChild(t, "wrap", nil)
	c.answer(t)
	c.out.wait(t, "READY")
	self := c.out.number(t, "SELF=")
	c.m.WriteString("\x1a")
	until(t, "the program did not stop", func() bool { return stopped(self) })
	until(t, "the script did not stop", func() bool { return stopped(c.pid) })
	until(t, "the terminal not put back", func() bool { return ttyState(t, c.s) == c.before })
	syscall.Kill(-c.pid, syscall.SIGCONT)
	c.out.wait(t, "RESUMED")
	c.m.WriteString("q")
	if code := c.exit(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if st := ttyState(t, c.s); st != c.before {
		t.Fatal("the settings differ after")
	}
}

// A program whose parent is in another session (a subreaper's: systemd --user, tini) does not stop on Ctrl-Z:
// nothing would continue it (it once stopped for good). Here the program leads its own session.
func TestNoStopWithoutShell(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes on a pty")
	}
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	defer m.Close()
	defer s.Close()
	out := collect(m)
	cmd := exec.Command(os.Args[0], "-test.run=^TestPtyChild$")
	cmd.Env = []string{"ISKRA_TERM_CHILD=raw", "TERM=xterm-256color", "PATH=" + os.Getenv("PATH")}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s, s, s
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); cmd.Wait() }()
	out.wait(t, "\x1b[c")
	m.WriteString("\x1b[?62;22c")
	out.wait(t, "READY")
	m.WriteString("\x1a")
	out.wait(t, "RESUMED")
	if stopped(cmd.Process.Pid) {
		t.Fatal("stopped with nothing to continue it")
	}
	m.WriteString("q")
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

// A signal that came as the guard went off (a probe's end, a prompt's) still ends the program, as it would have
// without a guard (it was once dropped).
func TestSignalAtGuardOff(t *testing.T) {
	tm, _, _ := ptyTerm(t, rich)
	code := -1
	tm.OnSignal = func(c int) { code = c }
	sig, stop := make(chan os.Signal, 1), make(chan struct{})
	sig <- syscall.SIGTERM
	close(stop)
	tm.watch(sig, stop)
	if code != 143 {
		t.Fatalf("exit %d, want 143", code)
	}
}

// echoes says whether s echoes what is typed.
func echoes(s *state) bool { return s.t.Lflag&syscall.ECHO != 0 }

// probeSlack is the system's scheduling past the probe's limit (up to 4 ms measured on a loaded M5 Pro): no wait begun at 99 ms for
// 100 more.
const probeSlack = 15 * time.Millisecond

// quickest is took, or the shortest of up to 24 more probes while it is past the limit: a slow machine makes some of them late,
// a wait too long in the code makes them all.
func quickest(took time.Duration, probe func() time.Duration) time.Duration {
	for n := 0; n < 24 && took > ProbeLimit+probeSlack; n++ {
		took = min(took, probe())
	}
	return took
}

// silentProbe is the time of a probe that nobody answers, on a terminal of its own; with keys one is typed every 45 ms, and kept.
func silentProbe(t *testing.T, keys bool) time.Duration {
	t.Helper()
	m, s, err := openPty()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	defer s.Close()
	collect(m)
	tm := Open(s, s, Mode{Rung: Rich, Input: true, Terminal: true})
	stop := make(chan struct{})
	if keys {
		go func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(45 * time.Millisecond):
					m.WriteString("x")
				}
			}
		}()
	}
	c := tm.Probe()
	close(stop)
	tm.mu.Lock()
	tm.owed = 0 // no drain: the keys would keep it waiting
	tm.mu.Unlock()
	tm.Restore()
	t.Logf("a silent probe, keys typed %v: %v", keys, c.Took)
	if keys && tm.npend == 0 {
		t.Fatal("the keys typed were not kept")
	}
	return c.Took
}

// The probe unanswered, its replies late and queued while the program reads nothing, then Restore: the drain
// takes them, and asks nothing itself. And the silent probe ends at its limit (100 ms), not past it
// (a read could once start at 99 ms and wait 100 more).
func TestDrainQueued(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal here:", err)
	}
	defer m.Close()
	defer s.Close()
	out := collect(m)
	before := ttyState(t, s)
	tm := Open(s, s, Mode{Rung: Rich, Input: true, Terminal: true})
	c := tm.Probe() // nobody answers
	t.Logf("a silent probe took %v", c.Took)
	if c.Answered || c.Took < ProbeLimit {
		t.Fatalf("answered %v, took %v", c.Answered, c.Took)
	}
	if took := quickest(c.Took, func() time.Duration { return silentProbe(t, false) }); took > ProbeLimit+probeSlack {
		t.Fatalf("took %v at the least", took)
	}
	m.WriteString("\x1b[?2026;2$y\x1b[?1u\x1b[?62;22c") // the probe's replies, late, queued
	time.Sleep(20 * time.Millisecond)
	tm.Restore()
	if n := strings.Count(out.String(), "\x1b[c"); n != 1 {
		t.Fatalf("asked %d times", n)
	}
	time.Sleep(50 * time.Millisecond)
	st := ttyState(t, s)
	if st != before {
		t.Fatal("the settings differ after")
	}
	p := polled(st)
	setState(s.Fd(), s.Fd(), &p)
	var buf [64]byte
	n, _ := read(s.Fd(), buf[:])
	setState(s.Fd(), s.Fd(), &st)
	if n != 0 {
		t.Fatalf("left for the shell: %q", buf[:n])
	}
	// keys typed every 45 ms all through a silent probe: still its limit (a read begun at 90 ms waited for the key at
	// 135)
	typed := func() time.Duration { return silentProbe(t, true) }
	if took := quickest(typed(), typed); took > ProbeLimit+probeSlack {
		t.Fatalf("took %v at the least with keys typed", took)
	}
}

// TestPtyChild is the child's side (ISKRA_TERM_CHILD names what it does); it is skipped in a plain test run.
func TestPtyChild(t *testing.T) {
	scenario := os.Getenv("ISKRA_TERM_CHILD")
	if scenario == "" {
		t.Skip("the child of the pty tests")
	}
	if scenario == "leader" {
		leader()
	}
	if scenario == "wrap" { // a script that runs the program: in its process group, not leading it
		cmd := exec.Command(os.Args[0], "-test.run=^TestPtyChild$")
		cmd.Env = append(os.Environ(), "ISKRA_TERM_CHILD=raw")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.Run()
		os.Exit(cmd.ProcessState.ExitCode())
	}
	if scenario == "probe-basic" {
		os.Setenv("TERM_PROGRAM", "Apple_Terminal")
	}
	tm := Open(os.Stdin, os.Stdout, Detect(App{Plain: "ISKRA_PLAIN", Term: "ISKRA_TERM"}, false, os.Stdin, os.Stdout))
	defer tm.Restore()
	switch scenario {
	case "cooked": // a probe answered (the guard on, then off), then lines read in cooked mode
		c := tm.Probe()
		fmt.Printf("READY answered=%v\n", c.Answered)
		var b [64]byte
		for {
			n, err := os.Stdin.Read(b[:])
			if err != nil || bytes.IndexByte(b[:n], 'q') >= 0 {
				return
			}
		}
	case "secret":
		var buf [64]byte
		n, err := tm.Secret("secret: ", buf[:], "--value")
		fmt.Printf("len=%d %v\n", n, err)
		return
	case "probe", "probe-basic":
		c := tm.Probe()
		var pend [16]byte
		k := copy(pend[:], tm.pend[:tm.npend])
		fmt.Printf("CAPS answered=%v sync=%v clusters=%v resize=%v kitty=%v truecolor=%v dark=%v pending=%s took=%dus\n",
			c.Answered, c.Sync, c.Clusters, c.Resize, c.Kitty, c.TrueColor, c.Dark, pend[:k], c.Took.Microseconds())
		if scenario == "probe-basic" {
			return
		}
		tm.Raw()
		var b [64]byte
		for {
			n, err := tm.Read(b[:])
			if err != nil || bytes.IndexByte(b[:n], 'q') >= 0 {
				return
			}
		}
	}
	tm.Probe()
	tm.Enable(Paste | Focus | Mouse | Kitty)
	kid := exec.Command("sleep", "60") // in the job's process group
	if err := kid.Start(); err != nil {
		fmt.Println(err)
		os.Exit(9)
	}
	defer kid.Process.Kill()
	fmt.Printf("KID=%d\r\nSELF=%d\r\n", kid.Process.Pid, os.Getpid())
	if err := tm.Raw(); err != nil {
		fmt.Println(err)
		os.Exit(9)
	}
	os.Stdout.WriteString("READY\r\n")
	var d Decoder
	var b [256]byte
	for {
		n, err := tm.Read(b[:])
		if err != nil {
			return
		}
		for i := 0; i < n; {
			ev, k := d.Decode(b[i:n], true)
			i += k
			switch {
			case ev.Kind == KindKey && ev.Key == 'q':
				return
			case ev.Kind == KindKey && ev.Key == 'p':
				panic("boom")
			case ev.Kind == KindKey && ev.Key == 'c' && ev.Mod == ModCtrl:
				tm.Exit(130)
			case ev.Kind == KindKey && ev.Key == 'z' && ev.Mod == ModCtrl:
				tm.Suspend()
				os.Stdout.WriteString("RESUMED\r\n")
			}
		}
	}
}
