package ui

import (
	"bytes"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/internal/unseen"
	"github.com/develroads/iskra/term"
)

func key(k term.Key) term.Event { return term.Event{Kind: term.KindKey, Key: k} }

func ctrl(k term.Key) term.Event { return term.Event{Kind: term.KindKey, Key: k, Mod: term.ModCtrl} }

// screenText is the frame drawn on s, a row a line.
func screenText(s *draw.Screen) []string {
	_, rows := s.Size()
	out := make([]string, rows)
	for y := range out {
		out[y] = string(s.AppendRow(nil, y))
	}
	return out
}

func drawLogs(v *LogView, cols, rows int) (*draw.Screen, []string) {
	s := draw.NewScreen(cols, rows)
	s.Clear()
	v.draw(s, &defaultLook, cols, rows)
	return s, screenText(s)
}

// TestSanitizeLog: a log line as the view keeps it: escape sequences dropped whole (a colour, a title, the
// clipboard's OSC 52), every other control, C1, bidi control and invalid byte a '?', tabs to stops of 8 by display
// width, a trailing CR dropped.
func TestSanitizeLog(t *testing.T) {
	for _, v := range []struct{ in, want string }{
		{"\x1b[31mred\x1b[0m plain", "red plain"},
		{"\x1b]0;owned\x07title", "title"},
		{"\x1b]52;c;cm0gLXJmIC8=\x1b\\clip", "clip"},
		{"\x1bPq#0;2;0;0;0\x1b\\six", "six"},
		{"a\tb", "a       b"},
		{"中\tx", "中      x"},
		{"\tx", "        x"},
		{"line\r", "line"},
		{"a\rb", "a?b"},
		{"\x07\x08\x00z", "???z"},
		{"del\x7f", "del?"},
		{"c1 \u009b31m", "c1 ?31m"},
		{"bidi ‮evil⁦", "bidi ?evil?"},
		{"ក\u200bខ 2\u200cن \u200e-1", "កខ 2\u200cن -1"},
		{"pay\u200bpal hi\U000e0068 a\u200d ㅤ", "pay?pal hi? a? ?"},
		{"bad \xff\xfe", "bad ??"},
		{"\x1b[", ""},
		{"ok 😀 ok", "ok 😀 ok"},
		// format controls (zero cells to the grapheme rules, a '?' to the screen): a '?' here, so a row's cells are
		// its clusters' widths (else text is hidden past a row's end)
		{"\u200e\u200b\u2060\ufeff\u061cx", "???x"},
		{"e\u0301", "e\u0301"},
	} {
		if got, _, _ := sanitizeLog(nil, []byte(v.in), 0); string(got) != v.want {
			t.Errorf("sanitizeLog(%q) = %q, want %q", v.in, got, v.want)
		}
	}
}

// safeShown: s holds nothing a terminal acts on: no C0 (a tab included: expanded), DEL, C1, bidi control, invalid
// UTF-8.
func safeShown(s []byte) error {
	if !utf8.Valid(s) {
		return fmt.Errorf("invalid UTF-8: %q", s)
	}
	if unseen.In(string(s), 0, len(s)) {
		return fmt.Errorf("hidden: %+q", s)
	}
	for _, r := range string(s) {
		if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return fmt.Errorf("%U in %q", r, s)
		}
	}
	return nil
}

func FuzzLogLine(f *testing.F) {
	for _, s := range []string{"\x1b[31mred", "\x1b]52;c;AAAA\x07", "a\tb\tc", "中\t😀\t", "\u009b2J", "\xff\x1b",
		"\x1bP\x1b\\", "x\r", "‮"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		out, col, cut := sanitizeLog(nil, in, 3)
		if err := safeShown(out); err != nil {
			t.Fatal(err)
		}
		// at most the input's bytes and a tab's room each, LogLineRoom and a byte at most (more is cut)
		if len(out) > len(in)*8+8 || len(out) > LogLineRoom+1 || cut && len(out)+8 < LogLineRoom-8 {
			t.Fatalf("%d bytes from %d (cut %v)", len(out), len(in), cut)
		}
		// its cells are its clusters' widths, as the screen draws them: nothing drawn that Fit does not count
		if w, sw := draw.WidthBytes(out), draw.SafeWidth(string(out)); w != sw || !cut && col != 3+w {
			t.Fatalf("%q: width %d, as drawn %d, column %d", out, w, sw, col)
		}
	})
}

// rendererOnly checks a frame's bytes: every escape is one of the renderer's own (CSI moves, erases, SGR, mode 2026),
// every other control a CR, LF or BS, and the text valid UTF-8 with no C1 or bidi control: no byte of a log line
// acts on the terminal.
func rendererOnly(out []byte) error {
	for i := 0; i < len(out); {
		c := out[i]
		switch {
		case c == 0x1b:
			if i+1 >= len(out) || out[i+1] != '[' {
				return fmt.Errorf("ESC not CSI at %d: %q", i, out[i:min(i+12, len(out))])
			}
			j := i + 2
			priv := j < len(out) && out[j] == '?'
			if priv {
				j++
			}
			for j < len(out) && (out[j] >= '0' && out[j] <= '9' || out[j] == ';') {
				j++
			}
			if j >= len(out) {
				return fmt.Errorf("CSI cut at %d", i)
			}
			fin := out[j]
			if priv && string(out[i+2:j+1]) != "?2026h" && string(out[i+2:j+1]) != "?2026l" ||
				!priv && !strings.ContainsRune("HABCDGKJm", rune(fin)) {
				return fmt.Errorf("a sequence not the renderer's: %q", out[i:j+1])
			}
			i = j + 1
		case c < 0x20 || c == 0x7f:
			if c != '\r' && c != '\n' && c != '\b' {
				return fmt.Errorf("control %#x at %d", c, i)
			}
			i++
		case c < 0x80:
			i++
		default:
			r, n := utf8.DecodeRune(out[i:])
			if r == utf8.RuneError && n == 1 {
				return fmt.Errorf("invalid UTF-8 at %d", i)
			}
			if r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
				return fmt.Errorf("%U at %d", r, i)
			}
			i += n
		}
	}
	return nil
}

// FuzzLogView: lines from outside through the ring, keys (scroll, search, wrap), frames rendered: the bytes to the
// terminal are only the renderer's sequences and safe text.
func FuzzLogView(f *testing.F) {
	f.Add([]byte("\x1b[31mred\nplain\tline\n‮evil\n"), []byte("kw/re\rnG"), uint8(30), uint8(6))
	f.Add([]byte(strings.Repeat("long line ", 40)+"\n中文中文\n"), []byte("wllhp"), uint8(12), uint8(4))
	f.Add([]byte("\n"+strings.Repeat("\u200e", 20)+"ABCDEFGHIJKLMNOPQRST"), []byte(""), uint8(9), uint8(12))
	f.Add([]byte("000000000000\u200dة"), []byte("0"), uint8(0xd3), uint8(0xef)) // a row ends before what the joiner is for
	f.Fuzz(func(t *testing.T, text, keys []byte, cols, rows uint8) {
		c, r := int(cols)%200+1, int(rows)%60+1
		v := NewLogView(16, LogLineRoom)
		v.SetTitle("logs \x1b]0;x\x07 web")
		s := draw.NewScreen(c, r)
		var out []byte
		frame := func() {
			s.Clear()
			v.draw(s, &defaultLook, c, r)
			out = s.AppendRender(out[:0])
			if err := rendererOnly(out); err != nil {
				t.Fatal(err)
			}
		}
		for i, l := range bytes.Split(text, []byte("\n")) {
			v.Add([]byte("12:00 web | "), l, i%3 == 0)
			if i%4 == 0 {
				v.Divide(string(l))
			}
			if i < len(keys) {
				k := term.Key(keys[i])
				if keys[i] == '\r' {
					k = term.KeyEnter
				}
				v.key(key(k))
			}
			frame()
		}
		for _, k := range keys {
			v.key(key(term.Key(k)))
			frame()
		}
		v.End(true, string(text))
		frame()
		// nothing of a line lost: following, wrapped, a line added last shows every cell of
		// its text, row by row, when it fits in the body
		v.mode = modeView
		v.hasQ = false
		v.key(key('G'))
		if !v.wrap {
			v.key(key('w'))
		}
		last := text[bytes.LastIndexByte(text, '\n')+1:]
		v.Add(nil, last, false)
		l := v.at(v.seq - 1)
		if c >= 8 && r >= 3 && v.rowsOf(l, c) <= r-2 {
			frame()
			var shown []byte
			for y := r - 1 - v.rowsOf(l, c); y < r-1; y++ {
				shown = s.AppendRow(shown, y)
			}
			want := string(v.text(l))
			got := string(shown)
			// a row's blank end is left out by AppendRow: compare without spaces
			if strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(want, " ", "") {
				t.Fatalf("the line %q shown as %q", want, got)
			}
		}
	})
}

// TestLogViewRing: the ring keeps the newest lines whole, in order, dropping the oldest (by slots or by bytes) and
// counting them, against a model, with lines of every size and the bytes' ring wrapping.
func TestLogViewRing(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, room := range [][2]int{{16, LogLineRoom}, {1000, LogLineRoom + 7}, {5, 3 * LogLineRoom}} {
		v := NewLogView(room[0], room[1])
		var all []string
		for i := 0; i < 3000; i++ {
			n := rng.Intn(200)
			if rng.Intn(50) == 0 {
				n = rng.Intn(LogLineRoom - 100)
			}
			if rng.Intn(10) == 0 {
				n = 0
			}
			l := strings.Repeat(string(rune('a'+i%26)), n)
			v.Add(nil, []byte(l), false)
			all = append(all, l)
			if uint64(v.n)+v.drop != uint64(len(all)) || v.seq != uint64(len(all)) {
				t.Fatalf("%v: %d kept + %d dropped != %d", room, v.n, v.drop, len(all))
			}
			if v.n == 0 {
				t.Fatalf("%v: nothing kept after line %d", room, i)
			}
			for k := 0; k < v.n; k++ {
				s := v.seq - uint64(v.n) + uint64(k)
				if got := string(v.text(v.at(s))); got != all[s] {
					t.Fatalf("%v: line %d after %d added: %d bytes, want %d", room, s, len(all), len(got), len(all[s]))
				}
			}
		}
		if room[0] == 16 && v.n != 16 && v.drop == 0 {
			t.Fatalf("%v: %d kept", room, v.n)
		}
	}
	// a line longer than its room: cut at a cluster's end, marked as cut (TestLogCut: how it is drawn)
	v := NewLogView(4, LogLineRoom)
	v.Add(nil, []byte(strings.Repeat("中", LogLineRoom)), false)
	got := v.text(v.at(0))
	if len(got) > LogLineRoom || v.at(0).kind&lineCut == 0 || !utf8.Valid(got) || bytes.HasSuffix(got, []byte("…")) {
		t.Fatalf("%d bytes, ends %q", len(got), got[len(got)-6:])
	}
}

// TestLogViewDraw: what the view shows as it follows, scrolls, pauses, searches, wraps and cuts; the boundary rows.
func TestLogViewDraw(t *testing.T) {
	v := NewLogView(100, 1<<20)
	v.SetTitle("logs web on c10")
	_, rows := drawLogs(v, 40, 6)
	if !strings.Contains(rows[0], "logs web on c10") || !strings.Contains(rows[0], "0 lines") ||
		!strings.Contains(rows[4], "no lines yet") || !strings.HasPrefix(rows[5], "◆ following") {
		t.Fatalf("empty: %q", rows)
	}
	for i := 1; i <= 3; i++ {
		v.Add([]byte("t web | "), []byte(fmt.Sprintf("line %d", i)), i == 2)
	}
	_, rows = drawLogs(v, 40, 6)
	want := []string{"── the first line ──", "t web | line 1", "t web | line 2", "t web | line 3"}
	if strings.Join(rows[1:5], "\n") != strings.Join(want, "\n") {
		t.Fatalf("following: %q", rows)
	}
	v.Divide("following from here")
	for i := 4; i <= 20; i++ {
		v.Add([]byte("t web | "), []byte(fmt.Sprintf("line %d", i)), false)
	}
	_, rows = drawLogs(v, 40, 6)
	if rows[4] != "t web | line 20" || rows[1] != "t web | line 17" || !strings.Contains(rows[0], "21 lines") {
		t.Fatalf("following on: %q", rows)
	}
	// up two lines: paused, the lines below counted; down to the bottom follows again
	v.key(key('k'))
	v.key(key(term.KeyUp))
	_, rows = drawLogs(v, 40, 6)
	if rows[4] != "t web | line 18" || !strings.HasPrefix(rows[5], "◇ paused, 2 below") {
		t.Fatalf("scrolled: %q", rows)
	}
	v.Add(nil, []byte("line 21"), false)
	_, rows = drawLogs(v, 40, 6)
	if rows[4] != "t web | line 18" || !strings.HasPrefix(rows[5], "◇ paused, 3 below") {
		t.Fatalf("a line while scrolled: %q", rows)
	}
	v.key(key('j'))
	v.key(key('j'))
	v.key(key('j'))
	_, rows = drawLogs(v, 40, 6)
	if rows[4] != "line 21" || !strings.HasPrefix(rows[5], "◆ following") {
		t.Fatalf("back down: %q", rows)
	}
	// p holds the view where it is; new lines do not move it; p again follows
	v.key(key('p'))
	v.Add(nil, []byte("line 22"), false)
	_, rows = drawLogs(v, 40, 6)
	if rows[4] != "line 21" || !strings.HasPrefix(rows[5], "◇ paused, 1 below") {
		t.Fatalf("paused: %q", rows)
	}
	v.key(key('p'))
	if _, rows = drawLogs(v, 40, 6); rows[4] != "line 22" {
		t.Fatalf("p again: %q", rows)
	}
	// the top: the boundary rows (the first line, the follow's mark)
	v.key(key('g'))
	_, rows = drawLogs(v, 40, 6)
	if rows[1] != "── the first line ──" || rows[2] != "t web | line 1" {
		t.Fatalf("the top: %q", rows)
	}
	v.key(key(term.KeyPageDown))
	_, rows = drawLogs(v, 40, 8)
	if !strings.Contains(strings.Join(rows, "\n"), "── following from here ──") {
		t.Fatalf("the mark: %q", rows)
	}
	// search: older from the bottom, the match held in view and reversed; n older; N newer; not found said
	v.key(key('G'))
	v.key(key('/'))
	for _, c := range "LINE 1" {
		v.key(key(term.Key(c)))
	}
	_, rows = drawLogs(v, 40, 6)
	if rows[5] != "/LINE 1▏" {
		t.Fatalf("typing: %q", rows)
	}
	v.key(key(term.KeyEnter)) // a capital asks for the case: "LINE 1" is not found
	if _, rows = drawLogs(v, 40, 6); !strings.Contains(rows[5], "not found") || v.hasM {
		t.Fatalf("smart case: %q", rows)
	}
	v.key(key('/'))
	for _, c := range "ine 1" {
		v.key(key(term.Key(c)))
	}
	v.key(key(term.KeyEnter))
	if !v.hasM || string(v.text(v.at(v.match))) != "t web | line 19" {
		t.Fatalf("found %v %q", v.hasM, v.text(v.at(v.match)))
	}
	s, rows := drawLogs(v, 40, 6)
	out := string(s.AppendRender(nil))
	if rv := reversed(out); strings.Count(rv, "ine 1") != 3 {
		t.Fatalf("the matches not reversed: %q", rv)
	}
	v.key(key('n'))
	if string(v.text(v.at(v.match))) != "t web | line 18" {
		t.Fatalf("n: %q", v.text(v.at(v.match)))
	}
	v.key(key('N'))
	v.key(key('N'))
	if string(v.text(v.at(v.match))) != "t web | line 19" || !strings.Contains(strings.Join(rows, ""), "line 19") {
		t.Fatalf("N: %q", v.text(v.at(v.match)))
	}
	v.key(key('/'))
	for _, c := range "nothing" {
		v.key(key(term.Key(c)))
	}
	v.key(key(term.KeyEnter))
	if _, rows = drawLogs(v, 40, 6); !strings.Contains(rows[5], "not found") {
		t.Fatalf("not found: %q", rows)
	}
	// Esc cancels a search being typed; ? shows the keys, any key back
	v.key(key('/'))
	v.key(key('x'))
	v.key(key(term.KeyEscape))
	v.key(key('?'))
	if _, rows = drawLogs(v, 60, 20); !strings.Contains(strings.Join(rows, "\n"), "pause, follow again") {
		t.Fatalf("help: %q", rows)
	}
	v.key(key('x'))
	if v.mode != modeView {
		t.Fatal("help kept")
	}
	// wrap and cut: a long line takes rows wrapped; cut, it ends in "…" and scrolls across
	v.key(key('G'))
	v.Add(nil, []byte(strings.Repeat("abcdefghij", 7)), false)
	_, rows = drawLogs(v, 30, 8)
	if rows[6] != "abcdefghij" || rows[5] != strings.Repeat("abcdefghij", 3) {
		t.Fatalf("wrapped: %q", rows)
	}
	v.key(key('w'))
	_, rows = drawLogs(v, 30, 8)
	if rows[6] != strings.Repeat("abcdefghij", 2)+"abcdefghi…" || !strings.Contains(rows[7], "cut") {
		t.Fatalf("cut: %q", rows)
	}
	v.key(key('l'))
	_, rows = drawLogs(v, 30, 8)
	if !strings.HasPrefix(rows[6], "ijabcdefghij") || !strings.Contains(rows[7], "cut +8") {
		t.Fatalf("across: %q", rows)
	}
	// the end of the follow: its row and the footer's words
	v.End(true, "the follow failed: 105 the connection")
	_, rows = drawLogs(v, 60, 8)
	if rows[6] != "── the follow failed: 105 the connection ──" || !strings.HasPrefix(rows[7], "✗ the follow failed") {
		t.Fatalf("ended: %q", rows)
	}
	// q quits (0), Ctrl-C quits (130), a paste is never keys
	if v.key(term.Event{Kind: term.KindPaste, Data: []byte("q")}) != -1 || v.key(key('q')) != 0 || v.key(ctrl('c')) != 130 {
		t.Fatal("the quits")
	}
}

// reversed is the text a frame writes in reverse video (SGR 7 until 0, 27 or a reset).
func reversed(out string) string {
	var b strings.Builder
	on := false
	for i := 0; i < len(out); i++ {
		if out[i] != 0x1b {
			if on && out[i] >= 0x20 {
				b.WriteByte(out[i])
			}
			continue
		}
		j := i + 2
		for j < len(out) && (out[j] < 0x40 || out[j] > 0x7e) {
			j++
		}
		if out[j] == 'm' {
			for _, p := range strings.Split(out[i+2:j], ";") {
				switch p {
				case "", "0", "27":
					on = false
				case "7":
					on = true
				}
			}
		}
		i = j
	}
	return b.String()
}

// TestLogViewDropped: lines dropped from the ring are said above the oldest kept; a view held on a dropped line
// moves to the oldest.
func TestLogViewDropped(t *testing.T) {
	v := NewLogView(16, LogLineRoom)
	for i := 0; i < 20; i++ {
		v.Add(nil, []byte(fmt.Sprintf("l%d", i)), false)
	}
	v.key(key('g'))
	_, rows := drawLogs(v, 80, 8)
	if !strings.HasPrefix(rows[1], "── 4 older lines dropped (the view keeps 16)") || rows[2] != "l4" ||
		!strings.Contains(rows[0], "16 lines, 4 dropped") {
		t.Fatalf("%q", rows)
	}
	for i := 20; i < 40; i++ {
		v.Add(nil, []byte(fmt.Sprintf("l%d", i)), false)
	}
	_, rows = drawLogs(v, 80, 8)
	if rows[2] != "l24" || rows[3] != "l25" || !strings.Contains(rows[1], "24 older lines dropped") {
		t.Fatalf("held on a dropped line: %q", rows)
	}
}

// TestLogViewZeroAlloc: lines added, a key and a frame (drawn, diffed, rendered) allocate nothing.
func TestLogViewZeroAlloc(t *testing.T) {
	v := NewLogView(1000, 1<<20)
	v.SetTitle("logs web on c10")
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	head := []byte("2026-12-16 12:00:00.000 web     | ")
	line := []byte("GET /api/v1/items?id=42 200 1.2ms \x1b[32mok\x1b[0m\tdone 中文 😀")
	i := 0
	keys := []term.Event{key('k'), key('j'), key('w'), key('w'), key('/'), key('o'), key('k'), key(term.KeyEnter),
		key('n'), key('N'), key('G'), key('l'), key('h'), key('p'), key('p')}
	if n := allocs.In(allocs.Frames, func() {
		for k := 0; k < 10; k++ {
			v.Add(head, line, k%4 == 0)
		}
		v.key(keys[i%len(keys)])
		i++
		s.Clear()
		v.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
	}); n != 0 {
		t.Fatalf("%v allocs a frame", n)
	}
}

// BenchmarkLogViewFrame: a following view on a 120x40 screen, 10 lines added a frame (the stream's rate at 60
// frames a second: 600 lines a second); the frame's bytes to the terminal.
func BenchmarkLogViewFrame(b *testing.B) {
	v := NewLogView(10000, 4<<20)
	v.SetTitle("logs web on c10")
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	head := []byte("2026-12-16 12:00:00.000 web     | ")
	line := []byte("GET /api/v1/items?id=42 200 1.2ms \x1b[32mok\x1b[0m done")
	lb := make([]byte, 0, 128)
	bytes := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for k := 0; k < 10; k++ {
			lb = append(append(lb[:0], line...), byte('0'+i%10), byte('0'+k))
			v.Add(head, lb, k%4 == 0)
		}
		s.Clear()
		v.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
		bytes += len(out)
	}
	b.ReportMetric(float64(bytes)/float64(b.N), "wire-B/frame")
}

// BenchmarkLogViewIdle: nothing added, nothing changed: the frame's cost, 0 bytes.
func BenchmarkLogViewIdle(b *testing.B) {
	v := NewLogView(10000, 4<<20)
	for k := 0; k < 100; k++ {
		v.Add([]byte("2026-12-16 12:00:00.000 web     | "), []byte("GET /api/v1/items?id=42 200 1.2ms"), false)
	}
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	s.Clear()
	v.draw(s, &defaultLook, 120, 40)
	out = s.AppendRender(out[:0])
	bytes := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Clear()
		v.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
		bytes += len(out)
	}
	b.ReportMetric(float64(bytes)/float64(b.N), "wire-B/frame")
}

var testCols = []Col{{Head: "SERVICE"}, {Head: "STATE"}, {Head: "NOTE", Cut: true}}

func fillDash(d *Dash, n int) {
	d.Reset()
	d.Title = "status web"
	d.State, d.Word = Done, "ok"
	d.Note = "every 2 s"
	for i := 0; i < n; i++ {
		tb := d.Add(testCols, i > 0)
		tb.Inset = 2
		for r := 0; r < 3; r++ {
			tb.Row()
			tb.Set(0, "api")
			tb.SetStyled(1, "live", draw.Style{Fg: draw.Green})
			tb.Set(2, "a note long enough to be cut")
		}
	}
}

// TestDash: the header (title, dot and word, sparkline, note), the tables, scrolling, the keys.
func TestDash(t *testing.T) {
	d := new(Dash)
	fillDash(d, 3)
	for _, v := range []int64{10e6, 20e6, 15e6} {
		d.Spark.Add(v)
	}
	d.Value = "15 ms"
	s := draw.NewScreen(60, 10)
	s.Clear()
	d.draw(s, &defaultLook, 60, 10)
	rows := screenText(s)
	if !strings.HasPrefix(rows[0], " status web  ✓ ok  ▁▇▄ 15 ms  every 2 s") {
		t.Fatalf("header %q", rows[0])
	}
	if rows[1] != "  SERVICE  STATE  NOTE" || rows[2] != "  api      live   a note long enough to be cut" || rows[5] != "" {
		t.Fatalf("body %q", rows)
	}
	if !strings.HasPrefix(rows[9], "lines 1-8 of 14") || !strings.Contains(rows[9], "q quit") {
		t.Fatalf("footer %q", rows[9])
	}
	// narrow: the cut column gives way with "…"
	s2 := draw.NewScreen(30, 10)
	s2.Clear()
	d.draw(s2, &defaultLook, 30, 10)
	if r := screenText(s2)[2]; r != "  api      live   a note long…" {
		t.Fatalf("narrow %q", r)
	}
	d.key(key('j'))
	d.key(key('j'))
	s.Clear()
	d.draw(s, &defaultLook, 60, 10)
	if rows = screenText(s); rows[1] != "  api      live   a note long enough to be cut" || !strings.HasPrefix(rows[9], "lines 3-10") {
		t.Fatalf("scrolled %q", rows)
	}
	d.key(key('G'))
	s.Clear()
	d.draw(s, &defaultLook, 60, 10)
	if rows = screenText(s); !strings.HasPrefix(rows[9], "lines 7-14 of 14") {
		t.Fatalf("the end %q", rows)
	}
	if d.key(key('r')) != notMine { // the program's, by a Bound
		t.Fatal("r is taken")
	}
	if d.key(key('q')) != 0 || d.key(ctrl('c')) != 130 {
		t.Fatal("the quits")
	}
	// a state is a glyph and a word, never a colour alone
	d.State, d.Word = Failed, "unreachable: 105 the connection"
	s.Clear()
	d.draw(s, &defaultLook, 60, 10)
	if r := screenText(s)[0]; !strings.Contains(r, "✗ unreachable: 105 the connection") {
		t.Fatalf("failed %q", r)
	}
}

// TestPieces: a bar rounds down by half cells; a sparkline scales to its samples; hints
// are whole or left out.
func TestPieces(t *testing.T) {
	for _, v := range []struct {
		num, den uint64
		want     string
	}{{0, 100, "────"}, {50, 100, "━━──"}, {99, 100, "━━━╸"}, {100, 100, "━━━━"}, {1, 3, "━───"}, {5, 0, "────"},
		{^uint64(0), ^uint64(0), "━━━━"}, {200, 100, "━━━━"}} {
		s := draw.NewScreen(20, 1)
		s.Clear()
		drawBar(s, &defaultLook, 0, 0, 4, v.num, v.den, Sixteen.OK)
		if got := string(s.AppendRow(nil, 0)); got != v.want {
			t.Errorf("bar %d/%d = %q, want %q", v.num, v.den, got, v.want)
		}
	}
	var p Spark
	for i := int64(0); i < 100; i++ {
		p.Add(i % 8)
	}
	s := draw.NewScreen(20, 1)
	s.Clear()
	p.draw(s, &defaultLook, 0, 0, 8, draw.Style{})
	if got := string(s.AppendRow(nil, 0)); got != "▅▆▇▇▁▂▃▄" {
		t.Errorf("spark %q", got)
	}
	s.Clear()
	DrawHints(s, &defaultLook, 0, 0, 12, []Hint{{"q", "quit"}, {"r", "poll now"}})
	if got := string(s.AppendRow(nil, 0)); got != "q quit" {
		t.Errorf("hints %q", got)
	}
}

// TestDashZeroAlloc: a dashboard's frame allocates nothing; a poll that refills the same tables neither.
func TestDashZeroAlloc(t *testing.T) {
	d := new(Dash)
	fillDash(d, 6)
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	i := int64(0)
	if n := allocs.In(allocs.Frames, func() {
		i++
		fillDash(d, 6)
		d.Spark.Add(i % 30 * 1e6)
		d.key(key('j'))
		s.Clear()
		d.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
	}); n != 0 {
		t.Fatalf("%v allocs a frame", n)
	}
}

// BenchmarkDashFrame: a dashboard's frame after a poll (the sparkline moved, the tables the same).
func BenchmarkDashFrame(b *testing.B) {
	d := new(Dash)
	fillDash(d, 6)
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	bytes := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.Spark.Add(int64(i%30) * 1e6)
		s.Clear()
		d.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
		bytes += len(out)
	}
	b.ReportMetric(float64(bytes)/float64(b.N), "wire-B/frame")
}

// BenchmarkLogViewRepaint: a whole repaint of a full 120x40 log view (a resize, fg, Ctrl-L).
func BenchmarkLogViewRepaint(b *testing.B) {
	v := NewLogView(10000, 4<<20)
	v.SetTitle("logs web on c10")
	for k := 0; k < 100; k++ {
		v.Add([]byte("2026-12-16 12:00:00.000 web     | "), fmt.Appendf(nil, "GET /api/v1/items?id=%d 200 1.2ms done", k), k%4 == 0)
	}
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	bytes := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Invalidate()
		s.Clear()
		v.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
		bytes += len(out)
	}
	b.ReportMetric(float64(bytes)/float64(b.N), "wire-B/frame")
}

// TestLogViewEdges: what went wrong once: text hidden, a line that did not hold, a paste cut inside a rune, a count off.
func TestLogViewEdges(t *testing.T) {
	// format controls (no cell to the grapheme rules, a '?' to the screen) hid a wrapped line's text past the row
	v := NewLogView(16, LogLineRoom)
	v.Add(nil, []byte(strings.Repeat("‎", 20)+"ABCDEFGHIJKLMNOPQRST"), false)
	_, rows := drawLogs(v, 10, 8)
	if all := strings.Join(rows, ""); !strings.Contains(all, "ABCDEFGHIJ") || !strings.Contains(all, "KLMNOPQRST") {
		t.Errorf("text hidden: %q", rows)
	}

	// g with a tall line after the oldest: the oldest and the edge's row shown, the tall line's first rows below
	v = NewLogView(16, LogLineRoom)
	v.Add(nil, []byte("oldest"), false)
	v.Add(nil, []byte(strings.Repeat("x", 100)), false)
	v.key(key('g'))
	_, rows = drawLogs(v, 10, 7)
	if !strings.HasPrefix(rows[1], "── the… ──") || rows[2] != "oldest" || rows[3] != "xxxxxxxxxx" {
		t.Errorf("g: %q", rows)
	}
	_, rows = drawLogs(v, 10, 7) // held there frame after frame
	if rows[2] != "oldest" {
		t.Errorf("g, the next frame: %q", rows)
	}
	v.key(key('G'))
	if _, rows = drawLogs(v, 10, 7); rows[2] == "oldest" {
		t.Errorf("G: %q", rows)
	}

	// a pasted query decoded as UTF-8 (a rune split between two pastes joined)
	v = NewLogView(16, LogLineRoom)
	v.Add(nil, []byte("café au lait"), false)
	v.key(key('/'))
	v.key(term.Event{Kind: term.KindPaste, Data: []byte("caf\xc3")})
	v.key(term.Event{Kind: term.KindPaste, Data: []byte("\xa9\xff")})
	if q := string(v.q[:v.nq]); q != "café" {
		t.Errorf("the query %q", q)
	}
	v.key(key(term.KeyEnter))
	if !v.hasM || v.msg.n > 0 {
		t.Errorf("a pasted query not found: %q", v.msg.str())
	}

	// a mark wider than the window cut with "…", its frame kept
	v = NewLogView(16, LogLineRoom)
	v.Divide("the host's newest lines above; the follow from here")
	if _, rows = drawLogs(v, 30, 5); !strings.HasSuffix(rows[3], "… ──") || utf8.RuneCountInString(rows[3]) != 30 {
		t.Errorf("a wide mark: %q", rows[3])
	}

	// p on an empty view holds no line past the end; help's footer counts no line below
	v = NewLogView(16, LogLineRoom)
	v.key(key('p'))
	v.Add(nil, []byte("one"), false)
	v.key(key('?'))
	if _, rows = drawLogs(v, 40, 6); strings.Contains(rows[5], "below") {
		t.Errorf("help's footer: %q", rows[5])
	}

	// a view held on lines since dropped: help's footer counts the lines kept below the oldest, not the dropped
	v = NewLogView(16, LogLineRoom)
	for i := 0; i < 5; i++ {
		v.Add(nil, []byte("early"), false)
	}
	v.key(key('k'))
	for i := 0; i < 30; i++ {
		v.Add(nil, []byte("later"), false)
	}
	v.key(key('?'))
	if _, rows = drawLogs(v, 40, 6); !strings.Contains(rows[5], ", 15 below") {
		t.Errorf("held on dropped lines: %q", rows[5])
	}

	// a body's tab stops from the head's width (as a terminal expands the text form's tab); a line cut while its
	// tabs are expanded says so; a body past the scratch's room cut first, no allocation
	v = NewLogView(16, LogLineRoom)
	v.Add([]byte("abc "), []byte("\tx"), false)
	if got := string(v.text(v.at(0))); got != "abc     x" {
		t.Errorf("a tab in a body: %q", got)
	}
	v.Add(nil, bytes.Repeat([]byte("\t"), 3000), false)
	if got := v.text(v.at(1)); v.at(1).kind&lineCut == 0 || len(got) > LogLineRoom {
		t.Errorf("a cut without its mark: %d bytes, ends %q", len(got), got[len(got)-4:])
	}
	big := bytes.Repeat([]byte("\t"), 3*LogLineRoom+100)
	room := cap(v.tmp)
	if n := allocs.In(5, func() { v.Add([]byte("h | "), big, false) }); n != 0 || cap(v.tmp) != room {
		t.Errorf("a long body allocates %v (the scratch %d, was %d)", n, cap(v.tmp), room)
	}
}

// TestTableDrawControls: a cell cut in the dashboard counts a control as the screen draws
// it (a cell): cut with "…" inside its column, the next column where it belongs, as Table.Append writes it.
func TestTableDrawControls(t *testing.T) {
	tb := Table{Cols: []Col{{Head: "A", Cut: true}, {Head: "B"}}, NoHead: true}
	tb.Row()
	tb.Set(0, strings.Repeat("​", 10)+"abcdefghijklmnop")
	tb.Set(1, "SECOND")
	s := draw.NewScreen(20, 1)
	s.Clear()
	tb.Draw(s, 0, 0, 20, 0, 1)
	got := string(s.AppendRow(nil, 0))
	want := strings.TrimRight(string(tb.Append(nil, 20, false)), "\n")
	if got != want || !strings.Contains(got, "…  SECOND") {
		t.Errorf("drawn %q, appended %q", got, want)
	}
}

// FuzzLogIndex: the view's search (KMP, smart case) finds what a plain search finds.
func FuzzLogIndex(f *testing.F) {
	f.Add([]byte("aaaaab"), []byte("aab"))
	f.Add([]byte("abcabcabd"), []byte("abcabd"))
	f.Add([]byte("Hello HELLO"), []byte("hello"))
	f.Fuzz(func(t *testing.T, b, q []byte) {
		v := NewLogView(16, LogLineRoom)
		v.nsq = copy(v.sq[:], q)
		q = v.sq[:v.nsq]
		v.prep()
		want := -1
		if len(q) > 0 {
			hay := b
			if v.fold {
				hay = bytes.Map(func(r rune) rune {
					if r >= 'A' && r <= 'Z' {
						return r + 'a' - 'A'
					}
					return r
				}, b)
				if len(hay) != len(b) { // Map rewrote an invalid byte: fold by bytes
					hay = append([]byte(nil), b...)
					for i, c := range hay {
						if c >= 'A' && c <= 'Z' {
							hay[i] = c + 'a' - 'A'
						}
					}
				}
			}
			want = bytes.Index(hay, q)
		}
		if got := v.index(b); got != want {
			t.Fatalf("index(%q, %q) = %d, want %d", b, q, got, want)
		}
	})
}

// BenchmarkLogViewSearchWorst: a screen of 16 KiB lines built against a naive search, a
// query that almost matches everywhere: a frame costs the bytes on the screen.
func BenchmarkLogViewSearchWorst(b *testing.B) {
	v := NewLogView(64, 2<<20)
	for k := 0; k < 40; k++ {
		v.Add(nil, bytes.Repeat([]byte("a"), 16<<10), false)
	}
	v.key(key('/'))
	for _, c := range strings.Repeat("a", 127) + "b" {
		v.key(key(term.Key(c)))
	}
	v.key(key(term.KeyEnter))
	v.key(key('G'))
	s := draw.NewScreen(120, 40)
	out := make([]byte, 0, 256<<10)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Clear()
		v.draw(s, &defaultLook, 120, 40)
		out = s.AppendRender(out[:0])
	}
}

// TestLogViewKeyEdges: the same for keys that follow one another, searches and a body of one row.
func TestLogViewKeyEdges(t *testing.T) {
	many := func() *LogView {
		v := NewLogView(200, LogLineRoom)
		for i := 0; i < 100; i++ {
			v.Add(nil, []byte("line "+strconv.Itoa(i)), false)
		}
		return v
	}
	// g then p p pauses at the newest line, not the oldest; g then a search shows its match
	v := many()
	drawLogs(v, 40, 10)
	for _, c := range "gpp" {
		v.key(key(term.Key(c)))
		drawLogs(v, 40, 10)
	}
	if _, rows := drawLogs(v, 40, 10); rows[8] != "line 99" {
		t.Errorf("g p p: %q", rows)
	}
	v = many()
	v.key(key('g'))
	drawLogs(v, 40, 10)
	v.key(key('/'))
	for _, c := range "line 5" {
		v.key(key(term.Key(c)))
	}
	v.key(key(term.KeyEnter)) // line 5, in view
	v.key(key('N'))           // the next newer: line 50
	if _, rows := drawLogs(v, 40, 10); !strings.Contains(strings.Join(rows, "\n"), "line 50") {
		t.Errorf("g, then a search: %q", rows)
	}

	// a paste's pending lead byte does not swallow the next paste's first byte
	v = NewLogView(16, LogLineRoom)
	v.key(key('/'))
	v.key(term.Event{Kind: term.KindPaste, Data: []byte("ab\xe9")})
	v.key(term.Event{Kind: term.KindPaste, Data: []byte("xy")})
	if q := string(v.q[:v.nq]); q != "abxy" {
		t.Errorf("the next paste: %q", q)
	}

	// a format control is no query's rune (the lines hold '?' for it); the footer shows the query's end
	v = NewLogView(16, LogLineRoom)
	v.key(key('/'))
	v.key(term.Event{Kind: term.KindPaste, Data: []byte(strings.Repeat("​", 20) + "tail")})
	if q := string(v.q[:v.nq]); q != "tail" {
		t.Errorf("the query %q", q)
	}
	v.nq = copy(v.q[:], strings.Repeat("\u200b", 20)+"tail") // as if typed before the refusal
	if _, rows := drawLogs(v, 20, 5); !strings.Contains(rows[4], "tail") {
		t.Errorf("the footer %q", rows[4])
	}

	// tab stops counted on the text kept (a dropped cluster that joins its neighbours)
	got, col, _ := sanitizeLog(nil, []byte("ᅡ؀́ᅡ\tx"), 0)
	if w := draw.SafeWidth(string(got)); col != w || w%8 != 1 {
		t.Errorf("%q: column %d, width %d", got, col, w)
	}

	// g in a body of one row: the view's bottom is the oldest
	v = many()
	v.key(key('k'))
	v.key(key('k'))
	v.key(key('g'))
	drawLogs(v, 40, 3)
	if v.bottom != v.oldest() {
		t.Errorf("bottom %d, the oldest %d", v.bottom, v.oldest())
	}

	// up at the top (g) stays at the top
	v = many()
	v.key(key('g'))
	_, before := drawLogs(v, 40, 10)
	v.key(key('k'))
	if _, rows := drawLogs(v, 40, 10); strings.Join(rows, "\n") != strings.Join(before, "\n") {
		t.Errorf("k at the top moved: %q", rows)
	}

	// Esc leaves the query searched as it was (n, N and the highlights), not the half-typed one
	v = many()
	v.key(key('/'))
	for _, c := range "line 7" {
		v.key(key(term.Key(c)))
	}
	v.key(key(term.KeyEnter))
	v.key(key('/'))
	v.key(key('z'))
	v.key(key(term.KeyEscape))
	v.key(key('n'))
	if v.msg.n > 0 || !v.hasM {
		t.Errorf("n after Esc: %q", v.msg.str())
	}
	// a highlight never splits a cluster: a match on a ZWJ sequence's first part draws it whole, in its cells
	v = NewLogView(16, LogLineRoom)
	v.Add(nil, []byte("ab👩\u200d💻cdefghij"), false)
	v.nsq = copy(v.sq[:], "b👩")
	v.hasQ = true
	if _, rows := drawLogs(v, 8, 5); rows[2] != "ab👩\u200d💻cdef" || rows[3] != "ghij" {
		t.Errorf("after Esc: %q", rows)
	}
}

// TestLogCut: a line cut to its room ends in the look's mark, wrapped (on the last row, or one of its own) and cut to the
// window, and the rows counted are the rows drawn.
func TestLogCut(t *testing.T) {
	for _, g := range []*Glyphs{&Unicode, &ASCII} {
		for _, body := range []string{strings.Repeat("a", 3*LogLineRoom), "aaaa" + strings.Repeat("中", LogLineRoom)} {
			v := NewLogView(16, 1<<16)
			v.Add(nil, []byte("first"), false)
			v.Add(nil, []byte(body), false)
			for cols := 97; cols <= 140; cols++ {
				s := draw.NewScreen(cols, 12)
				v.draw(s, &Look{Glyphs: g}, cols, 12)
				if row := string(s.AppendRow(nil, 10)); !strings.HasSuffix(row, g.More) {
					t.Fatalf("%d columns: the last row %q", cols, row)
				}
				l := v.at(1)
				big := draw.NewScreen(cols, draw.MaxFullRows)
				n := v.rowsOf(l, cols)
				if skip := n - 5; v.drawLine(big, &Look{Theme: &Sixteen, Glyphs: g}, 0, 100, cols, l, skip) != 5 {
					t.Fatalf("%d columns: %d rows counted, others drawn", cols, n)
				}
			}
			v.wrap = false
			for _, v.hx = range []int{0, 8, len(v.text(v.at(1))) - 8} {
				s := draw.NewScreen(100, 12)
				v.draw(s, &Look{Glyphs: g}, 100, 12)
				if row := string(s.AppendRow(nil, 10)); strings.Count(row, g.More) != 1 && row != "" {
					t.Errorf("across %d: %q", v.hx, row)
				}
			}
		}
	}
}

// TestLogViewPieces: a match drawn by itself leaves no '?' for the joiner before it.
func TestLogViewPieces(t *testing.T) {
	line := []byte("no 5\u200cن x")
	s := draw.NewScreen(20, 1)
	v := &LogView{nsq: 2}
	v.span(s, &defaultLook, 0, 0, line, 0, len(line), 0, draw.Style{}, []int32{7})
	if got := screenText(s)[0]; got != "no 5ن x" {
		t.Errorf("%+q", got)
	}
}

// TestLogViewRows: the rows counted are those drawn, when a joiner goes to the next row with the character before it.
func TestLogViewRows(t *testing.T) {
	v := NewLogView(16, LogLineRoom)
	v.wrap = true
	v.Add(nil, []byte("abc5\u200cنdef"), false)
	if n := v.rowsOf(v.at(v.seq-1), 4); n != 3 {
		t.Errorf("%d rows", n)
	}
}
