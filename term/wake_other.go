//go:build !darwin && !(linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package term

import (
	"errors"
	"time"
)

const canWait = false

type pipe struct{}

func newPipe() (*Waker, error) { return nil, errors.ErrUnsupported }
func (w *pipe) wake()          {}
func (w *pipe) close()         {}

func (t *Term) wait(*Waker, time.Duration) (input, woken bool, err error) {
	return false, false, errors.ErrUnsupported
}
