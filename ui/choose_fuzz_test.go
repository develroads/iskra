package ui

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// FuzzFilter: names and a filter from outside: what is found is what a plain search over the folded characters finds;
// typed, pasted in two and drawn, nothing panics, no control byte is drawn, the mark is on an option that is shown.
func FuzzFilter(f *testing.F) {
	for _, s := range [][3]string{{"Frankfurt", "fra", "FRA nk"}, {"東京", "x", "京"}, {"\x80\x80a", "", "\x80a"}, {"S\u00e3o", "\x1b[31m", "\u00c3"}, {"\u212a", "", "k"}, {"a\xff", "\u200d", "\xff"}} {
		f.Add(s[0], s[1], []byte(s[2]), uint8(1), uint8(30))
	}
	f.Add("0", "0", []byte("ᄪ"), uint8(175), uint8(7)) // scrolled in a narrow window, then erased
	f.Fuzz(func(t *testing.T, name, note string, q []byte, cut, cols uint8) {
		folded := func(s string) string {
			var r []rune
			for _, c := range s {
				r = append(r, fold(c))
			}
			return string(r)
		}
		want := true
		for _, w := range strings.Split(string(q), " ") {
			want = want && (strings.Contains(folded(name), folded(w)) || strings.Contains(folded(note), folded(w)))
		}
		if got := matches(name, note, q); got != want {
			t.Fatalf("%q in %q, %q: %v, want %v", q, name, note, got, want)
		}
		if len(name)+len(note) > 4096 {
			return
		}
		m := &MultiSelect{Question: note, Options: []Option{{Name: name}, {Name: note, Note: name, Off: true}, {Note: note}}}
		m.Event(key('/'))
		m.Event(term.Event{Kind: term.KindPasteStart})
		k := min(int(cut), len(q))
		m.Event(term.Event{Kind: term.KindPaste, Data: q[:k]})
		m.Event(term.Event{Kind: term.KindPaste, Data: q[k:]})
		for range 3 {
			s := draw.NewScreen(max(int(cols), 1), 7)
			fr := NewFrame(s, &defaultLook, 0)
			m.Draw(&fr)
			for y := range 7 {
				for _, c := range s.AppendRow(nil, y) {
					if c < 0x20 || c == 0x7f {
						t.Fatalf("a control byte drawn: %q", s.AppendRow(nil, y))
					}
				}
			}
			if (m.list.pos() < 0) != (len(m.list.shown) == 0) || len(m.list.filter()) > filterMax {
				t.Fatalf("marked %d of %v, a filter of %d", m.list.cur, m.list.shown, len(m.list.filter()))
			}
			m.Event(key(term.KeyBackspace))
			m.Event(key(term.KeyDown))
		}
	})
}
