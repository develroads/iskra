package term

// The Windows console's modes, as plain functions over the two handles' mode words: tty_windows.go
// calls them with kernel32's GetConsoleMode and SetConsoleMode, console_test.go with a fake console on every system. A file without a build tag
// so the tests run on the Mac and Linux too; nothing here is linked into a binary that does not call it.
//
// Raw mode is the input without echo, line editing or Ctrl-C processing and with VT input (keys as the sequences a
// Unix terminal sends); the output takes VT sequences once ENABLE_VIRTUAL_TERMINAL_PROCESSING is on. A console that
// refuses it (before Windows 10 1703) runs plain (Open).

const (
	conProcessedInput = 0x1   // ENABLE_PROCESSED_INPUT: Ctrl-C handled by the system
	conLineInput      = 0x2   // ENABLE_LINE_INPUT
	conEchoInput      = 0x4   // ENABLE_ECHO_INPUT
	conVTInput        = 0x200 // ENABLE_VIRTUAL_TERMINAL_INPUT
	conVTProcessing   = 0x4   // ENABLE_VIRTUAL_TERMINAL_PROCESSING (an output mode)
)

// console is the input's and the output's modes, each read where it is a console (stdin piped and stdout a console:
// the output's alone, so a Rich program's VT processing is still turned on).
type console struct {
	in, out       uint32
	hasIn, hasOut bool
}

// conGet reads a handle's mode (GetConsoleMode); conSet sets it (SetConsoleMode). An error: no console there, or
// the console refused the mode. (The mode is returned, not written through a pointer: a pointer handed to a function
// value escapes, and the state with it.)
type (
	conGet func(h uintptr) (uint32, error)
	conSet func(h uintptr, m uint32) error
)

// consoleState reads in's and out's modes, each where it is a console; an error only when neither is one.
func consoleState(in, out uintptr, get conGet) (console, error) {
	var s console
	err := error(ErrNotTerminal)
	if in != noFd {
		s.in, err = get(in)
		s.hasIn = err == nil
	}
	if out != noFd {
		var e error
		s.out, e = get(out)
		s.hasOut = e == nil
	}
	if !s.hasIn && !s.hasOut {
		return console{}, err
	}
	return s, nil
}

// consoleApply sets the modes of s on the handles that are consoles: the input's first, then the output's, both
// tried; the first error is the answer.
func consoleApply(in, out uintptr, s *console, set conSet) error {
	var err error
	if s.hasIn {
		err = set(in, s.in)
	}
	if s.hasOut {
		if e := set(out, s.out); err == nil {
			err = e
		}
	}
	return err
}

func consoleNoEcho(s console) console {
	s.in &^= conEchoInput
	return s
}

func consoleRaw(s console) console {
	s.in &^= conEchoInput | conLineInput | conProcessedInput
	s.in |= conVTInput
	return consoleVT(s)
}

func consoleVT(s console) console {
	if s.hasOut {
		s.out |= conVTProcessing
	}
	return s
}

func consoleEchoes(s *console) bool { return s.in&conEchoInput != 0 }
