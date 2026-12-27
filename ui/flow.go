package ui

import (
	"slices"
	"strconv"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Step is one question of a Flow. Steps of which only one is asked, by their conditions, may share a Prompt (a pointer, as
// all of the package's are): its answer is that of the one asked. Reached a second time on one way, a Prompt has its answer
// already and is passed over. A Flow is no step of another: list its steps instead, with a condition for the group.
type Step struct {
	Ask Prompt
	If  func() bool // whether it is asked, by the answers before it (nil: always); called each time it is reached
}

// Flow asks one question after another on one rail, each answered one left above the next, and is a question itself.
// Shift-Tab goes back to the one before, which has its answer still marked; those after it are asked again.
//
//	flow := &ui.Flow{Title: "new app", Steps: []ui.Step{
//		{Ask: name}, {Ask: db}, {Ask: password, If: func() bool { return db.Chosen() == postgres }},
//	}}
//	if err := ui.Ask(t, flow); err != nil { ... }
//
// It takes all the rows it has a use for. Where the window has not that many, the answers come closer together, all of
// them alike: first without the rail between them, then a row each; then the oldest are out of the frame, counted. They are
// never left above the frame while it is asked: gone back to, they would be there twice.
//
// Its fields are set before it is asked. An answer counts only where the way led past it: see Answered.
type Flow struct {
	Title string
	Steps []Step

	path  []passed // the steps reached, in order; the last is open, until the flow has ended
	begun bool
	state Result // Finished or GaveUp once it ended
	err   error

	// the frame, by fit
	shape  shape
	hidden int // of path, the first ones that are out of the frame
	col    int // where the answers of one row stand
	titled bool
	openY  int
	openH  int
	run    Ease // the light on its way to the open step
}

// passed is a step on the way.
type passed struct {
	step  int32
	rows  int32
	asked bool // not over as it was opened
	brief bool // question and answer on one row
}

// shape is how the answers stand, one for all of them.
type shape uint8

const (
	loose shape = iota // a row of the rail between them
	tight
	brief // one row each, where the step can say it so (Stepper)
)

const (
	openGood = 12 // the rows an open step gets before the answers above it keep theirs
	keepQ    = 12 // the columns that a question keeps beside its answer
)

// Open is the flow asked from its first step, or asked again, each step with what it holds (Opener). It is done where no
// step is to be asked.
func (w *Flow) Open() (done bool, err error) {
	w.undo(0)
	w.begun, w.state, w.err = true, 0, nil
	w.run.Set(0)
	for i := range w.Steps {
		if f, ok := w.Steps[i].Ask.(interface{ isFlow() bool }); ok && f.isFlow() {
			w.state, w.err = GaveUp, errFlow
			return true, w.err
		}
	}
	if cap(w.path) < len(w.Steps) {
		w.path = make([]passed, 0, len(w.Steps))
	}
	if w.next(0) {
		return true, w.err
	}
	return false, nil
}

const errFlow term.Error = "a Flow is no step of a Flow: list its steps instead"

func (w *Flow) isFlow() bool { return true }

func (w *Flow) begin() {
	if !w.begun {
		w.Open()
	}
}

// undo takes the steps from the place i on off the way.
func (w *Flow) undo(i int) {
	for k := i; k < len(w.path); k++ {
		undo(w.Steps[w.path[k].step].Ask)
	}
	w.path = w.path[:min(i, len(w.path))]
}

func undo(p Prompt) {
	if s, ok := p.(Stepper); ok {
		s.Undo()
	}
}

// Answered is whether p was asked on the way taken, and is answered: not where it was skipped, though it may have an answer
// from being asked elsewhere, nor where it has been asked again since; and nothing is once the flow was given up.
func (w *Flow) Answered(p Prompt) bool {
	if w.state == GaveUp || !w.met(p, w.closed()) {
		return false
	}
	a, ok := p.(interface{ answered() bool })
	return !ok || a.answered()
}

// Err is why the flow could not go on where a step had nothing to ask with (term.ErrNoAnswer); Ask says ErrGivenUp then.
func (w *Flow) Err() error { return w.err }

// met is whether p is among the first n steps on the way.
func (w *Flow) met(p Prompt, n int) bool {
	is := bare(p)
	for i := range n {
		if bare(w.Steps[w.path[i].step].Ask) == is {
			return true
		}
	}
	return false
}

// next opens the first step from i on that is to be asked. over: there is none, or w.err says why it cannot be.
func (w *Flow) next(i int) (over bool) {
	for ; i < len(w.Steps); i++ {
		s := &w.Steps[i]
		if s.If != nil && !s.If() || w.met(s.Ask, len(w.path)) {
			continue
		}
		w.path = append(w.path, passed{step: int32(i)})
		undo(s.Ask) // it may have been asked before, elsewhere
		done := false
		if o, ok := s.Ask.(Opener); ok {
			done, w.err = o.Open()
		}
		if w.err != nil {
			if n, ok := s.Ask.(interface{ none() }); ok { // it says so
				n.none()
			}
			w.leave()
			return true
		}
		if !done {
			w.path[len(w.path)-1].asked = true
			w.run.Set(0)
			return false
		}
	}
	w.state = Finished
	return true
}

// leave gives the flow up. A secret typed on the way is not kept.
func (w *Flow) leave() {
	w.state = GaveUp
	for i := range w.path {
		if s, ok := w.Steps[w.path[i].step].Ask.(Stepper); ok {
			s.Wipe()
		}
	}
}

// before is the place on the way of the step to go back to, -1: none.
func (w *Flow) before() int {
	i := len(w.path) - 2
	for i >= 0 && !w.path[i].asked {
		i--
	}
	return i
}

// back opens the step at to on the way again, undone like what came after it, or a prompt that remembers its answer would
// have ended before the first key.
func (w *Flow) back(to int) {
	step := w.path[to].step
	w.undo(to)
	w.path = append(w.path, passed{step: step, asked: true})
	w.run.Set(0)
	if o, ok := w.open().(Opener); ok {
		o.Open()
	}
}

// open is the step that has the keys: the last on the way.
func (w *Flow) open() Prompt { return w.Steps[w.path[len(w.path)-1].step].Ask }

// Event takes a key, a paste or the mouse: Shift-Tab is the flow's where there is a step to go back to, all else the open
// step's (Widget).
func (w *Flow) Event(ev term.Event) Result {
	w.begin()
	if w.state != 0 {
		return w.state
	}
	if presses(ev) {
		w.run.End()
	}
	p := w.open()
	if ev.Kind == term.KindKey && ev.Type != term.Release && ctrlC(ev) {
		p.Event(ev)
		w.leave()
		return GaveUp
	}
	if _, ok := Match(backKey[:], ev); ok {
		if to := w.before(); to >= 0 {
			w.back(to)
			return Used
		}
	}
	if ev.Kind == term.KindMouse {
		if ev.Y -= w.openY; ev.Y < 0 || ev.Y >= w.openH {
			return Ignored
		}
	}
	switch r := p.Event(ev); r {
	case Finished:
		if w.next(int(w.path[len(w.path)-1].step) + 1) {
			return w.state
		}
		return Used
	case GaveUp, Quit:
		w.leave()
		return r
	default:
		return r
	}
}

// Keys are the open step's, and Shift-Tab where there is a step to go back to (Keyed).
func (w *Flow) Keys(dst []Binding) []Binding {
	w.begin()
	if w.state != 0 {
		return append(dst, anyKey[:]...)
	}
	n := len(dst)
	dst = keysIn(w.open(), dst)
	if w.before() < 0 {
		return dst
	}
	at := n // the flow has it before the step; it stands where Hints puts it
	for i := n; i < len(dst); i++ {
		if k := dst[i].Keys[0].Key; k == term.KeyEnter {
			at = i + 1
			break
		} else if k == term.KeyEscape {
			at = i
			break
		}
	}
	return slices.Insert(dst, at, backKey[0])
}

// Height is what the open step needs at least, and all there is to show (Widget).
func (w *Flow) Height(width int) (int, int) {
	w.begin()
	if w.err == errFlow {
		n := wrapRows(w.err.Error(), proseRoom(width))
		return n, n
	}
	need := w.measure(width, loose)
	if w.state != 0 {
		return 1, max(need, 1)
	}
	least, want := w.open().Height(width)
	return max(least, 1), max(need+want, 1)
}

// rowsIn is how many of rows rows it has a use for (AskRows), where what the host was told of its height is its own: a type
// that embeds a Flow may have another Height.
func (w *Flow) rowsIn(width, rows, least, want int) (int, bool) {
	if l, n := w.Height(width); l != least || n != want {
		return 0, false
	}
	return max(min(w.fit(width, rows)+w.openH, rows), 1), true
}

// closed is how many steps on the way have ended.
func (w *Flow) closed() int {
	if w.state == 0 {
		return max(len(w.path)-1, 0)
	}
	return len(w.path)
}

// gap is the row of the rail below each answer, and below the title.
func (w *Flow) gap() int {
	if w.shape == loose {
		return 1
	}
	return 0
}

// column is where the answers of one row each stand: behind the longest question that leaves its answer room.
func (w *Flow) column(width int) int {
	room, col := proseRoom(width), 0
	for i := range w.closed() {
		if s, ok := w.Steps[w.path[i].step].Ask.(Stepper); ok {
			q, a := s.Said()
			if n := draw.SafeWidth(q); q != "" && n <= room/2 && n+3+draw.SafeWidth(a) <= room {
				col = max(col, n)
			}
		}
	}
	return stepX + col + 3
}

// after is the rows of the rail below answer i: none between two of one row.
func (w *Flow) after(i int) int {
	if i+1 < w.closed() && w.path[i].brief && w.path[i+1].brief {
		return 0
	}
	return w.gap()
}

// measure is the rows of all but the open step in the shape as.
func (w *Flow) measure(width int, as shape) int {
	need, n := 0, w.closed()
	w.shape, w.hidden, w.col = as, 0, w.column(width)
	for i := range n {
		p := &w.path[i]
		ask := w.Steps[p.step].Ask
		_, h := ask.Height(width)
		p.rows, p.brief = int32(h), false
		if s, ok := ask.(Stepper); ok && h > 1 {
			if q, a := s.Said(); q != "" && (as == brief || stepX+draw.SafeWidth(q)+3 <= w.col && w.col-stepX+draw.SafeWidth(a) <= proseRoom(width)) {
				p.rows, p.brief = 1, true
			}
		}
		need += int(p.rows)
	}
	for i := range n {
		need += w.after(i)
	}
	if w.state != 0 && need > 0 { // nothing comes after the last
		need -= w.gap()
	}
	if w.titled = w.Title != "" && (w.state == 0 || n > 0); w.titled {
		need += 1 + w.gap()
	}
	return need
}

// fit is what of the flow is drawn in rows rows, and how; it returns the rows of all but the open step. That one comes
// first, then the newest answers.
func (w *Flow) fit(width, rows int) int {
	least, want, good := 0, 0, 0
	if w.state == 0 {
		least, want = w.open().Height(width)
		good = max(least, min(want, openGood))
	}
	need := w.measure(width, loose)
	for as := tight; need+good > rows && as <= brief; as++ {
		need = w.measure(width, as)
	}
	good = min(max(least, min(good, rows-min(need, 2))), rows)
	for n := w.closed(); w.hidden < n && need+good > rows; w.hidden++ {
		if w.hidden == 0 {
			need++ // that says how many
		}
		need -= int(w.path[w.hidden].rows)
	}
	if w.hidden > 0 && need+good > rows {
		need--
		w.hidden = -w.hidden // and is not said
	}
	if w.titled && need+good > rows {
		w.titled = false
		need--
	}
	if w.openH = 0; w.state == 0 {
		w.openH = max(min(want, rows-need), good)
	}
	return need
}

// Draw draws the flow as it stands (Widget).
func (w *Flow) Draw(f *Frame) {
	w.begin()
	t, g, y := f.Look.Theme, f.Look.Glyphs, 0
	if w.err == errFlow {
		f.S.Text(0, 0, g.Fail, t.Fail)
		f.wrap(0, f.H, proseRoom(f.W), w.err.Error(), t.Word(t.Fail))
		return
	}
	w.fit(f.W, f.H)
	gap := func() {
		if w.shape == loose {
			f.S.Text(0, y, g.Rail, t.Border)
			y++
		}
	}
	if w.titled {
		st := t.Word(t.Focus)
		st.Attr |= draw.Bold
		f.S.Text(0, y, g.RailTop, t.Border)
		if f.filled() { // on a quiet block
			st.Bg = t.Surface.Bg
			x := f.Text(stepX, y, f.W-stepX-1, w.Title, st)
			f.S.Text(x, y, " ", st)
			f.S.Text(stepX-1, y, " ", st)
		} else {
			f.Text(stepX, y, f.W-stepX, w.Title, st)
		}
		y++
		gap()
	}
	if w.hidden > 0 {
		var b [48]byte
		s := strconv.AppendInt(append(append(b[:0], g.More...), ' '), int64(w.hidden), 10)
		f.S.Text(0, y, g.Rail, t.Border)
		f.S.TextBytes(stepX, y, append(s, " answered before"...), t.Word(t.Muted))
		y++
	}
	from := 0 // the row of the last answer
	for i := max(w.hidden, -w.hidden); i < w.closed(); i++ {
		p := &w.path[i]
		from = y
		ask := w.Steps[p.step].Ask
		if p.brief {
			f.brief(y, w.col, ask.(Stepper))
		} else {
			f.Draw(ask, layout.Rect{Y: y, W: f.W, H: int(p.rows)}, false)
		}
		if y += int(p.rows); (w.state == 0 || i < w.closed()-1) && w.after(i) > 0 {
			gap()
		}
	}
	if w.state != 0 {
		return
	}
	w.openY = y
	f.back = w.before() >= 0
	f.Draw(w.open(), layout.Rect{Y: y, W: f.W, H: w.openH}, true)
	f.back = false
	w.light(f, from, y)
}

// light runs down the rail from the answer in the row a, or the title, to the end of the open step, which begins in row y: the rail takes its
// colour behind it, what is asked is warm as it passes, and the answer cools.
func (w *Flow) light(f *Frame, a, y int) {
	p := f.light(&w.run, 1, Slow)
	if p == 1 {
		return
	}
	b := y + w.openH - 1
	if w.closed() > w.hidden {
		f.Tint(layout.Rect{X: stepX, Y: a, W: f.W - stepX, H: y - a}, f.Look.spark(), 0.8*(1-p))
	} else if w.titled {
		f.Look.glow(f.S, stepX+int(p*float64(draw.SafeWidth(w.Title)+3)), stepX, f.W, 0, 1)
	}
	head := float64(a) + p*float64(b-a+3)
	for i := y; i <= b; i++ {
		k := (head - float64(i)) / 3
		if k < 1 {
			f.arrive(layout.Rect{X: 1, Y: i, W: f.W - 1, H: 1}, k)
		}
		if k <= 0 {
			f.Tint(layout.Rect{Y: i, W: 1, H: 1}, f.Look.Theme.Soft, 1)
		}
	}
	f.runs(a, b, p)
}

// brief draws a question and its answer on row y, the answer in column col where it has room there. The question gives way first.
func (f *Frame) brief(y, col int, s Stepper) {
	t, g := f.Look.Theme, f.Look.Glyphs
	q, a := s.Said()
	room, qw := proseRoom(f.W), draw.SafeWidth(q)
	between := 2 + draw.SafeWidth(g.Pointer)
	f.S.Text(0, y, g.Answered, t.Muted)
	x := f.Text(stepX, y, max(min(qw, room-between-draw.SafeWidth(a)), min(qw, keepQ)), q, t.Word(t.Muted))
	if x+3 <= col && col+draw.SafeWidth(a) <= stepX+room {
		x = col
	} else {
		x = f.S.Text(x+1, y, g.Pointer, t.Border) + 1
	}
	f.Text(x, y, stepX+room-x, a, t.Text)
}

// Line asks the steps one after another, each as a line, by the same conditions (Prompt). Where nobody can answer it is
// the error of the first step that is to be asked, which names its flag: a program leaves out, by If, what it was given.
func (w *Flow) Line(t *term.Term) error {
	if done, err := w.Open(); done {
		return err
	}
	if w.Title != "" && t.Mode.Input && !t.Mode.NoInput { // a heading, by itself
		t.Write(append(term.AppendSafeString([]byte{'\n'}, w.Title, 0), "\n\n"...))
	}
	for {
		if err := w.open().Line(t); err != nil {
			w.leave()
			return err
		}
		if w.next(int(w.path[len(w.path)-1].step) + 1) {
			return w.err
		}
	}
}
