package main

import (
	"cmp"
	"encoding/json"
	"os"
	"strconv"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

type process struct {
	PID, Name, User, State, Command, Parent, Started string
	CPU, Mem                                         float64
	CPUs, Mems                                       []float64
}

type app struct {
	Processes []process
	Log       [][3]string

	table ui.TableView
	log   *ui.LogView
	split *ui.Split
	stack ui.Stack
	theme *ui.Theme
	head  string
}

func one(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

// procs shows made-up processes on the full screen, after ui/testdata/procs.
func procs(t *term.Term) {
	a := &app{log: ui.NewLogView(100, 16<<10), theme: &ui.Sixteen}
	b, err := os.ReadFile(os.Args[2])
	if err == nil {
		err = json.Unmarshal(b, a)
	}
	if err != nil {
		panic(err)
	}
	running, cpu := 0, 0.0
	for i := range a.Processes {
		if cpu += a.Processes[i].CPU; a.Processes[i].State == "running" {
			running++
		}
	}
	a.head = strconv.Itoa(len(a.Processes)) + " processes, " + strconv.Itoa(running) + " running, CPU " + one(cpu) + " %"
	for _, l := range a.Log {
		a.log.Add([]byte(l[0]+" "), []byte((l[1] + "         ")[:9]+l[2]), false)
	}
	a.log.SetTitle("came and went")
	a.table = ui.TableView{Count: len(a.Processes), Cell: a.cell, Compare: a.compare, Cols: []ui.Col{
		{Head: "PID"}, {Head: "NAME", Cut: true, Min: 8}, {Head: "CPU %", Right: true},
		{Near: true}, {Head: "MEMORY", Right: true}, {Head: "USER", Cut: true, Min: 4}, {Head: "STATE"}, {Near: true}}}
	a.table.SortBy(2, true)
	a.split = ui.NewSplit(ui.Pane{Down: true, Panes: []ui.Pane{
		{Title: "Processes", W: &list{a}, Size: layout.Fr(3)},
		{Size: layout.Fr(2), Panes: []ui.Pane{{Title: "Details", W: &details{a}}, {Title: "History", W: a.log}}}}})
	a.stack = ui.Stack{Base: a, Hints: true}
	t.Probe()
	full := ui.Run(t, &a.stack)
	if full == nil {
		return
	}
	defer full.Stop()
	<-full.Quit()
}

func (a *app) cell(row, col int) (string, draw.Style) {
	p, t := &a.Processes[row], a.theme
	switch col {
	case 0:
		return p.PID, t.Word(t.Muted)
	case 1:
		return p.Name, draw.Style{}
	case 2:
		switch {
		case p.CPU >= 100:
			return one(p.CPU), t.Word(t.Warn)
		case p.CPU == 0:
			return one(p.CPU), t.Word(t.Muted)
		}
		return one(p.CPU), draw.Style{}
	case 3:
		n := min(int(p.CPU*16/150+0.5), 16)
		if p.CPU > 0 { // any use is seen
			n = max(n, 1)
		}
		return meters[n], t.Soft
	case 4:
		return one(p.Mem) + " MiB", draw.Style{}
	case 5:
		return p.User, t.Word(t.Muted)
	case 6:
		if p.State == "running" {
			return "•", t.OK
		}
		return "•", t.Border
	}
	return p.State, t.Word(t.Muted)
}

// meters are the CPU's, by half cells: to one and a half of a core.
var meters = [17]string{"", "╸", "━", "━╸", "━━", "━━╸", "━━━", "━━━╸", "━━━━", "━━━━╸", "━━━━━", "━━━━━╸", "━━━━━━", "━━━━━━╸", "━━━━━━━", "━━━━━━━╸", "━━━━━━━━"}

func (a *app) compare(col, i, k int) int {
	p, q := &a.Processes[i], &a.Processes[k]
	switch col {
	case 2, 3:
		return cmp.Compare(p.CPU, q.CPU)
	case 4:
		return cmp.Compare(p.Mem, q.Mem)
	}
	x, _ := a.cell(i, col)
	y, _ := a.cell(k, col)
	return cmp.Compare(x, y)
}

var (
	stopKeys = []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'x'}}, Act: 1, Hint: ui.Hint{Key: "x", Word: "stop it"}}}
	quitKeys = []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'q'}}, Act: 2, Hint: ui.Hint{Key: "q", Word: "quit"}}}
)

func (a *app) Height(w int) (int, int) { return a.split.Height(w) }
func (a *app) Draw(f *ui.Frame) {
	a.theme = f.Look.Theme
	title := a.theme.Text
	title.Attr |= draw.Bold
	x := f.Text(1, 0, f.W-1, "procs", title) + 2
	f.Text(x, 0, f.W-x, a.head, a.theme.Word(a.theme.Muted))
	y := 1
	if f.H > 24 { // a row between, where there are enough
		y = 2
	}
	f.Draw(a.split, layout.Rect{Y: y, W: f.W, H: f.H - y}, true)
}
func (a *app) Keys(dst []ui.Binding) []ui.Binding { return append(a.split.Keys(dst), quitKeys...) }
func (a *app) Event(ev term.Event) ui.Result {
	r := a.split.Event(ev)
	if _, quit := ui.Match(quitKeys, ev); r == ui.Ignored && quit {
		return ui.Finished
	}
	return r
}

type list struct{ *app }

func (w *list) Height(width int) (int, int)        { return w.table.Height(width) }
func (w *list) Draw(f *ui.Frame)                   { w.table.Draw(f) }
func (w *list) Keys(dst []ui.Binding) []ui.Binding { return append(w.table.Keys(dst), stopKeys...) }
func (w *list) Event(ev term.Event) ui.Result {
	r := w.table.Event(ev)
	if _, stop := ui.Match(stopKeys, ev); r == ui.Ignored && stop {
		p := &w.Processes[w.table.At()]
		w.stack.Push(&ui.Dialog{Title: "Stop " + p.Name + "?", W: &ui.YesNo{Danger: true, Yes: "Stop", No: "Keep",
			Text: "Process " + p.PID + " of " + p.User + " is asked to end. What it has not saved may be lost."}}, nil)
		return ui.Used
	}
	return r
}

type details struct{ *app }

func (w *details) Height(int) (int, int)      { return 1, 9 }
func (w *details) Event(term.Event) ui.Result { return ui.Ignored }
func (w *details) Draw(f *ui.Frame) {
	p, t := &w.Processes[max(w.table.At(), 0)], f.Look.Theme
	bold := t.Text
	bold.Attr |= draw.Bold
	x := f.Text(1, 0, f.W-1, p.Name, bold) + 2
	f.Text(x, 0, f.W-x, p.PID+", "+p.User+", "+p.State, t.Word(t.Muted))
	for i, r := range [...]struct {
		name, value string
		past        []float64
	}{{"CPU", one(p.CPU) + " %", p.CPUs}, {"memory", one(p.Mem) + " MiB", p.Mems}, {"parent", p.Parent, nil}, {"started", p.Started, nil}, {"command", p.Command, nil}} {
		f.Text(1, i+1, f.W-1, r.name, t.Word(t.Muted))
		f.Text(9, i+1, f.W-9, r.value, t.Text)
		if r.past != nil {
			var s ui.Spark
			for _, v := range r.past {
				s.Add(int64(v * 10))
			}
			s.Draw(f, 21, i+1, f.W-22, t.Soft)
		}
	}
}
