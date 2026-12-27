//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// boomBox panics in Draw or in Event, once told to.
type boomBox struct {
	*box
	draw bool
}

func (b *boomBox) Draw(f *Frame) {
	if b.draw {
		panic("boom in Draw")
	}
	b.box.Draw(f)
}

func (b *boomBox) Event(ev term.Event) Result {
	switch ev.Key {
	case 'E':
		panic("boom in Event")
	case 'D':
		b.draw = true
	case 'q':
		return Finished
	}
	return b.box.Event(ev)
}

func appChild(string) {
	tm := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer tm.Restore()
	tm.Probe()
	b := &boomBox{box: newBox("logs web", "")}
	st := &Stack{Hints: true}
	st.Base = &Tabs{Tabs: []Tab{{"app", NewSplit(Pane{Panes: []Pane{{Title: "one", W: b}, {Title: "two", W: newBox("second", "")}}})}, {"other", newBox("", "")}}}
	to := &Toast{W: st}
	u := Run(tm, to)
	defer u.Stop()
	tm.Enable(term.Mouse)
	u.Do(func() {
		to.Show(Done, "ready")
		st.Push(&Dialog{Title: "Go on?", W: &YesNo{Text: "words"}}, func(r Result) { to.Show(Done, fmt.Sprint("answered ", r)) })
	})
	code := <-u.Quit()
	u.Stop()
	os.Exit(code)
}

// TestAppPaths: every way out of a screen of tabs, panes, a dialog and a message, the mouse on.
func TestAppPaths(t *testing.T) {
	send := func(s string) func(*testing.T, *child) { return func(_ *testing.T, c *child) { c.m.WriteString(s) } }
	kill := func(s syscall.Signal) func(*testing.T, *child) {
		return func(_ *testing.T, c *child) { syscall.Kill(c.pid, s) }
	}
	for _, v := range []struct {
		name string
		do   func(*testing.T, *child)
		code int
	}{
		{"ctrl-c in the dialog", send("\x03"), 130},
		{"sigterm in the dialog", kill(syscall.SIGTERM), 143},
		{"sigint in the dialog", kill(syscall.SIGINT), 130},
		{"sighup in the dialog", kill(syscall.SIGHUP), 129},
		{"answered, q", func(t *testing.T, c *child) {
			c.m.WriteString("\x1b[<0;2;2Mq") // a press beside the dialog and a q: not the pane's
			time.Sleep(50 * time.Millisecond)
			c.m.WriteString("y")
			c.out.waitN(t, "answered 2", 1)
			c.m.WriteString("q")
		}, 0},
		{"panic in Event", send("nE"), 2},
		{"panic in Draw", send("nD"), 2},
		{"ctrl-z and fg", func(t *testing.T, c *child) {
			c.m.WriteString("n")
			c.out.waitN(t, "answered 3", 1)
			stopAndFg(t, c, "logs web", func() { c.m.WriteString("\x1a") })
		}, 0},
		{"sigtstp and fg", func(t *testing.T, c *child) {
			c.m.WriteString("n")
			c.out.waitN(t, "answered 3", 1)
			stopAndFg(t, c, "logs web", func() { syscall.Kill(c.pid, syscall.SIGTSTP) })
		}, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "app")
			c.out.waitN(t, "Go on?", 1)
			v.do(t, c)
			if code := c.exit(t); code != v.code {
				t.Fatalf("exit %d, want %d: %q", code, v.code, tail(c.out.String()))
			}
			time.Sleep(20 * time.Millisecond)
			out := c.out.String()
			if !altLeft(out) || !cursorShown(out) || !pasteOff(out) || !strings.Contains(out, "\x1b[?1002h") || strings.LastIndex(out, "\x1b[?1002l") < strings.LastIndex(out, "\x1b[?1002h") {
				t.Fatalf("a mode left on: %q", tail(out))
			}
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("settings %s, before %s", st, c.before)
			}
			if i := strings.Index(out, "panic: "); v.code == 2 && i < strings.LastIndex(out, "\x1b[?1049l") {
				t.Fatalf("the panic not told on the main screen: %q", tail(out))
			}
		})
	}
}

// TestToastLive: messages from many goroutines at once (go test -race); the last leaves by itself, and then nothing is
// written and no frame drawn.
func TestToastLive(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	ws := struct{ Row, Col, X, Y uint16 }{10, 60, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	out := collect(m)
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
	to := &Toast{W: newBox("base", "")}
	u := Run(tm, to)
	defer u.Stop()
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for range 50 {
				u.Do(func() { to.Show(State(i), "words") })
			}
		})
	}
	wg.Wait()
	out.waitN(t, "words", 1)
	u.Do(func() { // the rest of their time, in a moment
		for i := range to.n {
			to.m[i].until = Now() + 5e7
		}
	})
	until(t, "the messages did not leave", func() (gone bool) {
		u.Do(func() { gone = to.n == 0 })
		time.Sleep(20 * time.Millisecond)
		return gone
	})
	time.Sleep(60 * time.Millisecond)
	n, st := len(out.String()), u.Stats()
	time.Sleep(200 * time.Millisecond)
	if u.Stats() != st || len(out.String()) != n {
		t.Error("an idle screen draws")
	}
}

// TestMotionLive: the mouse's motion over what does not change writes nothing, and a line follows it.
func TestMotionLive(t *testing.T) {
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer s.Close()
	ws := struct{ Row, Col, X, Y uint16 }{12, 60, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	out := collect(m)
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
	d, v := new(Dash), NewLogView(10, 1000)
	fillDash(d, 1)
	v.Add(nil, []byte("last line"), false)
	sp := NewSplit(Pane{Panes: []Pane{{Title: "a", W: d, Size: layout.Track{Basis: 20}}, {Title: "b", W: v}}})
	u := Run(tm, &Toast{W: &Stack{Hints: true, Base: &Tabs{Tabs: []Tab{{"one", sp}, {"two", newBox("", "")}}}}})
	defer u.Stop()
	tm.Enable(term.Mouse)
	out.waitN(t, "last line", 1)
	move := func(from, to int) (written int) {
		time.Sleep(60 * time.Millisecond)
		n := len(out.String())
		for x := from; x != to; x++ {
			fmt.Fprintf(m, "\x1b[<32;%d;6M", x+1)
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(60 * time.Millisecond)
		return len(out.String()) - n
	}
	for _, x := range []int{3, 40} { // a button held in the dashboard, in the log view
		m.WriteString(fmt.Sprintf("\x1b[<0;%d;6M", x+1)) // (the focus may move: a frame)
		if n := move(x, x+8); n != 0 {
			t.Errorf("motion from column %d wrote %d bytes: %q", x, n, tail(out.String()))
		}
		m.WriteString(fmt.Sprintf("\x1b[<0;%d;6m", x+9))
	}
	m.WriteString("\x1b[<0;21;6M")
	if n := move(21, 27); n == 0 {
		t.Error("the line does not follow")
	}
	u.Do(func() {
		if w := sp.n[1].r.W; w != 26 {
			t.Errorf("the line at %d", w)
		}
	})
}
