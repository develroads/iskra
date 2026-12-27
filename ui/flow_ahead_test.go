//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/develroads/iskra/term"
)

// opens puts q in a dialog at an x.
type opens struct {
	*box
	s     *Stack
	q     Widget
	ended Result
}

func (w *opens) Event(ev term.Event) Result {
	if ev.Key != 'x' {
		return Ignored
	}
	w.s.Push(&Dialog{Title: "t", W: w.q}, func(r Result) { w.ended = r })
	return Used
}

// TestQuestionAhead: on the full screen a question, or a Flow, in a dialog takes no key of the read that opened it, however the
// frames fall. Once it is seen, keys typed ahead answer all of a Flow's steps, as in place.
func TestQuestionAhead(t *testing.T) {
	text := &Text{Question: "Name"}
	sure, sel, name := &Confirm{Question: "Sure"}, &Select{Question: "One", Options: zones2()}, &Text{Question: "Name"}
	flow := &Flow{Steps: []Step{{Ask: sure}, {Ask: sel}, {Ask: name}}}
	confirm := &Confirm{Question: "Sure"}
	pick := &Select{Question: "One", Options: zones2()}
	for _, c := range []struct {
		name   string
		q      Widget
		early  string
		typed  string
		right  func() bool
		before func() bool // nothing of early was taken
	}{
		{"confirm", confirm, "y", "n", func() bool { return !confirm.Yes() }, func() bool { return !confirm.step.ended() }},
		{"select", pick, "j\r", "\r", func() bool { return pick.Chosen() == 0 }, func() bool { return !pick.step.ended() && pick.list.cur <= 0 }},
		{"text", text, "early\r", "late\r", func() bool { return text.Value() == "late" }, func() bool { return !text.step.ended() && text.e.n == 0 }},
		{"flow", flow, "y\rearly\r", "nj\rlate\r", func() bool {
			return flow.Answered(sure) && !sure.Yes() && sel.Chosen() == 1 && name.Value() == "late"
		}, func() bool { return len(flow.path) < 2 && !sure.step.ended() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, s, err := openPty()
			if err != nil {
				t.Skip("no pty:", err)
			}
			defer m.Close()
			defer s.Close()
			ws := struct{ Row, Col, X, Y uint16 }{16, 60, 0, 0}
			ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
			collect(m)
			frameHook = func(at int) {
				if at == 2 {
					time.Sleep(40 * time.Millisecond) // time for a frame before each key
				}
			}
			w := &opens{box: newBox("base", ""), q: c.q}
			w.s = &Stack{Base: w, Hints: true}
			u := Run(term.Open(s, s, term.Mode{Rung: term.Rich, Terminal: true, Input: true, Basic: true}), w.s)
			defer func() { u.Stop(); frameHook = nil }()
			is := func(what string, f func() bool) {
				t.Helper()
				until(t, what, func() (ok bool) { u.Do(func() { ok = f() }); return })
			}
			m.WriteString("x" + c.early)
			is("the question not shown", func() bool { return w.s.drawn == 1 || w.ended != 0 })
			time.Sleep(20 * time.Millisecond)
			u.Do(func() {
				if w.ended != 0 || !c.before() {
					t.Error("it took a key from before it was seen")
				}
			})
			m.WriteString(c.typed)
			is("what was typed at it is lost", func() bool { return w.ended == Finished })
			if !c.right() {
				t.Error("another answer")
			}
		})
	}
}

func zones2() []Option { return []Option{{Name: "a"}, {Name: "b"}} }
