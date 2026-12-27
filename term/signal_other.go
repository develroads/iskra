//go:build !unix

package term

import (
	"os"
	"syscall"
)

// guarded: Ctrl-C (Windows' console sends it while input processing is on). syscall.SIGINT, a constant (os.Interrupt
// is a variable: the array would be init code).
var guarded = [...]os.Signal{syscall.SIGINT}

func signum(os.Signal) int { return 2 }

func watchStop(*Term)     {}
func unwatchStop(*Term)   {}
func stopKey(*Term) bool  { return true } // no stop here
func stopSelf(group bool) {}
