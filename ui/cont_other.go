//go:build !unix

package ui

import "os"

// watchCont: no SIGCONT here (Windows: no stop).
func watchCont() chan os.Signal { return nil }

func stopCont(chan os.Signal) {}
