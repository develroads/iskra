//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// askNote is a question for the pty tests: the keys typed, Enter answers, Esc gives up.
type askNote struct {
	note
	state  string
	boom   bool
	slow   time.Duration // each Draw's
	fast   bool          // asks for frames without end
	short  bool          // one row once answered
	caret  bool
	frames int
}

func (n *askNote) Height(int) (int, int) {
	if n.short && n.state != "" {
		return 1, 1
	}
	return 2, 3
}
func (n *askNote) Line(t *term.Term) error {
	var b [64]byte
	k, err := t.Line(n.name+"? ", b[:], "--"+n.name)
	n.keys = append(n.keys, b[:k]...)
	return err
}
func (n *askNote) Draw(f *Frame) {
	n.frames++
	time.Sleep(n.slow)
	if n.fast {
		f.Again(f.Now)
	}
	x := f.S.Text(0, 0, n.name+n.state+": ", draw.Style{})
	x = f.S.TextBytes(x, 0, n.keys, draw.Style{})
	if n.caret && n.state == "" {
		f.Caret(x, 0)
	}
	f.S.Text(0, 1, "row two", draw.Style{})
	if n.boom {
		panic("boom in Draw")
	}
}
func (n *askNote) Event(ev term.Event) Result {
	if ev.Kind == term.KindPaste {
		n.keys = append(append(n.keys, '<'), ev.Data...)
		return Used
	}
	if ev.Kind != term.KindKey {
		return Ignored
	}
	if ev.Mod&term.ModCtrl != 0 && ev.Key == 'c' {
		n.state = " interrupted"
		return Ignored
	}
	if ev.Key == 'E' {
		panic("boom in Event")
	}
	if ev.Key == 'P' {
		n.boom = true
		return Used
	}
	r := n.note.Event(ev)
	switch r {
	case Finished:
		n.state = " answered"
	case GaveUp:
		n.state = " given up"
	}
	return r
}

func askChild(scenario string) {
	tm := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer tm.Restore()
	if strings.HasPrefix(scenario, "ask-in") {
		inlineChild(tm, scenario)
		return
	}
	fmt.Println("above")
	if scenario == "ask-run-panic" { // on the full screen, a frame always under way
		tm.Probe()
		u := Run(tm, &askNote{note: note{name: "run"}, slow: 20 * time.Millisecond, fast: true})
		<-u.Quit()
		os.Exit(0)
	}
	if scenario == "ask-stop" { // a full screen the program ends, no key: its reader is waiting
		tm.Probe()
		u := Run(tm, &askNote{note: note{name: "run"}})
		time.Sleep(100 * time.Millisecond)
		t0 := time.Now()
		u.Stop()
		if time.Since(t0) > 800*time.Millisecond { // its limit, for a reader that does not end
			fmt.Println("the reader did not end")
			os.Exit(9)
		}
	}
	if scenario == "ask-run" { // the full screen first
		tm.Probe()
		u := Run(tm, &askNote{note: note{name: "run"}})
		<-u.Quit()
		u.Stop()
		fmt.Println("STOPPED")
	}
	a, b := &askNote{note: note{name: "first"}}, &askNote{note: note{name: "second"}}
	if scenario == "ask-slow" {
		a.slow = 30 * time.Millisecond
	}
	a.fast = scenario == "ask-fast"
	t0 := time.Now()
	err := Ask(tm, a)
	if per := float64(a.frames) / time.Since(t0).Seconds(); a.fast {
		fmt.Printf("FAST %v;\n", per < 80)
	}
	if err == nil {
		err = Ask(tm, b)
	}
	code := 0
	switch {
	case errors.Is(err, ErrInterrupted):
		code = 130
	case errors.Is(err, ErrGivenUp):
		code = 3
	case err != nil:
		code = 4
	}
	fmt.Printf("GOT %s,%s;\n", a.keys, b.keys)
	if scenario == "ask-read" && err == nil { // what comes after the questions is the program's to read, all of it
		fmt.Println("READY")
		var l [64]byte
		n, _ := os.Stdin.Read(l[:])
		fmt.Printf("READ %q\n", l[:n])
	}
	tm.Restore()
	os.Exit(code)
}

// TestAskPaths: every way out of a question asked in place puts the terminal back, leaves what was above
// and the question's last frame, and what follows below it.
func TestAskPaths(t *testing.T) {
	type step = func(t *testing.T, c *child)
	send := func(s string) step { return func(t *testing.T, c *child) { c.m.WriteString(s) } }
	for _, v := range []struct {
		name, scenario string
		do             step
		code           int
		want           string // in the output
	}{
		{"answered", "ask", func(t *testing.T, c *child) {
			c.m.WriteString("ab\r")
			c.out.waitN(t, "second", 1)
			c.m.WriteString("c\r")
		}, 0, "GOT ab,c;"},
		{"typed ahead", "ask", send("ab\rcd\r"), 0, "GOT ab,cd;"},
		{"the next reader's key", "ask-read", func(t *testing.T, c *child) {
			c.m.WriteString("a\rb\r")
			c.out.waitN(t, "READY", 1)
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("after the questions: settings %s, before %s", st, c.before)
			}
			c.m.WriteString("x\n") // a reader left behind would take it
		}, 0, `READ "x\n"`},
		{"a paste", "ask", send("\x1b[200~q\r\x03z\x1b[201~\r\r"), 0, "answered: <q??z"},
		{"a long paste typed ahead", "ask", send("a\r\x1b[200~" + strings.Repeat("p", 400) + "\x1b[201~z\r"), 0,
			"GOT a,<" + strings.Repeat("p", 400) + "z;"},
		{"a probe's reply late and in two", "ask-late", func(t *testing.T, c *child) {
			c.m.WriteString("a\x1b]11;rgb:1e1e/1e")
			time.Sleep(60 * time.Millisecond)
			c.m.WriteString("1e/1e1e\x1b\\\x1b[?62;22cb\r\r")
		}, 0, "GOT ab,;"},
		{"frames without end", "ask-fast", func(t *testing.T, c *child) {
			time.Sleep(300 * time.Millisecond)
			c.m.WriteString("\r\r")
		}, 0, "FAST true;"},
		{"after a full screen", "ask-run", func(t *testing.T, c *child) {
			c.m.WriteString("\r")
			c.out.waitN(t, "first", 1)
			c.m.WriteString("abc\r\r") // the screen's reader would take the first
		}, 0, "GOT abc,;"},
		{"after a full screen the program ended", "ask-stop", func(t *testing.T, c *child) {
			c.out.waitN(t, "first", 1)
			c.m.WriteString("abc\r\r")
		}, 0, "GOT abc,;"},
		{"typed ahead of a full screen's end", "ask-run", send("\rab\r\r"), 0, "GOT ab,;"},
		{"panic in Event on the full screen", "ask-run-panic", send("E"), 2, "panic: boom in Event"},
		{"sigtstp and fg, slow to draw", "ask-slow", func(t *testing.T, c *child) {
			askFg(t, c, func() { syscall.Kill(c.pid, syscall.SIGTSTP) })
		}, 0, "GOT z,;"},
		{"esc", "ask", send("a\x1b"), 3, " given up: a"},
		{"a sequence cut in two is no esc", "ask", func(t *testing.T, c *child) {
			c.m.WriteString("a\x1b[")
			time.Sleep(5 * time.Millisecond)
			c.m.WriteString("200~b\x1b[201~\r\r")
		}, 0, "GOT a<b,;"},
		{"ctrl-c key", "ask", send("a\x03"), 130, " interrupted: a"},
		{"sigterm", "ask", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGTERM) }, 143, ""},
		{"sigint", "ask", func(t *testing.T, c *child) { syscall.Kill(c.pid, syscall.SIGINT) }, 130, ""},
		{"panic in Draw", "ask", send("P"), 2, "panic: boom in Draw"},
		{"ctrl-z key and fg", "ask", func(t *testing.T, c *child) { askFg(t, c, func() { c.m.WriteString("\x1a") }) }, 0, "GOT z,;"},
		{"sigtstp and fg", "ask", func(t *testing.T, c *child) {
			askFg(t, c, func() { syscall.Kill(c.pid, syscall.SIGTSTP) })
		}, 0, "GOT z,;"},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, v.scenario)
			c.out.waitN(t, "row two", 1)
			if cursorShown(c.out.String()) {
				t.Fatal("the cursor not hidden while a question is drawn")
			}
			v.do(t, c)
			if code := c.exit(t); code != v.code {
				t.Fatalf("exit %d, want %d; output %q", code, v.code, tail(c.out.String()))
			}
			time.Sleep(20 * time.Millisecond)
			out := c.out.String()
			if !cursorShown(out) || !pasteOff(out) || strings.LastIndex(out, "\x1b[?7l") > strings.LastIndex(out, "\x1b[?7h") {
				t.Fatalf("a mode left on: %q", tail(out))
			}
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("settings %s, before %s", st, c.before)
			}
			if !strings.Contains(out, "above") || !strings.Contains(plainText(out), v.want) {
				t.Fatalf("no %q in %q", v.want, tail(out))
			}
			if n := strings.Count(out, "\x1b[c"); v.scenario == "ask-late" && n != 1 {
				t.Fatalf("the reply came and the end asked for it again (%d)", n)
			}
			if v.scenario == "ask" && v.code == 2 && !strings.HasSuffix(plainText(out[:strings.Index(out, "panic: ")]), "\n") {
				t.Fatalf("the panic told on the question: %q", tail(out))
			}
		})
	}
}

// askFg stops the child, checks the shell's terminal, continues it and answers.
func askFg(t *testing.T, c *child, stop func()) {
	t.Helper()
	stop()
	until(t, "the child did not stop", func() bool { return stopped(c.pid) })
	until(t, "stopped with the cursor hidden", func() bool { return cursorShown(c.out.String()) })
	if st := stty(t, c.s); st != c.before {
		t.Fatalf("stopped: settings %s, before %s", st, c.before)
	}
	n := strings.Count(c.out.String(), "row two")
	syscall.Kill(-c.pid, syscall.SIGCONT)
	until(t, "fg: the question not drawn again", func() bool { return strings.Count(c.out.String(), "row two") > n })
	c.m.WriteString("z\r\r")
}

// plainText is out without its escape sequences.
func plainText(out string) string {
	return string(term.AppendSafeString(nil, out, term.Newline|term.Strip))
}

// TestAskIdle: a question nobody answers writes nothing and uses no processor time to wait.
func TestAskIdle(t *testing.T) {
	c := startChild(t, "ask")
	c.out.waitN(t, "row two", 1)
	time.Sleep(100 * time.Millisecond)
	n := len(c.out.String())
	time.Sleep(400 * time.Millisecond)
	if out := c.out.String(); len(out) != n {
		t.Errorf("written while idle: %q", out[n:])
	}
	c.m.WriteString("\x03")
	c.exit(t)
}

// TestAskLine: where nothing can be drawn the question is asked line by line; where nobody can answer it says what to
// give instead.
func TestAskLine(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	tm := term.Open(r, w, term.Mode{Rung: term.Plain})
	var no *term.NoInputError
	if err := Ask(tm, &askNote{note: note{name: "size"}}); !errors.As(err, &no) || no.Flag != "--size" {
		t.Errorf("%v", err)
	}
}
