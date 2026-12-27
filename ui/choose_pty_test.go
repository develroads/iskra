//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/term"
)

// chooseInline asks the three on one host, each whatever became of the one before; the second twice.
func chooseInline(tm *term.Term) {
	h := NewInline(tm)
	fmt.Println("above")
	opts := []Option{{Name: "ant"}, {Name: "bee"}, {Name: "cat", Off: true}, {Name: "bear"}}
	c := &Confirm{Question: "Sure?"}
	s := &Select{Question: "One?", Options: opts}
	m := &MultiSelect{Question: "Many?", Options: opts}
	for _, p := range []Prompt{c, s, m, s, &Select{Question: "Never?", Options: opts[2:3]}} {
		if err := h.Ask(p); err != nil {
			fmt.Printf("ERR %v;\n", err)
		}
	}
	h.Close()
	fmt.Printf("GOT %v %d %v;\n", c.Yes(), s.Chosen(), m.Chosen())
	tm.Restore()
	os.Exit(0)
}

// TestChooseInline: Confirm, Select and MultiSelect in one region, and the Select once more, which has its mark still.
func TestChooseInline(t *testing.T) {
	for _, v := range []struct {
		name, keys string
		resize     bool
		want       []string
	}{
		{"typed ahead", "y\x1b[B\r/be\r a\r\r", false, []string{"GOT true 1 [1 3];"}},
		{"esc in the second", "y/bea\x1b[B\x1b\x1b", false, []string{"ERR cancelled;"}},
		{"resized with a filter open", "n/bea", true, []string{"GOT false 3 [0 1];"}},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "choose-inline")
			c.out.waitN(t, "Sure?", 1)
			switch {
			case v.resize:
				c.m.WriteString(v.keys)
				c.out.waitN(t, "1 of 4", 1)
				for _, cols := range []uint16{40, 100, 24, 60} {
					n := len(c.out.String())
					ws := struct{ Row, Col, X, Y uint16 }{12, cols, 0, 0}
					ioctl(c.s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
					until(t, "not drawn again", func() bool { return strings.Contains(plainText(c.out.String()[n:]), "bear") })
				}
				c.m.WriteString("r\r")
				c.out.waitN(t, "Many?", 1)
				c.m.WriteString("a/bear\r\x1b")   // a filter kept, and dropped: the choices stay, and the mark on what it found
				time.Sleep(60 * time.Millisecond) // (Esc, and not a sequence's first byte)
				c.m.WriteString(" \x1b[B\x1b[B\x1b[B \r\r")
			case strings.HasSuffix(v.keys, "\x1b"): // the first Esc ends the filter, the second the question
				c.m.WriteString(strings.TrimSuffix(v.keys, "\x1b"))
				c.out.waitN(t, "4 of 4", 0)
				time.Sleep(60 * time.Millisecond)
				c.m.WriteString("\x1b")
				c.out.waitN(t, "Many?", 1)
				c.m.WriteString("\r\r")
			default:
				c.m.WriteString(v.keys)
			}
			code, out := c.exit(t), c.out.String()
			p := plainText(out)
			for _, w := range append(v.want, "above", "ERR no answer it could take;") {
				if code != 0 || !strings.Contains(p, w) {
					t.Errorf("exit %d, no %q: %q", code, w, p)
				}
			}
			if strings.Contains(p, "Never?") {
				t.Error("a question with nothing to choose is drawn")
			}
			if !cursorShown(out) || stty(t, c.s) != c.before {
				t.Error("the terminal is not as it was")
			}
		})
	}
}

func chooseChild() {
	tm := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer tm.Restore()
	opts := []Option{{Name: "ant"}, {Name: "bee"}, {Name: "cat", Off: true}, {Name: "bear"}}
	s := &Select{Question: "One?", Options: opts}
	m := &MultiSelect{Question: "Many?", Options: opts}
	c := &Confirm{Question: "Sure?"}
	for _, p := range []Prompt{s, m, c} {
		if err := Ask(tm, p); err != nil {
			fmt.Printf("ERR %v;\n", err)
			break
		}
	}
	fmt.Printf("GOT %d %v %v;\n", s.Chosen(), m.Chosen(), c.Yes())
}

// TestChooseLive: the three asked one after another on a terminal, every key sent before the first is drawn; and Esc.
func TestChooseLive(t *testing.T) {
	for _, v := range [][3]string{
		{"\x1b[B\r/be\r a\r a\ry", "GOT 1 [1 3] true;"},
		{"/bear\r a\r\r", "GOT 3 [0 1 3] false;"},
		{"\r\x1b", "GOT 0 [] false;", "ERR cancelled;"},
	} {
		t.Run(v[1], func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "choose")
			c.out.waitN(t, "One?", 1)
			c.m.WriteString(v[0])
			code, out := c.exit(t), c.out.String()
			if p := plainText(out); code != 0 || !strings.Contains(p, v[1]) || !strings.Contains(p, v[2]) {
				t.Errorf("exit %d, no %q: %q", code, v[1:], p)
			}
			if !cursorShown(out) || stty(t, c.s) != c.before {
				t.Error("the terminal is not as it was")
			}
		})
	}
}

// TestChooseLines: the same without drawing: numbered lines, and what was typed wrong asked again.
func TestChooseLines(t *testing.T) {
	opts := []Option{{Name: "ant", Note: "small\x1b[31m\nx"}, {Name: "bee, wild"}, {Name: "cat", Off: true}, {Name: "bear", On: true}}
	s := &Select{Question: "One?", Options: opts, Default: 1}
	m := &MultiSelect{Question: "Many?", Options: opts, Min: 1}
	c := &Confirm{Question: "Sure?", Default: true}
	var p Prompt
	for _, v := range []struct {
		p    Prompt
		in   string
		want string
		err  error
		got  func() string
	}{
		{s, "9\ncat\n4\n", "3", nil, func() string { return fmt.Sprint(s.Chosen()) }},
		{m, "none\n3\n1, bee, wild\n", "[0 1]", nil, func() string { return fmt.Sprint(m.Chosen()) }},
		{c, "\n", "true", nil, func() string { return fmt.Sprint(c.Yes()) }},
		{&Select{Options: opts[2:3]}, "", "", term.ErrNoAnswer, nil},
	} {
		if p = v.p; p == Prompt(m) {
			v.in = strings.Replace(v.in, "1, bee, wild", "ant,2", 1)
		}
		mf, sf, err := openPty()
		if err != nil {
			t.Skip("no pty:", err)
		}
		out := collect(mf)
		mf.WriteString(v.in)
		err = Ask(term.Open(sf, sf, term.Mode{Rung: term.Plain, Terminal: true, Input: true}), v.p)
		if err != v.err || v.got != nil && v.got() != v.want {
			t.Errorf("%v; %q", err, out.String())
		}
		if v.p == Prompt(m) { // the default as it was, whatever was refused
			out.waitN(t, "none) [bear]: ", 3)
		}
		if v.p == Prompt(s) {
			out.waitN(t, "[bee, wild]", 3)
			if o := out.String(); !strings.Contains(o, "1) ant, small?[31m?x") && strings.Contains(o, "\x1b") || !strings.Contains(o, "3) cat (not available)") {
				t.Errorf("%q", o)
			}
		}
		mf.Close()
		sf.Close()
	}
	mf, sf, err := openPty() // an answer refused changes nothing: an empty line is still what was chosen before
	if err != nil {
		t.Fatal(err)
	}
	defer mf.Close()
	defer sf.Close()
	mf.WriteString("none\n\n")
	m = &MultiSelect{Question: "Many?", Options: opts, Min: 1}
	if err := Ask(term.Open(sf, sf, term.Mode{Rung: term.Plain, Terminal: true, Input: true}), m); err != nil || fmt.Sprint(m.Chosen()) != "[3]" {
		t.Errorf("%v %v", m.Chosen(), err)
	}
	mf.WriteString("n\n\n") // asked twice: an empty line is the answer it had, not the first default
	c = &Confirm{Question: "Sure?", Default: true}
	for range 2 {
		if err := Ask(term.Open(sf, sf, term.Mode{Rung: term.Plain, Terminal: true, Input: true}), c); err != nil || c.Yes() {
			t.Errorf("yes %v, %v", c.Yes(), err)
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	for _, p := range []Prompt{&Select{Question: "Q", Options: opts, Flag: "--x"}, &MultiSelect{Question: "Q", Options: opts, Flag: "--x"}, &Confirm{Question: "Q", Flag: "--x"}} {
		no, ok := Ask(term.Open(r, w, term.Mode{Rung: term.Plain}), p).(*term.NoInputError)
		if !ok || no.Flag != "--x" || no.Question != "Q" {
			t.Errorf("%T: %v", p, no)
		}
	}
	// a name with a comma is one name, whole or among others by its number
	on := make([]bool, len(opts))
	if why := m.parse("bee, wild", on); why != "" || !on[1] || on[0] {
		t.Errorf("%q %v", why, on)
	}
}
