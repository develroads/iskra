package ui

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// bounds are the places between s's characters.
func bounds(s string) map[int]bool {
	m := map[int]bool{0: true}
	for i := 0; i < len(s); {
		n, _, _ := draw.Next(s[i:])
		i += n
		m[i] = true
	}
	return m
}

func (e *edit) broken(max int) string {
	switch {
	case e.n < 0 || e.n > max || e.at < 0 || e.at > e.n:
		return "past the buffer"
	case !bounds(string(e.text()))[e.off]:
		return "the first byte shown is not one"
	case !utf8.Valid(e.text()):
		return "no text"
	case !bounds(string(e.text()))[e.at]:
		return "the caret inside a character"
	case bytes.Trim(e.b[e.n:], "\x00") != nil && len(bytes.Trim(e.b[e.n:], "\x00")) > 0:
		return "bytes left behind the text"
	case strings.ContainsFunc(string(e.text()), func(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }):
		return "a control"
	}
	return ""
}

// TestEditPaste: a paste cut anywhere into pieces is what it is whole; a new line inside it is a space, one at its end
// is dropped, and what is no text is left out.
func TestEditPaste(t *testing.T) {
	const in = "\r\né中\r\n\r\nb\x1b\x00\xff\t👩‍👩‍👧 z\r\n"
	const want = " é中 b 👩‍👩‍👧 z"
	for i := 0; i <= len(in); i++ {
		for j := i; j <= len(in); j++ {
			var e edit
			for _, p := range []string{in[:i], in[i:j], in[j:]} {
				b := []byte(p)
				if !e.paste(b, TextMax) {
					t.Fatal("not all fits")
				}
				clear(b)
			}
			if got := string(e.text()); got != want || e.broken(TextMax) != "" {
				t.Fatalf("cut at %d and %d: %q %s", i, j, got, e.broken(TextMax))
			}
		}
	}
}

// TestEditJoins: what an edit puts side by side may join to one character: the caret is never inside it.
func TestEditJoins(t *testing.T) {
	var e edit
	e.insert("e\u0301x", TextMax)
	e.at = 0
	e.insert("👩\u200d", TextMax) // a joiner before a letter
	e.at = e.n
	e.insert("👩\u200d", TextMax)
	e.insert("👧", TextMax)
	if e.at != e.n || e.broken(TextMax) != "" {
		t.Errorf("%d of %d, %s", e.at, e.n, e.broken(TextMax))
	}
	e.remove(e.before(e.at), e.at)
	if got := string(e.text()); got != "👩\u200de\u0301x" {
		t.Errorf("a family is not one character: %q", got)
	}
	e = edit{}
	e.insert("🇷🇸🇫🇷", TextMax)
	e.at = 0
	e.insert("🇩", TextMax) // the flags pair anew
	if s := e.broken(TextMax); s != "" {
		t.Error(s)
	}
	e = edit{}
	e.insert("🇷x🇸", TextMax) // half flags apart, joined as x goes
	e.at = 5
	if e.remove(e.before(e.at), e.at); e.broken(TextMax) != "" || e.at != 8 {
		t.Errorf("%s, at %d", e.broken(TextMax), e.at)
	}
}

func TestEditFull(t *testing.T) {
	var e edit
	if e.insert(strings.Repeat("é", 4), 7) || string(e.text()) != "ééé" || e.at != 6 {
		t.Errorf("%q at %d", e.text(), e.at)
	}
	if e.insert("é", 7) || !e.insert("a", 7) || e.n != 7 {
		t.Errorf("%q", e.text())
	}
	e = edit{}
	if e.insert(strings.Repeat("x", 5000), TextMax) || e.n != TextMax {
		t.Error(e.n)
	}
}

// TestEditLimit: at the limit a character is taken whole or not at all, and nothing of a paste after what did not fit.
func TestEditLimit(t *testing.T) {
	const family = "👩\u200d👩\u200d👧"
	for _, c := range []struct {
		max    int
		pieces []string
		want   string
	}{
		{4, []string{"abc", "é", "x"}, "abc"},
		{4, []string{"abc\xc3", "\xa9x"}, "abc"},
		{4, []string{"abc", "é", "\n", "x\n"}, "abc"},
		{4, []string{"abcd\n"}, "abcd"},
		{4, []string{"abcd", "\n", "x"}, "abcd"},
		{10, []string{family}, ""},
		{10, []string{"a" + family + "b"}, "a"},
		{12, []string{"ab👩", "\u200d👩\u200d", "👧"}, "ab"},
		{2, []string{"ae\u0301"}, "a"},
		{2, []string{"ae", "\u0301"}, "a"},
		{12, []string{"🇷🇸🇫🇷"}, "🇷🇸"},
		{18, []string{family, "x"}, family},
	} {
		var e edit
		all := true
		in := func(k term.Kind, s string) {
			_, ok := e.input(term.Event{Kind: k, Data: []byte(s)}, c.max)
			all = all && ok
		}
		in(term.KindPasteStart, "")
		for _, p := range c.pieces {
			in(term.KindPaste, p)
		}
		in(term.KindPasteEnd, "")
		whole := c.want == strings.TrimSuffix(strings.Join(c.pieces, ""), "\n")
		if got := string(e.text()); got != c.want || all != whole || e.broken(c.max) != "" {
			t.Errorf("%d, %q: %q (all %v) %s, want %q", c.max, c.pieces, got, all, e.broken(c.max), c.want)
		}
		if e.input(term.Event{Kind: term.KindPasteStart}, 40); !e.paste([]byte("next"), 40) {
			t.Error("the next paste is dropped too")
		}
	}
	var e edit // typed, not pasted: what was there stays
	e.insert("ae", 2)
	if e.insert("\u0301", 2) || string(e.text()) != "ae" {
		t.Errorf("%q", e.text())
	}
}

// TestEditUnseen: marks that turn the direction and spaces of no width are left out; joiners inside a character are kept.
func TestEditUnseen(t *testing.T) {
	var e edit
	e.insert("a\u202eb\u2066c\u200bd\u00ad\u2060\ufeff\u200e\u061c👩\u200d👧می\u200cخواهم", TextMax)
	if got := string(e.text()); got != "abcd👩\u200d👧می\u200cخواهم" {
		t.Errorf("%q", got)
	}
}

// TestEditBreaks: words of Khmer keep what parts them.
func TestEditBreaks(t *testing.T) {
	var e edit
	e.insert("ក\u200bខ pay\u200bpal", TextMax)
	if got := string(e.text()); got != "ក\u200bខ paypal" {
		t.Errorf("%+q", got)
	}
}

func TestEditWords(t *testing.T) {
	var e edit
	e.insert("one  two-три, 4", TextMax)
	var left, right []int
	for e.at > 0 {
		e.at = e.wordLeft()
		left = append(left, e.at)
	}
	for e.at < e.n {
		e.at = e.wordRight()
		right = append(right, e.at)
	}
	if !equalInts(left, []int{17, 9, 5, 0}) || !equalInts(right, []int{3, 8, 15, 18}) {
		t.Errorf("left %v, right %v", left, right)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// FuzzEdit: whatever is typed, pasted and removed, the text is text, within its limit, the caret between two characters,
// nothing removed left in the buffer, and what is seen has the caret in it.
func FuzzEdit(f *testing.F) {
	f.Add([]byte("\x00abc\x01\x02\x03d\x04"), uint8(20), false)
	f.Add([]byte("\x00é\xcc\x81👩\xe2\x80\x8d👧🇷🇸\x02\x02\x05\x06"), uint8(3), true)
	f.Add([]byte("\x09\r\n中文\x08\x0a\x0b\x07x\x03"), uint8(8), false)
	f.Fuzz(func(t *testing.T, ops []byte, room uint8, secret bool) {
		ops = ops[:min(len(ops), 400)] // each is checked against all of the text
		w := Text{Max: 200, Secret: secret}
		e := &w.e
		e.secret = secret
		if room&128 != 0 { // one long paste
			e.input(term.Event{Kind: term.KindPasteStart}, w.max())
			defer e.input(term.Event{Kind: term.KindPasteEnd}, w.max())
		}
		for i := 0; i < len(ops); i++ {
			switch op := ops[i]; op {
			case 0:
				e.at = 0
			case 1:
				e.at = e.before(e.at)
			case 2:
				e.at = e.after(e.at)
			case 3:
				e.remove(e.before(e.at), e.at)
			case 4:
				e.remove(e.at, e.after(e.at))
			case 5:
				e.do(textWordLeft, secret)
			case 6:
				e.do(textWordRight, secret)
			case 7:
				e.do(textWordBack, secret)
			case 8:
				e.at = e.n
			case 11:
				e.remove(0, e.at)
			default: // a piece of up to 9 bytes, cut anywhere
				k := min(i+1+int(op%9), len(ops))
				e.paste(ops[i:k], w.max())
				i = k - 1
			}
			if s := e.broken(200); s != "" {
				t.Fatalf("%s: %q at %d after %q", s, e.text(), e.at, ops[:min(i+1, len(ops))])
			}
			n := int(room%40) + 2
			if i%3 == 0 { // not drawn after every change
				continue
			}
			e.off = e.scroll(n)
			if c := e.cells(min(e.off, e.at), e.at); e.off > e.at || c > n || !bounds(string(e.text()))[e.off] {
				t.Fatalf("the caret is not seen: %q from %d, at %d, %d cells of %d", e.text(), e.off, e.at, c, n)
			}
		}
	})
}

// TestEditOff: the first byte shown is a place in the text after every change, drawn or not.
func TestEditOff(t *testing.T) {
	var e edit
	e.insert(strings.Repeat("中x", 20), TextMax)
	e.off = e.scroll(9)
	if e.remove(0, e.n); e.broken(TextMax) != "" || e.off != 0 {
		t.Errorf("erased: from %d, %s", e.off, e.broken(TextMax))
	}
	e.insert("👩👧", TextMax)
	e.off, e.at = 4, 4
	if e.insert("\u200d", TextMax); e.broken(TextMax) != "" { // the two are one now
		t.Error(e.broken(TextMax))
	}
}

// TestEditBreakCells: a break takes no cell, whatever part of the text is counted or drawn.
func TestEditBreakCells(t *testing.T) {
	var e edit
	e.insert("x\u200bខ\u200by", TextMax)
	if n := len(e.text()); n != 11 || e.cells(0, 4) != 1 || e.cells(1, 4) != 0 || e.cells(7, 10) != 0 || e.cells(0, n) != 3 {
		t.Errorf("%d bytes: %d, %d, %d, %d cells", n, e.cells(0, 4), e.cells(1, 4), e.cells(7, 10), e.cells(0, n))
	}
	e = edit{}
	if e.insert("\u200d", TextMax); e.cells(0, 3) != 1 { // a joiner of nothing: a '?'
		t.Errorf("%d cells", e.cells(0, 3))
	}
	e = edit{}
	e.insert("ក\u200bxyz", TextMax)
	s := draw.NewScreen(12, 1)
	f := Frame{S: s, W: 12, H: 1, Look: Look{Theme: &Dark, Glyphs: &Unicode}}
	if e.draw(&f, 0, 0, 4, "", ""); !strings.HasPrefix(rows(s), "xyz") {
		t.Errorf("from %d: %q", e.off, rows(s))
	}
}
