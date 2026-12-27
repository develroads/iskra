package term

import (
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// The Windows console (VT terminals only): its input and output modes are the state, worked by
// console.go's functions over kernel32's GetConsoleMode and SetConsoleMode.

type state = console

// kernel32's procedures syscall does not export, found once, at the first call: a zero package variable (no init
// code), its addresses called by SyscallN (LazyProc.Call's arguments escape: a frame's size read would allocate).
var k32 struct {
	once             sync.Once
	setMode, bufInfo *syscall.LazyProc
	err              error
}

func procs() error {
	k32.once.Do(func() {
		d := syscall.NewLazyDLL("kernel32.dll")
		k32.setMode, k32.bufInfo = d.NewProc("SetConsoleMode"), d.NewProc("GetConsoleScreenBufferInfo")
		if k32.err = k32.setMode.Find(); k32.err == nil {
			k32.err = k32.bufInfo.Find()
		}
	})
	return k32.err
}

func getConsoleMode(h uintptr) (m uint32, err error) {
	err = syscall.GetConsoleMode(syscall.Handle(h), &m)
	return m, err
}

func setConsoleMode(h uintptr, mode uint32) error {
	if err := procs(); err != nil {
		return err
	}
	if r, _, e := syscall.SyscallN(k32.setMode.Addr(), h, uintptr(mode)); r == 0 {
		return e
	}
	return nil
}

func isTerminal(fd uintptr) bool {
	_, err := getConsoleMode(fd)
	return err == nil
}

func getState(in, out uintptr) (state, error) { return consoleState(in, out, getConsoleMode) }

func inputOf(s *state) bool { return s.hasIn }

func setState(in, out uintptr, s *state) error { return consoleApply(in, out, s, setConsoleMode) }

func noEcho(s state) state { return consoleNoEcho(s) }

func raw(s state) state { return consoleRaw(s) }

func polled(s state) state { return consoleRaw(s) }

func vt(s state) state { return consoleVT(s) }

// reorders: every Windows console may reorder positioned writes (ConPTY re-encodes the output: microsoft/terminal
// #19016), so a Rich mode repaints changed rows whole (Mode.Rows).
const reorders = true

type coord struct{ X, Y int16 }

type bufferInfo struct {
	Size, Cursor             coord
	Attr                     uint16
	Left, Top, Right, Bottom int16
	Max                      coord
}

func size(fd uintptr) (cols, rows int, err error) {
	if err = procs(); err != nil {
		return 0, 0, err
	}
	var b bufferInfo
	if r, _, e := syscall.SyscallN(k32.bufInfo.Addr(), fd, uintptr(unsafe.Pointer(&b))); r == 0 {
		return 0, 0, e
	}
	return int(b.Right-b.Left) + 1, int(b.Bottom-b.Top) + 1, nil
}

// read: the probe is not sent on Windows (its replies come through ReadConsoleInput's VT input, never read here), so
// nothing reads a console this way.
func read(uintptr, []byte) (int, error) { return 0, errors.ErrUnsupported }

// Supported: this system's terminal settings are reached (raw mode, the echo, the size).
const Supported = true

// probeReads: the probe is not sent on Windows (replies would come through the console's VT input, never read here,
// and land in the shell). Caps on Windows: TrueColor from WT_SESSION and COLORTERM alone.
const probeReads = false

func readable(uintptr, time.Duration) (ready, ok bool) { return false, false }
