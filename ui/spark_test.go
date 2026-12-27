package ui_test

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

type spark struct {
	ui.Spark
	w int
}

func (p *spark) Height(int) (int, int)      { return 1, 1 }
func (p *spark) Draw(f *ui.Frame)           { p.Spark.Draw(f, 0, 0, p.w, draw.Style{}) }
func (p *spark) Event(term.Event) ui.Result { return ui.Ignored }

// TestSparkLeast: changes far below the least range stay low or in the middle; larger ones are as without it.
func TestSparkLeast(t *testing.T) {
	bars := func(least int64, v ...int64) string {
		w := &spark{Spark: ui.Spark{Least: least}, w: len(v)}
		for _, x := range v {
			w.Add(x)
		}
		return strings.TrimSpace(testkit.Full(w, len(v), 1).Text())
	}
	for _, v := range []struct {
		least int64
		v     []int64
		want  string
	}{{0, []int64{1000, 1001, 1002}, "▁▄▇"}, {500, []int64{1000, 1001, 1002}, "▄▄▄"}, {100, []int64{0, 3, 0}, "▁▁▁"},
		{500, []int64{1000, 2000}, "▁▇"}, {1 << 62, []int64{1 << 62, 1<<63 - 1}, "▁▇"}, {0, []int64{7, 7}, "▄▄"}} {
		if got := bars(v.least, v.v...); got != v.want {
			t.Errorf("%v, at least %d: %s, want %s", v.v, v.least, got, v.want)
		}
	}
}
