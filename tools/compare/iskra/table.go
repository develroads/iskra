package main

import (
	"fmt"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

const keep = 1000 // the log's lines

var regions = [4]string{"fra", "iad", "sin", "syd"}

type app struct {
	rows  [][5]string
	table ui.TableView
	log   *ui.LogView
	full  *ui.Full
	root  *ui.Split
	ready chan struct{}
}

func table(t *term.Term, n int) {
	a := &app{rows: make([][5]string, n), log: ui.NewLogView(keep, 256<<10), ready: make(chan struct{})}
	for i := range a.rows {
		a.rows[i] = [5]string{fmt.Sprintf("%06d", i+1), fmt.Sprintf("service-%d", i+1), regions[i%4], fmt.Sprint(i * 7919 % 10000), "up"}
	}
	a.table = ui.TableView{Count: n, Cell: a.cell, Cols: []ui.Col{
		{Head: "ID"}, {Head: "NAME", Cut: true, Min: 14}, {Head: "REGION"}, {Head: "REQ/S", Right: true}, {Head: "STATE"}}}
	a.log.SetTitle("log")
	for i := range 100 {
		a.add(i)
	}
	a.root = ui.NewSplit(ui.Pane{Panes: []ui.Pane{
		{Title: "Services", W: &a.table, Size: layout.Fr(1)}, {Title: "Log", W: a.log, Size: layout.Fr(1)}}})
	a.full = ui.Run(t, a)
	close(a.ready)
	defer a.full.Stop()
	<-a.full.Quit()
}

func (a *app) cell(row, col int) (string, draw.Style) { return a.rows[row][col], draw.Style{} }

func (a *app) add(i int) {
	a.log.Add(nil, fmt.Appendf(nil, "%06d GET /v1/items/%d 200 %dms", i, i*31%9973, i%97), false)
}

// stream sends 10,000 lines, in a burst or 5,000 a second.
func (a *app) stream(paced bool) {
	<-a.ready
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for i := range 10000 {
		if paced && i%5 == 0 {
			<-tick.C
		}
		a.add(100 + i)
		a.full.Kick()
	}
}

func (a *app) Height(w int) (int, int) { return a.root.Height(w) }
func (a *app) Draw(f *ui.Frame)        { a.root.Draw(f) }

func (a *app) Event(ev term.Event) ui.Result {
	if ev.Kind == term.KindKey {
		switch ev.Key {
		case 'q':
			return ui.Finished
		case 'x': // the state of the row marked
			s := &a.rows[a.table.At()][4]
			if *s == "up" {
				*s = "uP"
			} else {
				*s = "up"
			}
			return ui.Used
		case 'b', 'p':
			go a.stream(ev.Key == 'p')
			return ui.Used
		}
	}
	return a.root.Event(ev)
}
