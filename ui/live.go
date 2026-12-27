package ui

import (
	"os"
	"sync"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/winch"
	"github.com/develroads/iskra/term"
)

// Live is a Multi being drawn in place, from Start to Stop (a Work is the one for a While, below questions): a frame when the board changes (Kick) or its clock ticks (a spinner
// turns, a rate moves: every 80 ms while a line runs; no clock when none does), at most 60 frames a second (a
// frame asked sooner waits for its turn), on its own goroutine.
type Live struct {
	r       *draw.Region
	m       *Multi
	kick    chan struct{}
	resized chan os.Signal
	stop    chan bool
	done    chan struct{}
	inFrame bool       // between the region's Begin and End's return (the board's goroutine's own)
	end     func() int // the region's End (a test's panic in it)
}

const (
	frameNS = int64(time.Second / 60)
)

// Start draws m in place on t, or answers nil where nothing is drawn in place (draw.NewRegion's nil: not the rich
// rung, or t's output not a terminal). Every method of a nil *Live does nothing.
func Start(t *term.Term, m *Multi) *Live {
	r := draw.NewRegion(t)
	if r == nil {
		return nil
	}
	l := &Live{r: r, m: m, kick: make(chan struct{}, 1), stop: make(chan bool), done: make(chan struct{}),
		resized: winch.Notify()}
	l.end = r.End
	r.Start()
	m.lock()
	m.live = l
	m.unlock()
	go l.run()
	return l
}

// Kick asks for a frame (it never blocks).
func (l *Live) Kick() {
	if l == nil {
		return
	}
	select {
	case l.kick <- struct{}{}:
	default:
	}
}

// Print writes text above the board (it scrolls; the board is drawn again below it). With no live board it does
// nothing: the caller prints as it would without one.
func (l *Live) Print(text []byte) {
	if l == nil {
		return
	}
	l.r.Print(text)
}

// Stop draws the last frame and ends the region: kept, its last frame stays above what follows; else erased. The
// cursor is shown again.
func (l *Live) Stop(keep bool) {
	if l == nil {
		return
	}
	select {
	case <-l.done:
		return
	default:
	}
	l.stop <- keep
	<-l.done
	l.m.lock()
	l.m.live = nil
	l.m.unlock()
}

func (l *Live) run() {
	defer close(l.done)
	clean := false
	defer func() {
		if !clean { // a panic in a frame: the region ends (the cursor shown) before the runtime prints it
			if l.inFrame {
				l.r.Abort()
			} else {
				l.r.Stop(true)
			}
		}
	}()
	defer winch.Stop(l.resized)
	t := time.NewTimer(spinNS)
	var last int64
	for {
		select {
		case <-l.kick:
		case <-t.C:
		case <-l.resized:
			winch.Took()
		case keep := <-l.stop:
			t.Stop()
			l.m.lock()
			was := l.m.look.Motion
			l.m.look.Motion = false // what stays is no frame between
			l.m.unlock()
			l.frame(Now())
			l.m.lock()
			l.m.look.Motion = was
			l.m.unlock()
			l.r.Stop(keep)
			clean = true
			return
		}
		now := Now()
		if wait := last + frameNS - now; wait > 0 {
			time.Sleep(time.Duration(wait))
			now += wait
		}
		last = now
		l.frame(now)
		if l.animated() {
			l.m.lock()
			d := l.m.look.tick(Now())
			l.m.unlock()
			t.Reset(d)
		}
	}
}

// tick is the time from now to the spinner's next frame: each of them is drawn, once.
func tick(now int64) time.Duration { return time.Duration(spinNS - now%spinNS) }

// tick is tick, twice as often where a light runs through the words of what is under way.
func (k *Look) tick(now int64) time.Duration {
	if k.Motion && k.lit() {
		return time.Duration(spinNS/2 - now%(spinNS/2))
	}
	return tick(now)
}

func (l *Live) animated() bool {
	l.m.lock()
	defer l.m.unlock()
	return l.m.animated()
}

// frame draws the board and writes what changed.
func (l *Live) frame(now int64) {
	m := l.m
	m.lock()
	l.inFrame = true    // Begin takes the region's lock
	s := l.r.Begin(m.n) // clipped to the window as it is now
	_, rows := s.Size()
	s.Clear()
	m.Draw(s, rows, now)
	m.unlock()
	l.end()
	l.inFrame = false // only once End returned: a panic inside it still holds the region's lock
}

// the board's clock's start (set at the first Now: no work at init)
var (
	epochOnce sync.Once
	epoch     time.Time
)

// Now is the board's clock, unix nanoseconds that never step back (the wall clock at the first call, then the
// monotonic clock's time since): a frame's pacing, a step's time and a bar's rate are never thrown by a clock set
// back or forward. Every time given to a Multi comes from it.
func Now() int64 {
	epochOnce.Do(func() { epoch = time.Now() })
	return epoch.UnixNano() + int64(time.Since(epoch))
}
