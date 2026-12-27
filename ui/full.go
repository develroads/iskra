package ui

import (
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/winch"
	"github.com/develroads/iskra/term"
)

// Full is a Widget running on the full screen (Run): on the alternate screen, the terminal in raw mode with bracketed paste (a paste is never keys: a pasted "q" quits
// nothing), keys read on a goroutine of their own, frames drawn on another when something changed (a line added,
// a key, a poll's answer: Kick; a resize; fg) and at most 60 a second, never on a timer: an idle pane makes no
// system call. The ways back: Stop (a quit), term's guard (SIGINT, SIGTERM, SIGHUP, SIGQUIT: the
// alternate screen left, the settings put back, exit 128 + n), a panic in a frame (the frame's goroutine leaves the
// screen and puts the terminal back before the runtime prints; the caller defers Stop and its Term's Restore for its
// own), Ctrl-Z (read as a key: term's Suspend) and SIGTSTP (term's own stop), after which fg draws the screen whole.
//
// The full screen is only where a person is at a terminal and the program may take it: the rich rung, the input
// and the output both terminals. Elsewhere (--json, --plain, a pipe, TERM=dumb, CI, no terminal to read keys from)
// Run answers nil and writes nothing, so a command's output there is what it was, byte for byte.
type Full struct {
	t              *term.Term
	f              *draw.Full
	w              Widget
	drawer, reader uint64 // the goroutines of run and read, for mu
	mu             turn   // held over each call of w's and over Do
	look           Look
	fr             Frame
	next           int64 // when w asked for its next frame (never: when something happens)
	kick           chan struct{}
	stop           chan struct{}
	done           chan struct{}
	gone           chan struct{} // closed as the reader ends
	wake           *term.Waker   // ends the reader's wait (nil: a read that only a key ends)
	quit           chan int
	cont, resized  chan os.Signal
	inFrame        bool // from the screen's Begin to its End (run's own)
	dec            term.Decoder
	in             [512]byte
	enter          Ease        // the first frames
	struck         atomic.Bool // a key came: they are over
	typed          atomic.Bool // the next frame is an input's
	giving         atomic.Bool // w is given the keys of one read: no frame comes between them, which nobody would have seen
	free           sync.Once   // wake closed once
	once           sync.Once   // stop closed once (Stop may come from a quit and a Guard at once)
}

// frameHook is the tests' way in (nil but in a test): at 0 a frame's lock is just taken, at 1 the frame is about to
// be written, at 2 a key is read.
var frameHook func(at int)

// CanFull says whether t can show a full screen: the rich rung, its input and output terminals.
func CanFull(t *term.Term) bool {
	return t != nil && t.Mode.Rung == term.Rich && t.In != nil && t.Out != nil && term.IsTerminal(t.In) &&
		term.IsTerminal(t.Out)
}

// Run shows w on t's full screen until Stop, or answers nil (nothing written) where there is none (CanFull). Quit
// receives when w ends; Ctrl-C, Ctrl-Z and Ctrl-L are the host's (w sees the Ctrl-C). It asks the
// terminal for its background, for the theme (LookFor). For clicks, the wheel and lines that are dragged it asks for the
// mouse, which then no longer selects text: t.Enable(term.Mouse), after Run.
func Run(t *term.Term, w Widget) *Full {
	if !CanFull(t) {
		return nil
	}
	look := lookOf(t) // before the screen is there: a terminal may show a query it does not know
	f := draw.NewFull(t)
	if f == nil || t.Raw() != nil {
		return nil
	}
	t.Enable(term.Paste)
	u := &Full{t: t, f: f, w: w, look: look, kick: make(chan struct{}, 1), stop: make(chan struct{}),
		done: make(chan struct{}), gone: make(chan struct{}), quit: make(chan int, 1), cont: watchCont(), resized: winch.Notify()}
	u.enter.Set(0)
	u.wake, _ = term.NewWaker()
	f.Start()
	go u.run()
	go u.read()
	u.Kick()
	return u
}

// Kick asks for a frame (it never blocks). A nil Full does nothing.
func (u *Full) Kick() {
	if u == nil {
		return
	}
	select {
	case u.kick <- struct{}{}:
	default:
	}
}

// Do changes what the widget shows from another goroutine: f runs while no frame is drawn and no key handled, then a
// frame comes. The widget's own Draw and Event may call it: f then runs at once. f does not call Do again, which would wait
// for f, nor wait for the screen's end (Stop). A nil Full runs f.
func (u *Full) Do(f func()) {
	if u == nil {
		f()
		return
	}
	u.mu.do(f)
	u.Kick()
}

// Quit receives the exit code when the person quits: 0 for q (Finished and Quit), 130 where it was given up (GaveUp) and for Ctrl-C; 1 when the
// input ended (no key can come any more).
func (u *Full) Quit() <-chan int { return u.quit }

// Stop ends the frames, leaves the full screen and puts the terminal back as it was (t.Restore). A nil Full does
// nothing; a second Stop does nothing more.
func (u *Full) Stop() {
	if u == nil {
		return
	}
	u.once.Do(func() {
		close(u.stop)
		if u.wake != nil { // (never after free: a second Stop does not come here)
			u.wake.Wake()
		}
	})
	wait := time.NewTimer(time.Second)
	select {
	case <-u.done: // the frames ended: the screen left in order
		u.f.Stop()
		if u.wake != nil {
			select { // no reader is left to take the next key from what reads after the screen
			case <-u.gone:
				u.free.Do(u.wake.Close)
			case <-wait.C:
			}
		}
		wait.Stop()
	case <-wait.C:
		// a frame that cannot end (a pane's lock held by a goroutine that panicked: Guard): the terminal put back
		// without it (Restore leaves the alternate screen too); its frame never comes, its pane's lock never freed
	}
	stopCont(u.cont)
	winch.Stop(u.resized)
	u.t.Restore()
}

// Stats are the full screen's counters.
func (u *Full) Stats() draw.Stats {
	if u == nil {
		return draw.Stats{}
	}
	return u.f.Stats()
}

func (u *Full) run() {
	defer close(u.done)
	u.drawer = u.mu.goid()
	clean := false
	defer func() {
		if !clean { // a panic in a frame: the screen left and the terminal put back before the runtime prints it
			if u.inFrame { // the screen's lock is held
				u.f.Abort()
			} else {
				u.f.Stop()
			}
			u.t.Restore()
		}
	}()
	retry := time.NewTimer(time.Hour)
	retry.Stop()
	var last int64 // when the last frame was drawn, or was due where it came before its time
	for {
		select {
		case <-u.kick:
		case <-u.resized:
			winch.Took()
		case <-u.cont:
		case <-retry.C:
		case <-u.stop:
			retry.Stop()
			clean = true
			return
		}
		now, due := Now(), last+frameNS
		if u.typed.Swap(false) {
			due = last // a key does not wait behind what only moved: it takes the next frame's time. So they are 60 a second still
		}
		if wait := due - now; wait > 0 {
			time.Sleep(time.Duration(wait))
			now += wait
		}
		stops := u.t.Resumes()
		if !u.frame() { // a Kick comes after the keys
			continue
		}
		if last += frameNS; last < now {
			last = now
		}
		// a stop under way (Ctrl-Z, SIGTSTP), or one that came and went: the frame was dropped; drawn again after fg
		if n := u.t.Resumes(); n%2 != 0 || n != stops {
			retry.Reset(20 * time.Millisecond)
		} else if u.next != never {
			retry.Reset(time.Duration(max(u.next, last+frameNS) - Now()))
		}
	}
}

// frame draws the pane and writes what changed.
func (u *Full) frame() bool {
	u.mu.take(u.drawer)
	if u.giving.Load() {
		u.mu.drop()
		return false
	}
	u.draw()
	if frameHook != nil {
		frameHook(1)
	}
	u.f.End()
	u.inFrame = false
	return true
}

func (u *Full) draw() {
	defer u.mu.drop()
	u.inFrame = true // Begin takes the screen's lock
	s := u.f.Begin()
	if frameHook != nil {
		frameHook(0)
	}
	s.Clear()
	u.next = never
	u.fr = NewFrame(s, &u.look, Now())
	u.fr.next = &u.next
	u.w.Draw(&u.fr)
	if u.struck.Load() {
		u.enter.Set(1)
	}
	u.fr.comes(&u.enter)
}

// Guard is for the caller's goroutines that run beside the full screen (a poll, a stream): deferred first in each
// (defer u.Guard()), a panic in it leaves the screen and puts the terminal back before the runtime prints it (Go
// runs only the panicking goroutine's own defers: the main goroutine's Stop never runs), even when it panicked
// holding its pane's lock (Stop waits a second for the frames, then puts the terminal back without them). A nil
// Full does nothing.
func (u *Full) Guard() {
	if r := recover(); r != nil {
		u.Stop()
		panic(r)
	}
}

// read reads keys until the input ends (or the process does).
func (u *Full) read() {
	defer close(u.gone)
	u.reader = u.mu.goid()
	defer func() {
		if r := recover(); r != nil {
			u.f.Stop()
			u.t.Restore()
			panic(r) // the panic's own value, told on the main screen
		}
	}()
	have := 0
	for {
		if u.wake != nil {
			input, _, err := u.t.Wait(u.wake, -1)
			select {
			case <-u.stop:
				return
			default:
			}
			if !input && err == nil {
				continue
			}
		}
		n, err := u.t.Read(u.in[have:])
		if n <= 0 && err != nil { // the input ended (no more keys can come): the screen quits, 1
			select {
			case u.quit <- 1:
			default:
			}
			return
		}
		have += n
		// a read that did not fill the buffer: a sequence's bytes came whole; not so a letter's
		final := have < len(u.in) && !cutLetter(u.in[:have])
		p := 0
		u.giving.Store(true)
		for p < have {
			ev, k := u.dec.Decode(u.in[p:have], final)
			if k == 0 {
				break
			}
			p += k
			if u.t.Late(ev) {
				continue
			}
			if u.event(ev) {
				u.giving.Store(false)
				u.Kick()
				u.t.Unread(u.in[p:have]) // typed ahead of what comes after the screen
				return
			}
		}
		if u.giving.Store(false); p > 0 {
			u.typed.Store(true)
			u.Kick()
		}
		have = copy(u.in[:], u.in[p:have])
		if have == len(u.in) { // nothing could be read of a full buffer: given up
			have = 0
			u.dec.Reset()
		}
	}
}

// event handles one input event; true when the person quit (the reader ends). It asks for no frame: read does, once, after the
// keys of one read. A second one would draw nothing, and the next key would wait behind it.
func (u *Full) event(ev term.Event) bool {
	if frameHook != nil {
		frameHook(2)
	}
	select {
	case <-u.stop:
		return true
	default:
	}
	if ev.Kind == term.KindKey && ev.Mod&term.ModCtrl != 0 && ev.Type != term.Release {
		switch ev.Key {
		case 'z':
			u.t.Suspend()
			return false
		case 'l':
			u.f.Repaint()
			return false
		}
	}
	if presses(ev) {
		u.struck.Store(true)
	}
	res := u.mu.give(u.reader, u.w, ev)
	code := -1
	switch {
	case res == Finished || res == Quit:
		code = 0
	case res == GaveUp || ev.Kind == term.KindKey && ev.Mod&term.ModCtrl != 0 && ev.Key == 'c' && ev.Type != term.Release:
		code = 130
	}
	if code >= 0 {
		select {
		case u.quit <- code:
		default:
		}
		return true
	}
	return false
}

// cutLetter is whether b ends inside a character.
func cutLetter(b []byte) bool {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if c := b[len(b)-i]; utf8.RuneStart(c) {
			return !utf8.FullRune(b[len(b)-i:])
		}
	}
	return false
}
