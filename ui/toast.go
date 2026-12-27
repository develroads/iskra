package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Toast is a widget with short messages over a corner of it, the lower right one where that is free. They take no key and leave by
// themselves; until the first of them is due the program sleeps. They never cover what has the keys: where no corner is free
// they have rows of their own below the widget, up to a third of all, and those there is no room for (a dialog in the way) wait,
// and are shown as long afterwards.
//
//	t := &ui.Toast{W: stack}
//	u := ui.Run(tm, t)
//	u.Do(func() { t.Show(ui.Done, "saved") }) // from any goroutine
type Toast struct {
	W   Widget
	m   [maxToasts]message // the oldest first
	n   int
	hot hot // of this frame
}

const (
	maxToasts = 3
	toastRows = 3
	toastCols = 48
	toastNS   = 4e9 // how long one is shown
	failNS    = 8e9 // and one that says what failed
)

type message struct {
	key   string // what it is about, for ShowFor
	text  string
	st    State
	until int64 // 0: it is not seen yet
	r     layout.Rect
	in    Ease // 0: beyond the edge it comes from, 1: there
	left  bool // that edge is the left one
}

// Show says text, with the mark of st: Done, Failed, or Running for a plain word. Of more than three the oldest goes. The
// widget's own Event may call it; another goroutine does in Full.Do.
func (t *Toast) Show(st State, text string) {
	if t.n == maxToasts {
		t.drop(0)
	}
	t.m[t.n] = message{text: text, st: st}
	t.n++
}

// ShowFor is Show, in place of the message there is about the same thing, if there is one: "saving", then "saved".
func (t *Toast) ShowFor(key string, st State, text string) {
	for i := range t.n {
		if key != "" && t.m[i].key == key {
			t.drop(i)
			break
		}
	}
	t.Show(st, text)
	t.m[t.n-1].key = key
}

func (t *Toast) drop(i int) {
	copy(t.m[i:t.n], t.m[i+1:t.n])
	t.n--
	t.m[t.n] = message{}
}

// Height is W's (Widget).
func (t *Toast) Height(width int) (int, int) { return t.W.Height(width) }

// Event is W's (Widget).
func (t *Toast) Event(ev term.Event) Result {
	if presses(ev) {
		for i := range t.n {
			t.m[i].in.End()
		}
	}
	return t.W.Event(ev)
}

// Keys are W's (Keyed).
func (t *Toast) Keys(dst []Binding) []Binding {
	return keysIn(t.W, dst)
}

// Draw draws W, and the messages that are not over (Widget).
func (t *Toast) Draw(f *Frame) {
	was := f.hot
	t.hot = hot{}
	f.hot = &t.hot
	f.Draw(t.W, layout.Rect{W: f.W, H: f.H}, true)
	for i := t.n - 1; i >= 0; i-- {
		if m := &t.m[i]; m.until != 0 && m.until <= f.Now && f.Ease(&m.in, 0, Soft) == 0 {
			t.drop(i)
		}
	}
	first := t.place(f)
	for i := first - 1; i >= 0; i-- { // its time is over, though it has not left yet, and there is no room: it does not come again
		if u := t.m[i].until; u != 0 && u <= f.Now {
			t.drop(i)
			first--
		}
	}
	if f.hot = was; was != nil { // a Toast round this one
		*was = t.hot
	}
	for i := range t.n {
		m := &t.m[i]
		if i < first {
			m.until = 0
			continue
		}
		if m.until == 0 {
			m.in.Set(0)
			m.until = f.Now + toastNS
			if m.st == Failed {
				m.until = f.Now + failNS
			}
		}
		in := m.in.Value(f.Now) // on its way out
		if m.until > f.Now {
			f.Again(m.until)
			in = f.Ease(&m.in, 1, Slow)
		}
		f.toast(m, in)
	}
}

// place finds room for the messages from first on, the newest: as many as can be.
func (t *Toast) place(f *Frame) (first int) {
	for first = range t.n {
		for corner := range 4 {
			if t.corner(f, first, corner&1 != 0, corner&2 != 0) {
				return first
			}
		}
		rows := 0
		for i := first; i < t.n; i++ {
			rows += t.m[i].r.H
		}
		if rows > f.H/3 || t.hot.over {
			continue
		}
		f.S.FillRect(layout.Rect{W: f.W, H: f.H}, " ", draw.Style{})
		f.Draw(t.W, layout.Rect{W: f.W, H: f.H - rows}, true)
		for i, y := first, f.H-rows; i < t.n; i++ {
			t.m[i].left = false
			t.m[i].r.X, t.m[i].r.Y = max(f.W-t.m[i].r.W-1, 0), y
			y += t.m[i].r.H
		}
		return first
	}
	return t.n
}

// corner puts the messages from first on in a corner, the newest lowest; false: one is outside, or over what has the keys.
func (t *Toast) corner(f *Frame, first int, up, left bool) bool {
	from, to := 0, f.H
	if f.H > 3 { // the names of tabs and the hints stay
		from, to = 1, f.H-1
	}
	rows, ok := 0, true
	for i := first; i < t.n; i++ {
		m := &t.m[i]
		w := min(draw.SafeWidth(m.text)+4, toastCols, f.W)
		m.r = layout.Rect{X: max(f.W-w-1, 0), Y: from + rows, W: w, H: min(wrapRows(m.text, max(w-4, 1)), toastRows)}
		if m.left = left; left {
			m.r.X = min(1, f.W-w)
		}
		rows += m.r.H
	}
	for i := first; i < t.n; i++ {
		r := &t.m[i].r
		if !up {
			r.Y += to - from - rows
		}
		on := *r
		on.X, on.Y = on.X+f.x, on.Y+f.y
		ok = ok && r.Y >= from && r.Y+r.H <= to && on.Intersect(t.hot.r).Empty()
	}
	return ok
}

// toast draws m, in of the way from its edge to its place.
func (f *Frame) toast(m *message, in float64) {
	r, room := m.r, max(m.r.W-4, 1)
	if out := int((1-in)*float64(r.W+1) + 0.5); m.left {
		r.X -= out
	} else {
		r.X += out
	}
	k := &f.Look
	was := f.S.Enter(r)
	panel, ms := k.Theme.Surface, k.Theme.Accent
	g := k.Glyphs.Active
	switch m.st {
	case Done:
		g, ms = k.Glyphs.OK, k.Theme.OK
	case Failed:
		g, ms = k.Glyphs.Fail, k.Theme.Fail
	case Waiting:
		g, ms = k.Glyphs.Wait, k.Theme.Muted
	}
	if panel.Bg == 0 { // no colour to tell it from what is below: reversed
		panel = draw.Style{Attr: draw.Reverse}
		ms = panel
	}
	f.S.Under(panel)
	f.S.FillRect(layout.Rect{W: r.W, H: r.H}, " ", panel)
	f.S.Text(1, 0, g, ms)
	for t, i := m.text, 0; i < r.H; i++ {
		line, rest := breakLine(t, room)
		if i == r.H-1 {
			line = t
		}
		f.Text(3, i, room, line, panel)
		t = rest
	}
	f.S.Leave(was)
}
