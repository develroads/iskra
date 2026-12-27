package ui

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
)

// TestTableManyColumns: a table of more than 16 columns is drawn, as Append writes it, with no allocation once drawn.
func TestTableManyColumns(t *testing.T) {
	tab := &Table{Cols: make([]Col, 20), NoHead: true, Gap: 1}
	tab.Row()
	for c := range tab.Cols {
		tab.Set(c, string(rune('a'+c)))
	}
	s := draw.NewScreen(80, 2)
	if n := tab.Draw(s, 0, 0, 80, 0, 1); n != 1 {
		t.Fatalf("%d lines drawn", n)
	}
	if got, want := string(s.AppendRow(nil, 0)), strings.TrimSpace(string(tab.Append(nil, 80, false))); !strings.Contains(got, want) {
		t.Errorf("drawn %q, appended %q", got, want)
	}
	if n := allocs.In(allocs.Frames, func() { tab.Draw(s, 0, 0, 80, 0, 1) }); n != 0 {
		t.Errorf("%v allocs a draw", n)
	}
}

// TestTableShared: a filled table of 16 columns or fewer is only read by Append: two goroutines may.
func TestTableShared(t *testing.T) {
	tab := &Table{Cols: []Col{{Cut: true}, {}, {}}, NoHead: true}
	tab.Row()
	for c := range tab.Cols {
		tab.Set(c, "a long enough cell")
	}
	want := [2]string{string(tab.Append(nil, 40, false)), string(tab.Append(nil, 12, false))}
	done := make(chan bool)
	for g, w := range []int{40, 12} {
		go func() {
			ok := true
			for i := 0; i < 5000; i++ {
				ok = ok && string(tab.Append(nil, w, false)) == want[g]
			}
			done <- ok
		}()
	}
	if a, b := <-done, <-done; !a || !b {
		t.Error("one goroutine's widths in the other's line")
	}
}
