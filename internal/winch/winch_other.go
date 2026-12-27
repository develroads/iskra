//go:build !unix

package winch

import "os"

// Notify: no signal here (Windows: the console's size is read at each frame).
func Notify() chan os.Signal { return nil }

// Stop ends what Notify began: nothing.
func Stop(chan os.Signal) {}
