package ui

import (
	"os"
	"syscall"
	"unsafe"
)

// openPty is a pseudo-terminal's two ends, by the standard library alone (iskra imports nothing else).
func openPty() (master, slave *os.File, err error) {
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	fail := func(e error) (*os.File, *os.File, error) { syscall.Close(fd); return nil, nil, e }
	if err := ioctl(uintptr(fd), syscall.TIOCPTYGRANT, nil); err != nil {
		return fail(err)
	}
	if err := ioctl(uintptr(fd), syscall.TIOCPTYUNLK, nil); err != nil {
		return fail(err)
	}
	var name [128]byte
	if err := ioctl(uintptr(fd), syscall.TIOCPTYGNAME, unsafe.Pointer(&name[0])); err != nil {
		return fail(err)
	}
	n := 0
	for n < len(name) && name[n] != 0 {
		n++
	}
	s, err := os.OpenFile(string(name[:n]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return fail(err)
	}
	return os.NewFile(uintptr(fd), "ptmx"), s, nil
}

func ioctl(fd uintptr, req uintptr, p unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

// pendin is the kernel's PENDIN bit in stty -g's lflag (darwin's gfmt1 form).
const pendin = 0x20000000
