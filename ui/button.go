package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/oklab"
	"github.com/develroads/iskra/layout"
)

// buttons are two answers beside each other: filled blocks, the one marked in the accent, or in Fail's colour where it does harm.
// Where a theme has no colours to fill with they stand in brackets, the marked one reversed, with the pointer.
type buttons struct {
	at   [2]layout.Rect
	left Ease // the warmth of the one the mark left: on its way to 0, Yes is marked, or 1, No
}

const (
	buttonPad = 3 // the cells on both sides of a button's word
	buttonGap = 2
)

// buttonsFit is the widest padding both words have room with on one row of width cells; 0: none.
func buttonsFit(yes, no string, width int) int {
	n := draw.SafeWidth(yes) + draw.SafeWidth(no) + buttonGap
	return max(min((width-n)/4, buttonPad), 0)
}

// draw draws them from (x, y) in rows rows: on one, or one below the other where they are too long for it; cut where there is no other.
func (b *buttons) draw(f *Frame, x, y, rows int, yes, no string, onYes, harm bool) {
	room := max(f.W-x, 1)
	pad, wide := buttonsFit(yes, no, room), [2]int{draw.SafeWidth(yes), draw.SafeWidth(no)}
	down := pad == 0 && rows > 1
	if pad == 0 {
		pad = 1
	}
	for i := range wide {
		wide[i] = min(wide[i]+2*pad, room)
	}
	if over := room - buttonGap; !down && wide[0]+wide[1] > over {
		wide[0] = max(min(wide[0], max(over/2, over-wide[1])), 1)
		wide[1] = max(min(wide[1], over-wide[0]), 1)
	}
	side := b2i(!onYes)
	if !down && room < buttonGap+2 { // there is no room but for the marked one
		wide = [2]int{}
		wide[side] = room
	}
	b.at = [2]layout.Rect{{X: x, Y: y, W: wide[0], H: 1}, {X: min(x+wide[0]+buttonGap, x+room-wide[1]), Y: y, W: wide[1], H: 1}}
	if down {
		b.at[1].X, b.at[1].Y = x, y+1
	}
	t, g := f.Look.Theme, f.Look.Glyphs
	filled := t.Quiet.Bg != 0
	cools := f.light(&b.left, float64(side), Soft) - float64(side)
	for i := range b.at {
		r, on, name, st := &b.at[i], (i == 0) == onYes, yes, t.Quiet
		if i == 1 {
			name = no
		}
		if r.W == 0 {
			continue
		}
		if on {
			if st = t.Button; harm && i == 0 {
				st = t.Danger
			}
		}
		if c := f.Look.ember(0.8 * max(cools, -cools)); c != 0 && !on { // as the marked one was, never as hot, and its word as readable
			ink := t.Button.Fg
			st.Fg, st.Bg = ink, rgb|draw.Color(reach(oklab.Of(uint32(c)&0xffffff), uint32(ink)&0xffffff, 4.5, t.dark()))
		}
		at, point, ps := r.X+pad, r.X+max(pad-2, 0), st // the pointer is in the padding, and moves no word
		if filled {
			f.S.Fill(r.X, r.Y, r.W, " ", st)
		} else if point, ps = r.X, t.Accent; pad > 1 { // › [ Yes ], or ›[Yes] where there is less room
			from, in := at-1, pad-2 // in: the cells between a bracket and the word
			at += in
			f.S.Text(f.S.Fill(from+1, r.Y, draw.SafeWidth(name)+2*in, " ", st), r.Y, "]", st)
			f.S.Text(from, r.Y, "[", st)
		}
		if on {
			f.S.Text(point, r.Y, g.Pointer, ps)
		}
		f.Text(at, r.Y, r.X+r.W-at, name, st)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// hit is which of them, as the last frame had them, is at (x, y); -1: neither.
func (b *buttons) hit(x, y int) int {
	for i, r := range b.at {
		if r.Contains(x, y) {
			return i
		}
	}
	return -1
}
