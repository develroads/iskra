package ui

import (
	"os/exec"
	"testing"
)

// TestProcs runs the process browser's own tests: ./... leaves out what is under testdata.
func TestProcs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	if out, err := exec.Command("go", "test", "-count=1", "./testdata/procs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
