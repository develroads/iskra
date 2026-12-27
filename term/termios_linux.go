//go:build linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x)

package term

// termios is the kernel's struct termios as TCGETS and TCSETS read and write it (19 control characters, no speeds:
// syscall's Termios is glibc's, larger). TCGETS and TCSETS are 0x5401 and 0x5402 on these architectures (powerpc,
// mips and sparc number them otherwise and build tty_other.go).
type termios struct {
	Iflag, Oflag, Cflag, Lflag uint32
	Line                       uint8
	Cc                         [19]uint8
}

const ioctlGet, ioctlSet = 0x5401, 0x5402
