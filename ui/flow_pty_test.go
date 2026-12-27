//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

type trial struct {
	Flow
	name, pass Text
	db         Select
	with       MultiSelect
	yes        Confirm
}

func newTrial() *trial {
	w := &trial{name: Text{Question: "Name", Flag: "--name", Check: func(s string) error {
		if s == "" {
			return errors.New("a name")
		}
		return nil
	}}, pass: Text{Question: "Password", Secret: true, Flag: "--pass"},
		db:   Select{Question: "Database", Flag: "--db", Options: []Option{{Name: "ant"}, {Name: "bee"}, {Name: "bear"}}},
		with: MultiSelect{Question: "Many?", Flag: "--with", Options: []Option{{Name: "one", On: true}, {Name: "two"}}},
		yes:  Confirm{Question: "Sure?", Flag: "--yes"}}
	w.Flow = Flow{Title: "a trial", Steps: []Step{{Ask: &w.name}, {Ask: &w.db}, {Ask: &w.pass, If: func() bool { return w.db.Chosen() == 0 }},
		{Ask: &w.with, If: func() bool { return w.db.Chosen() != 2 }}, {Ask: &w.yes}}}
	return w
}

func (w *trial) got() string {
	return fmt.Sprintf("GOT %s %d %d %v %v;", w.name.Value(), w.db.Chosen(), len(w.pass.Bytes()), w.with.Chosen(), w.yes.Yes())
}

func flowChild(tm *term.Term) {
	h, w := NewInline(tm), newTrial()
	err := h.Ask(w)
	fmt.Printf("ERR %v;\n", err)
	if err == nil {
		k := &Work{Board: NewMulti()}
		err = h.While(k, func(ctx context.Context) error {
			id := k.Board.Spin("working", 0, Now())
			if w.name.Value() == "slow" {
				<-ctx.Done()
			}
			k.Board.End(id, Done, "", Now())
			if ctx.Err() == nil {
				k.End(Done, "made it")
			}
			return ctx.Err()
		})
		fmt.Printf("WORK %v;\n", err)
	}
	fmt.Println(w.got())
	h.Close()
	tm.Restore()
	if err == ErrInterrupted {
		os.Exit(130)
	}
	os.Exit(0)
}

func TestFlowPaths(t *testing.T) {
	const back = "\x1b[Z"
	send := func(s string) func(*testing.T, *child) {
		return func(t *testing.T, c *child) { c.m.WriteString(s) }
	}
	for _, v := range []struct {
		name string
		do   func(*testing.T, *child)
		code int
		want []string
	}{
		{"typed ahead", send("app\r\rhunter2\r a\ry"), 0, []string{"ERR nil;", "WORK nil;", "GOT app 0 7 [0 1] true;", "made it"}},
		{"back", send("app\r\x1b[B\r" + back + back + "le\r\x1b[A\rpw\r\ry"), 0, []string{"GOT apple 0 2 [0] true;"}},
		{"esc", func(t *testing.T, c *child) {
			c.m.WriteString("app\r\rhunter2\r")
			c.out.waitN(t, "Many?", 1)
			c.m.WriteString("\x1b")
		}, 0, []string{"ERR cancelled;", "GOT app 0 0 [] false;"}},
		{"ctrl-c", send("app\r\x03"), 130, []string{"ERR interrupted;", "cancelled"}},
		{"ctrl-c at work", func(t *testing.T, c *child) {
			c.m.WriteString("slow\r\x1b[B\r\ry")
			c.out.waitN(t, "working", 1)
			c.m.WriteString("\x03")
		}, 130, []string{"WORK interrupted;", "cancelled"}},
		{"sigterm", func(t *testing.T, c *child) {
			c.m.WriteString("app\r")
			c.out.waitN(t, "Database", 1)
			syscall.Kill(c.pid, syscall.SIGTERM)
		}, 143, nil},
		{"ctrl-z and fg", func(t *testing.T, c *child) {
			c.m.WriteString("app\r")
			c.out.waitN(t, "bear", 1)
			c.m.WriteString("\x1a")
			until(t, "the child did not stop", func() bool { return stopped(c.pid) })
			until(t, "stopped with the cursor hidden", func() bool { return cursorShown(c.out.String()) })
			if st := stty(t, c.s); st != c.before {
				t.Fatalf("stopped: settings %s, before %s", st, c.before)
			}
			n := len(c.out.String())
			syscall.Kill(-c.pid, syscall.SIGCONT)
			until(t, "fg: not drawn whole", func() bool {
				p := plainText(c.out.String()[n:])
				return strings.Contains(p, "a trial") && strings.Contains(p, "bear")
			})
			c.m.WriteString("\x1b[B\x1b[B\ry")
		}, 0, []string{"GOT app 2 0 [] true;"}},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "flow")
			c.out.waitN(t, "Name", 1)
			v.do(t, c)
			code := c.exit(t)
			time.Sleep(20 * time.Millisecond)
			out := c.out.String()
			p := plainText(out)
			if code != v.code {
				t.Fatalf("exit %d, want %d: %q", code, v.code, p)
			}
			for _, w := range v.want {
				if w = strings.Replace(w, "nil", "<nil>", 1); !strings.Contains(p, w) {
					t.Errorf("no %q in %q", w, p)
				}
			}
			if strings.Contains(out, "hunter2") || !cursorShown(out) || !pasteOff(out) || stty(t, c.s) != c.before {
				t.Errorf("the secret is there, or the terminal is not as it was: %q", tail(out))
			}
		})
	}
}

// TestFlowDeaf: the input ends: a secret typed on the way is wiped, and the last frame says so.
func TestFlowDeaf(t *testing.T) {
	h, m, out := inlineTerm(t)
	pass := &Text{Question: "Pass", Secret: true}
	end, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer end.Close()
	w.Close()
	f := &Flow{Steps: []Step{{Ask: pass}, {Ask: &Confirm{Question: "Sure?"}, If: func() bool {
		h.t.In = end // at its end
		return true
	}}}}
	go func() {
		out.waitN(t, "Pass", 1)
		m.WriteString("hunter2\r")
		out.waitN(t, "Sure?", 1)
		m.WriteString("x") // there is something to read, and it is the end
	}()
	if err := h.Ask(f); err != term.ErrCancelled || len(f.path) != 2 || len(pass.e.text()) != 0 || f.state != GaveUp {
		t.Errorf("%v, the secret %q, %v", err, pass.e.text(), f.state)
	}
}

// TestTextSet: what Set made it is there again once it is undone, though it was answered by a line; and a secret that is Set
// is the answer of a step not yet asked.
func TestTextSet(t *testing.T) {
	m, sl, err := openPty()
	if err != nil {
		t.Skip("no pty:", err)
	}
	defer m.Close()
	defer sl.Close()
	collect(m)
	m.WriteString("typed\n")
	w := &Text{Question: "Name", Default: "def"}
	w.Set("set")
	if err := w.Line(term.Open(sl, sl, term.Mode{Rung: term.Plain, Terminal: true, Input: true})); err != nil || w.Value() != "typed" {
		t.Fatalf("%v %q", err, w.Value())
	}
	if w.Undo(); w.Value() != "set" {
		t.Errorf("%q", w.Value())
	}
	w = &Text{Question: "Pass", Secret: true}
	w.Set("env")
	f := &Flow{Steps: []Step{{Ask: w}}}
	f.Open()
	f.Event(term.Event{Kind: term.KindKey, Key: term.KeyEnter})
	if string(w.Bytes()) != "env" || !f.Answered(w) {
		t.Errorf("%q", w.Bytes())
	}
	w.Set("env")
	w.Event(term.Event{Kind: term.KindKey, Key: 'x'})
	if w.Undo(); w.e.b != ([TextMax]byte{}) {
		t.Error("typed over, and kept")
	}
}

// TestTextUndo: undone, a secret is out of the memory, also half typed, and an answer is none.
func TestTextUndo(t *testing.T) {
	w := &Text{Question: "Pass", Secret: true}
	w.Event(term.Event{Kind: term.KindKey, Key: 'x'})
	if w.Undo(); w.e.b != ([TextMax]byte{}) {
		t.Error("half a secret is kept")
	}
	w = &Text{Question: "Name"}
	w.Event(term.Event{Kind: term.KindKey, Key: 'x'})
	w.Event(term.Event{Kind: term.KindKey, Key: term.KeyEnter})
	if q, a := w.Said(); q != "Name" || a != "x" {
		t.Errorf("%q %q", q, a)
	}
	if w.Undo(); w.step.state != stepOpen || w.Value() != "" {
		t.Errorf("%v %q", w.step.state, w.Value())
	}
}

// TestInlineQuiet: a window dragged is drawn for once it keeps its size, where the cursor stands at a caret; else at once.
func TestInlineQuiet(t *testing.T) {
	for _, caret := range []bool{true, false} {
		h, m, out := inlineTerm(t)
		var p Prompt = &Text{Question: "Name"}
		if !caret {
			p = &Confirm{Question: "Name"}
		}
		done := make(chan error)
		go func() { done <- h.Ask(p) }()
		out.waitN(t, "Name", 1)
		time.Sleep(50 * time.Millisecond)
		n := len(out.String())
		var last time.Time
		for cols := uint16(38); cols > 20; cols -= 3 {
			ws := struct{ Row, Col, X, Y uint16 }{20, cols, 0, 0}
			ioctl(h.t.In.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
			last = time.Now()
			syscall.Kill(os.Getpid(), syscall.SIGWINCH) // (the test has no controlling terminal)
			time.Sleep(20 * time.Millisecond)
		}
		until(t, "not drawn again", func() bool { return strings.Contains(out.String()[n:], "Name") })
		if d := time.Since(last); caret != (d >= quietWait) {
			t.Errorf("caret %v: drawn after %v", caret, d)
		}
		if caret && strings.Count(out.String()[n:], "Name") != 1 {
			t.Errorf("drawn for sizes on the way: %q", out.String()[n:])
		}
		m.WriteString("\r")
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

// TestWorkCloses: While ends the rail where the program did not, by how it ended.
func TestWorkCloses(t *testing.T) {
	for _, v := range []struct {
		err  error
		say  bool
		want string
	}{{nil, false, "╰"}, {errors.New("no room\nat all"), false, "✗  no room"}, {errors.New("no room"), true, "╰  told"}, {context.Canceled, false, "–  cancelled"}} {
		h, _, _ := inlineTerm(t)
		w := &Work{Board: NewMulti()}
		h.While(w, func(context.Context) error {
			w.Board.End(w.Board.Spin("a", 0, 0), Done, "", 0)
			if v.say {
				w.End(Done, "told")
			}
			return v.err
		})
		s := draw.NewScreen(40, 8)
		f := NewFrame(s, nil, 0)
		w.Draw(&f)
		_, n := w.Height(40)
		if got := string(s.AppendRow(nil, n-1)); got != v.want {
			t.Errorf("%v: %q", v.err, got)
		}
	}
}

// TestFullLetter: a letter whose bytes come in two reads is one key on the full screen too.
func TestFullLetter(t *testing.T) {
	h, m, _ := inlineTerm(t)
	w := &Text{Question: "Name"}
	u := Run(h.t, w)
	if u == nil {
		t.Fatal("no full screen")
	}
	defer u.Stop()
	m.WriteString("a\xc4")
	until(t, "not read", func() (ok bool) { u.Do(func() { ok = w.e.n == 1 }); return ok })
	m.WriteString("\x87b")
	until(t, "not read", func() (ok bool) { u.Do(func() { ok = w.e.n > 2 }); return ok })
	u.Do(func() {
		if got := w.Value(); got != "a\u0107b" && got != "a\u0107" {
			t.Errorf("%q", got)
		}
	})
}

// TestFlowSame: the same choices as keys and as lines are the same answers.
func TestFlowSame(t *testing.T) {
	for _, v := range [][3]string{
		{"app\r\rpw\r a\ry", "app\n1\npw\n1,2\ny\n", "GOT app 0 2 [0 1] true;"},
		{"\rapp\r\x1b[B\r \r\r", "\napp\nbee\nnone\n\n", "GOT app 1 0 [] false;"},
		{"app\r/bear\ry", "app\nbear\ny\n", "GOT app 2 0 [] true;"},
	} {
		drawn := newTrial()
		drawn.Open()
		for s := v[0]; s != "" && drawn.state == 0; {
			ev := term.Event{Kind: term.KindKey}
			r, n := utf8.DecodeRuneInString(s)
			switch {
			case strings.HasPrefix(s, "\x1b[B"):
				ev.Key, n = term.KeyDown, 3
			case r == '\r':
				ev.Key = term.KeyEnter
			default:
				ev.Key = term.Key(r)
			}
			s = s[n:]
			drawn.Event(ev)
		}
		if drawn.state != Finished || drawn.got() != v[2] {
			t.Errorf("drawn: %v %s, want %s", drawn.state, drawn.got(), v[2])
		}
		m, s, err := openPty()
		if err != nil {
			t.Skip("no pty:", err)
		}
		out := collect(m)
		m.WriteString(v[1])
		line := newTrial()
		if err := Ask(term.Open(s, s, term.Mode{Rung: term.Plain, Terminal: true, Input: true}), line); err != nil || line.got() != v[2] || !line.Answered(&line.yes) {
			t.Errorf("lines: %v %s, want %s; %q", err, line.got(), v[2], out.String())
		}
		out.waitN(t, "\r\na trial\r\n\r\n", 1)
		m.Close()
		s.Close()
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	f := newTrial()
	f.Steps[0].If = func() bool { return false }
	no, ok := Ask(term.Open(r, w, term.Mode{Rung: term.Plain, NoInput: true}), f).(*term.NoInputError)
	if !ok || no.Flag != "--db" {
		t.Errorf("%v", no)
	}
	for _, p := range []Prompt{&f.name, &f.db, &f.with, &f.yes} {
		if err := Ask(term.Open(r, w, term.Mode{Rung: term.Plain}), p); err == nil || strings.Contains(err.Error(), ": :") || strings.Contains(err.Error(), "numbers") {
			t.Errorf("%v", err)
		}
	}
}
