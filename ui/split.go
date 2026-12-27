package ui

import (
	"strconv"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
)

// Pane is a part of a Split: a widget under its title, or panes of its own.
type Pane struct {
	Title string // over W; panes in its place have titles of their own, and this one is not drawn
	W     Widget
	Panes []Pane // in W's place: side by side, or one below another (Down)
	Down  bool
	// Size is its columns, or in a Down its rows with the title; the zero Track is an equal share. A line is moved within the
	// Min and Max of what is on both sides of it: beside a pane of layout.Cells it stays, and one of layout.Track{Basis: 24} is
	// 24 columns until it is moved. The last pane takes what no other does, past its Max too.
	Size layout.Track
}

// Split is panes with one line between each two, shared, that a person can move. Tab gives the keys to the next pane, z shows the
// one that has them alone, and < > - + move the line beside it, as do Shift and the arrows, and the mouse where the program
// enabled it (term.Mouse). In a window too small for all, the pane with the keys is shown alone.
//
// A pane's Finished, GaveUp or Quit is the Split's own, and ends the host: q in a LogView quits the program. A program that wants
// something else there puts its own widget round it, whose Event makes them Used (and which keeps Keys, see Keyed; for keys that
// the pane has no use for there is Bound):
//
//	type pane struct{ *ui.LogView }
//
//	func (p pane) Event(ev term.Event) ui.Result {
//		if r := p.LogView.Event(ev); r != ui.Quit {
//			return r
//		}
//		return ui.Used // or close it
//	}
//
//	ui.NewSplit(ui.Pane{Panes: []ui.Pane{
//		{Title: "Services", W: services, Size: layout.Track{Basis: 24}},
//		{Down: true, Panes: []ui.Pane{{Title: "Logs", W: logs}, {Title: "Shell", W: shell}}},
//	}})
type Split struct {
	// Inner: the split is a widget of another that has Tab too, at any depth: as Group.Inner.
	Inner    bool
	g        Group
	n        []node // the first is all of it; a node's panes come after it
	leaf     []int  // a widget's node
	bars     []bar  // the lines upright, of the last frame
	zoom     bool
	small    bool // the last frame had no room for all
	alone    bool // the last frame showed one pane
	foot     int  // the row of the line below all; -1: none
	drag     int  // 1 + the node whose line the mouse holds; 0: none
	side     int  // and which of its lines
	moved    Ease // 0: the keys came to a pane now, 1: a while ago
	was, now int  // the pane they were in, and the one that moved is of
	slot     slot // the pane's that is being drawn
}

type node struct {
	title  string
	leaf   int // its widget, or -1
	up     int // the node it is in, and its place there
	i      int
	down   bool
	kids   []int
	tracks []layout.Track
	fixed  []layout.Track // place's
	rects  []layout.Rect  // the kids'
	r      layout.Rect
	over   int // what the last of the kids has beyond its track
	t0, t1 int // the columns of the title's words
}

type bar struct{ x, y0, y1, node, side int }

const (
	paneCols = 8 // a pane narrower, or of fewer rows, is not worth showing beside others
	paneRows = 2
)

// NewSplit is p's panes, the first with the keys.
func NewSplit(p Pane) *Split {
	s := &Split{foot: -1}
	s.add(&p, 0, 0)
	s.g.was = make([]place, len(s.g.w))
	s.bars = make([]bar, 0, len(s.n))
	return s
}

func (s *Split) add(p *Pane, up, i int) int {
	at := len(s.n)
	s.n = append(s.n, node{title: p.Title, leaf: -1, up: up, i: i, down: p.Down})
	if p.W != nil {
		s.n[at].leaf = len(s.g.w)
		s.g.w = append(s.g.w, p.W)
		s.leaf = append(s.leaf, at)
		return at
	}
	for i := range p.Panes {
		k := s.add(&p.Panes[i], at, i)
		t := p.Panes[i].Size
		if t == (layout.Track{}) {
			t = layout.Fr(1)
		}
		t.Cross = 0
		n := &s.n[at]
		n.kids, n.tracks = append(n.kids, k), append(n.tracks, t)
	}
	s.n[at].rects, s.n[at].fixed = make([]layout.Rect, 0, len(p.Panes)), make([]layout.Track, 0, len(p.Panes))
	return at
}

// Focus is the index of the pane that has the keys, as NewSplit's Pane has them from first to last; SetFocus gives them to another.
func (s *Split) Focus() int     { return s.g.Focus() }
func (s *Split) SetFocus(i int) { s.g.SetFocus(i) }

// Height is what a few panes need, and as much as there is (Widget).
func (s *Split) Height(int) (int, int) { return 4, 24 }

// place gives the node i r, and those in it their parts of it: each as its track says, a growing one not less than it is worth
// showing with while others can give, and the last to the end.
func (s *Split) place(i int, r layout.Rect) {
	n := &s.n[i]
	n.r = r
	if n.leaf >= 0 {
		return
	}
	n.fixed = append(n.fixed[:0], n.tracks...)
	for k := range n.fixed {
		if t := &n.fixed[k]; t.Grow > 0 { // shares of all there is, not of what is beyond their Min
			t.Min = 0
		}
	}
	n.solve(n.fixed)
	short := false
	for k := range n.fixed {
		w, least := n.size(k), s.least(n, k, n.down)
		n.fixed[k] = layout.Track{Basis: w, Min: least}
		short = short || w < least
	}
	if short {
		n.solve(n.fixed)
	}
	if last := len(n.rects) - 1; last >= 0 {
		n.over = r.X + r.W - n.rects[last].X - n.rects[last].W
		if n.down {
			n.over = r.Y + r.H - n.rects[last].Y - n.rects[last].H
		}
		n.rects[last].W, n.rects[last].H = r.X+r.W-n.rects[last].X, r.Y+r.H-n.rects[last].Y
	}
	for k, kid := range n.kids {
		s.place(kid, n.rects[k])
	}
}

// least is the fewest columns, or, down, rows the pane k of n is worth showing with, whatever is in it.
func (s *Split) least(n *node, k int, down bool) int {
	least := paneCols
	if down {
		least = paneRows
	}
	if in := &s.n[n.kids[k]]; in.leaf < 0 {
		sum, most := 0, 0
		for i := range in.kids {
			l := s.least(in, i, down)
			sum, most = sum+l, max(most, l)
		}
		if least = most; in.down == down {
			least = sum
			if !down {
				least += len(in.kids) - 1 // the lines
			}
		}
	}
	if n.down != down {
		return least
	}
	t := &n.tracks[k]
	if s.n[n.kids[k]].leaf >= 0 { // a pane may be made small on purpose; panes in it have needs of their own
		if t.Grow == 0 && t.Basis > 0 {
			least = min(least, t.Basis)
		}
		if t.Max > 0 {
			least = min(least, t.Max)
		}
	}
	return max(least, t.Min)
}

func (n *node) solve(t []layout.Track) {
	if n.down {
		n.rects = layout.Column(n.rects[:0], n.r, 0, t)
	} else {
		n.rects = layout.Row(n.rects[:0], n.r, 1, t)
	}
}

func (n *node) size(k int) int {
	if n.down {
		return n.rects[k].H
	}
	return n.rects[k].W
}

func (s *Split) fits() bool {
	for i := range s.n {
		n := &s.n[i]
		for k, r := range n.rects {
			if s.n[n.kids[k]].leaf >= 0 && (r.W < s.least(n, k, false) || r.H < s.least(n, k, true)) {
				return false
			}
		}
	}
	return true
}

// Draw draws the panes, their titles and the lines (Widget).
func (s *Split) Draw(f *Frame) {
	if len(s.leaf) == 0 {
		return
	}
	s.g.fresh()
	s.bars, s.foot = s.bars[:0], -1
	body := layout.Rect{W: f.W, H: f.H}
	if f.H > 3 {
		s.foot = f.H - 1
		body.H--
	}
	s.place(0, body)
	s.small = !s.fits()
	s.alone = s.small || s.zoom && len(s.leaf) > 1
	if s.foot >= 0 {
		if !f.filled() {
			f.S.Fill(0, s.foot, f.W, f.Look.Glyphs.Line, f.Look.Theme.Border)
		}
	}
	if s.alone {
		s.n[s.leaf[s.g.at]].r = body
		s.pane(f, s.g.at)
		return
	}
	for i := range s.leaf {
		s.pane(f, i)
	}
	for i := range s.n {
		n := &s.n[i]
		for k := 0; !n.down && k+1 < len(n.rects); k++ {
			s.bars = append(s.bars, bar{x: n.rects[k].X + n.rects[k].W, y0: n.r.Y, y1: n.r.Y + n.r.H, node: i, side: k})
		}
	}
	for i := range s.bars {
		b := &s.bars[i]
		if f.filled() { // a hairline, which the mouse has a whole cell to find; in the accent while it is held
			st := draw.Style{Fg: f.Look.Theme.Gap}
			if s.drag == b.node+1 && s.side == b.side {
				st = f.Look.Theme.Accent
			}
			f.S.FillOver(layout.Rect{X: b.x, Y: b.y0, W: 1, H: b.y1 - b.y0}, hair, st)
			continue
		}
		for y := b.y0; y <= b.y1 && y < f.H; y++ {
			if s.worded(b.x, y) { // it ends on a title: the words stay whole
				continue
			}
			f.S.Text(b.x, y, s.joint(f.Look.Glyphs, b.x, y), f.Look.Theme.Border)
		}
	}
	s.light(f)
}

// light is that of the keys on their way: the title they came to is warm, and the edge of the one before cools.
func (s *Split) light(f *Frame) {
	if s.now != s.g.at {
		if s.moved.on {
			s.moved.Set(0)
		}
		s.was, s.now = s.now, s.g.at
	}
	p := f.light(&s.moved, 1, Soft)
	if p == 1 || !f.Focus {
		return
	}
	old, n := s.n[s.leaf[min(s.was, len(s.leaf)-1)]].r, s.n[s.leaf[s.now]].r
	f.heat(n.X, n.Y, n.W, 1-p)
	if !s.alone {
		f.edge(old.X, old.Y, 1-p)
	}
}

// The line between two filled panes: a font that has the edge has it.
const hair = "▕"

// filled is whether panes are told apart by their colour: else by lines, as in ASCII, which has no edge.
func (f *Frame) filled() bool {
	return f.S.Color && f.Look.Theme.Panel.Bg != 0 && f.Look.Glyphs.Edge != ""
}

// pane draws the widget i under its title.
func (s *Split) pane(f *Frame, i int) {
	n, k := &s.n[s.leaf[i]], &f.Look
	on := i == s.g.at && f.Focus
	r, line, word, ms, mark := n.r, k.Theme.Border, k.Theme.Word(k.Theme.Muted), k.Theme.Border, k.Glyphs.Line
	if on {
		line, word, ms, mark = k.Theme.Accent, k.Theme.Word(k.Theme.Focus), k.Theme.Word(k.Theme.Focus), k.Glyphs.Pointer
	}
	at, end, body, band := 3, 1, layout.Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 1}, k.Theme.Band
	was := f.S.Enter(layout.Rect{W: f.W, H: f.H})
	defer f.S.Leave(was)
	if f.filled() {
		if at, end = 1, 0; on {
			band = k.Theme.Surface
		}
		all := r
		if r.X+r.W < f.W { // the cell the hairline is in
			all.W++
		}
		f.S.FillRect(layout.Rect{X: all.X, Y: body.Y, W: all.W, H: body.H}, " ", k.Theme.Panel)
		f.S.Under(band)
		f.S.Fill(all.X, r.Y, all.W, " ", band)
		if s.held(s.leaf[i]) {
			f.S.Fill(all.X, r.Y, all.W, k.Glyphs.Line, k.Theme.Accent)
		}
		if on {
			f.S.Text(r.X, r.Y, k.Glyphs.Edge, line)
		}
	} else {
		f.S.Fill(r.X, r.Y, r.W, k.Glyphs.Line, line)
	}
	n.t0, n.t1 = 0, 0
	s.slot = slot{}
	if r.W > 5 && n.title != "" {
		var b [24]byte
		var c []byte
		if s.alone && len(s.leaf) > 1 { // which of how many
			c = strconv.AppendInt(append(b[:0], ' '), int64(i+1), 10)
			c = append(strconv.AppendInt(append(c, '/'), int64(len(s.leaf)), 10), ' ')
		}
		room := r.W - 5
		if room-len(c) < 4 {
			c = nil
		}
		if !f.filled() {
			f.S.Text(f.S.Text(r.X+1, r.Y, mark, ms), r.Y, " ", word)
		}
		x := f.Text(r.X+at, r.Y, room-len(c), n.title, word)
		if len(c) == 0 {
			f.S.Text(x, r.Y, " ", word)
		}
		f.S.TextBytes(x, r.Y, c, k.Theme.Word(k.Theme.Muted))
		if n.t0, n.t1 = r.X+at-1, x+1; on && at > 1 {
			n.t0-- // its mark
		}
		s.slot.room = r.X + r.W - x - 6 // a cell and two of the line before it, a cell and one after
	}
	if f.filled() {
		f.S.Under(k.Theme.Panel)
	}
	slot := f.slot
	f.slot = &s.slot
	s.g.show(f, i, body)
	f.slot = slot
	if t := s.slot.b[:s.slot.n]; len(t) > 0 {
		if f.filled() {
			f.S.Under(band)
		}
		x := r.X + r.W - 2 - end - draw.WidthBytes(t)
		f.S.Text(x, r.Y, " ", word)
		f.S.Text(f.S.TextBytes(x+1, r.Y, t, k.Theme.Word(k.Theme.Muted)), r.Y, " ", word)
	}
}

// held is whether the mouse holds the line across above the title of the leaf l.
func (s *Split) held(l int) bool {
	if s.drag == 0 {
		return false
	}
	at, side, ok := s.over(l)
	return ok && s.drag == at+1 && s.side == side
}

// worded is whether (x, y) is a cell of a title's words.
func (s *Split) worded(x, y int) bool {
	for _, l := range s.leaf {
		if n := &s.n[l]; n.r.Y == y && x >= n.t0 && x < n.t1 {
			return true
		}
	}
	return false
}

// joint is the glyph of an upright line at (x, y): what meets it there, above, below and at its sides.
func (s *Split) joint(g *Glyphs, x, y int) string {
	up, down, left, right := s.upright(x, y-1), s.upright(x, y), s.level(x-1, y), s.level(x+1, y)
	switch {
	case !left && !right:
		return g.Rail
	case up && down && left && right:
		return g.Cross
	case up && down && left:
		return g.TeeLeft
	case up && down:
		return g.TeeRight
	case down:
		return g.Tee
	}
	return g.TeeUp
}

func (s *Split) upright(x, y int) bool {
	for i := range s.bars {
		if b := &s.bars[i]; b.x == x && y >= b.y0 && y < b.y1 {
			return true
		}
	}
	return false
}

// level is whether a line across is at (x, y): a title's, the last row's.
func (s *Split) level(x, y int) bool {
	if y == s.foot {
		return true
	}
	for _, l := range s.leaf {
		if r := &s.n[l].r; r.Y == y && x >= r.X && x < r.X+r.W {
			return true
		}
	}
	return false
}

const (
	splitZoom = iota + 1
	splitLeft
	splitRight
	splitUp
	splitDown
)

var (
	zoomKeys = []Binding{{Keys: [4]Stroke{{Key: 'z'}}, Act: splitZoom, Hint: Hint{"z", "zoom"}, More: true}}
	allKeys  = []Binding{{Keys: [4]Stroke{{Key: 'z'}}, Act: splitZoom, Hint: Hint{"z", "all panes"}}}
	// Shift with the arrows is the split's before the pane sees it; the rest is the pane's first.
	colArrows = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyLeft, Mod: term.ModShift}}, Act: splitLeft},
		{Keys: [4]Stroke{{Key: term.KeyRight, Mod: term.ModShift}}, Act: splitRight},
	}
	rowArrows = []Binding{
		{Keys: [4]Stroke{{Key: term.KeyUp, Mod: term.ModShift}}, Act: splitUp},
		{Keys: [4]Stroke{{Key: term.KeyDown, Mod: term.ModShift}}, Act: splitDown},
	}
	widthKeys = []Binding{
		{Keys: [4]Stroke{{Key: '<'}}, Act: splitLeft, Hint: Hint{"< >", "width"}, More: true},
		{Keys: [4]Stroke{{Key: '>'}}, Act: splitRight},
	}
	heightKeys = []Binding{
		{Keys: [4]Stroke{{Key: '-'}}, Act: splitUp, Hint: Hint{"- +", "height"}, More: true},
		{Keys: [4]Stroke{{Key: '+'}}, Act: splitDown},
	}
)

// beside is the line nearest the pane with the keys that can be moved, upright or, down, across: a node and which of its lines.
func (s *Split) beside(down bool) (at, side int, ok bool) {
	if s.alone || len(s.leaf) == 0 {
		return 0, 0, false
	}
	for i := s.leaf[s.g.at]; i != 0; i = s.n[i].up {
		up := s.n[i].up
		if n := &s.n[up]; n.down == down {
			for side := s.n[i].i; side >= max(s.n[i].i-1, 0); side-- { // the one after it, or before
				if lo, hi := s.bounds(n, side); lo < hi {
					return up, side, true
				}
			}
		}
	}
	return 0, 0, false
}

// Keys are those of the pane that has them, and what moves the focus and the lines there are (Keyed).
func (s *Split) Keys(dst []Binding) []Binding {
	_, _, cols := s.beside(false)
	_, _, rows := s.beside(true)
	if cols {
		dst = append(dst, colArrows...)
	}
	if rows {
		dst = append(dst, rowArrows...)
	}
	dst = s.g.Keys(dst)
	switch {
	case len(s.leaf) < 2 || s.small:
	case s.zoom:
		dst = append(dst, allKeys...)
	default:
		dst = append(dst, zoomKeys...)
	}
	if cols {
		dst = append(dst, widthKeys...)
	}
	if rows {
		dst = append(dst, heightKeys...)
	}
	return dst
}

// Event gives ev to the pane with the focus, or below the mouse; what it does not use moves the focus or a line (Widget). Shift
// with an arrow moves the line, where there is one, before the pane sees it.
func (s *Split) Event(ev term.Event) Result {
	if presses(ev) {
		s.moved.End()
	}
	if ev.Kind == term.KindMouse {
		return s.mouse(ev)
	}
	if s.shift(ev, colArrows, rowArrows) {
		return Used
	}
	s.g.Inner = s.Inner
	if res := s.g.Event(ev); res != Ignored || len(s.leaf) < 2 {
		return res
	}
	if _, ok := Match(zoomKeys, ev); ok && !s.small { // (there it would change nothing that is seen)
		s.zoom = !s.zoom
		return Used
	}
	if s.shift(ev, widthKeys, heightKeys) {
		return Used
	}
	return Ignored
}

// shift moves the line that ev is a key for, by the tables given.
func (s *Split) shift(ev term.Event, cols, rows []Binding) bool {
	if act, ok := Match(cols, ev); ok {
		if at, side, ok := s.beside(false); ok {
			s.move(at, side, 2*(2*(act-splitLeft)-1))
			return true
		}
	}
	if act, ok := Match(rows, ev); ok {
		if at, side, ok := s.beside(true); ok {
			s.move(at, side, 2*(act-splitUp)-1)
			return true
		}
	}
	return false
}

func (s *Split) mouse(ev term.Event) Result {
	if s.drag > 0 && ev.Type != term.Press { // where it is let go, or, where the terminal tells, on the way
		n := &s.n[s.drag-1]
		if s.side+1 < len(n.rects) && !s.alone {
			d := ev.X - n.rects[s.side+1].X + 1
			if n.down {
				d = ev.Y - n.rects[s.side+1].Y
			}
			s.move(s.drag-1, s.side, d)
		}
		if ev.Type == term.Release {
			s.drag = 0
		}
		return Used
	}
	s.drag = 0
	if ev.Type == term.Press && ev.Button == 0 && !s.alone {
		for i := range s.bars {
			if b := &s.bars[i]; b.x == ev.X && ev.Y >= b.y0 && ev.Y < b.y1 {
				s.drag, s.side = b.node+1, b.side
				return Used
			}
		}
		for i, l := range s.leaf {
			if r := s.n[l].r; r.Y == ev.Y && ev.X >= r.X && ev.X < r.X+r.W {
				s.g.SetFocus(i)
				s.above(l)
				return Used
			}
		}
	}
	return s.g.Event(ev)
}

// above holds the line across that the title of l is on, if it is one between two panes.
func (s *Split) above(l int) {
	if at, side, ok := s.over(l); ok {
		s.drag, s.side = at+1, side
	}
}

// over is that line: a node and which of its lines.
func (s *Split) over(l int) (at, side int, ok bool) {
	for i := l; i != 0; i = s.n[i].up {
		if up := s.n[i].up; s.n[up].down && s.n[i].i > 0 {
			return up, s.n[i].i - 1, true
		}
	}
	return 0, 0, false
}

// bounds is how far the line side of n can be moved, back and on: what is on both sides stays worth showing, and within the Min
// and Max of its track.
func (s *Split) bounds(n *node, side int) (lo, hi int) {
	if side+1 >= len(n.rects) {
		return 0, 0
	}
	a, b := n.size(side), n.size(side+1)
	lo, hi = s.least(n, side, n.down)-a, b-s.least(n, side+1, n.down)
	if most := n.tracks[side].Max; most > 0 {
		hi = min(hi, most-a)
	}
	if most := n.tracks[side+1].Max; most > 0 {
		lo = max(lo, b-most)
	}
	return min(lo, 0), max(hi, 0)
}

// move moves the line side of the node at by d cells, as far as it can be.
func (s *Split) move(at, side, d int) {
	n := &s.n[at]
	lo, hi := s.bounds(n, side)
	if d = max(min(d, hi), lo); d == 0 {
		return
	}
	for k := range n.tracks {
		w := n.size(k)
		switch k {
		case side:
			w += d
		case side + 1:
			w -= d
		}
		if t := &n.tracks[k]; t.Grow > 0 { // shares, so that the window's next size is shared alike
			t.Basis, t.Grow = 0, max(w, 1)
		} else if k == side || k == side+1 {
			if k == len(n.tracks)-1 {
				w = max(w-n.over, 1)
			}
			t.Basis = w
		}
	}
	s.place(at, n.r) // two moves may come before a frame
}
