package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Group is widgets that share the keys: one has the focus, and Tab and Shift-Tab move it, in the order given. The
// program lays them out: its own Draw calls the group's for each, with its rectangle.
type Group struct {
	// Inner: the group is a widget of another. Tab past its last, and Shift-Tab before its first, is then the outer
	// group's; otherwise it goes round.
	Inner bool
	w     []Widget
	at    int
	was   []place
	held  int // 1 + the widget a button was pressed in, until it is let go; 0: none
}

// place is where a widget was drawn last, for the mouse; now: in this frame, or the one before if none drew it yet.
type place struct {
	r   layout.Rect
	now bool
}

// NewGroup is a group of w, the first with the focus.
func NewGroup(w ...Widget) *Group { return &Group{w: w, was: make([]place, len(w))} }

// Focus is the index of the widget that has the keys; SetFocus gives them to another.
func (g *Group) Focus() int     { return g.at }
func (g *Group) SetFocus(i int) { g.at = min(max(i, 0), len(g.w)-1) }

// Draw draws the widget i in the part r of f.
func (g *Group) Draw(f *Frame, i int, r layout.Rect) {
	if g.was[i].now { // drawn already: a new frame, and what it leaves out is not there for the mouse
		g.fresh()
	}
	g.show(f, i, r)
}

func (g *Group) show(f *Frame, i int, r layout.Rect) {
	g.was[i] = place{r, true}
	f.Draw(g.w[i], r, i == g.at)
}

func (g *Group) fresh() {
	for k := range g.was {
		g.was[k].now = false
	}
}

// Keys are those of the widget with the focus, and Tab (Keyed).
func (g *Group) Keys(dst []Binding) []Binding {
	if len(g.w) == 0 {
		return dst
	}
	dst = keysIn(g.w[g.at], dst)
	if len(g.w) > 1 {
		dst = append(dst, tabs...)
	}
	return dst
}

// Event gives ev to the widget with the focus; Tab and Shift-Tab, where it does not use them, move the focus. The mouse
// goes to the widget below it; a button pressed there, not the wheel, gives it the focus, and the mouse until it is let go, also
// outside it.
func (g *Group) Event(ev term.Event) Result {
	if len(g.w) == 0 {
		return Ignored
	}
	if ev.Kind == term.KindMouse {
		if i := g.held - 1; i >= 0 && ev.Type != term.Press {
			if ev.Type == term.Release {
				g.held = 0
			}
			if !g.was[i].now {
				return Ignored
			}
			ev.X, ev.Y = ev.X-g.was[i].r.X, ev.Y-g.was[i].r.Y
			return g.w[i].Event(ev)
		}
		g.held = 0
		for i := len(g.w) - 1; i >= 0; i-- {
			if r := g.was[i].r; g.was[i].now && r.Contains(ev.X, ev.Y) {
				if ev.Type == term.Press && ev.Button < 3 {
					g.at, g.held = i, i+1
				}
				ev.X, ev.Y = ev.X-r.X, ev.Y-r.Y
				return g.w[i].Event(ev)
			}
		}
		return Ignored
	}
	if res := g.w[g.at].Event(ev); res != Ignored {
		return res
	}
	act, ok := Match(tabs, ev)
	if !ok {
		return Ignored
	}
	at := (g.at + act + len(g.w)) % len(g.w)
	if out := at != g.at+act; out && g.Inner {
		g.at = at // where the focus is when it comes back round
		return Ignored
	}
	g.at = at
	return Used
}

var tabs = []Binding{
	{Keys: [4]Stroke{{Key: term.KeyTab}}, Act: 1, Hint: Hint{"tab", "pane"}},
	{Keys: [4]Stroke{{Key: term.KeyTab, Mod: term.ModShift}}, Act: -1},
}

// maxLayers is a Stack's room, as Push has it.
const maxLayers = 8

// Stack is a widget with others over it (a dialog, the help): the one put on last is on top and has every key. It is a
// Widget: the program runs the stack.
type Stack struct {
	Base Widget
	// Hints: the last row shows the keys of what has them now, and ? lists them all, both made of the tables the keys go by
	// (Keyed). Those then show none of their own. While the widget with the keys is not Keyed, neither is shown.
	Hints bool
	over  [maxLayers]layer
	n     int
	drawn int       // how many of over a frame has shown
	keys  []Binding // the hints', of the last frame (its room kept)
	list  keyList
	help  Dialog
	held  *Bound // Frame.held, of the last frame
	told  bool   // Frame.told, of the last frame: another Stack shows the hints and has the help
	back  Ease   // how far what is under the top one has stepped back
}

type layer struct {
	w    Widget
	at   layout.Rect
	done func(Result)
}

// Push puts w on top; once it ends it is taken off and done, unless nil, told how: Finished, or GaveUp (also for Quit). Keys that come before a frame
// showed w are dropped: they were not meant for it. It says false, and does nothing, when 8 are on.
func (s *Stack) Push(w Widget, done func(Result)) bool {
	if s.n == maxLayers {
		return false
	}
	s.over[s.n] = layer{w: w, done: done}
	s.n++
	return true
}

// Len is how many widgets are over the base.
func (s *Stack) Len() int { return s.n }

// Height is the base's, or what the tallest over it needs.
func (s *Stack) Height(width int) (int, int) {
	least, want := s.Base.Height(width)
	for i := range s.n {
		l, w := s.over[i].w.Height(max(panelWidth(width)-4, 1))
		least, want = max(least, l+2), max(want, w+2)
	}
	if s.Hints {
		least, want = least+1, want+1
	}
	return least, want
}

func panelWidth(cols int) int {
	if w := min(cols-4, 64); w >= 20 {
		return w
	}
	return cols
}

// Draw draws the base, what is over it, and the hints (Widget).
func (s *Stack) Draw(f *Frame) {
	h := f.H
	s.told, s.held = f.told, f.held
	show := s.Hints && !s.told && h > 2
	if show {
		f.H--
	}
	f.told = s.told || s.Hints
	s.layers(f)
	if f.H, f.told = h, s.told; show { // after what they are of: what works may depend on its room
		s.hints(f)
	}
}

// top is what has the keys.
func (s *Stack) top() Widget {
	if s.n > 0 {
		return s.over[s.n-1].w
	}
	return s.Base
}

func (s *Stack) hints(f *Frame) {
	s.keys = keysOf(s.top(), s.keys[:0])
	w, help := f.W, !has(s.keys, helpKeys[0].Keys[0])
	s.keys = s.behind(s.keys)
	if s.top() != Widget(&s.help) && w > 12 && help {
		f.W = w - 1
		f.Hints(w-1-helpWidth, f.H-1, helpKeys[:])
		f.W = w - helpWidth - 3
	}
	n := 0
	for i := range s.keys {
		if b := s.keys[i]; b.Hint.Word != "" && !b.More {
			s.keys[n] = b
			n++
		}
	}
	f.Hints(1, f.H-1, s.keys[:n])
	f.W = w
}

// behind appends the keys of what holds the stack, which come to it while nothing is over the base.
func (s *Stack) behind(b []Binding) []Binding {
	if s.n == 0 {
		for h := s.held; h != nil; h = h.up {
			n := len(b)
			b = append(b, h.Bind...)
			named(b, n)
		}
	}
	return b
}

// Keys are those of what is on top, which then has every key, or of the base (Keyed).
func (s *Stack) Keys(dst []Binding) []Binding {
	dst = keysIn(s.top(), dst)
	if s.Hints && !s.told {
		dst = append(dst, helpKeys[:]...)
	}
	if s.n > 0 {
		dst = append(dst, anyKey[:]...)
	}
	return dst
}

func (s *Stack) layers(f *Frame) {
	all := layout.Rect{W: f.W, H: f.H}
	f.Draw(s.Base, all, s.n == 0)
	back := 0.0
	if s.n > 0 {
		back = 1
	}
	if s.drawn == 0 && back == 1 && !s.back.on { // a dialog there from the beginning
		s.back.Set(0)
	}
	back = f.light(&s.back, back, Soft)
	veil, step := f.Look.Theme.Veil, float64(int(back*4))/4 // four steps: all of the screen changes with each
	if s.n == 0 {
		f.Tint(all, draw.Style{Fg: veil.Fg}, step)
	}
	for i := range s.n {
		l := &s.over[i]
		w := panelWidth(f.W)
		_, h := l.w.Height(max(w-4, 1))
		h = min(h+2, f.H)
		r := layout.Rect{X: (f.W - w) / 2, Y: (f.H - h) / 2, W: w, H: h}
		l.at = layout.Rect{X: r.X + 2, Y: r.Y + 1, W: r.W - 4, H: r.H - 2}
		if l.at.H <= 0 || l.at.W <= 0 { // no room for its edge
			l.at = r
		}
		k := f.Look
		was := f.S.Enter(layout.Rect{W: f.W, H: f.H})
		if f.S.Whole(r); i < s.n-1 {
		} else if back < 1 { // all of the rest steps back
			f.Tint(all, draw.Style{Fg: veil.Fg}, step)
		} else {
			f.S.Restyle(all, veil)
		}
		f.S.Under(k.Theme.Surface)
		f.S.FillRect(r, " ", k.Theme.Surface)
		if edge := l.at != r; edge && (k.Theme.Surface.Bg == 0 || !f.S.Color) { // no colour to tell the panel by: a box
			f.box(r)
		} else if edge && f.filled() { // panes have its colour in their titles: an edge tells it from them
			st := k.Theme.Accent
			if d, ok := l.w.(*Dialog); ok {
				if y, ok := d.W.(interface{ harms() bool }); ok && y.harms() {
					st = k.Theme.Fail
				}
			}
			for y := r.Y; y < r.Y+r.H; y++ {
				f.S.Text(r.X, y, k.Glyphs.Edge, st)
			}
		}
		top, hot := i == s.n-1, f.hot
		if hot != nil && top {
			hot.r, hot.over = layout.Rect{X: f.x + r.X, Y: f.y + r.Y, W: r.W, H: r.H}, true
		}
		at := f.slot
		f.slot = nil // the pane's is not a dialog's
		f.held = nil // no key goes past the panel
		f.hot = nil  // all of the panel, not only a part of what is in it
		f.Draw(l.w, l.at, top)
		f.hot, f.held, f.slot = hot, s.held, at
		f.S.Leave(was)
	}
	s.drawn = s.n
}

// box draws a frame along r's edge.
func (f *Frame) box(r layout.Rect) {
	g, st := f.Look.Glyphs, f.Look.Theme.Border
	x, y := r.X+r.W-1, r.Y+r.H-1
	f.S.Fill(r.X, r.Y, r.W, g.Line, st)
	f.S.Fill(r.X, y, r.W, g.Line, st)
	for i := r.Y + 1; i < y; i++ {
		f.S.Text(r.X, i, g.Rail, st)
		f.S.Text(x, i, g.Rail, st)
	}
	f.S.Text(r.X, r.Y, g.RailTop, st)
	f.S.Text(x, r.Y, g.TopRight, st)
	f.S.Text(r.X, y, g.RailEnd, st)
	f.S.Text(x, y, g.EndRight, st)
}

// Event gives ev to what is on top (Widget).
func (s *Stack) Event(ev term.Event) Result {
	if presses(ev) {
		s.back.End()
	}
	if s.n == 0 {
		res := s.Base.Event(ev)
		if res == Ignored {
			res = s.ask(ev)
		}
		return res
	}
	if s.drawn < s.n {
		return Used
	}
	i := s.n - 1
	l := &s.over[i]
	if ev.Kind == term.KindMouse {
		if !l.at.Contains(ev.X, ev.Y) {
			return Used
		}
		ev.X, ev.Y = ev.X-l.at.X, ev.Y-l.at.Y
	}
	res := l.w.Event(ev)
	if res == Ignored {
		s.ask(ev)
	}
	if res == Quit { // it leaves what is on top, not the program
		res = GaveUp
	}
	if res == Finished || res == GaveUp {
		done := l.done
		s.drop(i) // not the last, where its Event pushed another
		if done != nil {
			done(res) // it may push the next
		}
	}
	return Used
}

// drop takes out the layer i.
func (s *Stack) drop(i int) {
	copy(s.over[i:s.n], s.over[i+1:s.n])
	s.n--
	s.over[s.n] = layer{}
	s.drawn = min(s.drawn, i) // what is above it comes with the next frame
}

// ask puts the help on top where ev is its key, and nothing below had a use for it.
func (s *Stack) ask(ev term.Event) Result {
	if _, ok := Match(helpKeys[:], ev); !ok || !s.Hints || s.told {
		return Ignored
	}
	s.list.b, s.list.top = s.behind(keysOf(s.top(), s.list.b[:0])), 0
	if s.list.lines() == 0 {
		return Ignored
	}
	for i := range s.n { // there already, under a dialog: now on top
		if s.over[i].w == Widget(&s.help) {
			s.drop(i)
			break
		}
	}
	s.help = Dialog{Title: "Keys", W: &s.list}
	s.Push(&s.help, nil)
	return Used
}
