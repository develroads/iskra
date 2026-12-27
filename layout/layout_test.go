package layout

import (
	"math/rand/v2"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

func widths(rs []Rect) (w []int) {
	for _, r := range rs {
		w = append(w, r.W)
	}
	return w
}

func TestRow(t *testing.T) {
	for _, c := range []struct {
		name string
		w    int
		f    Flex
		t    []Track
		x, W []int
	}{
		{"shares, the odd cells first", 11, Flex{}, []Track{Fr(1), Fr(1), Fr(1)}, []int{0, 4, 8}, []int{4, 4, 3}},
		{"weights", 30, Flex{}, []Track{Fr(1), Fr(2)}, []int{0, 10}, []int{10, 20}},
		{"a side bar and the rest", 80, Flex{Gap: 1}, []Track{Cells(24), Fr(1)}, []int{0, 25}, []int{24, 55}},
		{"a Max reached: its rest shared again", 40, Flex{}, []Track{{Grow: 1, Max: 5}, Fr(1), Fr(1)}, []int{0, 5, 23}, []int{5, 18, 17}},
		{"a track at its Max from the start", 40, Flex{}, []Track{{Basis: 5, Max: 5, Grow: 3}, Fr(1)}, []int{0, 5}, []int{5, 35}},
		{"too little: shrunk to Min", 20, Flex{}, []Track{{Basis: 20, Min: 10}, {Basis: 20, Min: 5}}, []int{0, 12}, []int{12, 8}},
		{"less than every Min: cut at the end", 8, Flex{}, []Track{Cells(5), Cells(5), Cells(5)}, []int{0, 5, 8}, []int{5, 3, 0}},
		{"start", 20, Flex{Gap: 1}, []Track{Cells(4), Cells(4)}, []int{0, 5}, []int{4, 4}},
		{"center", 20, Flex{Gap: 1, Justify: Center}, []Track{Cells(4), Cells(4)}, []int{5, 10}, []int{4, 4}},
		{"end", 20, Flex{Gap: 1, Justify: End}, []Track{Cells(4), Cells(4)}, []int{11, 16}, []int{4, 4}},
		{"between", 20, Flex{Justify: Between}, []Track{Cells(4), Cells(4), Cells(3)}, []int{0, 9, 17}, []int{4, 4, 3}},
		{"nothing", 20, Flex{}, nil, nil, nil},
		{"no room", 0, Flex{Gap: 2}, []Track{Cells(4), Fr(1)}, []int{0, 0}, []int{0, 0}},
	} {
		got := c.f.Row(nil, Rect{3, 7, c.w, 2}, c.t)
		var x []int
		for _, r := range got {
			x = append(x, r.X-3)
			if r.Y != 7 || r.H != 2 {
				t.Errorf("%s: %v is not the row's height", c.name, r)
			}
		}
		if !slices.Equal(x, c.x) || !slices.Equal(widths(got), c.W) {
			t.Errorf("%s: at %v, wide %v; want %v, %v", c.name, x, widths(got), c.x, c.W)
		}
		for i, r := range c.f.Column(nil, Rect{7, 3, 2, c.w}, c.t) { // the same, the axes changed over
			if (Rect{r.Y, r.X, r.H, r.W}) != got[i] {
				t.Errorf("%s: column %v, row %v", c.name, r, got[i])
			}
		}
	}
}

func TestAlign(t *testing.T) {
	for p, y := range map[Place]int{Start: 0, Center: 3, End: 7, Between: 0} {
		r := Flex{Align: p}.Row(nil, Rect{0, 0, 9, 10}, []Track{{Basis: 9, Cross: 3}, {Cross: 99}})
		if r[0] != (Rect{0, y, 9, 3}) || r[1].H != 10 {
			t.Errorf("align %d: %v", p, r)
		}
	}
}

func TestGrid(t *testing.T) {
	var g Grid
	g.GapX = 1
	g.Solve(Rect{2, 1, 23, 10}, []Track{Fr(1), Fr(1), Fr(1), Fr(1)}, []Track{Cells(3), Fr(1)})
	for _, c := range []struct {
		c, r, cs, rs int
		want         Rect
	}{
		{0, 0, 1, 1, Rect{2, 1, 5, 3}},
		{1, 0, 2, 1, Rect{8, 1, 11, 3}},
		{0, 1, 4, 1, Rect{2, 4, 23, 7}},
		{3, 0, 9, 9, Rect{20, 1, 5, 10}}, // past the grid: to its edge
		{4, 0, 1, 1, Rect{2, 1, 0, 3}},   // outside: empty
		{0, 0, 0, 1, Rect{2, 1, 0, 3}},
		{-1, 0, 1, 1, Rect{2, 1, 0, 3}},
	} {
		if got := g.Cell(c.c, c.r, c.cs, c.rs); got != c.want {
			t.Errorf("Cell(%d,%d,%d,%d) = %v, want %v", c.c, c.r, c.cs, c.rs, got, c.want)
		}
	}
}

func TestRect(t *testing.T) {
	r := Rect{2, 3, 10, 6}
	for _, c := range []struct{ got, want Rect }{
		{r.Inset(1, 1), Rect{3, 4, 8, 4}},
		{r.Inset(99, 99), Rect{7, 6, 0, 0}},
		{r.Inset(-1, 0), r},
		{r.Intersect(Rect{0, 0, 5, 5}), Rect{2, 3, 3, 2}},
		{r.Center(4, 2), Rect{5, 5, 4, 2}},
		{r.Center(99, 99), r},
	} {
		if c.got != c.want {
			t.Errorf("got %v, want %v", c.got, c.want)
		}
	}
	if !r.Intersect(Rect{50, 50, 5, 5}).Empty() || r.Contains(12, 3) || !r.Contains(11, 8) {
		t.Error("Intersect or Contains at the edge")
	}
}

// TestSolveProperties: whatever the tracks and the room, the rectangles are in order, apart by the gap at least and
// inside; each is within its bounds while the bounds fit; the room is filled exactly when the tracks can fill it.
func TestSolveProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 2026))
	n := 1_000_000
	if testing.Short() {
		n = 50_000
	}
	var tr [9]Track
	var buf [9]Rect
	for k := 0; k < n; k++ {
		c := 1 + r.IntN(len(tr))
		lo, hi, endless := 0, 0, false
		for i := range tr[:c] {
			m := r.IntN(10)
			v := Track{Basis: r.IntN(40) - 2, Min: m, Grow: r.IntN(5) - 1}
			if r.IntN(2) == 0 {
				v.Max = 1 + r.IntN(40)
			}
			tr[i] = v
			lo += m
			switch {
			case v.Grow <= 0:
				hi += clamp(v.Basis, &v)
			case v.Max > 0:
				hi += max(v.Max, v.Min)
			default:
				endless = true
			}
		}
		f := Flex{Gap: r.IntN(3), Justify: Place(r.IntN(4))}
		w := r.IntN(250)
		out := f.Row(buf[:0], Rect{5, 0, w, 1}, tr[:c])
		room := w - f.Gap*(c-1)
		sum, x := 0, 5
		for i, o := range out {
			if o.W < 0 || o.X < min(x, 5+w) || o.X+o.W > 5+w {
				t.Fatalf("%+v in %d: %v leaves the row or its place", tr[:c], w, out)
			}
			if room >= lo && (o.W < tr[i].Min || tr[i].Max > 0 && o.W > max(tr[i].Max, tr[i].Min)) {
				t.Fatalf("%+v in %d, gap %d: track %d is %d wide", tr[:c], w, f.Gap, i, o.W)
			}
			sum += o.W
			x = o.X + o.W + f.Gap
		}
		if room >= lo && (endless || hi >= room) && sum != room {
			t.Fatalf("%+v in %d, gap %d: %v fills %d of %d", tr[:c], w, f.Gap, out, sum, room)
		}
	}
}

var (
	sideT = []Track{{Basis: 24, Min: 12, Max: 30}, {Min: 20, Grow: 2}, {Min: 10, Grow: 1}}
	bodyT = []Track{Cells(1), {Grow: 1, Min: 3}, Cells(1)}
	colsT = []Track{Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1), Fr(1)}
	rowsT = []Track{Cells(3), Fr(1), Fr(1), Cells(1)}
	sink  Rect
)

func app(cols, rows int) {
	var a, b [3]Rect
	v := Column(a[:0], Rect{0, 0, cols, rows}, 0, bodyT)
	h := Row(b[:0], v[1], 1, sideT)
	sink = h[2]
}

func dash(g *Grid, cols int) {
	g.GapX = 1
	g.Solve(Rect{0, 0, cols, 48}, colsT, rowsT)
	sink = g.Cell(3, 1, 6, 2)
}

func TestZeroAlloc(t *testing.T) {
	g := new(Grid)
	dash(g, 160)
	if n := allocs.In(allocs.Frames, func() { app(120, 40); dash(g, 150) }); n != 0 {
		t.Errorf("a layout: %v allocs", n)
	}
}

// TestNoDeps: the package imports nothing at all.
func TestNoDeps(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.Imports}}", ".").Output()
	if err != nil || strings.TrimSpace(string(out)) != "[]" {
		t.Errorf("imports %s (%v)", out, err)
	}
}

func BenchmarkApp(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		app(120+i&7, 40)
	}
}

func BenchmarkGrid(b *testing.B) {
	b.ReportAllocs()
	g := new(Grid)
	for i := 0; i < b.N; i++ {
		dash(g, 160+i&7)
	}
}

// TestHuge: "everything" said with the largest int, for a size, a gap, a weight or a rectangle, overflows nothing.
func TestHuge(t *testing.T) {
	const huge = maxInt
	for _, c := range []struct {
		name string
		f    Flex
		t    []Track
		W    []int
	}{
		{"a Basis beside a Min", Flex{}, []Track{{Basis: huge}, {Basis: 20, Min: 20}}, []int{60, 20}},
		{"a gap", Flex{Gap: huge}, []Track{Fr(1), Fr(1), Fr(1)}, []int{0, 0, 0}},
		{"a weight", Flex{}, []Track{Fr(huge), Fr(1)}, []int{80, 0}},
		{"a Max", Flex{}, []Track{{Grow: 1, Max: huge}, Fr(1)}, []int{40, 40}},
		{"a Min", Flex{}, []Track{Fr(1), {Min: huge}}, []int{0, 80}},
		{"negative numbers are none", Flex{Gap: -5}, []Track{{Basis: 50, Min: -9}, {Basis: 50, Min: -9, Grow: -3}}, []int{40, 40}},
	} {
		if got := widths(c.f.Row(nil, Rect{0, 0, 80, 1}, c.t)); !slices.Equal(got, c.W) {
			t.Errorf("%s: %v, want %v", c.name, got, c.W)
		}
	}
	r := Rect{3, 0, huge, 4}
	if !r.Contains(6, 1) || r.Intersect(Rect{0, 0, 80, 24}) != (Rect{3, 0, 77, 4}) {
		t.Error("a rectangle to the edge")
	}
}

// TestSpread: what does not divide is spread, equal tracks a cell apart at most; Between with two tracks.
func TestSpread(t *testing.T) {
	if got := widths(Row(nil, Rect{0, 0, 6, 1}, 0, []Track{Fr(1), Fr(1), Fr(1), Fr(1)})); !slices.Equal(got, []int{2, 1, 2, 1}) {
		t.Errorf("four in six: %v", got)
	}
	// the round that stops a track shares as the last one does: 3 of 5 cells reach the first's Max
	if got := widths(Row(nil, Rect{0, 0, 5, 1}, 0, []Track{{Grow: 1, Max: 3}, Fr(1)})); !slices.Equal(got, []int{3, 2}) {
		t.Errorf("at the Max: %v", got)
	}
	got := Flex{Justify: Between}.Row(nil, Rect{0, 0, 20, 1}, []Track{Cells(4), Cells(4)})
	if got[0].X != 0 || got[1].X != 16 {
		t.Errorf("between two: %v", got)
	}
}
