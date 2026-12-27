package ui

import (
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/unseen"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// TextMax is the most bytes a Text holds.
const TextMax = 1024

// Text asks for one line of text. The zero value of all but Question is ready.
//
//	name := ui.Text{Question: "Project name", Flag: "--name", Check: checkName}
//	if err := ui.Ask(t, &name); err != nil { ... }
//	use(name.Value())
type Text struct {
	Question string
	Flag     string // what answers it where nobody can (term.NoInputError)
	Default  string // the answer of an empty line, shown until something is typed
	Hint     string // shown until something is typed, where there is no Default: what is expected, never an answer
	Max      int    // the most bytes it takes (0, or more than TextMax: TextMax)
	// Secret: what is typed is never shown, nor how long it was once answered. Clear wipes it after use; given up, it is
	// wiped at once.
	Secret bool
	// Check says why an answer is not one; nil: it is. It is asked at Enter, and after a refusal at each change.
	// For a Secret, text is where the answer is kept, no copy: Check does not keep it, Clear wipes it.
	Check func(text string) error
	// Suggest gives a whole answer that begins with what is typed, or "": its rest is shown dim, and Tab takes it.
	// It is asked at each change, on the host's goroutine; never for a Secret.
	Suggest func(text string) string

	step   question
	e      edit
	ghost  string
	first  string // what Set made it
	fresh  bool   // nothing was typed since Set
	undone bool   // what was typed is there for the next asking, and is no answer
}

// Value is the answer.
func (w *Text) Value() string {
	if w.undone && w.first != "" {
		return w.first
	}
	if w.undone || w.e.n == 0 {
		return w.Default
	}
	return string(w.e.text())
}

// Bytes is the answer where it is kept, not copied: a secret read so, and not by Value, is in one place until Clear. Without
// anything typed it is empty, whatever the Default.
func (w *Text) Bytes() []byte {
	if w.undone {
		return nil
	}
	return w.e.text()
}

// Set makes text what is typed so far, the caret at its end.
func (w *Text) Set(text string) {
	w.Clear()
	w.e.insert(text, w.max())
	if w.fresh = true; !w.Secret {
		w.first = string(w.e.text())
	}
}

// Clear wipes what was typed; the question can be asked again.
//
//go:noinline
func (w *Text) Clear() {
	w.e, w.step = edit{}, question{}
	w.ghost, w.first, w.undone, w.fresh = "", "", false, false
}

// Open is the question asked, or asked again: with what was typed before, but for a secret (Opener).
func (w *Text) Open() (done bool, err error) {
	if w.Secret && w.step.ended() {
		w.Clear()
	}
	w.step.reopen()
	w.undone, w.e.at = false, w.e.n
	return false, nil
}

// Undo is Stepper's: Value is again what it was before it was asked. A secret is wiped, also one half typed, but
// not one that is Set and was not asked for yet.
func (w *Text) Undo() {
	if w.Secret && (w.step.ended() || !w.fresh) {
		w.Clear()
	}
	w.step.reopen()
	w.ghost, w.undone = "", true
}

// Wipe is Stepper's.
func (w *Text) Wipe() {
	if w.Secret {
		w.e, w.ghost = edit{}, ""
	}
}

// Said is Stepper's.
func (w *Text) Said() (question, answer string) { return w.step.says(w.Question) }

func (w *Text) answered() bool { return w.step.state == stepAnswered }

func (w *Text) max() int {
	if w.Max <= 0 || w.Max > TextMax {
		return TextMax
	}
	return w.Max
}

// What a Text's keys do.
const (
	textLeft = iota + 1
	textRight
	textWordLeft
	textWordRight
	textHome
	textEnd
	textBack
	textDelete
	textWordBack
	textToStart
	textToEnd
	textTake
	textEnter
	textEsc
)

var textKeys = [...]Binding{
	{Keys: [4]Stroke{{Key: term.KeyTab}}, Act: textTake, Hint: Hint{Key: "tab", Word: "complete"}},
	{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: textEnter, Hint: Hint{Key: "enter", Word: "confirm"}},
	{Keys: [4]Stroke{{Key: term.KeyEscape}}, Act: textEsc, Hint: Hint{Key: "esc", Word: "cancel"}, Text: true},
	{Keys: [4]Stroke{{Key: term.KeyLeft}, {Key: 'b', Mod: term.ModCtrl}}, Act: textLeft},
	{Keys: [4]Stroke{{Key: term.KeyRight}, {Key: 'f', Mod: term.ModCtrl}}, Act: textRight},
	{Keys: [4]Stroke{{Key: term.KeyLeft, Mod: term.ModCtrl}, {Key: term.KeyLeft, Mod: term.ModAlt}, {Key: 'b', Mod: term.ModAlt}}, Act: textWordLeft},
	{Keys: [4]Stroke{{Key: term.KeyRight, Mod: term.ModCtrl}, {Key: term.KeyRight, Mod: term.ModAlt}, {Key: 'f', Mod: term.ModAlt}}, Act: textWordRight},
	{Keys: [4]Stroke{{Key: term.KeyHome}, {Key: 'a', Mod: term.ModCtrl}}, Act: textHome},
	{Keys: [4]Stroke{{Key: term.KeyEnd}, {Key: 'e', Mod: term.ModCtrl}}, Act: textEnd},
	{Keys: [4]Stroke{{Key: term.KeyBackspace}, {Key: 'h', Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModShift}}, Act: textBack},
	{Keys: [4]Stroke{{Key: term.KeyDelete}, {Key: 'd', Mod: term.ModCtrl}}, Act: textDelete},
	{Keys: [4]Stroke{{Key: 'w', Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModAlt}}, Act: textWordBack},
	{Keys: [4]Stroke{{Key: 'u', Mod: term.ModCtrl}}, Act: textToStart},
	{Keys: [4]Stroke{{Key: 'k', Mod: term.ModCtrl}}, Act: textToEnd},
}

// Event takes a key or a piece of a paste (Widget).
func (w *Text) Event(ev term.Event) Result {
	if r, over := w.step.over(); over {
		return r
	}
	w.undone, w.fresh = false, false
	e := &w.e
	was := e.edits
	if ev.Kind == term.KindKey && ctrlC(ev) && ev.Type != term.Release { // the host's, which ends after it
		w.giveUp()
		return Ignored
	}
	act, ok := Match(textKeys[:], ev)
	if !ok {
		took, all := e.input(ev, w.max())
		if !took {
			return Ignored
		}
		w.typed(all)
		w.changed(was)
		return Used
	}
	if (act == textRight || act == textEnd) && e.at == e.n {
		w.take()
	}
	switch act {
	case textTake:
		if w.ghost == "" || e.at < e.n { // none is seen
			return Ignored // the focus moves on
		}
		w.take()
	case textEsc:
		w.giveUp()
		return GaveUp
	case textEnter:
		if w.check(); w.step.state != stepRefused {
			return w.answer()
		}
	}
	e.do(act, w.Secret)
	w.changed(was)
	return Used
}

// typedRune is the character a key types, 0 for none.
func typedRune(ev term.Event) rune {
	if ev.Type == term.Release || ev.Mod&(term.ModCtrl|term.ModAlt|term.ModSuper|term.ModHyper|term.ModMeta) != 0 {
		return 0
	}
	if k := ev.Key - term.KeyKP0; ev.Key >= term.KeyKP0 && int(k) < len(keypad) {
		return rune(keypad[k])
	}
	if ev.Key < 0x20 || ev.Key >= term.KeyEscape {
		return 0
	}
	if ev.Shifted != 0 && ev.Mod&term.ModShift != 0 {
		return ev.Shifted
	}
	return rune(ev.Key)
}

// keypad is what the keypad's keys type, from KeyKP0 on, in the order of term's constants (Enter types nothing).
const keypad = "0123456789./*-+\x00=,"

func (w *Text) giveUp() {
	if w.Secret {
		w.Clear()
	}
	w.ghost = ""
	w.step.giveUp()
}

func (w *Text) answer() Result {
	w.ghost = ""
	if w.Secret {
		return w.step.answer("********") // nor how long it is
	}
	return w.step.answer(w.Value())
}

// typed says so where not all of it fitted.
func (w *Text) typed(all bool) {
	if !all {
		w.step.refuse("That is all it takes: the rest was left out.")
	}
}

// changed follows an edit since the edits counted was.
func (w *Text) changed(was int) {
	if w.e.edits == was {
		return
	}
	if w.step.state == stepRefused && w.e.whole {
		w.check()
	}
	w.ghost = ""
	if w.Suggest != nil && !w.Secret && w.e.n > 0 {
		t := string(w.e.text())
		if s, ok := strings.CutPrefix(w.Suggest(t), t); ok {
			w.ghost = s
		}
	}
}

func (w *Text) check() {
	w.step.typed()
	if w.Check == nil {
		return
	}
	text := w.e.string()
	if !w.Secret || w.e.n == 0 {
		text = w.Value()
	}
	if err := w.Check(text); err != nil {
		why := err.Error()
		if why == "" {
			why = "Not an answer."
		}
		w.step.refuse(why)
	}
}

func (w *Text) take() { w.typed(w.e.insert(w.ghost, w.max())) }

// keys are those that do something now.
func (w *Text) keys() []Binding {
	if w.ghost == "" || w.e.at < w.e.n {
		return textKeys[1:]
	}
	return textKeys[:]
}

// Keys is what the keys do now, beside what is typed (Keyed).
func (w *Text) Keys(dst []Binding) []Binding { return w.step.keys(dst, w.keys()) }

// Height is the question, the text, and the hints or what is wrong (Widget).
func (w *Text) Height(width int) (int, int) { return w.step.height(w.Question, width, 1, 1) }

// Draw draws it as it stands, or once it has ended what stays of it (Widget).
func (w *Text) Draw(f *Frame) {
	y, rows := w.step.draw(f, w.Question, 1, w.keys(), nil)
	if rows < 1 {
		return
	}
	w.e.secret = w.Secret
	empty := w.Default
	if empty == "" || w.Secret {
		empty = w.Hint
	}
	w.e.draw(f, stepX, y, f.W, w.ghost, empty)
}

// Line asks the same line by line (Prompt). What an empty line answers is shown in brackets; of a secret, only that there
// is one.
func (w *Text) Line(t *term.Term) error {
	w.Open()
	held := w.e // an empty line is what there was before, as Enter is where it is drawn
	defer func() { held = edit{} }()
	q := w.Question
	switch v := w.Value(); {
	case w.Secret && held.n > 0:
		q += " [as it was]"
	case v != "" && !w.Secret:
		q += " [" + v + "]"
	}
	q += ": "
	var b [TextMax]byte
	defer clear(b[:])
	for range 3 {
		ask := t.Line
		if w.Secret {
			ask = t.Secret
		}
		n, err := ask(q, b[:w.max()], w.Flag)
		if err != nil && err != term.ErrTooLong {
			w.giveUp()
			return about(err, w.Question)
		}
		first := w.first
		w.Clear()
		w.first = first
		if err == term.ErrTooLong {
			w.step.refuse("it is too long")
		} else if n == 0 && held.n > 0 {
			w.e = held
			w.check()
		} else {
			w.e.insert(unsafe.String(&b[0], n), w.max())
			w.check()
		}
		if w.step.state != stepRefused {
			w.answer()
			return nil
		}
		t.Write(append(term.AppendSafeString([]byte("  "), w.step.said, 0), '\n'))
	}
	w.giveUp()
	return term.ErrNoAnswer
}

// edit is a line of text under edit: whole characters as a person sees them (grapheme clusters), the caret always between
// two of them, in a buffer that never grows.
type edit struct {
	b      [TextMax]byte
	n, at  int  // the text's length, the caret
	edits  int  // changes so far
	whole  bool // the last insert fitted
	line   bool // a paste's new line waits for more: at its end it is dropped
	cut    int  // the first bytes of a character that a paste's piece ended in
	part   [utf8.UTFMax]byte
	over   bool // the paste on its way did not fit: the rest of it is dropped
	pasted bool // a paste is on its way, from from on
	from   int
	off    int  // the first byte shown: always between two characters, never past the end
	secret bool // drawn as so many "*"
}

func (e *edit) text() []byte   { return e.b[:e.n] }
func (e *edit) string() string { return unsafe.String(&e.b[0], e.n) }

// after is the place after the character at i (the end, at the end).
func (e *edit) after(i int) int {
	if i >= e.n {
		return e.n
	}
	k, _, _ := draw.Next(e.string()[i:])
	return i + k
}

// before is the place before the character that ends at i.
func (e *edit) before(i int) int {
	p := 0
	for q := 0; q < i; q = e.after(q) {
		p = q
	}
	return p
}

// snap is the first place between two characters from i on: an edit may join what was apart.
func (e *edit) snap(i int) int {
	q := 0
	for q < i && q < e.n {
		q = e.after(q)
	}
	return q
}

// insert puts s at the caret, controls left out (a tab, or a run of new lines, is a space) and bytes that are no text. It keeps
// whole characters up to max bytes in all, and says whether that was all of s.
func (e *edit) insert(s string, max int) bool {
	var t [TextMax + utf8.UTFMax]byte
	n := 0
	e.whole = true
	row := false // in a run of new lines: one space
	for i := 0; i < len(s); {
		r, k := utf8.DecodeRuneInString(s[i:])
		i += k
		switch {
		case r == '\n' || r == '\r':
			if row {
				continue
			}
			r, row = ' ', true
		case r == '\t':
			r, row = ' ', false
		case leftOut(r) && !unseen.Kept(s, i-k, r) || r == utf8.RuneError && k == 1:
			continue
		default:
			row = false
		}
		k = utf8.EncodeRune(t[n:], r)
		if e.n+n+k > max {
			e.whole = false
			used := n + k
			n = e.fits(t[:used], n)
			clear(t[n:used])
			break
		}
		n += k
	}
	if n > 0 {
		copy(e.b[e.at+n:], e.b[e.at:e.n])
		copy(e.b[e.at:], t[:n])
		clear(t[:n])
		e.n += n
		e.at = e.snap(e.at + n)
		e.off = e.snap(e.off)
		e.edits++
	}
	return e.whole
}

// fits is how much of t, whose first n bytes fit and the character after them does not, is whole characters: one that t's
// end was to be a part of is left out whole, also what an earlier piece of the same paste brought of it.
func (e *edit) fits(t []byte, n int) int {
	p := e.before(e.at)
	var c [2*TextMax + utf8.UTFMax]byte // the character before the caret, and t
	all := append(append(c[:0], e.b[p:e.at]...), t...)
	defer clear(all)
	had := e.at - p
	last, s := 0, unsafe.String(&all[0], len(all))
	for q := 0; q <= had+n; {
		last = q
		k, _, _ := draw.Next(s[q:])
		q += max(k, 1)
	}
	if last >= had {
		return last - had
	}
	if e.pasted && p >= e.from {
		e.remove(p, e.at)
		e.whole = false
	}
	return 0
}

// leftOut: a control character, or one that shows nothing and may make a text read as another. (Those that an emoji or a script may
// need are kept: joiners, selectors, a flag's tags. Where nothing needs one the screen shows a '?'.)
func leftOut(r rune) bool { return !unseen.Plain(r) && !unseen.Stands(r) }

// paste inserts a piece of a paste: it may end inside a character, and a new line counts only when more follows. After a
// piece that does not fit nothing more of the paste is taken.
func (e *edit) paste(p []byte, max int) bool {
	if e.over {
		return false
	}
	all := true
	for len(p) > 0 && e.cut > 0 { // the rest of the character the last piece ended in
		e.part[e.cut] = p[0]
		e.cut++
		p = p[1:]
		if utf8.FullRune(e.part[:e.cut]) {
			n := e.cut
			e.cut = 0
			all = e.piece(e.part[:n], max)
			if clear(e.part[:]); !all {
				return false
			}
			break
		}
	}
	end := len(p)
	for i := 1; i < utf8.UTFMax && i <= len(p); i++ {
		if c := p[len(p)-i]; utf8.RuneStart(c) {
			if !utf8.FullRune(p[len(p)-i:]) {
				end = len(p) - i
				e.cut = copy(e.part[:], p[end:])
			}
			break
		}
	}
	return e.piece(p[:end], max) && all
}

func (e *edit) piece(p []byte, max int) bool {
	for len(p) > 0 && (p[0] == '\n' || p[0] == '\r') {
		e.line = true
		p = p[1:]
	}
	if len(p) == 0 {
		return true
	}
	if e.line {
		if e.line = false; !e.insert(" ", max) {
			e.over = true
			return false
		}
	}
	n := len(p)
	for n > 0 && (p[n-1] == '\n' || p[n-1] == '\r') {
		n--
	}
	e.line = n < len(p)
	e.over = !e.insert(unsafe.String(&p[0], n), max)
	return !e.over
}

// remove takes out the text from a to b, the caret then there.
func (e *edit) remove(a, b int) {
	if a >= b {
		return
	}
	copy(e.b[a:], e.b[b:e.n])
	clear(e.b[e.n-(b-a) : e.n])
	e.n -= b - a
	e.at = e.snap(a)
	e.off = e.snap(e.off)
	e.edits++
	e.whole = true
}

// inWord: a letter or a digit; of what is not ASCII, all of it.
func inWord(c byte) bool {
	return c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' || c == '_' || c >= utf8.RuneSelf
}

// wordLeft is where the word before the caret begins, wordRight where the one after it ends.
func (e *edit) wordLeft() int {
	p, was := 0, false
	for q := 0; q < e.at; q = e.after(q) {
		in := inWord(e.b[q])
		if in && !was {
			p = q
		}
		was = in
	}
	return p
}

func (e *edit) wordRight() int {
	q, in := e.at, false
	for q < e.n && (!in || inWord(e.b[q])) {
		in = in || inWord(e.b[q])
		q = e.after(q)
	}
	return q
}

// do is what a key of a line of text does (textKeys); false: act is not one of those that edit. secret: it has no words, as
// where they begin is not to be seen: a word is all of it.
func (e *edit) do(act int, secret bool) bool {
	left, right := 0, e.n
	if act == textWordLeft || act == textWordBack || act == textWordRight {
		if !secret {
			left, right = e.wordLeft(), e.wordRight()
		}
	}
	switch act {
	case textLeft:
		e.at = e.before(e.at)
	case textRight:
		e.at = e.after(e.at)
	case textWordLeft, textHome:
		e.at = left
	case textWordRight, textEnd:
		e.at = right
	case textBack:
		e.remove(e.before(e.at), e.at)
	case textDelete:
		e.remove(e.at, e.after(e.at))
	case textWordBack, textToStart:
		e.remove(left, e.at)
	case textToEnd:
		e.remove(e.at, e.n)
	default:
		return false
	}
	return true
}

// event is input, and the keys that edit: all a filter has a use for but how it ends.
func (e *edit) event(ev term.Event, max int) (took, all bool) {
	if act, ok := Match(textKeys[:], ev); ok && e.do(act, false) {
		return true, true
	}
	return e.input(ev, max)
}

// edits is whether st is a key that edits a line of text.
func edits(st Stroke) bool {
	for i := range textKeys {
		if a := textKeys[i].Act; a == textTake || a == textEnter || a == textEsc {
			continue
		}
		for _, k := range &textKeys[i].Keys {
			if k == st && k.Key != 0 {
				return true
			}
		}
	}
	return false
}

// input takes a key that types a character, or a paste (took false: neither). all: it fitted.
func (e *edit) input(ev term.Event, max int) (took, all bool) {
	switch ev.Kind {
	case term.KindPasteStart:
		e.cut, e.line, e.over = 0, false, false
		e.pasted, e.from = true, e.at
	case term.KindPaste:
		return true, e.paste(ev.Data, max)
	case term.KindPasteEnd:
		e.pasted = false
		clear(e.part[:])
	case term.KindKey:
		r := typedRune(ev)
		if r == 0 {
			return false, true
		}
		var b [utf8.UTFMax]byte
		return true, e.insert(unsafe.String(&b[0], utf8.EncodeRune(b[:], r)), max)
	default:
		return false, true
	}
	return true, true
}

// draw draws as much of the text as fits between the columns x and end around the caret, and puts the cursor there. The
// last column is the caret's behind text that fills the rest, or the mark of more to come; the one before x has the mark of
// what is left out before. ghost is shown dim behind the text, empty instead of none.
func (e *edit) draw(f *Frame, x, y, end int, ghost, empty string) {
	room := end - x - 1
	if room < 1 {
		return
	}
	t := f.Look.Theme
	dim := t.Word(t.Muted)
	if dim.Fg == 0 || !f.S.Color {
		dim.Attr |= draw.Dim
	}
	if e.n == 0 {
		f.Text(x, y, room, empty, dim)
		f.Caret(x, y)
		return
	}
	e.off = e.scroll(room)
	was := f.S.Enter(layout.Rect{X: x, Y: y, W: room, H: 1})
	if e.secret {
		f.S.Fill(0, 0, e.cells(e.off, e.n), "*", t.Text)
	} else {
		from := e.off
		for from < e.at && e.cells(from, e.after(from)) == 0 { // the letter before it is not seen, and it is no '?'
			from = e.after(from)
		}
		at := f.S.TextBytes(0, 0, e.b[from:e.n], t.Text)
		if e.at == e.n {
			f.S.Text(at, 0, ghost, dim)
		}
	}
	f.S.Leave(was)
	if e.off > 0 {
		f.S.Text(x-1, y, "<", dim)
	}
	if e.cells(e.off, e.n) > room {
		f.S.Text(end-1, y, ">", dim)
	}
	f.Caret(x+e.cells(e.off, e.at), y)
}

// cells is how many the text from byte a to b takes as it is drawn.
func (e *edit) cells(a, b int) int {
	s := e.string()
	n := 0
	for i := a; i < b; {
		k, w, _ := draw.Next(s[i:b])
		if w == 0 && !e.secret { // a '?', but for a break between words: what is beside it says so
			if r, _ := utf8.DecodeRuneInString(s[i:]); !unseen.Plain(r) && !unseen.Kept(s, i, r) {
				w = 1
			}
		}
		if e.secret {
			w = 1
		}
		i += k
		n += w
	}
	return n
}

// scroll is the first byte to show in room cells: as it was while the caret, and the character it is on, are seen, and no
// room is left empty at the end.
func (e *edit) scroll(room int) int {
	off := min(e.off, e.at)
	for need := e.cells(off, e.after(e.at)); off < e.at && need > room; {
		k := e.after(off)
		need -= e.cells(off, k)
		off = k
	}
	last := 0 // the first place the whole rest is seen from
	for left := e.cells(0, e.n); left > room; {
		k := e.after(last)
		left -= e.cells(last, k)
		last = k
	}
	return min(off, last)
}
