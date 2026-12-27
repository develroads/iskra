package draw

import (
	"testing"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
)

func TestMix(t *testing.T) {
	a, b := RGB(0x16, 0x18, 0x1d), RGB(0xff, 0x90, 0x44)
	if Mix(a, b, 0) != a || Mix(a, b, 1) != b || Mix(a, b, -1) != a || Mix(a, b, 2) != b || Mix(a, a, 0.3) != a {
		t.Error("the ends are not the colours")
	}
	for _, c := range []Color{a, b, RGB(0, 0, 0), RGB(255, 255, 255), RGB(1, 2, 3), RGB(0, 0, 255)} {
		if got := Mix(c, c^1, 1e-9); got != c { // there and back is the same colour
			t.Errorf("%x became %x", c, got)
		}
	}
	if p := Color(3 | 1<<25); Mix(p, b, 0.5) != p || Mix(b, p, 0.9) != b || Mix(p, b, 1) != b {
		t.Error("between a colour of the terminal's and another there is nothing")
	}
}

func TestBlend(t *testing.T) {
	own, to := Style{Fg: RGB(200, 200, 200), Bg: RGB(20, 20, 20)}, Style{Fg: RGB(20, 20, 20), Bg: RGB(20, 20, 20)}
	draws := func(k float64, r layout.Rect) *Screen {
		s := NewScreen(6, 2)
		s.Color = true
		s.Text(0, 0, "ab世", Style{Bg: RGB(100, 0, 0)})
		s.Text(0, 1, "cd", Style{Fg: RGB(9, 200, 9), Attr: Bold})
		s.Blend(r, to, own, k, [3]Color{})
		return s
	}
	s := draws(0.5, layout.Rect{X: 1, W: 9, H: 9})
	mid := Mix(own.Fg, to.Fg, 0.5)
	if c := s.back[0]; c.fg != 0 || c.bg != RGB(100, 0, 0) {
		t.Errorf("outside it changed: %+v", c)
	}
	for x := 1; x < 4; x++ {
		if c := s.back[x]; c.fg != mid || c.bg != Mix(RGB(100, 0, 0), to.Bg, 0.5) {
			t.Errorf("cell %d: %+v", x, c)
		}
	}
	if c := s.back[s.stride+1]; c.fg != Mix(RGB(9, 200, 9), to.Fg, 0.5) || c.bg != 0 || c.attr != Bold {
		t.Errorf("the ground is the terminal's: %+v", c)
	}
	if c := s.back[s.stride+4]; c.fg != 0 || c.bg != 0 {
		t.Errorf("a cell with nothing in it changed: %+v", c)
	}
	s = NewScreen(6, 2)
	s.Color = true
	r := layout.Rect{X: -3, Y: -3, W: 99, H: 99}
	if n := allocs.In(allocs.Frames, func() { s.Blend(r, to, own, 0.3, [3]Color{}) }); n != 0 {
		t.Errorf("%v allocs", n)
	}
	s.Color = false
	s.Text(0, 0, "x", Style{})
	s.Blend(r, to, own, 0.5, [3]Color{})
	if s.back[0].fg != 0 {
		t.Error("a screen without colour has one")
	}
}

func BenchmarkMix(b *testing.B) {
	c := RGB(255, 144, 68)
	for b.Loop() {
		Mix(c, RGB(22, 24, 29), 0.5)
	}
}

func BenchmarkBlend(b *testing.B) {
	s := NewScreen(120, 40)
	s.Color = true
	st := Style{Fg: RGB(20, 20, 20), Bg: RGB(20, 20, 20)}
	b.ReportAllocs()
	for b.Loop() {
		s.Clear()
		for y := range 40 {
			s.Text(0, y, "some words of a row, and ", Style{Fg: RGB(200, 9, 9)})
			s.Text(30, y, "others", Style{})
		}
		s.Blend(s.Rect(), st, Style{Fg: RGB(200, 200, 200), Bg: RGB(20, 20, 20)}, 0.5, [3]Color{})
	}
}
