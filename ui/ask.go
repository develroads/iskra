package ui

import (
	"context"
	"errors"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/winch"
	"github.com/develroads/iskra/term"
)

// Prompt is a widget that asks something, and can ask it without drawing too.
type Prompt interface {
	Widget
	// Line asks the same line by line (term's Confirm, Select, Line, Secret), for a terminal that is not drawn on: a
	// screen reader, --plain. Where nobody can answer it is a *term.NoInputError that names the flag to give.
	Line(t *term.Term) error
}

// ErrInterrupted: Ctrl-C at a question (a program ends with 130).
const ErrInterrupted term.Error = "interrupted"

// ErrGivenUp: the question was left without an answer (Esc).
const ErrGivenUp term.Error = "cancelled"

// CanAsk says whether a widget can be asked in place on t: the rich rung, input and output both terminals.
func CanAsk(t *term.Term) bool { return term.CanWait() && !t.Mode.NoInput && CanFull(t) }

// Ask asks p below the program's output and returns once it is answered (nil) or not (ErrGivenUp, ErrInterrupted,
// term.ErrCancelled when the input ended): its last frame stays above what follows. It takes as many rows as p wants, at
// most two in five of the window (or the least p can do with). Where it cannot draw it asks line by line.
//
// Everything of p runs on the caller's goroutine. Keys typed past the answer are kept for the next question. For more
// than one question, or work shown while it runs, there is Inline.
func Ask(t *term.Term, p Prompt) error {
	h := NewInline(t)
	defer h.Close()
	return h.Ask(p)
}

// Inline is the host of widgets in place, below a command's output: one question after another (Ask), each answered one
// left above the next as its last frame had it, and widgets that show work while it runs (While). One region serves them
// all. Between two of them the terminal is the program's: its lines go through as always and Ctrl-C ends it; only what
// is typed meanwhile is not echoed, and kept for the next question.
//
// Ask, While and Close belong to one goroutine. Do and Print may be called from any, also from the widget's own Event. A
// program that leaves by os.Exit calls Close (or its Term's Restore, or leaves by Term.Exit) before it: until then nothing
// typed is echoed.
type Inline struct {
	t    *term.Term
	id   uint64       // the goroutine that shows w, for turn
	r    *draw.Region // nil: nothing is drawn, questions are asked line by line
	turn turn
	w    Widget
	work *work
	look Look
	f    Frame
	next int64

	wmu   sync.Mutex // over wake, for its end
	wake  *term.Waker
	ready bool // the terminal probed, the look chosen

	resized chan os.Signal // while w is shown

	low   atomic.Bool  // the cursor stands at a caret below the first row
	quiet atomic.Int64 // no frame before it: the window is on its way to another size

	inFrame bool
	dec     term.Decoder
	in      [512]byte
	have    int

	shown atomic.Bool // a widget is
	kept  [512]byte   // what was typed while work was shown and nobody took: the next question's
	nkept int
	paste int  // where in kept the paste begins that is on its way, -1: none
	full  bool // no more is kept
}

// ErrShown: a second widget asked for while one is shown (from its work, or its own Event).
const ErrShown term.Error = "a widget is shown already"

// NewInline is a host on t. It writes nothing and changes nothing before its first widget. Where nothing can be drawn
// (CanAsk) Ask asks line by line and While only runs the work.
func NewInline(t *term.Term) *Inline {
	h := &Inline{t: t}
	if CanAsk(t) {
		h.r = draw.NewRegion(t)
	}
	return h
}

// Drawn says whether widgets are drawn: false where a program had better say with Print what a widget would show.
func (h *Inline) Drawn() bool { return h.r != nil }

// Close puts the terminal back. The host may be used again after it. While a widget is shown (from its work, say) it does
// nothing: the host is still in use.
func (h *Inline) Close() {
	if h.shown.Load() {
		return
	}
	h.wmu.Lock()
	w := h.wake
	h.wake = nil
	h.wmu.Unlock()
	if w == nil {
		return
	}
	w.Close()
	h.t.Cooked()
}

func (h *Inline) kick() {
	h.wmu.Lock()
	if h.wake != nil {
		h.wake.Wake()
	}
	h.wmu.Unlock()
}

// Do changes what a widget shows from any goroutine: f runs while no frame is drawn and no key handled, then a frame
// comes. The widget's own Draw and Event may call it (a Check that shows something elsewhere): f then runs at once. f does
// not call Do again, which would wait for f, nor wait for the host.
func (h *Inline) Do(f func()) {
	h.turn.do(f)
	h.kick()
}

// Print writes text above the widget there is, or as the program's next lines where there is none: they scroll as any
// output. It is sanitized: a control byte is '?', an escape sequence left out. Not from a widget's Draw.
func (h *Inline) Print(text []byte) {
	if h.r != nil {
		h.r.Print(text)
		return
	}
	b := term.AppendSafe(nil, text, term.Tab|term.Newline|term.Strip)
	if len(b) == 0 || b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	h.t.Write(b)
}

// Ask is the function Ask, on this host.
func (h *Inline) Ask(p Prompt) error {
	if o, ok := p.(Opener); ok {
		if done, err := o.Open(); done {
			return err
		}
	}
	if !h.open() {
		return p.Line(h.t)
	}
	return h.show(p, nil)
}

// ErrNoReturn: a While's work ended its goroutine (runtime.Goexit) instead of returning.
const ErrNoReturn term.Error = "the work did not return"

// work is a While's, on its way.
type work struct {
	stop context.CancelFunc
	err  error
	done chan struct{}
}

func (k *work) over() bool {
	select {
	case <-k.done:
		return true
	default:
		return false
	}
}

// with is out, how the widget ended, and what the work, over by now, made of it.
func (k *work) with(out error) error {
	if k.err == context.Canceled {
		return out
	}
	if out == nil {
		return k.err
	}
	return errors.Join(out, k.err)
}

// While shows w while f runs on a goroutine of its own, and returns once f has: f's error, w's last frame left above
// what follows. f changes w with Do and writes lines above it with Print.
//
// The keys are w's; those it has no use for (Ignored; but not Esc) are the next question's. Where w ends first (its answer;
// Esc; Ctrl-C) ctx is cancelled and f is waited for. What is returned is then as Ask returns it, joined with f's own error
// (errors.Is finds both), unless that is no more than context.Canceled. A second Ctrl-C does not wait: f is then left
// running, for a program that ends.
//
// Where nothing is drawn f only runs, ctx never cancelled: Ctrl-C is the terminal's own there, and ends the program, or
// reaches it as SIGINT where it takes it (signal.Notify).
func (h *Inline) While(w Widget, f func(ctx context.Context) error) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if !h.open() {
		return f(ctx)
	}
	if h.shown.Load() {
		return ErrShown
	}
	k := &work{stop: stop, done: make(chan struct{}), err: ErrNoReturn}
	go func() {
		defer func() {
			if v := recover(); v != nil { // the terminal is put back before the runtime prints it
				h.r.Stop(true)
				h.t.Restore()
				panic(v)
			}
			close(k.done)
			h.kick()
		}()
		k.err = f(ctx) // (left by runtime.Goexit, it stays ErrNoReturn)
	}()
	return h.show(w, k)
}

// open makes ready for a widget; false: it cannot be drawn.
func (h *Inline) open() bool {
	if h.r == nil {
		return false
	}
	if h.wake != nil {
		return h.t.Raw() == nil
	}
	w, err := term.NewWaker()
	if err != nil {
		return false
	}
	if !h.ready {
		h.look, h.ready = lookOf(h.t), true
	}
	if h.t.Raw() != nil {
		w.Close()
		return false
	}
	h.wmu.Lock()
	h.wake = w
	h.wmu.Unlock()
	return true
}

// show runs w to its end, or k's.
func (h *Inline) show(w Widget, k *work) error {
	if !h.shown.CompareAndSwap(false, true) {
		return ErrShown
	}
	h.w, h.work, h.id = w, k, h.turn.goid()
	h.nkept, h.paste, h.full = 0, -1, false
	h.t.Enable(term.Paste)
	h.r.Start()
	quit, ended := make(chan struct{}), make(chan struct{})
	cont, resized := watchCont(), winch.Notify()
	h.resized = resized
	go func() {
		defer close(ended)
		for {
			select {
			case <-resized:
				winch.Took()
				if h.low.Load() {
					h.quiet.Store(Now() + int64(quietWait))
				}
			case <-cont:
			case <-quit:
				return
			}
			h.kick()
		}
	}()
	defer func() { // also a panic's way out: the terminal is put back before the runtime prints it
		if h.inFrame {
			h.inFrame = false
			h.r.Abort()
		} else {
			h.r.Stop(true)
		}
		close(quit)
		<-ended
		stopCont(cont)
		winch.Stop(resized)
		h.t.Unread(h.in[:h.have]) // a sequence's first bytes, as the work ended
		clear(h.in[:h.have])
		h.have = 0
		if h.t.Unread(h.kept[:h.nkept]); h.paste >= 0 { // its start is read again
			h.dec.Reset()
		}
		clear(h.kept[:h.nkept])
		h.t.Disable(term.Paste)
		h.t.NoEcho()
		h.w, h.work = nil, nil
		h.shown.Store(false)
	}()
	return h.run()
}

const never = math.MaxInt64

// run draws and reads until the widget or the work ends.
func (h *Inline) run() error {
	w := h.wake
	var out error // the widget ended so, and its work is waited for
	ended := false
	var at, last int64 // when the next frame is due, and when the last was drawn
	var esc int64      // when an escape sequence cut short is given up
	for {
		if h.work != nil && h.work.over() {
			err := h.work.err
			if ended {
				err = h.work.with(out)
			}
			h.closing(err)
			return err
		}
		now := Now()
		if at <= now && now < h.quiet.Load() {
			at = h.quiet.Load()
		} else if at <= now {
			stops := h.t.Resumes()
			h.frame()
			last, at = now, never
			if h.next != never {
				at = max(h.next, last+frameNS) // what moves is drawn at most 60 times a second
			}
			// a stop under way, or one that came and went meanwhile: the frame was dropped, drawn again after the fg
			if n := h.t.Resumes(); n%2 != 0 || n != stops {
				at = now + 20e6
			}
		}
		due := at
		if h.have > 0 {
			due = min(due, esc)
		}
		d := time.Duration(-1)
		if due != never {
			d = time.Duration(max(due-Now(), 0))
		}
		input, woken, err := h.t.Wait(w, d)
		switch {
		case err != nil:
			return h.deaf(err, ended)
		case input:
			n, err := h.t.Read(h.in[h.have:])
			if n <= 0 && err != nil { // its end
				return h.deaf(term.ErrCancelled, ended)
			}
			if n <= 0 { // a part of the terminal's answer
				continue
			}
			h.have += n
		case woken:
			at = min(at, max(Now(), last+frameNS))
			continue
		case h.have == 0 || Now() < esc:
			continue
		}
		end, err := h.events(!input, ended)
		if end {
			if h.work == nil || ended {
				h.closing(err)
				return err
			}
			ended, out = true, err
			h.work.stop()
		}
		at = 0
		if h.have == 1 && h.in[0] == 0x1b { // (a lone byte may be half a letter)
			esc = Now() + int64(escWait)
		} else {
			esc = Now() + int64(seqWait)
		}
	}
}

const (
	// quietWait is how long the window keeps its size before a question with a caret is drawn again. Each frame at a width the
	// terminal rewrapped for may leave a piece of the last one above it (draw.Region): so a window dragged leaves one, and not one
	// for each size on the way. What is erased is no more than without the wait: only when it is, is another. tmux tells two sizes
	// 250 ms apart.
	quietWait = 300 * time.Millisecond
	// escWait is how long what follows an escape byte is waited for before it is the Escape key.
	escWait = 25 * time.Millisecond
	// seqWait is how long the rest of a longer sequence is: no key's, and a slow link may cut it anywhere.
	seqWait = 500 * time.Millisecond
)

// deaf ends what no key can reach any more: the widget is told as by Ctrl-C, so that it wipes what it must and its last frame
// says so; the work is told too, and waited for.
func (h *Inline) deaf(err error, ended bool) error {
	if !ended {
		h.turn.give(h.id, h.w, term.Event{Kind: term.KindKey, Key: 'c', Mod: term.ModCtrl})
	}
	if h.work != nil {
		h.work.stop()
		<-h.work.done
		err = h.work.with(err)
	}
	h.closing(err)
	return err
}

// closing draws the last frame, a While's widget told first how it ended.
func (h *Inline) closing(err error) {
	if w, ok := h.w.(interface{ over(err error) }); ok && h.work != nil {
		h.turn.take(h.id)
		w.over(err)
		h.turn.drop()
	}
	h.last()
}

// last draws the frame that stays, with nothing on its way: again where a stop came in its way.
func (h *Inline) last() {
	was := h.look.Motion
	h.look.Motion = false
	defer func() { h.look.Motion = was }()
	for range 50 {
		stops := h.t.Resumes()
		h.frame()
		if stops%2 == 0 && h.t.Resumes() == stops {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// events gives the widget what was read; final: nothing more comes of a sequence cut short; ended: the widget has ended
// and only Ctrl-C still counts.
func (h *Inline) events(final, ended bool) (end bool, err error) {
	p := 0
	for p < h.have && !end {
		ev, k := h.dec.Decode(h.in[p:h.have], final)
		if k == 0 {
			break
		}
		if !h.t.Late(ev) {
			var used bool
			if used, end, err = h.event(ev, ended); !used && h.work != nil {
				h.keep(ev, h.in[p:p+k])
			}
		}
		p += k
	}
	if end {
		h.t.Unread(h.in[p:h.have])
		clear(h.in[:]) // a secret's bytes
		h.have = 0
		return end, err
	}
	n := copy(h.in[:], h.in[p:h.have])
	clear(h.in[n:h.have])
	if h.have = n; n == len(h.in) { // nothing could be read of a full buffer: given up
		h.have = 0
		h.dec.Reset()
	}
	return false, nil
}

// keep keeps the bytes raw of ev, a key or a part of a paste nobody took, for the next question: whole keys and whole pastes,
// as long as they fit. A lone escape byte is not kept: with what is typed after it it would be read as another key.
func (h *Inline) keep(ev term.Event, raw []byte) {
	switch {
	case h.full:
		return
	case ev.Kind == term.KindPasteStart:
		h.paste = h.nkept
	case ev.Kind == term.KindPaste || ev.Kind == term.KindPasteEnd:
		if h.paste < 0 { // its start was another's
			return
		}
	case ev.Kind != term.KindKey || ev.Type == term.Release || ev.Key == term.KeyEscape:
		return
	}
	if len(raw) > len(h.kept)-h.nkept {
		if h.full = true; h.paste >= 0 {
			clear(h.kept[h.paste:h.nkept])
			h.nkept, h.paste = h.paste, -1
		}
		return
	}
	h.nkept += copy(h.kept[h.nkept:], raw)
	if ev.Kind == term.KindPasteEnd {
		h.paste = -1
	}
}

// event is one input event. used: somebody had a use for it.
func (h *Inline) event(ev term.Event, ended bool) (used, end bool, err error) {
	if ev.Kind == term.KindKey && ev.Type != term.Release && ev.Mod&term.ModCtrl != 0 {
		switch ev.Key {
		case 'z':
			h.last() // what stays above the shell's lines is no frame between
			h.t.Suspend()
			return true, false, nil
		case 'c':
			if !ended {
				h.turn.give(h.id, h.w, ev) // so that its last frame can say so
			}
			return true, true, ErrInterrupted
		}
	}
	if ended {
		return false, false, nil
	}
	switch h.turn.give(h.id, h.w, ev) {
	case Finished:
		return true, true, nil
	case GaveUp, Quit:
		return true, true, ErrGivenUp
	case Ignored:
		return false, false, nil
	}
	return true, false, nil
}

// AskRows is how many rows Ask gives w in a window of cols by rows: what it wants, at most two in five of them, the least
// it can do with at any rate, and always less than the window. A Flow gets all it has a use for.
func AskRows(w Widget, cols, rows int) int {
	least, want := w.Height(cols)
	if u, ok := w.(interface {
		rowsIn(cols, rows, least, want int) (int, bool)
	}); ok { // it knows what to do with fewer
		if n, ok := u.rowsIn(cols, max(min(rows-1, draw.MaxRegionRows), 1), least, want); ok {
			return n
		}
	}
	return max(min(max(min(want, rows*2/5), least, 1), rows-1, draw.MaxRegionRows), 1)
}

func (h *Inline) frame() {
	h.turn.take(h.id)
	h.draw()
	h.r.End()
	h.inFrame = false
}

func (h *Inline) draw() {
	defer h.turn.drop()
	cols, rows := h.r.Room()
	n := AskRows(h.w, cols, rows)
	h.inFrame = true // Begin takes the region's lock
	s := h.r.Begin(n)
	h.next = never
	s.Clear()
	h.f = NewFrame(s, &h.look, Now())
	h.f.next = &h.next
	h.w.Draw(&h.f)
	_, y, ok := s.Cursor()
	h.low.Store(ok && y > 0)
}
