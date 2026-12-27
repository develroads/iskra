//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"syscall"
	"unsafe"
)

// state is a terminal's settings as the kernel keeps them.
type state struct{ t termios }

func ioctl(fd uintptr, req uintptr, p unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func isTerminal(fd uintptr) bool {
	var t termios
	return ioctl(fd, ioctlGet, unsafe.Pointer(&t)) == nil
}

func getState(fd uintptr, _ uintptr) (state, error) {
	var s state
	err := ioctl(fd, ioctlGet, unsafe.Pointer(&s.t))
	return s, err
}

// setState applies s. TCSETA (darwin) and TCSETS (linux) take effect at once (TCSANOW): a prompt's echo is off
// before anything is typed, as it was with x/sys's IoctlSetTermios.
func setState(fd uintptr, _ uintptr, s *state) error {
	for {
		err := ioctl(fd, ioctlSet, unsafe.Pointer(&s.t))
		if err != syscall.EINTR {
			return err
		}
	}
}

// noEcho is s with the echo off (ECHO and ECHONL), the line discipline otherwise as it was: a typed line still ends
// at Enter, Ctrl-C still interrupts.
//
//go:noinline
func noEcho(s state) state {
	s.t.Lflag &^= syscall.ECHO | syscall.ECHONL
	return s
}

// raw is s in raw mode as cfmakeraw(3) has it (x/term's MakeRaw): bytes as typed, no echo, no signals from keys, no
// output processing; a read returns at the first byte.
//
//go:noinline
func raw(s state) state {
	t := &s.t
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR |
		syscall.ICRNL | syscall.IXON
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	t.Cflag &^= syscall.CSIZE | syscall.PARENB
	t.Cflag |= syscall.CS8
	t.Cc[syscall.VMIN], t.Cc[syscall.VTIME] = 1, 0
	return s
}

// polled is raw with a read that returns at once (VMIN 0, VTIME 0): the probe waits with select first.
func polled(s state) state {
	s = raw(s)
	s.t.Cc[syscall.VMIN], s.t.Cc[syscall.VTIME] = 0, 0
	return s
}

type winsize struct{ Row, Col, X, Y uint16 }

func size(fd uintptr) (cols, rows int, err error) {
	var w winsize
	if err = ioctl(fd, syscall.TIOCGWINSZ, unsafe.Pointer(&w)); err != nil {
		return 0, 0, err
	}
	return int(w.Col), int(w.Row), nil
}

// read is one read(2) of fd (no poller: a terminal's descriptor, blocking or polled by VTIME).
func read(fd uintptr, b []byte) (int, error) {
	for {
		n, err := syscall.Read(int(fd), b)
		if err != syscall.EINTR {
			if n < 0 {
				n = 0
			}
			return n, err
		}
	}
}

// vt is s: a Unix terminal takes VT sequences as it is.
func vt(s state) state { return s }

// reorders: a Unix terminal keeps positioned writes in order (a hop that does not: the app's Term variable "rows").
const reorders = false

// Supported: this system's terminal settings are reached (raw mode, the echo, the size).
const Supported = true

// inputOf: the state read is the input's (a Unix terminal's settings are its input's and output's at once).
func inputOf(*state) bool { return true }

// fdSet puts fd in s (its words are 32 or 64 bits by system: FD_SETSIZE 1024 over their count); false past it.
func fdSet(s *syscall.FdSet, fd uintptr) bool {
	n := uintptr(1024 / len(s.Bits))
	if fd >= 1024 {
		return false
	}
	s.Bits[fd/n] |= 1 << (fd % n)
	return true
}

func fdIsSet(s *syscall.FdSet, fd uintptr) bool {
	n := uintptr(1024 / len(s.Bits))
	return s.Bits[fd/n]&(1<<(fd%n)) != 0
}

// probeReads: replies are read here (select and read on the terminal).
var probeReads = true // a var: the test of a system without it

// fgGroup is the terminal's foreground process group (0 when unknown).
func fgGroup(fd uintptr) int {
	var pg int32
	if ioctl(fd, syscall.TIOCGPGRP, unsafe.Pointer(&pg)) != nil {
		return 0
	}
	return int(pg)
}
