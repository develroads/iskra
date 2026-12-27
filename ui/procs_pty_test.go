//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestProcsPaths: the process browser itself, on made-up processes: the terminal is as before on every way out, and
// between two readings nothing is written.
func TestProcsPaths(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	bin := filepath.Join(t.TempDir(), "procs")
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/procs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	send := func(s string) func(*testing.T, *child) { return func(_ *testing.T, c *child) { c.m.WriteString(s) } }
	kill := func(s syscall.Signal) func(*testing.T, *child) {
		return func(_ *testing.T, c *child) { syscall.Kill(c.pid, s) }
	}
	for _, v := range []struct {
		name, every string
		do          func(*testing.T, *child)
		code        int
	}{
		{"q", "1", send("q"), 0},
		{"q in another pane", "1", send("\tq"), 0},
		{"ctrl-c", "1", send("\x03"), 130},
		{"ctrl-c in the dialog", "1", func(t *testing.T, c *child) {
			c.m.WriteString("x")
			c.out.waitN(t, "SIGTERM", 1)
			c.m.WriteString("\x03")
		}, 130},
		{"confirmed, then q", "3600", func(t *testing.T, c *child) {
			c.m.WriteString("x")
			c.out.waitN(t, "SIGTERM", 1)
			c.m.WriteString("yq")
		}, 0},
		{"sigterm", "1", kill(syscall.SIGTERM), 143},
		{"ctrl-z and fg", "3600", func(t *testing.T, c *child) {
			stopAndFg(t, c, "Processes", func() { c.m.WriteString("\x1a") })
		}, 0},
		{"sigtstp and fg", "3600", func(t *testing.T, c *child) {
			stopAndFg(t, c, "Processes", func() { syscall.Kill(c.pid, syscall.SIGTSTP) })
		}, 0},
		{"sighup", "1", kill(syscall.SIGHUP), 129},
		{"refreshed, then q", "1", func(t *testing.T, c *child) {
			c.out.waitN(t, "started  ", 2)
			c.m.WriteString("q")
		}, 0},
		{"idle, resized, q", "3600", func(t *testing.T, c *child) {
			time.Sleep(200 * time.Millisecond)
			n := len(c.out.String())
			time.Sleep(300 * time.Millisecond)
			if out := c.out.String(); len(out) != n {
				t.Errorf("idle it wrote %q", out[n:])
			}
			for _, w := range []struct{ Row, Col, X, Y uint16 }{{3, 8, 0, 0}, {1, 1, 0, 0}, {30, 100, 0, 0}} {
				ioctl(c.s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&w))
				time.Sleep(50 * time.Millisecond)
			}
			c.m.WriteString("q")
		}, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "exec "+bin+" --demo --every "+v.every)
			c.out.waitN(t, "Processes", 1)
			v.do(t, c)
			if code := c.exit(t); code != v.code {
				t.Fatalf("exit %d, want %d: %q", code, v.code, tail(c.out.String()))
			}
			time.Sleep(20 * time.Millisecond)
			out := c.out.String()
			if !altLeft(out) || !cursorShown(out) || !pasteOff(out) || !strings.Contains(out, "\x1b[?1002h") ||
				strings.LastIndex(out, "\x1b[?1002l") < strings.LastIndex(out, "\x1b[?1002h") {
				t.Fatalf("a mode left on: %q", tail(out))
			}
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("settings %s, before %s", st, c.before)
			}
		})
	}
}
