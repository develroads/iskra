//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// typedKeys shows what it was typed, and ends on q.
type typedKeys struct{ got []byte }

func (w *typedKeys) Height(int) (int, int) { return 1, 1 }

func (w *typedKeys) Draw(f *Frame) {
	x := f.Text(0, 0, f.W, "HERE ", draw.Style{})
	if f.Look.Theme == &Dark256 {
		x = f.Text(x, 0, f.W-x, "DARK ", draw.Style{})
	}
	f.S.TextBytes(x, 0, w.got, draw.Style{})
}

func (w *typedKeys) Event(ev term.Event) Result {
	switch {
	case ev.Kind != term.KindKey || ev.Mod != 0:
		return Ignored
	case ev.Key == 'q':
		return Finished
	}
	w.got = append(w.got, byte(ev.Key))
	return Used
}

// boundKeys is typedKeys without a use for d, p and q.
type boundKeys struct{ *typedKeys }

func (w *boundKeys) Event(ev term.Event) Result {
	if ev.Key == 'd' || ev.Key == 'p' || ev.Key == 'q' {
		return Ignored
	}
	return w.typedKeys.Event(ev)
}

func (w *typedKeys) Line(*term.Term) error { return nil }

// probeChild runs the full screen twice and then asks, and never calls Probe but where it says so.
func probeChild(scenario string) {
	if scenario == "probe-colour" {
		os.Setenv("NO_COLOR", "1")
	}
	tm := term.Std(term.App{}, scenario == "probe-plain-quiet")
	defer tm.Restore()
	if scenario == "probe-itself" {
		tm.Probe()
	}
	switch scenario {
	case "probe-leave": // a question and then work, both left by q
		w := &Select{Question: "Which?", Options: []Option{{Name: "a"}}}
		fmt.Printf("ASK %v, chosen %d;\n", Ask(tm, &Bound{W: w, Bind: bindOf("q")}) == ErrGivenUp, w.Chosen())
		work := &Work{Board: NewMulti()}
		stopped := false
		h := NewInline(tm)
		err := h.While(&Bound{W: work, Bind: bindOf("q")}, func(ctx context.Context) error {
			h.Print([]byte("WORKS"))
			<-ctx.Done()
			stopped = true
			return ctx.Err()
		})
		h.Close()
		fmt.Printf("WHILE %v, stopped %v;\n", err == ErrGivenUp, stopped)
		return
	case "probe-do":
		var u *Full
		w := &typedKeys{}
		up := make(chan struct{})
		u = Run(tm, &Bound{W: &boundKeys{w}, Bind: bindOf("dpq"), Do: func(act int) Result {
			switch <-up; act {
			case 1:
				u.Do(func() { w.got = append(w.got, "within"...) })
				return Used
			case 2:
				panic("boom in Do")
			}
			return Quit
		}})
		close(up)
		code := <-u.Quit()
		u.Stop()
		os.Exit(code)
	}
	for range 2 {
		t0 := time.Now()
		u := Run(tm, &typedKeys{})
		if u == nil {
			fmt.Println("NOT FULL")
			return
		}
		took := time.Since(t0)
		code := <-u.Quit()
		u.Stop()
		fmt.Printf("RAN in %d ms\n", took.Milliseconds())
		if code != 0 {
			os.Exit(code)
		}
	}
	Ask(tm, &typedKeys{})
}

const (
	daSent = "\x1b]11;?\x1b\\"                              // the probe's question for the background
	dark   = "\x1b]11;rgb:1010/1010/1010\x1b\\\x1b[?62;22c" // its answer
)

// TestHostsProbe: a host asks the terminal for its background, once in all, whoever asked first.
func TestHostsProbe(t *testing.T) {
	for _, scenario := range []string{"probe-late", "probe-itself-late"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, scenario)
			c.m.WriteString("ab" + dark + "c") // typed before the answer, and after it
			for i := range 2 {
				c.out.waitN(t, "HERE", i+1)
				if i == 0 {
					until(t, "typed ahead, and lost", func() bool { return strings.Contains(plainText(c.out.String()), "DARK abc") })
				}
				c.m.WriteString("q")
				c.out.waitN(t, "RAN", i+1)
			}
			c.out.waitN(t, "HERE", 3)
			c.m.WriteString("q")
			if code := c.exit(t); code != 0 {
				t.Errorf("exit %d", code)
			}
			if n := strings.Count(c.out.String(), daSent); n != 1 {
				t.Errorf("asked %d times", n)
			}
		})
	}
}

// TestHostsProbeUnanswered: a terminal that says nothing costs the limit once, and no key.
func TestHostsProbeUnanswered(t *testing.T) {
	c := startChild(t, "probe-late")
	c.m.WriteString("ab")
	until(t, "typed meanwhile, and lost", func() bool { return strings.Contains(plainText(c.out.String()), "HERE ab") })
	c.m.WriteString("q")
	c.out.waitN(t, "RAN", 1)
	c.out.waitN(t, "HERE", 2)
	c.m.WriteString("q")
	c.out.waitN(t, "RAN", 2)
	c.out.waitN(t, "HERE", 3)
	c.m.WriteString("q")
	c.exit(t)
	var first, second int
	ran := strings.Split(c.out.String(), "RAN in ")
	fmt.Sscan(ran[1], &first)
	fmt.Sscan(ran[2], &second)
	t.Logf("%d ms, then %d", first, second)
	if first < 95 || first > 400 || second > 60 {
		t.Errorf("%d ms to begin, then %d: the limit is 100, once", first, second)
	}
	if n := strings.Count(c.out.String(), daSent); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// TestHostsProbeEnded: Ctrl-C and a signal while the terminal is asked end the program, the terminal as it was.
func TestHostsProbeEnded(t *testing.T) {
	for name, v := range map[string]struct {
		do   func(c *child)
		code int
	}{
		"ctrl-c":  {func(c *child) { c.m.WriteString("\x03") }, 130},
		"sigint":  {func(c *child) { syscall.Kill(c.pid, syscall.SIGINT) }, 130},
		"sigterm": {func(c *child) { syscall.Kill(c.pid, syscall.SIGTERM) }, 143},
	} {
		t.Run(name, func(t *testing.T) {
			c := startChild(t, "probe-late")
			v.do(c)
			if code := c.exit(t); code != v.code {
				t.Errorf("exit %d, want %d: %q", code, v.code, tail(c.out.String()))
			}
			if st := stty(t, c.s); st != c.before {
				t.Errorf("settings %s, before %s", st, c.before)
			}
			if o := c.out.String(); strings.Contains(o, "\x1b[?1049h") && !altLeft(o) || strings.Contains(o, "\x1b[?25l") && !cursorShown(o) {
				t.Errorf("left on the full screen: %q", tail(o))
			}
		})
	}
}

// TestHostsProbeColourless: without colour the terminal is asked too, and frames are shown whole where it can.
func TestHostsProbeColourless(t *testing.T) {
	c := startChild(t, "probe-colour")
	for i := range 3 {
		c.out.waitN(t, "HERE", i+1)
		c.m.WriteString("q")
	}
	c.exit(t)
	o := c.out.String()
	if n := strings.Count(o, daSent); n != 1 {
		t.Errorf("asked %d times", n)
	}
	for i, p := range strings.SplitN(o, "HERE", 4)[:3] { // up to each host's first words
		if j := strings.LastIndex(p, "\x1b[?2026h"); j < 0 || strings.Contains(p[j:], "\x1b[?2026l") {
			t.Errorf("host %d: a frame that is not synchronized: %q", i, tail(p))
		}
	}
}

// TestHostsProbeNot: in a plain run nothing is drawn, and nothing asked.
func TestHostsProbeNot(t *testing.T) {
	c := startChild(t, "probe-plain-quiet")
	c.exit(t)
	if o := c.out.String(); strings.Contains(o, "\x1b") {
		t.Errorf("asked: %q", o)
	}
}

// TestLeftInPlace: q bound round a question and round work gives them up: no answer, the work told to stop.
func TestLeftInPlace(t *testing.T) {
	c := startChild(t, "probe-leave")
	c.out.waitN(t, "Which?", 1)
	c.m.WriteString("q")
	c.out.waitN(t, "WORKS", 1)
	c.m.WriteString("q")
	c.exit(t)
	o := plainText(c.out.String())
	if !strings.Contains(o, "ASK true, chosen -1;") || !strings.Contains(o, "WHILE true, stopped true;") || strings.Count(o, "cancelled") < 2 {
		t.Errorf("%q", o)
	}
}

// TestBoundDo: Do may call the host's Do, and where it panics the terminal is put back.
func TestBoundDo(t *testing.T) {
	c := startChild(t, "probe-do")
	c.out.waitN(t, "HERE", 1)
	c.m.WriteString("d")
	until(t, "Do within Do", func() bool { return strings.Contains(plainText(c.out.String()), "within") })
	c.m.WriteString("p")
	if code := c.exit(t); code != 2 {
		t.Errorf("exit %d", code)
	}
	o := c.out.String()
	if !altLeft(o) || !cursorShown(o) || !pasteOff(o) || strings.LastIndex(o, "panic: boom in Do") < strings.LastIndex(o, "\x1b[?1049l") {
		t.Errorf("%q", tail(o))
	}
	if st := stty(t, c.s); st != c.before {
		t.Errorf("settings %s, before %s", st, c.before)
	}
}

// TestCutAnswer: a terminal's answer cut by the limit, its rest later, is no key on the full screen.
func TestCutAnswer(t *testing.T) {
	c := startChild(t, "probe-late")
	c.m.WriteString("a\x1b]11;rgb:10")
	c.out.waitN(t, "HERE", 1)
	for _, s := range []string{"10/1010", "/1010\x1b", "\\b", "\x1b[?62;", "22cc"} {
		c.m.WriteString(s)
		time.Sleep(20 * time.Millisecond)
	}
	until(t, "keys", func() bool { return strings.Contains(plainText(c.out.String()), "c") })
	c.m.WriteString("Zq")
	c.out.waitN(t, "RAN", 1)
	if o := plainText(c.out.String()); !strings.Contains(o, "HERE a") || strings.Contains(o, "1010") || strings.Contains(o, "rgb") {
		t.Errorf("%q", o)
	}
}
