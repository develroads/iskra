package scene

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

// services and lines are what a program's own panes may be: a few rows with a chosen one, and a log.
type services struct{}

func (services) Height(int) (int, int) { return 1, 4 }
func (services) Event(ev term.Event) ui.Result {
	if _, ok := ui.Match(serviceKeys, ev); ok {
		return ui.Used
	}
	return ui.Ignored
}
func (services) Keys(dst []ui.Binding) []ui.Binding { return append(dst, serviceKeys...) }

var serviceKeys = []ui.Binding{
	{Keys: [4]ui.Stroke{{Key: term.KeyUp}, {Key: term.KeyDown}}, Hint: ui.Hint{Key: "↑↓", Word: "move"}},
	{Keys: [4]ui.Stroke{{Key: '/'}}, Hint: ui.Hint{Key: "/", Word: "filter"}},
}

func (services) Draw(f *ui.Frame) {
	g, t := f.Look.Glyphs, f.Look.Theme
	for y, r := range [...]struct {
		n, g, w string
		st      draw.Style
	}{{"api", g.OK, "up", t.OK}, {"web", g.OK, "up", t.OK}, {"worker", g.Fail, "down", t.Fail}, {"cron", g.Wait, "idle", t.Muted}} {
		ts, gs := t.Text, r.st
		if y == 2 { // the row chosen: its own pair of colours, the state still told by its glyph and word
			ts = t.Selected
			gs = ts
			if ts.Bg != 0 { // reversed, a colour would be the mark's background
				gs.Fg = r.st.Fg
			}
			f.S.FillRect(layout.Rect{Y: y, W: f.W, H: 1}, " ", ts)
			f.S.Text(1, y, g.Pointer, ts)
		}
		f.S.Text(3, y, r.n, ts)
		if f.W > 16 {
			f.S.Text(f.W-7, y, r.g, gs)
			f.S.Text(f.W-5, y, r.w, ts)
		}
	}
}

type lines struct{}

func (lines) Height(int) (int, int)              { return 1, 5 }
func (lines) Event(term.Event) ui.Result         { return ui.Ignored }
func (lines) Keys(dst []ui.Binding) []ui.Binding { return dst }
func (lines) Draw(f *ui.Frame) {
	t := f.Look.Theme
	for y, r := range [...][3]string{
		{"12:01:07", "info", "worker starting"}, {"12:01:07", "warn", "DATABASE_URL is empty"},
		{"12:01:08", "fail", "exit status 1"}, {"12:01:09", "info", "restart in 5s"}, {"12:01:14", "info", "worker starting"},
	} {
		st := t.Info
		switch r[1] {
		case "warn":
			st = t.Warn
		case "fail":
			st = t.Fail
		}
		x := 1
		if f.W >= 40 { // the time gives way first
			x = f.S.Text(x, y, r[0], t.Word(t.Muted)) + 1
		}
		x = f.S.Text(x, y, r[1], t.Word(st)) + 1
		f.Text(x, y, f.W-x, r[2], t.Text)
	}
}

func app(p ui.Pane) *ui.Stack {
	return &ui.Stack{Hints: true, Base: &ui.Tabs{Note: "healthy", State: ui.Done,
		Tabs: []ui.Tab{{Name: "app", W: ui.NewSplit(p)}, {Name: "prod", W: lines{}}}}}
}

var two = ui.Pane{Panes: []ui.Pane{
	{Title: "Services", W: services{}, Size: layout.Track{Basis: 24, Min: 18, Max: 28}},
	{Title: "Logs", W: lines{}, Size: layout.Track{Grow: 1, Min: 20}},
}}

func show(s *draw.Screen, k *ui.Look, w ui.Widget) {
	f := ui.NewFrame(s, k, 0)
	w.Draw(&f)
}

func full(s *draw.Screen, k *ui.Look) { show(s, k, app(two)) }

func panes(s *draw.Screen, k *ui.Look) {
	a := app(ui.Pane{Panes: []ui.Pane{
		{Title: "Services", W: services{}},
		{Down: true, Panes: []ui.Pane{
			{Title: "Logs", W: lines{}},
			{Panes: []ui.Pane{{Title: "CPU", W: lines{}}, {Title: "Memory", W: lines{}}}},
		}},
	}})
	a.Event(term.Event{Kind: term.KindKey, Key: term.KeyTab})
	show(s, k, a)
}

func dialog(s *draw.Screen, k *ui.Look) {
	a := app(two)
	a.Push(&ui.Dialog{Title: "Stop worker?", W: &ui.YesNo{Text: "It is answering 3 requests.", Yes: "Stop", No: "Keep", Danger: true}}, nil)
	show(s, k, a)
}

func help(s *draw.Screen, k *ui.Look) {
	a := app(two)
	show(s, k, a) // what works depends on what there is room for
	s.Clear()
	a.Event(term.Event{Kind: term.KindKey, Key: '?'})
	show(s, k, a)
}

func toasts(s *draw.Screen, k *ui.Look) {
	t := &ui.Toast{W: app(two)}
	t.Show(ui.Failed, "worker: exit status 1, not started again after 5 tries in a minute")
	t.Show(ui.Done, "api restarted")
	show(s, k, t)
}
