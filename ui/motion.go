package ui

import (
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// How long things move. What a key does is there in the next frame, whole: what moves is the light it leaves behind, or something
// that takes no key.
const (
	Quick = 80 * time.Millisecond  // a small thing goes
	Soft  = 160 * time.Millisecond // light follows the mark; something steps back, or comes
	Slow  = 240 * time.Millisecond // light runs along a line, or over a whole screen
)

// Ease is a value on its way to another, fast at first and then slower, from wherever it is when the way changes. The zero
// Ease is at the first value it is given. It is drawn with Frame.Ease.
type Ease struct {
	from, to float64
	at       int64 // when it set out
	d        int64
	on       bool // it has a value
}

// Set puts it at v at once.
func (e *Ease) Set(v float64) { *e = Ease{from: v, to: v, on: true} }

// End puts it where it was going: what a key does to a movement in its way.
func (e *Ease) End() {
	if e.on {
		e.Set(e.to)
	}
}

// send sends it to v, to be there after d.
func (e *Ease) send(v float64, now int64, d time.Duration) {
	if !e.on {
		e.Set(v)
	} else if e.to != v {
		*e = Ease{from: e.Value(now), to: v, at: now, d: int64(d), on: true}
	}
}

// Value is where it is at the time now.
func (e *Ease) Value(now int64) float64 {
	t := now - e.at
	if t >= e.d {
		return e.to
	}
	k := 1 - float64(max(t, 0))/float64(e.d)
	return e.to + (e.from-e.to)*k*k*k
}

// Ease sends e to the value to, to be there after d, and is where it is in this frame. While it is on its way it asks for the next
// one; once there, for none. With reduced motion it is there at once.
//
//	x := f.Ease(&w.x, float64(w.want), ui.Soft)
func (f *Frame) Ease(e *Ease, to float64, d time.Duration) float64 {
	if !f.Look.Motion {
		e.Set(to)
	}
	e.send(to, f.Now, d)
	v := e.Value(f.Now)
	if v != to {
		f.Again(f.Now + frameNS)
	}
	return v
}

// light is Ease for what only colours tell: where there are none between, it is there at once. Its last hundredths are not seen: it ends
// when little is left. And a colour that goes (Soft) looks the same at 30 frames a second as one that runs (Slow) does at 60.
func (f *Frame) light(e *Ease, to float64, d time.Duration) float64 {
	if !f.Look.Motion || !f.Look.lit() {
		e.Set(to)
	}
	e.send(to, f.Now, d)
	v := e.Value(f.Now)
	if left := v - to; max(left, -left) <= 0.03*max(e.from-to, to-e.from) {
		e.Set(to)
		return to
	}
	next := f.Now + frameNS
	if d < Slow {
		next += frameNS
	}
	f.Again(next)
	return v
}

// Tint takes the colours of what is drawn in r k of the way to those of st, where the terminal has colours between: a glow over
// it, or one that goes. Elsewhere it does nothing, so it is never all that tells something. Words on a button's ground keep theirs.
func (f *Frame) Tint(r layout.Rect, st draw.Style, k float64) { f.Look.tint(f.S, r, st, k) }

// lit is whether there are colours between: 24 bits, and a background that is known. (A terminal with ASCII alone is spared them.)
func (k *Look) lit() bool { return k.Ground != 0 && k.Theme != nil && k.Glyphs != &ASCII }

func (k *Look) tint(s *draw.Screen, r layout.Rect, st draw.Style, by float64) {
	if t := k.Theme; k.lit() {
		s.Blend(r, st, draw.Style{Fg: t.Text.Fg, Bg: k.Ground}, by, [3]draw.Color{t.Button.Bg, t.Danger.Bg, t.Quiet.Bg})
	}
}

// dark is whether t, in 24-bit colour, is one for a dark background: its words are light.
func (t *Theme) dark() bool { return t.Text.Fg&0x808080 != 0 }

// spark is the hottest there is: the accent for words, brighter, or on a light ground darker. So it is read wherever that is.
func (k *Look) spark() draw.Style {
	to := draw.Color(rgb | 0xffffff)
	if !k.Theme.dark() {
		to = rgb | 0x401800
	}
	return draw.Style{Fg: draw.Mix(k.Theme.Focus.Fg, to, 0.5)}
}

// ember is the tone of what was there a moment ago: v is 1 as it is left, and 0 once it is cold (0: no tone is left).
func (k *Look) ember(v float64) draw.Color {
	if i := int((1 - v) * 6); v > 0 && k.lit() {
		return k.Theme.Embers[min(i, 5)]
	}
	return 0
}

// arrive draws what is new in r, k of the way from quiet to its own colours, hot at first: never quieter than the quietest words there
// are. It goes in five steps: a large part of the screen changes that often and no more.
func (f *Frame) arrive(r layout.Rect, k float64) {
	if k = float64(int(k*5)) / 5; k <= 0 {
		f.Tint(r, draw.Style{Fg: f.Look.Theme.Faint.Fg}, 1)
	} else if k < 1 {
		f.Tint(r, f.Look.spark(), 0.8*(1-k))
	}
}

// presses is whether ev is a key that goes down: it ends what moves.
func presses(ev term.Event) bool { return ev.Kind == term.KindKey && ev.Type != term.Release }

// comes brings a first frame in: a warm light goes over it from the top.
func (f *Frame) comes(e *Ease) {
	p := f.light(e, 1, Slow)
	if p == 1 {
		return
	}
	band := max(float64(f.H)/2, 6)
	for y := range f.H {
		f.arrive(layout.Rect{Y: y, W: f.W, H: 1}, min((p*(float64(f.H)+band)-float64(y))/band, 1))
	}
}

// heat is the warmth of the row where the mark stands (k 1) or stood: from its edge, in w cells from x on, it cools to the other end.
func (f *Frame) heat(x, y, w int, k float64) {
	g := &f.Look.Theme.Glow
	if g[0] == 0 || !f.filled() {
		return
	}
	for i, bg := range g {
		from := w * i / len(g)
		f.S.Blend(layout.Rect{X: x + from, Y: y, W: w*(i+1)/len(g) - from, H: 1}, draw.Style{Bg: bg}, draw.Style{Bg: f.Look.Ground}, k, [3]draw.Color{})
	}
}

// trail draws what cools behind a mark that is at the place at, over the places from from to to, of which the first is drawn in row y and
// each next one a row below: w cells from x on. e is on its way after the mark. mark is where a row's own mark is, 0: at its edge.
func (f *Frame) trail(e *Ease, at, from, to, x, y, w, mark int) {
	n := f.light(e, float64(at), Soft) - float64(at)
	if n == 0 {
		return
	}
	way := 1
	if n < 0 {
		n, way = -n, -1
	}
	n = min(n, 5) // a long way is a short light: few rows change
	for d := 1; float64(d) < n+0.5; d++ {
		i, g := at+way*d, (1-float64(d)/(n+0.5))*min(n, 1)
		if i < from || i >= to {
			continue
		}
		y := y + i - from
		f.heat(x, y, w, g)
		if g = min(1.5*g, 1); mark > 0 {
			f.Tint(layout.Rect{X: mark, Y: y, W: 1, H: 1}, draw.Style{Fg: f.Look.ember(g)}, 1)
		} else {
			f.edge(x, y, g)
		}
	}
}

// edge is the edge of a row or a pane that was marked, as warm as v: nothing where a theme has no panes with an edge, or no tones for it.
func (f *Frame) edge(x, y int, v float64) {
	if c := f.Look.ember(v); c != 0 && f.filled() {
		f.S.FillOver(layout.Rect{X: x, Y: y, W: 1, H: 1}, f.Look.Glyphs.Edge, draw.Style{Fg: c})
	}
}

// glow is a light of the strength g on row y at the column at, less to both sides, between the columns lo and hi.
func (k *Look) glow(s *draw.Screen, at, lo, hi, y int, g float64) {
	for d := -3; d <= 3; d++ {
		if x := at + d; x >= lo && x < hi {
			k.tint(s, layout.Rect{X: x, Y: y, W: 1, H: 1}, k.spark(), g*(1-float64(max(d, -d))/4))
		}
	}
}

// runs is a light on its way down the rail from row a to row b, p of it: the point, and what glows behind it.
func (f *Frame) runs(a, b int, p float64) {
	at := a + int(p*float64(b-a+3))
	for d := 0; p < 1 && d < 3; d++ {
		if y := at - d; y >= a && y <= b {
			f.Tint(layout.Rect{Y: y, W: 1, H: 1}, f.Look.spark(), 1-float64(d)/3)
		}
	}
}
