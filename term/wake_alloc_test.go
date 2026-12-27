//go:build !race && (darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x)))

package term

import (
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

// TestWaitZeroAlloc: waiting for input allocates nothing. Not under -race: its system calls' buffers go to the heap.
func TestWaitZeroAlloc(t *testing.T) {
	tm, _, _ := ptyTerm(t, rich)
	defer tm.Restore()
	w, err := NewWaker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if n := allocs.In(100, func() { w.Wake(); tm.Wait(w, -1) }); n != 0 {
		t.Errorf("%v allocs a wait", n)
	}
}
