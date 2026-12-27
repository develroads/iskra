package draw

import "github.com/develroads/iskra/internal/unseen"

// Color is a cell's colour: 0 the terminal's own (its default), Palette(n) one of its 256, RGB(r, g, b) 24-bit.
// A palette colour follows the terminal's theme (light or dark); RGB does not.
type Color uint32

const (
	colorRGB     Color = 1 << 24
	colorPalette Color = 1 << 25
)

// RGB is a 24-bit colour.
func RGB(r, g, b uint8) Color { return colorRGB | Color(r)<<16 | Color(g)<<8 | Color(b) }

// Palette is the terminal's colour n (0-7 the basic eight, 8-15 their bright forms, 16-255 the cube and greys).
func Palette(n uint8) Color { return colorPalette | Color(n) }

// The basic eight and their bright forms, the terminal's own (its theme's).
const (
	Black   = colorPalette
	Red     = colorPalette | 1
	Green   = colorPalette | 2
	Yellow  = colorPalette | 3
	Blue    = colorPalette | 4
	Magenta = colorPalette | 5
	Cyan    = colorPalette | 6
	White   = colorPalette | 7
	Gray    = colorPalette | 8
)

// Attr is a cell's attributes.
type Attr uint8

const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Underline
	Reverse
	Strike
)

// Style is how a cell is drawn.
type Style struct {
	Fg, Bg Color
	Attr   Attr
}

// NoColor is s without its colours (NO_COLOR: the attributes stay, a word says what a colour would).
func (s Style) NoColor() Style { return Style{Attr: s.Attr} }

// Cell is one cell of a grid, 16 bytes: a grapheme cluster of up to 4 bytes inline (a longer one interned in the
// screen's pool, its index inline), its width, attributes and two colours. Cells compare with ==.
type Cell struct {
	t    [4]byte // the cluster's bytes, or (n == pooled) its pool index, little-endian
	n    uint8   // the bytes inline (1-4), pooled, or 0 for the right half of a wide cell
	w    uint8   // 1 or 2; 0 for a right half
	attr Attr
	f    uint8 // flags: uncertain
	fg   Color
	bg   Color
}

const (
	pooled  = 0xff
	invalid = 0xfe // a front cell the terminal's state of is unknown: never equal to a drawn cell

	fUncertain = 1
	fGround    = 2 // FillOver's: a part of the background, drawn by a glyph
)

var blank = Cell{t: [4]byte{' '}, n: 1, w: 1}

func styled(c Cell, st Style) Cell {
	c.attr, c.fg, c.bg = st.Attr, st.Fg, st.Bg
	return c
}

// blankDefault: a space with the default style (what an erase leaves).
func (c *Cell) blankDefault() bool { return *c == blank }

// AppendSGR appends the SGR sequence that takes a terminal from style from to style to (the fewest parameters), for
// text printed outside a screen (a table's lines).
func AppendSGR(dst []byte, from, to Style) []byte {
	s := Screen{cur: from}
	return s.sgr(dst, to)
}

// AppendText appends s's clusters as a screen draws them (a control as '?', an invalid byte as U+FFFD, a cluster
// with no base left out, one that hides a character nobody sees as '?' in its cells), up to w cells; it returns dst and the cells used. Text from outside is safe through it.
func AppendText(dst []byte, s string, w int) ([]byte, int) {
	used := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c-0x20 < 0x5f && (i+1 == len(s) || s[i+1] < 0x80) {
			if used+1 > w {
				break
			}
			dst = append(dst, c)
			used++
			i++
			continue
		}
		n, cw, _ := Next(s[i:])
		cl := s[i : i+n]
		i += n
		switch {
		case cw == 0 && (c < 0x20 || c == 0x7f || isControl(s, i-n)):
			cl, cw = "?", 1
		case cw == 0:
			continue
		case n == 1 && c >= 0x80:
			cl = "�"
		case n > 2 && (n > 3 || c < 0xe4 || c > 0xed) && unseen.In(s, i-n, i): // as wide as it would be; an ideograph or a syllable alone hides nothing
			if cl = "?"; cw == 2 {
				cl = "? "
			}
		}
		if used+cw > w {
			break
		}
		dst = append(dst, cl...)
		used += cw
	}
	return dst, used
}

// SafeFit is the length in bytes of s's longest prefix of whole clusters that fits in w cells as a screen draws it
// (AppendText's counting: a control cluster a cell, '?'), and that prefix's cells. Cut text from outside with it, not
// Fit: Fit counts a format control as no cell, the screen draws it in one, and a cut by Fit runs past its room.
//
// What a character of the next row is needed for, a joiner or a break between words, goes there with its cluster: the row would show a '?'.
func SafeFit(s string, w int) (n, used int) {
	from, to, last := 0, 0, 0 // the last cluster of more than ASCII, and its cells
	for n < len(s) {
		c := s[n]
		k, cw := 1, 1
		if !(c-0x20 < 0x5f && (n+1 == len(s) || s[n+1] < 0x80)) {
			k, cw, _ = Next(s[n:])
			if cw == 0 && (c < 0x20 || c == 0x7f || isControl(s, n)) {
				cw = 1
			}
			if used+cw <= w {
				from, to, last = n, n+k, cw
			}
		}
		if used+cw > w {
			if from > 0 && to == n && unseen.In(s[:n], from, n) && !unseen.In(s, from, n) {
				return from, used - last
			}
			break
		}
		used += cw
		n += k
	}
	return n, used
}

// SafeWidth is the cells AppendText takes for the whole of s (counted, nothing appended).
func SafeWidth(s string) int {
	used := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c-0x20 < 0x5f && (i+1 == len(s) || s[i+1] < 0x80) {
			used++
			i++
			continue
		}
		n, cw, _ := Next(s[i:])
		if cw == 0 && (c < 0x20 || c == 0x7f || isControl(s, i)) {
			cw = 1
		}
		used += cw
		i += n
	}
	return used
}
