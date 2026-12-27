// Package scene draws the look by hand, before the widgets that will have it: what the gallery shows and the golden
// frames hold. A widget built later replaces its scene, and must draw the same.
package scene

import (
	"strings"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

// Scene is one picture, at most Rows high.
type Scene struct {
	Name string
	Rows int
	Draw func(*draw.Screen, *ui.Look)
}

// All are the scenes, in the gallery's order.
var All = []Scene{
	{"a question", 14, question},
	{"an answer refused", 3, refused},
	{"any of many", 6, many},
	{"yes or no", 9, confirm},
	{"a list filtered", 10, filter},
	{"too few chosen", 8, tooFew},
	{"off, and hidden", 11, hidden},
	{"a flow", 16, flow},
	{"a flow, a wrong answer", 14, flowRefused},
	{"a flow with little room", 9, flowTight},
	{"a flow given up", 8, flowLeft},
	{"work after a flow", 14, working},
	{"after it", 10, worked},
	{"after it, a failure", 8, workFailed},
	{"a board higher than its window", 5, tooHigh},
	{"at work", 7, work},
	{"a board (ui.Multi)", 6, board},
	{"done, and what went wrong", 13, done},
	{"a full screen (ui.Stack, Tabs, Split)", 9, full},
	{"panes in panes", 12, panes},
	{"a dialog", 12, dialog},
	{"the keys", 16, help},
	{"messages (ui.Toast)", 9, toasts},
	{"logs (ui.LogView)", 9, logs},
	{"a dashboard (ui.Dash)", 9, dash},
	{"the colours", 9, colours},
}

type pen struct {
	s *draw.Screen
	k *ui.Look
	g *ui.Glyphs
	t *ui.Theme
	w int
	y int
}

func newPen(s *draw.Screen, k *ui.Look) *pen {
	w, _ := s.Size()
	return &pen{s: s, k: k, g: k.Glyphs, t: k.Theme, w: w}
}

// words draws t at x, cut with the look's mark where it does not fit before the last column.
func (p *pen) words(x int, t string, st draw.Style) int {
	room := p.w - x
	if draw.SafeWidth(t) <= room {
		return p.s.Text(x, p.y, t, st)
	}
	if room < 2 {
		return x
	}
	n, _ := draw.SafeFit(t, room-1)
	return p.s.Text(p.s.Text(x, p.y, t[:n], st), p.y, p.g.More, st)
}

// wrap draws t from x, broken at spaces, in as many rows as it takes: what an error says is never cut.
func (p *pen) wrap(x int, t string, st draw.Style) {
	at := x
	for _, w := range strings.Fields(t) {
		if at > x && at+draw.SafeWidth(w) > p.w {
			p.y++
			at = x
		}
		at = p.s.Text(at, p.y, w, st) + 1
	}
	p.y++
}

// Rows is how many rows of s were drawn.
func Rows(s *draw.Screen) int {
	_, n := s.Size()
	for n > 0 && len(s.AppendRow(nil, n-1)) == 0 {
		n--
	}
	return n
}

// board is the progress board itself, at a set time.
func board(s *draw.Screen, k *ui.Look) {
	const sec = int64(1e9)
	m := ui.NewMulti()
	m.SetLook(*k)
	m.End(m.Spin("Build", 0, 0), ui.Done, "3 layers cut", 2*sec)
	m.End(m.Spin("Health check", 0, 0), ui.Failed, "no answer on :8080", 3*sec)
	m.Spin("Upload", 0, 2*sec)
	b := m.Bar("web", 180<<20, ui.Bytes, 1, 2*sec)
	b.Cur.Store(131 << 20)
	b = m.Bar("worker", 20<<20, ui.Bytes, 1, 2*sec)
	b.Cur.Store(20 << 20)
	m.Finish(b, ui.Done, "", 4*sec)
	m.Spin("Switch traffic", 0, 5*sec-1)
	_, rows := s.Size()
	m.Draw(s, rows, 5*sec)
}

// logs is the log view itself: a match held, lines below it.
func logs(s *draw.Screen, k *ui.Look) {
	v := ui.NewLogView(100, 1<<16)
	v.SetTitle("logs web")
	for i, l := range []string{"listening on :8080", "GET /items 200 12ms", "DATABASE_URL is empty", "GET /users 200 9ms", "GET /items 200 11ms"} {
		v.Add([]byte("12:01:0"+string(rune('1'+i))+" "), []byte(l), i == 2)
	}
	v.Divide("the follow began again")
	v.Add([]byte("12:02:07 "), []byte("GET /items 500 3ms"), true)
	f := ui.NewFrame(s, k, 0)
	v.Draw(&f)
	for _, c := range "/items" {
		v.Event(term.Event{Kind: term.KindKey, Key: term.Key(c)})
	}
	v.Event(term.Event{Kind: term.KindKey, Key: term.KeyEnter})
	s.Clear()
	v.Draw(&f)
}

// dash is the dashboard itself.
func dash(s *draw.Screen, k *ui.Look) {
	d := new(ui.Dash)
	d.Title = "status"
	d.State, d.Word = ui.Done, "healthy"
	for _, v := range []int64{9, 12, 10, 31, 14, 12, 11} {
		d.Spark.Add(v * 1e6)
	}
	d.Value = "11 ms"
	d.Note = "every 2 s"
	t := d.Add([]ui.Col{{Head: "SERVICE"}, {Head: "STATE"}, {Head: "CPU", Right: true}, {Head: "NOTE", Cut: true}}, false)
	t.Inset = 2
	for _, r := range [][4]string{{"api", "up", "12%", "release 41 since this morning"}, {"web", "up", "3%", ""}, {"worker", "down", "0%", "exit status 1, restarted 4 times"}} {
		t.Row()
		for c, v := range r {
			t.Set(c, v)
		}
	}
	f := ui.NewFrame(s, k, 0)
	d.Draw(&f)
}

// rail draws one row of the rail and what stands beside it.
func (p *pen) rail(mark string, ms draw.Style, t string, ts draw.Style) int {
	p.s.Text(0, p.y, mark, ms)
	x := p.words(3, t, ts)
	p.y++
	return x
}

func (p *pen) gap() { p.rail(p.g.Rail, p.t.Border, "", p.t.Text) }
func (p *pen) answered(q, a string) {
	p.rail(p.g.Answered, p.t.OK, q, p.t.Word(p.t.Muted))
	p.rail(p.g.Rail, p.t.Border, a, p.t.Text) // the answer is what is read again, not the question
	p.gap()
}
func (p *pen) title(name string)   { p.rail(p.g.RailTop, p.t.Border, name, bold(p.t.Text)); p.gap() }
func bold(s draw.Style) draw.Style { s.Attr |= draw.Bold; return s }

func question(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	p.title("new app")
	p.answered("Project name", "my-app")
	p.answered("Database", "Postgres")
	p.widget(&ui.Select{Question: "Which region?", Options: regions}, "")
}

var regions = []ui.Option{{Name: "Frankfurt", Note: "12 ms"}, {Name: "Paris", Note: "19 ms"}, {Name: "London", Note: "24 ms"}, {Name: "Virginia", Note: "96 ms"}}

// widget draws w, once the keys were typed: ~ is Esc, ^ is Enter, > is the down key, < is Shift-Tab.
func (p *pen) widget(w ui.Widget, keys string) {
	for _, r := range keys {
		k := term.Key(r)
		switch r {
		case '~':
			k = term.KeyEscape
		case '^':
			k = term.KeyEnter
		case '>':
			k = term.KeyDown
		case '<':
			w.Event(term.Event{Kind: term.KindKey, Key: term.KeyTab, Mod: term.ModShift})
			continue
		}
		w.Event(term.Event{Kind: term.KindKey, Key: k})
	}
	_, h := w.Height(p.w)
	_, rows := p.s.Size()
	h = min(h, rows-p.y)
	f := ui.NewFrame(p.s, p.k, 0)
	f.Draw(w, layout.Rect{Y: p.y, W: p.w, H: h}, true)
	p.y += h
}

func confirm(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	for _, keys := range []string{"y", "~", ""} {
		p.widget(&ui.Confirm{Question: "Deploy web to prod?"}, keys)
		if keys != "" {
			p.gap()
		}
	}
}

func filter(s *draw.Screen, k *ui.Look) {
	opts := append(regions[:4:4], ui.Option{Name: "S\u00e3o Paulo", Note: "210 ms"}, ui.Option{Name: "Paramaribo", Note: "no room left", Off: true}, ui.Option{Name: "Sparta"})
	if k.Glyphs == &ui.ASCII {
		opts[4].Name = "Sao Paulo"
	}
	s1 := &ui.Select{Question: "Which region?", Options: opts}
	p := newPen(s, k)
	p.widget(s1, "/PA>")
}

func refused(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	p.rail(p.g.Warn, p.t.Warn, "Project name", bold(p.t.Text))
	s.Text(0, p.y, p.g.Rail, p.t.Warn)
	s.Text(s.Text(3, p.y, "my app", p.t.Text), p.y, p.g.Caret, p.t.Accent)
	p.y++
	p.rail(p.g.RailEnd, p.t.Warn, "No spaces. Try my-app", p.t.Word(p.t.Warn))
}

func many(s *draw.Screen, k *ui.Look) {
	add := []ui.Option{{Name: "Tests", Note: "runs on every push", On: true}, {Name: "Linter"}, {Name: "Docker image", Note: "42 MB", On: true}, {Name: "Preview deploys"}}
	p := newPen(s, k)
	p.widget(&ui.MultiSelect{Question: "What to add?", Options: add}, ">")
}

// hidden: the mark on an option that is off, which says why; and a choice that a filter hides, counted.
func hidden(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	p.widget(&ui.Select{Question: "Which size?", Options: []ui.Option{{Name: "Small"}, {Name: "Large, dedicated", Note: "not in this region", Off: true}}}, ">")
	p.gap()
	p.widget(&ui.MultiSelect{Question: "What to add?", Options: []ui.Option{{Name: "Tests", On: true}, {Name: "Linter"}, {Name: "Preview deploys"}}}, "/li^")
}

func tooFew(s *draw.Screen, k *ui.Look) {
	add := []ui.Option{{Name: "Tests"}, {Name: "Linter", Note: "needs a licence", Off: true}, {Name: "Docker image"}}
	p := newPen(s, k)
	p.widget(&ui.MultiSelect{Question: "What to add?", Options: add, Min: 1}, "a^")
	p.gap()
	p.widget(&ui.MultiSelect{Question: "What to add?", Options: add, Min: 1}, "^")
}

// refusal is an error that is read as a sentence.
type refusal string

func (r refusal) Error() string { return string(r) }

// newApp is a flow of all kinds of question, the keys typed: what widget takes, and < for the way back.
func newApp() *ui.Flow {
	db := &ui.Select{Question: "Database", Options: []ui.Option{{Name: "Postgres"}, {Name: "SQLite"}, {Name: "None"}}}
	return &ui.Flow{Title: "new app", Steps: []ui.Step{
		{Ask: &ui.Text{Question: "Project name", Check: func(s string) error {
			if strings.Contains(s, " ") {
				return refusal("No spaces. Try my-app")
			}
			return nil
		}}},
		{Ask: db},
		{Ask: &ui.Text{Question: "Database password", Secret: true}, If: func() bool { return db.Chosen() == 0 }},
		{Ask: &ui.Select{Question: "Which region?", Options: regions}},
		{Ask: &ui.MultiSelect{Question: "What to add?", Options: []ui.Option{{Name: "Tests", On: true}, {Name: "Linter", On: true}}}},
		{Ask: &ui.Confirm{Question: "Create it?"}},
	}}
}

func flow(s *draw.Screen, k *ui.Look)        { newPen(s, k).widget(newApp(), "my-app^>^") }
func flowRefused(s *draw.Screen, k *ui.Look) { newPen(s, k).widget(newApp(), "my app^") }
func flowTight(s *draw.Screen, k *ui.Look)   { newPen(s, k).widget(newApp(), "my-app^^hunter2^>^^") }
func flowLeft(s *draw.Screen, k *ui.Look)    { newPen(s, k).widget(newApp(), "my-app^~") }

// workAt is the work after a question, 3 s on its way.
func workAt() (*ui.Work, *ui.Progress, int) {
	const sec = int64(1e9)
	w := &ui.Work{Board: ui.NewMulti()}
	w.Board.End(w.Board.Spin("Write the files", 0, 0), ui.Done, "", sec)
	id := w.Board.Spin("Install packages", 0, sec)
	b := w.Board.Bar("runtime", 18<<20, ui.Bytes, 1, sec)
	b.Cur.Store(13 << 20)
	return w, b, id
}

func (p *pen) work(w *ui.Work) {
	p.answered("Create it?", "Yes")
	p.y-- // the work begins with that row of the rail
	_, h := w.Height(p.w)
	f := ui.NewFrame(p.s, p.k, 3e9)
	f.Draw(w, layout.Rect{Y: p.y, W: p.w, H: h}, true)
}

func working(s *draw.Screen, k *ui.Look) {
	w, _, _ := workAt()
	newPen(s, k).work(w)
}

func worked(s *draw.Screen, k *ui.Look) {
	w, b, id := workAt()
	b.Cur.Store(18 << 20)
	w.Board.Finish(b, ui.Done, "", 3e9)
	w.Board.End(id, ui.Done, "", 3e9)
	w.End(ui.Done, "Created my-app", "cd my-app", "zest dev")
	newPen(s, k).work(w)
}

func workFailed(s *draw.Screen, k *ui.Look) {
	w := &ui.Work{Board: ui.NewMulti()}
	w.Board.End(w.Board.Spin("Install packages", 0, 0), ui.Failed, "no answer", 2e9)
	w.End(ui.Failed, "Nothing was created", "Is the network there?")
	newPen(s, k).work(w)
}

// tooHigh is a board of nine lines in five rows.
func tooHigh(s *draw.Screen, k *ui.Look) {
	m := ui.NewMulti()
	m.SetLook(*k)
	for _, n := range []string{"plan", "fetch", "build", "test", "push", "migrate"} {
		m.End(m.Spin(n, 0, 0), ui.Done, "", 1e9)
	}
	m.End(m.Spin("notify", 0, 0), ui.Failed, "no answer", 1e9)
	m.Spin("web", 0, 1e9)
	m.Spin("worker", 0, 1e9)
	m.Draw(s, 5, 3e9)
}

// bar draws w cells, pct of them full.
func (p *pen) bar(x, w, pct int, st draw.Style) int {
	n := 2 * w * pct / 100
	at := p.s.Fill(x, p.y, n/2, p.g.Full, st)
	if n%2 == 1 {
		at = p.s.Text(at, p.y, p.g.Half, st)
	}
	p.s.Fill(at, p.y, x+w-at, p.g.Empty, p.t.Border)
	return x + w
}

func work(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	p.answered("Region", "Frankfurt")
	x := p.rail(p.g.Spin[2], p.t.Accent, "Installing packages", bold(p.t.Text))
	p.y--
	p.words(x+2, "12/40  3s", p.t.Word(p.t.Muted))
	p.y++
	p.gap()
	for _, r := range []struct {
		n   string
		pct int
	}{{"web", 72}, {"worker", 31}} {
		s.Text(0, p.y, p.g.Rail, p.t.Border)
		s.Text(3, p.y, r.n, p.t.Text)
		x := p.bar(11, min(p.w-11-6, 40), r.pct, p.t.Accent)
		s.Text(x+2, p.y, string([]byte{byte('0' + r.pct/10), byte('0' + r.pct%10), '%'}), p.t.Text)
		p.y++
	}
}

func done(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	for _, r := range []struct {
		g     string
		st    draw.Style
		n, at string
	}{
		{p.g.OK, p.t.OK, "Build", "2.1s"},
		{p.g.OK, p.t.OK, "Upload web", "18.4 MB in 3.0s"},
		{p.g.Warn, p.t.Warn, "Health check", "slow: 1.8s"},
		{p.g.Fail, p.t.Fail, "Start worker", "exit 1"},
		{p.g.Cancelled, p.t.Muted, "Switch traffic", "not run"},
		{p.g.Wait, p.t.Muted, "Clean up", "waiting"},
	} {
		s.Text(0, p.y, r.g, r.st)
		s.Text(3, p.y, r.n, p.t.Text)
		p.words(20, r.at, p.t.Word(p.t.Muted))
		p.y++
	}
	p.y++
	x := s.Text(0, p.y, "error", bold(p.t.Word(p.t.Fail)))
	p.wrap(x+2, "worker stopped: DATABASE_URL is not set", p.t.Text)
	p.wrap(7, "set it, then run the deploy again:", p.t.Word(p.t.Muted))
	p.words(7, "app env set DATABASE_URL=...", bold(p.t.Text))
}

// full is a full screen: two panes, a shared divider, the pane with the keys named by its colour and its weight.

func colours(s *draw.Screen, k *ui.Look) {
	p := newPen(s, k)
	for i, c := range []struct {
		n, g, w string
		st      draw.Style
	}{
		{"accent", p.g.Active, "the one place to look at", p.t.Focus},
		{"ok", p.g.OK, "done", p.t.OK},
		{"warn", p.g.Warn, "needs a look", p.t.Warn},
		{"fail", p.g.Fail, "went wrong", p.t.Fail},
		{"info", p.g.Dot, "for a log's words", p.t.Info},
		{"muted", p.g.Answered, "may be skipped", p.t.Muted},
		{"border", p.g.Rail, "", p.t.Border},
		{"selected", p.g.Pointer, "the row chosen", p.t.Selected},
		{"surface", " ", "a panel over the rest", p.t.Surface},
	} {
		p.y = i
		s.Text(0, i, c.g, c.st)
		s.Text(3, i, c.n, p.t.Text)
		p.words(13, c.w, p.t.Word(c.st))
	}
}
