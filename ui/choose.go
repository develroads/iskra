package ui

import (
	"strconv"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Option is one of what a Select or a MultiSelect offers. Its words may come from outside.
type Option struct {
	Name string
	Note string // beside it, muted: what tells it from the others, or why it is Off
	Off  bool   // shown, and never chosen: the mark may stand on it, so that it is read
	On   bool   // a MultiSelect's: chosen at first
}

// Select asks for one of Options. / opens a filter: words that must all be in an option's name or note, in any case.
//
//	s := &ui.Select{Question: "Which region?", Flag: "--region", Options: regions}
//	if err := ui.Ask(t, s); err != nil { ... }
//	region := regions[s.Chosen()]
//
// Its fields are set before it is asked. With nothing to choose nothing is asked: term.ErrNoAnswer.
type Select struct {
	Question string
	Options  []Option
	Default  int    // the option marked at first (the next that is not Off)
	Flag     string // what answers it where nobody can be asked ("--region")

	step question
	list list
}

// Chosen is the index in Options of the answer, -1 while there is none or when it was given up.
func (s *Select) Chosen() int {
	if s.step.state != stepAnswered {
		return -1
	}
	return s.list.cur
}

// MultiSelect asks for any of Options: Space marks one, a marks all that are shown (or none of them), Enter answers.
// Where fewer than Min can be chosen nothing is asked: term.ErrNoAnswer; where none can and none need be, the answer is
// none.
type MultiSelect struct {
	Question string
	Options  []Option
	Min      int    // fewer are refused
	Flag     string // what answers it where nobody can be asked ("--with")

	step question
	list list
	on   []bool
}

// Chosen is the indices in Options of the answer, in their order; none while there is no answer or when it was given up.
func (m *MultiSelect) Chosen() []int {
	if m.step.state != stepAnswered {
		return nil
	}
	var c []int
	for i, on := range m.on {
		if on {
			c = append(c, i)
		}
	}
	return c
}

const (
	listUp = iota + 1
	listDown
	listPageUp
	listPageDown
	listFirst
	listLast
	listFilter
	listEnter
	listLeave
	listMark
	listAll
	listErase
	listClear
)

// filterMax is the most bytes of a filter.
const filterMax = 128

// keyTable has room for the keys that work now, of any of the tables below.
type keyTable [12]Binding

// Three tables: what the keys do while a filter is typed is another thing, and so is what Space does in a Select.
var (
	oneKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: 'p', Mod: term.ModCtrl}}, Act: listUp, Hint: Hint{"↑↓", "move"}},
		{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: listEnter, Hint: Hint{"enter", "select"}},
		{Keys: [4]Stroke{{Key: '/'}}, Act: listFilter, Hint: Hint{"/", "filter"}},
		{Keys: cancels, Act: listLeave, Hint: Hint{"esc", "cancel"}},
		{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'j'}, {Key: 'n', Mod: term.ModCtrl}}, Act: listDown},
		{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: listPageUp},
		{Keys: [4]Stroke{{Key: term.KeyPageDown}}, Act: listPageDown},
		{Keys: [4]Stroke{{Key: term.KeyHome}, {Key: 'g'}}, Act: listFirst},
		{Keys: [4]Stroke{{Key: term.KeyEnd}, {Key: 'G'}}, Act: listLast},
	}
	manyKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'k'}, {Key: 'p', Mod: term.ModCtrl}}, Act: listUp, Hint: Hint{"↑↓", "move"}},
		{Keys: [4]Stroke{{Key: ' '}, {Key: 'x'}}, Act: listMark, Hint: Hint{"space", "toggle"}},
		{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: listEnter, Hint: Hint{"enter", "confirm"}},
		{Keys: [4]Stroke{{Key: 'a'}}, Act: listAll, Hint: Hint{"a", "all"}},
		{Keys: [4]Stroke{{Key: '/'}}, Act: listFilter, Hint: Hint{"/", "filter"}},
		{Keys: cancels, Act: listLeave, Hint: Hint{"esc", "cancel"}},
		{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'j'}, {Key: 'n', Mod: term.ModCtrl}}, Act: listDown},
		{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: listPageUp},
		{Keys: [4]Stroke{{Key: term.KeyPageDown}}, Act: listPageDown},
		{Keys: [4]Stroke{{Key: term.KeyHome}, {Key: 'g'}}, Act: listFirst},
		{Keys: [4]Stroke{{Key: term.KeyEnd}, {Key: 'G'}}, Act: listLast},
	}
	// Enter says what it does in a MultiSelect; Text is Esc's, as that one is never left out.
	filterKeys = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyUp}, {Key: 'p', Mod: term.ModCtrl}}, Act: listUp, Hint: Hint{"↑↓", "move"}},
		{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: listEnter, Hint: Hint{"enter", "keep filter"}},
		{Keys: cancels, Act: listLeave, Hint: Hint{"esc", "no filter"}, Text: true},
		{Keys: [4]Stroke{{Key: term.KeyDown}, {Key: 'n', Mod: term.ModCtrl}}, Act: listDown},
		{Keys: [4]Stroke{{Key: term.KeyPageUp}}, Act: listPageUp},
		{Keys: [4]Stroke{{Key: term.KeyPageDown}}, Act: listPageDown},
		{Keys: [4]Stroke{{Key: term.KeyBackspace}, {Key: 'h', Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModCtrl}, {Key: term.KeyBackspace, Mod: term.ModShift}}, Act: listErase},
		{Keys: [4]Stroke{{Key: 'u', Mod: term.ModCtrl}}, Act: listClear},
	}
)

// list is what the two share: the options shown, the one marked, the filter, the part in view.
type list struct {
	opts   []Option
	shown  []int32 // the options the filter lets through
	cur    int     // the option marked, -1: none is shown
	own    int     // the one the user marked, where the mark is again once the filter lets it through
	top    int     // the first row in view, in shown
	page   int     // the rows in view, last time
	noteX  int     // the notes' column, from the names'
	begun  bool
	typing bool  // the keys are the filter's
	q      *edit // the filter, from the first / on: most lists are never filtered, and an edit is a kilobyte
	at     [64]byte
	tail   Ease // the light behind the mark, on its way to it
	flash  Ease // 1: an option was chosen or not now
	struck int  // which, -1: all
}

// begin takes the options, once, before the first frame.
func (l *list) begin(opts []Option, cur int) {
	if l.begun {
		return
	}
	l.begun, l.opts, l.page = true, opts, 1
	l.shown = make([]int32, 0, len(opts))
	for i := range opts {
		l.noteX = max(l.noteX, draw.SafeWidth(opts[i].Name)+2)
	}
	l.own = -1
	for i := range opts { // cur, or the first after it that can be chosen, or the first of all
		if k := (max(cur, 0) + i) % len(opts); !opts[k].Off {
			l.own = k
			break
		}
	}
	l.sift()
}

// reopen is the list as it was marked, without a filter.
func (l *list) reopen() {
	if l.begun {
		l.typing = false
		l.clear()
		l.sift()
	}
}

// filter is what the options are sifted by.
func (l *list) filter() []byte {
	if l.q == nil {
		return nil
	}
	return l.q.text()
}

func (l *list) clear() {
	if l.q != nil {
		*l.q = edit{}
	}
}

// sift is the filter over the options. The user's own mark holds while it is shown; else the first shown that can be
// chosen is marked, or the first.
func (l *list) sift() {
	l.shown = l.shown[:0]
	first, q := -1, l.filter()
	l.cur, l.top = -1, 0
	for i := range l.opts {
		if o := &l.opts[i]; matches(o.Name, o.Note, q) {
			if i == l.own {
				l.cur = i
			}
			if first < 0 && !o.Off {
				first = i
			}
			l.shown = append(l.shown, int32(i))
		}
	}
	if l.cur < 0 {
		if l.cur = first; first < 0 && len(l.shown) > 0 {
			l.cur = int(l.shown[0])
		}
	}
}

// takes is whether the one marked can be chosen.
func (l *list) takes() bool { return l.cur >= 0 && !l.opts[l.cur].Off }

// able is how many can be chosen, of all.
func (l *list) able() int {
	n := 0
	for i := range l.opts {
		if !l.opts[i].Off {
			n++
		}
	}
	return n
}

// pos is where the one marked stands in shown, -1: nowhere.
func (l *list) pos() int {
	for i, k := range l.shown {
		if int(k) == l.cur {
			return i
		}
	}
	return -1
}

// move does what act says to the mark; false: act is something else. Every option is passed, those that are off too: a
// reason nobody can reach is none.
func (l *list) move(act int) bool {
	at, last := l.pos(), len(l.shown)-1
	switch act {
	case listUp:
		if at--; at < 0 {
			at = last
		}
	case listDown:
		if at++; at > last {
			at = 0
		}
	case listPageUp:
		at = max(at-l.page, 0)
	case listPageDown:
		at = min(at+l.page, last)
	case listFirst:
		at = 0
	case listLast:
		at = last
	default:
		return false
	}
	l.cur = int(l.shown[at])
	l.own = l.cur
	return true
}

// keys puts in t the table base without what would do nothing now: no hint is shown for it, and it is another's key.
func (l *list) keys(t *keyTable, base []Binding, many bool) []Binding {
	n := 0
	for i := range base {
		b, ok := base[i], true
		switch b.Act {
		case listUp, listDown, listPageUp, listPageDown, listFirst, listLast:
			ok = len(l.shown) > 1
		case listMark:
			ok = l.takes()
		case listAll:
			ok = l.anyShown()
		case listEnter:
			if ok = l.takes() || many && (!l.typing || len(l.shown) > 0); !many {
				b.Hint.Word = "select"
			}
		case listFilter:
			ok = len(l.opts) > 0
		case listErase, listClear:
			ok = len(l.filter()) > 0
		case listLeave:
			if l.filtered() {
				b.Hint.Word = "no filter"
			}
		}
		if ok {
			t[n] = b
			n++
		}
	}
	return t[:n]
}

// anyShown is whether any that is shown can be chosen.
func (l *list) anyShown() bool {
	for _, k := range l.shown {
		if !l.opts[k].Off {
			return true
		}
	}
	return false
}

// input is what a key or a paste does to the filter being typed; false: it is no text.
func (l *list) input(ev term.Event) bool {
	if !l.typing {
		return false
	}
	took, _ := l.q.event(ev, filterMax)
	if took {
		l.sift()
	}
	return took
}

// filterKey is act where it is the filter's: Esc drops the filter there is, and does not leave the question.
func (l *list) filterKey(act int) bool {
	switch {
	case act == listFilter:
		if l.typing = true; l.q == nil {
			l.q = new(edit)
		}
		return true
	case act == listErase:
		l.q.remove(l.q.before(l.q.at), l.q.at)
	case act == listClear:
		l.clear()
	case act == listLeave && l.filtered():
		l.typing = false
		l.clear()
	default:
		return false
	}
	l.sift()
	return true
}

// filtered is whether a filter is typed, or being typed. (15 callers: written into each, 1.7 KB.)
//
//go:noinline
func (l *list) filtered() bool { return l.typing || len(l.filter()) > 0 }

// height is the rows of all options, filtered or not (what is below does not jump), and the filter's own.
func (l *list) height() (least, want int) {
	least, want = 1, max(len(l.opts), 1)+1 // and an empty one
	if l.filtered() {
		least, want = least+1, want+1
	}
	return least, want
}

// room is what of rows the options and the filter have: where not all are seen anyway, one stays empty above the hints.
func (l *list) room(rows int) int {
	if rows > 5 && len(l.opts)+b2i(l.filtered()) > rows {
		return rows - 1
	}
	return rows
}

// where is what the foot says before the hints: "3/40" while not all that is shown is in view; and with a filter or out
// of view, how many are chosen (on, a MultiSelect's), that none is answered unseen.
func (l *list) where(rows int, on []bool) []byte {
	b := l.at[:0]
	if l.filtered() {
		rows--
	}
	if at := l.pos(); at >= 0 && len(l.shown) > rows {
		b = strconv.AppendInt(b, int64(at+1), 10)
		b = strconv.AppendInt(append(b, '/'), int64(len(l.shown)), 10)
	} else if !l.filtered() {
		return nil
	}
	if n := count(on); n > 0 {
		if len(b) > 0 {
			b = append(b, ", "...)
		}
		b = append(strconv.AppendInt(b, int64(n), 10), " chosen"...)
	}
	return b
}

func count(on []bool) int {
	n := 0
	for _, o := range on {
		if o {
			n++
		}
	}
	return n
}

// draw draws the filter, then the options in rows rows from y; on: which are chosen (nil: a Select's one mark).
func (l *list) draw(f *Frame, y, rows int, on []bool) {
	if rows > 1 && l.filtered() {
		l.drawFilter(f, y)
		y, rows = y+1, rows-1
	}
	if rows < 1 {
		return
	}
	t, g := f.Look.Theme, f.Look.Glyphs
	l.page = rows
	if len(l.shown) == 0 {
		why := "no match"
		if len(l.opts) == 0 {
			why = "nothing to choose from"
		}
		f.Text(stepX, y, f.W-stepX, why, t.Word(t.Muted))
		return
	}
	if at := l.pos(); at >= 0 {
		l.top = min(max(l.top, at-rows+1), at)
	}
	l.top = max(min(l.top, len(l.shown)-rows), 0)
	x, on1, off1 := stepX, g.Radio, g.RadioOff
	if on != nil {
		x, on1, off1 = stepX+1, g.Check, g.CheckOff
	}
	w := draw.SafeWidth(off1)
	nameX := x + w + 1
	room := f.W - nameX
	noteX := min(l.noteX, max(room/2, 20))
	for i, k := range l.shown[l.top:min(l.top+rows, len(l.shown))] {
		o, y := &l.opts[k], y+i
		mark, ms, ns, nt := off1, t.Muted, t.Text, t.Word(t.Muted)
		was := f.S.Enter(layout.Rect{W: f.W, H: f.H})
		cur := int(k) == l.cur
		if cur {
			ns.Attr |= draw.Bold
			if f.filled() { // the row filled, as far as prose goes
				f.S.Fill(stepX-1, y, min(f.W, 80)-stepX+1, " ", t.Selected)
				f.S.Under(t.Selected)
				ns.Fg, nt = t.Selected.Fg, t.Selected
			}
		}
		switch {
		case o.Off:
			mark, ns = g.Cancelled, t.Word(t.Muted)
			if on == nil && cur { // the mark is here, and takes nothing
				mark, ms = g.Pointer, t.Accent
			}
		case on == nil && cur:
			mark, ms = on1, t.Accent
		case on != nil && on[k]:
			mark, ms = on1, t.Accent
		}
		if on != nil && cur {
			f.S.Text(stepX-1, y, g.Pointer, t.Accent)
		}
		f.S.Text(x+(w-draw.SafeWidth(mark))/2, y, mark, ms)
		note := o.Note
		if note == "" && o.Off {
			note = "not available"
		}
		nameW, noteW := draw.SafeWidth(o.Name), draw.SafeWidth(note)
		nx, nameRoom := max(nameW+2, noteX), room
		if o.Off && nx+noteW > room { // why it is off is not left out: the name gives way
			nx = min(nameW+2, room-min(noteW, room-2-min(nameW, room/3)))
			nameRoom = max(nx-2, 0)
		}
		f.Text(nameX, y, min(nameRoom, room), o.Name, ns)
		if note != "" && (nx+noteW <= room || o.Off || room-nx >= 12) {
			f.Text(nameX+nx, y, room-nx, note, nt)
		}
		f.S.Leave(was)
	}
	l.glow(f, y, rows, x)
}

func (l *list) strike(i int) {
	l.struck = i
	l.flash.Set(1)
}

// glow draws the warmth of the marked option and what cools behind it, and the light of a check that was set.
func (l *list) glow(f *Frame, y, rows, x int) {
	at, to, w := l.pos(), min(l.top+rows, len(l.shown)), min(f.W, 80)-stepX+1
	if at >= l.top && at < to {
		f.heat(stepX-1, y+at-l.top, w, 1)
	}
	f.trail(&l.tail, at, l.top, to, stepX-1, y, w, x)
	flash := f.light(&l.flash, 0, Soft)
	for i := l.top; i < to && flash > 0; i++ {
		if l.struck < 0 || l.struck == int(l.shown[i]) {
			f.Tint(layout.Rect{X: x, Y: y + i - l.top, W: 1, H: 1}, f.Look.spark(), flash)
		}
	}
}

// drawFilter draws the filter, the terminal's cursor in it while it is typed, and how many options it lets through.
func (l *list) drawFilter(f *Frame, y int) {
	t := f.Look.Theme
	x, end := f.S.Text(stepX, y, "/", t.Accent)+1, f.W
	b := strconv.AppendInt(l.at[:0], int64(len(l.shown)), 10)
	b = strconv.AppendInt(append(b, " of "...), int64(len(l.opts)), 10)
	if n := len(b) + 2; end-x-n >= 12 {
		end -= n
	} else {
		b = nil // the filter goes before the count
	}
	if l.typing {
		l.q.draw(f, x, y, end, "", "")
		x += l.q.cells(min(l.q.off, l.q.n), l.q.n) // (off is of the last text drawn: an empty one leaves it)
	} else {
		x = f.Text(x, y, end-x-1, l.q.string(), t.Text)
	}
	f.S.TextBytes(min(x+1, end)+2, y, b, t.Word(t.Muted))
}

// matches is whether every word of q is in name or in note, in any case.
func matches(name, note string, q []byte) bool {
	for {
		w, rest := word(q)
		if w == "" {
			return true
		}
		if !holds(name, w) && !holds(note, w) {
			return false
		}
		q = rest
	}
}

// word is the first word of q, where it is, and what comes after it; none: "".
func word(q []byte) (w string, rest []byte) {
	for len(q) > 0 && q[0] == ' ' {
		q = q[1:]
	}
	n := 0
	for n < len(q) && q[n] != ' ' {
		n++
	}
	return unsafe.String(unsafe.SliceData(q), n), q[n:]
}

// holds is whether w is in s, by folded characters.
func holds(s, w string) bool {
	for {
		a, b := s, w
		for len(a) > 0 && len(b) > 0 {
			r, n := utf8.DecodeRuneInString(a)
			q, m := utf8.DecodeRuneInString(b)
			if fold(r) != fold(q) {
				break
			}
			a, b = a[n:], b[m:]
		}
		if b == "" {
			return true
		}
		if a == "" {
			return false
		}
		_, n := utf8.DecodeRuneInString(s)
		s = s[n:]
	}
}

// fold is the one rune for all that differ in case alone.
func fold(r rune) rune {
	if r < 0x80 {
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	return unicode.ToLower(unicode.ToUpper(r))
}

func (s *Select) begin() { s.list.begin(s.Options, s.Default) }

// Open is the question asked, or asked again with what was marked and no filter (Opener). With nothing to choose it is
// done: term.ErrNoAnswer.
func (s *Select) Open() (done bool, err error) {
	s.begin()
	s.step.reopen()
	s.list.reopen()
	if s.list.able() == 0 {
		return true, term.ErrNoAnswer
	}
	return false, nil
}

// Undo, Wipe and Said are Stepper's.
func (s *Select) Undo()                           { s.step.reopen() }
func (s *Select) Wipe()                           {}
func (s *Select) Said() (question, answer string) { return s.step.says(s.Question) }

func (s *Select) answered() bool { return s.step.state == stepAnswered }
func (s *Select) none()          { s.step.end(term.ErrNoAnswer.Error()) }

func (s *Select) keys(t *keyTable) []Binding {
	if s.list.typing {
		return s.list.keys(t, filterKeys, false)
	}
	return s.list.keys(t, oneKeys, false)
}

// Keys is what the keys do now, or the filter's while it is typed (Keyed).
func (s *Select) Keys(dst []Binding) []Binding {
	s.begin()
	var t keyTable
	return s.step.keys(dst, s.keys(&t))
}

// Height is the question, its rows and the hints (Widget).
func (s *Select) Height(width int) (int, int) {
	s.begin()
	least, want := s.list.height()
	return s.step.height(s.Question, width, least, want)
}

// Draw draws it as it stands, or once it has ended what stays of it (Widget).
func (s *Select) Draw(f *Frame) {
	s.begin()
	var t keyTable
	least, _ := s.list.height()
	_, rows := s.step.between(f, s.Question, least)
	y, rows := s.step.draw(f, s.Question, least, s.keys(&t), s.list.where(s.list.room(rows), nil))
	s.list.draw(f, y, s.list.room(rows), nil)
}

// Event takes a key or a paste (Widget).
func (s *Select) Event(ev term.Event) Result {
	if r, over := s.step.over(); over {
		return r
	}
	s.begin()
	var t keyTable
	act, ok := Match(s.keys(&t), ev)
	switch {
	case !ok:
		if s.list.input(ev) {
			return Used
		}
		return Ignored
	case ctrlC(ev):
		return s.step.giveUp()
	case s.list.filterKey(act) || s.list.move(act):
		return Used
	case act == listLeave:
		return s.step.giveUp()
	}
	s.list.own = s.list.cur // it is the user's now, though a filter marked it
	return s.step.answer(s.Options[s.list.cur].Name)
}

func ctrlC(ev term.Event) bool { return ev.Key == 'c' && ev.Mod&term.ModCtrl != 0 }

func (m *MultiSelect) begin() {
	if m.list.begun {
		return
	}
	m.list.begin(m.Options, 0)
	m.on = make([]bool, len(m.Options))
	for i, o := range m.Options {
		m.on[i] = o.On && !o.Off
	}
}

// Open is as Select's. It is done where fewer than Min can be chosen, term.ErrNoAnswer; and where none can and none need
// be, answered none.
func (m *MultiSelect) Open() (done bool, err error) {
	m.begin()
	m.step.reopen()
	m.list.reopen()
	switch n := m.list.able(); {
	case n < m.Min:
		return true, term.ErrNoAnswer
	case n == 0:
		m.step.answer(m.names(m.on))
		return true, nil
	}
	return false, nil
}

// Undo, Wipe and Said are Stepper's.
func (m *MultiSelect) Undo()                           { m.step.reopen() }
func (m *MultiSelect) Wipe()                           {}
func (m *MultiSelect) Said() (question, answer string) { return m.step.says(m.Question) }

func (m *MultiSelect) answered() bool { return m.step.state == stepAnswered }
func (m *MultiSelect) none()          { m.step.end(term.ErrNoAnswer.Error()) }

func (m *MultiSelect) keys(t *keyTable) []Binding {
	if m.list.typing {
		return m.list.keys(t, filterKeys, true)
	}
	return m.list.keys(t, manyKeys, true)
}

// Keys is as Select's (Keyed).
func (m *MultiSelect) Keys(dst []Binding) []Binding {
	m.begin()
	var t keyTable
	return m.step.keys(dst, m.keys(&t))
}

// Height is the question, its rows and the hints (Widget).
func (m *MultiSelect) Height(width int) (int, int) {
	m.begin()
	least, want := m.list.height()
	return m.step.height(m.Question, width, least, want)
}

// Draw draws it as it stands, or once it has ended what stays of it (Widget).
func (m *MultiSelect) Draw(f *Frame) {
	m.begin()
	var t keyTable
	least, _ := m.list.height()
	_, rows := m.step.between(f, m.Question, least)
	y, rows := m.step.draw(f, m.Question, least, m.keys(&t), m.list.where(m.list.room(rows), m.on))
	m.list.draw(f, y, m.list.room(rows), m.on)
}

// Event takes a key or a paste (Widget).
func (m *MultiSelect) Event(ev term.Event) Result {
	if r, over := m.step.over(); over {
		return r
	}
	m.begin()
	var t keyTable
	act, ok := Match(m.keys(&t), ev)
	switch {
	case !ok:
		if m.list.input(ev) {
			return m.step.typed()
		}
		return Ignored
	case ctrlC(ev):
		return m.step.giveUp()
	case m.list.filterKey(act) || m.list.move(act):
		return m.step.typed()
	}
	switch act {
	case listLeave:
		return m.step.giveUp()
	case listMark:
		m.on[m.list.cur] = !m.on[m.list.cur]
		m.list.strike(m.list.cur)
	case listAll:
		m.all()
		m.list.strike(-1)
	case listEnter:
		if m.list.typing { // the filter is kept, and so is the mark, also once it is cleared
			m.list.typing, m.list.own = false, m.list.cur
			break
		}
		if n := m.list.able(); n < m.Min { // no answer will do: no use to refuse it for ever
			return m.step.end("only " + strconv.Itoa(n) + " can be chosen, " + strconv.Itoa(m.Min) + " are needed")
		}
		if count(m.on) < m.Min {
			return m.step.refuse(m.few())
		}
		return m.step.answer(m.names(m.on))
	}
	return m.step.typed()
}

// all marks all that are shown, or none of them where all are already.
func (m *MultiSelect) all() {
	on := false
	for _, k := range m.list.shown {
		on = on || !m.on[k] && !m.Options[k].Off
	}
	for _, k := range m.list.shown {
		m.on[k] = on && !m.Options[k].Off
	}
}

func (m *MultiSelect) few() string { return "Choose at least " + strconv.Itoa(m.Min) }

// names are the options that are on, as many as an answer's rows take, and how many more there are.
func (m *MultiSelect) names(on []bool) string {
	room, left := m.step.room, count(on)
	if room == 0 { // never drawn
		room = proseRoom(proseMax)
	}
	if left == 0 {
		return "none"
	}
	said, all := "", left
	for i := range on {
		if !on[i] {
			continue
		}
		next := m.Options[i].Name
		if said != "" {
			next = said + ", " + next
		}
		left--
		full := next
		if left > 0 {
			full += more(left)
		}
		if wrapRows(full, room) > saidMax {
			if left++; left == all {
				return strconv.Itoa(all) + " chosen"
			}
			return said + more(left)
		}
		said = next
	}
	return said
}

func more(n int) string { return ", and " + strconv.Itoa(n) + " more" }
