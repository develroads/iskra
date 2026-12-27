package draw

import (
	"github.com/develroads/iskra/internal/oklab"
	"github.com/develroads/iskra/layout"
)

// Mix is the colour k of the way from a to b (0: a, 1: b), by even steps to the eye (Oklab). Both are 24-bit: of others there is
// nothing between, and it is a, or b from k = 1 on.
func Mix(a, b Color, k float64) Color {
	switch {
	case k <= 0 || a == b:
		return a
	case k >= 1:
		return b
	case a&b&colorRGB == 0:
		return a
	}
	return colorRGB | Color(oklab.Mix(uint32(a&0xffffff), uint32(b&0xffffff), k))
}

// Blend takes the colours of what is drawn in r, within the clip, k of the way to those of to (Mix); one that to has not stays, and so do
// the words on a ground of keep, whose colour is of that ground, and what FillOver drew. own is what the terminal's own colours are, as far
// as it is known: a cell without a colour counts as that. On a screen without colour it does nothing.
//
//iskra:hot
func (s *Screen) Blend(r layout.Rect, to, own Style, k float64, keep [3]Color) {
	r = s.seen(r)
	if !s.Color || k <= 0 || r.Empty() {
		return
	}
	fg, bg := mixed{own: own.Fg, to: to.Fg, k: k}, mixed{own: own.Bg, to: to.Bg, k: k}
	f, b := fg.of(0), bg.of(0) // of the cell before, whose colours these were:
	var wasF, wasB Color
	kept := false
	for y := r.Y; y < r.Y+r.H; y++ {
		row := s.back[y*s.stride+r.X:][:r.W]
		for x := range row {
			c := &row[x]
			if c.bg != wasB {
				wasB, b = c.bg, bg.of(c.bg)
				kept = wasB != 0 && (wasB == keep[0] || wasB == keep[1] || wasB == keep[2])
			}
			if (c.t[0] != ' ' || c.n != 1) && c.f&fGround == 0 && !kept { // a space's is not seen
				if c.fg != wasF {
					wasF, f = c.fg, fg.of(c.fg)
				}
				c.fg = f
			}
			c.bg = b
		}
		s.touch(y, r.X, r.X+r.W)
	}
}

// mixed is the last colours mixed: a screen has few.
type mixed struct {
	own, to  Color // to 0: a colour stays
	k        float64
	from, is [4]Color
	n        uint
}

func (m *mixed) of(c Color) Color {
	for i := range min(m.n, 4) {
		if m.from[i&3] == c {
			return m.is[i&3]
		}
	}
	is := c
	if c == 0 && m.own != m.to {
		is = m.own
	}
	if m.to != 0 && is&colorRGB != 0 {
		is = Mix(is, m.to, m.k)
	} else {
		is = c
	}
	m.from[m.n&3], m.is[m.n&3] = c, is
	m.n++
	return is
}
