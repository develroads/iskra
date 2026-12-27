// procs is a process browser: the toolkit's trial on a full screen. It lists what runs, read again every two
// seconds, stays on the process marked, shows what is known of it and which came and went. s sorts, / filters, x asks before it
// sends SIGTERM, ? lists the keys, q quits.
//
//	go run ./ui/testdata/procs [--demo] [--every SECONDS]
//
// --demo shows made-up processes and touches no real one.
package main

import (
	"os"
	"strconv"
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() { os.Exit(run(os.Args[1:])) }

func fail(code int, why string) int {
	os.Stderr.WriteString("procs: " + why + "\n")
	return code
}

func run(args []string) int {
	var src Source
	every := 2 * time.Second
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--demo", "-demo":
			src = NewDemo(40)
		case "--every", "-every":
			i++
			n := 0
			if i < len(args) {
				n, _ = strconv.Atoi(args[i])
			}
			if n < 1 || n > 3600 {
				return fail(2, "--every takes the seconds between two readings, 1 to 3600")
			}
			every = time.Duration(n) * time.Second
		default:
			return fail(2, "usage: procs [--demo] [--every SECONDS]")
		}
	}
	if src == nil {
		s, err := Open()
		if err != nil {
			return fail(1, err.Error())
		}
		src = s
	}
	tm := term.Std(term.App{Plain: "ISKRA_PLAIN", Term: "ISKRA_TERM"}, false)
	defer tm.Restore()
	if !ui.CanFull(tm) {
		return fail(1, "it needs a terminal that can draw")
	}
	a := New(src, every, os.Getpid())
	if err := a.Refresh(func(f func()) { f() }); err != nil {
		return fail(1, err.Error())
	}
	u := ui.Run(tm, a.Root())
	if u == nil {
		return fail(1, "the terminal does not give its full screen")
	}
	defer u.Stop()
	tm.Enable(term.Mouse)
	go func() {
		defer u.Guard()
		a.Work(u.Do)
	}()
	code := <-u.Quit()
	u.Stop()
	for _, why := range a.Close(2 * time.Second) {
		code = fail(max(code, 1), why)
	}
	return code
}
