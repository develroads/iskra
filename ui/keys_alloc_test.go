package ui_test

import (
	"testing"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

// TestAskKeysZeroAlloc: no key of a question allocates: typed, edited, pasted, answered, and in a flow gone back to. Enter on a text makes
// one string, its answer, and none of a secret.
func TestAskKeysZeroAlloc(t *testing.T) {
	press := func(w ui.Widget, keys ...term.Key) {
		for _, k := range keys {
			w.Event(term.Event{Kind: term.KindKey, Key: k})
		}
	}
	back := term.Event{Kind: term.KindKey, Key: term.KeyTab, Mod: term.ModShift}
	text := &ui.Text{Question: "Name"}
	secret := &ui.Text{Question: "Password", Secret: true}
	yes := &ui.Confirm{Question: "Sure?"}
	size, sure, name := &ui.Select{Question: "Which?", Options: zones(9)}, &ui.Confirm{Question: "Sure?"}, &ui.Text{Question: "Name"}
	flow := &ui.Flow{Steps: []ui.Step{{Ask: size}, {Ask: sure}, {Ask: name}}}
	pasted := []byte("a pasted 中文")
	edit := func(w *ui.Text) {
		w.Open()
		press(w, 'a', '中', ' ', 'b', term.KeyLeft, term.KeyBackspace, term.KeyHome, term.KeyDelete, term.KeyRight, term.KeyEnd)
		w.Event(term.Event{Kind: term.KindPasteStart})
		w.Event(term.Event{Kind: term.KindPaste, Data: pasted})
		w.Event(term.Event{Kind: term.KindPasteEnd})
		for _, k := range []term.Key{'w', 'a', 'e', 'u', 'k'} {
			w.Event(term.Event{Kind: term.KindKey, Key: k, Mod: term.ModCtrl})
		}
		press(w, 'x', 'y', term.KeyEnter)
	}
	for _, c := range []struct {
		name string
		w    ui.Widget
		do   func()
		want int // a round
	}{
		{"Text", text, func() { edit(text) }, 1},
		{"a secret Text", secret, func() { edit(secret) }, 0},
		{"Confirm", yes, func() {
			yes.Open()
			press(yes, term.KeyRight, term.KeyLeft, term.KeyTab, 'z', term.KeyEnter)
			yes.Open()
			press(yes, 'y')
		}, 0},
		{"Flow", flow, func() {
			flow.Open()
			press(flow, term.KeyDown, term.KeyEnter, 'y')
			flow.Event(back)
			flow.Event(back)
			press(flow, term.KeyUp, term.KeyEnter, 'n', 'a', term.KeyBackspace, 'b', term.KeyEnter)
		}, 1},
	} {
		testkit.InPlace(c.w, 60, 24).Text() // drawn once, as a person sees it before the first key
		c.do()
		if n := allocs.In(200, c.do); n != 200*c.want {
			t.Errorf("%s: %d allocations for 200 rounds of keys, not %d", c.name, n, 200*c.want)
		}
	}
	if text.Value() == "" || secret.Value() == "" || !yes.Yes() || size.Chosen() != 0 || !flow.Answered(name) || name.Value() == "" {
		t.Errorf("the keys did something else: %q, %v, %d, %q", text.Value(), yes.Yes(), size.Chosen(), name.Value())
	}
}

// sparkWidget is a sparkline alone, with a sample before each frame.
type sparkWidget struct {
	p ui.Spark
	n int64
}

func (w *sparkWidget) Height(int) (int, int)      { return 1, 1 }
func (w *sparkWidget) Event(term.Event) ui.Result { return ui.Ignored }
func (w *sparkWidget) Draw(f *ui.Frame) {
	w.n++
	w.p.Add(w.n % 40)
	w.p.Draw(f, 0, 0, f.W, f.Look.Theme.Accent)
}

// TestSparkZeroAlloc: a sparkline in a frame, a sample coming in hot, allocates nothing.
func TestSparkZeroAlloc(t *testing.T) {
	s := testkit.Full(&sparkWidget{}, 40, 1)
	s.Look = ui.Look{Theme: &ui.Dark, Glyphs: &ui.Unicode, Motion: true}
	frame := s.Frames()
	if n := allocs.In(allocs.Frames, func() { s.Now += 2e7; frame() }); n != 0 {
		t.Errorf("%d allocations", n)
	}
}
