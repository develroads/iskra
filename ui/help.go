package ui

import (
	"strconv"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

var helpKeys = [...]Binding{{Keys: [4]Stroke{{Key: '?'}}, Hint: Hint{"?", "help"}}}

const helpWidth = len("? help")

// anyKey stands for the keys of a widget that does not tell them.
var anyKey = [...]Binding{{all: true}}

// keysIn appends w's keys, as far as they are known.
func keysIn(w Widget, dst []Binding) []Binding {
	if k, ok := w.(Keyed); ok {
		return k.Keys(dst)
	}
	return append(dst, anyKey[:]...)
}

// keysOf appends w's keys to b, those without a word whose first an earlier table takes: it never comes to them.
func keysOf(w Widget, b []Binding) []Binding {
	b = keysIn(w, b)
	named(b, 0)
	return b
}

// named takes the words from those of b, from the i-th on, whose first key an earlier one has.
func named(b []Binding, i int) {
	for ; i < len(b); i++ {
		if b[i].Hint.Word != "" && has(b[:i], b[i].Keys[0]) {
			b[i].Hint = Hint{}
		}
	}
}

// has is whether one of b takes st.
func has(b []Binding, st Stroke) bool {
	for i := range b {
		if b[i].all || b[i].Text && st.Key < term.KeyEscape && st.Mod&^term.ModShift == 0 || b[i].Text && edits(st) {
			return true
		}
		for _, k := range &b[i].Keys {
			if k == st && st.Key != 0 {
				return true
			}
		}
	}
	return false
}

// keyList is the help: every key there is a word for, as the tables had them when it was asked.
type keyList struct {
	b    []Binding
	top  int
	rows int // it had, last time
}

const (
	helpUp = iota + 1
	helpDown
	helpClose
)

var helpListKeys = []Binding{
	{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}}, Act: helpUp, Hint: Hint{"↑↓", "scroll"}},
	{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'j'}}, Act: helpDown},
	{Keys: [4]Stroke{{Key: term.KeyEscape}, {Key: '?'}, {Key: 'q'}, {Key: term.KeyEnter}}, Act: helpClose, Hint: Hint{"esc", "close"}},
}

func (l *keyList) lines() (n int) {
	for i := range l.b {
		if l.b[i].Hint.Word != "" {
			n++
		}
	}
	return n
}

func (l *keyList) Height(int) (int, int) { return 1, max(l.lines(), 1) }

func (l *keyList) Draw(f *Frame) {
	n, k := l.lines(), &f.Look
	l.rows = f.H
	if n > f.H && f.H > 1 {
		l.rows--
	}
	l.top = max(min(l.top, n-l.rows), 0)
	kw := 0
	for i := range l.b {
		if l.b[i].Hint.Word != "" {
			kw = max(kw, keyWidth(k, l.b[i].Hint.Key))
		}
	}
	bold, y := k.Theme.Text, -l.top
	bold.Attr |= draw.Bold
	for i := range l.b {
		h := &l.b[i].Hint
		if h.Word == "" {
			continue
		}
		if y >= 0 && y < l.rows {
			drawKey(f.S, k, 0, y, h.Key, bold)
			f.Text(kw+2, y, f.W-kw-2, h.Word, k.Theme.Text)
		}
		y++
	}
	if below := n - l.top - l.rows; n > l.rows && f.H > 1 {
		var b [32]byte
		t := append(b[:0], k.Glyphs.More...)
		t = append(strconv.AppendInt(append(t, ' '), int64(below), 10), " more"...)
		if below == 0 {
			t = append(b[:0], "the end"...)
		}
		f.S.TextBytes(0, f.H-1, t, k.Theme.Word(k.Theme.Muted))
	}
}

func (l *keyList) Keys(dst []Binding) []Binding {
	if l.lines() > l.rows {
		return append(dst, helpListKeys...)
	}
	return append(dst, helpListKeys[2])
}

func (l *keyList) Event(ev term.Event) Result {
	act, _ := Match(helpListKeys, ev)
	switch act {
	case helpUp:
		l.top--
	case helpDown:
		l.top++
	case helpClose:
		return Finished
	}
	return Used
}
