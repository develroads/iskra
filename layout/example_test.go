package layout_test

import (
	"fmt"

	"github.com/develroads/iskra/layout"
)

// A side bar that gives way, beside the rest.
func ExampleRow() {
	var rects [2]layout.Rect // kept by the caller: no allocation
	tracks := []layout.Track{{Basis: 24, Min: 12}, {Min: 40, Grow: 1}}
	for _, width := range []int{120, 60} {
		cols := layout.Row(rects[:0], layout.Rect{W: width, H: 10}, 1, tracks)
		fmt.Println(cols[0].W, cols[1].W)
	}
	// Output:
	// 24 95
	// 19 40
}

// A title over three columns, and a cell below it.
func ExampleGrid() {
	var g layout.Grid
	g.GapX = 1
	g.Solve(layout.Rect{W: 80, H: 24},
		[]layout.Track{layout.Fr(1), layout.Fr(1), layout.Fr(1)},
		[]layout.Track{layout.Cells(3), layout.Fr(1)})
	fmt.Println(g.Cell(0, 0, 3, 1))
	fmt.Println(g.Cell(1, 1, 1, 1))
	// Output:
	// {0 0 80 3}
	// {27 3 26 21}
}
