package main

import (
	"os"
	"syscall"
	"unsafe"
)

const (
	cols = 120
	rows = 40
)

// openPty is a pseudo-terminal of cols by rows, by the standard library alone.
func openPty() (master, slave *os.File, err error) {
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	var name [128]byte
	size := [4]uint16{rows, cols}
	for _, c := range []struct {
		req uintptr
		p   unsafe.Pointer
	}{{syscall.TIOCPTYGRANT, nil}, {syscall.TIOCPTYUNLK, nil}, {syscall.TIOCPTYGNAME, unsafe.Pointer(&name)}} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), c.req, uintptr(c.p)); e != 0 {
			syscall.Close(fd)
			return nil, nil, e
		}
	}
	n := 0
	for name[n] != 0 {
		n++
	}
	slave, err = os.OpenFile(string(name[:n]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		syscall.Close(fd)
		return nil, nil, err
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, slave.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&size))); e != 0 {
		return nil, nil, e
	}
	return os.NewFile(uintptr(fd), "ptmx"), slave, nil
}

// usage is what the kernel counted for a process: proc_pid_rusage(2), RUSAGE_INFO_V4.
type usage struct {
	User, Sys    float64 // milliseconds
	Instructions float64 // millions
	Wakeups      float64
	Peak         float64 // MiB, the most the process had of its own (phys_footprint)
}

func usageOf(pid int) (usage, error) {
	var b [64]uint64
	const pidRusage, v4 = 9, 4
	if _, _, e := syscall.Syscall6(syscall.SYS_PROC_INFO, pidRusage, uintptr(pid), v4, 0, uintptr(unsafe.Pointer(&b)), 0); e != 0 {
		return usage{}, e
	}
	v := b[2:]                   // after the uuid
	const tick = 125.0 / 3 / 1e6 // ms a unit of mach time, on Apple silicon
	return usage{User: float64(v[0]) * tick, Sys: float64(v[1]) * tick, Wakeups: float64(v[2] + v[3]),
		Peak: float64(v[28]) / (1 << 20), Instructions: float64(v[29]) / 1e6}, nil
}

func (u usage) sub(o usage) usage {
	return usage{u.User - o.User, u.Sys - o.Sys, u.Instructions - o.Instructions, u.Wakeups - o.Wakeups, u.Peak}
}
