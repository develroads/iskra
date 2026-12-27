// Package winch is what draw and ui share about the window's size: a host is woken by the system's signal, and the frame that follows has to
// read the size anew. It asks the system for it only then: a call a frame is one a frame in which nothing changed can do without.
package winch

import (
	"os"
	"sync/atomic"
)

// taken counts the signals that a host took from its channel. A frame's own channel may have the same signal a moment later, and the
// frame that the host wants would be drawn at the old size.
var taken atomic.Uint32

// Took says that a host received from its channel, before the frame it draws for that.
func Took() { taken.Add(1) }

// Watcher is the drawing's: whether the size may be another since it was asked last.
type Watcher struct {
	c chan os.Signal
	n uint32
}

// Watch begins to watch.
func Watch() Watcher { return Watcher{c: Notify(), n: taken.Load()} }

// Changed says whether the size has to be read; where the system has no signal for it, always. It allocates nothing and asks the system nothing.
func (w *Watcher) Changed() bool {
	n := taken.Load()
	was := w.n
	w.n = n
	if w.c == nil {
		return true
	}
	select {
	case <-w.c:
		return true
	default:
		return n != was
	}
}

// Stop ends the watching.
func (w *Watcher) Stop() { Stop(w.c); w.c = nil }
