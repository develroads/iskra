package term

import (
	"errors"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

// fakeConsole is kernel32 as console.go sees it: a mode word a handle that is a console, an error for any other, and
// SetConsoleMode refused for the bits a console does not take (an old console: VT processing before Windows 10
// 1703, VT input before 1709).
type fakeConsole struct {
	modes   map[uintptr]uint32
	refuse  map[uintptr]uint32 // a handle's bits SetConsoleMode refuses
	sets    []uintptr
	refused int
}

var errNoConsole = errors.New("the handle is invalid")

func (f *fakeConsole) get(h uintptr) (uint32, error) {
	v, ok := f.modes[h]
	if !ok {
		return 0, errNoConsole
	}
	return v, nil
}

func (f *fakeConsole) set(h uintptr, m uint32) error {
	f.sets = append(f.sets, h)
	if _, ok := f.modes[h]; !ok {
		return errNoConsole
	}
	if m&f.refuse[h] != 0 {
		f.refused++
		return errors.New("the parameter is incorrect")
	}
	f.modes[h] = m
	return nil
}

const (
	hIn  uintptr = 3
	hOut uintptr = 7
	// what a console starts with: cmd's and PowerShell's input (processed, line, echo, insert, quick edit,
	// extended flags) and output (processed, wrap at end of line)
	inDefault  uint32 = 0x1f7
	outDefault uint32 = 0x3
)

// TestConsoleState: the two handles' modes are read apart, each where it is a console; an error only
// when neither is one (stdin piped, stdout a console keeps its VT processing).
func TestConsoleState(t *testing.T) {
	for _, v := range []struct {
		name          string
		modes         map[uintptr]uint32
		in, out       uintptr
		hasIn, hasOut bool
		err           bool
	}{
		{"both consoles", map[uintptr]uint32{hIn: inDefault, hOut: outDefault}, hIn, hOut, true, true, false},
		{"stdin piped", map[uintptr]uint32{hOut: outDefault}, hIn, hOut, false, true, false},
		{"stdout piped", map[uintptr]uint32{hIn: inDefault}, hIn, hOut, true, false, false},
		{"neither", map[uintptr]uint32{}, hIn, hOut, false, false, true},
		{"no input given", map[uintptr]uint32{hOut: outDefault}, noFd, hOut, false, true, false},
		{"no output given", map[uintptr]uint32{hIn: inDefault}, hIn, noFd, true, false, false},
		{"nothing given", map[uintptr]uint32{}, noFd, noFd, false, false, true},
	} {
		f := &fakeConsole{modes: v.modes}
		s, err := consoleState(v.in, v.out, f.get)
		if (err != nil) != v.err || s.hasIn != v.hasIn || s.hasOut != v.hasOut {
			t.Errorf("%s: %+v, %v", v.name, s, err)
			continue
		}
		if s.hasIn && s.in != inDefault || s.hasOut && s.out != outDefault {
			t.Errorf("%s: modes %#x %#x", v.name, s.in, s.out)
		}
	}
}

// TestConsoleModes: what each level asks of the console, bit by bit.
func TestConsoleModes(t *testing.T) {
	s := console{in: inDefault, out: outDefault, hasIn: true, hasOut: true}
	if !consoleEchoes(&s) {
		t.Error("the default input echoes")
	}
	q := consoleNoEcho(s)
	if consoleEchoes(&q) || q.in != inDefault&^conEchoInput || q.out != outDefault {
		t.Errorf("no echo: %#x %#x", q.in, q.out)
	}
	r := consoleRaw(s)
	if r.in&(conEchoInput|conLineInput|conProcessedInput) != 0 || r.in&conVTInput == 0 {
		t.Errorf("raw input %#x: echo, line and Ctrl-C processing off, VT input on", r.in)
	}
	if r.in&^(conEchoInput|conLineInput|conProcessedInput|conVTInput) != inDefault&^(conEchoInput|conLineInput|conProcessedInput) {
		t.Errorf("raw input %#x: the other bits (insert, quick edit, extended flags) kept", r.in)
	}
	if r.out != outDefault|conVTProcessing {
		t.Errorf("raw output %#x: VT processing on, the rest kept", r.out)
	}
	if v := consoleVT(s); v.in != inDefault || v.out != outDefault|conVTProcessing {
		t.Errorf("vt: %#x %#x", v.in, v.out)
	}
	// stdout piped: VT processing is not asked of a handle that is no console
	p := console{in: inDefault, hasIn: true}
	if v := consoleVT(p); v != p {
		t.Errorf("vt without an output console: %+v", v)
	}
	if r := consoleRaw(p); r.out != 0 || r.hasOut {
		t.Errorf("raw without an output console: %+v", r)
	}
}

// TestConsoleApply: a level is set on each handle that is a console, never on one that is not; the
// output's VT processing turned on with stdin piped and put back as it was; an old console's refusal
// is the answer (Open then makes the mode Plain: "no VT console").
func TestConsoleApply(t *testing.T) {
	// stdin piped, stdout a console: Open's vt, then Restore's saved state
	f := &fakeConsole{modes: map[uintptr]uint32{hOut: outDefault}}
	saved, err := consoleState(hIn, hOut, f.get)
	if err != nil {
		t.Fatal(err)
	}
	v := consoleVT(saved)
	if v == saved {
		t.Fatal("vt changed nothing: Open would not turn VT processing on")
	}
	if err := consoleApply(hIn, hOut, &v, f.set); err != nil || f.modes[hOut] != outDefault|conVTProcessing {
		t.Fatalf("vt: %v, %#x", err, f.modes[hOut])
	}
	for _, h := range f.sets {
		if h != hOut {
			t.Errorf("SetConsoleMode on %d, no console", h)
		}
	}
	if err := consoleApply(hIn, hOut, &saved, f.set); err != nil || f.modes[hOut] != outDefault {
		t.Errorf("restore: %v, %#x", err, f.modes[hOut])
	}

	// both consoles: raw, then back
	f = &fakeConsole{modes: map[uintptr]uint32{hIn: inDefault, hOut: outDefault}}
	saved, _ = consoleState(hIn, hOut, f.get)
	r := consoleRaw(saved)
	if err := consoleApply(hIn, hOut, &r, f.set); err != nil || f.modes[hIn] != r.in || f.modes[hOut] != r.out {
		t.Fatalf("raw: %v, %#x %#x", err, f.modes[hIn], f.modes[hOut])
	}
	if err := consoleApply(hIn, hOut, &saved, f.set); err != nil || f.modes[hIn] != inDefault || f.modes[hOut] != outDefault {
		t.Errorf("restore: %v, %#x %#x", err, f.modes[hIn], f.modes[hOut])
	}

	// an old console: VT processing refused; the input's mode is still set (both tried), the refusal answered
	f = &fakeConsole{modes: map[uintptr]uint32{hIn: inDefault, hOut: outDefault}, refuse: map[uintptr]uint32{hOut: conVTProcessing}}
	saved, _ = consoleState(hIn, hOut, f.get)
	v = consoleVT(saved)
	if err := consoleApply(hIn, hOut, &v, f.set); err == nil || f.refused != 1 || f.modes[hOut] != outDefault {
		t.Errorf("old console: %v, refused %d, out %#x", err, f.refused, f.modes[hOut])
	}
	// and its input refusing VT input: raw is refused, the output's mode still tried
	f = &fakeConsole{modes: map[uintptr]uint32{hIn: inDefault, hOut: outDefault}, refuse: map[uintptr]uint32{hIn: conVTInput}}
	saved, _ = consoleState(hIn, hOut, f.get)
	r = consoleRaw(saved)
	if err := consoleApply(hIn, hOut, &r, f.set); err == nil || len(f.sets) != 2 {
		t.Errorf("no VT input: %v, sets %v", err, f.sets)
	}
}

// TestConsoleNoAlloc: the console's paths allocate nothing (Raw, Restore and the probe's polled state are on a
// prompt's and a full screen's way in and out).
func TestConsoleNoAlloc(t *testing.T) {
	modes := [8]uint32{hIn: inDefault, hOut: outDefault}
	get := func(h uintptr) (uint32, error) { return modes[h&7], nil }
	set := func(h uintptr, m uint32) error { modes[h&7] = m; return nil }
	n := allocs.In(100, func() {
		s, _ := consoleState(hIn, hOut, get)
		r := consoleRaw(s)
		consoleApply(hIn, hOut, &r, set)
		consoleApply(hIn, hOut, &s, set)
	})
	if n != 0 {
		t.Errorf("%v allocs a round", n)
	}
}
