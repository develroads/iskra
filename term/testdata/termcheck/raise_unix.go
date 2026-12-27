//go:build unix

package main

import (
	"os"
	"syscall"
)

// raise sends the process the signal a way names (int, term, tstp).
func raise(way string) {
	sig := map[string]syscall.Signal{"int": syscall.SIGINT, "term": syscall.SIGTERM, "tstp": syscall.SIGTSTP}[way]
	if sig != 0 {
		syscall.Kill(os.Getpid(), sig)
	}
}
