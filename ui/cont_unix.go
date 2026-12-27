//go:build unix

package ui

import (
	"os"
	"os/signal"
	"syscall"
)

// watchCont is a channel told of SIGCONT (fg after a stop the program did not take as a key: SIGTSTP from outside),
// one pending at most: the full screen is drawn whole again.
func watchCont() chan os.Signal {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGCONT)
	return c
}

func stopCont(c chan os.Signal) {
	if c != nil {
		signal.Stop(c)
	}
}
