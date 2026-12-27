package main

import (
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

// bars turns a spinner over two bars for five seconds, a step of the work every 50 ms.
func bars(t *term.Term) {
	m := ui.NewMulti()
	l := ui.Start(t, m)
	spin := m.Spin("deploy", 0, ui.Now())
	api := m.Bar("api", 100, ui.Count, 1, ui.Now())
	web := m.Bar("web", 200, ui.Count, 1, ui.Now())
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for range 100 {
		<-tick.C
		api.Cur.Add(1)
		web.Cur.Add(2)
		l.Kick()
	}
	m.Finish(api, ui.Done, "", ui.Now())
	m.Finish(web, ui.Done, "", ui.Now())
	m.End(spin, ui.Done, "", ui.Now())
	l.Stop(true)
}
