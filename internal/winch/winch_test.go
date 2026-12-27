//go:build unix

package winch

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/develroads/iskra/internal/allocs"
)

// TestTook: what a host took is seen once, though the watcher's own channel has not had the signal yet.
func TestTook(t *testing.T) {
	w := Watcher{c: make(chan os.Signal, 1), n: taken.Load()}
	if w.Changed() {
		t.Fatal("changed before a signal")
	}
	Took()
	if !w.Changed() || w.Changed() {
		t.Fatal("a signal that a host took is to be seen, and once")
	}
}

// TestWatcher: a frame that a host draws for a signal it took sees the new size, whichever of the two channels had the signal first; and
// one that nobody took is seen too.
func TestWatcher(t *testing.T) {
	host := Notify()
	defer Stop(host)
	w := Watch()
	if w.Changed() {
		t.Fatal("changed before a signal")
	}
	for range 200 {
		syscall.Kill(syscall.Getpid(), syscall.SIGWINCH)
		select {
		case <-host:
		case <-time.After(5 * time.Second):
			t.Fatal("no signal")
		}
		if Took(); !w.Changed() {
			t.Fatal("the host's frame is drawn at the old size")
		}
		for range 100 { // the watcher's own of the same signal may come late: once more, and no more
			if !w.Changed() {
				break
			}
		}
	}
	time.Sleep(20 * time.Millisecond)
	w.Changed()
	syscall.Kill(syscall.Getpid(), syscall.SIGWINCH) // to a host that does not listen
	for end := time.Now().Add(5 * time.Second); !w.Changed(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a signal that no host took is lost")
		}
	}
	if n := allocs.In(2000, func() { w.Changed() }); n != 0 {
		t.Errorf("%d allocations", n)
	}
	if w.Stop(); !w.Changed() {
		t.Error("without a signal the size is to be read each time")
	}
}
