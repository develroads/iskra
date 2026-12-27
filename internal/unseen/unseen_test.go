package unseen

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// TestPlain: every code point against the tables of the unicode package, which has Default_Ignorable_Code_Point only in parts.
func TestPlain(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		marks := r >= 0xfff9 && r <= 0xfffb
		seen := unicode.Is(unicode.Prepended_Concatenation_Mark, r)
		hidden := unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || unicode.Is(unicode.Variation_Selector, r) ||
			unicode.Is(unicode.Cf, r) && !seen || marks || r == 0x2028 || r == 0x2029
		if want := !hidden && !unicode.IsControl(r); Plain(r) != want {
			t.Errorf("%U: %v, want %v", r, !want, want)
		}
	}
}

func shown(s string) string {
	var b []byte
	for i, r := range s {
		if Plain(r) || Kept(s, i, r) {
			b = utf8.AppendRune(b, r)
		} else if !Dropped(s, i, r) {
			b = append(b, '?')
		}
	}
	return string(b)
}

const (
	wales = "\U0001f3f4\U000e0067\U000e0062\U000e0077\U000e006c\U000e0073\U000e007f"
	texas = "\U0001f3f4\U000e0075\U000e0073\U000e0074\U000e0078\U000e007f"
)

// honest are texts that are shown as they are.
var honest = []string{
	"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u0dc1\u0dca\u200d\u0dbb\u0dd3", "\u0915\u094d\u200d\u0937", // Persian, Sinhala, Hindi
	"2\u200c\u0646\u0641\u0631\u0647", "Google\u200c\u0647\u0627", "\u0627\u06cc\u200cX", // Persian beside a digit and a Latin letter
	"\u1780\u200b\u1781 a\u200b\u1780 \u1780\u200b(", "\u0e01\u200b\u0e02", "\u0e81\u200b\u0e82", "\u1000\u200b\u1001", // words of Khmer, Thai, Lao, Burmese
	"\u200b\u1780", "\u200d\u0dbb", // a piece of a longer text
	"\u1780\u200b\u200b\u1781", "\u0d05\u200c\u200c", // two, as some write
	"\U0001f469\u200d\U0001f467", "\U0001f469\U0001f3fd\u200d\U0001f680", "\u2764\ufe0f\u200d\U0001f525", "\U0001f3f3\ufe0f\u200d\U0001f308",
	"\U0001f3f4\u200d\u2620\ufe0f", "\u26d3\ufe0f\u200d\U0001f4a5",
	"1\ufe0f\u20e3 #\ufe0f\u20e3", "\u00a9\ufe0f \u203c\ufe0f \u3297\ufe0f \u2194\ufe0f", "\u2603\ufe0e",
	"\u845b\U000e0100\u57ce \u4e0d\ufe00", "\u2229\ufe00", "\u1000\ufe00", "\u2018\ufe01", "\U00013091\ufe00", "\U0001d49c\ufe01", "\u3001\ufe01",
	"\u1820\u180b\u1821\u200d", "\u182a\u180e\u1820", // Mongolian
	"(\u200b\u19e0 (\u200b\ua9e0 (\u200b\uaa60",                                                          // more of Khmer and Burmese
	"\ua8b5\u200d \ufb2a\u200c \ufe8f\u200d \U00011013\u200d \U0001e900\u200c", "\u2764\u200d\U0001f525", // other scripts with joiners
	wales, "a" + wales + wales + "b", "\u0600\u06dd123",
}

func TestHonest(t *testing.T) {
	for _, s := range honest {
		if got := shown(s); got != s {
			t.Errorf("%+q: %+q", s, got)
		}
		if In(s, 0, len(s)) {
			t.Errorf("%+q hides something", s)
		}
	}
}

// TestCLDR: the numbers, the dates and the names that systems write lose nothing but their marks of direction.
func TestCLDR(t *testing.T) {
	b, err := os.ReadFile("testdata/cldr.txt")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l[0] == '#' {
			continue
		}
		s, err := strconv.Unquote(`"` + l[strings.LastIndexByte(l, '\t')+1:] + `"`)
		if err != nil {
			t.Fatal(err)
		}
		n++
		if got, want := shown(s), strings.NewReplacer("\u200e", "", "\u200f", "", "\u061c", "").Replace(s); got != want {
			t.Errorf("%+q: %+q", s, got)
		}
	}
	if n < 200 {
		t.Errorf("%d texts", n)
	}
}

func TestHidden(t *testing.T) {
	for _, v := range [][2]string{
		{"pay\u200bpal\u2060\ufeff\u00ad\u034f", "pay?pal????"},
		{"pay\u200dpal\u200c \u0430\u200d", "pay?pal? \u0430?"},
		{"\u200d\ufe0f", "??"}, {"\u200bpay", "?pay"},
		{"\u65e5\u200d\u672c\u200b\u3164\u115f\u1160\uffa0", "\u65e5?\u672c?????"},
		// marks of direction: left out, but inside a word or a number from left to right
		{"\u200e-1 \u061c-\u0661 \u200f\u200e-1,234.50\u00a0\u200f\u20aa 27\u200f/12", "-1 -\u0661 -1,234.50\u00a0\u20aa 27/12"},
		{"pay\u200epal 1\u200f2 \u00e9\u061cx \u65e5\u200e\u672c", "pay?pal 1?2 \u00e9?x \u65e5?\u672c"},
		{"pay\u200e\u200f\u200epal", "pay???pal"}, {"\u0628\u200fx x\u200f \u05d0\u200e\u05d1", "\u0628x x \u05d0\u05d1"},
		{" " + strings.Repeat("\u200e", 3*most) + " ", " " + "????????? "},
		{"\u202e\u2066\u206a\u2028\u2029", "?????"},
		{"\ufff9a\ufffab\ufffb\u17b4\U00013430", "?a?b???"},
		{"\u180e\u1820", "?\u1820"}, {"a\u180eb \u180e\u1820 \u1820\u180e\u180e", "a?b ?\u1820 \u1820\u180e?"},
		{"a\ufe0f1\ufe0f web1\ufe0e\u00e9\ufe0f", "a?1? web1?\u00e9?"},
		{"1\ufe00\u20e3 a\ufe0f\u20e3 5\u200c\u061c", "1?\u20e3 a?\u20e3 5?"},
		{"\u2500\ufe00\u2026\ufe01\u2022\ufe0f\u2192\ufe0e\u2010\ufe00 \u2500\U000e0141", "\u2500?\u2026?\u2022?\u2192?\u2010? \u2500?"}, // no variants of these
		{"\u2764\ufe00 \u2229\ufe01 \u2229\ufe0f \u2229\U000e0100 \u845b\ufe03 \u845b\ufe0f", "\u2764? \u2229? \u2229? \u2229? \u845b? \u845b?"},
		{"\u2764\ufe0f\ufe0e\ufe01\U000e0100 \u845b\U000e0100\U000e0101", "\u2764\ufe0f??? \u845b\U000e0100?"},
		{"\u0628\u200d\u200c\u200d\u200d", "\u0628\u200d???"}, {"\u0628\u200c\u200c\u200c", "\u0628\u200c\u200c?"}, // bits hidden in joiners
		{"\u1780\u200b\u200c\u1780 \u0628\u200c\u200b\u0e01", "\u1780\u200b?\u1780 \u0628\u200c?\u0e01"},
		{"\u2500\u200d\U0001f525 \u2764\u200c", "\u2500?\U0001f525 \u2764?"},
		{"a\ufe0f\u200d", "a??"}, {"\u200b\ufe0f\u200d", "???"}, // a selector that is not kept holds no joiner
		{"\u1820\u180b\u180c a\u180b", "\u1820\u180b? a?"}, {"\u187a\u180e\u1879\u180b \u1880\u180b", "\u187a?\u1879? \u1880\u180b"}, // no letters yet
		{texas, "\U0001f3f4?????"}, {wales[:len(wales)-4], "\U0001f3f4?????"}, // no such flag; a flag cut short
		{wales[:len(wales)-4] + "\U000c007f", "\U0001f3f4?????\U000c007f"}, // its last is no tag
		{wales + "\U000e0068\U000e0069\U000e007f", wales + "???"},          // more after a flag
		{"hi\U000e0068\U000e0069\U000e0001\U000e0fff", "hi????"},           // hidden words
		{"\U0001bca0\U0001d173\ufff0", "???"},
	} {
		if got := shown(v[0]); got != v[1] {
			t.Errorf("%+q: %+q, want %+q", v[0], got, v[1])
		}
		if !In(v[0], 0, len(v[0])) {
			t.Errorf("%+q: nothing found", v[0])
		}
	}
}

// TestVariants: each character that Unicode has variants of, against a count of them made apart from the table.
func TestVariants(t *testing.T) {
	n, emoji := 0, 0
	for b := rune(0x80); b < 0x20000; b++ {
		if within(ideographs, b) {
			continue
		}
		for r := rune(0xfe00); r <= 0xfe0f; r++ {
			if !Kept(string(b)+string(r), len(string(b)), r) {
				continue
			}
			if n++; r >= 0xfe0e {
				emoji++
			}
		}
	}
	if n != 1008 || emoji != 718 {
		t.Errorf("%d variants, %d of them of emoji", n, emoji)
	}
}
