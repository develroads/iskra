// bars is the work of a command to try by hand: a fake deploy drawn in place on this terminal: steps, a bar
// a service, a bar a layer, a line printed above every second, a table at the end. Resize the window, press Ctrl-C
// or Ctrl-Z (then fg), or let it end; with -panic it panics half way. On the plain rung (a pipe, --plain, CI,
// TERM=dumb) it draws nothing in place: it prints the log lines and the table's plain words only.
//
//	go run ./ui/testdata/bars [-plain] [-panic] [-secs 8]
package main

import (
	"flag"
	"os"
	"strconv"
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() {
	plain := flag.Bool("plain", false, "the plain rung")
	boom := flag.Bool("panic", false, "panic half way")
	secs := flag.Int("secs", 8, "how long the fake transfer takes")
	flag.Parse()
	tm := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{Plain: "ISKRA_PLAIN", Term: "ISKRA_TERM"}, *plain, os.Stdin, os.Stdout))
	defer tm.Restore()
	m := ui.NewMulti()
	l := ui.Start(tm, m)
	defer l.Stop(true)
	now := ui.Now
	say := func(s string) {
		if l != nil {
			l.Print([]byte(s + "\n"))
		} else {
			os.Stdout.WriteString(s + "\n")
		}
	}
	st := m.Spin("lock-check", 0, now())
	time.Sleep(300 * time.Millisecond)
	m.End(st, ui.Done, "", now())
	st = m.Spin("images  web 中文 😀", 0, now())
	time.Sleep(500 * time.Millisecond)
	m.End(st, ui.Done, "3 layers cut", now())
	total := int64(180 << 20)
	svc := m.Bar("web", total, ui.Bytes, 0, now())
	var lay [3]*ui.Progress
	sizes := [3]int64{100 << 20, 60 << 20, 20 << 20}
	for i := range lay {
		lay[i] = m.Bar("layer "+strconv.Itoa(i+1)+"/3 1a2b3c4"+strconv.Itoa(i), sizes[i], ui.Bytes, 1, now())
	}
	steps := *secs * 50
	for k := 0; k < steps; k++ {
		time.Sleep(20 * time.Millisecond)
		if k%50 == 0 {
			say("ferry: a line above the bars, " + strconv.Itoa(k/50) + " s")
		}
		if *boom && k == steps/2 {
			panic("boom")
		}
		for i, p := range lay {
			if k > steps/3 && i == 2 && k < steps/2 { // a stall: the rate falls to "stalled"
				continue
			}
			p.Cur.Store(min(sizes[i], sizes[i]*int64(k+1)/int64(steps)))
		}
		svc.Cur.Store(lay[0].Cur.Load() + lay[1].Cur.Load() + lay[2].Cur.Load())
	}
	for _, p := range lay {
		m.Finish(p, ui.Done, "", now())
	}
	m.Finish(svc, ui.Done, "", now())
	m.End(m.Spin("health", 0, now()), ui.Done, "healthy", now()+int64(time.Second))
	l.Stop(true)
	var tb ui.Table
	tb.Cols = []ui.Col{{Head: "SERVICE"}, {Head: "OUTCOME"}, {Head: "IMAGE", Cut: true}}
	tb.Row()
	tb.Set(0, "web")
	tb.Set(1, "new")
	tb.Set(2, "sha256:1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b")
	c, _, err := tm.Size()
	if err != nil {
		c = 80
	}
	os.Stdout.Write(tb.Append(nil, c, tm.Mode.Color))
}
