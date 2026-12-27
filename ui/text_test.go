package ui_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"unsafe"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

func noSpaces(s string) error {
	if strings.Contains(s, " ") {
		return errors.New("No spaces. Try " + strings.ReplaceAll(s, " ", "-"))
	}
	return nil
}

func TestTextKeys(t *testing.T) {
	const left, right = term.KeyLeft, term.KeyRight
	for _, c := range []struct {
		name string
		do   func(s *testkit.Stage)
		want string
		x    int // the caret's column
	}{
		{"typed", func(s *testkit.Stage) { s.Type("né中") }, "né中", 7},
		{"moved by characters", func(s *testkit.Stage) { s.Type("a中b"); s.Key(left); s.Key(left); s.Type("x") }, "ax中b", 5},
		{"a character of many runes", func(s *testkit.Stage) { s.Paste("a👩‍👩‍👧b"); s.Key(left); s.Key(term.KeyBackspace) }, "ab", 4},
		{"home, end, delete", func(s *testkit.Stage) {
			s.Type("abc")
			s.Key(term.KeyHome)
			s.Key(term.KeyDelete)
			s.Key(term.KeyEnd)
			s.Type("d")
		}, "bcd", 6},
		{"by words", func(s *testkit.Stage) {
			s.Type("one two")
			s.Key(left, term.ModAlt)
			s.Type("x")
			s.Key(right, term.ModCtrl)
		}, "one xtwo", 11},
		{"a word out", func(s *testkit.Stage) { s.Type("one two"); s.Key('w', term.ModCtrl) }, "one ", 7},
		{"to the start, to the end", func(s *testkit.Stage) {
			s.Type("abcd")
			s.Key(left)
			s.Key(left)
			s.Key('u', term.ModCtrl)
			s.Key(right)
			s.Key('k', term.ModCtrl)
		}, "c", 4},
		{"^H is one character", func(s *testkit.Stage) { s.Type("a bc"); s.Key(term.KeyBackspace, term.ModCtrl) }, "a b", 6},
		{"the keypad", func(s *testkit.Stage) { s.Key(term.KeyKP0 + 7); s.Key(term.KeyKPDecimal); s.Key(term.KeyKPEqual) }, "7.=", 6},
		{"no text", func(s *testkit.Stage) {
			s.Type("a")
			s.Key('x', term.ModAlt)
			s.Key('y', term.ModCtrl)
			s.Key(term.KeyF1)
			s.Event(term.Event{Kind: term.KindKey, Key: 'z', Type: term.Release})
		}, "a", 4},
		{"shift as kitty tells it", func(s *testkit.Stage) {
			s.Event(term.Event{Kind: term.KindKey, Key: 'n', Shifted: 'N', Mod: term.ModShift})
		}, "N", 4},
		{"a paste in pieces", func(s *testkit.Stage) { s.Paste("to\xe4", "\xb8", "\xad\r", "\nken\n") }, "to中 ken", 11},
	} {
		w := &ui.Text{Question: "Name"}
		s := testkit.InPlace(w, 60, 24)
		c.do(s)
		x, y, ok := s.Caret()
		if w.Value() != c.want || x != c.x || y != 1 || !ok {
			t.Errorf("%s: %q, the caret at %d,%d %v; want %q at %d", c.name, w.Value(), x, y, ok, c.want, c.x)
		}
		if row := strings.Split(s.Text(), "\n")[1]; row != strings.TrimRight("│  "+c.want, " ") {
			t.Errorf("%s: %q", c.name, row)
		}
	}
}

func TestTextAnswers(t *testing.T) {
	w := &ui.Text{Question: "Project name", Check: noSpaces}
	s := testkit.InPlace(w, 60, 24)
	s.Type("my app")
	if s.Key(term.KeyEnter) == ui.Finished || !strings.Contains(s.Text(), "▲  Project name\n│  my app\n╰  No spaces. Try my-app\n") {
		t.Fatalf("not refused:\n%s", s.Text())
	}
	s.Type(" x") // asked again at each change
	if !strings.Contains(s.Text(), "Try my-app-x") {
		t.Errorf("%s", s.Text())
	}
	s.Key('w', term.ModCtrl)
	for range 5 {
		s.Key(term.KeyBackspace)
	}
	if !strings.Contains(s.Text(), "◆  Project name") {
		t.Errorf("still refused:\n%s", s.Text())
	}
	if s.Key(term.KeyEnter); s.Result != ui.Finished || s.Text() != "◇  Project name\n│  my\n" {
		t.Errorf("%d:\n%s", s.Result, s.Text())
	}
	if _, _, ok := s.Caret(); ok {
		t.Error("the cursor shown on an answer")
	}
	w.Clear()
	s = testkit.InPlace(w, 60, 24)
	if s.Type("a"); s.Key(term.KeyEscape) != ui.GaveUp || s.Text() != "–  Project name\n│  cancelled\n" {
		t.Errorf("given up:\n%s", s.Text())
	}
}

func TestTextDefault(t *testing.T) {
	w := &ui.Text{Question: "Region", Default: "fra", Hint: "three letters"}
	s := testkit.InPlace(w, 60, 24)
	if !strings.Contains(s.Text(), "│  fra\n") || !strings.Contains(s.Styled(), "mfra") {
		t.Errorf("%q", s.Styled())
	}
	if s.Key(term.KeyEnter); w.Value() != "fra" || len(w.Bytes()) != 0 || !strings.Contains(s.Text(), "│  fra\n") {
		t.Errorf("%q\n%s", w.Value(), s.Text())
	}
	w = &ui.Text{Question: "Region", Hint: "three letters"}
	s = testkit.InPlace(w, 60, 24)
	if !strings.Contains(s.Text(), "three letters") {
		t.Error("no hint")
	}
	if s.Key(term.KeyEnter); w.Value() != "" || strings.Contains(s.Text(), "three") {
		t.Errorf("the hint is an answer: %q\n%s", w.Value(), s.Text())
	}
	// what is shown for nothing typed is told from what was typed, also without colour
	s = testkit.InPlace(&ui.Text{Question: "Region", Default: "fra"}, 60, 24)
	typed := testkit.InPlace(&ui.Text{Question: "Region"}, 60, 24)
	typed.Type("fra")
	for _, st := range []*testkit.Stage{s, typed} {
		st.Color = false
	}
	if s.Styled() == typed.Styled() {
		t.Error("the default looks as if it was typed")
	}
}

func TestTextSuggest(t *testing.T) {
	names := []string{"postgres", "postgis", "redis"}
	w := &ui.Text{Question: "Service", Suggest: func(s string) string {
		for _, n := range names {
			if strings.HasPrefix(n, s) {
				return n
			}
		}
		return "nothing like it"
	}}
	s := testkit.InPlace(w, 60, 24)
	if s.Key(term.KeyTab) != ui.Ignored {
		t.Error("Tab without a suggestion is not passed on")
	}
	s.Type("po")
	if x, _, _ := s.Caret(); x != 5 || !strings.Contains(s.Text(), "│  postgres\n╰  tab complete · enter confirm") || w.Value() != "po" {
		t.Errorf("at %d, %q:\n%s", x, w.Value(), s.Text())
	}
	if s.Key(term.KeyTab); w.Value() != "postgres" || strings.Contains(s.Text(), "tab") {
		t.Errorf("%q\n%s", w.Value(), s.Text())
	}
	s.Key('u', term.ModCtrl)
	s.Type("r")
	s.Key(term.KeyLeft)
	if strings.Contains(s.Text(), "redis") {
		t.Error("shown behind a caret that is not at the end")
	}
	if s.Key(term.KeyTab) != ui.Ignored || w.Value() != "r" || strings.Contains(s.Text(), "tab") {
		t.Errorf("Tab takes what is not shown: %q", w.Value())
	}
	s.Key(term.KeyRight)
	if s.Key(term.KeyRight); w.Value() != "redis" {
		t.Errorf("Right takes it: %q", w.Value())
	}
	s.Key('u', term.ModCtrl)
	s.Type("po")
	if s.Key(term.KeyEnter); w.Value() != "po" || strings.Contains(s.Text(), "postgres") {
		t.Errorf("Enter takes what was only suggested: %q\n%s", w.Value(), s.Text())
	}
}

func TestTextSecret(t *testing.T) {
	const secret = "hunter two"
	asked := 0
	w := &ui.Text{Question: "Token", Secret: true, Default: "do not show", Suggest: func(string) string { asked++; return secret }}
	s := testkit.InPlace(w, 60, 24)
	seen := s.Text()
	s.Paste(secret + "\n")
	seen += s.Text() + s.Styled()
	if !strings.Contains(s.Text(), "│  **********\n") {
		t.Errorf("%s", s.Text())
	}
	s.Key(term.KeyLeft, term.ModAlt)
	if x, _, _ := s.Caret(); x != 3 {
		t.Error("where its words begin is seen")
	}
	s.Key(term.KeyEnter)
	seen += s.Text()
	for _, no := range []string{"hunter", "two", "do not"} {
		if strings.Contains(seen, no) {
			t.Errorf("%q is seen", no)
		}
	}
	if string(w.Bytes()) != secret || asked > 0 || !strings.Contains(s.Text(), "│  ********\n") {
		t.Errorf("%q, suggested %d times:\n%s", w.Bytes(), asked, s.Text())
	}
	kept := w.Bytes()
	if w.Clear(); strings.Trim(string(kept), "\x00") != "" {
		t.Errorf("left: %q", kept)
	}
	for _, end := range []func(){func() { s.Key(term.KeyEscape) }, func() { s.Key('c', term.ModCtrl) }} {
		w.Clear()
		s = testkit.InPlace(w, 60, 24)
		s.Type("abc")
		kept = w.Bytes()
		if end(); strings.Trim(string(kept), "\x00") != "" {
			t.Errorf("given up, left: %q", kept)
		}
	}
}

// TestTextSecretCheck: a secret's Check is given the buffer itself: Clear leaves no copy behind.
func TestTextSecretCheck(t *testing.T) {
	var got string
	w := &ui.Text{Question: "Token", Secret: true, Check: func(s string) error { got = s; return nil }}
	s := testkit.InPlace(w, 60, 24)
	s.Type("abc")
	if s.Key(term.KeyEnter); unsafe.StringData(got) != &w.Bytes()[0] {
		t.Error("a copy")
	}
	if w.Clear(); strings.Trim(got, "\x00") != "" {
		t.Errorf("left: %q", got)
	}
}

// TestTextFullPaste: a paste too long keeps its refusal, whatever pieces it comes in.
func TestTextFullPaste(t *testing.T) {
	w := &ui.Text{Question: "Code", Max: 4}
	s := testkit.InPlace(w, 60, 24)
	if s.Paste("abc", "é", "x"); w.Value() != "abc" || !strings.Contains(s.Text(), "all it takes") {
		t.Errorf("%q\n%s", w.Value(), s.Text())
	}
}

func TestTextFull(t *testing.T) {
	w := &ui.Text{Question: "Code", Max: 4}
	s := testkit.InPlace(w, 60, 24)
	if s.Type("12345"); w.Value() != "1234" || !strings.Contains(s.Text(), "all it takes") {
		t.Errorf("%q\n%s", w.Value(), s.Text())
	}
	if s.Key(term.KeyBackspace); strings.Contains(s.Text(), "all it takes") {
		t.Error("still told")
	}
}

// TestTextScroll: a text longer than the window is seen around the caret, with marks where there is more; wide characters
// are not cut in two, and the caret is always in the window.
func TestTextScroll(t *testing.T) {
	w := &ui.Text{Question: "Path"}
	s := testkit.InPlace(w, 14, 24) // 13 columns, 9 for the text
	s.Type("abcdefghijklmno")
	row := func() string { return strings.Split(s.Text(), "\n")[1] }
	for _, c := range []struct {
		key  term.Key
		want string
		x    int
	}{
		{0, "│ <ghijklmno", 12}, {term.KeyLeft, "│ <ghijklmno", 11}, {term.KeyHome, "│  abcdefghi>", 3},
		{term.KeyRight, "│  abcdefghi>", 4}, {term.KeyEnd, "│ <ghijklmno", 12}, {term.KeyBackspace, "│ <fghijklmn", 12},
	} {
		if c.key != 0 {
			s.Key(c.key)
		}
		if x, _, ok := s.Caret(); row() != c.want || x != c.x || !ok {
			t.Errorf("after %x: %q, the caret at %d; want %q at %d", c.key, row(), x, c.want, c.x)
		}
	}
	s.Key(term.KeyHome)
	for range 9 {
		s.Key(term.KeyRight)
	}
	if x, _, _ := s.Caret(); row() != "│ <bcdefghij>" || x != 11 {
		t.Errorf("the character under the caret is not seen: %q, %d", row(), x)
	}
	w.Set(strings.Repeat("中", 10))
	if x, _, _ := s.Caret(); row() != "│ <中中中中" || x != 11 {
		t.Errorf("%q, the caret at %d", row(), x)
	}
	for cols := 1; cols < 30; cols++ { // every window
		s.Cols = cols
		for _, k := range []term.Key{term.KeyHome, term.KeyRight, term.KeyEnd, term.KeyLeft} {
			s.Key(k)
			if x, _, ok := s.Caret(); cols > 5 && (!ok || x >= cols) {
				t.Fatalf("%d columns, %x: the caret at %d %v", cols, k, x, ok)
			}
		}
	}
}

// TestTextErased: a long text scrolled in a narrow window, erased and typed anew, drawn after each step or not at all in
// between, is seen from its start.
func TestTextErased(t *testing.T) {
	for _, cols := range []int{4, 5, 6, 8, 14} {
		for _, drawn := range []bool{true, false} {
			for _, erase := range []func(w *ui.Text){
				func(w *ui.Text) { w.Event(term.Event{Kind: term.KindKey, Key: 'u', Mod: term.ModCtrl}) },
				func(w *ui.Text) {
					for len(w.Bytes()) > 0 {
						w.Event(term.Event{Kind: term.KindKey, Key: term.KeyBackspace})
					}
				},
			} {
				w := &ui.Text{Question: "Q"}
				s := testkit.InPlace(w, cols, 24)
				s.Type(strings.Repeat("中x", 40))
				s.Text()
				if erase(w); drawn {
					s.Text()
				}
				w.Event(term.Event{Kind: term.KindKey, Key: 'y'})
				if row := strings.Split(s.Text(), "\n")[1]; cols > 5 && row != "│  y" {
					t.Errorf("%d columns, drawn %v: %q", cols, drawn, row)
				}
			}
		}
	}
}

// TestTextWraps: why an answer is refused is told whole, however narrow the window.
func TestTextWraps(t *testing.T) {
	const why = "This name is taken by a project of yourorganisationwithalongname already."
	w := &ui.Text{Question: "Name", Check: func(string) error { return errors.New(why) }}
	s := testkit.InPlace(w, 24, 60)
	s.Type("a")
	s.Key(term.KeyEnter)
	var got []string
	rows := strings.Split(strings.TrimSpace(s.Text()), "\n")
	for i, r := range rows[2:] {
		rail := "│  "
		if i == len(rows)-3 {
			rail = "╰  "
		}
		if !strings.HasPrefix(r, rail) {
			t.Errorf("%q", r)
		}
		got = append(got, strings.TrimPrefix(r, rail))
	}
	if strings.ReplaceAll(strings.Join(got, ""), " ", "") != strings.ReplaceAll(why, " ", "") {
		t.Errorf("%q", got)
	}
}

func TestTextFrame(t *testing.T) {
	w := &ui.Text{Question: "Name", Suggest: func(string) string { return "abc中文def" }}
	for _, do := range []func(s *testkit.Stage){
		func(*testkit.Stage) {}, func(s *testkit.Stage) { s.Type("abc") }, func(s *testkit.Stage) { s.Type(strings.Repeat("中x", 100)) },
		func(s *testkit.Stage) {
			w.Check = func(string) error { return errors.New("no, it is not") }
			s.Key(term.KeyEnter)
		},
	} {
		s := testkit.Full(w, 40, 8)
		do(s)
		if n := allocs.In(allocs.Frames, s.Frames()); n != 0 {
			t.Errorf("%v allocs a frame:\n%s", n, s.Text())
		}
	}
}

// TestTextGolden: every state in every look and width.
func TestTextGolden(t *testing.T) {
	sug := func(string) string { return "my-app-of-today" }
	long := strings.Repeat("a path of 中文/", 12)
	states := []struct {
		name string
		w    ui.Text
		do   func(s *testkit.Stage)
	}{
		{"empty", ui.Text{Hint: "letters and dashes"}, func(*testkit.Stage) {}},
		{"default", ui.Text{Default: "my-app"}, func(*testkit.Stage) {}},
		{"typed", ui.Text{Suggest: sug}, func(s *testkit.Stage) { s.Type("my-app") }},
		{"long", ui.Text{}, func(s *testkit.Stage) { s.Type(long) }},
		{"refused", ui.Text{Check: noSpaces}, func(s *testkit.Stage) { s.Type("my own app of today"); s.Key(term.KeyEnter) }},
		{"secret", ui.Text{Secret: true}, func(s *testkit.Stage) { s.Type("abcd") }},
		{"answered", ui.Text{}, func(s *testkit.Stage) { s.Type("my-app"); s.Key(term.KeyEnter) }},
		{"secret answered", ui.Text{Secret: true}, func(s *testkit.Stage) { s.Type("abcd"); s.Key(term.KeyEnter) }},
		{"given up", ui.Text{}, func(s *testkit.Stage) { s.Key(term.KeyEscape) }},
	}
	looks := []struct {
		name  string
		look  ui.Look
		color bool
	}{
		{"dark", ui.Look{Theme: &ui.Dark, Glyphs: &ui.Unicode}, true}, {"light", ui.Look{Theme: &ui.Light, Glyphs: &ui.Unicode}, true},
		{"sixteen", ui.Look{Theme: &ui.Sixteen, Glyphs: &ui.ASCII}, true}, {"none", ui.Look{Theme: &ui.Sixteen, Glyphs: &ui.Unicode}, false},
		{"none-ascii", ui.Look{Theme: &ui.Sixteen, Glyphs: &ui.ASCII}, false},
	}
	for _, l := range looks {
		var all strings.Builder
		for _, cols := range []int{40, 80, 120} {
			seen := map[string]string{}
			for _, st := range states {
				w := st.w
				w.Question = "Project name"
				s := testkit.InPlace(&w, cols+1, 24)
				s.Look, s.Color = l.look, l.color
				st.do(s)
				got := s.Styled()
				for _, r := range strings.Split(s.Text(), "\n") {
					if strings.HasSuffix(r, " ") || len([]rune(r)) > cols {
						t.Errorf("%s, %s, %d: %q", l.name, st.name, cols, r)
					}
				}
				if was, ok := seen[got]; ok { // told apart by more than colour
					t.Errorf("%s, %d: %s and %s look the same", l.name, cols, was, st.name)
				}
				seen[got] = st.name
				fmt.Fprintf(&all, "-- %s, %d\n%s", st.name, cols, got)
			}
		}
		path := "testdata/text-" + l.name + ".golden"
		if os.Getenv("GOLDEN") == "update" {
			if err := os.WriteFile(path, []byte(all.String()), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if want, _ := os.ReadFile(path); string(want) != all.String() {
			t.Errorf("%s: not as it was (GOLDEN=update writes it, look at the diff):\n%s", path, all.String())
		}
	}
}

// TestTextLine: line by line where nothing is drawn; where nobody can answer, the flag is named.
func TestTextLine(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	q := &ui.Text{Question: "Name", Flag: "--name"}
	var no *term.NoInputError
	if err := ui.Ask(term.Open(r, w, term.Mode{Rung: term.Plain}), q); !errors.As(err, &no) || no.Flag != "--name" {
		t.Errorf("%v", err)
	}
}

// TestTextAgain: asked again it has what was typed, but for a secret.
func TestTextAgain(t *testing.T) {
	for _, secret := range []bool{false, true} {
		w := &ui.Text{Question: "Name", Secret: secret}
		s := testkit.InPlace(w, 60, 24)
		s.Type("ab")
		s.Key(term.KeyLeft)
		s.Key(term.KeyEnter)
		s = testkit.InPlace(w, 60, 24)
		s.Type("c")
		want := "abc"
		if secret {
			want = "c"
		}
		if s.Key(term.KeyEnter) != ui.Finished || w.Value() != want {
			t.Errorf("%q, want %q", w.Value(), want)
		}
	}
}
