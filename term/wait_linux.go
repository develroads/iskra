//go:build linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x)

package term

import (
	"syscall"
	"time"
)

// readable waits up to d for fd to have input (select(2)): ready, or not by then (ok), or an error (!ok). A
// signal's interrupt (Go's own preemption, SIGURG, comes often) waits again for the time left.
func readable(fd uintptr, d time.Duration) (ready, ok bool) {
	ready, _, ok = readable2(fd, fd, d)
	return ready, ok
}

// readable2 is readable of two descriptors at once; d below 0 waits without end.
func readable2(a, b uintptr, d time.Duration) (ra, rb, ok bool) {
	end := time.Now().Add(d)
	for {
		var s syscall.FdSet
		if !fdSet(&s, a) || !fdSet(&s, b) {
			return false, false, false
		}
		var tv *syscall.Timeval
		if d >= 0 {
			v := syscall.NsecToTimeval(int64(d))
			tv = &v
		}
		n, err := syscall.Select(int(max(a, b))+1, &s, nil, nil, tv)
		if err == nil {
			return n > 0 && fdIsSet(&s, a), n > 0 && fdIsSet(&s, b), true
		}
		if err != syscall.EINTR {
			return false, false, false
		}
		if d >= 0 {
			if d = time.Until(end); d <= 0 {
				return false, false, true
			}
		}
	}
}
