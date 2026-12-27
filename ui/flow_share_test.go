package ui_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

// TestFlowShared: two steps of which one is asked share a Prompt: its answer is there whichever way was taken, also after the
// other; and one reached twice on a way, also in a flow within, is asked once and drawn once.
func TestFlowShared(t *testing.T) {
	db, region, path := &ui.Select{Question: "Database", Options: []ui.Option{{Name: "pg"}, {Name: "lite"}}}, &ui.Select{Question: "Region", Options: zones(4)}, &ui.Text{Question: "Path"}
	is := func(k int) func() bool { return func() bool { return db.Chosen() == k } }
	f := &ui.Flow{Steps: []ui.Step{{Ask: db}, {Ask: region, If: is(0)}, {Ask: path, If: is(0)}, {Ask: region, If: is(1)}, {Ask: path, If: is(1)}, {Ask: &ui.Confirm{Question: "ok"}}}}
	for _, first := range []term.Key{down, term.KeyUp} { // each way round, the other way first
		s := testkit.InPlace(f, 80, 40)
		s.Key(term.KeyHome)
		s.Key(first)
		for range 2 {
			s.Key(enter)
			s.Key(down)
			s.Key(enter)
			s.Type("p")
			s.Key(enter)
			if open(s) != "ok" || region.Chosen() < 0 {
				t.Fatalf("%d:\n%s", region.Chosen(), s.Text())
			}
			for range 3 {
				back(s)
			}
			s.Key(down) // the other
		}
		s.Key(enter)
		s.Key(enter)
		s.Key(enter)
		s.Type("y")
		if s.Result != ui.Finished || region.Chosen() != 2 && region.Chosen() != 0 || path.Value() == "" || !f.Answered(region) || !f.Answered(path) {
			t.Errorf("%v %d %q\n%s", s.Result, region.Chosen(), path.Value(), s.Text())
		}
		has(t, s, "◇  Region  ", "◇  Path  ")
	}
	name := &ui.Text{Question: "Name"}
	f = &ui.Flow{Steps: []ui.Step{{Ask: name}, {Ask: name}, {Ask: &ui.Confirm{Question: "Sure"}}, {Ask: name}}}
	s := testkit.InPlace(f, 80, 40)
	s.Type("x")
	s.Key(enter)
	if s.Type("y"); s.Result != ui.Finished || s.Text() != "◇  Name   x\n◇  Sure   Yes\n" {
		t.Errorf("%v\n%s", s.Result, s.Text())
	}
}

// TestFlowElsewhere: a Prompt asked alone before it is a step, or by another flow before or after: it is asked again with what it
// has, and no flow calls it answered while it is not.
func TestFlowElsewhere(t *testing.T) {
	region, on, name, mine := &ui.Select{Question: "Region", Options: zones(4)}, &ui.Confirm{Question: "on"}, &ui.Text{Question: "Name"}, &own{}
	for _, w := range []ui.Widget{region, name, mine} {
		s := testkit.InPlace(w, 80, 40)
		s.Key(down)
		s.Type("x")
		s.Key(enter)
	}
	a := &ui.Flow{Steps: []ui.Step{{Ask: region}, {Ask: name}, {Ask: mine}}}
	b := &ui.Flow{Steps: []ui.Step{{Ask: on}, {Ask: region, If: on.Yes}, {Ask: name, If: on.Yes}}}
	skip := testkit.InPlace(b, 80, 40)
	if skip.Type("n"); region.Chosen() != 1 || b.Answered(region) || name.Value() != "x" { // an answer from elsewhere stays, and is not b's
		t.Errorf("%d %v %q", region.Chosen(), b.Answered(region), name.Value())
	}
	for range 2 { // the same flow twice
		s := testkit.InPlace(a, 80, 40)
		if has(t, s, "● Zone 1"); region.Chosen() != -1 || a.Answered(region) {
			t.Error("asked again, and answered")
		}
		s.Key(enter)
		if has(t, s, "│  x"); a.Answered(name) || !a.Answered(region) {
			t.Error("answered")
		}
		s.Key(enter)
		if s.Key(enter); s.Result != ui.Used { // a program's own does not end by the answer of before
			t.Fatalf("%v", s.Result)
		}
		if s.Key(enter); s.Result != ui.Finished || region.Chosen() != 1 || name.Value() != "x" || !a.Answered(mine) {
			t.Errorf("%v %d %q", s.Result, region.Chosen(), name.Value())
		}
	}
	s := testkit.InPlace(b, 80, 40)
	s.Type("y")
	if region.Chosen() != -1 || a.Answered(region) || !a.Answered(name) {
		t.Error("a says answered what b asks again")
	}
	s.Key(enter)
	s.Key(enter)
	if s.Result != ui.Finished || !a.Answered(region) || !b.Answered(region) || region.Chosen() != 1 {
		t.Errorf("%v %d", s.Result, region.Chosen())
	}
}

// own is a program's own prompt, with a secret. It remembers that it is done, takes a first Enter as "are you sure", and is no Opener.
type own struct {
	secret, seen string
	sure, done   bool
}

func (w *own) Height(int) (int, int) { return 2, 2 }
func (w *own) Draw(f *ui.Frame) {
	x := f.S.Text(0, 0, "own ", draw.Style{})
	f.Hints(x, 0, []ui.Binding{{Keys: [4]ui.Stroke{{Key: term.KeyEnter}}, Hint: ui.Hint{Key: "enter", Word: "go"}}})
}
func (w *own) Line(*term.Term) error { return nil }
func (w *own) Event(ev term.Event) ui.Result {
	switch {
	case w.done, ev.Key == term.KeyEnter && w.sure:
		w.done = true
		return ui.Finished
	case ev.Key == term.KeyEnter:
		w.sure = true
	default:
		w.secret += string(rune(ev.Key))
	}
	return ui.Used
}
func (w *own) Undo()                  { *w = own{seen: w.seen + "u"} }
func (w *own) Wipe()                  { w.secret, w.seen = "", w.seen+"w" }
func (w *own) Said() (string, string) { return "Own", "said" }

// TestFlowOwn: a program's own prompt in a flow: undone when the flow goes back to it, not only past it; wiped; one row.
func TestFlowOwn(t *testing.T) {
	mine, c := &own{}, &ui.Confirm{Question: "c"}
	f := &ui.Flow{Steps: []ui.Step{{Ask: mine}, {Ask: c}}}
	s := testkit.InPlace(f, 80, 40)
	s.Type("pw")
	s.Key(enter)
	s.Key(enter)
	if back(s); mine.secret != "" || mine.done {
		t.Fatalf("gone back to, and not undone: %+v", mine)
	}
	if s.Type("p"); s.Result != ui.Used || open(s) == "c" {
		t.Error("it ended at the first key, by its answer of before")
	}
	s.Key(enter)
	s.Key(enter)
	s.Rows = 5
	has(t, s, "◇  Own   said\n◆  c\n", "shift+tab back")
	mine.seen = ""
	if s.Key(term.KeyEscape); mine.secret != "" || mine.seen != "w" {
		t.Errorf("not wiped: %+v", mine)
	}
}

type inside struct{ *ui.Flow }

func (inside) Height(int) (int, int) { return 5, 5 }

// TestFlowNoFlow: a flow, or what has one embedded, is no step: the outer one ends at once, and says so, drawn and as lines. What
// embeds one is as high as it says itself.
func TestFlowNoFlow(t *testing.T) {
	in := &ui.Flow{Steps: []ui.Step{{Ask: &ui.Confirm{Question: "a"}}}}
	for _, p := range []ui.Prompt{in, inside{in}} {
		f := &ui.Flow{Title: "t", Steps: []ui.Step{{Ask: &ui.Confirm{Question: "x"}}, {Ask: p}}}
		done, err := f.Open()
		if !done || err == nil || !strings.Contains(err.Error(), "list its steps") || f.Line(term.Open(nil, nil, term.Mode{})) != err {
			t.Errorf("%v %v", done, err)
		}
		if s := testkit.Full(f, 40, 9); s.Type("y") != ui.GaveUp || !strings.HasPrefix(s.Text(), "✗  a Flow is no step of a Flow") {
			t.Errorf("%s", s.Text())
		}
	}
	if n := ui.AskRows(inside{in}, 80, 60); n != 5 {
		t.Errorf("its own height is 5, and it has %d rows", n)
	}
	if n := ui.AskRows(struct{ *ui.Flow }{in}, 80, 60); n != 5 {
		t.Errorf("%d", n)
	}
}

// TestFlowRandom: flows by chance, of conditions and shared prompts, gone through by chance, back and forth in windows of any height. At the end
// the steps that count are those that a walk by the conditions finds, each drawn once, with the value last given.
func TestFlowRandom(t *testing.T) {
	flows := 700
	if testing.Short() {
		flows = 70
	}
	for seed := range flows {
		r := rand.New(rand.NewPCG(uint64(seed), 1))
		var asks []ui.Prompt
		var names []string
		var steps []ui.Step
		for i := range 3 + r.IntN(6) {
			n := fmt.Sprintf("Q%d", i)
			k, st := i, ui.Step{}
			if i > 1 && r.IntN(4) == 0 {
				k = r.IntN(i) // shared, or reached twice
				st.Ask = steps[k].Ask
			} else {
				switch r.IntN(5) {
				case 0:
					st.Ask = &ui.Confirm{Question: n}
				case 1:
					st.Ask = &ui.Select{Question: n, Options: zones(3)}
				case 2:
					st.Ask = &ui.MultiSelect{Question: n, Options: zones(3)}
				default:
					st.Ask = &ui.Text{Question: n, Secret: r.IntN(2) == 0}
				}
				asks, names = append(asks, st.Ask), append(names, n)
			}
			steps = append(steps, st)
		}
		for i := range steps { // now that it is known which are one step's alone
			alone := 0
			for _, o := range steps {
				if o.Ask == steps[i].Ask {
					alone++
				}
			}
			var c func() bool
			switch p := steps[i].Ask.(type) {
			case *ui.Confirm:
				c = p.Yes
			case *ui.Select:
				c = func() bool { return p.Chosen() == 1 }
			}
			for j := i + 1; c != nil && alone == 1 && j < len(steps); j++ {
				if r.IntN(3) == 0 {
					steps[j].If = c
				}
			}
		}
		f := &ui.Flow{Steps: steps}
		s := testkit.InPlace(f, 60, 60)
		given := map[ui.Prompt]string{}
		value := func(p ui.Prompt) string {
			switch p := p.(type) {
			case *ui.Confirm:
				return fmt.Sprint(p.Yes())
			case *ui.Select:
				return fmt.Sprint(p.Chosen())
			case *ui.MultiSelect:
				return fmt.Sprint(p.Chosen())
			case *ui.Text:
				return string(p.Bytes())
			}
			return ""
		}
		typed := 0
		leave := r.IntN(5) == 0
		for n := 0; s.Result != ui.Finished; n++ {
			s.Rows = 60
			at := slices.Index(names, open(s))
			if at < 0 {
				t.Fatalf("flow %d: nothing is open:\n%s", seed, s.Text())
			}
			p := asks[at]
			s.Rows = 6 + r.IntN(40)
			if leave && n > 4 {
				break
			}
			if n < 40 && r.IntN(3) == 0 {
				if x, ok := p.(*ui.Text); ok && r.IntN(2) == 0 { // half typed
					s.Type("half")
					if back(s); x.Secret && len(x.Bytes()) > 0 && open(s) != names[at] {
						t.Fatalf("flow %d: half a secret", seed)
					}
					continue
				}
				back(s)
				continue
			}
			switch x := p.(type) {
			case *ui.Text:
				typed++
				s.Key('u', term.ModCtrl)
				given[p] = fmt.Sprintf("zz%d", typed)
				s.Type(given[p])
			case *ui.Confirm:
				yes := r.IntN(2) == 0
				given[p] = fmt.Sprint(yes)
				s.Type(map[bool]string{true: "y", false: "n"}[yes])
				continue
			case *ui.Select:
				k := r.IntN(3)
				given[p] = fmt.Sprint(k)
				s.Key(term.KeyHome)
				for range k {
					s.Key(down)
				}
			case *ui.MultiSelect:
				s.Type(" ")
				s.Key(enter)
				given[x] = "" // (its marks go on and off: held to be there or not)
				continue
			}
			s.Key(enter)
		}
		s.Rows = 60
		if s.Result != ui.Finished {
			s.Key(term.KeyEscape)
			for _, p := range asks {
				if x, ok := p.(*ui.Text); f.Answered(p) || ok && x.Secret && len(x.Bytes()) > 0 {
					t.Fatalf("flow %d: given up, and %q", seed, value(p))
				}
			}
			continue
		}
		way := map[ui.Prompt]bool{}
		for _, st := range steps {
			if st.If == nil || st.If() {
				way[st.Ask] = true
			}
		}
		got := s.Text()
		for i, p := range asks {
			n := 0
			if way[p] {
				n = 1
			}
			if f.Answered(p) != way[p] || strings.Count(got, "◇  "+names[i]+"\n")+strings.Count(got, "◇  "+names[i]+" ") != n {
				t.Fatalf("flow %d: %s on the way %v, answered %v:\n%s", seed, names[i], way[p], f.Answered(p), got)
			}
			if _, many := p.(*ui.MultiSelect); way[p] && !many && value(p) != given[p] {
				t.Fatalf("flow %d: %s is %q, given %q", seed, names[i], value(p), given[p])
			}
			none := map[string]bool{"false": true, "-1": true, "[]": true, "": true}
			if !way[p] && !none[value(p)] {
				t.Fatalf("flow %d: %s is off the way, and %q", seed, names[i], value(p))
			}
			if x, ok := p.(*ui.Text); ok && x.Secret && given[p] != "" && strings.Contains(got, given[p]+"\n") {
				t.Fatalf("flow %d: the secret is seen:\n%s", seed, got)
			}
		}
	}
}

// TestFlowFull: the open step has all it wants while there is room for it; the answers fold only for a good part of it, and
// all of them alike.
func TestFlowFull(t *testing.T) {
	f := &ui.Flow{Title: "t"}
	for i := range 4 {
		f.Steps = append(f.Steps, ui.Step{Ask: &ui.Confirm{Question: fmt.Sprintf("Question %d", i)}})
	}
	f.Steps = append(f.Steps, ui.Step{Ask: &ui.Select{Question: "Where", Options: zones(14)}})
	s := testkit.InPlace(f, 80, 60)
	s.Type("yyyy")
	has(t, s, "╭  t\n│\n◇  Question 0   Yes\n◇  Question 1   Yes\n", "● Zone 0", "Zone 13", "╰  ↑↓ move")
	if s.Rows = 2 + 4 + 1 + 12 + 1; !strings.Contains(s.Text(), "3   Yes\n│\n") { // a good part of the list is seen: enough
		t.Errorf("folded too early:\n%s", s.Text())
	}
	shapes := map[string]bool{}
	for rows := 8; rows < 60; rows++ {
		s.Rows = rows
		got := s.Text()
		one, two := strings.Count(got, "   Yes\n"), strings.Count(got, "│  Yes\n")
		if one > 0 && two > 0 {
			t.Errorf("%d rows, both shapes:\n%s", rows, got)
		}
		shapes[fmt.Sprint(one > 0, strings.Contains(got, "Yes\n│\n"))] = true
		if all := 2 + 4 + 1 + 16; rows > all && !strings.Contains(got, "Zone 13") {
			t.Errorf("%d rows, and not all is seen:\n%s", rows, got)
		}
	}
	if len(shapes) != 3 {
		t.Errorf("%v", shapes)
	}
	if s.Rows = 100; ui.AskRows(f, 80, 100) != 2+4+1+17 {
		t.Errorf("%d rows", ui.AskRows(f, 80, 100))
	}
}

// TestTextLeft: asked again it is not refused still; and where it is left out, what it was set to is there, and is what
// Value says; what was typed comes back when it is asked after all.
func TestTextLeft(t *testing.T) {
	on := &ui.Confirm{Question: "on", Default: true}
	w := &ui.Text{Question: "Line", Check: noSpaces}
	w.Set("set")
	f := &ui.Flow{Steps: []ui.Step{{Ask: on}, {Ask: w, If: func() bool { return on.Yes() }}, {Ask: &ui.Confirm{Question: "end"}}}}
	s := testkit.InPlace(f, 80, 40)
	s.Type("y")
	s.Type(" x")
	s.Key(enter)
	has(t, s, "▲  Line")
	back(s)
	s.Type("y")
	has(t, s, "◆  Line\n│  set x\n╰  enter")
	back(s)
	s.Type("n")
	if open(s) != "end" || w.Value() != "set" || w.Bytes() != nil {
		t.Errorf("%q", w.Value())
	}
	back(s)
	s.Type("y")
	has(t, s, "│  set x\n")
}

// TestHintsRoom: what stays where there is little room: Enter, Esc, the key that answers, the arrows, the way back.
func TestHintsRoom(t *testing.T) {
	f := &ui.Flow{Steps: []ui.Step{{Ask: &ui.Confirm{Question: "a"}}, {Ask: &ui.MultiSelect{Question: "b", Options: zones(3)}}}}
	s := testkit.InPlace(f, 100, 40)
	s.Type("y")
	has(t, s, "╰  ↑↓ move · space toggle · enter confirm · shift+tab back · a all · / filter · esc cancel")
	order := []string{"/ filter", "a all", "shift+tab back", "↑↓ move", "space toggle", "esc cancel", "enter confirm"}
	for s.Cols = 99; s.Cols > 16; s.Cols-- {
		got, gone := s.Text(), true
		for _, h := range order { // none is there that goes before one that is not
			if there := strings.Contains(got, h); there {
				gone = false
			} else if !gone {
				t.Fatalf("%d columns, no %q:\n%s", s.Cols, h, got)
			}
		}
	}
	s.Cols = 20
	has(t, s, "╰  enter confirm")
	s = testkit.InPlace(&ui.Flow{Steps: []ui.Step{{Ask: &ui.Confirm{Question: "a"}}, {Ask: &ui.Confirm{Question: "b"}}}}, 50, 40)
	s.Type("y")
	has(t, s, "╰  y/n answer · enter select · esc cancel")
	word := &ui.Text{Question: "b", Suggest: func(string) string { return "word" }}
	s = testkit.InPlace(&ui.Flow{Steps: []ui.Step{{Ask: &ui.Confirm{Question: "a"}}, {Ask: word}}}, 55, 40)
	s.Type("yw") // the way back stays longer than what is only handy, though that comes first
	has(t, s, "╰  enter confirm · shift+tab back · esc cancel")
	s = testkit.InPlace(f, 100, 40)
	s.Type("y")
	s.Cols = 80
	s.Type("/nothing")
	has(t, s, "no match", "╰  shift+tab back · esc no filter")
}
