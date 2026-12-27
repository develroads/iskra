package term

import "syscall"

// termios is the kernel's struct termios (darwin: TIOCGETA and TIOCSETA take syscall's).
type termios = syscall.Termios

const ioctlGet, ioctlSet = syscall.TIOCGETA, syscall.TIOCSETA
