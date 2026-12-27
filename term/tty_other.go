//go:build !darwin && !windows && !(linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"errors"
	"time"
)

// This system's terminal settings are not reached from the standard library here: nothing is a terminal to this
// package (every program runs plain), and NoEcho and Raw refuse (errors.ErrUnsupported). A secret is then read only
// from a pipe (the caller refuses a terminal: what is typed would show).

type state struct{}

func isTerminal(uintptr) bool                  { return false }
func getState(uintptr, uintptr) (state, error) { return state{}, errors.ErrUnsupported }
func setState(uintptr, uintptr, *state) error  { return errors.ErrUnsupported }
func noEcho(s state) state                     { return s }
func raw(s state) state                        { return s }
func polled(s state) state                     { return s }
func vt(s state) state                         { return s }
func size(uintptr) (int, int, error)           { return 0, 0, errors.ErrUnsupported }
func read(uintptr, []byte) (int, error)        { return 0, errors.ErrUnsupported }

// reorders: a Unix terminal keeps positioned writes in order (a hop that does not: the app's Term variable "rows").
const reorders = false

// Supported: this system's terminal settings are reached (raw mode, the echo, the size).
const Supported = false

func inputOf(*state) bool { return false }

const probeReads = false

func readable(uintptr, time.Duration) (ready, ok bool) { return false, false }

func fgGroup(uintptr) int { return 0 }
