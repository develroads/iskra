package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// Stroke is a key with its modifiers. Shift counts for named keys only: a letter's is in the letter ('N').
type Stroke struct {
	Key term.Key
	Mod term.Mod
}

// Binding is keys that do one thing. A widget has one table of them: it dispatches (Match), and the hints and the help
// are drawn from it, so what is shown is what works.
type Binding struct {
	Keys [4]Stroke // the zero Stroke: none. Hint names the first: where something else takes that one, it is not shown
	Act  int       // the widget's own number for what they do
	Hint Hint      // as the footer shows it ("↑↓" "move"); none: not shown
	More bool      // a Stack's help lists it, and its row of hints does not
	Text bool      // every character is typed as text now, and every key of a line of text edits it, whatever else has a key for it (a search)
	all  bool      // nothing is known of the widget: it may take any key
}

const locks = term.ModCapsLock | term.ModNumLock

// Match is what ev does by the table b: the first binding that has it.
//
//go:noinline
func Match(b []Binding, ev term.Event) (act int, ok bool) {
	if ev.Kind != term.KindKey || ev.Type == term.Release || ev.Key == 0 {
		return 0, false
	}
	mod := ev.Mod &^ locks
	if ev.Key < term.KeyEscape {
		mod &^= term.ModShift
	}
	for i := range b {
		for _, k := range b[i].Keys {
			if k.Key == ev.Key && k.Mod == mod {
				return b[i].Act, true
			}
		}
	}
	return 0, false
}

var backKey = [...]Binding{{Keys: [4]Stroke{{Key: term.KeyTab, Mod: term.ModShift}}, Act: 1, Hint: Hint{"shift+tab", "back"}}}

// Hints draws the table's hints on row y from x, joined by dots, each whole or not at all. Where there is no room for all of them
// the last goes first; then the way back, the arrows, the key that answers (Space, y and n), Esc, and Enter last. In a Flow the way back is among them. It
// returns the column after the last. Under a Stack that shows the hints itself (Stack.Hints) it draws none.
func (f *Frame) Hints(x, y int, b []Binding) int {
	if f.told {
		return x
	}
	var show [32]int8 // in the order they are drawn: of b, or the way back
	n, back := 0, !f.back
	for i := range min(len(b), 128) {
		if b[i].Hint.Word == "" || n > len(show)-3 {
			continue
		}
		if !back && b[i].Keys[0].Key == term.KeyEscape { // no Enter before it
			show[n], back = wayBack, true
			n++
		}
		show[n] = int8(i)
		n++
		if !back && b[i].Keys[0].Key == term.KeyEnter {
			show[n], back = wayBack, true
			n++
		}
	}
	if !back {
		show[n] = wayBack
		n++
	}
	k, need := &f.Look, -3
	for _, i := range show[:n] {
		need += 3 + hintOf(b, i).Hint.width(k)
	}
	for need > f.W-x && n > 0 {
		out, least := 0, 6
		for at, i := range show[:n] {
			if v := hintOf(b, i).weight(); v <= least {
				out, least = at, v
			}
		}
		need -= 3 + hintOf(b, show[out]).Hint.width(k)
		copy(show[out:], show[out+1:n])
		n--
	}
	for at, i := range show[:n] {
		h := hintOf(b, i)
		if at > 0 {
			x = f.S.Text(x+1, y, k.Glyphs.Dot, k.Theme.Border) + 1
		}
		x = f.S.Text(x, y, h.Hint.key(k), k.Theme.hintKey())
		x = f.S.Text(x+1, y, h.Hint.Word, k.Theme.Word(k.Theme.Faint))
	}
	return x
}

// hintKey is a key's style in a hint: one step brighter than its word.
func (t *Theme) hintKey() draw.Style {
	if t.Words {
		return t.Muted
	}
	return t.Text
}

const wayBack = -1

func hintOf(b []Binding, i int8) *Binding {
	if i == wayBack {
		return &backKey[0]
	}
	return &b[i]
}

// weight: a hint of less goes before one of more: how to answer and how to leave stay longest.
func (b *Binding) weight() int {
	switch b.Keys[0] {
	case Stroke{Key: term.KeyEnter}:
		return 5
	case Stroke{Key: term.KeyEscape}:
		return 4
	case Stroke{Key: ' '}, Stroke{Key: 'y'}: // they answer
		return 3
	case Stroke{Key: term.KeyUp}:
		return 2
	case backKey[0].Keys[0]:
		return 1
	}
	return 0
}

func (h *Hint) key(k *Look) string {
	if h.Key == Unicode.Arrows {
		return k.Glyphs.Arrows
	}
	return h.Key
}

func (h *Hint) width(k *Look) int { return draw.SafeWidth(h.key(k)) + 1 + draw.SafeWidth(h.Word) }
