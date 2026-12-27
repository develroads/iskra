package term

import (
	"os"
	"os/signal"
	"strconv"
	"sync"
	"time"
)

// Term is a program's terminal: its settings as they were, what this program changed (the line discipline, the
// modes it sent), and the ways back: Restore (deferred in main: a normal
// return and a panic of main's goroutine unwind through it), Exit (os.Exit skips deferred calls), and, while
// anything is changed, a signal guard: on SIGINT, SIGTERM, SIGHUP or SIGQUIT the terminal is put back, a line ends,
// and the process exits 128 + the signal's number (Ctrl-C: 130); on SIGTSTP (Ctrl-Z) it is put back, the process
// stops, and on SIGCONT (fg) this program's settings and modes are applied again. A goroutine that may panic defers
// Restore too: Go runs no other goroutine's deferred calls on a panic.
//
// The settings are put back as they were, never forced to a default: a terminal whose echo was off before keeps it
// off after.
type Term struct {
	In, Out *os.File
	Mode    Mode
	// OnSignal ends the process after a signal put the terminal back, with 128 + the signal's number (nil:
	// os.Exit). A program that has its own way out (work half done, of which it says what it left) sets it; it is called on
	// the guard's goroutine.
	OnSignal func(code int)

	mu      sync.Mutex
	in, out uintptr
	tty     bool      // In is a terminal and its settings were read
	have    bool      // saved holds settings (In's, or on Windows Out's console alone)
	saved   state     // as they were at Open
	level   level     // what this program applies now
	sent    Features  // modes on
	owed    int       // DA1 replies the terminal still owes (the probe's sentinel, unanswered)
	asked   time.Time // when the probe was sent
	silent  bool      // it did not answer the probe, nor since
	caps    Caps
	guard   chan os.Signal
	stop    chan struct{}
	pend    [1024]byte // input bytes the probe read that were no reply (a key typed meanwhile)
	npend   int
	cut     int      // the last of them that are a reply's start: Read gives them with the rest, or drops them
	epoch   int      // the program's changes and Restores so far: a Suspend does not apply again what was changed meanwhile
	ended   bool     // the guard put the terminal back for a signal: Write writes nothing more
	later   Features // the modes to be on after the stop under way (resumes odd): Enable and Disable change these then
	next    level    // and the settings: apply changes these then
	resumes int      // the stops this program began (SIGTSTP): what it drew in place is to be drawn anew
	below   int      // the rows drawn in place from the cursor's down (WriteIn): every way back ends after them
	wide    int      // the most columns one of them has
	wrote   bool     // Write put output through: its way back resets the style (and synchronized output, if probed)
}

type level uint8

const (
	cooked  level = iota // as it was
	quiet                // echo off
	rawMode              // raw
)

// Features are what a program turns on in the terminal for a while (Enable, Disable); Restore turns off what was turned on, in reverse.
type Features uint8

const (
	// Paste: bracketed paste (2004): a paste arrives bracketed, never as keys.
	Paste Features = 1 << iota
	// Focus: focus in and out reports (1004).
	Focus
	// Mouse: button and wheel reports, and motion while a button is held, in SGR form (1002 and 1006).
	Mouse
	// Kitty: the kitty keyboard protocol, flag 1 (disambiguate), pushed; only where the probe found it. Enter, Tab
	// and Backspace stay legacy under flag 1, so a shell left behind by a crash still takes a typed `reset`.
	Kitty
	// HideCursor: the cursor hidden (DECTCEM off) while a region is drawn in place; shown again on
	// every way out.
	HideCursor
	// AltScreen: the alternate screen (1049: the cursor saved, the alternate screen entered and cleared), a full
	// screen's; left on every way out (the main screen and the cursor as they were), and on a stop
	// (Ctrl-Z: the shell's screen back), entered again on fg (the program draws its screen whole: Resumes).
	AltScreen
	// NoWrap: a line too long for the window is cut at its end, not wrapped (DECAWM off), while a region is drawn in
	// place: a window made narrower than the frame on its way costs that frame its ends, never the rows below it.
	NoWrap
)

// The sequences that turn each mode on and off (index: the mode's bit).
var modeOn = [7]string{"\x1b[?2004h", "\x1b[?1004h", "\x1b[?1002h\x1b[?1006h", "\x1b[>1u", "\x1b[?25l", "\x1b[?1049h", "\x1b[?7l"}
var modeOff = [7]string{"\x1b[?2004l", "\x1b[?1004l", "\x1b[?1006l\x1b[?1002l", "\x1b[<u", "\x1b[?25h", "\x1b[?1049l", "\x1b[?7h"}

// noFd stands for a file not given (-1: no descriptor, no handle).
const noFd = ^uintptr(0)

// Error is this package's errors: constants, so nothing is built at init.
type Error string

func (e Error) Error() string { return string(e) }

// ErrNotTerminal: In is no terminal (or this system's settings are out of reach), so nothing can be changed.
const ErrNotTerminal Error = "not a terminal"

// ErrEnded: a signal or Exit put the terminal back, and the process is ending (it may still be in OnSignal): nothing is
// changed or asked any more.
const ErrEnded Error = "the program is ending: the terminal was put back"

// Open takes the terminal at in (its settings read now: what Restore puts back) and out (where prompts and
// sequences are written). Either may be nil. Nothing is changed yet. On Windows a Rich mode needs the console's VT
// processing (turned on here, and kept on by Restore: Rich output may follow); where the console refuses it, the
// mode becomes Plain. t.Mode is then the one to trust, not the Mode passed in.
func Open(in, out *os.File, m Mode) *Term {
	t := &Term{In: in, Out: out, Mode: m, in: noFd, out: noFd}
	if in != nil {
		t.in = in.Fd()
	}
	if out != nil {
		t.out = out.Fd()
	}
	if s, err := getState(t.in, t.out); err == nil {
		t.saved, t.have = s, true
		t.tty = in != nil && inputOf(&s)
	}
	if t.Mode.Rung == Rich && t.have {
		v := vt(t.saved)
		if v != t.saved && setState(t.in, t.out, &v) != nil {
			t.Mode.Rung, t.Mode.Color, t.Mode.Basic, t.Mode.Rows, t.Mode.Why = Plain, false, true, false, "no VT console"
		}
	}
	return t
}

// Std is Open on the program's own input and output, in the mode Detect finds for them: a is the program's own variables,
// plain its --plain flag. A --no-input is set after it, before anything is asked: t.Mode.NoInput = true.
func Std(a App, plain bool) *Term {
	return Open(os.Stdin, os.Stdout, Detect(a, plain, os.Stdin, os.Stdout))
}

// Size is the terminal's columns and rows (out's, else in's).
func (t *Term) Size() (cols, rows int, err error) {
	if t.Out != nil {
		if c, r, err := size(t.out); err == nil {
			return c, r, nil
		}
	}
	if t.In != nil {
		return size(t.in)
	}
	return 0, 0, ErrNotTerminal
}

// NoEcho turns the echo off (a secret typed unseen), the line discipline otherwise as it was.
func (t *Term) NoEcho() error { return t.apply(quiet) }

// Raw puts the terminal in raw mode: every byte as typed, no echo, keys that sent signals (Ctrl-C, Ctrl-Z) read as
// keys (the program calls Exit or Suspend itself), no output processing (a line ends "\r\n").
func (t *Term) Raw() error { return t.apply(rawMode) }

// Cooked puts the line discipline back as it was, keeping the modes sent.
func (t *Term) Cooked() error { return t.apply(cooked) }

// stopping is held while the process is stopped with no terminal changed (the stopper's), and while one is changed: the
// settings are not changed between a stop's beginning and its fg.
var stopping sync.Mutex

func (t *Term) apply(l level) error {
	stopping.Lock()
	defer stopping.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.tty {
		return ErrNotTerminal
	}
	if t.ended {
		return ErrEnded // put back for good: what ends meanwhile (a prompt, a host) does not change it again
	}
	if t.resumes%2 != 0 { // the terminal is the shell's now: with the fg
		t.next = l
		return nil
	}
	s := t.stateOf(l)
	if err := setState(t.in, t.out, &s); err != nil {
		return err
	}
	t.level = l
	t.epoch++ // the program's own change: a Suspend under way does not apply its older one
	if t.changedLocked() {
		t.guardLocked()
	} else {
		t.unguardLocked() // back as it was: the signals' own way again
	}
	return nil
}

// stateOf is the settings for l. It and what it calls are asked where a mode begins and where one ends: a system's settings are copied,
// so written into each caller they make a program some KB bigger (ui's TestSize).
//
//go:noinline
func (t *Term) stateOf(l level) state {
	s := t.saved
	if t.Mode.Rung == Rich {
		s = vt(s)
	}
	switch l {
	case quiet:
		return noEcho(s)
	case rawMode:
		return raw(s)
	}
	return s
}

// Enable turns modes on (Rich only: Plain writes no escape byte, and Kitty only where the probe found it). It says
// which it turned on.
func (t *Term) Enable(m Features) Features {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Mode.Rung != Rich || t.Out == nil || !t.Mode.Terminal {
		return 0
	}
	if !t.caps.Kitty {
		m &^= Kitty
	}
	if t.ended {
		return 0 // the terminal was put back for good
	}
	if t.resumes%2 != 0 { // the terminal is the shell's now: with the fg
		m &^= t.later
		t.later |= m
		return m
	}
	m &^= t.sent
	var b [64]byte
	w := b[:0]
	for i := range modeOn {
		if m&(1<<i) != 0 {
			w = append(w, modeOn[i]...)
		}
	}
	if len(w) > 0 {
		t.Out.Write(w)
		t.sent |= m
		t.guardLocked()
	}
	return m
}

// Disable turns modes off (those this program turned on), in reverse; the guard stops when nothing is changed
// any more.
func (t *Term) Disable(m Features) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.resumes%2 != 0 {
		t.later &^= m
	}
	m &= t.sent
	if m == 0 || t.Out == nil {
		return
	}
	var b [64]byte
	w := b[:0]
	for i := len(modeOff) - 1; i >= 0; i-- {
		if m&(1<<i) != 0 {
			w = append(w, modeOff[i]...)
		}
	}
	if !t.ended {
		t.Out.Write(w)
	}
	t.sent &^= m
	if !t.changedLocked() {
		t.unguardLocked()
	}
}

// Write writes b to Out whole, under the terminal's lock: the guard's way back never lands inside it. Once a signal
// put the terminal back (the process is ending) it writes nothing: a frame drawn then would hide the cursor again.
func (t *Term) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended || t.Out == nil {
		return len(b), nil
	}
	t.wrote = true
	return t.Out.Write(b)
}

// WriteIn is Write for output drawn in place for the positions of Resumes' count resumes: dropped (false) while a
// stop is under way (the count odd) and once one began since (the shell wrote below it meanwhile: the positions it
// was drawn for are gone), so a frame never lands during a stop nor after its fg. rows is how many rows of the drawing,
// each at most wide columns, there are from the cursor's to its last once b is written (0: none stays): a signal, a stop
// or a Restore leaves the cursor past them, so that what is written next does not land in the drawing. Where the window
// is narrower than wide by then, the terminal may have rewrapped them into more: they are erased instead. A Restore
// counts as a stop and its fg: the drawing stays where it is, and what comes after is drawn anew.
func (t *Term) WriteIn(b []byte, resumes, rows, wide int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.resumes != resumes || resumes%2 != 0 {
		return false
	}
	if t.ended || t.Out == nil {
		return true
	}
	t.wrote, t.below, t.wide = true, rows, wide
	t.Out.Write(b)
	return true
}

// Caps is what the probe learned, if the program sent it (Probe); the zero Caps (but TrueColor from the
// environment) when it did not. It never sends the probe.
func (t *Term) Caps() Caps {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps
}

// Resumes counts the program's stops twice: once as a stop begins (odd while it is under way) and once as the
// program comes back (fg). The shell wrote meanwhile: what the program drew in place is gone from where it was,
// and is drawn anew below, once the count is even again.
func (t *Term) Resumes() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.resumes
}

// Restore turns off the modes this program turned on (in reverse), drains the probe's late replies, and puts the
// terminal's settings back as they were at Open. It may be called any number of times, from any goroutine. Call it
// once the program's own reader of In has stopped: a reader still blocked there may take what the drain waits for. The
// drain is for an answer that may still come: within a second of a probe that got none, or after mouse or focus reports on a
// terminal that does answer; it takes 100 ms at most, and what was typed meanwhile is kept for Read.
func (t *Term) Restore() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.restoreLocked()
}

func (t *Term) restoreLocked() error {
	if t.below > 0 && t.resumes%2 == 0 {
		t.resumes += 2 // what was drawn in place is left behind
	}
	t.leaveLocked(true)
	err := t.undoLocked(true)
	t.unguardLocked()
	t.epoch++
	return err
}

// Exit puts the terminal back and ends the process with code (os.Exit runs no deferred Restore).
func (t *Term) Exit(code int) {
	t.mu.Lock()
	t.restoreLocked()
	t.ended = true // a board still drawing meanwhile writes nothing more
	t.mu.Unlock()
	os.Exit(code)
}

// leaveLocked moves the cursor off what is drawn in place: to a new line below it, or (line false: the shell begins
// its own) to its last row. It says whether it began a line.
func (t *Term) leaveLocked(line bool) bool {
	n := t.below
	t.below = 0
	if n <= 0 || t.ended || t.Out == nil {
		return false
	}
	var b [48]byte
	w := append(b[:0], "\x1b[m\r"...)
	if c, _, err := t.Size(); err == nil && c < t.wide {
		t.Out.Write(append(w, "\x1b[K\x1b[C\x1b[J\r"...)) // draw's eraseDown
		return true
	}
	if n > 1 {
		w = append(w, "\x1b["...)
		w = strconv.AppendInt(w, int64(n-1), 10)
		w = append(w, 'B')
	}
	if line {
		w = append(w, '\n')
	}
	t.Out.Write(w)
	return line
}

// undoLocked: the modes off, the drain (when asked: not while another goroutine may be reading, as on a stop),
// the settings as they were. The Term stays usable (apply and Enable again).
func (t *Term) undoLocked(drain bool) error {
	// Reports a terminal sends on its own (focus: Ghostty reports it as the mode is turned on; mouse motion) may be
	// in flight when the modes go off: left in the input, they would reach the shell as typed text (and a BSD
	// kernel marks the settings PENDIN). They are drained: DA1 after the modes off, what comes before its reply read,
	// the reports dropped and the keys kept for Read.
	reports := t.sent&(Focus|Mouse) != 0
	drain = drain && (t.owed > 0 || reports)
	if (t.sent != 0 || t.wrote) && t.Out != nil {
		var b [96]byte
		w := b[:0]
		if t.wrote { // a frame cut by a signal between its writes: no colour, no synchronized update left on
			if t.caps.Sync {
				w = append(w, "\x1b[?2026l"...)
			}
			w = append(w, "\x1b[m"...)
			t.wrote = false
		}
		for i := len(modeOff) - 1; i >= 0; i-- {
			if t.sent&(1<<i) != 0 {
				w = append(w, modeOff[i]...)
			}
		}
		t.Out.Write(w)
		t.sent = 0
	}
	if drain {
		t.drainLocked(reports)
	}
	if !t.have {
		return nil
	}
	t.level = cooked
	s := t.stateOf(cooked) // as saved (on Windows a Rich output's VT processing kept)
	return setState(t.in, t.out, &s)
}

// redoLocked applies this program's settings and modes again (after SIGCONT).
func (t *Term) redoLocked(l level, m Features) {
	if t.tty { // the modes are the output's: applied again also where the input is a pipe
		s := t.stateOf(l)
		if setState(t.in, t.out, &s) == nil {
			t.level = l
		}
	}
	if m &^= t.sent; m != 0 && t.Out != nil { // not a mode the program enabled while it was stopping
		var b [64]byte
		w := b[:0]
		for i := range modeOn {
			if m&(1<<i) != 0 {
				w = append(w, modeOn[i]...)
			}
		}
		t.Out.Write(w)
		t.sent |= m
	}
}

// changed says whether anything is changed now.
func (t *Term) changedLocked() bool { return t.level != cooked || t.sent != 0 || t.owed > 0 }

// guardLocked starts the signal guard if it is not running.
func (t *Term) guardLocked() {
	if t.guard != nil || !t.changedLocked() {
		return
	}
	t.guard, t.stop = make(chan os.Signal, 4), make(chan struct{})
	for _, s := range guarded {
		// not a signal ignored when the program started (nohup's SIGHUP, a job's SIGINT without job control): the
		// program was meant to live through it
		if !signal.Ignored(s) {
			signal.Notify(t.guard, s)
		}
	}
	watchStop(t)
	go t.watch(t.guard, t.stop)
}

// unguardLocked stops it: the signals go back to their default (or to what the program set after).
func (t *Term) unguardLocked() {
	if t.guard == nil {
		return
	}
	signal.Stop(t.guard)
	unwatchStop(t)
	close(t.stop)
	t.guard, t.stop = nil, nil
}

func (t *Term) watch(sig chan os.Signal, stop chan struct{}) {
	var s os.Signal
	select {
	case s = <-sig:
	case <-stop:
		select {
		case s = <-sig: // it came before the guard went off: the process was to end, as it does without a guard
		default:
			return
		}
	}
	t.mu.Lock()
	ours := t.guard == sig
	fresh := t.leaveLocked(true)
	t.undoLocked(true) // as it is if the program put it back meanwhile
	t.ended = true
	if ours && !fresh && t.Out != nil {
		t.Out.Write([]byte("\n")) // the line the prompt or the screen was on ends
	}
	t.unguardLocked()
	t.mu.Unlock()
	exit := t.OnSignal
	if exit == nil {
		exit = os.Exit
	}
	exit(128 + signum(s))
}

// Suspend is Ctrl-Z read as a key (raw mode reads it so; the program calls this): as the terminal's own Ctrl-Z
// would, the terminal is put back, the job stopped (a script that ran the program too), and when it is continued
// (fg) this program's settings and modes applied again. Where the process cannot stop (Windows; nothing to continue
// it; SIGTSTP ignored at the start) it goes on at once.
func (t *Term) Suspend() {
	if !stopKey(t) {
		t.suspend()
	}
}

// suspend puts the terminal back, stops the process and applies the program's settings again when it continues.
func (t *Term) suspend() {
	t.mu.Lock()
	e := t.epoch
	t.next, t.later = t.level, t.sent
	// no drain: the program's own reader may be blocked on In (a report in flight then reaches the shell)
	t.leaveLocked(false)
	t.undoLocked(false)
	t.resumes++ // odd from here until fg: output drawn in place meanwhile is dropped (WriteIn)
	t.mu.Unlock()
	stopProcess(true)
	t.mu.Lock()
	t.resumes++ // even again: a new count, so what was laid out before the stop is never drawn after it
	// not if the program put back the terminal meanwhile (Restore on its way out)
	if t.epoch == e && !t.ended {
		t.redoLocked(t.next, t.later)
		if t.changedLocked() {
			t.guardLocked() // a change made meanwhile, the program's first
		} else {
			t.unguardLocked()
		}
	}
	t.mu.Unlock()
}

// stopProcess stops the process (a test's seam).
var stopProcess = stopSelf
