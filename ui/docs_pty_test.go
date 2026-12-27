//go:build darwin || (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x))

package ui

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func init() { docsOnPty = docsAsked }

// docsAsked runs the documents' programs on a pseudo-terminal, as a reader would try them.
func docsAsked(t *testing.T, path string, bins []string) {
	type step struct{ wait, keys string }
	runs := map[string][]struct {
		steps []step
		end   string
	}{
		"../README.md": {
			{[]step{{"large", "\x1b[B\r"}}, "You chose medium"},
			{[]step{{"quit", "\x1b[B/zz"}, {"filter", "\x1b"}, {"guide.md", "q"}}, ""},
		},
		"../docs/guide.md": {
			{[]step{{"Project name", "site\r"}, {"SQLite", "\r"}, {"password", "secret\r"}}, "Created site"},
			{[]step{{"worker", "x"}, {"Stop api?", "y"}, {"api is stopped", "q"}}, ""},
			{[]step{{"nyc-2", "?"}, {"a page", "?"}, {"11 ms", "q"}}, ""},
		},
	}[path]
	if len(runs) != len(bins) {
		t.Fatalf("%d programs, %d of them tried here", len(bins), len(runs))
	}
	for i, r := range runs {
		m, s, err := openPty()
		if err != nil {
			t.Skip("no pty:", err)
		}
		ws := struct{ Row, Col, X, Y uint16 }{24, 100, 0, 0}
		ioctl(s.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
		out := collect(m)
		cmd := exec.Command(bins[i])
		cmd.Stdin, cmd.Stdout, cmd.Stderr = s, s, s
		cmd.Dir = "../docs" // a list of files that is all in view
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
		for _, e := range os.Environ() { // a terminal, whatever runs the tests
			if n, _, _ := strings.Cut(e, "="); n != "CI" && n != "TERM" && n != "ACCESSIBLE" && n != "NO_COLOR" {
				cmd.Env = append(cmd.Env, e)
			}
		}
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		t.Cleanup(func() { cmd.Process.Kill() }) // where the test gives up before it ends
		for _, p := range r.steps {
			until(t, path+": no "+p.wait, func() bool { return strings.Contains(plainText(out.String()), p.wait) })
			time.Sleep(50 * time.Millisecond)
			m.WriteString(p.keys)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s, program %d: %v: %q", path, i, err, plainText(out.String()))
			}
		case <-time.After(10 * time.Second):
			t.Errorf("%s, program %d does not end: %q", path, i, plainText(out.String()))
		}
		until(t, path+": no "+r.end, func() bool { return strings.Contains(plainText(out.String()), r.end) })
		if o := out.String(); !cursorShown(o) || !pasteOff(o) {
			t.Errorf("%s, program %d left the terminal changed", path, i)
		}
		s.Close()
		m.Close()
	}
}
