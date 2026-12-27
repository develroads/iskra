package term

import "time"

// CanWait says whether Wait works on this system. On Windows' console it does not: questions are asked line by line.
func CanWait() bool { return canWait }

// Waker ends a Wait from another goroutine (a resize, work that is done).
type Waker struct{ p pipe }

// NewWaker opens one: two descriptors, until Close. It refuses (errors.ErrUnsupported) where CanWait says no.
func NewWaker() (*Waker, error) { return newPipe() }

// Wake ends the Wait there is, or the next one. It never blocks.
func (w *Waker) Wake() { w.p.wake() }

// Close frees it: no Wake after it, no Wait under way.
func (w *Waker) Close() { w.p.close() }

// Wait waits for input to Read, for w's Wake, or for d to pass (below 0: no limit), whichever comes first: one system
// call, no goroutine left reading a key that the next program is to have. input: a Read gives something at once (0 bytes where
// it is a part of a late answer to the probe), or the input's end.
func (t *Term) Wait(w *Waker, d time.Duration) (input, woken bool, err error) {
	t.mu.Lock()
	n := t.npend - t.cut
	t.mu.Unlock()
	if n > 0 {
		return true, false, nil
	}
	if t.In == nil {
		return false, false, ErrNotTerminal
	}
	return t.wait(w, d)
}
