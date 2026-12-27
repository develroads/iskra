package ui

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/develroads/iskra/term"
)

// turn is the lock a host holds over each call of its widget's. It is always taken before the screen's own lock, so what
// has the turn (Do) may ask the host anything but to end.
type turn struct {
	mu    sync.Mutex
	owner atomic.Uint64 // the goroutine (goid) that has it for the widget's Draw or Event; 0: none, or a Do
	ids   [4]struct {
		busy atomic.Bool
		b    [40]byte
	}
}

// take takes the turn for the widget's Draw or Event on the goroutine id, drop gives it back.
func (u *turn) take(id uint64) {
	u.mu.Lock()
	u.owner.Store(id)
}

func (u *turn) drop() {
	u.owner.Store(0)
	u.mu.Unlock()
}

// do runs f while nothing else has the widget. From the widget's own Draw or Event, which have it already, f runs at
// once: only a turn that is taken so costs the look at who asks.
func (u *turn) do(f func()) {
	if !u.mu.TryLock() {
		if o := u.owner.Load(); o != 0 && o == u.goid() {
			f()
			return
		}
		u.mu.Lock()
	}
	defer u.mu.Unlock()
	f()
}

// give gives ev to w. A panic in it lets the lock go, so that the host can end.
func (u *turn) give(id uint64, w Widget, ev term.Event) Result {
	u.take(id)
	defer u.drop()
	return w.Event(ev)
}

// goid is this goroutine's number, as its stack trace begins ("goroutine 7 ["): some microseconds, so a host reads its own
// once. runtime.Stack's buffer would go to the heap: it is one of the turn's.
func (u *turn) goid() (n uint64) {
	for i := 0; ; i = (i + 1) % len(u.ids) {
		s := &u.ids[i]
		if !s.busy.CompareAndSwap(false, true) {
			runtime.Gosched()
			continue
		}
		const head = len("goroutine ")
		k := runtime.Stack(s.b[:], false)
		for j := head; j < k && s.b[j] >= '0' && s.b[j] <= '9'; j++ {
			n = n*10 + uint64(s.b[j]-'0')
		}
		s.busy.Store(false)
		return n
	}
}
