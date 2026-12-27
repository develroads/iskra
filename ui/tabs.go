package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Tab is one of a Tabs: its name and what it shows.
type Tab struct {
	Name string
	W    Widget
}

// Tabs is widgets of which one is shown, under a row of their names. What is shown has the keys; what it does not use changes the
// tab: 1 to 9, and [ and ].
//
// A Finished, a GaveUp or a Quit of what is shown is the Tabs' own, and ends the host, as with a Split.
type Tabs struct {
	Tabs []Tab
	// Note, with the mark of State, stands at the row's right end where the names leave room.
	Note  string
	State State

	at, from int      // the tab shown; the first whose name is
	x        [16]span // where the names were drawn, from from on
	nx       int
	turned   Ease // 0: the tab was changed now, 1: it is there
	was, now int  // the tab before, and the one that turned is of
}

type span struct{ a, b int }

// At is the index of the tab shown; Show shows another.
func (t *Tabs) At() int    { return max(min(t.at, len(t.Tabs)-1), 0) }
func (t *Tabs) Show(i int) { t.at = max(min(i, len(t.Tabs)-1), 0) }

const (
	tabNext = 10
	tabPrev = 11
)

var tabKeys = []Binding{
	{Keys: [4]Stroke{{Key: '1'}}, Act: 1, Hint: Hint{"1-9", "tab"}},
	{Keys: [4]Stroke{{Key: '2'}}, Act: 2}, {Keys: [4]Stroke{{Key: '3'}}, Act: 3}, {Keys: [4]Stroke{{Key: '4'}}, Act: 4},
	{Keys: [4]Stroke{{Key: '5'}}, Act: 5}, {Keys: [4]Stroke{{Key: '6'}}, Act: 6}, {Keys: [4]Stroke{{Key: '7'}}, Act: 7},
	{Keys: [4]Stroke{{Key: '8'}}, Act: 8}, {Keys: [4]Stroke{{Key: '9'}}, Act: 9},
	{Keys: [4]Stroke{{Key: ']'}, {Key: term.KeyPageDown, Mod: term.ModCtrl}}, Act: tabNext, Hint: Hint{"]", "next tab"}, More: true},
	{Keys: [4]Stroke{{Key: '['}, {Key: term.KeyPageUp, Mod: term.ModCtrl}}, Act: tabPrev, Hint: Hint{"[", "tab before"}, More: true},
}

var tabRange = [...]string{"1-2", "1-3", "1-4", "1-5", "1-6", "1-7", "1-8", "1-9"}

// Height is the names and the most any tab needs (Widget).
func (t *Tabs) Height(width int) (int, int) {
	least, want := 0, 0
	for i := range t.Tabs {
		l, w := t.Tabs[i].W.Height(width)
		least, want = max(least, l), max(want, w)
	}
	return least + 1, want + 1
}

func (t *Tabs) width(a, b int) (n int) {
	for i := a; i <= b; i++ {
		n += draw.SafeWidth(t.Tabs[i].Name) + 2
	}
	return n
}

// Draw draws the names, and the tab shown below them (Widget).
func (t *Tabs) Draw(f *Frame) {
	if len(t.Tabs) == 0 {
		return
	}
	t.Show(t.at)
	t.names(f)
	f.Draw(t.Tabs[t.at].W, layout.Rect{Y: 1, W: f.W, H: f.H - 1}, true)
	if t.now != t.at {
		if t.turned.on {
			t.turned.Set(0)
		}
		t.was, t.now = t.now, t.at
	}
	if p := f.light(&t.turned, 1, Soft); p < 1 {
		t.turn(f, p)
	}
}

// turn is the light of a change: the new tab comes in from the side of the one before, whose name cools.
func (t *Tabs) turn(f *Frame, p float64) {
	if i := t.was - t.from; i >= 0 && i < t.nx {
		f.heat(t.x[i].a, 0, t.x[i].b-t.x[i].a, 1-p)
	}
	const strips = 8
	for i := range strips {
		k := i
		if t.was > t.at {
			k = strips - 1 - i
		}
		a, b := f.W*i/strips, f.W*(i+1)/strips
		f.arrive(layout.Rect{X: a, Y: 1, W: b - a, H: f.H - 1}, min(p*2-float64(k)/strips, 1))
	}
}

func (t *Tabs) names(f *Frame) {
	k, last, room := &f.Look, len(t.Tabs)-1, f.W-2
	t.from = max(min(t.from, t.at), t.at-len(t.x)+1, 0)
	for t.from < t.at && t.width(t.from, t.at) > room {
		t.from++
	}
	for t.from > 0 && last-t.from+1 < len(t.x) && t.width(t.from-1, last) <= room {
		t.from--
	}
	x := 1
	if t.from > 0 {
		f.S.Text(0, 0, k.Glyphs.More, k.Theme.Word(k.Theme.Muted))
	}
	t.nx = 0
	for i := t.from; i <= last; i++ {
		w := draw.SafeWidth(t.Tabs[i].Name) + 2
		if i == t.at {
			w = min(w, f.W-1-x)
		}
		if x+w > f.W-1 || t.nx == len(t.x) {
			f.S.Text(f.W-1, 0, k.Glyphs.More, k.Theme.Word(k.Theme.Muted))
			return
		}
		st := k.Theme.Word(k.Theme.Muted)
		if i == t.at {
			st = k.Theme.Selected
			st.Attr |= draw.Bold
			f.S.Fill(x, 0, w, " ", st)
		}
		f.Text(x+1, 0, w-2, t.Tabs[i].Name, st)
		t.x[t.nx] = span{x, x + w}
		t.nx++
		x += w
	}
	if w := draw.SafeWidth(t.Note); w > 0 && x+w+4 <= f.W {
		x = dot(f.S, k, f.W-w-3, 0, t.State)
		f.S.Text(x+1, 0, t.Note, k.Theme.Text)
	}
}

// Keys are those of the tab shown, and the tabs' (Keyed).
func (t *Tabs) Keys(dst []Binding) []Binding {
	if len(t.Tabs) == 0 {
		return dst
	}
	dst = keysIn(t.Tabs[t.At()].W, dst)
	if n := min(len(t.Tabs), 9); n > 1 {
		at := len(dst)
		dst = append(append(dst, tabKeys[:n]...), tabKeys[9:]...)
		dst[at].Hint.Key = tabRange[n-2]
	}
	return dst
}

// Event gives ev to the tab shown, and changes the tab (Widget).
func (t *Tabs) Event(ev term.Event) Result {
	if len(t.Tabs) == 0 {
		return Ignored
	}
	t.Show(t.at) // the program may have taken tabs away since the last frame
	if presses(ev) {
		t.turned.End()
	}
	w := t.Tabs[t.at].W
	if ev.Kind == term.KindMouse {
		if ev.Y == 0 && ev.Type == term.Press { // (a release there may end a drag that began below)
			for i, s := range t.x[:t.nx] {
				if ev.Button == 0 && ev.X >= s.a && ev.X < s.b {
					t.Show(t.from + i)
				}
			}
			return Used
		}
		ev.Y--
		return w.Event(ev)
	}
	if res := w.Event(ev); res != Ignored {
		return res
	}
	act, ok := Match(tabKeys, ev)
	n := len(t.Tabs)
	switch {
	case !ok || act <= 9 && act > n:
		return Ignored
	case act == tabNext:
		t.at = (t.at + 1) % n
	case act == tabPrev:
		t.at = (t.at + n - 1) % n
	default:
		t.at = act - 1
	}
	return Used
}
