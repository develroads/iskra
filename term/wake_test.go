//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"testing"
	"time"
)

// TestWait: input, a wake (many are one) and the time each end it, and what was given back is input at once.
func TestWait(t *testing.T) {
	tm, m, _ := ptyTerm(t, rich)
	tm.Raw()
	defer tm.Restore()
	w, err := NewWaker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	is := func(what string, d time.Duration, input, woken bool) {
		t.Helper()
		if i, k, err := tm.Wait(w, d); i != input || k != woken || err != nil {
			t.Errorf("%s: input %v, woken %v, %v", what, i, k, err)
		}
	}
	t0 := time.Now()
	is("nothing", 30*time.Millisecond, false, false)
	if d := time.Since(t0); d < 25*time.Millisecond {
		t.Errorf("waited %v", d)
	}
	for range 100000 { // past what the pipe holds: never blocked
		w.Wake()
	}
	is("woken", -1, false, true)
	is("woken once", 0, false, false)
	go func() { time.Sleep(20 * time.Millisecond); w.Wake() }()
	is("woken from elsewhere", -1, false, true)
	m.WriteString("ab")
	is("typed", -1, true, false)
	var b [300]byte
	n, _ := tm.Read(b[:])
	tm.Unread([]byte("2"))
	tm.Unread([]byte("1"))
	is("given back", -1, true, false)
	k, _ := tm.Read(b[n:])
	if got := string(b[:n+k]); got != "ab12" {
		t.Errorf("read %q", got)
	}
	tm.Unread([]byte("end"))
	tm.Unread(make([]byte, 2000)) // more than fits: the first of it kept
	if k, _ := tm.Read(b[:]); k != 300 {
		t.Errorf("%d given back", k)
	}
}

// TestLate: a reply to the probe after its limit is no input, is still learned, and is no longer waited for.
func TestLate(t *testing.T) {
	tm := &Term{owed: 1}
	for _, ev := range []Event{{Kind: KindMode, X: 2026, Y: 2}, {Kind: KindColor, X: 11, Data: []byte("rgb:00/00/00")}, {Kind: KindDA1}, {Kind: KindDA1}} {
		if !tm.Late(ev) {
			t.Errorf("%+v is taken for input", ev)
		}
	}
	if !tm.caps.Sync || !tm.caps.Dark || tm.owed != 0 || tm.npend != 0 {
		t.Errorf("%+v, owed %d, %d pending", tm.caps, tm.owed, tm.npend)
	}
	if tm.Late(Event{Kind: KindKey, Key: 'a'}) || tm.Late(Event{Kind: KindPaste}) {
		t.Error("input is taken for a reply")
	}
}
