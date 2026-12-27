//go:build unix

package term

import (
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// guarded: the signals that end a process while the terminal is changed. SIGTSTP is the stopper's (below).
var guarded = [...]os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

func signum(s os.Signal) int {
	if n, ok := s.(syscall.Signal); ok {
		return int(n)
	}
	return 0
}

// stopper is SIGTSTP's one subscription for the process, taken at the first guard and never given back: once a Go
// program has asked for SIGTSTP (signal.Notify), the runtime keeps its own handler for it even after signal.Stop or
// signal.Reset, and a SIGTSTP no longer stops the process (Go 1.27.5: runtime.sigdisable leaves the handler, and
// sighandler drops a signal nobody is notified of). So the stopper stays, and stops the process itself: through the
// guarded Term's suspend while a terminal is changed, else at once. A SIGTSTP ignored at the start stays ignored.
var stopper struct {
	once    sync.Once
	ignored bool
	on      atomic.Pointer[Term]
}

func watchStop(t *Term) {
	stopper.on.Store(t)
	stopper.once.Do(func() {
		if stopper.ignored = signal.Ignored(syscall.SIGTSTP); stopper.ignored {
			return
		}
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGTSTP)
		go func() {
			for range c {
				stopping.Lock() // a change under way ends first, and none begins
				t := stopper.on.Load()
				if t == nil {
					stopProcess(false)
				}
				stopping.Unlock()
				if t != nil {
					t.suspend()
				}
			}
		}()
	})
}

func unwatchStop(t *Term) { stopper.on.CompareAndSwap(t, nil) }

// stopKey is Ctrl-Z read as a key (raw mode): as the terminal's own Ctrl-Z, SIGTSTP to the terminal's foreground
// process group (a script that ran the program stops with it), where the stopper takes it. True when sent; false
// when the program must stop itself (it leads its group, or the group is unknown). Nothing when SIGTSTP was ignored
// at the start.
func stopKey(t *Term) (sent bool) {
	watchStop(t) // the stopper, if no guard took it yet
	if stopper.ignored {
		return true
	}
	pg := fgGroup(t.in)
	if pg <= 0 || pg == syscall.Getpid() {
		return false
	}
	return syscall.Kill(-pg, syscall.SIGTSTP) == nil
}

// stopSelf stops the process as the shell's Ctrl-Z would, and returns when it is continued. It sends SIGSTOP (see
// the stopper: SIGTSTP no longer stops a Go process that asked for it); the shell sees the job stopped either way
// ("Stopped (signal)"). With group, the process's whole group (when it leads it: a job of a shell with job control;
// its children too, an ssh or a docker it ran); else the process alone (the terminal's SIGTSTP already went to the
// rest of the group). It does not stop when nothing could continue it: its parent is init, or in another session
// (a subreaper's: systemd --user, tini, Docker's init).
//
// Linux stops a process some time after kill(2) returns (another thread takes the signal; measured on a pty, the
// caller ran on and put raw mode back before the stop): so this waits for SIGCONT, which comes only after the stop,
// a second at most (a stop that never comes: a traced process).
func stopSelf(group bool) {
	pp := os.Getppid()
	if pp == 1 || sid(pp) != sid(0) {
		return
	}
	pid := os.Getpid()
	if group && syscall.Getpgrp() == pid {
		pid = 0
	}
	cont := make(chan os.Signal, 1)
	signal.Notify(cont, syscall.SIGCONT)
	defer signal.Stop(cont)
	if syscall.Kill(pid, syscall.SIGSTOP) != nil {
		return
	}
	t := time.NewTimer(time.Second)
	defer t.Stop()
	select {
	case <-cont:
	case <-t.C:
	}
}

// sid is pid's session (0: this process's); -1 when unknown.
func sid(pid int) int {
	r, _, e := syscall.RawSyscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	if e != 0 {
		return -1
	}
	return int(r)
}
