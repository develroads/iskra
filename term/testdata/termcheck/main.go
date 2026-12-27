// termcheck is iskra/term on a real terminal to try by hand: the probe's answer and its time, the
// keys as decoded, the prompts, and every way out.
//
//	termcheck             the probe, then keys as events in raw mode (q ends, Ctrl-C exits 130, Ctrl-Z suspends,
//	                      p panics), then a confirm, a select and a secret prompt
//	termcheck -auto FILE [WAY]
//	                      the probe and the modes on, 300 ms in raw mode, back; one line of results to FILE
//	                      (for a run started in a terminal by a script); WAY is how it ends: return (the
//	                      default), int, term or tstp (the signal sent to itself; tstp stops it, fg continues it,
//	                      and it returns), or panic
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/develroads/iskra/term"
)

func main() {
	m := term.Detect(term.App{Plain: "TERMCHECK_PLAIN", Term: "TERMCHECK_TERM"}, false, os.Stdin, os.Stdout)
	t := term.Open(os.Stdin, os.Stdout, m)
	defer t.Restore()
	auto := len(os.Args) >= 3 && os.Args[1] == "-auto"
	way := "return"
	if auto && len(os.Args) == 4 {
		way = os.Args[3]
	}
	var at0, at1 string
	if auto { // where the cursor is before and after the probe: a probe that printed anything moved it
		at0 = cursor(t)
	}
	start := time.Now()
	c := t.Probe()
	wall := time.Since(start)
	if auto {
		at1 = cursor(t)
	}
	res := fmt.Sprintf("rung=%d why=%q basic=%v answered=%v sync=%v clusters=%v resize=%v kitty=%v flags=%d truecolor=%v bg=%v dark=%v took=%dus wall=%dus TERM=%s TERM_PROGRAM=%s",
		m.Rung, m.Why, m.Basic, c.Answered, c.Sync, c.Clusters, c.Resize, c.Kitty, c.KittyFlags, c.TrueColor,
		c.HasBackground, c.Dark, c.Took.Microseconds(), wall.Microseconds(), os.Getenv("TERM"), os.Getenv("TERM_PROGRAM"))
	if auto {
		res += " cursor=" + at0 + "->" + at1 + " way=" + way
		os.WriteFile(os.Args[2], []byte(res+"\n"), 0o644)
		t.Enable(term.Paste | term.Focus | term.Kitty)
		t.Raw()
		if way == "panic" {
			panic("termcheck: a panic, as asked")
		}
		raise(way)
		time.Sleep(300 * time.Millisecond)
		return
	}
	fmt.Println(res)
	on := t.Enable(term.Paste | term.Focus | term.Kitty | term.Mouse)
	if err := t.Raw(); err != nil {
		fmt.Println("raw:", err)
		return
	}
	fmt.Printf("modes on: %b. Type keys; q ends, Ctrl-C exits 130, Ctrl-Z suspends, p panics.\r\n", on)
	var d term.Decoder
	var buf [512]byte
	var line []byte
	n := 0
	for {
		k, err := t.Read(buf[n:])
		if err != nil {
			return
		}
		n += k
		i := 0
		for i < n {
			ev, used := d.Decode(buf[i:n], true)
			if used == 0 {
				break
			}
			i += used
			line = append(line[:0], "  "...)
			line = appendEvent(line, ev)
			line = append(line, "\r\n"...)
			os.Stdout.Write(line)
			switch {
			case ev.Kind == term.KindKey && ev.Key == 'q' && ev.Mod == 0:
				goto prompts
			case ev.Kind == term.KindKey && ev.Key == 'p' && ev.Mod == 0:
				panic("termcheck: a panic, as asked")
			case ev.Kind == term.KindKey && ev.Key == 'c' && ev.Mod == term.ModCtrl:
				t.Exit(130)
			case ev.Kind == term.KindKey && ev.Key == 'z' && ev.Mod == term.ModCtrl:
				t.Suspend()
				os.Stdout.WriteString("  (continued)\r\n")
			}
		}
		copy(buf[:], buf[i:n])
		n -= i
	}
prompts:
	t.Restore()
	t = term.Open(os.Stdin, os.Stderr, m)
	defer t.Restore()
	ok, err := t.Confirm("roll back web to r41?", false, "--yes")
	fmt.Println("confirm:", ok, err)
	i, err := t.Select("which release", []string{"r42 (now)", "r41", "r40"}, 1, "--to")
	fmt.Println("select:", i, err)
	var secret [64]byte
	k, err := t.Secret("a secret (not shown): ", secret[:], "--value")
	fmt.Println("secret:", k, "bytes", err)
}

// cursor asks the terminal where the cursor is (CSI 6n) in raw mode and gives its reply's numbers ("?" after
// 500 ms without one).
func cursor(t *term.Term) string {
	t.Raw()
	defer t.Cooked()
	os.Stdout.WriteString("\x1b[6n")
	got := make(chan string, 1)
	go func() {
		var b []byte
		var one [1]byte
		for {
			n, err := t.Read(one[:])
			if err != nil || n == 0 {
				break
			}
			b = append(b, one[0])
			if one[0] == 'R' {
				break
			}
		}
		if i := strings.IndexByte(string(b), '['); i >= 0 {
			b = b[i+1 : len(b)-1]
		}
		got <- string(b)
	}()
	select {
	case s := <-got:
		return s
	case <-time.After(500 * time.Millisecond):
		return "?"
	}
}

func appendEvent(b []byte, ev term.Event) []byte {
	b = strconv.AppendInt(b, int64(ev.Kind), 10)
	b = append(b, " key="...)
	if ev.Key < 0x110000 && ev.Key >= 0x20 {
		b = term.AppendSafeString(b, string(rune(ev.Key)), 0)
	} else {
		b = append(b, '#')
		b = strconv.AppendUint(b, uint64(ev.Key), 10)
	}
	b = append(b, " mod="...)
	b = strconv.AppendUint(b, uint64(ev.Mod), 2)
	b = append(b, " type="...)
	b = strconv.AppendUint(b, uint64(ev.Type), 10)
	b = append(b, " x,y="...)
	b = strconv.AppendInt(b, int64(ev.X), 10)
	b = append(b, ',')
	b = strconv.AppendInt(b, int64(ev.Y), 10)
	if len(ev.Data) > 0 {
		b = append(b, " data="...)
		b = term.AppendSafe(b, ev.Data, 0)
	}
	return b
}
