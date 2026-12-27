package draw

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/internal/unseen"
	"github.com/develroads/iskra/layout"
)

var samples = []string{"ferry", "web-1", "中文", "😀", "👍🏽", "🇷🇸", "e\u0301", "❤\ufe0f", "x", " ", "12.3 MiB",
	"\x1b[31mred", "a\u0301\u0302\u0303\u0304\u0305", "👨\u200d👩\u200d👧\u200d👦", "\xff", "한국", "ｱｲ", "█", "░"}

var styles = []Style{{}, {Fg: Green}, {Fg: RGB(90, 160, 250)}, {Attr: Dim}, {Attr: Bold, Fg: Red},
	{Bg: Palette(236)}, {Attr: Underline | Italic}, {Fg: Palette(12), Attr: Reverse}}

// drawRandom draws a frame of random texts on s.
func drawRandom(s *Screen, r *rand.Rand, clear bool) {
	cols, rows := s.Size()
	if clear {
		s.Clear()
	}
	for range r.IntN(12) {
		s.Text(r.IntN(cols+4)-2, r.IntN(rows), samples[r.IntN(len(samples))], styles[r.IntN(len(styles))])
	}
}

// TestRenderMatches: after every render the terminal shows exactly what was drawn (full screen and inline), over
// random frames of ASCII, wide clusters, emoji, combining marks, controls and styles.
func TestRenderMatches(t *testing.T) {
	for _, inline := range []bool{false, true} {
		for seed := uint64(0); seed < 400; seed++ {
			r := rand.New(rand.NewPCG(seed, 7))
			cols, rows := 10+r.IntN(40), 1+r.IntN(8)
			s := NewScreen(cols, rows)
			v := newVT(cols+1, rows+2)
			if inline {
				s.inline = true
				s.rows, s.shown, s.cy = 0, 0, 0
				s.Resize(cols, rows)
			}
			s.Sync = seed%2 == 0
			for f := 0; f < 30; f++ {
				drawRandom(s, r, f%5 == 0)
				v.Write(s.AppendRender(nil))
				if v.err != nil {
					t.Fatalf("inline %v seed %d frame %d: %v", inline, seed, f, v.err)
				}
				for y := 0; y < rows; y++ {
					if err := v.matches(s, y, y); err != nil {
						t.Fatalf("inline %v seed %d frame %d: %v", inline, seed, f, err)
					}
				}
				if v.sync != 0 {
					t.Fatal("2026 left on")
				}
				if b := s.AppendRender(nil); len(b) != 0 {
					t.Fatalf("an unchanged frame wrote %q", b)
				}
			}
		}
	}
}

// TestInlineReshape: a region grows (new lines), shrinks (erased), and lines printed above stay.
func TestInlineReshape(t *testing.T) {
	v := newVT(41, 12)
	v.Write([]byte("log 1\nlog 2\n"))
	s := NewScreen(40, 8)
	s.inline = true
	s.rows, s.shown, s.cy = 0, 0, 0
	for _, h := range []int{1, 3, 6, 2, 0, 4} {
		s.Resize(40, h)
		s.Clear()
		for y := 0; y < h; y++ {
			s.Text(0, y, strings.Repeat("ab", y+1), Style{Fg: Green})
		}
		v.Write(s.AppendRender(nil))
		if v.err != nil {
			t.Fatal(v.err)
		}
		if v.rowText(0) != "log 1" || v.rowText(1) != "log 2" {
			t.Fatalf("h %d: the log above changed: %q %q", h, v.rowText(0), v.rowText(1))
		}
		for y := 0; y < h; y++ {
			if err := v.matches(s, 2+y, y); err != nil {
				t.Fatalf("h %d: %v", h, err)
			}
		}
		for y := 2 + h; y < 12; y++ {
			if v.rowText(y) != "" {
				t.Fatalf("h %d: row %d left: %q", h, y, v.rowText(y))
			}
		}
	}
}

// TestTextSafe: nothing but printable clusters reaches the terminal from Text.
func TestTextSafe(t *testing.T) {
	s := NewScreen(80, 1)
	s.Text(0, 0, "a\x1b]0;title\x07b\u202ec\u009bd\r\ne\u0301\xff", Style{})
	b := string(s.AppendRender(nil))
	for _, bad := range []string{"\x1b]", "\x07", "\u202e", "\u009b", "\xff", "\r\n"} {
		if strings.Contains(b, bad) {
			t.Fatalf("%q reached the terminal: %q", bad, b)
		}
	}
	if !strings.Contains(b, "a?]0;title?b?c?d?e\u0301\uFFFD") {
		t.Fatalf("%q", b)
	}
}

// TestTextUnseen: a cluster that hides a character nobody sees is a '?' in as many cells; one that needs it is drawn.
func TestTextUnseen(t *testing.T) {
	const heart, wales = "\u2764\ufe0f\u200d\U0001f525", "\U0001f3f4\U000e0067\U000e0062\U000e0077\U000e006c\U000e0073\U000e007f"
	for _, v := range [][2]string{
		{"pay\u200bpal", "pay?pal"}, {"pa\u200dy", "p?y"}, {"\u200dab", "?ab"},
		{"\u200e-1 27\u200f/12 pay\u200epal", "-1 27/12 pay?pal"}, {"ក\u200bខ \u200bខ ᠠ\u180eᠠ", "កខ ខ ᠠᠠ"}, {"2\u200cن", "2\u200cن"}, {"a\u200bb\U00013430", "a?b?"}, {"a\U000e0068\U000e0069b", "?b"},
		{"\u65e5\U000e0100\U000e0101x", "? x"}, {"\u3164x", "? x"}, {heart + wales + "x", heart + wales + "x"},
	} {
		if got, w := AppendText(nil, v[0], 80); string(got) != v[1] || w != SafeWidth(v[0]) {
			t.Errorf("%+q: %+q, %d cells, SafeWidth %d", v[0], got, w, SafeWidth(v[0]))
		}
		s, z := NewScreen(20, 1), NewScreen(20, 1)
		if a, b := s.Text(0, 0, v[0], Style{}), z.Text(0, 0, v[1], Style{}); a != b || string(s.AppendRender(nil)) != string(z.AppendRender(nil)) {
			t.Errorf("%+q is not drawn as %+q", v[0], v[1])
		}
	}
}

// TestPoolReuse: a long session draws far more distinct long clusters than the pool holds (512),
// a few a frame; Clear empties the pool before it fills, so every frame still shows each cluster as drawn (never
// U+FFFD), the terminal matching the screen across the repaint that follows the emptying.
func TestPoolReuse(t *testing.T) {
	marks := []rune{0x300, 0x301, 0x302, 0x303, 0x304, 0x306, 0x307, 0x308, 0x30a, 0x30b, 0x30c, 0x323, 0x324, 0x325, 0x327, 0x328}
	s := NewScreen(30, 2)
	v := newVT(31, 4)
	k := 0
	for f := 0; f < 400; f++ {
		s.Clear()
		x := 0
		for i := 0; i < 4; i++ { // 4 new clusters a frame: 1,600 distinct in all
			cl := string([]rune{rune('a' + k%26), marks[(k/26)%16], marks[(k/416)%16]})
			k++
			x = s.Text(x, 0, cl, Style{})
		}
		s.Text(0, 1, "frame "+strconv.Itoa(f), Style{})
		v.Write(s.AppendRender(nil))
		if v.err != nil {
			t.Fatalf("frame %d: %v", f, v.err)
		}
		for y := 0; y < 2; y++ {
			if err := v.matches(s, y, y); err != nil {
				t.Fatalf("frame %d: %v", f, err)
			}
		}
		if strings.Contains(v.rowText(0), "�") {
			t.Fatalf("frame %d: the pool ran out: %q", f, v.rowText(0))
		}
	}
}

// TestRenderLastColumn: a full screen as wide as the terminal writes its last column; the
// terminal's cursor then waits there to wrap (it does not move past it), so the renderer must not take it to be one
// column on: random frames over a terminal of the screen's own width match it cell for cell, and nothing wraps.
func TestRenderLastColumn(t *testing.T) {
	for seed := uint64(0); seed < 400; seed++ {
		r := rand.New(rand.NewPCG(seed, 11))
		cols, rows := 10+r.IntN(40), 1+r.IntN(8)
		s := NewScreen(cols, rows)
		v := newVT(cols, rows)
		v.lastOK = true
		s.Sync = seed%2 == 0
		for f := 0; f < 30; f++ {
			drawRandom(s, r, f%5 == 0)
			v.Write(s.AppendRender(nil))
			if v.err != nil {
				t.Fatalf("seed %d frame %d: %v", seed, f, v.err)
			}
			for y := 0; y < rows; y++ {
				if err := v.matches(s, y, y); err != nil {
					t.Fatalf("seed %d frame %d: %v", seed, f, err)
				}
			}
		}
	}
}

// TestCutAt: Print's pieces end after a new line, else before an escape sequence, never inside
// a rune; a piece is never empty.
func TestCutAt(t *testing.T) {
	long := strings.Repeat("x", 100)
	for _, v := range []struct {
		text string
		max  int
		want int
	}{
		{"short", 10, 5},
		{"ab\ncdefgh", 6, 3},
		{long + "\x1b[31mred", 103, 100},
		{"abcd中ef", 5, 4},
		{"\x1b[" + long, 50, 50},
	} {
		if got := cutAt([]byte(v.text), v.max); got != v.want {
			t.Errorf("%q at %d: %d, want %d", v.text, v.max, got, v.want)
		}
	}
}

// TestRenderRows: with Rows (ConPTY's fallback) every row that changed is repainted whole: erased, then
// written from its first column with no move inside it, its blanks written as spaces; the terminal shows what was
// drawn after every frame (the full and the inline screen, every sample: wide clusters, emoji, marks, controls);
// an unchanged frame writes nothing.
func TestRenderRows(t *testing.T) {
	for _, inline := range []bool{false, true} {
		for seed := uint64(0); seed < 300; seed++ {
			r := rand.New(rand.NewPCG(seed, 11))
			cols, rows := 10+r.IntN(40), 1+r.IntN(8)
			s := NewScreen(cols, rows)
			s.Rows = true
			v := newVT(cols+1, rows+2)
			if inline {
				s.inline = true
				s.rows, s.shown, s.cy = 0, 0, 0
				s.Resize(cols, rows)
			}
			s.Sync = seed%2 == 0
			for f := 0; f < 30; f++ {
				drawRandom(s, r, f%5 == 0)
				b := s.AppendRender(nil)
				v.Write(b)
				if v.err != nil {
					t.Fatalf("inline %v seed %d frame %d: %v", inline, seed, f, v.err)
				}
				if m := moveInside(b); m != "" && !uncertain(s) {
					t.Fatalf("inline %v seed %d frame %d: a move inside a row %q in %q", inline, seed, f, m, b)
				}
				if strings.Contains(string(b), "\x1b[2K") {
					t.Fatalf("inline %v seed %d frame %d: a row erased before it is written: %q", inline, seed, f, b)
				}
				for y := 0; y < rows; y++ {
					if err := v.matches(s, y, y); err != nil {
						t.Fatalf("inline %v seed %d frame %d: %v", inline, seed, f, err)
					}
				}
				if b := s.AppendRender(nil); len(b) != 0 {
					t.Fatalf("an unchanged frame wrote %q", b)
				}
			}
		}
	}
}

// TestRowsUnknownErased: a row the terminal may show otherwise (dirty: a resize the terminal
// reflowed, as ConPTY does, a return from a stop, Repaint) is erased past its blank end in Rows too, though the front
// grid says blank there. Seen on Windows 11: the dashboard at 70 columns after 100, its header row ending in the tail of
// a data row the resize had reflowed onto it.
func TestRowsUnknownErased(t *testing.T) {
	for _, how := range []string{"invalidate", "resize"} {
		s := NewScreen(20, 3)
		s.Rows = true
		s.Text(0, 1, "abc", Style{})
		s.AppendRender(nil)
		if how == "resize" {
			s.Resize(15, 3)
		} else {
			s.Invalidate()
		}
		s.Clear()
		s.Text(0, 1, "abc", Style{})
		b := string(s.AppendRender(nil))
		if !strings.Contains(b, "abc\x1b[K") {
			t.Errorf("%s: %q, want the row's rest erased after its text", how, b)
		}
		if n := strings.Count(b, "\x1b[K"); n != 3 {
			t.Errorf("%s: %d erases in %q, want one a row (3)", how, n, b)
		}
		if strings.Contains(b, "\x1b[2K") {
			t.Errorf("%s: %q erased whole (2K) in Rows", how, b)
		}
		s.Text(0, 1, "abc", Style{})
		if b := string(s.AppendRender(nil)); strings.Contains(b, "\x1b[K") {
			t.Errorf("%s: the next frame, unchanged: %q, want no erase", how, b)
		}
	}
	s := NewScreen(4, 1) // a full row: nothing past it to erase
	s.Rows = true
	s.Text(0, 0, "abcd", Style{})
	s.AppendRender(nil)
	s.Invalidate()
	s.Text(0, 0, "abcd", Style{})
	if b := string(s.AppendRender(nil)); strings.Contains(b, "\x1b[K") {
		t.Errorf("a full row: %q, want no erase", b)
	}
}

// TestRowsNoMoveInside: under Rows a frame of ASCII text addresses only a row's first column (CUP to
// column 1, CHA 1, CR, up and down): no cursor move along a row, so nothing a reordering of positioned writes can
// misplace inside it. A one-cell change repaints its row whole; the same change without Rows writes that cell alone.
func TestRowsNoMoveInside(t *testing.T) {
	ascii := []string{"web-1", "x", "12.3 MiB", "status", " ok ", "a b"}
	for seed := uint64(0); seed < 200; seed++ {
		r := rand.New(rand.NewPCG(seed, 13))
		cols, rows := 10+r.IntN(40), 1+r.IntN(8)
		s := NewScreen(cols, rows)
		s.Rows = true
		for f := 0; f < 20; f++ {
			if f%4 == 0 {
				s.Clear()
			}
			for range r.IntN(6) {
				s.Text(r.IntN(cols), r.IntN(rows), ascii[r.IntN(len(ascii))], styles[r.IntN(len(styles))])
			}
			b := s.AppendRender(nil)
			if m := moveInside(b); m != "" {
				t.Fatalf("seed %d frame %d: %q in %q", seed, f, m, b)
			}
		}
	}

	s := NewScreen(20, 3)
	s.Rows = true
	s.Text(0, 1, "abcdefghij", Style{})
	s.AppendRender(nil)
	s.Text(5, 1, "X", Style{})
	if b := string(s.AppendRender(nil)); !strings.HasSuffix(b, "abcdeXghij") || strings.ContainsAny(b, "CDGK") {
		t.Errorf("with Rows: %q, want the row written whole, nothing erased", b)
	}
	before := s.stats.compared
	s.Text(0, 1, "abcdeXghiJ", Style{}) // the last cell changed: the nine before it compared first (Stats)
	if s.AppendRender(nil); s.stats.compared-before < 10 {
		t.Errorf("Rows compared %d cells, want 10", s.stats.compared-before)
	}
	s.Text(0, 1, "abc       ", Style{}) // shorter: the rest of the line erased after the text, never before it
	if b := string(s.AppendRender(nil)); !strings.HasSuffix(b, "abc\x1b[K") || strings.Contains(b, "\x1b[2K") {
		t.Errorf("with Rows, a shorter row: %q", b)
	}
	n := NewScreen(20, 3)
	n.Text(0, 1, "abcdefghij", Style{})
	n.AppendRender(nil)
	n.Text(5, 1, "X", Style{})
	if b := string(n.AppendRender(nil)); strings.Contains(b, "abcde") || !strings.Contains(b, "X") {
		t.Errorf("without Rows: %q", b)
	}
}

// moveInside is the first cursor move in b that lands inside a row (CUF, CUB, CHA or CUP past column 1), "" if none.
func moveInside(b []byte) string {
	for i := 0; i < len(b); i++ {
		if b[i] != 0x1b || i+1 >= len(b) || b[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(b) && (b[j] >= '0' && b[j] <= '9' || b[j] == ';' || b[j] == '?') {
			j++
		}
		if j >= len(b) {
			break
		}
		p := string(b[i+2 : j])
		switch b[j] {
		case 'C', 'D':
			return string(b[i : j+1])
		case 'G':
			if p != "" && p != "1" {
				return string(b[i : j+1])
			}
		case 'H':
			if k := strings.IndexByte(p, ';'); k >= 0 && p[k+1:] != "1" && p[k+1:] != "" {
				return string(b[i : j+1])
			}
		}
		i = j
	}
	return ""
}

// uncertain says whether the back grid holds a cluster whose width terminals disagree on (Rows re-addresses the
// cursor after one).
func uncertain(s *Screen) bool {
	for y := 0; y < s.rows; y++ {
		for _, c := range s.back[y*s.stride : y*s.stride+s.cols] {
			if c.f&fUncertain != 0 {
				return true
			}
		}
	}
	return false
}

// TestBox: what Next answers at once for lines and blocks is what the tables say.
func TestBox(t *testing.T) {
	n := 0
	for r := rune(0x80); r < 0x30000; r++ {
		s := string(r)
		if !box(s) {
			continue
		}
		n++
		if p := prop(r); r < 0x2500 || r > 0x259f || p != prop(0x2500) {
			t.Errorf("%U: %#x, %#x", r, p, prop(0x2500))
		}
	}
	if n != 0xa0 || box("\xe2\x94") || box("\xe2\x94x") {
		t.Errorf("%d of them", n)
	}
	if n, w, unc := Next("─\u0301"); n != 5 || w != 1 || unc != (func() bool { _, _, u := Next("a\u0301"); return u }()) {
		t.Errorf("with a mark: %d bytes, %d cells", n, w)
	}
}

// TestControlTakesNoCell: a control, or a character that nobody sees, is no cell wide, so what Next finds one cell wide need not be asked again.
func TestControlTakesNoCell(t *testing.T) {
	for r := rune(0); r <= 0x10ffff; r++ {
		if s := string(r); isControl(s, 0) && r != 0x115f && r != 0x1160 && r != 0x3164 && r != 0xffa0 { // but for the blank letters, which unseen.In finds
			if _, w, _ := Next(s); w != 0 {
				t.Errorf("%U is %d wide", r, w)
			}
		}
	}
}

// TestFillOver: a line over what stands there keeps each cell's background, stays in the clip, leaves no half of a wide cell, and is
// left by Restyle.
func TestFillOver(t *testing.T) {
	s := NewScreen(8, 2)
	red, blue := Style{Fg: RGB(1, 1, 1), Bg: RGB(200, 0, 0)}, Style{Fg: RGB(2, 2, 2), Bg: RGB(0, 0, 200)}
	s.Fill(0, 0, 4, " ", red)
	s.Fill(4, 0, 4, " ", blue)
	s.Text(5, 0, "世", blue)
	line := Style{Fg: RGB(9, 9, 9), Bg: RGB(9, 9, 9)}
	was := s.Clip(layout.Rect{X: 1, W: 5, H: 1})
	s.FillOver(layout.Rect{X: -3, Y: -1, W: 20, H: 5}, "▄", line)
	s.FillOver(layout.Rect{W: 8, H: 1}, "世", line) // not one cell: nothing
	s.FillOver(layout.Rect{W: 8, H: 1}, "", line)
	s.SetClip(was)
	if got := string(s.AppendRow(nil, 0)); got != " ▄▄▄▄▄" || string(s.AppendRow(nil, 1)) != "" {
		t.Errorf("%q", got)
	}
	s.Restyle(layout.Rect{W: 8, H: 1}, Style{Fg: RGB(7, 7, 7)})
	for x, c := range s.back[:8] {
		bg, fg := red.Bg, RGB(7, 7, 7)
		if x >= 4 {
			bg = blue.Bg
		}
		if x >= 1 && x < 6 {
			fg = line.Fg
		}
		if c.bg != bg || c.fg != fg {
			t.Errorf("cell %d: %x on %x", x, c.fg, c.bg)
		}
	}
	if a := allocs.In(allocs.Frames, func() { s.FillOver(layout.Rect{W: 8, H: 2}, "▕", line) }); a != 0 {
		t.Errorf("%v allocs", a)
	}
}

// TestWhole: what is left of a word that r cuts goes, a wide character on the edge as a whole though nothing is drawn in r; words that end
// at the edge, and the background, stay.
func TestWhole(t *testing.T) {
	for _, c := range []struct {
		row  string
		x, w int
		want string
	}{
		{"one three five", 6, 3, "one   ree five"},
		{"one three five", 4, 5, "one three five"},
		{"a 世界 b", 3, 1, "a      b"},
		{"a 世界 b", 4, 1, "a      b"},
		{"a 世 b", 0, 3, "a    b"},
		{"a 世 b", 3, 3, "a    b"},
	} {
		s := NewScreen(20, 1)
		s.Color = true
		st := Style{Bg: RGB(9, 9, 9)}
		s.Fill(0, 0, 20, " ", st)
		s.Text(0, 0, c.row, st)
		s.Whole(layout.Rect{X: c.x, W: c.w, H: 1})
		if got := string(s.AppendRow(nil, 0)); got != c.want {
			t.Errorf("%q, %d cells from %d: %q, not %q", c.row, c.w, c.x, got, c.want)
		}
		for x := range 20 {
			k := &s.back[x]
			if k.bg != st.Bg || k.w == 0 && (x == 0 || s.back[x-1].w != 2) || k.w == 2 && s.back[x+1].w != 0 {
				t.Errorf("%q, from %d: cell %d is %+v", c.row, c.x, x, *k)
			}
		}
	}
}

// TestTextNeighbours: what is needed beside a character is not drawn without it, whichever character that is.
func TestTextNeighbours(t *testing.T) {
	var b []byte
	for r := rune(0x80); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		for _, u := range []string{"\u200b", "\u200c", "\u200d", "\u180e"} {
			for _, s := range []string{"0" + u + string(r), "0" + u + string(r) + "0", string(r) + u + "0", string(r) + u} {
				if b, _ = AppendText(b[:0], s, 9); unseen.In(string(b), 0, len(b)) {
					t.Errorf("%+q: %+q", s, b)
				}
			}
		}
	}
}

// TestFitBreaks: a row that ends where a word of Khmer begins leaves the break between them to the next.
func TestFitBreaks(t *testing.T) {
	for _, v := range []struct {
		s    string
		w, n int
		used int
	}{{"x\u200bខ", 1, 1, 1}, {"ក\u200bខ", 1, 6, 1}, {"ក\u200bx", 1, 6, 1}, {"x\u200bខ", 2, 7, 2}, {"x\u200by", 1, 1, 1},
		{"no5\u200cن", 3, 2, 2}, {"no5\u200cن", 4, 8, 4}, {"5\u200cن", 1, 4, 1}, {"no5\u200cx", 3, 6, 3}} {
		if n, used := SafeFit(v.s, v.w); n != v.n || used != v.used || SafeWidth(v.s[:n]) != used {
			t.Errorf("%+q in %d: %d, %d", v.s, v.w, n, used)
		}
	}
}
