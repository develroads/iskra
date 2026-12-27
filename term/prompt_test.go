//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"strings"
	"testing"
)

// The line prompts on a terminal: the question as words (sanitized), the answer as typed, retried when it cannot be
// taken; nothing on the way is an escape byte, in Plain or Rich.
func TestPrompts(t *testing.T) {
	for _, rung := range []Rung{Plain, Rich} {
		m, s, err := openPty()
		if err != nil {
			t.Skip("no pseudo-terminal here:", err)
		}
		out := collect(m)
		// the echo off: the terminal echoes typed-ahead lines as they come, in among the prompts' own lines (Linux)
		if st, err := getState(s.Fd(), s.Fd()); err == nil {
			st = noEcho(st)
			setState(s.Fd(), s.Fd(), &st)
		}
		tm := Open(s, s, Mode{Rung: rung, Input: true, Terminal: true})
		// the answers typed ahead: the terminal keeps each line until a read takes it (canonical mode)
		type step struct{ wait, typed string }
		feed := func(steps ...step) {
			for _, st := range steps {
				m.WriteString(st.typed)
			}
		}
		feed(step{"[y/N]: ", "maybe\r"}, step{"[y/N]: ", "YES\r"})
		if ok, err := tm.Confirm("roll back \x1b]0;x\a web?", false, "--yes"); !ok || err != nil {
			t.Fatal(ok, err)
		}
		feed(step{"[Y/n]: ", "\r"})
		if ok, err := tm.Confirm("down?", true, "--yes"); !ok || err != nil {
			t.Fatal(ok, err)
		}
		feed(step{"[y/N]: ", " n \r"})
		if ok, err := tm.Confirm("again?", false, "--yes"); ok || err != nil {
			t.Fatal(ok, err)
		}
		// 7 is past the list; r39 is not the item's name (it carries an escape); then the default
		feed(step{"[r40]: ", "7\r"}, step{"[r40]: ", "r39\r"}, step{"[r40]: ", "\r"})
		if i, err := tm.Select("release", []string{"r41", "r40", "r39\x1b[2J"}, 1, "--to"); i != 1 || err != nil {
			t.Fatal(i, err)
		}
		feed(step{"[r40]: ", "\r"})
		if i, err := tm.Select("release", []string{"r41", "r40"}, 1, "--to"); i != 1 || err != nil {
			t.Fatal(i, err)
		}
		feed(step{"]: ", "r41\r"})
		if i, err := tm.Select("release", []string{"r41", "r40"}, 0, "--to"); i != 0 || err != nil {
			t.Fatal(i, err)
		}
		feed(step{"host: ", "web1\r"})
		var buf [32]byte
		if n, err := tm.Line("host: ", buf[:], "--host"); string(buf[:n]) != "web1" || err != nil {
			t.Fatal(string(buf[:n]), err)
		}
		feed(step{"[y/N]: ", "x\r"}, step{"[y/N]: ", "x\r"}, step{"[y/N]: ", "x\r"})
		if _, err := tm.Confirm("sure?", false, "--yes"); err != ErrNoAnswer {
			t.Fatal(err)
		}
		feed(step{"[y/N]: ", "\x04"})
		if _, err := tm.Confirm("eof?", false, "--yes"); err != ErrCancelled {
			t.Fatal(err)
		}
		tm.Restore()
		out.wait(t, "eof? [y/N]: ")
		o := out.String()
		for _, w := range []string{"  1) r41\r\n  2) r40\r\n  3) r39?[2J\r\n", "answer y or n", "answer 1 to 3",
			"roll back ?]0;x? web? [y/N]: "} {
			if !strings.Contains(o, w) {
				t.Errorf("%q not in %q", w, o)
			}
		}
		if strings.ContainsRune(o, 0x1b) {
			t.Errorf("rung %d: an escape byte in %q", rung, o)
		}
		m.Close()
		s.Close()
	}
}
