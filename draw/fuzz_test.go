package draw

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/develroads/iskra/internal/unseen"
)

func fuzzSeeds(f *testing.F) {
	for _, s := range samples {
		f.Add([]byte(s))
	}
	f.Add([]byte("\U0001F1E6\U0001F1E8\U0001F1E9‍́️︎\r\n\x00\x9b\xc2\x9b\xe0\x80"))
	f.Add([]byte("क्ष각؀١"))
}

// FuzzWidth: the cluster walk over any bytes (a host's names, a container's lines): clusters cover the input in
// order, each 1 byte at least, widths 0-2; Width is their sum; Fit never cuts a cluster nor passes its width;
// AppendText's output is valid UTF-8 with no control byte, and as wide as SafeWidth says.
func FuzzWidth(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		s := string(b)
		sum := 0
		var ends []int
		for i := 0; i < len(s); {
			n, w, _ := Next(s[i:])
			if n < 1 || i+n > len(s) || w < 0 || w > 2 {
				t.Fatalf("Next(%q) = %d, %d", s[i:], n, w)
			}
			i += n
			sum += w
			ends = append(ends, i)
		}
		if Width(s) != sum {
			t.Fatalf("Width %d, the clusters' %d", Width(s), sum)
		}
		for w := 0; w <= sum+1; w += 1 + sum/7 {
			n, used := Fit(s, w)
			if used > w || n > len(s) {
				t.Fatalf("Fit(%d) = %d, %d", w, n, used)
			}
			ok := n == 0
			for _, e := range ends {
				ok = ok || e == n
			}
			if !ok {
				t.Fatalf("Fit(%d) cut a cluster at %d", w, n)
			}
		}
		out, used := AppendText(nil, s, 1<<30)
		if !utf8.Valid(out) {
			t.Fatalf("AppendText not UTF-8: %q", out)
		}
		for i, r := range string(out) { // a joiner's letter may be drawn as a '?' itself, for what follows it
			if !unseen.Plain(r) && !unseen.Kept(string(out), i, r) && !(r&^1 == 0x200c && strings.HasPrefix(string(out)[i+3:], "?")) {
				t.Fatalf("%U hidden: %+q", r, out)
			}
		}
		shown := string(out) == s // nothing in it is a '?'
		for w := 1; w < 4; w++ {  // cut in rows, it takes the same cells, and what is shown is
			for rest := s; rest != ""; {
				n, used := SafeFit(rest, w)
				if n == 0 {
					n, used, _ = Next(rest)
				}
				if got := SafeWidth(rest[:n]); got > max(w, used) {
					t.Fatalf("SafeFit(%+q, %d) = %d, %d, which takes %d", rest, w, n, used, got)
				}
				if one, _, _ := Next(rest); shown && one < n {
					if row, _ := AppendText(nil, rest[:n], w); string(row) != rest[:n] {
						t.Fatalf("a row of %d cells of %+q: %+q", w, s, row)
					}
				}
				rest = rest[n:]
			}
		}
		for _, r := range string(out) {
			if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
				t.Fatalf("a control %U written: %q", r, out)
			}
		}
		if used != SafeWidth(s) {
			t.Fatalf("AppendText %d cells, SafeWidth %d", used, SafeWidth(s))
		}
	})
}

// FuzzRender: any bytes drawn as text, anywhere, in turn with other frames: the terminal shows exactly the grid
// (full, inline, and full as wide as the terminal: its last column written), and an unchanged frame writes nothing.
func FuzzRender(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		for mode := 0; mode < 3; mode++ {
			inline := mode == 1
			s := NewScreen(24, 4)
			v := newVT(25, 6)
			if mode == 2 {
				v = newVT(24, 6)
				v.lastOK = true
			}
			if inline {
				s.inline = true
				s.rows, s.shown, s.cy = 0, 0, 0
				s.Resize(24, 4)
			}
			for f := 0; f < 4; f++ {
				if f == 2 {
					s.Clear()
				}
				x, y := 0, 0
				if len(b) > f {
					x, y = int(b[f]%30)-3, int(b[f]/30)%4
				}
				s.Text(x, y, string(b), Style{Fg: Color(f) | colorPalette, Attr: Attr(f)})
				s.Fill(x+5, (y+1)%4, f+2, string(b[min(f, len(b)):min(f+4, len(b))]), Style{})
				v.Write(s.AppendRender(nil))
				if v.err != nil {
					t.Fatal(v.err)
				}
				for r := 0; r < 4; r++ {
					if err := v.matches(s, r, r); err != nil {
						t.Fatalf("inline %v frame %d: %v", inline, f, err)
					}
				}
				if out := s.AppendRender(nil); len(out) != 0 {
					t.Fatalf("an unchanged frame wrote %q", out)
				}
			}
		}
	})
}
