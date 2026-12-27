//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestStopAsItBegins: a stop that comes as Run begins, from the terminal asked to the first frame, leaves the terminal as it
// was while the process is stopped, and fg shows the screen.
func TestStopAsItBegins(t *testing.T) {
	const at = 40
	for i := range at {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "probe-late")
			time.Sleep(85*time.Millisecond + time.Duration(i)*600*time.Microsecond) // around the limit, where the settings change most
			syscall.Kill(c.pid, syscall.SIGTSTP)
			until(t, "the child did not stop", func() bool { return stopped(c.pid) })
			if st := stty(t, c.s); st != c.before {
				t.Errorf("stopped: settings %s, before %s", st, c.before)
			}
			if o := c.out.String(); strings.Contains(o, "\x1b[?1049h") && !altLeft(o) || strings.Contains(o, "\x1b[?25l") && !cursorShown(o) {
				t.Errorf("stopped on the full screen: %q", tail(o))
			}
			syscall.Kill(-c.pid, syscall.SIGCONT)
			until(t, "fg: no screen", func() bool { return strings.Contains(plainText(c.out.String()), "HERE") && !altLeft(c.out.String()) })
			c.m.WriteString("q")
			c.out.waitN(t, "RAN", 1)
		})
	}
}
