package term

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/develroads/iskra/internal/unseen"
)

func TestSanitize(t *testing.T) {
	for _, v := range []struct {
		in   string
		k    Keep
		want string
	}{
		{"plain text: ok", 0, "plain text: ok"},
		{"é 日本 😀  ", 0, "é 日本 😀  "},
		{"\x1b]0;owned\a", 0, "?]0;owned?"},                     // a log line retitling the window
		{"\x1b]52;c;cm0gLXJmIH4=\a", 0, "?]52;c;cm0gLXJmIH4=?"}, // the clipboard
		{"a\x1b[2J\x1b[Hb", 0, "a?[2J?[Hb"},                     // clear and home
		{"\x9b31m", 0, "?31m"},                                  // 8-bit CSI, no UTF-8
		{"\u009b31m", 0, "?31m"},                                // C1 as UTF-8
		{"\u0085\u008d\u009c\u009f", 0, "????"},
		{"a\rb\x07\x08\x7f", 0, "a?b???"},
		{"a\tb\nc", 0, "a?b?c"},
		{"a\tb\nc\r", Tab | Newline, "a\tb\nc?"},
		{"x‮y⁦z⁩‪", 0, "x?y?z??"},                                   // bidi overrides and isolates
		{"pay\u200bpal\u2060 x\ufeff y\u00ad", 0, "pay?pal? x? y?"}, // nobody sees them
		{"می\u200cخواهم 👩\u200d🚀 ❤\ufe0f a\u200d", 0, "می\u200cخواهم 👩\u200d🚀 ❤\ufe0f a?"},
		{"\u200e-1 27\u200f/12 pay\u200epal", 0, "-1 27/12 pay?pal"}, // marks of direction, dropped but inside a word
		{"\u200e-1", ASCII, "-1"},
		{"ក\u200b\x1b[0m\u200bខ", Strip, "ក\u200b?ខ"}, // what follows a sequence is no beginning
		{"hi\U000e0068\U000e0069", 0, "hi??"},         // tags: words that only a language model reads
		{"1\x1b[0m\ufe0f\u20e3", Strip, "1?\u20e3"},   // what is dropped is nothing to stand on
		{"\x1b[1\ufe0f\u20e3", Strip, "?\u20e3"},      // nor is a sequence's own end
		{"ب\u200d\x1b[0m\u200d", Strip, "ب\u200d?"},   // nor does it part two joiners
		{"\xff\xfe\xc3", 0, "???"},
		{"\xed\xa0\x80", 0, "???"}, // a surrogate's encoding: not UTF-8
		{"\x1b[31mred\x1b[0m done", Strip, "red done"},
		{"\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\", Strip, "link"},
		{"\x1b]0;t\a!", Strip, "!"},
		{"\x1bPq#0;2;0;0;0\x1b\\s", Strip, "s"},
		{"a\x1b", Strip, "a"},
		{"a\x1b[12", Strip, "a"},
		{"a\x1b[1\nb", Strip | Newline, "a\nb"},
		{"a\x1b(Bb", Strip, "ab"},
		{"a\x1b\x01b", Strip, "a?b"},
		{"\x1b]0;\x1b[31m", Strip, ""},
		{"ě2J é\x9b", ASCII, "?2J ??"}, // U+011B is c4 9b: 0x9b is CSI to an 8-bit terminal
		{"ok\tě\x1b[1m", ASCII | Strip | Tab, "ok\t?"},
	} {
		if got := string(AppendSafeString(nil, v.in, v.k)); got != v.want {
			t.Errorf("%q %d: %q, want %q", v.in, v.k, got, v.want)
		}
		if got := string(AppendSafe([]byte("p:"), []byte(v.in), v.k)); got != "p:"+v.want {
			t.Errorf("%q: AppendSafe %q", v.in, got)
		}
	}
}

const flags = "\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f\U0001f3f4\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f" +
	"\U0001f3f4\U000e0067\U000e0062\U000e0077\U000e006c\U000e0073\U000e007f"

// hidden is a character that nobody sees, by the unicode package's tables.
func hidden(r rune) bool {
	return unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) || r == 0x2028 || r == 0x2029 ||
		unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r)
}

func isMark(r rune) bool { return r == 0x200e || r == 0x200f || r == 0x61c }

// checkSafe: nothing in out can change a terminal's state, and what nobody sees is in its places alone: a joiner, a break between words or
// one selector beside a character that is seen, two of one kind at most, a joiner after a selector, the tags of a whole flag.
func checkSafe(t *testing.T, in, out []byte, k Keep) {
	t.Helper()
	if !utf8.Valid(out) {
		t.Fatalf("%q: output not UTF-8: %q", in, out)
	}
	text := string(out)
	for _, f := range strings.Split(flags, "\U0001f3f4") {
		text = strings.ReplaceAll(text, "\U0001f3f4"+f, "F")
	}
	selector := func(r rune) bool { return unicode.Is(unicode.Variation_Selector, r) }
	all := []rune(text)
	at := func(i int) rune {
		if i < 0 || i >= len(all) {
			return 0
		}
		return all[i]
	}
	latin := func(r rune) bool { return r < 0x590 }
	for i, r := range all {
		if hidden(r) {
			last, next, bad := at(i-1), at(i+1), true
			switch {
			case r == 0x200b || r == 0x200c || r == 0x200d:
				bad = last == r && at(i-2) == r || last != r && hidden(last) && !(r != 0x200b && selector(last)) || last != r && next != r && latin(last) && latin(next)
			case r == 0x180e:
				bad = !unicode.In(last, unicode.Mongolian)
			case selector(r):
				bad = last == 0 || hidden(last) || last < 0x80 && (r != 0xfe0e && r != 0xfe0f || next != 0x20e3)
			}
			if bad {
				t.Fatalf("%+q: %U kept in %+q", in, r, out)
			}
		}
		switch {
		case r == '\t' && k&Tab != 0, r == '\n' && k&Newline != 0:
		case r < 0x20, r >= 0x7f && r < 0xa0:
			t.Fatalf("%q: %U kept in %q", in, r, out)
		}
	}
}

// TestSanitizeEach: each character by itself, between two Latin letters.
func TestSanitizeEach(t *testing.T) {
	var b []byte
	for r := rune(0x80); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		want := "a" + string(r) + "b"
		if r < 0xa0 || hidden(r) {
			want = "a?b"
		}
		if b = AppendSafeString(b[:0], "a"+string(r)+"b", 0); string(b) != want {
			t.Errorf("%U: %+q", r, b)
		}
	}
}

// TestSanitizeCLDR: the numbers, the dates and the names that systems write lose nothing but their marks of direction.
func TestSanitizeCLDR(t *testing.T) {
	b, err := os.ReadFile("../internal/unseen/testdata/cldr.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l[0] == '#' {
			continue
		}
		s, err := strconv.Unquote(`"` + l[strings.LastIndexByte(l, '\t')+1:] + `"`)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(AppendSafeString(nil, s, 0)), strings.NewReplacer("\u200e", "", "\u200f", "", "\u061c", "").Replace(s); got != want {
			t.Errorf("%+q: %+q", s, got)
		}
	}
}

func FuzzSanitize(f *testing.F) {
	for _, s := range []string{"", "a", "\x1b[31mx", "\x1b]0;t\a", "\x9b", "\u009b", "‮", "\xff", "a\tb\nc\r",
		"\x1bP+q\x1b\\", "é😀", "\x1b", "\x1b[", "\x1b]", "a\u200b\u2060\ufeff\u00ad", "ب\u200d\u200c❤\ufe0f\u200d🔥\ufe0e\ufe0f1\ufe0f\u20e3",
		"\U0001f3f4\U000e0067\U000e0062\U000e0077\U000e006c\U000e0073\U000e007f\U000e0068\u3164", "葛\U000e0100\u1820\u180b\u200d",
		"\u200e-1 \u061c-١ a\u200fb 27\u200f/12", "ក\u200bខ\u200b\u200bx 2\u200cن", "ᠠ\u180eᠠ…\ufe00", "\u187a\u180e"} {
		f.Add([]byte(s), uint8(0))
		f.Add([]byte(s), uint8(Strip|Tab|Newline))
		f.Add([]byte(s), uint8(ASCII))
	}
	f.Fuzz(func(t *testing.T, in []byte, k uint8) {
		keep := Keep(k) & (Tab | Newline | Strip | ASCII)
		out := AppendSafe(nil, in, keep)
		checkSafe(t, in, out, keep)
		if keep&ASCII != 0 {
			for _, c := range out {
				if c >= 0x80 {
					t.Fatalf("%q: ASCII kept %#x", in, c)
				}
			}
		}
		// the safe is unchanged by a second pass (without Strip: nothing left to strip; with it, no ESC is left)
		if again := AppendSafe(nil, out, keep); !bytes.Equal(again, out) {
			t.Fatalf("%q: not stable: %q then %q", in, out, again)
		}
		// without Strip, each rune is kept or becomes one '?', but for marks of direction, which may be left out
		if n := utf8.RuneCount(in); keep&Strip == 0 {
			marks := 0
			for _, r := range string(in) {
				if isMark(r) {
					marks++
				}
			}
			if o := utf8.RuneCount(out); o > n || o < n-marks {
				t.Fatalf("%q: %d runes in, %d of them marks, %d out", in, n, marks, o)
			}
		}
		// text that is safe already is kept whole
		if keep&(Strip|ASCII) == 0 && utf8.Valid(in) {
			safe := true
			for i, r := range string(in) {
				if r < 0x20 && !(r == '\t' && keep&Tab != 0 || r == '\n' && keep&Newline != 0) ||
					r >= 0x7f && r < 0xa0 || hidden(r) && !unseen.Kept(string(in), i, r) {
					safe = false
				}
			}
			if safe && !bytes.Equal(out, in) {
				t.Fatalf("%q changed to %q", in, out)
			}
		}
		// the string form is the same
		if s := AppendSafeString(nil, string(in), keep); !bytes.Equal(s, out) {
			t.Fatalf("%q: AppendSafeString %q, AppendSafe %q", in, s, out)
		}
	})
}
