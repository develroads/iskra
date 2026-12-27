package draw

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestGraphemeBreak holds Next to the Unicode's own cases (testdata/GraphemeBreakTest.txt, the version of tables.go):
// every boundary where the file puts ÷, none where it puts ×.
func TestGraphemeBreak(t *testing.T) {
	f, err := os.Open("testdata/GraphemeBreakTest.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		l := sc.Text()
		if i := strings.IndexByte(l, '#'); i >= 0 {
			l = l[:i]
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		var s strings.Builder
		var want []int // the clusters' lengths
		cur := 0
		for _, w := range strings.Fields(l) {
			switch w {
			case "÷":
				if cur > 0 {
					want = append(want, cur)
				}
				cur = 0
			case "×":
			default:
				v, err := strconv.ParseUint(w, 16, 32)
				if err != nil {
					t.Fatal(w)
				}
				k := s.Len()
				s.WriteRune(rune(v))
				cur += s.Len() - k
			}
		}
		str := s.String()
		var got []int
		for i := 0; i < len(str); {
			k, _, _ := Next(str[i:])
			got = append(got, k)
			i += k
		}
		if !equal(got, want) {
			t.Errorf("%s: clusters %v, want %v", strings.TrimSpace(l), got, want)
		}
		n++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if n < 500 {
		t.Fatalf("%d cases read", n)
	}
}

func equal(a, b []int) bool {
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

// TestWidths: the cells a cluster takes, and which of them terminals disagree on.
func TestWidths(t *testing.T) {
	for _, v := range []struct {
		s         string
		w         int
		uncertain bool
	}{
		{"a", 1, false},
		{"é", 1, false},       // precomposed
		{"e\u0301", 1, false}, // e and a combining acute: one cluster
		{"\u0301", 0, false},  // a mark with no base draws nothing
		{"中", 2, false},
		{"ｱ", 1, false}, // halfwidth katakana
		{"Ａ", 2, false}, // fullwidth A
		{"한", 2, true},  // a Hangul syllable
		{"각", 2, true},
		{"😀", 2, false},
		{"👍🏽", 2, true},                             // a modifier
		{"👨\u200d👩\u200d👧", 2, true},                // a ZWJ family
		{"🇷🇸", 2, true},                             // a flag
		{"🇷", 1, true},                              // a lone regional indicator
		{"❤", 1, false},                             // text presentation by default
		{"❤\ufe0f", 2, true},                        // VS16
		{"\u231a\ufe0e", 2, true},                   // VS15 on a wide base: still 2
		{"·", 1, false},                             // East Asian Ambiguous: 1
		{"\x1b", 0, false},                          // a control
		{"\r\n", 0, false},                          //
		{"\xff", 1, false},                          // invalid: drawn as U+FFFD
		{"क\u094dष", 1, false},                      // GB9c: a conjunct is one cluster
		{"\u0600١", 1, false},                       // a Prepend joins what follows
		{"\u200b", 0, false},                        // zero-width space (a Control)
		{"\u3000", 2, false},                        // ideographic space
		{"\U0001F1E6\U0001F1E8\U0001F1E9", 2, true}, // a pair, then a lone one (two clusters)
	} {
		n, w, u := Next(v.s)
		if v.s == "\U0001F1E6\U0001F1E8\U0001F1E9" {
			if n != 8 {
				t.Errorf("%q: %d bytes", v.s, n)
			}
		} else if n != len(v.s) {
			t.Errorf("%q: %d of %d bytes", v.s, n, len(v.s))
		}
		if w != v.w || u != v.uncertain {
			t.Errorf("%q: width %d uncertain %v, want %d %v", v.s, w, u, v.w, v.uncertain)
		}
	}
	if w := Width("ferry 中文 😀 e\u0301!"); w != 6+5+3+2 {
		t.Errorf("Width %d", w)
	}
	if n, used := Fit("ab中c", 3); n != 2 || used != 2 {
		t.Errorf("Fit %d %d", n, used)
	}
}
