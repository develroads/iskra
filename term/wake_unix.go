//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"syscall"
	"time"
)

const canWait = true

type pipe struct{ r, w int }

func newPipe() (*Waker, error) {
	var p [2]int
	syscall.ForkLock.RLock()
	err := syscall.Pipe(p[:])
	if err == nil {
		syscall.CloseOnExec(p[0])
		syscall.CloseOnExec(p[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	syscall.SetNonblock(p[0], true)
	syscall.SetNonblock(p[1], true)
	return &Waker{pipe{p[0], p[1]}}, nil
}

// wakeByte is what a wake writes: not a variable of its own, which the race detector's build puts on the heap each time.
var wakeByte = [1]byte{1}

func (w *pipe) wake() {
	for {
		if _, err := syscall.Write(w.w, wakeByte[:]); err != syscall.EINTR {
			return // written, or the pipe is full of wakes already
		}
	}
}

func (w *pipe) close() {
	syscall.Close(w.r)
	syscall.Close(w.w)
}

// wait is Wait past what the probe or Unread left.
func (t *Term) wait(w *Waker, d time.Duration) (input, woken bool, err error) {
	input, woken, ok := readable2(t.in, uintptr(w.p.r), d)
	if !ok {
		return false, false, ErrNotTerminal
	}
	if woken {
		var b [64]byte
		for {
			if k, err := syscall.Read(w.p.r, b[:]); k < len(b) && err != syscall.EINTR {
				break
			}
		}
	}
	return input, woken, nil
}
