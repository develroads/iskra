package ui

import (
	"strings"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Viewport shows a text larger than its place, and scrolls it both ways.
//
// While it is on the screen it is changed in Full.Do.
type Viewport struct {
	Wrap   bool // lines are broken at words to the width, and nothing is sideways; the place stays when that changes
	NoFoot bool // no last row with the place and the hints: the program shows Keys

	text   string
	lines  []int // where each begins, and the end
	wide   int   // the widest
	top    int
	left   int
	cols   int // the view's, last time
	page   int
	laid   int     // the width broken is for, 0: the lines are not broken
	broken []piece // the rows they are broken into
	from   piece   // where the first row in view begins; kept while only the width changes
}

// piece is a row of a broken line: its line, and where in the text it begins.
type piece struct{ line, at int }

const (
	viewUp = iota + 1
	viewDown
	viewPageUp
	viewPageDown
	viewFirst
	viewLast
	viewLeft
	viewRight
)

// sideStep is how many columns a key goes sideways.
const sideStep = 8

// The last two count only where the text is wider than the view.
var viewKeys = []Binding{
	{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: 'p', Mod: term.ModCtrl}}, Act: viewUp, Hint: Hint{"↑↓", "scroll"}},
	{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'j'}, {Key: 'n', Mod: term.ModCtrl}}, Act: viewDown},
	{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: viewPageUp},
	{Keys: [4]Stroke{{Key: term.KeyPageDown}, {Key: ' '}}, Act: viewPageDown},
	{Keys: [4]Stroke{{Key: term.KeyHome}, {Key: 'g'}}, Act: viewFirst},
	{Keys: [4]Stroke{{Key: term.KeyEnd}, {Key: 'G'}}, Act: viewLast},
	{Keys: [4]Stroke{{Key: term.KeyLeft}, {Key: 'h'}}, Act: viewLeft, Hint: Hint{"h/l", "sideways"}},
	{Keys: [4]Stroke{{Key: term.KeyRight}, {Key: 'l'}}, Act: viewRight},
}

// SetText shows t, which may come from outside, line by line from its first; a tab goes to the next eighth column.
// The place stays where it was, as far as there is text.
func (v *Viewport) SetText(t string) {
	t = strings.TrimSuffix(t, "\n")
	v.lines, v.wide = append(v.lines[:0], 0), 0
	var b strings.Builder
	for line := range strings.SplitSeq(t, "\n") {
		line = strings.TrimSuffix(line, "\r")
		w := 0
		for {
			i := strings.IndexByte(line, '\t')
			part := line
			if i >= 0 {
				part = line[:i]
			}
			b.WriteString(part)
			w += draw.SafeWidth(part)
			if i < 0 {
				break
			}
			for n := 8 - w%8; n > 0; n-- {
				b.WriteByte(' ')
				w++
			}
			line = line[i+1:]
		}
		v.wide = max(v.wide, w)
		v.lines = append(v.lines, b.Len())
	}
	v.text = b.String()
	if v.laid > 0 {
		v.lay(v.laid)
		v.from = v.piece(v.top)
	}
}

// fit breaks the lines for a view w columns wide, or no longer, and finds the place again.
func (v *Viewport) fit(w int) {
	if w = max(w, 1); !v.Wrap {
		w = 0
	}
	if w == v.laid {
		return
	}
	if v.laid == 0 {
		if v.from = (piece{line: v.top}); len(v.lines) > 0 {
			v.from.at = v.lines[min(v.top, len(v.lines)-1)]
		}
	}
	if v.lay(w); w == 0 {
		v.top = v.from.line
		return
	}
	v.top = 0
	for i, p := range v.broken {
		if p.line > v.from.line || p.line == v.from.line && p.at > v.from.at {
			break
		}
		v.top = i
	}
}

// lay breaks the lines at words for w columns; the spaces there are the row's before.
func (v *Viewport) lay(w int) {
	v.laid, v.broken = w, v.broken[:0]
	if w == 0 || len(v.lines) == 0 {
		return
	}
	for i := range v.lines[1:] {
		at, end := v.lines[i], v.lines[i+1]
		for {
			v.broken = append(v.broken, piece{i, at})
			_, rest := breakLine(v.text[at:end], w)
			if rest == "" {
				break
			}
			at = end - len(rest)
		}
	}
}

func (v *Viewport) piece(i int) piece {
	if len(v.broken) == 0 {
		return piece{}
	}
	return v.broken[min(i, len(v.broken)-1)]
}

// row is what stands in row i.
func (v *Viewport) row(i int) string {
	if v.laid == 0 {
		return v.text[v.lines[i]:v.lines[i+1]]
	}
	p := v.broken[i]
	end := v.lines[p.line+1]
	if i+1 < len(v.broken) && v.broken[i+1].line == p.line {
		end = v.broken[i+1].at
	}
	return strings.TrimRight(v.text[p.at:end], " ")
}

// side is whether there is more at the sides.
func (v *Viewport) side() bool { return v.laid == 0 && v.wide > v.cols }

// Keys is what the keys do now: none, where all is in view (Keyed).
func (v *Viewport) Keys(dst []Binding) []Binding { return append(dst, v.keys()...) }

func (v *Viewport) keys() []Binding {
	switch n := len(viewKeys); {
	case v.side():
		return viewKeys
	case v.rows() > v.page:
		return viewKeys[:n-2]
	}
	return nil
}

func (v *Viewport) rows() int {
	if v.laid > 0 {
		return len(v.broken)
	}
	return max(len(v.lines)-1, 0)
}

// Height is the text's rows and the foot (Widget).
func (v *Viewport) Height(width int) (int, int) {
	v.fit(width)
	h := v.rows()
	if v.NoFoot {
		return 1, max(h, 1)
	}
	return 2, max(h, 1) + 1
}

func (v *Viewport) clamp() {
	v.top = max(min(v.top, v.rows()-v.page), 0)
	v.left = max(min(v.left, v.wide-v.cols), 0)
	if v.laid > 0 {
		v.left = 0
	}
}

// Draw draws the part in view (Widget).
func (v *Viewport) Draw(f *Frame) {
	v.page = f.H
	foot := !v.NoFoot && f.H > 1
	if foot {
		v.page--
	}
	v.cols = f.W
	v.fit(f.W)
	v.clamp()
	was := f.S.Enter(layout.Rect{W: f.W, H: v.page})
	for y := range min(v.page, v.rows()-v.top) {
		f.Text(-v.left, y, f.W+v.left, v.row(v.top+y), f.Look.Theme.Text)
	}
	f.S.Leave(was)
	if !foot {
		return
	}
	x := 1
	if v.rows() > v.page || v.side() {
		var a [64]byte
		b := AppendCount(a[:0], int64(min(v.top+1, v.rows())))
		b = AppendCount(append(b, '-'), int64(min(v.top+v.page, v.rows())))
		b = AppendCount(append(b, " of "...), int64(v.rows()))
		if v.left > 0 {
			b = AppendCount(append(b, ", column "...), int64(v.left+1))
		}
		x = f.note(x, f.H-1, b)
	}
	if f.Focus {
		f.dotHints(x, f.H-1, v.keys())
	}
}

// Event takes the keys of Keys and the wheel (Widget).
func (v *Viewport) Event(ev term.Event) Result {
	act := 0
	if ev.Kind == term.KindMouse {
		if ev.Type != term.Press || ev.Button < 64 || ev.Button > 67 {
			return Ignored
		}
		switch ev.Button {
		case 64:
			v.top -= wheel
		case 65:
			v.top += wheel
		case 66:
			act = viewLeft
		case 67:
			act = viewRight
		}
	} else {
		ok := false
		if act, ok = Match(v.keys(), ev); !ok {
			return Ignored
		}
	}
	switch act {
	case viewUp:
		v.top--
	case viewDown:
		v.top++
	case viewPageUp:
		v.top -= v.page
	case viewPageDown:
		v.top += v.page
	case viewFirst:
		v.top = 0
	case viewLast:
		v.top = v.rows()
	case viewLeft:
		v.left -= sideStep
	case viewRight:
		v.left += sideStep
	}
	v.clamp()
	v.from = v.piece(v.top)
	return Used
}
