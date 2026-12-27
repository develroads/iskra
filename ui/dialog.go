package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Dialog is a widget under a title, for a Stack to put on top. Esc, where W has no use for it, closes it (GaveUp).
//
//	stack.Push(&ui.Dialog{Title: "Stop api?", W: &ui.YesNo{Text: "3 requests are being answered.", Yes: "Stop", No: "Keep"}},
//		func(r ui.Result) { if r == ui.Finished { stop() } })
type Dialog struct {
	Title string
	W     Widget

	top int // the rows over W, last time
}

var dialogKeys = []Binding{{Keys: [4]Stroke{{Key: term.KeyEscape}}, Hint: Hint{"esc", "close"}}}

// Height is W's, the title and a row between (Widget).
func (d *Dialog) Height(width int) (int, int) {
	least, want := d.W.Height(width)
	return least, want + 2
}

// Draw draws the title, where W has room without it, and W (Widget).
func (d *Dialog) Draw(f *Frame) {
	least, _ := d.W.Height(f.W)
	d.top = max(min(f.H-max(least, 1), 2), 0)
	if d.top > 0 {
		st := f.Look.Theme.Text // the accent is its edge's, where it has one
		if st.Attr |= draw.Bold; !f.filled() {
			st = f.Look.Theme.Word(f.Look.Theme.Focus)
		}
		f.Text(0, 0, f.W, d.Title, st)
	}
	f.Draw(d.W, layout.Rect{Y: d.top, W: f.W, H: f.H - d.top}, true)
}

// Keys are W's, and Esc (Keyed).
func (d *Dialog) Keys(dst []Binding) []Binding {
	return append(keysIn(d.W, dst), dialogKeys...)
}

// Event gives ev to W (Widget).
func (d *Dialog) Event(ev term.Event) Result {
	if ev.Kind == term.KindMouse {
		ev.Y -= d.top
	}
	res := d.W.Event(ev)
	if _, ok := Match(dialogKeys, ev); ok && res == Ignored {
		return GaveUp
	}
	return res
}

// YesNo is a few words and two buttons that say what they do: Finished is yes, GaveUp is no, as is Esc. No is marked at first,
// so that a hurried Enter does no harm, unless Default says otherwise.
type YesNo struct {
	Text    string
	Yes, No string // "Yes" and "No" where they are empty
	Default bool
	Danger  bool // yes does harm: its button has Fail's colour while it is marked

	turned bool // the mark is not on the default
	b      buttons
}

const (
	yesNoYes = iota + 1
	yesNoNo
	yesNoTurn
	yesNoEnter
)

var yesNoKeys = []Binding{
	{Keys: [4]Stroke{{Key: 'y'}, {Key: 'Y'}}, Act: yesNoYes, Hint: Hint{"y", "yes"}},
	{Keys: [4]Stroke{{Key: 'n'}, {Key: 'N'}, {Key: term.KeyEscape}}, Act: yesNoNo, Hint: Hint{"n", "no"}},
	{Keys: [4]Stroke{{Key: term.KeyTab}, {Key: term.KeyLeft}, {Key: term.KeyRight}, {Key: term.KeyTab, Mod: term.ModShift}}, Act: yesNoTurn, Hint: Hint{"tab", "other"}},
	{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: yesNoEnter, Hint: Hint{"enter", "select"}},
}

// Height is the words, a row between and the buttons (Widget).
func (y *YesNo) Height(width int) (int, int) {
	want := wrapRows(y.Text, max(width, 1)) + 2
	if n := y.names(); buttonsFit(n[0], n[1], width) == 0 {
		want++
	}
	return 1, want
}

func (y *YesNo) names() [2]string {
	n := [2]string{y.Yes, y.No}
	if n[0] == "" {
		n[0] = "Yes"
	}
	if n[1] == "" {
		n[1] = "No"
	}
	return n
}

// Draw draws the words, as many as there is room for, and both buttons, always: one below the other where they are too long for
// a row, cut where there is no other (Widget).
func (y *YesNo) Draw(f *Frame) {
	n, rows := y.names(), 1
	if buttonsFit(n[0], n[1], f.W) == 0 && f.H > 1 {
		rows = 2
	}
	at := f.H - rows
	for t, i := y.Text, 0; i < at && t != ""; i++ {
		line, rest := breakLine(t, max(f.W, 1))
		if i == at-1 { // the last there is room for: cut
			line, rest = t, ""
		}
		f.Text(0, i, f.W, line, f.Look.Theme.Text)
		t = rest
	}
	y.b.draw(f, 0, at, rows, n[0], n[1], y.Default != y.turned, y.Danger)
}

// harms is whether its yes does harm: a dialog's edge says so.
func (y *YesNo) harms() bool { return y.Danger }

// Keys are what answers (Keyed).
func (y *YesNo) Keys(dst []Binding) []Binding { return append(dst, yesNoKeys...) }

// Event takes a key, or a press on a button (Widget).
func (y *YesNo) Event(ev term.Event) Result {
	if ev.Kind == term.KindMouse {
		if i := y.b.hit(ev.X, ev.Y); i >= 0 && ev.Type == term.Press && ev.Button == 0 {
			return y.end(i == 0)
		}
		return Used
	}
	act, ok := Match(yesNoKeys, ev)
	if !ok {
		return Ignored
	}
	switch act {
	case yesNoTurn:
		y.turned = !y.turned
		return Used
	case yesNoEnter:
		return y.end(y.Default != y.turned)
	}
	return y.end(act == yesNoYes)
}

func (y *YesNo) end(yes bool) Result {
	y.turned = false // asked again, it begins again
	if yes {
		return Finished
	}
	return GaveUp
}
