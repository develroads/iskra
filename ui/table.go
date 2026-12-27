package ui

import (
	"unsafe"

	"github.com/develroads/iskra/draw"
)

// Table is a table that a command prints, or a Dash draws (TableView is the one to move in): columns sized by their content's display width
// (clusters: East Asian wide and emoji two cells), a header, a style a cell, and a line too wide for the window cut
// by one rule: only a column marked Cut may end in an ellipsis, the
// widest first, down to its Min; a column without Cut (an id) never is; if the line still does not fit it is
// left whole (the terminal wraps it) rather than cut where the rule forbids. Every cell is drawn through draw's
// cluster walk: text from outside reaches the terminal with no control byte.
//
// Rows are added into the table's own buffers, which grow while it is filled (a table is printed once: a cold path)
// and are kept by Reset for the next.
type Table struct {
	Cols   []Col
	Gap    int  // cells between columns (2 when 0)
	Inset  int  // cells before the first column
	NoHead bool // no header line
	Look   Look // the header's colour and the mark of a cut (none: the terminal's 16 colours)
	cells  []cell
	text   []byte
	nrow   int
	wide   []int // the columns' widths past 16 columns (its room kept)
}

// Col is a column: its header, alignment, and how it may be cut.
type Col struct {
	Head  string
	Right bool // numbers: aligned right
	Cut   bool // may end in an ellipsis when the line is too wide
	// Near, of a TableView: it belongs to the one before it, a cell away, however wide the window is. Without a Head it is no column to
	// sort by: s passes it, and SortBy and a click on it mean the one before it that has one, whose head may stand over both.
	Near  bool
	Min   int // a cut column keeps at least this many cells (4 when 0)
	Style draw.Style
}

type cell struct {
	off, n int
	st     draw.Style
	has    bool // its own style (else the column's)
	w      int  // its width (the safe text's)
}

// Reset empties the table, keeping its columns and its buffers' room.
func (t *Table) Reset() { t.cells, t.text, t.nrow = t.cells[:0], t.text[:0], 0 }

// Row adds a row of len(Cols) cells, empty for now; Set fills them.
func (t *Table) Row() {
	for range t.Cols {
		t.cells = append(t.cells, cell{})
	}
	t.nrow++
}

// Set sets cell c of the last row to s in the column's style.
func (t *Table) Set(c int, s string) { t.SetStyled(c, s, draw.Style{}) }

// SetStyled sets cell c of the last row to s in st (none: the column's).
func (t *Table) SetStyled(c int, s string, st draw.Style) {
	k := (t.nrow-1)*len(t.Cols) + c
	off := len(t.text)
	t.text = append(t.text, s...)
	t.cells[k] = cell{off: off, n: len(s), st: st, has: st != draw.Style{}, w: draw.SafeWidth(s)}
}

// SetBytes is SetStyled of b.
func (t *Table) SetBytes(c int, b []byte, st draw.Style) {
	t.SetStyled(c, unsafe.String(unsafe.SliceData(b), len(b)), st)
}

func (t *Table) str(c *cell) string { return unsafe.String(unsafe.SliceData(t.text[c.off:]), c.n) }

// Widths is each column's width for a line of width cells (the rule above); it writes into w (len(Cols)).
func (t *Table) Widths(w []int, width int) {
	gap := t.gap()
	for c := range t.Cols {
		w[c] = 0
		if !t.NoHead {
			w[c] = draw.SafeWidth(t.Cols[c].Head)
		}
	}
	for r := 0; r < t.nrow; r++ {
		for c := range t.Cols {
			w[c] = max(w[c], t.cells[r*len(t.Cols)+c].w)
		}
	}
	total := t.Inset + gap*(len(t.Cols)-1)
	for _, v := range w {
		total += v
	}
	cutCols(t.Cols, w, total, width)
}

// cutCols takes from w, the columns' widths, which with all between them are total, what is over width, and returns what
// total is then: the widest column that may be cut gives first (the first of several), and none more than down to its Min.
func cutCols(cols []Col, w []int, total, width int) int {
	for total > width {
		// the m widest that may still give a cell, and how far they may go together: to the next one's width, or to a Min
		wide, next, m := 0, 0, 0
		for c := range cols {
			mn := cols[c].least()
			switch {
			case !cols[c].Cut || w[c] <= mn || w[c] < wide:
				if cols[c].Cut && w[c] > mn {
					next = max(next, w[c])
				}
			case w[c] > wide:
				next, wide, m = max(wide, mn), w[c], 1
			default:
				next, m = max(next, mn), m+1
			}
		}
		if m == 0 {
			break // nothing may give more: the line stays whole
		}
		each := max(min(wide-next, (total-width)/m), 1) // the last cells: one each, from the first
		for c := range cols {
			if cols[c].Cut && w[c] == wide && w[c] > cols[c].least() && total > width {
				w[c] -= each
				total -= each
			}
		}
	}
	return total
}

func (c *Col) least() int {
	if c.Min == 0 {
		return 4
	}
	return c.Min
}

// widths is Widths in b, or for more columns than b holds in the table's own buffer, grown to them once (such a table
// is one goroutine's to draw).
func (t *Table) widths(b []int, width int) []int {
	if len(t.Cols) > len(b) {
		if cap(t.wide) < len(t.Cols) {
			t.wide = make([]int, len(t.Cols))
		}
		b = t.wide
	}
	w := b[:len(t.Cols)]
	t.Widths(w, width)
	return w
}

func (t *Table) gap() int {
	if t.Gap == 0 {
		return 2
	}
	return t.Gap
}

// Append appends the table as lines for a terminal width cells wide: the header muted, each cell in its style
// (colour only when color), cut by Widths' rule, no trailing spaces. Without color the attributes stay (NO_COLOR).
func (t *Table) Append(dst []byte, width int, color bool) []byte {
	k := t.Look.or()
	if !color {
		k.Theme = &Sixteen // its header by an attribute
	}
	var b [16]int
	w := t.widths(b[:], width)
	if !t.NoHead {
		dst = t.line(dst, &k, w, -1, color)
	}
	for r := 0; r < t.nrow; r++ {
		dst = t.line(dst, &k, w, r, color)
	}
	return dst
}

// line appends row r (-1: the header).
func (t *Table) line(dst []byte, k *Look, w []int, r int, color bool) []byte {
	gap := t.gap()
	pad := t.Inset // spaces owed before the next text (none trailing)
	cur := draw.Style{}
	for c := range t.Cols {
		col := &t.Cols[c]
		var s string
		var cw int
		var st draw.Style
		if r < 0 {
			s, cw, st = col.Head, draw.SafeWidth(col.Head), k.Theme.Word(k.Theme.Muted)
		} else {
			ce := &t.cells[r*len(t.Cols)+c]
			s, cw, st = t.str(ce), ce.w, col.Style
			if ce.has {
				st = ce.st
			}
		}
		if !color {
			st = st.NoColor()
		}
		cut := cw > w[c]
		if col.Right && !cut {
			pad += w[c] - cw
		}
		if cw > 0 {
			for ; pad > 0; pad-- {
				dst = append(dst, ' ')
			}
			dst = draw.AppendSGR(dst, cur, st)
			cur = st
			if cut {
				var used int
				dst, used = draw.AppendText(dst, s, w[c]-1)
				dst = append(dst, k.Glyphs.More...)
				cw = used + 1
			} else {
				dst, _ = draw.AppendText(dst, s, cw)
			}
		}
		if !col.Right || cut {
			pad += w[c] - cw
		}
		pad += gap
	}
	dst = draw.AppendSGR(dst, cur, draw.Style{})
	return append(dst, '\n')
}
