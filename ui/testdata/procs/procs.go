package main

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

// Proc is one process as a Source read it.
type Proc struct {
	PID, PPID int
	Start     time.Time // with PID, which process it is: a number is used again
	Name      string
	User      string
	State     string // a word
	CPU       int64  // tenths of a per cent of one processor
	Mem       int64  // bytes

	pid, cpu, mem string // as the table shows them
}

func (p *Proc) same(q *Proc) bool { return p.PID == q.PID && p.Start.Equal(q.Start) }

// id is the number and the start, to a hundredth of a second, in one.
func (p *Proc) id() uint64 { return uint64(p.PID)<<40 | uint64(p.Start.UnixNano()/1e7)&(1<<40-1) }

func (p *Proc) label() string { return p.Name + " (" + strconv.Itoa(p.PID) + ")" }

// Source is where processes come from. Its methods are called by one goroutine, never the one that draws.
type Source interface {
	Read(dst []Proc) ([]Proc, error) // all there are, in any order
	Command(p *Proc) string          // its command line
	Stop(p *Proc) error              // SIGTERM, to that process and to no other that has its number now
	Now() time.Time
}

// ErrGone: the process ended before.
var ErrGone = errors.New("it ended before")

// App is the browser: Root runs on a full screen while Work feeds it.
type App struct {
	src   Source
	self  int
	every time.Duration

	toast   ui.Toast
	stack   ui.Stack
	split   *ui.Split
	table   ui.TableView
	log     *ui.LogView
	details details

	rows, spare []Proc
	theme       *ui.Theme // the last frame's, for the cells
	ascii       bool
	status      string  // under the title: how many
	failed      string  // why the last reading failed
	asked       []asked // told to stop, not gone yet
	young       []young // seen once, and begun since the reading before
	read        bool
	now         time.Time // of the last reading
	got         int64     // when a frame first showed it, on the screen's clock; 0: none did

	look chan Proc // whose command line is wanted, the latest

	stops      chan Proc
	over, done chan struct{} // Close was called; Work has ended
	mu         sync.Mutex
	due        []Proc // confirmed, and not yet told
	late       bool   // Close waits no longer: nothing is stopped any more
	refused    []string
}

type young struct {
	p  Proc
	by string // its parent
}

type asked struct {
	p     Proc
	until time.Time
}

const patience = 5 * time.Second // how long a process may take to end before that is told

// New is a browser of src's processes, read every so often; self is the program's own number, which is never stopped.
func New(src Source, every time.Duration, self int) *App {
	a := &App{src: src, self: self, every: every, theme: &ui.Sixteen, look: make(chan Proc, 1), stops: make(chan Proc, 4),
		over: make(chan struct{}), done: make(chan struct{})}
	a.table = ui.TableView{Cell: a.cell, Compare: a.compare, ID: func(row int) uint64 { return a.rows[row].id() }, Cols: []ui.Col{
		{Head: "PID", Right: true}, {Head: "NAME", Cut: true, Min: 8}, {Head: "CPU %", Right: true}, {Near: true},
		{Head: "MEMORY", Right: true}, {Head: "USER", Cut: true, Min: 4}, {Head: "STATE"}, {Near: true},
	}}
	a.table.SortBy(colCPU, true)
	a.details.a = a
	a.log = ui.NewLogView(2000, 256<<10)
	a.log.SetTitle("came and went")
	a.split = ui.NewSplit(ui.Pane{Down: true, Panes: []ui.Pane{
		{Title: "Processes", W: &ui.Bound{W: &a.table, Bind: stopKeys, Do: func(int) ui.Result { a.ask(); return ui.Used }}, Size: fr(3)},
		{Size: fr(2), Panes: []ui.Pane{{Title: "Details", W: &a.details}, {Title: "History", W: a.log}}},
	}})
	a.stack = ui.Stack{Base: &ui.Bound{W: &screen{a.split, a, 1}, Bind: quitKeys}, Hints: true}
	a.toast.W = &a.stack
	return a
}

// Root is the widget to run.
func (a *App) Root() ui.Widget { return &a.toast }

// Work reads the processes, and does what the keys ask for, until Close. do is the host's Do.
func (a *App) Work(do func(func())) {
	defer close(a.done)
	t, soon := time.NewTicker(a.every), time.NewTimer(time.Hour)
	defer t.Stop()
	defer soon.Stop()
	for {
		select {
		case <-a.over:
			for len(a.stops) > 0 {
				a.stop(do, <-a.stops)
			}
			return
		case p := <-a.look:
			a.command(do, p)
			continue
		case p := <-a.stops:
			a.stop(do, p)
			soon.Reset(min(a.every, time.Second/4))
			continue
		case <-t.C:
		case <-soon.C:
		}
		a.Refresh(do)
		waits := false
		if do(func() { waits = len(a.asked) > 0 }); waits { // for what was told to stop
			soon.Reset(min(a.every, time.Second))
		}
	}
}

// Close ends Work, once it did the stops that were confirmed, or after a time; and says what was not done.
func (a *App) Close(limit time.Duration) []string {
	close(a.over)
	select {
	case <-a.done:
	case <-time.After(limit):
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.late = true
	for i := range a.due {
		a.refused = append(a.refused, a.due[i].label()+" may not have been told to stop: no time")
	}
	return a.refused
}

// Refresh reads the processes and shows them. An error is for the first time, when there is nothing to show yet; later ones are
// on the screen.
func (a *App) Refresh(do func(func())) error {
	rows, err := a.src.Read(a.spare[:0])
	if err != nil {
		do(func() { a.failed = err.Error() })
		return err
	}
	slices.SortFunc(rows, func(p, q Proc) int { return cmp.Compare(p.PID, q.PID) })
	status := texts(rows)
	now := a.src.Now()
	do(func() {
		a.spare, a.failed, a.status = a.rows, "", status
		a.apply(rows, now)
	})
	return nil
}

// texts makes the words of the rows' numbers, all in one piece of memory, and of all of them together.
func texts(rows []Proc) string {
	b := make([]byte, 0, 32*len(rows)+64)
	type cut struct{ a, b, c, d int }
	cuts := make([]cut, len(rows))
	var cpu int64
	running := 0
	for i := range rows {
		p, c := &rows[i], &cuts[i]
		c.a = len(b)
		b = strconv.AppendInt(b, int64(p.PID), 10)
		c.b = len(b)
		b = tenths(b, p.CPU)
		c.c = len(b)
		b = ui.AppendBytes(b, p.Mem)
		c.d = len(b)
		cpu += p.CPU
		if p.State == "running" {
			running++
		}
	}
	all := string(b)
	for i, c := range cuts {
		rows[i].pid, rows[i].cpu, rows[i].mem = all[c.a:c.b], all[c.b:c.c], all[c.c:c.d]
	}
	b = ui.AppendCount(b[:0], int64(len(rows)))
	b = append(b, " processes, "...)
	b = ui.AppendCount(b, int64(running))
	b = append(b, " running, CPU "...)
	return string(append(tenths(b, cpu), " %"...))
}

func tenths(b []byte, v int64) []byte {
	return append(strconv.AppendInt(b, v/10, 10), '.', byte('0'+v%10))
}

// apply shows rows in place of those there are. Both are by number.
func (a *App) apply(rows []Proc, now time.Time) {
	old := a.rows
	a.rows, a.table.Count, a.now = rows, len(rows), now
	a.table.Refresh()
	if a.read {
		a.came(old, rows, now)
	}
	a.read, a.got = true, 0
	a.outcomes(now)
	a.follow(false)
}

// find is where the process with a number is.
func (a *App) find(pid int) (int, bool) {
	return slices.BinarySearchFunc(a.rows, pid, func(p Proc, n int) int { return cmp.Compare(p.PID, n) })
}

func (a *App) alive(p *Proc) bool {
	i, ok := a.find(p.PID)
	return ok && a.rows[i].same(p)
}

// came writes down which are new and which are gone. One that began since the reading before waits for the next: if it is gone by
// then it has one line.
func (a *App) came(old, rows []Proc, now time.Time) {
	say := func(at time.Time, what string, p *Proc, more string) {
		a.log.Add(at.AppendFormat(nil, "15:04:05 "), []byte(what+p.label()+more), false)
	}
	was := a.young
	a.young = nil
	short := func(p *Proc) bool { return slices.ContainsFunc(was, func(y young) bool { return y.p.same(p) }) }
	for i := range was {
		if y := &was[i]; a.alive(&y.p) {
			say(y.p.Start, "started  ", &y.p, ", by "+y.by)
		} else {
			say(now, "ran      ", &y.p, ", "+age(now, y.p.Start)+" at most, by "+y.by)
		}
	}
	i, k := 0, 0
	for i < len(old) || k < len(rows) {
		switch {
		case i < len(old) && k < len(rows) && old[i].same(&rows[k]):
			i, k = i+1, k+1
		case k == len(rows) || i < len(old) && old[i].PID <= rows[k].PID:
			if !short(&old[i]) {
				say(now, "ended    ", &old[i], ", after "+age(now, old[i].Start))
			}
			i++
		default:
			a.young = append(a.young, young{rows[k], a.name(rows[k].PPID)})
			k++
		}
	}
}

func age(now, t time.Time) string { return string(ui.AppendDuration(nil, max(int64(now.Sub(t)), 0))) }

func (a *App) name(pid int) string {
	if i, ok := a.find(pid); ok {
		return a.rows[i].label()
	}
	return strconv.Itoa(pid)
}

// tell says what is new of a process, in place of what was said of it.
func (a *App) tell(st ui.State, p *Proc, what string) { a.toast.ShowFor(p.label(), st, p.label()+what) }

// outcomes tells what became of those that were told to stop.
func (a *App) outcomes(now time.Time) {
	a.asked = slices.DeleteFunc(a.asked, func(s asked) bool {
		i, ok := a.find(s.p.PID)
		switch {
		case !ok || !a.rows[i].same(&s.p):
			a.tell(ui.Done, &s.p, " ended")
		case a.rows[i].State == "zombie":
			a.tell(ui.Done, &s.p, " ended, and waits for its parent, "+a.name(a.rows[i].PPID))
		case now.After(s.until):
			a.tell(ui.Failed, &s.p, " still runs")
		default:
			return false
		}
		return true
	})
}

// follow shows what is known of the process marked, and asks for its command line where that is another one now, or another
// program. One that ended stays until the mark is elsewhere, which it is once a frame was drawn.
func (a *App) follow(drawn bool) {
	d := &a.details
	at := a.table.At()
	if at < 0 {
		if d.ended = d.has && !a.alive(&d.p); drawn && !d.ended {
			d.has = false
		}
		return
	}
	p := &a.rows[at]
	other := !d.has || !d.p.same(p)
	if other {
		d.mark(p)
	}
	if other || d.p.Name != p.Name {
		select { // the latest is what is wanted
		case <-a.look:
		default:
		}
		a.look <- *p
	}
	if other || !d.at.Equal(a.now) {
		d.sample(p, a.name(p.PPID), a.now)
	}
}

func (a *App) command(do func(func()), p Proc) {
	c := a.src.Command(&p)
	do(func() {
		if a.details.has && a.details.p.same(&p) {
			a.details.command(c)
		}
	})
}

// ask is the x key: a question before the process marked is told to stop.
func (a *App) ask() {
	at := a.table.At()
	if at < 0 { // the one on the screen is gone, and nobody has seen which is marked now
		if d := &a.details; d.has && !a.alive(&d.p) {
			a.tell(ui.Failed, &d.p, " ended before")
		} else {
			a.toast.Show(ui.Failed, "no process is marked")
		}
		return
	}
	p := a.rows[at] // this one, whatever is marked by the time of the answer
	if p.PID <= 1 || p.PID == a.self {
		a.toast.Show(ui.Failed, p.label()+" is not stopped from here")
		return
	}
	a.stack.Push(&ui.Dialog{Title: "Stop " + p.Name + "?", W: &ui.YesNo{
		Text: "Process " + p.pid + " of " + p.User + " is asked to end (SIGTERM). What it has not saved may be lost.", Yes: "Stop", No: "Keep", Danger: true,
	}}, func(r ui.Result) {
		if r != ui.Finished {
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		select {
		case a.stops <- p:
			a.due = append(a.due, p)
		default:
			a.toast.Show(ui.Failed, "busy: "+p.label()+" was not told")
		}
	})
}

func (a *App) stop(do func(func()), p Proc) {
	a.mu.Lock()
	late := a.late
	a.mu.Unlock()
	if late {
		return
	}
	err := ErrGone
	if p.PID > 1 && p.PID != a.self { // (ask refused these; never by another way either)
		err = a.src.Stop(&p)
	}
	a.mu.Lock()
	a.due = slices.DeleteFunc(a.due, func(q Proc) bool { return q.same(&p) })
	select {
	case <-a.over: // there is no screen to say it on
		if err != nil {
			a.refused = append(a.refused, p.label()+" was not stopped: "+err.Error())
		}
	default:
	}
	a.mu.Unlock()
	now := a.src.Now()
	do(func() {
		if err != nil {
			a.tell(ui.Failed, &p, ": "+err.Error())
			return
		}
		a.tell(ui.Running, &p, " was told to stop")
		a.asked = append(a.asked, asked{p, now.Add(patience)})
	})
}

var (
	stopKeys = []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'x'}, {Key: term.KeyDelete}}, Hint: ui.Hint{Key: "x", Word: "stop it"}}}
	quitKeys = []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'q'}}, Hint: ui.Hint{Key: "q", Word: "quit"}}}
)
