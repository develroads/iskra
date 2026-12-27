//go:build !linux && !darwin

package main

import (
	"errors"
	"runtime"
)

// Open is this system's processes: none, it is not known how to read them.
func Open() (Source, error) {
	return nil, errors.New("reading the processes of " + runtime.GOOS + " is not written: try --demo")
}
