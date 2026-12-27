//go:build unix

package winch

import (
	"os"
	"os/signal"
	"syscall"
)

// Notify is a channel told of a new size (one pending at most: a burst of resizes is one redraw).
func Notify() chan os.Signal {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGWINCH)
	return c
}

// Stop ends what Notify began.
func Stop(c chan os.Signal) {
	if c != nil {
		signal.Stop(c)
	}
}
