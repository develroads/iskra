//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
)

// inlineChild is the child of the tests below: several questions and work on one host.
func inlineChild(tm *term.Term, scenario string) {
	h := NewInline(tm)
	fmt.Println("above")
	note := func(name string) *askNote { return &askNote{note: note{name: name}, short: true, caret: true} }
	say := func(err error) {
		switch {
		case err == nil:
			fmt.Println("SAID nil;")
		default:
			fmt.Printf("SAID %v;\n", err)
		}
	}
	switch scenario {
	case "ask-in-two":
		a, b := note("first"), note("second")
		say(h.Ask(a))
		h.Print([]byte("between"))
		time.Sleep(50 * time.Millisecond) // typed now: not echoed, and the next question's
		say(h.Ask(b))
		fmt.Printf("GOT %s,%s;\n", a.keys, b.keys)
	case "ask-in-text":
		name, key := Text{Question: "Name"}, Text{Question: "Key", Secret: true}
		say(h.Ask(&name))
		say(h.Ask(&key))
		fmt.Printf("GOT %s,%d;\n", name.Value(), len(key.Bytes()))
		key.Clear()
	case "ask-in-ended", "ask-in-ended-ask": // the program's own way out of a signal takes a while
		ctx, stop := context.WithCancel(context.Background())
		tm.OnSignal = func(code int) {
			stop()
			time.Sleep(700 * time.Millisecond)
			os.Exit(code)
		}
		err := h.While(note("busy"), func(context.Context) error { <-ctx.Done(); return nil })
		if scenario == "ask-in-ended-ask" {
			err = errors.Join(err, h.Ask(note("late")), h.Ask(&Text{Question: "later"}), h.Ask(&lined{tm}))
		}
		fmt.Printf("ENDED %v;\n", errors.Is(err, term.ErrEnded))
		time.Sleep(20 * time.Second)
	case "ask-in-gap": // the program's own time between two questions: Ctrl-C ends it
		say(h.Ask(note("first")))
		fmt.Println("GAP")
		time.Sleep(20 * time.Second)
	case "ask-in-work", "ask-in-deaf", "ask-in-boom", "ask-in-doboom":
		w := note("work")
		gone := make(chan struct{})
		err := h.While(w, func(ctx context.Context) error {
			defer close(gone)
			for i := range 3 {
				h.Do(func() { w.name = fmt.Sprintf("work %d", i) })
				h.Print([]byte(fmt.Sprintf("line %d", i)))
				time.Sleep(30 * time.Millisecond)
			}
			switch scenario {
			case "ask-in-boom":
				panic("boom at work")
			case "ask-in-doboom":
				h.Do(func() { panic("boom in Do") })
			case "ask-in-deaf":
				h.Do(func() { w.name = "busy" })
				<-ctx.Done()
				h.Print([]byte("told"))
				time.Sleep(200 * time.Millisecond)
			}
			h.Do(func() { w.name, w.state = "all", " done" })
			return errors.New("its own")
		})
		select {
		case <-gone:
			fmt.Println("WAITED")
		default:
			fmt.Println("LEFT")
		}
		say(err)
	}
	h.Close()
	tm.Restore()
	os.Exit(0)
}

func TestInlinePaths(t *testing.T) {
	send := func(s string) func(*testing.T, *child) {
		return func(t *testing.T, c *child) { c.m.WriteString(s) }
	}
	for _, v := range []struct {
		name, scenario string
		do             func(*testing.T, *child)
		code           int
		want           []string
	}{
		{"two questions", "ask-in-two", func(t *testing.T, c *child) {
			c.m.WriteString("ab\r")
			c.out.waitN(t, "between", 1)
			c.m.WriteString("c")
			time.Sleep(80 * time.Millisecond)
			_, o, _ := strings.Cut(c.out.String(), "between")
			if o, _, _ = strings.Cut(o, "\x1b[?25l"); strings.Contains(o, "c") {
				t.Errorf("a key between two questions is echoed: %q", o)
			}
			c.m.WriteString("d\r")
		}, 0, []string{"SAID nil", "GOT ab,cd;"}},
		{"ctrl-c between two", "ask-in-gap", func(t *testing.T, c *child) {
			c.m.WriteString("a\r")
			c.out.waitN(t, "GAP", 1)
			c.m.WriteString("\x03")
		}, 130, nil},
		{"work to its end", "ask-in-work", nil, 0, []string{"line 0\r\n", "line 2\r\n", "all", "WAITED", "SAID its own;"}},
		{"a signal with the program's own end", "ask-in-ended", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			syscall.Kill(c.pid, syscall.SIGTERM)
		}, 143, []string{"ENDED false;"}},
		{"and a question after it", "ask-in-ended-ask", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			syscall.Kill(c.pid, syscall.SIGTERM)
		}, 143, []string{"ENDED true;"}},
		{"work, ctrl-c", "ask-in-deaf", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			c.m.WriteString("\x03")
		}, 0, []string{"told\r\n", "WAITED", "SAID interrupted\r\nits own;"}},
		{"work, esc", "ask-in-deaf", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			c.m.WriteString("\x1b")
		}, 0, []string{"told\r\n", "WAITED", "SAID cancelled\r\nits own;"}},
		{"work, ctrl-c twice", "ask-in-deaf", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			c.m.WriteString("\x03\x03")
		}, 0, []string{"LEFT", "SAID interrupted;"}},
		{"work, answered first", "ask-in-deaf", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			c.m.WriteString("\r")
		}, 0, []string{"told\r\n", "WAITED", "SAID its own;"}},
		{"work panics", "ask-in-boom", nil, 2, []string{"panic: boom at work"}},
		{"Do panics", "ask-in-doboom", nil, 2, []string{"panic: boom in Do"}},
		{"work, sigterm", "ask-in-deaf", func(t *testing.T, c *child) {
			c.out.waitN(t, "busy", 1)
			syscall.Kill(c.pid, syscall.SIGTERM)
		}, 143, nil},
		{"ctrl-z and fg with a caret", "ask-in-two", func(t *testing.T, c *child) {
			c.out.waitN(t, "row two", 1)
			until(t, "no caret", func() bool { return cursorShown(c.out.String()) })
			askFg(t, c, func() { c.m.WriteString("\x1a") })
		}, 0, []string{"GOT z,;"}},
		{"text and a secret", "ask-in-text", func(t *testing.T, c *child) {
			c.out.waitN(t, "Name", 1)
			c.m.WriteString("m\xc4")
			time.Sleep(100 * time.Millisecond) // more than an Esc is waited for
			c.m.WriteString("\x87x\x1b[D\x1b[D\x7fn\r")
			c.out.waitN(t, "Key", 1)
			c.m.WriteString("\x1b[200~hunter2\n\x1b[201~\r")
			c.out.waitN(t, "GOT", 1)
			if o := c.out.String(); strings.Contains(o, "hunter") || strings.Contains(o, "unter2") {
				t.Errorf("the secret is on the terminal: %q", tail(o))
			}
		}, 0, []string{"GOT n\u0107x,7;"}},
		{"typed ahead", "ask-in-two", send("ab\rcd\r"), 0, []string{"GOT ab,cd;"}},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, v.scenario)
			if v.do != nil {
				v.do(t, c)
			}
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
			for _, w := range v.want {
				if !strings.Contains(out, w) {
					t.Fatalf("no %q in %q", w, tail(out))
				}
			}
			if v.code == 2 && !strings.HasSuffix(plainText(out[:strings.Index(out, "panic: ")]), "\n") {
				t.Fatalf("the panic told on the widget: %q", tail(out))
			}
		})
	}
}

// inlineTerm is a host on a test's own pseudo-terminal.
func inlineTerm(t *testing.T) (*Inline, *os.File, *output) {
	t.Helper()
	m, s, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	t.Cleanup(func() { m.Close(); s.Close() })
	ws := struct{ Row, Col, X, Y uint16 }{20, 40, 0, 0}
	ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
	tm := term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true})
	t.Cleanup(func() { tm.Restore() })
	return NewInline(tm), m, collect(m)
}

// TestInlineMany (go test -race): a widget changed, lines printed and the size read from many goroutines at once, also
// from inside Do and from the widget's own Event and Draw, while keys come; nothing waits for itself.
func TestInlineMany(t *testing.T) {
	h, m, out := inlineTerm(t)
	defer h.Close()
	w := &selfish{h: h}
	err := h.While(w, func(ctx context.Context) error {
		var wg sync.WaitGroup
		for g := range 4 {
			wg.Go(func() {
				for i := range 50 {
					h.Do(func() {
						w.n++
						if i%10 == 0 {
							h.Print([]byte("inside"))
							w.n++
						}
					})
					if g == 0 {
						h.Print([]byte("a line"))
					}
				}
			})
		}
		m.WriteString("kkk")
		wg.Wait()
		for range 200 { // until the keys were read
			var k int
			if h.Do(func() { k = w.keys }); k == 3 {
				return nil
			}
			time.Sleep(10 * time.Millisecond)
		}
		return errors.New("the keys did not come")
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.n != 4*50+4*5 || w.drawn == 0 {
		t.Errorf("%d changes, %d from Draw", w.n, w.drawn)
	}
	if n := strings.Count(out.String(), "a line\r\n"); n != 50 {
		t.Errorf("%d of 50 lines, each ended for a raw terminal", n)
	}
	// ended, the host is as before: a change is only made, a line only printed
	h.Do(func() { w.n = 0 })
	h.Print([]byte("after"))
	h.Close()
	if h.Close(); h.wake != nil {
		t.Error("its pipe is still written to")
	}
	h.Do(func() { w.n = 1 })
	if w.n != 1 {
		t.Error("Do after Close")
	}
}

// selfish changes itself through its host.
type selfish struct {
	h              *Inline
	n, keys, drawn int
}

func (w *selfish) Height(int) (int, int) { return 1, 1 }
func (w *selfish) Draw(f *Frame) {
	w.h.Do(func() { w.drawn++ })
	f.S.Text(0, 0, "x", f.Look.Theme.Text)
}
func (w *selfish) Event(ev term.Event) Result {
	if ev.Kind == term.KindKey {
		w.h.Do(func() { w.keys++ })
		w.h.Print([]byte("from Event"))
	}
	return Used
}

// TestInlineIdle: work whose widget does not move writes nothing while it runs; and one question more costs no new grid.
func TestInlineIdle(t *testing.T) {
	h, m, out := inlineTerm(t)
	defer h.Close()
	w := &askNote{note: note{name: "n"}, caret: true}
	h.While(w, func(context.Context) error {
		out.waitN(t, "row two", 1)
		time.Sleep(100 * time.Millisecond)
		n := len(out.String())
		time.Sleep(300 * time.Millisecond)
		if o := out.String(); len(o) != n {
			t.Errorf("written while idle: %q", o[n:])
		}
		return nil
	})
	r := h.r
	m.WriteString("\r")
	if err := h.Ask(w); err != nil || h.r != r {
		t.Errorf("%v", err)
	}
	if n := allocs.In(allocs.Frames, func() { h.w = w; h.frame() }); n != 0 {
		t.Errorf("%v allocs a frame", n)
	}
}

// TestFullTurn: the full screen's Do from the widget's own Event and Draw, and its Stats inside Do, wait for nothing.
func TestFullTurn(t *testing.T) {
	h, m, _ := inlineTerm(t)
	w := &selfFull{}
	u := Run(h.t, w)
	if u == nil {
		t.Fatal("no full screen")
	}
	u.Do(func() { w.u = u })
	for range 100 {
		u.Do(func() { u.Stats(); w.n++ })
	}
	until(t, "no frame made a change", func() (ok bool) { u.Do(func() { ok = w.n > 100 }); return ok })
	m.WriteString("k\r")
	select {
	case code := <-u.Quit():
		if code != 0 {
			t.Errorf("quit %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for itself")
	}
	u.Stop()
	u.Stop()
	if w.n < 101 || w.keys != 2 {
		t.Errorf("%d changes, %d keys", w.n, w.keys)
	}
}

type selfFull struct {
	u       *Full
	n, keys int
}

func (w *selfFull) Height(int) (int, int) { return 1, 1 }
func (w *selfFull) Draw(*Frame)           { w.change(&w.n) }
func (w *selfFull) change(n *int) {
	if w.u != nil {
		w.u.Do(func() { *n++ })
	}
}
func (w *selfFull) Event(ev term.Event) Result {
	w.change(&w.keys)
	if ev.Key == term.KeyEnter {
		return Finished
	}
	return Used
}

// TestInlinePlain: where nothing is drawn the work runs, its lines come sanitized, and a question is asked line by line.
func TestInlinePlain(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := NewInline(term.Open(nil, w, term.Mode{Rung: term.Plain}))
	n := &askNote{note: note{name: "size"}}
	got := h.While(n, func(context.Context) error {
		h.Do(func() { n.state = " x" })
		h.Print([]byte("a\x1b[31mb\nc"))
		return context.Canceled
	})
	var no *term.NoInputError
	if err := h.Ask(n); got != context.Canceled || h.Drawn() || n.state != " x" || !errors.As(err, &no) {
		t.Errorf("%v, %v", got, err)
	}
	h.Close()
	w.Close()
	var b [64]byte
	k, _ := r.Read(b[:])
	if string(b[:k]) != "ab\nc\n" {
		t.Errorf("%q", b[:k])
	}
}

// opened is a question that says as it opens whether there is anything to ask.
type opened struct {
	askNote
	opens int
	done  bool
	err   error
}

func (w *opened) Open() (bool, error) {
	w.opens++
	w.state = ""
	return w.done, w.err
}

// TestOpener: each Ask opens its question; one with nothing to ask writes nothing and reads nothing, drawn or not.
func TestOpener(t *testing.T) {
	h, m, out := inlineTerm(t)
	defer h.Close()
	w := &opened{askNote: askNote{note: note{name: "q"}}, done: true, err: term.ErrNoAnswer}
	if err := h.Ask(w); err != term.ErrNoAnswer {
		t.Errorf("%v", err)
	}
	if err := Ask(term.Open(nil, nil, term.Mode{Rung: term.Plain}), w); err != term.ErrNoAnswer {
		t.Errorf("line by line: %v", err)
	}
	w.err = nil
	if err := h.Ask(w); err != nil || w.opens != 3 || out.String() != "" || w.frames != 0 {
		t.Errorf("%v, opened %d times, %q", err, w.opens, out.String())
	}
	w.done = false
	for range 2 {
		m.WriteString("a\r")
		if err := h.Ask(w); err != nil {
			t.Fatal(err)
		}
	}
	if w.opens != 5 || string(w.keys) != "aa" {
		t.Errorf("opened %d times, %q", w.opens, w.keys)
	}
}

// lined asks line by line whatever the terminal.
type lined struct{ t *term.Term }

func (*lined) Open() (bool, error)     { return false, nil }
func (*lined) Height(int) (int, int)   { return 1, 1 }
func (*lined) Draw(*Frame)             {}
func (*lined) Event(term.Event) Result { return Used }
func (*lined) Line(t *term.Term) error {
	_, err := t.Confirm("really", true, "--yes")
	return err
}

// idler has no use for a key but 'u'.
type idler struct {
	note
	end bool
}

func (w *idler) Event(ev term.Event) Result {
	if ev.Key == 'u' {
		w.keys = append(w.keys, 'u')
		return Used
	}
	if ev.Key == term.KeyEnter && w.end {
		return Finished
	}
	return Ignored
}

// TestWhileEnds: what a While returns, however its work and its widget end.
func TestWhileEnds(t *testing.T) {
	h, m, _ := inlineTerm(t)
	defer h.Close()
	own := errors.New("its own")
	for _, c := range []struct {
		name, typed string
		f           func(ctx context.Context) error
		is, not     error
	}{
		{"Goexit", "", func(context.Context) error { runtime.Goexit(); return nil }, ErrNoReturn, own},
		{"nil", "", func(context.Context) error { return nil }, nil, ErrNoReturn},
		{"interrupted, its own error too", "\x03", func(ctx context.Context) error { <-ctx.Done(); return own }, own, nil},
		{"interrupted, both", "\x03", func(ctx context.Context) error { <-ctx.Done(); return own }, ErrInterrupted, nil},
		{"interrupted, only cancelled", "\x03", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, ErrInterrupted, context.Canceled},
		{"answered, only cancelled", "\r", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, nil, nil},
		{"answered, its own error", "\r", func(ctx context.Context) error { <-ctx.Done(); return own }, own, nil},
		{"closed from inside", "", func(context.Context) error { h.Close(); time.Sleep(30 * time.Millisecond); h.Close(); return own }, own, term.ErrNotTerminal},
		{"asked from inside", "", func(context.Context) error { return errors.Join(own, h.Ask(&askNote{}), h.While(&askNote{}, nil)) }, ErrShown, nil},
	} {
		err := h.While(&idler{note{name: c.name}, true}, func(ctx context.Context) error {
			m.WriteString(c.typed) // (before it, a Ctrl-C is the terminal's)
			return c.f(ctx)
		})
		if !errors.Is(err, c.is) || c.not != nil && errors.Is(err, c.not) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// TestWhileKeeps: what is typed while work is shown, and its widget has no use for, is the next question's: whole keys and
// whole pastes, up to a limit, never a lone Esc; and nothing of a paste cut by the limit.
func TestWhileKeeps(t *testing.T) {
	h, m, _ := inlineTerm(t)
	defer h.Close()
	for _, c := range []struct{ name, during, after, want string }{
		{"keys", "aub\x1b", "c\r", "abc"},
		{"an Esc is no start of what comes later", "a\x1b", "[Dc\r", "a[Dc"},
		{"a paste", "\x1b[200~p\rq\x1b[201~", "c\r", "<p\rqc"},
		{"a paste cut by the work's end", "x\x1b[200~p\r", "q\x1b[201~c\r", "x<p\r<qc"},
		{"an answer", "yes\r", "", "yes"},
		{"too much", strings.Repeat("k", 500) + "\x1b[200~" + strings.Repeat("p", 300) + "\x1b[201~zz", "c\r", strings.Repeat("k", 500) + "c"},
	} {
		w := &idler{note{name: "work"}, false}
		h.While(w, func(context.Context) error {
			m.WriteString(c.during)
			time.Sleep(100 * time.Millisecond)
			return nil
		})
		m.WriteString(c.after)
		q := &askNote{note: note{name: "q"}}
		if err := h.Ask(q); err != nil || string(q.keys) != c.want && strings.ReplaceAll(string(q.keys), "<", "") != strings.ReplaceAll(c.want, "<", "") {
			t.Errorf("%s: %q, %v; want %q", c.name, q.keys, err, c.want)
		}
	}
}

// TestTurnOwner: a change made from inside one host's turn waits for another host's all the same; from inside its own it is
// made at once, and allocates nothing.
func TestTurnOwner(t *testing.T) {
	var a, b turn
	b.take(1 << 40) // some other goroutine draws b's widget
	ran, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		a.take(a.goid())
		defer a.drop()
		b.do(func() { close(ran) })
	}()
	select {
	case <-ran:
		t.Error("made while another has the widget")
	case <-time.After(50 * time.Millisecond):
	}
	b.drop()
	<-done
	h, _, _ := inlineTerm(t)
	defer h.Close()
	w := &again{}
	w.f = func() { w.n++ }
	w.h = h
	h.While(w, func(context.Context) error { return nil })
	h.w, h.id = w, h.turn.goid()
	h.r.Start()
	defer h.r.Stop(false)
	w.n = 0
	if n := allocs.In(allocs.Frames, func() { h.frame(); h.turn.give(h.id, w, term.Event{}) }); n != 0 || w.n < 400 {
		t.Errorf("%v allocs for Do from Draw and Event, %d made", n, w.n)
	}
}

type again struct {
	h *Inline
	f func()
	n int
}

func (w *again) Height(int) (int, int)   { return 1, 1 }
func (w *again) Draw(*Frame)             { w.h.Do(w.f) }
func (w *again) Event(term.Event) Result { w.h.Do(w.f); return Used }

// TestTextHeld: line by line an empty line answers what Enter does where it is drawn: what was set, or typed before.
func TestTextHeld(t *testing.T) {
	for _, plain := range []bool{false, true} {
		h, m, out := inlineTerm(t)
		if plain {
			h.t.Mode.Rung = term.Plain
			h = NewInline(h.t)
		}
		ask := func(w *Text, typed, want string) {
			t.Helper()
			m.WriteString(typed)
			if err := h.Ask(w); err != nil || w.Value() != want {
				t.Errorf("plain %v: %q, want %q (%v)", plain, w.Value(), want, err)
			}
		}
		w := &Text{Question: "Name", Default: "def"}
		ask(w, "\r", "def")
		w.Set("prefilled")
		ask(w, "\r", "prefilled")
		if plain {
			out.waitN(t, "[prefilled]: ", 1)
		}
		w.Clear()
		if ask(w, "typed\r", "typed"); !plain {
			ask(w, "\x1b[H\x0bnext\r", "next") // (Ctrl-U typed early is the terminal's)
		} else {
			ask(w, "next\r", "next")
		}
		ask(w, "\r", "next")
		s := &Text{Question: "Key", Secret: true}
		s.Set("hidden")
		ask(s, "\r", "hidden")
		if plain {
			out.waitN(t, "Key [as it was]: ", 1)
		}
		if strings.Contains(out.String(), "hidden") {
			t.Error("the secret is shown")
		}
		h.Close()
	}
}

// tells is a widget that keeps with what look it was drawn, and asks for the next frame at once.
type tells struct {
	moves []bool
	drawn atomic.Int32
}

func (w *tells) Height(int) (int, int) { return 1, 1 }
func (w *tells) Draw(f *Frame) {
	w.moves = append(w.moves, f.Look.Motion)
	w.drawn.Add(1)
	f.S.Text(0, 0, "words", f.Look.Theme.Text)
	f.Again(f.Now + frameNS)
}
func (w *tells) Event(term.Event) Result { return Finished }
func (w *tells) Line(*term.Term) error   { return nil }

// TestLastFrameStill: the frame that stays, which is drawn in the middle of a movement here, is without motion; those before it, and
// those of the next question, are not.
func TestLastFrameStill(t *testing.T) {
	h, m, _ := inlineTerm(t)
	defer h.Close()
	h.look.Motion = true
	for i := range 2 {
		w := &tells{}
		go func() {
			for end := time.Now().Add(10 * time.Second); w.drawn.Load() < 3 && time.Now().Before(end); { // frames, not time: a machine may be slow
				time.Sleep(time.Millisecond)
			}
			m.WriteString("\r")
		}()
		if err := h.Ask(w); err != nil {
			t.Fatal(err)
		}
		n := len(w.moves)
		if n < 3 || w.moves[n-1] || !w.moves[0] || !w.moves[n-2] {
			t.Errorf("question %d: moving %v", i, w.moves)
		}
	}
}
