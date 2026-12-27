package ui

import (
	"fmt"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// TestPaneKeysAlone: what each key does in a log view and a dashboard that a program runs by itself, also
// with a modifier. It holds as well for the code before the panes told their keys.
func TestPaneKeysAlone(t *testing.T) {
	named := map[term.Key]string{term.KeyUp: "up", term.KeyDown: "down", term.KeyPageUp: "pgup", term.KeyPageDown: "pgdn", term.KeyHome: "home",
		term.KeyEnd: "end", term.KeyLeft: "left", term.KeyRight: "right", term.KeyEnter: "down"}
	logs := map[term.Key]string{'k': "up", 'j': "down", 'b': "pgup", ' ': "pgdn", 'g': "home", 'G': "end", 'f': "end", 'h': "left", 'l': "right",
		'q': "quit", 'Q': "quit", 'p': "pause", '/': "search", 'n': "older", 'N': "newer", 'w': "wrap", '?': "help"}
	dash := map[term.Key]string{'k': "up", 'j': "down", 'b': "pgup", ' ': "pgdn", 'g': "home", 'G': "end", 'q': "quit", 'Q': "quit", '?': "help"}
	view := func() *LogView {
		v := NewLogView(300, 1<<18)
		for i := range 100 {
			v.Add(nil, fmt.Appendf(nil, "%d %0300d", i%10, i), false)
		}
		s := draw.NewScreen(40, 20)
		at := func(k term.Key) {
			f := NewFrame(s, &defaultLook, 0)
			v.Draw(&f)
			v.Event(key(k))
			v.Draw(&f)
		}
		for _, k := range []term.Key{'w', '/', '5', term.KeyEnter, term.KeyPageUp, term.KeyPageUp, term.KeyRight, term.KeyRight, 'n', term.KeyPageUp, term.KeyPageUp, term.KeyPageUp} {
			at(k)
		}
		return v
	}
	board := func() *Dash {
		d := new(Dash)
		fillDash(d, 40)
		s := draw.NewScreen(60, 12)
		f := NewFrame(s, &defaultLook, 0)
		d.Draw(&f)
		d.top = 30
		return d
	}
	logDoes := func(ev term.Event) string {
		v := view()
		r := v.Event(ev)
		return fmt.Sprint(r == Quit || r == GaveUp, v.mode, v.hx, v.wrap, v.follow, v.paused, v.top, v.bottom)
	}
	dashDoes := func(ev term.Event) string {
		d := board()
		r := d.Event(ev)
		return fmt.Sprint(r == Quit || r == GaveUp, d.help, d.top)
	}
	for _, w := range []struct {
		name string
		does func(term.Event) string
		own  map[term.Key]string
		as   map[string]term.Key
	}{
		{"logs", logDoes, logs, map[string]term.Key{"up": 'k', "down": 'j', "pgup": 'b', "pgdn": ' ', "home": 'g', "end": 'G', "left": 'h', "right": 'l',
			"quit": 'q', "pause": 'p', "search": '/', "older": 'n', "newer": 'N', "wrap": 'w', "help": '?'}},
		{"dash", dashDoes, dash, map[string]term.Key{"up": 'k', "down": 'j', "pgup": 'b', "pgdn": ' ', "home": 'g', "end": 'G', "quit": 'q',
			"help": '?'}},
	} {
		nothing := w.does(term.Event{Kind: term.KindKey, Key: term.KeyF12})
		seen := map[string]string{nothing: "nothing"}
		for what, k := range w.as { // each does something of its own
			s := w.does(key(k))
			if other, ok := seen[s]; ok && what+other != "pauseend" && what+other != "endpause" { // (held, p follows again)
				t.Errorf("%s: %s does what %s does: %s", w.name, what, other, s)
			}
			seen[s] = what
		}
		for k := term.Key(' '); k < term.KeyF12; k++ {
			if k == 0x7f {
				k = term.KeyEscape
			}
			for m := term.Mod(0); m < 8; m++ {
				ev := key(k)
				ev.Mod = 0
				for i, one := range []term.Mod{term.ModShift, term.ModAlt, term.ModCtrl} {
					if m>>i&1 != 0 {
						ev.Mod |= one
					}
				}
				want := w.own[k]
				if named[k] != "" && (k != term.KeyEnter || w.name == "logs") {
					want = named[k]
				}
				switch ctrl := ev.Mod&term.ModCtrl != 0; {
				case ctrl && k == 'c':
					want = "quit"
				case ctrl && k == 'b':
					want = "pgup"
				case ctrl && k == 'f':
					want = "pgdn"
				case ev.Mod&^term.ModShift != 0:
					want = ""
				}
				is := nothing
				if at, ok := w.as[want]; ok {
					is = w.does(key(at))
				}
				if got := w.does(ev); got != is {
					t.Errorf("%s: key %#x with %v: %s, want %q %s", w.name, uint32(k), ev.Mod, got, want, is)
				}
			}
		}
	}
}
