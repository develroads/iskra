// Package layout divides a screen into rectangles: a row or a column of tracks (flexbox's sizing) and a grid. They are
// functions of a rectangle, in whole cells: no tree, no solver, no state kept between frames, nothing drawn. The
// rectangles are appended to the caller's buffer, so a frame that lays itself out again allocates nothing.
//
// What they answer always lies within the rectangle given, never overlaps, and leaves no cell unaccounted for: the
// room is shared exactly, the cells that do not divide spread among the tracks (two equal tracks are never more than
// a cell apart). A Track's numbers and a gap count up to 1<<20: a larger one is that.
package layout

const (
	most   = 1 << 20 // the largest number of a track that counts: what is computed from them stays within an int64
	maxInt = int(^uint(0) >> 1)
)

// end is a + n, the largest int when that is past it ("to the edge" may be said with a huge size).
func end(a, n int) int {
	if n > 0 && a > maxInt-n {
		return maxInt
	}
	return a + n
}

// Rect is a place on the screen, in cells. One without width or height is empty.
type Rect struct{ X, Y, W, H int }

// Empty says whether r holds no cell.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Contains says whether the cell at (x, y) is in r (a mouse's place, for one).
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < end(r.X, r.W) && y < end(r.Y, r.H)
}

// Intersect is the part of r within o, empty (its size 0) when there is none.
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(end(r.X, r.W), end(o.X, o.W)), min(end(r.Y, r.H), end(o.Y, o.H))
	return Rect{x0, y0, max(x1-x0, 0), max(y1-y0, 0)}
}

// Inset is r without x cells at its left and right and y at its top and bottom (a border, a padding).
func (r Rect) Inset(x, y int) Rect {
	x, y = min(max(x, 0), max(r.W, 0)/2), min(max(y, 0), max(r.H, 0)/2)
	return Rect{r.X + x, r.Y + y, r.W - 2*x, r.H - 2*y}
}

// Center is a rectangle of at most w by h cells in the middle of r (a dialog's).
func (r Rect) Center(w, h int) Rect {
	w, h = min(max(w, 0), max(r.W, 0)), min(max(h, 0), max(r.H, 0))
	return Rect{r.X + (r.W-w)/2, r.Y + (r.H-h)/2, w, h}
}

// Track is one item of a row or a column, or one column or row of a grid. It starts at Basis cells. Room left over
// is shared by Grow (none for a Grow of 0) up to Max; where there is too little, tracks shrink towards Min, each by
// its share of what all can give. The zero Track is empty, but has its gap as any other.
type Track struct {
	Basis int
	Min   int
	Max   int // 0: no limit
	Grow  int
	Cross int // the size across (a row's item: its height), placed by Flex.Align; 0: the whole
}

// Cells is a track of n cells that neither grows nor shrinks.
func Cells(n int) Track { return Track{Basis: n, Min: n, Max: n} }

// Fr is a track of n shares of the room the others leave.
func Fr(n int) Track { return Track{Grow: n} }

// Place says where tracks, or a track across, stand in room they do not fill.
type Place uint8

const (
	Start Place = iota
	Center
	End
	Between // the room left between the tracks (across, and for a single track: Start)
)

// Flex lays tracks out along a line.
type Flex struct {
	Gap     int   // cells between tracks
	Justify Place // where the tracks stand when they leave room
	Align   Place // where a track with a Cross stands across
}

// Row appends to dst a rectangle a track, left to right in r.
func (f Flex) Row(dst []Rect, r Rect, tracks []Track) []Rect {
	at := len(dst)
	dst = f.solve(dst, r.W, tracks)
	out := dst[at:]
	for i := range out {
		y, h := across(r.H, tracks[i].Cross, f.Align)
		out[i] = Rect{r.X + out[i].X, r.Y + y, out[i].W, h}
	}
	return dst
}

// Column appends to dst a rectangle a track, top to bottom in r.
func (f Flex) Column(dst []Rect, r Rect, tracks []Track) []Rect {
	at := len(dst)
	dst = f.solve(dst, r.H, tracks)
	out := dst[at:]
	for i := range out {
		x, w := across(r.W, tracks[i].Cross, f.Align)
		out[i] = Rect{r.X + x, r.Y + out[i].X, w, out[i].W}
	}
	return dst
}

// Row is Flex{Gap: gap}.Row.
func Row(dst []Rect, r Rect, gap int, tracks []Track) []Rect {
	return Flex{Gap: gap}.Row(dst, r, tracks)
}

// Column is Flex{Gap: gap}.Column.
func Column(dst []Rect, r Rect, gap int, tracks []Track) []Rect {
	return Flex{Gap: gap}.Column(dst, r, tracks)
}

// Grid is columns and rows solved together. Solve it, then ask Cell for each place; its buffers are kept for the next
// Solve.
type Grid struct {
	GapX, GapY int
	cols, rows []Rect // X: the offset, W: the size, along the axis
	r          Rect
}

// Solve sizes the grid's columns and rows for r.
func (g *Grid) Solve(r Rect, cols, rows []Track) {
	g.r = r
	g.cols = Flex{Gap: g.GapX}.solve(g.cols[:0], r.W, cols)
	g.rows = Flex{Gap: g.GapY}.solve(g.rows[:0], r.H, rows)
}

// Cell is the rectangle from column c and row r over cs columns and rs rows, the gaps between them included. One that
// begins outside the grid is empty; one that leaves it ends at its edge.
func (g *Grid) Cell(c, r, cs, rs int) Rect {
	x, w := span(g.cols, c, cs)
	y, h := span(g.rows, r, rs)
	return Rect{g.r.X + x, g.r.Y + y, w, h}
}

func span(t []Rect, at, n int) (off, size int) {
	if at < 0 || at >= len(t) || n <= 0 {
		return 0, 0
	}
	a, b := t[at], t[min(n, len(t)-at)+at-1]
	return a.X, b.X + b.W - a.X
}

// across places a track of size cross in room (0: all of it).
func across(room, cross int, p Place) (off, size int) {
	room = max(room, 0)
	if cross <= 0 || cross >= room {
		return 0, room
	}
	switch p {
	case Center:
		return (room - cross) / 2, cross
	case End:
		return room - cross, cross
	}
	return 0, cross
}

// solve appends a track's offset (X) and size (W) for each of tracks along room cells. While it works, a track that
// reached its Max holds the complement of its size in W: negative, so out of the sharing.
//
//iskra:hot
func (f Flex) solve(dst []Rect, room int, tracks []Track) []Rect {
	n := len(tracks)
	if n == 0 {
		return dst
	}
	room, gap := max(room, 0), min(max(f.Gap, 0), most)
	left := room - gap*(n-1)
	at := len(dst)
	give := 0 // what the tracks can give up, down to their Min
	for i := range tracks {
		t := &tracks[i]
		w := clamp(t.Basis, t)
		dst = append(dst, Rect{W: w})
		left -= w
		give += w - low(t)
	}
	out := dst[at:]
	switch {
	case left > 0:
		left = grow(out, tracks, left)
	case left < 0:
		left += shrink(out, tracks, min(-left, give), give)
	}
	// the offsets; the room left goes where Justify says; what is past the room's end is cut
	x, extra, odd := 0, 0, 0
	if left > 0 {
		switch f.Justify {
		case Center:
			x = left / 2
		case End:
			x = left
		case Between:
			if n > 1 {
				extra, odd = left/(n-1), left%(n-1)
			}
		}
	}
	for i := range out {
		x = min(x, room)
		w := min(out[i].W, room-x)
		out[i] = Rect{X: x, W: w}
		x += w + gap + extra
		if i < odd {
			x++
		}
	}
	return dst
}

// grow shares left cells by Grow. A track past its Max stops there and the rest is shared again among the others, each
// round from the start, so that who stopped does not depend on the tracks' order. It returns the cells no track took.
//
//iskra:hot
func grow(out []Rect, tracks []Track, left int) int {
	tracks = tracks[:len(out)]
	for left > 0 {
		sum := 0
		for i := range out {
			if out[i].W >= 0 {
				sum += min(max(tracks[i].Grow, 0), most)
			}
		}
		if sum == 0 {
			break
		}
		// Tracks that would reach their Max stop there; only when none does are the shares given.
		took, stopped := 0, false
		acc, was := 0, 0
		for i := range out {
			t := &tracks[i]
			if out[i].W < 0 || t.Grow <= 0 {
				continue
			}
			acc += min(t.Grow, most)
			to := int((int64(left)*int64(acc) + int64(sum) - 1) / int64(sum))
			if top := max(min(t.Max, most), low(t)); t.Max > 0 && out[i].W+to-was >= top {
				took += top - out[i].W
				out[i].W = ^top
				stopped = true
			}
			was = to
		}
		if stopped {
			left -= took
			continue
		}
		acc, was = 0, 0
		for i := range out {
			if out[i].W < 0 || tracks[i].Grow <= 0 {
				continue
			}
			acc += min(tracks[i].Grow, most)
			to := int((int64(left)*int64(acc) + int64(sum) - 1) / int64(sum))
			out[i].W += to - was
			was = to
		}
		left = 0
	}
	for i := range out {
		if out[i].W < 0 {
			out[i].W = ^out[i].W
		}
	}
	return left
}

// shrink takes need cells of the give the tracks can, each by its share; it returns need.
//
//iskra:hot
func shrink(out []Rect, tracks []Track, need, give int) int {
	if give == 0 {
		return 0
	}
	tracks = tracks[:len(out)]
	acc, was := 0, 0
	for i := range out {
		acc += out[i].W - low(&tracks[i])
		to := int(int64(need) * int64(acc) / int64(give))
		out[i].W -= to - was
		was = to
	}
	return need
}

func clamp(v int, t *Track) int {
	if t.Max > 0 {
		v = min(v, t.Max)
	}
	return max(min(v, most), low(t))
}

// low is the least a track takes.
func low(t *Track) int { return min(max(t.Min, 0), most) }
