package main

import (
	"cmp"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func fr(n int) layout.Track { return layout.Fr(n) }

const (
	colPID = iota
	colName
	colCPU
	colMeter
	colMem
	colUser
	colDot
	colState
)

func (a *App) cell(row, col int) (string, draw.Style) {
	p, t := &a.rows[row], a.theme
	switch col {
	case colPID:
		return p.pid, t.Word(t.Muted)
	case colName:
		return p.Name, draw.Style{}
	case colCPU:
		switch {
		case p.CPU >= 1000:
			return p.cpu, t.Word(t.Warn)
		case p.CPU == 0:
			return p.cpu, t.Word(t.Muted)
		}
		return p.cpu, draw.Style{}
	case colMeter: // of a core and a half, by half cells: any use is seen
		n := min(max(int(p.CPU*16+750)/1500, 0), 16)
		if n == 0 && p.CPU > 0 {
			n = 1
		}
		if a.ascii {
			return asciiMeter[:(n+1)/2], t.Soft
		}
		return meters[n], t.Soft
	case colMem:
		return p.mem, draw.Style{}
	case colUser:
		return p.User, t.Word(t.Muted)
	}
	if col == colState {
		return p.State, t.Word(t.Muted)
	}
	dot := "•"
	if a.ascii {
		dot = "*"
	}
	switch p.State { // the dot has the colour, by exception
	case "running":
		return dot, t.OK
	case "zombie", "stopped":
		return dot, t.Fail
	}
	return dot, t.Border
}

// meters are the CPU's lengths, by half cells.
var meters = [17]string{"", "╸", "━", "━╸", "━━", "━━╸", "━━━", "━━━╸", "━━━━", "━━━━╸", "━━━━━", "━━━━━╸", "━━━━━━", "━━━━━━╸", "━━━━━━━", "━━━━━━━╸", "━━━━━━━━"}

const asciiMeter = "########"

func (a *App) compare(col, i, k int) int {
	p, q := &a.rows[i], &a.rows[k]
	switch col {
	case colPID:
		return cmp.Compare(p.PID, q.PID)
	case colName:
		return cmp.Compare(p.Name, q.Name)
	case colCPU, colMeter:
		return cmp.Compare(p.CPU, q.CPU)
	case colMem:
		return cmp.Compare(p.Mem, q.Mem)
	case colUser:
		return cmp.Compare(p.User, q.User)
	}
	return cmp.Compare(p.State, q.State)
}

// screen is a line about all processes over the panes.
type screen struct {
	*ui.Split
	a   *App
	top int // the rows above the panes, last time
}

func (w *screen) Height(width int) (int, int) {
	least, want := w.Split.Height(width)
	return least + 1, want + 1
}

func (w *screen) Draw(f *ui.Frame) {
	a, t := w.a, f.Look.Theme
	a.theme, a.ascii = t, f.Look.Glyphs == &ui.ASCII
	title := t.Text
	title.Attr |= draw.Bold
	x := f.Text(1, 0, f.W-1, "procs", title) + 2
	if a.failed != "" {
		x = f.S.Text(x, 0, f.Look.Glyphs.Fail, t.Fail) + 1
		x = f.Text(x, 0, f.W-x, a.failed, t.Text)
	} else {
		x = f.Text(x, 0, f.W-x, a.status, t.Word(t.Muted))
	}
	a.old(f, x+2)
	if w.top = 1; f.H > 24 { // and an empty one, where there are enough
		w.top = 2
	}
	f.Draw(w.Split, layout.Rect{Y: w.top, W: f.W, H: f.H - w.top}, true)
}

// old says how old the rows are, once two readings should have come since.
func (a *App) old(f *ui.Frame, x int) {
	if a.got == 0 {
		a.got = f.Now
	}
	ago := f.Now - a.got
	if ago <= 2*int64(a.every) {
		f.Again(a.got + 2*int64(a.every) + 1)
		return
	}
	var b [48]byte
	t := append(ui.AppendDuration(append(b[:0], "as of "...), ago/1e9*1e9), " ago"...)
	if x+draw.WidthBytes(t) <= f.W {
		f.S.TextBytes(x, 0, t, f.Look.Theme.Warn)
	}
	f.Again(a.got + (ago/1e9+1)*1e9)
}

func (w *screen) Event(ev term.Event) ui.Result {
	if ev.Kind == term.KindMouse {
		if ev.Y -= w.top; ev.Y < 0 && ev.Type == term.Press {
			return ui.Ignored
		}
	}
	return w.Split.Event(ev)
}

// details is what is known of one process.
type details struct {
	a     *App
	has   bool
	ended bool
	at    time.Time // of the last sample
	p     Proc
	cpu   ui.Spark // since it was marked
	mem   ui.Spark
	who   string
	from  string
	when  string
	view  ui.Viewport // its command line
}

func (d *details) mark(p *Proc) {
	*d = details{a: d.a, has: true, p: *p, view: ui.Viewport{Wrap: true, NoFoot: true}}
	d.cpu.Least, d.mem.Least = 100, max(p.Mem/8, 1<<20) // less than these is no surge
}

func (d *details) command(c string) { d.view.SetText(c) }

func (d *details) sample(p *Proc, parent string, now time.Time) {
	d.p, d.at = *p, now
	d.cpu.Add(p.CPU)
	d.mem.Add(p.Mem)
	d.from = parent
	d.who = p.pid + ", " + p.User + ", " + p.State
	d.when = p.Start.Format("Jan 2 15:04:05") + ", " + age(now, p.Start) + " ago"
}

func (d *details) Height(int) (int, int) { return 1, 9 }

const detailX = 9 // where the values begin

func (d *details) Draw(f *ui.Frame) {
	d.a.follow(true) // the table is drawn by now
	t := f.Look.Theme
	if !d.has {
		f.Text(1, 0, f.W-1, "no process is marked", t.Word(t.Muted))
		return
	}
	bold := t.Text
	bold.Attr |= draw.Bold
	x := f.Text(1, 0, f.W-1, d.p.Name, bold) + 2
	if d.ended {
		f.Text(x, 0, f.W-x, "ended", t.Fail)
	} else {
		f.Text(x, 0, f.W-x, d.who, t.Word(t.Muted))
	}
	for i, r := range [...]struct {
		name, value string
		s           *ui.Spark
	}{{"CPU", d.p.cpu, &d.cpu}, {"memory", d.p.mem, &d.mem}, {"parent", d.from, nil}, {"started", d.when, nil}, {"command", "", nil}} {
		y := i + 1
		f.Text(1, y, f.W-1, r.name, t.Word(t.Muted))
		x := f.Text(detailX, y, f.W-detailX, r.value, t.Text)
		if i == 0 {
			x = f.S.Text(x, y, " %", t.Text)
		}
		if r.s != nil {
			r.s.Draw(f, max(x+2, detailX+12), y, f.W-1-max(x+2, detailX+12), t.Soft)
		}
	}
	f.Draw(&d.view, layout.Rect{X: detailX, Y: 5, W: f.W - detailX, H: f.H - 5}, true)
}

func (d *details) Keys(dst []ui.Binding) []ui.Binding { return d.view.Keys(dst) }
func (d *details) Event(ev term.Event) ui.Result      { return d.view.Event(ev) }
